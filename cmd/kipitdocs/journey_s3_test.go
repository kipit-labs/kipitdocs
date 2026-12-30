package main

import (
	"net/http"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kipit-labs/kipitdocs/internal/config"
	"github.com/kipit-labs/kipitdocs/internal/domain"
	"github.com/kipit-labs/kipitdocs/internal/infrastructure/files/s3test"
)

// A bucket turned on takes the new documents' files; those of before stay on the disk and still show. Down, it fails
// what needs it, and no document is given up on: read again once it is back, it is read.
func TestJourneyS3(t *testing.T) {
	before := newTestApp(t)
	ana := before.setUp(t)
	old := addDocument(t, ana, "old.pdf", "from before")
	if err := before.read(t.Context()); err != nil {
		t.Fatal(err)
	}

	b := s3test.New(t)
	app := before.restarted(t, func(c *config.Config) {
		c.DataDir = before.dataDir
		c.S3 = &config.S3{Endpoint: b.URL, Bucket: "docs", AccessKeyID: "id", SecretAccessKey: "secret", Region: "us-east-1"}
	})
	ana.base = app.url
	onDisk := func() int {
		left, _ := filepath.Glob(filepath.Join(app.dataDir, "files", "*"))
		return len(left)
	}
	file := func(id string) string { return "/api/documents/" + id + "/file" }

	water := addDocument(t, ana, "water.pdf", "water bill")
	if err := app.read(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := b.Keys(); !slices.Equal(got, []string{"files/" + water, "files/" + water + ".thumb"}) || onDisk() != 2 {
		t.Errorf("bucket %v, %d files on the disk", got, onDisk())
	}
	for id, text := range map[string]string{old: "from before", water: "water bill"} {
		if r := ana.do("GET", file(id), nil, nil); r.status != http.StatusOK || r.String() != "%PDF-1.7\n"+text {
			t.Errorf("%s: %d %q", text, r.status, r)
		}
		if r := ana.do("GET", "/api/documents/"+id+"/thumb", nil, nil); r.status != http.StatusOK || r.String() != "small" {
			t.Errorf("thumbnail of %s: %d %q", text, r.status, r)
		}
	}
	bob := app.join(t, ana, "bob@kipitdocs.test", "Bob")
	want(t, "someone else's", bob.do("GET", file(water), nil, nil), http.StatusNotFound)

	// Shown before, a thumbnail is not asked of the bucket again, and is still its owner's alone.
	again := func(c *client) int {
		req, err := http.NewRequestWithContext(t.Context(), "GET", c.base+"/api/documents/"+water+"/thumb", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("If-None-Match", `"`+water+`-thumb"`)
		res, err := c.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res.StatusCode
	}

	b.Down(true)
	if own, other := again(ana), again(bob); own != http.StatusNotModified || other != http.StatusNotFound {
		t.Errorf("a thumbnail shown before, down: %d, someone else's: %d", own, other)
	}
	want(t, "add, down", ana.do("POST", "/api/documents?name=x.pdf", "%PDF-1.7\nx", nil), http.StatusInternalServerError)
	want(t, "see, down", ana.do("GET", file(water), nil, nil), http.StatusInternalServerError)
	want(t, "one from before, down", ana.do("GET", file(old), nil, nil), http.StatusOK)
	want(t, "read again, down", ana.do("POST", "/api/documents/"+water+"/read", nil, nil), http.StatusNoContent)
	if err := app.read(t.Context()); err == nil {
		t.Error("read without its file")
	}
	var d domain.Document
	want(t, "still waiting", ana.do("GET", "/api/documents/"+water, nil, &d), http.StatusOK)
	if d.Status != domain.Waiting || d.Text != "water bill" {
		t.Errorf("with the bucket down: %+v", d)
	}
	b.Down(false)
	if err := app.read(t.Context()); err != nil {
		t.Fatal(err)
	}
	want(t, "read", ana.do("GET", "/api/documents/"+water, nil, &d), http.StatusOK)
	if d.Status != domain.Read {
		t.Errorf("once it is back: %+v", d)
	}

	for _, id := range []string{old, water} {
		want(t, "to the trash", ana.do("DELETE", "/api/documents/"+id, nil, nil), http.StatusNoContent)
	}
	want(t, "for good", ana.do("DELETE", "/api/trash", nil, nil), http.StatusNoContent)
	if err := app.sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(b.Keys()) != 0 || onDisk() != 0 {
		t.Errorf("left: bucket %v, %d files on the disk", b.Keys(), onDisk())
	}
}

// A document whose file is gone, its bucket turned off say, can't be read again, and keeps what was read.
func TestJourneyFileGone(t *testing.T) {
	b := s3test.New(t)
	in := newTestAppWith(t, func(c *config.Config) {
		c.S3 = &config.S3{Endpoint: b.URL, Bucket: "docs", AccessKeyID: "id", SecretAccessKey: "secret", Region: "us-east-1"}
	})
	ana := in.setUp(t)
	id := addDocument(t, ana, "water.pdf", "water bill")
	if err := in.read(t.Context()); err != nil {
		t.Fatal(err)
	}
	app := in.restarted(t, func(*config.Config) {})
	ana.base = app.url
	want(t, "its file", ana.do("GET", "/api/documents/"+id+"/file", nil, nil), http.StatusNotFound)
	want(t, "read again", ana.do("POST", "/api/documents/"+id+"/read", nil, nil), http.StatusNoContent)
	if err := app.read(t.Context()); err != nil {
		t.Fatal(err)
	}
	var d domain.Document
	want(t, "the document", ana.do("GET", "/api/documents/"+id, nil, &d), http.StatusOK)
	if d.Status != domain.Failed || d.Text != "water bill" || d.Pages != 1 {
		t.Errorf("without its file: %+v", d)
	}
}
