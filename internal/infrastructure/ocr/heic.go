package ocr

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

// heicBrands are what a phone's HEIC says it is, in its first box.
var heicBrands = []string{"heic", "heix", "heim", "heis", "mif1"}

// converting has one photo converted at a time: each takes its pixels in memory.
var converting sync.Mutex

func (Photos) Plain(ctx context.Context, r io.Reader) (io.Reader, error) {
	br := bufio.NewReader(r)
	head, err := br.Peek(12)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if len(head) < 12 || string(head[4:8]) != "ftyp" || !slices.Contains(heicBrands, string(head[8:])) {
		return br, nil
	}
	heic, err := io.ReadAll(io.LimitReader(br, domain.MaxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(heic) > domain.MaxFileBytes {
		return nil, domain.ErrFileTooBig
	}
	if tooManyPixels(heic) {
		return nil, domain.ErrInvalidFile
	}
	dir, err := os.MkdirTemp("", "heic")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	from, to := filepath.Join(dir, "photo.heic"), filepath.Join(dir, "photo.jpg")
	if err := os.WriteFile(from, heic, 0o600); err != nil {
		return nil, err
	}
	converting.Lock()
	_, err = run(ctx, nil, "heif-dec", "--quiet", "-q", "92", "--tile-threads", "1", "--codec-threads", "1", from, to)
	converting.Unlock()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", domain.ErrInvalidFile, err)
	}
	jpeg, err := os.ReadFile(to)
	if errors.Is(err, fs.ErrNotExist) { // it holds several, such as one for each eye: the first
		jpeg, err = os.ReadFile(filepath.Join(dir, "photo-1.jpg"))
	}
	return bytes.NewReader(jpeg), err
}

// tooManyPixels is whether a size the HEIC gives (its ispe boxes: a version, a width, a height) is over the limit, told
// before its pixels take the memory.
func tooManyPixels(heic []byte) bool {
	for {
		_, after, ok := bytes.Cut(heic, []byte("ispe"))
		if !ok || len(after) < 12 {
			return false
		}
		w, h := uint64(binary.BigEndian.Uint32(after[4:])), uint64(binary.BigEndian.Uint32(after[8:]))
		if w*h > domain.MaxPixels {
			return true
		}
		heic = after
	}
}
