package ocr

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

// An iPhone's photo, held upright so its pixels lie on their side, is a JPEG with its date, its place and its way up.
func TestPlainHEIC(t *testing.T) {
	if _, err := exec.LookPath("heif-dec"); err != nil {
		t.Skip(err)
	}
	f, err := os.Open("testdata/iphone.heic")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := Photos{}.Plain(t.Context(), f)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "x")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := Photos{}.Look(path)
	if err != nil || !bytes.HasPrefix(raw, []byte("\xff\xd8\xff")) {
		t.Fatalf("no JPEG: %v", err)
	}
	if l.Width != 480 || l.Height != 640 || l.TakenAt != "2027-06-12T12:48:00" || l.Offset != "+02:00" {
		t.Errorf("%d by %d, taken %s %s", l.Width, l.Height, l.TakenAt, l.Offset)
	}
	if l.Place == nil || l.Place.Lat < 45.8 || l.Place.Lat > 45.9 || l.Place.Lon < 6.8 || l.Place.Lon > 6.9 {
		t.Errorf("place %+v", l.Place)
	}
	// Once turned, it isn't turned again: its red top is at the top.
	img, _, err := picture(path)
	if err != nil {
		t.Fatal(err)
	}
	if r, _, b, _ := img.At(240, 40).RGBA(); r>>8 < 150 || b>>8 > 100 {
		t.Errorf("the top isn't red: %d %d", r>>8, b>>8)
	}
}

// What is no HEIC comes out as it went in, and one that is broken, or too large, is refused.
func TestPlainOthers(t *testing.T) {
	for _, in := range []string{"", "short", "\xff\xd8\xff a JPEG of some length", "\x00\x00\x00\x14ftypqt  a film"} {
		r, err := Photos{}.Plain(t.Context(), strings.NewReader(in))
		if err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if out, err := io.ReadAll(r); err != nil || string(out) != in {
			t.Errorf("%q became %q, %v", in, out, err)
		}
	}
	size := func(w, h uint32) string {
		b := binary.BigEndian.AppendUint32([]byte("ispe\x00\x00\x00\x00"), w)
		return string(binary.BigEndian.AppendUint32(b, h))
	}
	if tooManyPixels([]byte(size(512, 512) + size(8064, 6048))) {
		t.Error("an iPhone's 48 megapixels are too many")
	}
	if !tooManyPixels([]byte(size(512, 512)+size(1<<31, 1<<31))) || !tooManyPixels([]byte(size(10000, 5001))) {
		t.Error("too many pixels are taken")
	}
	for what, in := range map[string]string{"broken": "nothing of one", "too large": size(1<<20, 1<<20)} {
		if _, err := (Photos{}).Plain(t.Context(), strings.NewReader("\x00\x00\x00\x18ftypheic"+in)); !errors.Is(err, domain.ErrInvalidFile) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if _, err := (Photos{}).Plain(t.Context(), io.MultiReader(strings.NewReader("\x00\x00\x00\x18ftypheic"), bytes.NewReader(make([]byte, domain.MaxFileBytes)))); !errors.Is(err, domain.ErrFileTooBig) {
		t.Errorf("too big: %v", err)
	}
}
