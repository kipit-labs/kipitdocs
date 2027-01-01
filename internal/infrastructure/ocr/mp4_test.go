package ocr

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"testing"
	"time"
	_ "time/tzdata" // the image the tests run in has none

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

func clip(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func paris(t testing.TB) *time.Location {
	t.Helper()
	zone, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	return zone
}

// inMoov is b with more at the end of its "moov", which is b's last box.
func inMoov(b []byte, name, more string) []byte {
	at := bytes.LastIndex(b, []byte("moov")) - 4
	out := bytes.Clone(b)
	binary.BigEndian.PutUint32(out[at:], uint32(len(b)-at+8+len(more)))
	out = binary.BigEndian.AppendUint32(out, uint32(8+len(more)))
	return append(append(out, name...), more...)
}

func TestWatch(t *testing.T) {
	where := domain.Place{Lat: 45.0561, Lon: 5.5194}
	// As an Android phone says where: in a "©xyz", after its length and its language.
	android := inMoov(bytes.Replace(clip(t, "android.mp4"), []byte("udta"), []byte("free"), 1), "udta", "\x00\x00\x00\x1e\xa9xyz\x00\x12\x15\xc7+45.0561+005.5194/")
	// As an iPhone does: right in "moov", without a version.
	_, edited, _ := headOf(bytes.NewReader(clip(t, "iphone.mov")))
	iphone := inMoov(clip(t, "android.mp4"), "meta", string(box(box(edited, "udta"), "meta")[4:]))
	for name, c := range map[string]struct {
		mediaType string
		b         []byte
		w, h      int
		place     *domain.Place
	}{
		"an iPhone's":  {mediaType: "video/mp4", b: iphone, w: 180, h: 320, place: &where},
		"edited since": {mediaType: "video/quicktime", b: clip(t, "iphone.mov"), w: 320, h: 180, place: &where},
		"an Android's": {mediaType: "video/mp4", b: android, w: 180, h: 320, place: &where},
		"no place":     {mediaType: "video/mp4", b: clip(t, "android.mp4"), w: 180, h: 320},
	} {
		mediaType, l, err := Photos{}.Watch(bytes.NewReader(c.b), paris(t))
		if err != nil || mediaType != c.mediaType || l.Width != c.w || l.Height != c.h || l.Seconds != 3 || l.TakenAt != "2027-06-12T12:48:00" || l.Offset != "+02:00" {
			t.Errorf("%s: %q, %+v, %v", name, mediaType, l, err)
		}
		if (l.Place == nil) != (c.place == nil) || l.Place != nil && *l.Place != *c.place {
			t.Errorf("%s: at %+v", name, l.Place)
		}
	}
	for name, b := range map[string][]byte{"a sound": clip(t, "sound.m4a"), "a photo": []byte("\xff\xd8\xff\xe0 no video at all"), "nothing": nil,
		"half of one": clip(t, "iphone.mov")[:3000]} {
		if _, _, err := (Photos{}).Watch(bytes.NewReader(b), time.UTC); !errors.Is(err, domain.ErrInvalidFile) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Whatever a file says, it is read or refused.
func FuzzWatch(f *testing.F) {
	f.Add(clip(f, "iphone.mov"))
	f.Add(clip(f, "android.mp4"))
	f.Fuzz(func(t *testing.T, b []byte) {
		if _, _, err := (Photos{}).Watch(bytes.NewReader(b), time.UTC); err != nil && !errors.Is(err, domain.ErrInvalidFile) {
			t.Error(err)
		}
	})
}

// A video's "moov" may come after 4 GB of it.
func TestWatchLarge(t *testing.T) {
	b := clip(t, "iphone.mov")
	at := bytes.LastIndex(b, []byte("moov")) - 4
	first := int(binary.BigEndian.Uint32(b))
	wide := append([]byte{0, 0, 0, 1}, "mdat"...)
	wide = binary.BigEndian.AppendUint64(wide, 5<<30)
	f := &holed{head: append(bytes.Clone(b[:first]), wide...), tail: b[at:], gap: int64(first) + 5<<30}
	if _, l, err := (Photos{}).Watch(f, time.UTC); err != nil || l.Width != 320 {
		t.Errorf("%+v, %v", l, err)
	}
}

// holed is a file of head, then nothing up to gap, then tail.
type holed struct {
	head, tail []byte
	gap, at    int64
}

func (h *holed) Seek(to int64, whence int) (int64, error) {
	if whence == io.SeekEnd {
		to += h.gap + int64(len(h.tail))
	}
	h.at = to
	return to, nil
}

func (h *holed) Read(p []byte) (int, error) {
	from := h.head
	if h.at >= h.gap {
		from, h.at = h.tail, h.at-h.gap
		defer func() { h.at += h.gap }()
	}
	if h.at >= int64(len(from)) {
		return 0, io.EOF
	}
	n := copy(p, from[h.at:])
	h.at += int64(n)
	return n, nil
}
