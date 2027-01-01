package ocr

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

type tag struct {
	id, kind uint16
	value    any // uint16, a string, [6]uint32 (three fractions) or []tag (a directory)
}

// tiff is a camera's tags, as it writes them.
func tiff(order binary.AppendByteOrder, tags []tag) []byte {
	b := []byte("MM\x00*\x00\x00\x00\x08")
	if order == binary.AppendByteOrder(binary.LittleEndian) {
		b = []byte("II*\x00\x08\x00\x00\x00")
	}
	return appendDir(order, b, tags)
}

func appendDir(order binary.AppendByteOrder, b []byte, tags []tag) []byte {
	after := len(b) + 2 + 12*len(tags) + 4
	dir, rest := order.AppendUint16(nil, uint16(len(tags))), []byte{}
	for _, t := range tags {
		dir = order.AppendUint16(order.AppendUint16(dir, t.id), t.kind)
		at := uint32(after + len(rest))
		switch v := t.value.(type) {
		case uint16:
			dir = append(order.AppendUint16(order.AppendUint32(dir, 1), v), 0, 0)
		case string:
			v += "\x00"
			dir = order.AppendUint32(dir, uint32(len(v)))
			if len(v) <= 4 {
				dir = append(dir, append([]byte(v), 0, 0, 0, 0)[:4]...)
			} else {
				dir, rest = order.AppendUint32(dir, at), append(rest, v...)
			}
		case [6]uint32:
			dir = order.AppendUint32(order.AppendUint32(dir, 3), at)
			for _, n := range v {
				rest = order.AppendUint32(rest, n)
			}
		case []tag:
			dir = order.AppendUint32(order.AppendUint32(dir, 1), at)
			rest = appendDir(order, make([]byte, int(at)), v)[after:]
		}
	}
	// A directory appended last holds the rest written before it.
	b = append(append(b, dir...), 0, 0, 0, 0)
	return append(b, rest...)
}

func camera(at, offset string) []tag {
	return []tag{{tagOrientation, 3, uint16(6)}, {tagExif, 4, []tag{{tagTaken, 2, at}, {tagTakenOffset, 2, offset}}}}
}

func place(lat, lon [6]uint32, ns, ew string) []tag {
	return []tag{{tagGPS, 4, []tag{{1, 2, ns}, {2, 5, lat}, {3, 2, ew}, {4, 5, lon}}}}
}

func TestExif(t *testing.T) {
	for _, order := range []binary.AppendByteOrder{binary.LittleEndian, binary.BigEndian} {
		for _, c := range []struct{ at, offset, want, wantOffset string }{
			{"2027:06:12 12:48:00", "+02:00", "2027-06-12T12:48:00", "+02:00"},
			{"2027:06:12 12:48:00", "", "2027-06-12T12:48:00", ""},
			{"2027:06:12 12:48:00", "summer", "2027-06-12T12:48:00", ""},
			{"0000:00:00 00:00:00", "+02:00", "", ""},
			{"    :  :     :  :  ", "+02:00", "", ""},
		} {
			x := exifOf(append([]byte("\xff\xd8..Exif\x00\x00"), tiff(order, camera(c.at, c.offset))...))
			if at, offset := x.taken(); at != c.want || offset != c.wantOffset || x.orientation() != 6 {
				t.Errorf("%q %q: %q %q, turned %d", c.at, c.offset, at, offset, x.orientation())
			}
		}
		at := [6]uint32{45, 1, 7, 1, 3000, 100}
		for _, c := range []struct {
			tags     []tag
			lat, lon float64
			none     bool
		}{
			{place(at, [6]uint32{5, 1, 59, 1, 0, 1}, "N", "E"), 45.125, 5.983333, false},
			{place(at, [6]uint32{5, 1, 59, 1, 0, 1}, "S", "W"), -45.125, -5.983333, false},
			{place([6]uint32{0, 1, 0, 1, 0, 1}, [6]uint32{0, 1, 0, 1, 0, 1}, "N", "E"), 0, 0, true},
			{place([6]uint32{45, 0, 7, 1, 0, 1}, at, "N", "E"), 0, 0, true},
			{place([6]uint32{95, 1, 0, 1, 0, 1}, at, "N", "E"), 0, 0, true},
			{place(at, at, "", "E"), 0, 0, true},
			{camera("2027:06:12 12:48:00", ""), 0, 0, true},
		} {
			p := exifOf(append([]byte("Exif\x00\x00"), tiff(order, c.tags)...)).place()
			if (p == nil) != c.none || p != nil && (math.Abs(p.Lat-c.lat) > 1e-5 || math.Abs(p.Lon-c.lon) > 1e-5) {
				t.Errorf("%v: %+v", c.tags, p)
			}
		}
	}
}

// A file says anything: nothing in it stops the server.
func FuzzExif(f *testing.F) {
	for _, order := range []binary.AppendByteOrder{binary.LittleEndian, binary.BigEndian} {
		f.Add(tiff(order, camera("2027:06:12 12:48:00", "+02:00")))
		f.Add(tiff(order, place([6]uint32{45, 1, 7, 1, 0, 1}, [6]uint32{5, 1, 0, 1, 0, 1}, "N", "E")))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		x := exifOf(append([]byte("Exif\x00\x00"), b...))
		if o := x.orientation(); o < 1 || o > 8 {
			t.Errorf("orientation %d", o)
		}
		if p := x.place(); p != nil && (math.IsNaN(p.Lat) || math.Abs(p.Lat) > 90 || math.Abs(p.Lon) > 180) {
			t.Errorf("place %+v", p)
		}
		x.taken()
	})
}

func TestLook(t *testing.T) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, 900, 600)), nil); err != nil {
		t.Fatal(err)
	}
	x := append([]byte("Exif\x00\x00"), tiff(binary.LittleEndian, camera("2027:06:12 12:48:00", "+02:00"))...)
	photo := append([]byte("\xff\xd8\xff\xe1"), binary.BigEndian.AppendUint16(nil, uint16(len(x)+2))...)
	photo = append(append(photo, x...), buf.Bytes()[2:]...)
	path := filepath.Join(t.TempDir(), "a.jpg")
	if err := os.WriteFile(path, photo, 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := Photos{}.Look(path)
	if err != nil {
		t.Fatal(err)
	}
	small, err := jpeg.DecodeConfig(bytes.NewReader(l.Thumb))
	if err != nil || l.Width != 600 || l.Height != 900 || small.Width != 320 || small.Height != 480 || l.TakenAt != "2027-06-12T12:48:00" || l.Offset != "+02:00" || l.Place != nil {
		t.Errorf("%d by %d, %s %s, small %+v, %v", l.Width, l.Height, l.TakenAt, l.Offset, small, err)
	}
	if err := os.WriteFile(path, photo[:len(photo)/2], 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := (Photos{}).Look(path); !errors.Is(err, domain.ErrInvalidFile) {
		t.Errorf("half a photo: %v", err)
	}
}
