package files

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kipit-labs/kipitdocs/internal/domain"
	"github.com/kipit-labs/kipitdocs/internal/infrastructure/files/s3test"
)

var pdf = append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("water bill "), 5000)...)

func newS3(t *testing.T, url, bucket string, disk Dir) domain.FileStore {
	t.Helper()
	s, err := NewS3(S3Config{Endpoint: url, Bucket: bucket, AccessKey: "id", SecretKey: "secret", Region: "us-east-1"}, disk)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func onDisk(t *testing.T, d Dir) []string {
	t.Helper()
	left, err := filepath.Glob(d.path("*"))
	if err != nil {
		t.Fatal(err)
	}
	return left
}

func contents(t *testing.T, open func(context.Context, string) (io.ReadSeekCloser, error), id string) string {
	t.Helper()
	f, err := open(t.Context(), id)
	if err != nil {
		t.Fatalf("open %s: %v", id, err)
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A file and its thumbnail go to the bucket, nothing stays on the disk but the copy being read; removed, twice even,
// both are gone.
func TestS3(t *testing.T) {
	b, disk := s3test.New(t), Dir(filepath.Join(t.TempDir(), "files"))
	s := newS3(t, b.URL, "docs", disk)
	f, err := s.Save(t.Context(), "a", bytes.NewReader(pdf))
	if err != nil || f.Type != "application/pdf" || f.Size != int64(len(pdf)) || len(f.Hash) != 64 {
		t.Fatalf("save: %+v, %v", f, err)
	}
	if err := s.SaveThumb(t.Context(), "a", []byte("small")); err != nil {
		t.Fatal(err)
	}
	if got := b.Keys(); !slices.Equal(got, []string{"files/a", "files/a.thumb"}) || len(onDisk(t, disk)) != 0 {
		t.Errorf("bucket %v, disk %v", got, onDisk(t, disk))
	}
	if contents(t, s.Open, "a") != string(pdf) || contents(t, s.OpenThumb, "a") != "small" {
		t.Error("not the file and its thumbnail")
	}

	path, done, err := s.Local(t.Context(), "a")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, pdf) {
		t.Errorf("the copy to read: %d bytes, %v", len(got), err)
	}
	done()
	if left := onDisk(t, disk); len(left) != 0 {
		t.Errorf("left once read: %v", left)
	}

	for range 2 {
		if err := s.Remove(t.Context(), "a"); err != nil || len(b.Keys()) != 0 {
			t.Errorf("remove: %v, %v", err, b.Keys())
		}
	}
	if _, err := s.Open(t.Context(), "a"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("open what is gone: %v", err)
	}
	if _, _, err := s.Local(t.Context(), "a"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("read what is gone: %v", err)
	}
	if _, err := s.Save(t.Context(), "b", bytes.NewReader([]byte("<svg/>"))); !errors.Is(err, domain.ErrInvalidFile) || len(b.Keys()) != 0 {
		t.Errorf("no document: %v, %v", err, b.Keys())
	}
}

// Files kept on the disk before there was a bucket stay there, their new thumbnails too; copies a crash left go.
func TestS3OverADisk(t *testing.T) {
	b, disk := s3test.New(t), Dir(t.TempDir())
	if _, err := disk.Save(t.Context(), "old", bytes.NewReader(pdf)); err != nil {
		t.Fatal(err)
	}
	if err := disk.SaveThumb(t.Context(), "old", []byte("small")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(disk.path(readingName+"1"), pdf[:9], 0o600); err != nil {
		t.Fatal(err)
	}
	s := newS3(t, b.URL, "docs", disk)
	if left := onDisk(t, disk); len(left) != 2 {
		t.Errorf("on the disk: %v", left)
	}
	path, done, err := s.Local(t.Context(), "old")
	if err != nil || path != disk.path("old") {
		t.Fatalf("local: %s, %v", path, err)
	}
	done()
	if contents(t, s.Open, "old") != string(pdf) {
		t.Error("the old file isn't served once read")
	}
	if err := s.SaveThumb(t.Context(), "old", []byte("new")); err != nil || contents(t, s.OpenThumb, "old") != "new" || len(b.Keys()) != 0 {
		t.Errorf("its new thumbnail: %v, bucket %v", err, b.Keys())
	}
	if err := s.Remove(t.Context(), "old"); err != nil || len(onDisk(t, disk)) != 0 {
		t.Errorf("remove: %v, left %v", err, onDisk(t, disk))
	}
}

// A bucket that refuses is an error to see, not a file nobody has, and leaves nothing on the disk.
func TestS3Refuses(t *testing.T) {
	b, disk := s3test.New(t), Dir(t.TempDir())
	b.Down(true)
	s := newS3(t, b.URL, "docs", disk)
	if _, err := s.Save(t.Context(), "a", bytes.NewReader(pdf)); err == nil || len(onDisk(t, disk)) != 0 {
		t.Errorf("save: %v, left %v", err, onDisk(t, disk))
	}
	if _, err := s.Open(t.Context(), "a"); err == nil || errors.Is(err, domain.ErrNotFound) {
		t.Errorf("open: %v", err)
	}
	if _, _, err := s.Local(t.Context(), "a"); err == nil || errors.Is(err, domain.ErrNotFound) || len(onDisk(t, disk)) != 0 {
		t.Errorf("local: %v, left %v", err, onDisk(t, disk))
	}
	if s.SaveThumb(t.Context(), "a", []byte("small")) == nil || s.Remove(t.Context(), "a") == nil {
		t.Error("a bucket that refuses took a change")
	}
	b.Down(false)
	if _, err := newS3(t, b.URL, "nope", disk).Save(t.Context(), "a", bytes.NewReader(pdf)); err == nil {
		t.Error("saved in no bucket")
	}
}

func TestNewS3Refused(t *testing.T) {
	for _, endpoint := range []string{"", "garage:3900", "ftp://garage", "http://user:pw@garage", "http://garage/path", "://"} {
		if _, err := NewS3(S3Config{Endpoint: endpoint, Bucket: "docs", AccessKey: "id", SecretKey: "s"}, ""); err == nil {
			t.Errorf("%q accepted", endpoint)
		}
	}
}
