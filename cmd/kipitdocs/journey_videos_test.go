package main

// A trip's videos, which another kipit app sends in pieces among its photos.

import (
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/client/clienttest"
	"github.com/kipit-labs/kipitid/social/spaces"

	"github.com/kipit-labs/kipitdocs/internal/config"
	"github.com/kipit-labs/kipitdocs/internal/infrastructure/files/s3test"
)

type videoSeen struct {
	photoSeen
	Video *struct {
		Seconds int
		Size    int64
	}
}

type videoList struct {
	Photos  []videoSeen
	Uploads *[]upload
}

type upload struct {
	ID, Name   string
	Size, Sent int64
}

type piece struct {
	Sent  int64
	Photo *videoSeen
}

func clip(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("../../internal/infrastructure/ocr/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// start is the upload of file called name; send puts what is left of it, from at, in one piece.
func start(t *testing.T, c *client, path, name, file string) (u upload) {
	t.Helper()
	want(t, "start "+name, c.do("POST", path, map[string]any{"name": name, "size": len(file), "zone": "Europe/Paris"}, &u), http.StatusOK)
	return u
}

func send(t *testing.T, c *client, path, id, file string, at int) (p piece) {
	t.Helper()
	want(t, fmt.Sprint("from ", at), c.do("PATCH", fmt.Sprintf("%s/%s?at=%d", path, id, at), file[at:], &p), http.StatusOK)
	return p
}

func TestJourneyVideos(t *testing.T) {
	w, ana, _, docs := tripThere(t)
	photos := strings.TrimSuffix(docs, "/documents") + "/photos"
	path := strings.TrimSuffix(docs, "/documents") + "/videos"
	id := strings.Split(docs, "/")[5]
	asAna, asBo := w.pass("sub-ana", true), w.pass("sub-bo", true)
	files := func() int {
		left, _ := filepath.Glob(filepath.Join(w.app.dataDir, "files", "*"))
		return len(left)
	}
	exec := func(query string) {
		t.Helper()
		db, err := sql.Open("sqlite", w.app.path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err := db.ExecContext(t.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	sweep := func() {
		t.Helper()
		if err := w.app.sweep(t.Context()); err != nil {
			t.Fatal(err)
		}
	}

	var l videoList
	want(t, "a viewer's list", asBo.do("GET", photos, nil, &l), http.StatusOK)
	if l.Uploads != nil {
		t.Errorf("a viewer may send some: %+v", l)
	}
	want(t, "a viewer starts", asBo.do("POST", path, map[string]any{"name": "a.mp4", "size": 9}, nil), http.StatusForbidden, "forbidden_role")
	w.there(func(s *spaces.Service) error { return s.SetMember(t.Context(), "sub-ana", id, "sub-bo", spaces.Editor) })

	// In pieces, one of them cut, and started again by who closed the app: it goes on.
	video := clip(t, "android.mp4")
	u := start(t, asAna, path, "VID_1.mp4", video)
	if sharedOf(t, ana)[0].Waiting {
		t.Error("a video on its way doesn't use the space here")
	}
	var p piece
	want(t, "a piece", asAna.do("PATCH", path+"/"+u.ID+"?at=0", video[:1000], &p), http.StatusOK)
	if p.Sent != 1000 || p.Photo != nil {
		t.Errorf("a piece %+v", p)
	}
	want(t, "its picture", asAna.do("PUT", path+"/"+u.ID+"/thumb", jpegOf(t, 90), nil), http.StatusNoContent)
	want(t, "no picture", asAna.do("PUT", path+"/"+u.ID+"/thumb", "<svg/>", nil), http.StatusBadRequest, "invalid_file")
	want(t, "half a picture", asAna.do("PUT", path+"/"+u.ID+"/thumb", jpegOf(t, 90)[:700], nil), http.StatusBadRequest, "invalid_file")
	want(t, "too large a picture", asAna.do("PUT", path+"/"+u.ID+"/thumb", strings.Repeat("x", 3<<20), nil), http.StatusBadRequest, "file_too_big")
	want(t, "ana's list", asAna.do("GET", photos, nil, &l), http.StatusOK)
	if len(l.Photos) != 0 || l.Uploads == nil || !slices.Equal(*l.Uploads, []upload{{u.ID, "VID_1.mp4", int64(len(video)), 1000}}) {
		t.Errorf("ana's list %+v", l)
	}
	want(t, "bo's list", asBo.do("GET", photos, nil, &l), http.StatusOK)
	if len(*l.Uploads) != 0 {
		t.Errorf("bo sees ana's %+v", l.Uploads)
	}
	if again := start(t, asAna, path, "VID_1.mp4", video); again.ID != u.ID || again.Sent != 1000 {
		t.Errorf("started again %+v", again)
	}
	if p := send(t, asAna, path, u.ID, video, 2000); p.Sent != 1000 || p.Photo != nil {
		t.Errorf("a piece of further on: %+v", p)
	}
	want(t, "bo's piece of ana's", asBo.do("PATCH", path+"/"+u.ID+"?at=1000", "x", nil), http.StatusNotFound, "not_found")
	want(t, "bo's picture of ana's", asBo.do("PUT", path+"/"+u.ID+"/thumb", jpegOf(t, 9), nil), http.StatusNotFound, "not_found")
	want(t, "bo forgets ana's", asBo.do("DELETE", path+"/"+u.ID, nil, nil), http.StatusNotFound, "not_found")
	want(t, "from nowhere", asAna.do("PATCH", path+"/"+u.ID, "x", nil), http.StatusBadRequest)

	p = send(t, asAna, path, u.ID, video+"and more", 1000)
	if p.Sent != int64(len(video)) || p.Photo == nil || p.Photo.ID != u.ID || p.Photo.Video == nil || p.Photo.Video.Seconds != 3 ||
		p.Photo.Video.Size != int64(len(video)) || p.Photo.TakenAt != "2027-06-12T12:48:00" || p.Photo.Width != 180 || p.Photo.Height != 320 || !p.Photo.CanDelete {
		t.Fatalf("whole %+v, %+v", p, p.Photo)
	}
	if p = send(t, asAna, path, u.ID, video, len(video)); p.Photo == nil || p.Photo.ID != u.ID {
		t.Errorf("its answer lost, asked again: %+v", p)
	}
	l = videoList{}
	want(t, "the album", asBo.do("GET", photos, nil, &l), http.StatusOK)
	if len(l.Photos) != 1 || l.Photos[0].Video == nil || l.Photos[0].CanDelete {
		t.Errorf("the album %+v", l)
	}
	sweep() // takes nothing that is kept
	if files() != 2 {
		t.Errorf("%d files", files())
	}

	// Read from where it is asked.
	req, err := http.NewRequestWithContext(t.Context(), "GET", w.app.url+photos+"/"+u.ID+"/file", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Range", "bytes=100-199")
	r, err := w.pass("sub-bo", false).http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	part, _ := io.ReadAll(r.Body)
	_ = r.Body.Close()
	if r.StatusCode != http.StatusPartialContent || string(part) != video[100:200] || r.Header.Get("Content-Type") != "video/mp4" {
		t.Errorf("a part: %d, %d bytes of %q", r.StatusCode, len(part), r.Header.Get("Content-Type"))
	}
	want(t, "its thumbnail", asBo.do("GET", photos+"/"+u.ID+"/thumb", nil, nil), http.StatusOK)

	// The same one from someone else is that one.
	b := start(t, asBo, path, "copy.mp4", video)
	if p = send(t, asBo, path, b.ID, video, 0); p.Photo == nil || p.Photo.ID != u.ID {
		t.Errorf("the same video %+v", p.Photo)
	}

	// What is no video goes at its first piece, or once whole.
	not := strings.Repeat("no video ", 100)
	b = start(t, asBo, path, "x.mp4", not)
	want(t, "no video", asBo.do("PATCH", path+"/"+b.ID+"?at=0", not[:100], nil), http.StatusBadRequest, "invalid_file")
	sound := clip(t, "sound.m4a")
	b = start(t, asBo, path, "sound.mp4", sound)
	want(t, "a sound", asBo.do("PATCH", path+"/"+b.ID+"?at=0", sound, nil), http.StatusBadRequest, "invalid_file")
	for what, in := range map[string]map[string]any{"no name": {"size": 9}, "no size": {"name": "a.mp4"}, "a long name": {"name": strings.Repeat("a", 300), "size": 9}} {
		want(t, what, asBo.do("POST", path, in, nil), http.StatusBadRequest)
	}
	want(t, "no body", asBo.do("POST", path, "{", nil), http.StatusBadRequest)
	want(t, "over 2 GB", asBo.do("POST", path, map[string]any{"name": "a.mp4", "size": 2<<30 + 1}, nil), http.StatusBadRequest, "file_too_big")

	// Forgotten, or not finished within its time, it goes.
	b = start(t, asBo, path, "b.mp4", video)
	send(t, asBo, path, b.ID, video[:500], 0)
	want(t, "forget it", asBo.do("DELETE", path+"/"+b.ID, nil, nil), http.StatusNoContent)
	b = start(t, asBo, path, "c.mp4", video)
	send(t, asBo, path, b.ID, video[:500], 0)
	sweep()
	if files() != 3 {
		t.Errorf("one kept, one on its way: %d files", files())
	}
	exec("UPDATE loose_files SET due_at = datetime('now', '-1 minute')")
	sweep()
	l = videoList{}
	want(t, "after a week", asBo.do("GET", photos, nil, &l), http.StatusOK)
	if files() != 2 || len(*l.Uploads) != 0 || len(l.Photos) != 1 {
		t.Errorf("after a week %+v, %d files", l, files())
	}
	want(t, "a piece after", asBo.do("PATCH", path+"/"+b.ID+"?at=500", video[500:], nil), http.StatusNotFound, "not_found")

	for _, r := range [][2]string{{"POST", path}, {"PATCH", path + "/" + u.ID + "?at=0"}, {"PUT", path + "/" + u.ID + "/thumb"}, {"DELETE", path + "/" + u.ID}} {
		want(t, "a pass to read, "+r[0], w.pass("sub-ana", false).do(r[0], r[1], nil, nil), http.StatusForbidden, "read_only_pass")
		want(t, "not in it, "+r[0], w.pass("sub-cy", true).do(r[0], r[1], nil, nil), http.StatusNotFound, "not_found")
		want(t, "a session, "+r[0], ana.do(r[0], r[1], nil, nil), http.StatusUnauthorized, "signed_out")
	}

	want(t, "delete", asAna.do("DELETE", photos+"/"+u.ID, nil, nil), http.StatusNoContent)
	sweep()
	if files() != 0 {
		t.Errorf("deleted, %d files", files())
	}
}

// With a bucket, a video comes to the disk and moves once whole; it can be watched all along.
func TestJourneyVideosS3(t *testing.T) {
	b := s3test.New(t)
	k := clienttest.NewKipitid(t, "kipitdocs", oidcSecret)
	w := connectTo(t, k, newTestAppWith(t, func(c *config.Config) {
		withOIDC(k.Provider, false)(c)
		c.S3 = &config.S3{Endpoint: b.URL, Bucket: "docs", AccessKeyID: "id", SecretAccessKey: "secret", Region: "us-east-1"}
	}))
	w.signIn("sub-ana", "Ana")
	w.pull()
	var id string
	w.there(func(s *spaces.Service) (err error) {
		id, err = s.Create(t.Context(), "sub-ana", spaces.Space{Name: "Vercors", Kind: spaces.Trip})
		return err
	})
	ana, video := w.pass("sub-ana", true), clip(t, "iphone.mov")
	space := "/api/world/v1/spaces/" + id
	u := start(t, ana, space+"/videos", "IMG_1.MOV", video)
	send(t, ana, space+"/videos", u.ID, video[:1000], 0)
	want(t, "its picture", ana.do("PUT", space+"/videos/"+u.ID+"/thumb", jpegOf(t, 90), nil), http.StatusNoContent)
	if got := b.Keys(); len(got) != 0 {
		t.Errorf("in the bucket before it is whole: %v", got)
	}
	b.Down(true)
	send(t, ana, space+"/videos", u.ID, video, 1000)
	if w.app.settle(t.Context()) == nil {
		t.Error("moved to a bucket that is down")
	}
	watch := func(when string) {
		t.Helper()
		if r := ana.do("GET", space+"/photos/"+u.ID+"/file", nil, nil); r.status != http.StatusOK || string(r.body) != video {
			t.Errorf("%s: %d, %d bytes", when, r.status, len(r.body))
		}
		want(t, "its thumbnail, "+when, ana.do("GET", space+"/photos/"+u.ID+"/thumb", nil, nil), http.StatusOK)
	}
	watch("before it moved")
	b.Down(false)
	for range 2 {
		if err := w.app.settle(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	left, _ := filepath.Glob(filepath.Join(w.app.dataDir, "files", "*"))
	if got := b.Keys(); !slices.Equal(got, []string{"files/" + u.ID, "files/" + u.ID + ".thumb"}) || len(left) != 0 {
		t.Errorf("bucket %v, disk %v", got, left)
	}
	watch("moved")
	want(t, "delete", ana.do("DELETE", space+"/photos/"+u.ID, nil, nil), http.StatusNoContent)
	if err := w.app.sweep(t.Context()); err != nil || len(b.Keys()) != 0 {
		t.Errorf("deleted: %v, %v", b.Keys(), err)
	}
}
