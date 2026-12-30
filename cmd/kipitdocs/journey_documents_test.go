package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

// plainReader stands in for poppler and tesseract, which have their own tests: a file's text is what follows its
// header, its thumbnail "small"; one saying "broken" can't be read, and has none.
type plainReader struct{}

func (plainReader) Read(_ context.Context, path, _ string) (domain.Reading, error) {
	b, err := os.ReadFile(path)
	text := strings.TrimPrefix(string(b), "%PDF-1.7\n")
	if strings.Contains(text, "broken") {
		return domain.Reading{}, errors.New("broken")
	}
	return domain.Reading{Text: text, Pages: 1, Thumb: []byte("small")}, err
}

// addDocument sends a PDF holding text and returns its id.
func addDocument(t *testing.T, c *client, name, text string) string {
	t.Helper()
	var d struct{ ID string }
	want(t, "add "+name, c.do("POST", "/api/documents?name="+url.QueryEscape(name), "%PDF-1.7\n"+text, &d), http.StatusCreated)
	return d.ID
}

type documentPage struct {
	Documents []domain.Document
	Next      int
}

// found are the titles c finds with query, in order.
func found(t *testing.T, c *client, query string) []string {
	t.Helper()
	var p documentPage
	want(t, query, c.do("GET", "/api/documents?"+query, nil, &p), http.StatusOK)
	out := []string{}
	for _, d := range p.Documents {
		out = append(out, d.Title)
	}
	return out
}

// Papers go in, are read, dated, found by their words, tagged, changed and deleted, their file with them.
func TestJourneyDocuments(t *testing.T) {
	app := newTestApp(t)
	ana := app.join(t, app.setUp(t), "ana@kipitdocs.test", "Ana")
	water := addDocument(t, ana, "Facture_eau.pdf", "Grenoble, le 14 novembre 2026. Montant réglé : 196,78 €")
	bank := addDocument(t, ana, "relevé.pdf", "Banque. Relevé du 02/10/2026")
	broken := addDocument(t, ana, "old.pdf", "broken")
	if err := app.read(t.Context()); err != nil {
		t.Fatal(err)
	}

	var d domain.Document
	want(t, "read", ana.do("GET", "/api/documents/"+water, nil, &d), http.StatusOK)
	if d.Title != "Facture eau" || d.Status != domain.Read || d.Date != "2026-11-14" || d.Pages != 1 || !strings.Contains(d.Text, "196,78") {
		t.Errorf("the water bill = %+v", d)
	}
	want(t, "unreadable", ana.do("GET", "/api/documents/"+broken, nil, &d), http.StatusOK)
	if d.Status != domain.Failed {
		t.Errorf("the broken one is %s", d.Status)
	}
	want(t, "read again", ana.do("POST", "/api/documents/"+broken+"/read", nil, nil), http.StatusNoContent)

	for query, want := range map[string][]string{
		"":                       {"old", "Facture eau", "relevé"}, // the latest first: the undated one came today
		"q=regle":                {"Facture eau"},                  // no accent, no matter
		"q=GRENOB":               {"Facture eau"},                  // the start of a word
		"q=releve":               {"relevé"},
		"q=196%2C78":             {"Facture eau"},
		"q=facture+banque":       {}, // every word
		"q=%22+OR+NEAR(*+title:": {}, // nothing of a search is an operator
		"q=%E2%82%AC":            {},
		"tag=Maison":             {},
	} {
		if got := found(t, ana, query); !slices.Equal(got, want) {
			t.Errorf("%q finds %q, want %q", query, got, want)
		}
	}
	var p documentPage
	ana.do("GET", "/api/documents?q=regle", nil, &p)
	if s := p.Documents[0].Snippet; !strings.Contains(s, "\x02réglé\x03") {
		t.Errorf("snippet %q", s)
	}

	file := ana.do("GET", "/api/documents/"+water+"/file", nil, nil)
	if file.header.Get("Content-Type") != "application/pdf" || !strings.HasPrefix(file.String(), "%PDF-1.7\nGrenoble") {
		t.Errorf("the file: %v %q", file.header, file)
	}
	thumb := ana.do("GET", "/api/documents/"+water+"/thumb", nil, nil)
	if !p.Documents[0].Thumb || thumb.header.Get("Content-Type") != "image/jpeg" || thumb.String() != "small" {
		t.Errorf("the thumbnail: %v %v %q", p.Documents[0].Thumb, thumb.header, thumb)
	}
	want(t, "no thumbnail", ana.do("GET", "/api/documents/"+broken+"/thumb", nil, nil), http.StatusNotFound, "not_found")
	want(t, "the same file again", ana.do("POST", "/api/documents?name=again.pdf", "%PDF-1.7\nBanque. Relevé du 02/10/2026", nil),
		http.StatusConflict, "duplicate_document")
	want(t, "a web page", ana.do("POST", "/api/documents?name=x.pdf", "<html>", nil), http.StatusBadRequest, "invalid_file")
	want(t, "nothing", ana.do("POST", "/api/documents?name=x.pdf", "", nil), http.StatusBadRequest, "invalid_file")

	edit := func(what string, body map[string]any, status int, code ...string) {
		t.Helper()
		want(t, what, ana.do("PATCH", "/api/documents/"+water, body, nil), status, code...)
	}
	edit("edit", map[string]any{"title": " Eau 2026 ", "date": "2026-11-15", "tags": []string{"Maison", " maison ", "à  payer"}}, http.StatusOK)
	edit("no title", map[string]any{"title": " "}, http.StatusBadRequest, "invalid_title")
	edit("no such day", map[string]any{"date": "2026-02-31"}, http.StatusBadRequest, "invalid_date")
	edit("an empty tag", map[string]any{"tags": []string{""}}, http.StatusBadRequest, "invalid_tags")
	if got := found(t, ana, "tag=Maison&q=eau"); !slices.Equal(got, []string{"Eau 2026"}) {
		t.Errorf("by its tag and new title: %q", got)
	}
	if got := found(t, ana, "q=facture"); len(got) != 0 {
		t.Errorf("by its old title: %q", got)
	}
	// Read again, it keeps the date typed.
	want(t, "read again", ana.do("POST", "/api/documents/"+water+"/read", nil, nil), http.StatusNoContent)
	if err := app.read(t.Context()); err != nil {
		t.Fatal(err)
	}
	ana.do("GET", "/api/documents/"+water, nil, &d)
	if d.Date != "2026-11-15" || !slices.Equal(d.Tags, []string{"Maison", "à payer"}) || d.Status != domain.Read {
		t.Errorf("edited, then read again: %+v", d)
	}
	if r := ana.do("GET", "/api/tags", nil, nil); r.String() != `[{"name":"Maison","count":1},{"name":"à payer","count":1}]`+"\n" {
		t.Errorf("tags %s", r)
	}

	want(t, "delete", ana.do("DELETE", "/api/documents/"+bank, nil, nil), http.StatusNoContent)
	if got := found(t, ana, "view=trash"); !slices.Equal(got, []string{"relevé"}) {
		t.Errorf("in the trash: %q", got)
	}
	if got := found(t, ana, "q=banque"); len(got) != 0 {
		t.Errorf("deleted, still found: %q", got)
	}
	want(t, "empty the trash", ana.do("DELETE", "/api/trash", nil, nil), http.StatusNoContent)
	want(t, "gone", ana.do("GET", "/api/documents/"+bank, nil, nil), http.StatusNotFound, "not_found")
	if err := app.sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	left, _ := filepath.Glob(filepath.Join(app.dataDir, "files", "*"))
	if slices.Sort(left); len(left) != 3 || filepath.Base(left[0]) != water || filepath.Base(left[1]) != water+".thumb" || filepath.Base(left[2]) != broken {
		t.Errorf("files left: %v", left)
	}

	// An account deleted takes its files along.
	want(t, "delete the account", ana.do("DELETE", "/api/me", map[string]string{"password": password}, nil), http.StatusNoContent)
	if err := app.sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(app.dataDir, "files", "*")); len(left) != 0 {
		t.Errorf("files left after the account: %v", left)
	}
}

// A document is its owner's alone: every route of one answers 404 to anyone else, an admin too, and changes nothing.
func TestDocumentRoutesRefuseOthers(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	ana := app.join(t, adm, "ana@kipitdocs.test", "Ana")
	id := addDocument(t, ana, "secret.pdf", "my salary")
	if err := app.read(t.Context()); err != nil { // it has a thumbnail
		t.Fatal(err)
	}
	for route := range routeAccess {
		// One not in the trash can't be restored by its owner either: TestJourneyTrash.
		if method, pattern := split(route); strings.HasPrefix(pattern, "/api/documents/{id}") && !strings.HasSuffix(pattern, "/restore") {
			want(t, route, adm.do(method, strings.Replace(pattern, "{id}", id, 1), `{"title":"mine"}`, nil), http.StatusNotFound, "not_found")
		}
	}
	if got := found(t, adm, "q=salary"); len(got) != 0 {
		t.Errorf("the admin finds %q", got)
	}
	if got := found(t, ana, ""); !slices.Equal(got, []string{"secret"}) {
		t.Errorf("ana has %q", got)
	}
}

// A long list comes in pages.
func TestDocumentPages(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	for i := range 51 {
		addDocument(t, adm, "d.pdf", strings.Repeat("x", i+1))
	}
	var first, second documentPage
	adm.do("GET", "/api/documents", nil, &first)
	adm.do("GET", "/api/documents?offset=50", nil, &second)
	if len(first.Documents) != 50 || first.Next != 50 || len(second.Documents) != 1 || second.Next != 0 {
		t.Errorf("%d, next %d; then %d, next %d", len(first.Documents), first.Next, len(second.Documents), second.Next)
	}
}
