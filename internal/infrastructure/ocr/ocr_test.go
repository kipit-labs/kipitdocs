package ocr

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

// needPrograms skips where they aren't installed; make test-ocr runs these tests with the image's.
func needPrograms(t *testing.T) {
	t.Helper()
	if err := Check(); err != nil {
		t.Skip(err)
	}
}

func has(t *testing.T, r domain.Reading, pages int, words ...string) {
	t.Helper()
	// Every page of the test's files is higher than wide, once upright.
	if c, err := jpeg.DecodeConfig(bytes.NewReader(r.Thumb)); err != nil || c.Height < thumbSide-1 || c.Height > thumbSide || c.Width >= c.Height {
		t.Errorf("thumbnail %+v, %v", c, err)
	}
	if r.Pages != pages {
		t.Errorf("%d pages, want %d", r.Pages, pages)
	}
	for _, w := range words {
		if !strings.Contains(r.Text, w) {
			t.Errorf("no %q in:\n%s", w, r.Text)
		}
	}
}

func TestReadPictures(t *testing.T) {
	needPrograms(t)
	for file, words := range map[string][]string{
		// A page photographed askew, in a shadow; then a receipt on a dark table: each is read by one of the two ways alone.
		"letter.jpg":  {"14 novembre 2026", "relevé", "196,78", "Hélène", "déménagement"},
		"receipt.jpg": {"JAMBON BLANC", "TOTAL TTC", "99,54", "CARTE BANCAIRE"},
		// A receipt the first way reads well but for its prices, which it leaves out.
		"prices.jpg": {"MARCHE DES CIMES", "TOMME 300G", "17,95", "12/06/2027"},
		// The letter with the phone held sideways.
		"sideways.jpg": {"14 novembre 2026", "196,78"},
	} {
		t.Run(file, func(t *testing.T) {
			r, err := System{}.Read(t.Context(), filepath.Join("testdata", file), "image/jpeg")
			if err != nil {
				t.Fatal(err)
			}
			has(t, r, 1, words...)
		})
	}
}

// A page of text is taken as it is, a scanned one read, in one file.
func TestReadPDF(t *testing.T) {
	needPrograms(t)
	r, err := System{}.Read(t.Context(), "testdata/mixed.pdf", "application/pdf")
	if err != nil {
		t.Fatal(err)
	}
	has(t, r, 2, "Typed page with enough text", "14 novembre 2026", "196,78")
}

func TestReadBroken(t *testing.T) {
	needPrograms(t)
	path := filepath.Join(t.TempDir(), "x")
	if err := os.WriteFile(path, []byte("%PDF-1.7\nnot really"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r, err := (System{}).Read(t.Context(), path, "application/pdf"); err == nil {
		t.Errorf("a broken PDF read as %+v", r)
	}
}

// A picture 2 wide, 1 high, dark then light, comes out as each EXIF orientation shows it.
func TestPictureUpright(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 2, 1))
	img.SetGray(1, 0, color.Gray{Y: 255})
	for orientation, want := range map[int]string{
		1: "P5 2 1 255\n\x00\xff", 2: "P5 2 1 255\n\xff\x00", 3: "P5 2 1 255\n\xff\x00", 4: "P5 2 1 255\n\x00\xff",
		5: "P5 1 2 255\n\x00\xff", 6: "P5 1 2 255\n\x00\xff", 7: "P5 1 2 255\n\xff\x00", 8: "P5 1 2 255\n\xff\x00",
	} {
		if got := string(pgm(img, orientation)); got != want {
			t.Errorf("%d: %q, want %q", orientation, got, want)
		}
	}
	for _, head := range []string{"", "Exif\x00\x00", "Exif\x00\x00MM\x00*\xff\xff\xff\xff", "Exif\x00\x00II*\x00\x08\x00\x00\x00\xff\xff"} {
		if o := exifOf([]byte(head)).orientation(); o != 1 {
			t.Errorf("%q: orientation %d", head, o)
		}
	}
}

// A thumbnail keeps the picture's shape and colours, turned upright; one smaller than it isn't drawn larger.
func TestThumbnail(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 1920, 960)) // see-through, so white, its right half red
	for y := range 960 {
		for x := range 960 {
			img.SetNRGBA(960+x, y, color.NRGBA{R: 255, A: 255})
		}
	}
	raw, err := thumbnail(img, 6) // its right side goes down
	if err != nil {
		t.Fatal(err)
	}
	got, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil || got.Bounds() != image.Rect(0, 0, 240, 480) {
		t.Fatalf("%v, %v", got.Bounds(), err)
	}
	if r, g, _, _ := got.At(120, 50).RGBA(); r>>8 < 250 || g>>8 < 250 {
		t.Errorf("the top isn't white: %d %d", r>>8, g>>8)
	}
	if r, g, _, _ := got.At(120, 430).RGBA(); r>>8 < 240 || g>>8 > 15 {
		t.Errorf("the bottom isn't red: %d %d", r>>8, g>>8)
	}
	raw, err = thumbnail(image.NewGray(image.Rect(0, 0, 30, 1)), 1)
	if c, derr := jpeg.DecodeConfig(bytes.NewReader(raw)); err != nil || derr != nil || c.Width != 30 || c.Height != 1 {
		t.Errorf("a tiny picture: %+v, %v, %v", c, err, derr)
	}
}

func TestTooLargeAPicture(t *testing.T) {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 8, 8)), nil); err != nil {
		t.Fatal(err)
	}
	// Its header says 65535 by 65535.
	raw := b.Bytes()
	i := bytes.Index(raw, []byte{0xff, 0xc0})
	copy(raw[i+5:], "\xff\xff\xff\xff")
	path := filepath.Join(t.TempDir(), "x")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := picture(path); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("err = %v", err)
	}
}
