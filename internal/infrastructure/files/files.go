// Package files keeps the documents' files as they came, in a directory of the local disk or in an S3 bucket (s3.go).
package files

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

// Dir is the directory the files are in, made with the first one.
type Dir string

var _ domain.FileStore = Dir("")

// magics are the first bytes of the files taken.
var magics = []struct{ bytes, mediaType string }{
	{"%PDF-", "application/pdf"}, {"\xff\xd8\xff", "image/jpeg"}, {"\x89PNG\r\n\x1a\n", "image/png"},
}

func (d Dir) path(name string) string { return filepath.Join(string(d), name) }

func (d Dir) Save(_ context.Context, id string, r io.Reader) (out domain.File, err error) {
	br := bufio.NewReader(r)
	head, err := br.Peek(8)
	if err != nil && !errors.Is(err, io.EOF) {
		return out, err
	}
	for _, m := range magics {
		if bytes.HasPrefix(head, []byte(m.bytes)) {
			out.Type = m.mediaType
		}
	}
	if out.Type == "" {
		return out, domain.ErrInvalidFile
	}
	if err := os.MkdirAll(string(d), 0o700); err != nil {
		return out, err
	}
	f, err := os.OpenFile(d.path(id), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return out, err
	}
	defer func() {
		if err = errors.Join(err, f.Close()); err != nil {
			_ = os.Remove(f.Name())
		}
	}()
	h := sha256.New()
	if out.Size, err = io.Copy(io.MultiWriter(f, h), io.LimitReader(br, domain.MaxFileBytes+1)); err != nil {
		return out, err
	}
	if out.Size > domain.MaxFileBytes {
		return out, domain.ErrFileTooBig
	}
	out.Hash = hex.EncodeToString(h.Sum(nil))
	return out, f.Sync() // on the disk before the document that has it
}

func (d Dir) Open(_ context.Context, id string) (io.ReadSeekCloser, error) { return d.open(id) }

func (d Dir) open(name string) (io.ReadSeekCloser, error) {
	f, err := os.Open(d.path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, domain.ErrNotFound
	} else if err != nil {
		return nil, err
	}
	return f, nil
}

func (d Dir) SaveThumb(_ context.Context, id string, jpeg []byte) error {
	if err := os.MkdirAll(string(d), 0o700); err != nil { // a video's comes before it
		return err
	}
	return os.WriteFile(d.path(thumb(id)), jpeg, 0o600)
}

func (d Dir) OpenThumb(_ context.Context, id string) (io.ReadSeekCloser, error) {
	return d.open(thumb(id))
}

func thumb(id string) string { return id + ".thumb" }

func (d Dir) Remove(_ context.Context, id string) error {
	for _, name := range []string{id, thumb(id)} {
		if err := os.Remove(d.path(name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (d Dir) Local(_ context.Context, id string) (path string, done func(), err error) {
	if _, err := os.Stat(d.path(id)); errors.Is(err, fs.ErrNotExist) {
		return "", nil, domain.ErrNotFound
	} else if err != nil {
		return "", nil, err
	}
	return d.path(id), func() {}, nil
}
