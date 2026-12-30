package ocr

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png" // the other format taken
	"io"
	"os"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

// picture is the JPEG or PNG at path, and its EXIF orientation: which way up a phone held it.
func picture(path string) (image.Image, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	c, _, err := image.DecodeConfig(f)
	if err != nil {
		return nil, 0, err
	}
	if c.Width <= 0 || c.Height <= 0 || c.Width > domain.MaxPixels/c.Height {
		return nil, 0, fmt.Errorf("a picture of %d by %d is too large", c.Width, c.Height)
	}
	head := make([]byte, 128<<10) // an EXIF is 64 KiB at most, near the start
	n, err := f.ReadAt(head, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, 0, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, 0, err
	}
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, 0, err
	}
	return img, orientation(head[:n]), nil
}

// pgm draws img in grey for tesseract, turned as orientation (EXIF's, 1 to 8) says; what is transparent is white.
func pgm(img image.Image, orientation int) []byte {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	outW, outH := turnedSize(w, h, orientation)
	header := fmt.Sprintf("P5 %d %d 255\n", outW, outH)
	out := make([]byte, len(header)+w*h)
	pix := out[copy(out, header):]
	ycc, isYCC := img.(*image.YCbCr)
	for y := range h {
		for x := range w {
			var grey uint8
			if isYCC { // a photo: its luma is there already
				grey = ycc.Y[ycc.YOffset(b.Min.X+x, b.Min.Y+y)]
			} else {
				grey = color.GrayModel.Convert(onWhite(img.At(b.Min.X+x, b.Min.Y+y))).(color.Gray).Y
			}
			ox, oy := turn(x, y, w, h, orientation)
			pix[oy*outW+ox] = grey
		}
	}
	return out
}

// turnedSize is the size of a picture of w by h once turned as orientation says.
func turnedSize(w, h, orientation int) (int, int) {
	if orientation >= 5 {
		return h, w
	}
	return w, h
}

// turn is where the pixel x, y of a picture of w by h goes once turned as orientation says.
func turn(x, y, w, h, orientation int) (int, int) {
	switch orientation {
	case 2:
		return w - 1 - x, y
	case 3:
		return w - 1 - x, h - 1 - y
	case 4:
		return x, h - 1 - y
	case 5:
		return y, x
	case 6:
		return h - 1 - y, x
	case 7:
		return h - 1 - y, w - 1 - x
	case 8:
		return y, w - 1 - x
	}
	return x, y
}

func onWhite(c color.Color) color.RGBA64 {
	r, g, b, a := c.RGBA()
	white := 0xffff - a
	return color.RGBA64{R: uint16(r + white), G: uint16(g + white), B: uint16(b + white), A: 0xffff}
}

// thumbnail draws img small, as a JPEG, turned as orientation says. Each of its pixels is the mean of a few of img's,
// not of all: a photo has millions.
func thumbnail(img image.Image, orientation int) ([]byte, error) {
	const samples = 4 // a side
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	shrink := max(1, float64(max(w, h))/thumbSide)
	tw, th := max(1, int(float64(w)/shrink)), max(1, int(float64(h)/shrink))
	outW, outH := turnedSize(tw, th, orientation)
	out := image.NewRGBA(image.Rect(0, 0, outW, outH))
	for y := range th {
		for x := range tw {
			var red, green, blue int
			for i := range samples * samples {
				c := onWhite(img.At(b.Min.X+(x*samples+i%samples)*w/(tw*samples), b.Min.Y+(y*samples+i/samples)*h/(th*samples)))
				red, green, blue = red+int(c.R>>8), green+int(c.G>>8), blue+int(c.B>>8)
			}
			const n = samples * samples
			ox, oy := turn(x, y, tw, th, orientation)
			out.SetRGBA(ox, oy, color.RGBA{R: uint8(red / n), G: uint8(green / n), B: uint8(blue / n), A: 0xff})
		}
	}
	var buf bytes.Buffer
	err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: 80})
	return buf.Bytes(), err
}

// orientation is the one (1 to 8) the EXIF in a file's head gives: 1, as it is, without one.
func orientation(head []byte) int {
	_, tiff, ok := bytes.Cut(head, []byte("Exif\x00\x00"))
	if !ok || len(tiff) < 8 {
		return 1
	}
	var order binary.ByteOrder = binary.BigEndian
	if bytes.HasPrefix(tiff, []byte("II")) {
		order = binary.LittleEndian
	}
	at := int64(order.Uint32(tiff[4:]))
	if at+2 > int64(len(tiff)) {
		return 1
	}
	tags := tiff[at+2:]
	for range order.Uint16(tiff[at:]) {
		if len(tags) < 12 {
			break
		}
		if order.Uint16(tags) == 0x0112 {
			if o := order.Uint16(tags[8:]); o >= 1 && o <= 8 {
				return int(o)
			}
			break
		}
		tags = tags[12:]
	}
	return 1
}
