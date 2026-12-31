package main

// Sharing a document with a friend: what they see of it, what an editor may change, and what ends it.

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

// friends signs Ana, Bo and Cy in; Ana and Bo are friends, Cy only asked Ana.
func friends(t *testing.T) (w *world, ana, bo, cy *client) {
	t.Helper()
	w = connected(t)
	ana, bo, cy = w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo"), w.signIn("sub-cy", "Cy")
	w.befriend("sub-ana", "sub-bo", true)
	w.befriend("sub-cy", "sub-ana", false)
	w.pull()
	return w, ana, bo, cy
}

func (w *world) befriend(a, b string, accepted bool) {
	w.t.Helper()
	if err := w.k.Befriend(a, b, accepted); err != nil {
		w.t.Fatal(err)
	}
}

func as(role string) map[string]string { return map[string]string{"role": role} }

func TestJourneyShareDocument(t *testing.T) {
	w, ana, bo, cy := friends(t)
	id := addDocument(t, ana, "lease.pdf", "Lease of 02/10/2026, rent 900")
	addDocument(t, ana, "salary.pdf", "my salary")
	if err := w.app.read(t.Context()); err != nil {
		t.Fatal(err)
	}
	doc := "/api/documents/" + id
	want(t, "tag", ana.do("PATCH", doc, map[string]any{"tags": []string{"Divorce"}}, nil), http.StatusOK)
	bos, cys := doc+"/shares/"+w.idOf("sub-bo"), doc+"/shares/"+w.idOf("sub-cy")

	want(t, "before", bo.do("GET", doc, nil, nil), http.StatusNotFound, "not_found")
	want(t, "no such role", ana.do("PUT", bos, as("owner"), nil), http.StatusBadRequest, "invalid_role")
	nobody := ana.do("PUT", doc+"/shares/01JNOBODY", as("viewer"), nil)
	want(t, "nobody", nobody, http.StatusBadRequest, "not_friend")
	if r := ana.do("PUT", cys, as("viewer"), nil); r.status != nobody.status || r.String() != nobody.String() {
		t.Errorf("not a friend yet: %d %s", r.status, r)
	}
	want(t, "share", ana.do("PUT", bos, as("viewer"), nil), http.StatusNoContent)
	var shares []domain.Share
	want(t, "shares", ana.do("GET", doc+"/shares", nil, &shares), http.StatusOK)
	if len(shares) != 1 || shares[0].User.Name != "Bo" || shares[0].Role != domain.Viewer {
		t.Errorf("shares = %+v", shares)
	}

	// Bo finds it beside his own, never among them, and without Ana's tags.
	if got := found(t, bo, "view=shared&q=rent&tag=Nothing"); !slices.Equal(got, []string{"lease"}) {
		t.Errorf("shared with bo: %q", got)
	}
	if got := found(t, bo, "view=shared&q=salary"); len(got) != 0 {
		t.Errorf("bo finds %q", got)
	}
	for _, query := range []string{"", "view=to-sort", "view=trash", "tag=Divorce"} {
		if got := found(t, bo, query); len(got) != 0 {
			t.Errorf("bo's own, %q: %q", query, got)
		}
	}
	var d domain.Document
	r := bo.do("GET", doc, nil, &d)
	want(t, "bo reads it", r, http.StatusOK)
	if d.Shared == nil || d.Shared.By.Name != "Ana" || d.Shared.Role != domain.Viewer || !strings.Contains(d.Text, "rent 900") {
		t.Errorf("as bo sees it: %+v", d)
	}
	if list := bo.do("GET", "/api/documents?view=shared", nil, nil); strings.Contains(r.String()+list.String(), "Divorce") {
		t.Errorf("ana's tag shows: %s %s", r, list)
	}
	for _, part := range []string{"/file", "/thumb"} {
		want(t, part, bo.do("GET", doc+part, nil, nil), http.StatusOK)
		want(t, part+" to cy", cy.do("GET", doc+part, nil, nil), http.StatusNotFound, "not_found")
	}
	want(t, "a viewer edits", bo.do("PATCH", doc, map[string]any{"title": "Mine"}, nil), http.StatusForbidden, "forbidden_role")

	// An editor changes the title and the date; the rest stays its owner's.
	want(t, "an editor", ana.do("PUT", bos, as("editor"), nil), http.StatusNoContent)
	want(t, "edits", bo.do("PATCH", doc, map[string]any{"title": "Flat", "date": "2026-10-03"}, &d), http.StatusOK)
	want(t, "tags", bo.do("PATCH", doc, map[string]any{"tags": []string{}}, nil), http.StatusForbidden, "forbidden_role")
	want(t, "sorts", bo.do("PATCH", doc, map[string]any{"sorted": true}, nil), http.StatusForbidden, "forbidden_role")
	for route, body := range map[string]any{"DELETE " + doc: nil, "POST " + doc + "/read": nil, "GET " + doc + "/shares": nil,
		"PUT " + bos: as("editor"), "PUT " + cys: as("viewer"), "DELETE " + bos: nil} {
		method, path := split(route)
		want(t, "bo: "+route, bo.do(method, path, body, nil), http.StatusNotFound, "not_found")
	}
	d = domain.Document{}
	want(t, "ana's", ana.do("GET", doc, nil, &d), http.StatusOK)
	if d.Title != "Flat" || d.Date != "2026-10-03" || !slices.Equal(d.Tags, []string{"Divorce"}) || d.Shared != nil {
		t.Errorf("as ana sees it: %+v", d)
	}

	// In the trash nobody else sees it; back, they do again.
	want(t, "trash", ana.do("DELETE", doc, nil, nil), http.StatusNoContent)
	want(t, "in the trash", bo.do("GET", doc, nil, nil), http.StatusNotFound, "not_found")
	want(t, "edit in the trash", bo.do("PATCH", doc, map[string]any{"title": "x"}, nil), http.StatusNotFound, "not_found")
	want(t, "share from the trash", ana.do("PUT", bos, as("viewer"), nil), http.StatusNotFound, "not_found")
	want(t, "restore", ana.do("POST", doc+"/restore", nil, nil), http.StatusNoContent)
	want(t, "restored", bo.do("GET", doc, nil, nil), http.StatusOK)

	want(t, "stop", ana.do("DELETE", bos, nil, nil), http.StatusNoContent)
	want(t, "stop again", ana.do("DELETE", bos, nil, nil), http.StatusNotFound, "not_found")
	want(t, "stopped", bo.do("GET", doc+"/file", nil, nil), http.StatusNotFound, "not_found")
}

// A friendship ended or a block ends the sharing both ways, and friends again, nothing comes back by itself.
func TestJourneyShareEndsWithFriendship(t *testing.T) {
	w, ana, bo, _ := friends(t)
	anas, bos := w.idOf("sub-ana"), w.idOf("sub-bo")
	lease, bill := addDocument(t, ana, "lease.pdf", "lease"), addDocument(t, bo, "bill.pdf", "bill")
	share := func() {
		t.Helper()
		want(t, "ana's", ana.do("PUT", "/api/documents/"+lease+"/shares/"+bos, as("viewer"), nil), http.StatusNoContent)
		want(t, "bo's", bo.do("PUT", "/api/documents/"+bill+"/shares/"+anas, as("viewer"), nil), http.StatusNoContent)
	}
	ended := func(what string) {
		t.Helper()
		want(t, what+", bo", bo.do("GET", "/api/documents/"+lease, nil, nil), http.StatusNotFound, "not_found")
		want(t, what+", ana", ana.do("GET", "/api/documents/"+bill, nil, nil), http.StatusNotFound, "not_found")
		if got := append(found(t, ana, "view=shared"), found(t, bo, "view=shared")...); len(got) != 0 {
			t.Errorf("%s, still shared: %q", what, got)
		}
	}
	share()
	want(t, "unfriend", bo.do("DELETE", "/api/social/friends/"+anas, nil, nil), http.StatusNoContent)
	ended("unfriended")
	w.befriend("sub-ana", "sub-bo", true)
	w.pull()
	ended("friends again")
	share()
	want(t, "block", ana.do("PUT", "/api/social/blocks/"+bos, nil, nil), http.StatusNoContent)
	ended("blocked")
}

// An agent reads its person's own documents alone: a friend showed theirs to the person.
func TestJourneyShareNotToAgents(t *testing.T) {
	w, ana, bo, _ := friends(t)
	id := addDocument(t, ana, "lease.pdf", "lease")
	want(t, "share", ana.do("PUT", "/api/documents/"+id+"/shares/"+w.idOf("sub-bo"), as("editor"), nil), http.StatusNoContent)
	app := w.app.atLocalhost(t, withOIDC(w.k.Provider, false))
	agent := app.agent(t, connectAgent(t, bo.at(app), agentHost(t), "read").Access)
	agent.refused("get_document", map[string]any{"id": id}, "no such document")
	var out struct{ Documents []any }
	if agent.call("search_documents", map[string]any{"query": "lease"}, &out); len(out.Documents) != 0 {
		t.Errorf("bo's agent finds %v", out.Documents)
	}
}

// Requests made and answered here reach kipitid; alone, there are no friends to make.
func TestJourneyFriends(t *testing.T) {
	w, ana, _, cy := friends(t)
	var cs struct{ Friends, Incoming []domain.Person }
	want(t, "connections", ana.do("GET", "/api/social/connections", nil, &cs), http.StatusOK)
	if len(cs.Friends) != 1 || cs.Friends[0].Name != "Bo" || len(cs.Incoming) != 1 || cs.Incoming[0].Name != "Cy" {
		t.Errorf("ana's = %+v", cs)
	}
	want(t, "accept", ana.do("PUT", "/api/social/friends/"+w.idOf("sub-cy"), nil, nil), http.StatusOK)
	id := addDocument(t, cy, "x.pdf", "x")
	want(t, "share with a new friend", cy.do("PUT", "/api/documents/"+id+"/shares/"+w.idOf("sub-ana"), as("viewer"), nil), http.StatusNoContent)
	want(t, "oneself", ana.do("PUT", "/api/social/friends/"+w.idOf("sub-ana"), nil, nil), http.StatusBadRequest, "self_friend")

	alone := newTestApp(t)
	want(t, "alone", alone.setUp(t).do("GET", "/api/social/connections", nil, nil), http.StatusNotFound, "not_found")
}
