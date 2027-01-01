package files

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"

	"github.com/minio/minio-go/v7"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

func (d Dir) Sent(_ context.Context, id string) (int64, error) {
	i, err := os.Stat(d.path(id))
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	} else if err != nil {
		return 0, err
	}
	return i.Size(), nil
}

func (d Dir) Append(_ context.Context, id string, at int64, r io.Reader) (err error) {
	if err := os.MkdirAll(string(d), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(d.path(id), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	if i, err := f.Stat(); err != nil || i.Size() != at {
		return errors.Join(err, domain.ErrConflict)
	}
	_, err = io.Copy(f, r)
	return errors.Join(err, f.Sync()) // on the disk before its sender forgets it
}

func (Dir) Settle(context.Context, string) error { return nil }

func (s *s3) Sent(ctx context.Context, id string) (int64, error) { return s.disk.Sent(ctx, id) }

func (s *s3) Append(ctx context.Context, id string, at int64, r io.Reader) error {
	return s.disk.Append(ctx, id, at, r)
}

// Settle moves its thumbnail first: with its file gone from the disk, nothing would look for it.
func (s *s3) Settle(ctx context.Context, id string) error {
	for _, name := range []string{thumb(id), id} {
		if err := s.settle(ctx, name); err != nil {
			return err
		}
	}
	return nil
}

func (s *s3) settle(ctx context.Context, name string) error {
	ctx, cancel := context.WithTimeout(ctx, settleTime)
	defer cancel()
	_, err := s.cl.FPutObject(ctx, s.bucket, key(name), s.disk.path(name), minio.PutObjectOptions{ContentType: "application/octet-stream", DisableMultipart: true})
	if errors.Is(err, fs.ErrNotExist) { // moved already, or none
		return nil
	} else if err != nil {
		return err
	}
	err = os.Remove(s.disk.path(name))
	if errors.Is(err, fs.ErrNotExist) { // deleted meanwhile: what was just put goes too
		return s.cl.RemoveObject(ctx, s.bucket, key(name), minio.RemoveObjectOptions{})
	}
	return err
}
