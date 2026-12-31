package main

// Shared spaces: papers several people keep together, who may do what with them, and what becomes of them as people go.

import (
	"net/http"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

func newSpace(t *testing.T, c *client, name string) string {
	t.Helper()
	var sp domain.Space
	want(t, "new space", c.do("POST", "/api/spaces", map[string]string{"name": name}, &sp), http.StatusCreated)
	return sp.ID
}

// addTo sends a PDF holding text to the space and returns its id.
func addTo(t *testing.T, c *client, space, name, text string) string {
	t.Helper()
	var d domain.Document
	want(t, "add "+name, c.do("POST", "/api/documents?space="+space+"&name="+name, "%PDF-1.7\n"+text, &d), http.StatusCreated)
	return d.ID
}

func rolesIn(t *testing.T, c *client, space string) map[string]domain.Role {
	t.Helper()
	var ms []domain.Member
	want(t, "members", c.do("GET", "/api/spaces/"+space+"/members", nil, &ms), http.StatusOK)
	out := map[string]domain.Role{}
	for _, m := range ms {
		out[m.User.Name] = m.Role
	}
	return out
}

func TestJourneySpace(t *testing.T) {
	w, ana, bo, cy := friends(t)
	home := newSpace(t, ana, "  Our   home ")
	in, bos := "&space="+home, "/api/spaces/"+home+"/members/"+w.idOf("sub-bo")
	want(t, "no name", ana.do("POST", "/api/spaces", map[string]string{"name": " "}, nil), http.StatusBadRequest, "invalid_space_name")
	want(t, "not a friend", ana.do("PUT", "/api/spaces/"+home+"/members/"+w.idOf("sub-cy"), as("viewer"), nil), http.StatusBadRequest, "not_friend")
	want(t, "no such role", ana.do("PUT", bos, as("admin"), nil), http.StatusBadRequest, "invalid_member_role")
	want(t, "add bo", ana.do("PUT", bos, as("editor"), nil), http.StatusNoContent)
	var list []domain.Space
	want(t, "bo's spaces", bo.do("GET", "/api/spaces", nil, &list), http.StatusOK)
	if len(list) != 2 || !list[0].Personal || list[0].Role != domain.Owner || list[1] != (domain.Space{ID: home, Name: "Our home", Role: domain.Editor, Linked: true}) {
		t.Errorf("bo's spaces = %+v", list)
	}

	// Its rules and tags are its own: Ana's own don't reach it.
	want(t, "ana's rule", ana.do("POST", "/api/tag-rules", map[string]string{"text": "water", "tag": "Private"}, nil), http.StatusNoContent)
	want(t, "its rule", bo.do("POST", "/api/tag-rules?space="+home, map[string]string{"text": "water", "tag": "Bills"}, nil), http.StatusNoContent)
	water := addTo(t, bo, home, "water.pdf", "Water bill, 14 November 2026")
	own := addDocument(t, ana, "salary.pdf", "my salary, water")
	if err := w.app.read(t.Context()); err != nil {
		t.Fatal(err)
	}
	for who, c := range map[string]*client{"ana": ana, "bo": bo} {
		if got := found(t, c, "tag=Bills&q=water"+in); !slices.Equal(got, []string{"water"}) {
			t.Errorf("%s finds %q in the space", who, got)
		}
	}
	if a, b := found(t, ana, ""), found(t, bo, ""); !slices.Equal(a, []string{"salary"}) || len(b) != 0 {
		t.Errorf("their own: ana's %q, bo's %q", a, b)
	}
	if got := found(t, ana, "tag=Private"+in); len(got) != 0 {
		t.Errorf("ana's rule tagged %q", got)
	}
	var d domain.Document
	want(t, "ana reads bo's", ana.do("GET", "/api/documents/"+water, nil, &d), http.StatusOK)
	if d.Space == nil || d.Space.ID != home || d.Space.Role != domain.Owner || !slices.Equal(d.Tags, []string{"Bills"}) ||
		d.AddedBy == nil || d.AddedBy.ID != w.idOf("sub-bo") || d.AddedBy.Name != "Bo" {
		t.Errorf("as ana sees it: %+v", d)
	}
	want(t, "the file twice", ana.do("POST", "/api/documents?name=x.pdf"+in, "%PDF-1.7\nWater bill, 14 November 2026", nil), http.StatusConflict, "duplicate_document")
	want(t, "shared from a space", ana.do("PUT", "/api/documents/"+water+"/shares/"+w.idOf("sub-bo"), as("viewer"), nil), http.StatusNotFound, "not_found")

	// Moved in, everyone there has it, and the friend it was shared with no more on their own.
	want(t, "share", ana.do("PUT", "/api/documents/"+own+"/shares/"+w.idOf("sub-bo"), as("viewer"), nil), http.StatusNoContent)
	want(t, "move in", ana.do("POST", "/api/documents/"+own+"/move", map[string]string{"space": home}, nil), http.StatusNoContent)
	if got := found(t, bo, "q=salary"+in); !slices.Equal(got, []string{"salary"}) || len(found(t, ana, "")) != 0 || len(found(t, bo, "view=shared")) != 0 {
		t.Errorf("moved in, bo finds %q", got)
	}
	want(t, "moved in", bo.do("GET", "/api/documents/"+own, nil, &d), http.StatusOK)
	if d.AddedBy == nil || d.AddedBy.Name != "Ana" {
		t.Errorf("moved in, added by %+v", d.AddedBy)
	}
	want(t, "an editor moves it out", bo.do("POST", "/api/documents/"+own+"/move", map[string]string{"space": ""}, nil), http.StatusForbidden, "forbidden_role")
	want(t, "to someone's own", ana.do("POST", "/api/documents/"+own+"/move", map[string]string{"space": w.idOf("sub-bo")}, nil), http.StatusNotFound, "not_found")
	want(t, "move out", ana.do("POST", "/api/documents/"+own+"/move", map[string]string{"space": ""}, nil), http.StatusNoContent)
	want(t, "moved out", bo.do("GET", "/api/documents/"+own, nil, nil), http.StatusNotFound, "not_found")
	twin := addDocument(t, ana, "twin.pdf", "Water bill, 14 November 2026")
	want(t, "move a twin in", ana.do("POST", "/api/documents/"+twin+"/move", map[string]string{"space": home}, nil), http.StatusConflict, "duplicate_in_space")

	// Unfriended, both stay.
	want(t, "unfriend", ana.do("DELETE", "/api/social/friends/"+w.idOf("sub-bo"), nil, nil), http.StatusNoContent)
	want(t, "bo still reads", bo.do("GET", "/api/documents/"+water, nil, nil), http.StatusOK)
	want(t, "cy never", cy.do("GET", "/api/documents/"+water, nil, nil), http.StatusNotFound, "not_found")
	want(t, "remove bo", ana.do("DELETE", bos, nil, nil), http.StatusNoContent)
	want(t, "bo removed", bo.do("GET", "/api/documents/"+water, nil, nil), http.StatusNotFound, "not_found")
	want(t, "bo removed", bo.do("GET", "/api/documents?space="+home, nil, nil), http.StatusNotFound, "not_found")
}

// What each role may do in a space, route by route; someone else gets 404 whatever they ask, an admin too.
func TestSpaceRoutesByRole(t *testing.T) {
	w, ana, bo, cy := friends(t)
	adm := w.signInFrom(adminUser("sub-adm"))
	di := w.signIn("sub-di", "Di")
	w.signIn("sub-ed", "Ed")
	w.befriend("sub-ana", "sub-di", true)
	w.befriend("sub-ana", "sub-ed", true)
	w.pull()
	home := newSpace(t, ana, "Home")
	members := "/api/spaces/" + home + "/members/"
	want(t, "bo", ana.do("PUT", members+w.idOf("sub-bo"), as("editor"), nil), http.StatusNoContent)
	want(t, "di", ana.do("PUT", members+w.idOf("sub-di"), as("viewer"), nil), http.StatusNoContent)
	kept, trashed := addTo(t, ana, home, "a.pdf", "a"), addTo(t, ana, home, "b.pdf", "b")
	if err := w.app.read(t.Context()); err != nil {
		t.Fatal(err)
	}
	want(t, "trash", ana.do("DELETE", "/api/documents/"+trashed, nil, nil), http.StatusNoContent)
	doc := "/api/documents/" + kept
	const viewer, editor, owner = 1, 2, 3
	for _, c := range []struct {
		route string
		body  any
		least int
	}{
		{"GET /api/documents?space=" + home, nil, viewer},
		{"GET /api/documents/counts?space=" + home, nil, viewer},
		{"GET /api/tags?space=" + home, nil, viewer},
		{"GET /api/tag-rules?space=" + home, nil, viewer},
		{"GET " + doc, nil, viewer},
		{"GET " + doc + "/file", nil, viewer},
		{"GET " + doc + "/thumb", nil, viewer},
		{"GET /api/spaces/" + home + "/members", nil, viewer},
		{"POST /api/documents?name=c.pdf&space=" + home, "%PDF-1.7\nc", editor},
		{"PATCH " + doc, map[string]any{"tags": []string{"x"}}, editor},
		{"POST " + doc + "/read", nil, editor},
		{"DELETE " + doc, nil, editor},
		{"POST " + doc + "/restore", nil, editor},
		{"POST /api/tag-rules?space=" + home, map[string]string{"text": "a", "tag": "b"}, editor},
		{"DELETE /api/tag-rules/01JDZ0000000000000000000ZZ?space=" + home, nil, editor},
		{"POST /api/tag-rules/01JDZ0000000000000000000ZZ/apply?space=" + home, nil, editor},
		{"DELETE /api/trash/" + trashed, nil, owner},
		{"DELETE /api/trash?space=" + home, nil, owner},
		{"POST " + doc + "/move", map[string]string{"space": home}, owner},
		{"PATCH /api/spaces/" + home, map[string]string{"name": "Home"}, owner},
		{"PUT " + members + w.idOf("sub-ed"), as("viewer"), owner},
		{"DELETE " + members + w.idOf("sub-ed"), nil, owner},
	} {
		method, path := split(c.route)
		for who, by := range map[string]*client{"cy": cy, "an admin": adm} {
			want(t, who+": "+c.route, by.do(method, path, c.body, nil), http.StatusNotFound, "not_found")
		}
		for i, by := range []*client{di, bo, ana} { // the least first: a refusal must come before it is done
			r := by.do(method, path, c.body, nil)
			if refused := r.status == http.StatusForbidden && r.code() == "forbidden_role"; refused != (i+1 < c.least) || r.status >= 500 {
				t.Errorf("role %d: %s: %d %s", i+1, c.route, r.status, r)
			}
		}
	}
	// Nobody joins, renames or deletes a person's own space, not even them.
	anas := "/api/spaces/" + w.idOf("sub-ana")
	want(t, "own, add", ana.do("PUT", anas+"/members/"+w.idOf("sub-bo"), as("viewer"), nil), http.StatusNotFound, "not_found")
	want(t, "own, leave", ana.do("DELETE", anas+"/members/"+w.idOf("sub-ana"), nil, nil), http.StatusNotFound, "not_found")
	want(t, "own, rename", ana.do("PATCH", anas, map[string]string{"name": "x"}, nil), http.StatusNotFound, "not_found")
	want(t, "own, delete", ana.do("DELETE", anas, nil, nil), http.StatusNotFound, "not_found")
	want(t, "ana's own to bo", bo.do("GET", "/api/documents?space="+w.idOf("sub-ana"), nil, nil), http.StatusNotFound, "not_found")
}

// In a space of the app's own, the papers outlive whoever goes; the last one out takes them along.
func TestJourneySpaceMembersGo(t *testing.T) {
	w, ana, bo, _ := friends(t)
	home := newSpace(t, ana, "Home")
	members := "/api/spaces/" + home + "/members/"
	anas, bos := members+w.idOf("sub-ana"), members+w.idOf("sub-bo")
	want(t, "bo", ana.do("PUT", bos, as("viewer"), nil), http.StatusNoContent)
	id := addTo(t, ana, home, "lease.pdf", "lease")
	w.deleteThere()
	want(t, "no owner left", ana.do("PUT", anas, as("editor"), nil), http.StatusConflict, "last_space_owner")
	want(t, "two owners", ana.do("PUT", bos, as("owner"), nil), http.StatusNoContent)
	want(t, "one again", ana.do("PUT", bos, as("viewer"), nil), http.StatusNoContent)

	// Ana deletes her account: Bo, the only one left, owns it, with what she added.
	want(t, "ana goes", ana.do("DELETE", "/api/me", map[string]string{}, nil), http.StatusNoContent)
	if got := rolesIn(t, bo, home); len(got) != 1 || got["Bo"] != domain.Owner {
		t.Errorf("members left = %v", got)
	}
	want(t, "her lease", bo.do("GET", "/api/documents/"+id+"/file", nil, nil), http.StatusOK)
	var d domain.Document
	want(t, "her lease", bo.do("GET", "/api/documents/"+id, nil, &d), http.StatusOK)
	if d.AddedBy != nil {
		t.Errorf("ana gone, added by %+v", d.AddedBy)
	}

	want(t, "bo leaves", bo.do("DELETE", bos, nil, nil), http.StatusNoContent)
	if err := w.app.sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(w.app.dataDir, "files", "*")); len(left) != 0 {
		t.Errorf("files left: %v", left)
	}

	flat := newSpace(t, bo, "Flat")
	gone := addTo(t, bo, flat, "x.pdf", "x")
	want(t, "delete", bo.do("DELETE", "/api/spaces/"+flat, nil, nil), http.StatusNoContent)
	want(t, "deleted", bo.do("GET", "/api/documents/"+gone, nil, nil), http.StatusNotFound, "not_found")
}

// An agent reads its person's own space alone.
func TestJourneySpaceNotToAgents(t *testing.T) {
	w, ana, _, _ := friends(t)
	id := addTo(t, ana, newSpace(t, ana, "Home"), "lease.pdf", "lease")
	app := w.app.atLocalhost(t, withOIDC(w.k.Provider, false))
	agent := app.agent(t, connectAgent(t, ana.at(app), agentHost(t), "read").Access)
	agent.refused("get_document", map[string]any{"id": id}, "no such document")
	var out struct{ Documents []any }
	if agent.call("search_documents", map[string]any{"query": "lease"}, &out); len(out.Documents) != 0 {
		t.Errorf("ana's agent finds %v", out.Documents)
	}
}

func adminUser(subject string) *clienttest.User {
	return &clienttest.User{Subject: subject, Groups: []string{"kipitdocs:admin"}, AMR: []string{"pwd", "mfa"}}
}
