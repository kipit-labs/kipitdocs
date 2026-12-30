package main

import (
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

// A document deleted waits in the trash, out of everything else, and comes back whole; past its time it is gone.
func TestJourneyTrash(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	ana := app.join(t, adm, "ana@kipitdocs.test", "Ana")
	id := addDocument(t, ana, "water.pdf", "Le 14/11/2026, eau")
	want(t, "tag it", ana.do("PATCH", "/api/documents/"+id, map[string]any{"tags": []string{"Home"}}, nil), http.StatusOK)

	want(t, "restore one kept", ana.do("POST", "/api/documents/"+id+"/restore", nil, nil), http.StatusNotFound, "not_found")
	want(t, "delete one kept for good", ana.do("DELETE", "/api/trash/"+id, nil, nil), http.StatusNotFound, "not_found")
	want(t, "delete", ana.do("DELETE", "/api/documents/"+id, nil, nil), http.StatusNoContent)
	want(t, "delete again", ana.do("DELETE", "/api/documents/"+id, nil, nil), http.StatusNotFound, "not_found")
	if err := app.read(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{"", "q=eau", "q=water", "tag=Home", "view=to-sort"} {
		if got := found(t, ana, query); len(got) != 0 {
			t.Errorf("%q finds %q", query, got)
		}
	}
	if r := ana.do("GET", "/api/tags", nil, nil); r.String() != "[]\n" {
		t.Errorf("tags %s", r)
	}
	var d domain.Document
	ana.do("GET", "/api/documents/"+id, nil, &d)
	if d.DeletedAt == nil {
		t.Errorf("in the trash: %+v", d)
	}

	want(t, "someone else restores it", adm.do("POST", "/api/documents/"+id+"/restore", nil, nil), http.StatusNotFound, "not_found")
	want(t, "someone else deletes it", adm.do("DELETE", "/api/trash/"+id, nil, nil), http.StatusNotFound, "not_found")
	want(t, "someone else empties theirs", adm.do("DELETE", "/api/trash", nil, nil), http.StatusNoContent)
	want(t, "restore", ana.do("POST", "/api/documents/"+id+"/restore", nil, nil), http.StatusNoContent)
	if err := app.read(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := found(t, ana, "q=eau&tag=Home"); !slices.Equal(got, []string{"water"}) {
		t.Errorf("restored: %q", got)
	}

	// The same file added again is the one in the trash.
	want(t, "delete", ana.do("DELETE", "/api/documents/"+id, nil, nil), http.StatusNoContent)
	if again := addDocument(t, ana, "again.pdf", "Le 14/11/2026, eau"); again != id {
		t.Errorf("added again as %s, not %s", again, id)
	}

	want(t, "delete", ana.do("DELETE", "/api/documents/"+id, nil, nil), http.StatusNoContent)
	if err := app.sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := found(t, ana, "view=trash"); len(got) != 1 {
		t.Errorf("swept too early: %q", got)
	}
	if err := app.st.PurgeTrash(t.Context(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := app.sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(app.dataDir, "files", "*")); len(left) != 0 {
		t.Errorf("files left: %v", left)
	}
}

// A document without a tag or a date is to sort, until it has both or is wanted as it is.
func TestJourneyToSort(t *testing.T) {
	app := newTestApp(t)
	ana := app.join(t, app.setUp(t), "ana@kipitdocs.test", "Ana")
	dated := addDocument(t, ana, "dated.pdf", "Le 14/11/2026")
	manual := addDocument(t, ana, "manual.pdf", "Press the button")
	counts := func(toSort int) {
		t.Helper()
		if r := ana.do("GET", "/api/documents/counts", nil, nil); r.String() != fmt.Sprintf(`{"toSort":%d,"waiting":0}`+"\n", toSort) {
			t.Errorf("counts %s, want %d", r, toSort)
		}
	}
	if err := app.read(t.Context()); err != nil {
		t.Fatal(err)
	}
	counts(2)
	want(t, "tag", ana.do("PATCH", "/api/documents/"+dated, map[string]any{"tags": []string{"Home"}}, nil), http.StatusOK)
	if got := found(t, ana, "view=to-sort"); !slices.Equal(got, []string{"manual"}) {
		t.Errorf("to sort: %q", got)
	}
	want(t, "as it is", ana.do("PATCH", "/api/documents/"+manual, map[string]any{"sorted": true}, nil), http.StatusOK)
	counts(0)
	if got := found(t, ana, ""); len(got) != 2 {
		t.Errorf("kept: %q", got)
	}
}

// A photo's name gives way to what its text says; a rule tags what is read after it, and what was read before on demand.
func TestJourneyTitlesAndRules(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	ana := app.join(t, adm, "ana@kipitdocs.test", "Ana")
	read := func() {
		t.Helper()
		if err := app.read(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	before := addDocument(t, ana, "IMG_0001.pdf", "Société des Eaux\nObjet : facture")
	addDocument(t, ana, "My notes.pdf", "Eaux des sociétés\nObjet : facture")
	addDocument(t, adm, "other.pdf", "Société des eaux")
	read()
	if got := found(t, ana, "q=facture"); !slices.Contains(got, "Société des Eaux, facture") || !slices.Contains(got, "My notes") {
		t.Errorf("titles %q", got)
	}

	for _, bad := range []map[string]string{{"text": " € ", "tag": "Home"}, {"text": "eau", "tag": " "}} {
		want(t, fmt.Sprint(bad), ana.do("POST", "/api/tag-rules", bad, nil), http.StatusBadRequest, "invalid_tag_rule")
	}
	rule := map[string]string{"text": `SOCIETE  "des" eaux`, "tag": "Water"}
	want(t, "add a rule", ana.do("POST", "/api/tag-rules", rule, nil), http.StatusNoContent)
	want(t, "add it again", ana.do("POST", "/api/tag-rules", rule, nil), http.StatusNoContent)
	var rules []domain.TagRule
	ana.do("GET", "/api/tag-rules", nil, &rules)
	if len(rules) != 1 || rules[0].Missing != 1 {
		t.Fatalf("rules %+v", rules)
	}
	addDocument(t, ana, "after.pdf", "la société\ndes eaux, encore")
	read()
	if got := found(t, ana, "tag=Water"); !slices.Equal(got, []string{"after"}) {
		t.Errorf("tagged as read: %q", got)
	}

	path := "/api/tag-rules/" + rules[0].ID
	want(t, "someone else applies it", adm.do("POST", path+"/apply", nil, nil), http.StatusNotFound, "not_found")
	want(t, "someone else deletes it", adm.do("DELETE", path, nil, nil), http.StatusNotFound, "not_found")
	want(t, "apply", ana.do("POST", path+"/apply", nil, nil), http.StatusNoContent)
	var d domain.Document
	if ana.do("GET", "/api/documents/"+before, nil, &d); !slices.Equal(d.Tags, []string{"Water"}) {
		t.Errorf("applied to the past: %q", d.Tags)
	}
	if got := found(t, adm, "tag=Water"); len(got) != 0 {
		t.Errorf("someone else's tagged: %q", got)
	}
	want(t, "delete the rule", ana.do("DELETE", path, nil, nil), http.StatusNoContent)
	if got := found(t, ana, "tag=Water"); len(got) != 2 {
		t.Errorf("tags stay without the rule: %q", got)
	}
}
