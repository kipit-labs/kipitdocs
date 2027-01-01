package main

// A trip's photos, which another kipit app adds and shows.

import (
	"bytes"
	"database/sql"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/social/spaces"
)

type photoList struct {
	CanAdd bool
	More   bool
	Photos []photoSeen
}

type photoSeen struct {
	ID, TakenAt          string
	By                   *struct{ Kipitid, Name string }
	Width, Height, Likes int
	Liked, CanDelete     bool
}

// jpegOf is a photo of one grey.
func jpegOf(t *testing.T, grey uint8) string {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, 800, 600))
	for i := range img.Pix {
		img.Pix[i] = grey
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestJourneyPhotos(t *testing.T) {
	w, ana, _, docs := tripThere(t)
	path := strings.TrimSuffix(docs, "/documents") + "/photos"
	id := strings.Split(docs, "/")[5]
	w.there(func(s *spaces.Service) error { return s.SetMember(t.Context(), "sub-ana", id, "sub-bo", spaces.Editor) })
	asAna, asBo := w.pass("sub-ana", true), w.pass("sub-bo", true)

	var l photoList
	want(t, "before any", asAna.do("GET", path, nil, &l), http.StatusOK)
	if len(l.Photos) != 0 || !l.CanAdd || !sharedOf(t, ana)[0].Waiting {
		t.Fatalf("before any %+v", l)
	}
	var a, again, b photoSeen
	want(t, "add", asAna.do("POST", path, jpegOf(t, 10), &a), http.StatusCreated)
	want(t, "the same", asBo.do("POST", path, jpegOf(t, 10), &again), http.StatusCreated)
	want(t, "bo's", asBo.do("POST", path, jpegOf(t, 200), &b), http.StatusCreated)
	if a.ID == "" || again.ID != a.ID || a.Width != 800 || a.Height != 600 || a.By == nil || a.By.Kipitid != "sub-ana" || !a.CanDelete || again.By.Kipitid != "sub-ana" {
		t.Errorf("added %+v, again %+v", a, again)
	}
	// Waiting, kipitid's sync could delete the space for another, and the photos with it.
	if sharedOf(t, ana)[0].Waiting {
		t.Error("a photo doesn't use the space here")
	}
	for what, file := range map[string]string{"a PDF": "%PDF-1.7\nx", "text": "hello", "half a photo": jpegOf(t, 30)[:400]} {
		want(t, what, asAna.do("POST", path, file, nil), http.StatusBadRequest, "invalid_file")
	}

	// They are no documents.
	var ds struct{ Documents []struct{ ID string } }
	want(t, "documents", w.pass("sub-ana", false).do("GET", docs, nil, &ds), http.StatusOK)
	if len(ds.Documents) != 0 {
		t.Errorf("documents %+v", ds)
	}
	want(t, "read as a document", w.pass("sub-ana", false).do("GET", docs+"/"+a.ID, nil, nil), http.StatusNotFound, "not_found")
	want(t, "opened as one", ana.do("GET", "/api/documents/"+a.ID+"/file", nil, nil), http.StatusNotFound, "not_found")

	for what, size := range map[string]image.Point{"file": {X: 800, Y: 600}, "thumb": {X: 480, Y: 360}} {
		r, err := w.pass("sub-bo", false).http.Get(w.app.url + path + "/" + a.ID + "/" + what)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(r.Body)
		_ = r.Body.Close()
		if c, err := jpeg.DecodeConfig(bytes.NewReader(raw)); err != nil || c.Width != size.X || c.Height != size.Y || r.Header.Get("Content-Type") != "image/jpeg" {
			t.Errorf("%s: %+v, %v", what, c, err)
		}
	}

	want(t, "like", asBo.do("PUT", path+"/"+a.ID+"/like", nil, nil), http.StatusNoContent)
	want(t, "like again", asBo.do("PUT", path+"/"+a.ID+"/like", nil, nil), http.StatusNoContent)
	want(t, "bo's list", asBo.do("GET", path, nil, &l), http.StatusOK)
	if len(l.Photos) != 2 || l.More || l.Photos[0].ID != a.ID || l.Photos[0].Likes != 1 || !l.Photos[0].Liked || l.Photos[0].CanDelete || !l.Photos[1].CanDelete {
		t.Errorf("bo's list %+v", l)
	}
	want(t, "not anymore", asBo.do("DELETE", path+"/"+a.ID+"/like", nil, nil), http.StatusNoContent)
	want(t, "ana's list", asAna.do("GET", path, nil, &l), http.StatusOK)
	if l.Photos[0].Likes != 0 || l.Photos[0].Liked || !l.Photos[1].CanDelete {
		t.Errorf("ana's list %+v", l)
	}

	// Who added it deletes it, and the space's owner any.
	want(t, "bo deletes ana's", asBo.do("DELETE", path+"/"+a.ID, nil, nil), http.StatusForbidden, "forbidden_role")
	want(t, "ana deletes bo's", asAna.do("DELETE", path+"/"+b.ID, nil, nil), http.StatusNoContent)
	want(t, "gone", asAna.do("GET", path+"/"+b.ID+"/thumb", nil, nil), http.StatusNotFound, "not_found")
	if err := w.app.sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(w.app.dataDir, "files", "*")); len(left) != 2 {
		t.Errorf("files left %v", left)
	}

	// Who only looks likes, and no more.
	w.there(func(s *spaces.Service) error { return s.SetMember(t.Context(), "sub-ana", id, "sub-bo", spaces.Viewer) })
	want(t, "a viewer likes", asBo.do("PUT", path+"/"+a.ID+"/like", nil, nil), http.StatusNoContent)
	want(t, "a viewer adds", asBo.do("POST", path, jpegOf(t, 60), nil), http.StatusForbidden, "forbidden_role")
	want(t, "a viewer deletes", asBo.do("DELETE", path+"/"+a.ID, nil, nil), http.StatusForbidden, "forbidden_role")
	for _, r := range []struct{ method, path string }{{"POST", path}, {"PUT", path + "/" + a.ID + "/like"}, {"DELETE", path + "/" + a.ID + "/like"}, {"DELETE", path + "/" + a.ID}} {
		want(t, "a pass to read, "+r.method, w.pass("sub-ana", false).do(r.method, r.path, nil, nil), http.StatusForbidden, "read_only_pass")
	}
	for _, r := range []struct{ method, path string }{{"GET", path}, {"GET", path + "/" + a.ID + "/file"}, {"GET", path + "/" + a.ID + "/thumb"}, {"PUT", path + "/" + a.ID + "/like"}, {"DELETE", path + "/" + a.ID}} {
		want(t, "not in it, "+r.method, w.pass("sub-cy", true).do(r.method, r.path, nil, nil), http.StatusNotFound, "not_found")
		want(t, "a session, "+r.method, ana.do(r.method, r.path, nil, nil), http.StatusUnauthorized, "signed_out")
	}
}

// A document that turns out to be a photo is one, and no document any more unless it was there before.
func TestJourneyPaperPhoto(t *testing.T) {
	w, ana, _, docs := tripThere(t)
	id := strings.Split(docs, "/")[5]
	w.there(func(s *spaces.Service) error { return s.SetMember(t.Context(), "sub-ana", id, "sub-bo", spaces.Editor) })
	asAna, asBo := w.pass("sub-ana", true), w.pass("sub-bo", true)
	var d struct{ ID string }
	want(t, "add", asAna.do("POST", docs+"?name=IMG_1.jpg", jpegOf(t, 10), &d), http.StatusCreated)
	there := func(what string, n int) {
		t.Helper()
		var ds struct{ Documents []struct{ ID string } }
		want(t, what, asAna.do("GET", docs, nil, &ds), http.StatusOK)
		if len(ds.Documents) != n {
			t.Errorf("%s: %d documents, want %d", what, len(ds.Documents), n)
		}
	}

	want(t, "to read only", w.pass("sub-ana", false).do("POST", docs+"/"+d.ID+"/photo", nil, nil), http.StatusForbidden, "read_only_pass")
	want(t, "not in it", w.pass("sub-cy", true).do("POST", docs+"/"+d.ID+"/photo", nil, nil), http.StatusNotFound, "not_found")
	var p photoSeen
	want(t, "bo says it is a photo", asBo.do("POST", docs+"/"+d.ID+"/photo", nil, &p), http.StatusCreated)
	there("ana's own stays", 1)
	want(t, "ana says so", asAna.do("POST", docs+"/"+d.ID+"/photo", nil, &p), http.StatusCreated)
	if p.Width != 800 || p.By == nil || p.By.Kipitid != "sub-bo" {
		t.Errorf("the photo %+v", p)
	}
	there("it is a photo", 0)
	want(t, "in the trash", ana.do("GET", "/api/documents/"+d.ID, nil, nil), http.StatusOK)
	want(t, "once more", asAna.do("POST", docs+"/"+d.ID+"/photo", nil, nil), http.StatusNotFound, "not_found")

	want(t, "add one of old", asAna.do("POST", docs+"?name=IMG_2.jpg", jpegOf(t, 90), &d), http.StatusCreated)
	db, err := sql.Open("sqlite", w.app.path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(t.Context(), "UPDATE documents SET created_at = datetime('now', '-2 hours') WHERE id = ?", d.ID); err != nil {
		t.Fatal(err)
	}
	want(t, "the old one too", asAna.do("POST", docs+"/"+d.ID+"/photo", nil, nil), http.StatusCreated)
	there("one of old stays", 1)
}
