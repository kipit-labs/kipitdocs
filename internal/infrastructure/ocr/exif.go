package ocr

import (
	"bytes"
	"encoding/binary"
	"strings"
	"time"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

// exif is what a camera wrote in a picture's head: the TIFF it holds, nil for none. A file says anything: each read is
// bounded, and what makes no sense is left out.
type exif struct {
	tiff  []byte
	order binary.ByteOrder
}

func exifOf(head []byte) exif {
	_, tiff, ok := bytes.Cut(head, []byte("Exif\x00\x00"))
	if !ok || len(tiff) < 8 {
		return exif{}
	}
	if bytes.HasPrefix(tiff, []byte("II")) {
		return exif{tiff, binary.LittleEndian}
	}
	return exif{tiff, binary.BigEndian}
}

const (
	tagOrientation = 0x0112
	tagExif        = 0x8769 // where the camera's own tags are
	tagGPS         = 0x8825 // where the place's are
	tagTaken       = 0x9003
	tagTakenOffset = 0x9011
)

// at is the n bytes from offset from, nil past the end.
func (x exif) at(from, n int64) []byte {
	if from < 0 || n < 0 || from+n > int64(len(x.tiff)) {
		return nil
	}
	return x.tiff[from : from+n]
}

// first is where the first directory is, 0 for none.
func (x exif) first() int64 {
	if b := x.at(4, 4); b != nil {
		return int64(x.order.Uint32(b))
	}
	return 0
}

// entry is the 12 bytes of tag in the directory dir, nil without it.
func (x exif) entry(dir int64, tag uint16) []byte {
	count := x.at(dir, 2)
	if dir == 0 || count == nil {
		return nil
	}
	for i := range int64(x.order.Uint16(count)) {
		e := x.at(dir+2+i*12, 12)
		if e == nil {
			return nil
		}
		if x.order.Uint16(e) == tag {
			return e
		}
	}
	return nil
}

// under is the directory tag of the first one points to, 0 for none.
func (x exif) under(tag uint16) int64 {
	if e := x.entry(x.first(), tag); e != nil {
		return int64(x.order.Uint32(e[8:]))
	}
	return 0
}

// data is the value of tag in dir, of size bytes for each of its count.
func (x exif) data(dir int64, tag uint16, size int64) []byte {
	e := x.entry(dir, tag)
	if e == nil {
		return nil
	}
	n := int64(x.order.Uint32(e[4:])) * size
	if n <= 4 {
		return e[8 : 8+n]
	}
	return x.at(int64(x.order.Uint32(e[8:])), n)
}

func (x exif) text(dir int64, tag uint16) string {
	s, _, _ := strings.Cut(string(x.data(dir, tag, 1)), "\x00")
	return strings.TrimSpace(s)
}

// orientation is the one (1 to 8) it gives: 1, as it is, without one.
func (x exif) orientation() int {
	if e := x.entry(x.first(), tagOrientation); e != nil {
		if o := x.order.Uint16(e[8:]); o >= 1 && o <= 8 {
			return int(o)
		}
	}
	return 1
}

// taken is when, as the camera's clock said, and its offset from UTC.
func (x exif) taken() (at, offset string) {
	dir := x.under(tagExif)
	t, err := time.Parse("2006:01:02 15:04:05", x.text(dir, tagTaken))
	if err != nil {
		return "", ""
	}
	if o := x.text(dir, tagTakenOffset); o != "" {
		if _, err := time.Parse("-07:00", o); err == nil {
			offset = o
		}
	}
	return t.Format("2006-01-02T15:04:05"), offset
}

// place is where, nil when it doesn't say.
func (x exif) place() *domain.Place {
	dir := x.under(tagGPS)
	lat, ok := x.degrees(dir, 1, 2, "N", "S", 90)
	lon, too := x.degrees(dir, 3, 4, "E", "W", 180)
	if !ok || !too || lat == 0 && lon == 0 { // a phone that didn't know
		return nil
	}
	return &domain.Place{Lat: lat, Lon: lon}
}

// degrees is the angle of tag, degrees then minutes then seconds as fractions, on the side ref says.
func (x exif) degrees(dir int64, ref, tag uint16, plus, minus string, most float64) (float64, bool) {
	b := x.data(dir, tag, 8)
	side := x.text(dir, ref)
	if len(b) != 24 || side != plus && side != minus {
		return 0, false
	}
	var sum float64
	for i, unit := range []float64{1, 60, 3600} {
		over, under := x.order.Uint32(b[i*8:]), x.order.Uint32(b[i*8+4:])
		if under == 0 {
			return 0, false
		}
		sum += float64(over) / float64(under) / unit
	}
	if sum > most {
		return 0, false
	}
	if side == minus {
		sum = -sum
	}
	return sum, true
}
