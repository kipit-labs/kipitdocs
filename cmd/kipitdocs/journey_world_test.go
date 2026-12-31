package main

// What other kipit apps ask kipitdocs as a person, with a pass from kipitid.

import (
	"net/http"
	"strings"
	"testing"

	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"
	"github.com/kipit-labs/kipitid/social/spaces"

	"github.com/kipit-labs/kipitdocs/internal/usecase/documents"
)

func (w *world) with(token string) *client {
	c := w.app.client(w.t)
	c.http.Transport = bearer{token, http.DefaultTransport}
	return c
}

func (w *world) pass(subject string, write bool) *client {
	return w.with(w.k.PassFrom("kipitogether", subject, write))
}

// tripThere is a friends world with a trip Ana made in another app, Bo in it to see.
func tripThere(t *testing.T) (w *world, ana, bo *client, path string) {
	t.Helper()
	w, ana, bo, _ = friends(t)
	var id string
	w.there(func(s *spaces.Service) (err error) {
		id, err = s.Create(t.Context(), "sub-ana", spaces.Space{Name: "Vercors", Kind: spaces.Trip,
			Members: []spaces.Member{{PersonID: "sub-bo", Role: spaces.Viewer}}})
		return err
	})
	return w, ana, bo, "/api/world/v1/spaces/" + id + "/documents"
}

func TestJourneyWorldPapers(t *testing.T) {
	w, ana, bo, path := tripThere(t)
	var which struct{ App string }
	want(t, "which app", w.app.client(t).do("GET", "/api/world/v1/app", nil, &which), http.StatusOK)
	if which.App != "kipitdocs" {
		t.Errorf("app %q", which.App)
	}
	addDocument(t, ana, "salary.pdf", "my salary")
	var ps documents.Papers
	want(t, "before any", w.pass("sub-ana", false).do("GET", path, nil, &ps), http.StatusOK)
	if len(ps.Documents) != 0 || !ps.CanAdd || ps.Space != sharedOf(t, ana)[0].ID {
		t.Fatalf("papers %+v", ps)
	}
	if !sharedOf(t, ana)[0].Waiting {
		t.Fatal("looking at it uses it here")
	}

	var added, again, read documents.Paper
	const ticket = "%PDF-1.7\nTrain ticket, 12 June 2027, 08:12"
	want(t, "add", w.pass("sub-ana", true).do("POST", path+"?name=ticket.pdf", ticket, &added), http.StatusCreated)
	want(t, "the same file", w.pass("sub-ana", true).do("POST", path+"?name=again.pdf", ticket, &again), http.StatusCreated)
	if added.ID == "" || again.ID != added.ID || added.Title != "ticket" || added.Status != "waiting" {
		t.Errorf("added %+v, then %+v", added, again)
	}
	want(t, "not a document", w.pass("sub-ana", true).do("POST", path+"?name=x.txt", "hello", nil), http.StatusBadRequest, "invalid_file")
	if err := w.app.read(t.Context()); err != nil {
		t.Fatal(err)
	}
	want(t, "bo reads it", w.pass("sub-bo", false).do("GET", path+"/"+added.ID, nil, &read), http.StatusOK)
	if read.Status != "read" || !strings.Contains(read.Text, "08:12") {
		t.Errorf("read %+v", read)
	}
	long := addTo(t, ana, ps.Space, "long.pdf", strings.Repeat("é", 20_001))
	if err := w.app.read(t.Context()); err != nil {
		t.Fatal(err)
	}
	want(t, "a long one", w.pass("sub-bo", false).do("GET", path+"/"+long, nil, &read), http.StatusOK)
	if n := len([]rune(read.Text)); n != 20_000 {
		t.Errorf("%d characters", n)
	}
	want(t, "bo's list", w.pass("sub-bo", false).do("GET", path, nil, &ps), http.StatusOK)
	if len(ps.Documents) != 2 || ps.CanAdd || ps.More || ps.Documents[1].Text != "" {
		t.Errorf("bo's list %+v", ps)
	}
	if sharedOf(t, bo)[0].Waiting {
		t.Error("a paper doesn't use the space here")
	}
	want(t, "trash", ana.do("DELETE", "/api/documents/"+added.ID, nil, nil), http.StatusNoContent)
	want(t, "in the trash", w.pass("sub-ana", false).do("GET", path+"/"+added.ID, nil, nil), http.StatusNotFound, "not_found")
}

// A pass opens what its person could open in that space, for what it was made: nothing else is one.
func TestJourneyWorldRefuses(t *testing.T) {
	w, ana, _, path := tripThere(t)
	own := addDocument(t, ana, "salary.pdf", "my salary")
	var in documents.Paper
	want(t, "add", w.pass("sub-ana", true).do("POST", path+"?name=a.pdf", "%PDF-1.7\na", &in), http.StatusCreated)

	want(t, "add, to read", w.pass("sub-ana", false).do("POST", path, "%PDF-1.7\nb", nil), http.StatusForbidden, "read_only_pass")
	want(t, "add, a viewer", w.pass("sub-bo", true).do("POST", path, "%PDF-1.7\nb", nil), http.StatusForbidden, "forbidden_role")
	want(t, "her own document", w.pass("sub-ana", true).do("GET", path+"/"+own, nil, nil), http.StatusNotFound, "not_found")
	want(t, "by its id here", w.pass("sub-ana", false).do("GET", "/api/world/v1/spaces/"+sharedOf(t, ana)[0].ID+"/documents", nil, nil), http.StatusNotFound, "not_found")
	want(t, "her own space", w.pass("sub-ana", false).do("GET", "/api/world/v1/spaces/"+w.idOf("sub-ana")+"/documents", nil, nil), http.StatusNotFound, "not_found")

	each := func(what string, c *client, status int, code string) {
		t.Helper()
		want(t, what+", list", c.do("GET", path, nil, nil), status, code)
		want(t, what+", read", c.do("GET", path+"/"+in.ID, nil, nil), status, code)
		want(t, what+", add", c.do("POST", path, "%PDF-1.7\nc", nil), status, code)
	}
	each("not in it", w.pass("sub-cy", true), http.StatusNotFound, "not_found")
	pass := w.k.PassFrom("kipitogether", "sub-ana", true)
	want(t, "a pass elsewhere", w.with(pass).do("GET", "/api/documents", nil, nil), http.StatusUnauthorized, "signed_out")
	each("a session", ana, http.StatusUnauthorized, "signed_out")
	each("no pass", w.app.client(t), http.StatusUnauthorized, "signed_out")
	each("a forged one", w.with(pass[:len(pass)-8]+"AAAAAAAA"), http.StatusUnauthorized, "signed_out")
	each("nobody", w.pass("sub-nobody", true), http.StatusUnauthorized, "signed_out")
	other := clienttest.NewKipitid(t, "kipitdocs", oidcSecret)
	each("another kipitid's", w.with(other.PassFrom("kipitogether", "sub-ana", true)), http.StatusUnauthorized, "signed_out")
	w.k.ClientID = "kipitspend"
	forSpend := w.k.PassFrom("kipitogether", "sub-ana", true)
	w.k.ClientID = "kipitdocs"
	each("for another app", w.with(forSpend), http.StatusUnauthorized, "signed_out")

	w.k.SetUser(kipitid.User{Subject: "sub-ana", Name: "Ana", Banned: true})
	w.pull()
	each("banned", w.with(pass), http.StatusUnauthorized, "signed_out")
}
