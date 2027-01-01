package files

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

const (
	// answerTime is how long the bucket may take to start answering, moveTime to take or give a whole file: 50 MB over a
	// home's upload, removeTime to remove one.
	answerTime = 15 * time.Second
	moveTime   = 10 * time.Minute
	removeTime = time.Minute
	// settleTime is moveTime for a video, 2 GB.
	settleTime = 3 * time.Hour
	// readingName starts the names of the copies made for reading. No id is like it.
	readingName = "reading-"
)

// S3Config is where the bucket is.
type S3Config struct {
	// Endpoint is the S3 URL, e.g. http://garage:3900 or https://s3.example.com.
	Endpoint, Bucket, AccessKey, SecretKey, Region string
}

// s3 keeps the files in an S3-compatible bucket, private: browsers get them through kipitdocs alone. A file comes to
// disk, where it is checked, then moves to the bucket. Those disk has, kept before there was a bucket, stay there with
// their thumbnails.
type s3 struct {
	disk   Dir
	cl     *minio.Client
	bucket string
}

// NewS3 is the store in c's bucket, over disk, with path-style URLs so Garage, RustFS and MinIO work without wildcard
// DNS. It doesn't connect: kipitdocs starts without its bucket.
func NewS3(c S3Config, disk Dir) (domain.FileStore, error) {
	u, err := url.Parse(c.Endpoint)
	if err != nil || u.Host == "" || u.User != nil || strings.Trim(u.Path, "/") != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, errors.New("KIPITDOCS_S3_ENDPOINT must be an http(s) URL without a path")
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.ResponseHeaderTimeout = answerTime
	cl, err := minio.New(u.Host, &minio.Options{Creds: credentials.NewStaticV4(c.AccessKey, c.SecretKey, ""), Transport: tr,
		Secure: u.Scheme == "https", Region: c.Region, BucketLookup: minio.BucketLookupPath, MaxRetries: 3})
	if err != nil {
		return nil, err
	}
	// The copies a crash left.
	left, _ := filepath.Glob(disk.path(readingName + "*"))
	for _, path := range left {
		_ = os.Remove(path)
	}
	return &s3{disk: disk, cl: cl, bucket: c.Bucket}, nil
}

func key(name string) string { return "files/" + name }

func (s *s3) Save(ctx context.Context, id string, r io.Reader) (domain.File, error) {
	f, err := s.disk.Save(ctx, id, r)
	if err != nil {
		return f, err
	}
	ctx, cancel := context.WithTimeout(ctx, moveTime)
	defer cancel()
	// In one piece: parts would need more rights, and stay in the bucket when cut short.
	_, err = s.cl.FPutObject(ctx, s.bucket, key(id), s.disk.path(id), minio.PutObjectOptions{ContentType: f.Type, DisableMultipart: true})
	return f, errors.Join(err, s.disk.Remove(ctx, id))
}

func (s *s3) Open(ctx context.Context, id string) (io.ReadSeekCloser, error) { return s.open(ctx, id) }

func (s *s3) open(ctx context.Context, name string) (io.ReadSeekCloser, error) {
	if f, err := s.disk.open(name); !errors.Is(err, domain.ErrNotFound) {
		return f, err
	}
	obj, err := s.cl.GetObject(ctx, s.bucket, key(name), minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	if _, err := obj.Stat(); err != nil { // GetObject itself asks for nothing yet
		_ = obj.Close()
		if minio.ToErrorResponse(err).Code == minio.NoSuchKey {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return obj, nil
}

// SaveThumb puts it where its file is: Open looks on the disk first.
func (s *s3) SaveThumb(ctx context.Context, id string, jpeg []byte) error {
	if _, err := os.Stat(s.disk.path(id)); err == nil {
		return s.disk.SaveThumb(ctx, id, jpeg)
	}
	ctx, cancel := context.WithTimeout(ctx, removeTime)
	defer cancel()
	_, err := s.cl.PutObject(ctx, s.bucket, key(thumb(id)), bytes.NewReader(jpeg), int64(len(jpeg)),
		minio.PutObjectOptions{ContentType: "image/jpeg", DisableMultipart: true})
	return err
}

func (s *s3) OpenThumb(ctx context.Context, id string) (io.ReadSeekCloser, error) {
	return s.open(ctx, thumb(id))
}

func (s *s3) Remove(ctx context.Context, id string) error {
	ctx, cancel := context.WithTimeout(ctx, removeTime)
	defer cancel()
	err := s.disk.Remove(ctx, id)
	for _, name := range []string{id, thumb(id)} {
		err = errors.Join(err, s.cl.RemoveObject(ctx, s.bucket, key(name), minio.RemoveObjectOptions{}))
	}
	return err
}

func (s *s3) Local(ctx context.Context, id string) (path string, done func(), err error) {
	if path, done, err := s.disk.Local(ctx, id); !errors.Is(err, domain.ErrNotFound) {
		return path, done, err
	}
	ctx, cancel := context.WithTimeout(ctx, moveTime)
	defer cancel()
	obj, err := s.open(ctx, id)
	if err != nil {
		return "", nil, err
	}
	defer obj.Close()
	if err := os.MkdirAll(string(s.disk), 0o700); err != nil {
		return "", nil, err
	}
	// In the data directory, which is there to be written: the system's may not be.
	f, err := os.CreateTemp(string(s.disk), readingName)
	if err != nil {
		return "", nil, err
	}
	done = func() { _ = os.Remove(f.Name()) }
	if _, err = io.Copy(f, obj); errors.Join(err, f.Close()) != nil {
		done()
		return "", nil, errors.Join(err, errors.New("copying the file from the bucket"))
	}
	return f.Name(), done, nil
}
