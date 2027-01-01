package ocr

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"time"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

// An MP4 or a MOV is boxes in boxes, each its length, its name, then what it holds; "moov" says what the video is. A file
// says anything: each read is bounded, and what makes no sense is left out.

// maxMoov is the most "moov" may be: one of a video of hours is a few MB.
const maxMoov = 64 << 20

var errNoVideo = fmt.Errorf("%w: no MP4 or MOV video", domain.ErrInvalidFile)

// Watch reads what the video f says of itself, without playing it.
func (Photos) Watch(f io.ReadSeeker, zone *time.Location) (string, domain.Look, error) {
	brand, moov, err := headOf(f)
	if err != nil {
		return "", domain.Look{}, err
	}
	l := domain.Look{}
	var made time.Time
	if b := box(moov, "mvhd"); b != nil {
		made, l.Seconds = lasts(b)
	}
	for _, trak := range boxes(moov, "trak") {
		if w, h := frame(box(trak, "tkhd")); w > 0 && h > 0 {
			l.Width, l.Height = w, h
			break
		}
	}
	if l.Width == 0 { // a sound alone
		return "", domain.Look{}, errNoVideo
	}
	udta := box(moov, "udta")
	said, where := apples(box(moov, "meta"))
	if said == "" && where == "" { // where other programs put it
		said, where = apples(box(udta, "meta"))
	}
	if b := box(udta, "\xa9xyz"); where == "" && len(b) > 4 { // its length and its language first
		where = string(b[4:])
	}
	l.Place = iso6709(where)
	// An iPhone says the time there; others when it was made in UTC, which zone puts on the clock.
	if t, err := time.Parse("2006-01-02T15:04:05-0700", said); err == nil {
		made = t
	} else {
		made = made.In(zone)
	}
	if made.Year() > 1990 { // else a clock never set
		l.TakenAt, l.Offset = made.Format("2006-01-02T15:04:05"), made.Format("-07:00")
	}
	if brand == "qt  " {
		return "video/quicktime", l, nil
	}
	return "video/mp4", l, nil
}

// headOf is f's brand, in its first box, and its "moov", which may come after the whole video.
func headOf(f io.ReadSeeker) (brand string, moov []byte, err error) {
	end, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return "", nil, err
	}
	for at := int64(0); at+8 <= end; {
		var head [16]byte
		if _, err := f.Seek(at, io.SeekStart); err != nil {
			return "", nil, err
		}
		n, err := io.ReadFull(f, head[:min(16, end-at)])
		if err != nil {
			return "", nil, err
		}
		size, name, body := int64(binary.BigEndian.Uint32(head[:])), string(head[4:8]), int64(8)
		switch size {
		case 0: // to the end
			size = end - at
		case 1:
			if n < 16 {
				return "", nil, errNoVideo
			}
			size, body = int64(binary.BigEndian.Uint64(head[8:])), 16
		}
		if size < body || size > end-at || at == 0 && (name != "ftyp" || n < 12) {
			return "", nil, errNoVideo
		}
		if at == 0 {
			brand = string(head[body : body+4])
		}
		if name == "moov" {
			if size > maxMoov {
				return "", nil, errNoVideo
			}
			if _, err := f.Seek(at+body, io.SeekStart); err != nil {
				return "", nil, err
			}
			moov = make([]byte, size-body)
			_, err := io.ReadFull(f, moov)
			return brand, moov, err
		}
		at += size
	}
	return "", nil, errNoVideo
}

// boxes are what those named name hold, right inside b.
func boxes(b []byte, name string) [][]byte {
	var out [][]byte
	for len(b) >= 8 {
		size := int64(binary.BigEndian.Uint32(b))
		if size == 0 {
			size = int64(len(b))
		}
		if size < 8 || size > int64(len(b)) {
			break
		}
		if string(b[4:8]) == name {
			out = append(out, b[8:size])
		}
		b = b[size:]
	}
	return out
}

func box(b []byte, name string) []byte {
	if all := boxes(b, name); len(all) > 0 {
		return all[0]
	}
	return nil
}

// lasts is when the "mvhd" b says the video was made, and its seconds.
func lasts(b []byte) (made time.Time, seconds int) {
	var since, scale, units uint64
	switch {
	case len(b) >= 32 && b[0] == 1:
		since, scale, units = binary.BigEndian.Uint64(b[4:]), uint64(binary.BigEndian.Uint32(b[20:])), binary.BigEndian.Uint64(b[24:])
	case len(b) >= 20 && b[0] == 0:
		since, scale, units = uint64(binary.BigEndian.Uint32(b[4:])), uint64(binary.BigEndian.Uint32(b[12:])), uint64(binary.BigEndian.Uint32(b[16:]))
	}
	if since < math.MaxUint32 {
		made = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(since) * time.Second)
	}
	if scale > 0 && units/scale < 7*24*3600 {
		seconds = max(1, int(math.Round(float64(units)/float64(scale))))
	}
	return made, seconds
}

// frame is the size of the track "tkhd" b is of, as it is seen: 0 for a sound.
func frame(b []byte) (w, h int) {
	if len(b) < 84 {
		return 0, 0
	}
	if b[0] == 1 && len(b) < 96 {
		return 0, 0
	}
	b = b[len(b)-44:] // its matrix, nine numbers, then its size, whatever its version
	w, h = int(binary.BigEndian.Uint16(b[36:])), int(binary.BigEndian.Uint16(b[40:]))
	if binary.BigEndian.Uint32(b) == 0 && binary.BigEndian.Uint32(b[16:]) == 0 { // turned by a quarter
		return h, w
	}
	return w, h
}

// apples are when and where an iPhone says a video was taken, in the keys of its "meta" b.
func apples(b []byte) (when, where string) {
	if len(b) > 4 && binary.BigEndian.Uint32(b) == 0 { // an MP4's has a version first, a MOV's none
		b = b[4:]
	}
	keys, values := box(b, "keys"), box(b, "ilst")
	if len(keys) < 8 {
		return "", ""
	}
	keys = keys[8:]
	for i := uint32(1); len(keys) >= 8; i++ {
		size := int64(binary.BigEndian.Uint32(keys))
		if size < 8 || size > int64(len(keys)) {
			break
		}
		name := string(keys[8:size])
		keys = keys[size:]
		if name != "com.apple.quicktime.creationdate" && name != "com.apple.quicktime.location.ISO6709" {
			continue
		}
		// A value is in a box named after the number of its key, its type and its language first.
		v := box(box(values, string(binary.BigEndian.AppendUint32(nil, i))), "data")
		if len(v) < 8 {
			continue
		}
		if name == "com.apple.quicktime.creationdate" {
			when = string(v[8:])
		} else {
			where = string(v[8:])
		}
	}
	return when, where
}

var place6709 = regexp.MustCompile(`^([+-]\d{2}(?:\.\d+)?)([+-]\d{3}(?:\.\d+)?)`)

// iso6709 is the place s says, "+45.0561+005.5194+1290.000/" in degrees; nil for none.
func iso6709(s string) *domain.Place {
	m := place6709.FindStringSubmatch(s)
	if m == nil {
		return nil
	}
	lat, _ := strconv.ParseFloat(m[1], 64)
	lon, _ := strconv.ParseFloat(m[2], 64)
	if lat == 0 && lon == 0 || math.Abs(lat) > 90 || math.Abs(lon) > 180 {
		return nil
	}
	return &domain.Place{Lat: lat, Lon: lon}
}
