package main

// The spaces kipitid holds for every kipit app: made, changed and left here or in another app, with the papers staying
// kipitdocs's. clienttest's fake kipitid runs the real rules.

import (
	"net/http"
	"slices"
	"testing"

	"github.com/kipit-labs/kipitid/social/spaces"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

// there has another app act on kipitid's spaces, and kipitdocs pull.
func (w *world) there(do func(*spaces.Service) error) {
	w.t.Helper()
	if err := w.k.ActOnSpaces(do); err != nil {
		w.t.Fatal(err)
	}
	w.pull()
}

// deleteThere has Ana delete, in another app, the only space kipitid holds: here it is kipitdocs's own.
func (w *world) deleteThere() {
	w.t.Helper()
	id := w.k.Spaces()[0].ID
	w.there(func(s *spaces.Service) error { return s.Delete(w.t.Context(), "sub-ana", id) })
}

// sharedOf are the shared spaces c lists.
func sharedOf(t *testing.T, c *client) []domain.Space {
	t.Helper()
	var all []domain.Space
	want(t, "spaces", c.do("GET", "/api/spaces", nil, &all), http.StatusOK)
	return slices.DeleteFunc(all, func(s domain.Space) bool { return s.Personal })
}

// A space made here is made at kipitid once; its name and members change there.
func TestJourneySpaceMadeHere(t *testing.T) {
	w, ana, bo, _ := friends(t)
	id := newSpace(t, ana, "Vercors")
	bos := "/api/spaces/" + id + "/members/" + w.idOf("sub-bo")
	want(t, "a stranger", ana.do("PUT", "/api/spaces/"+id+"/members/"+w.idOf("sub-cy"), as("viewer"), nil), http.StatusBadRequest, "not_friend")
	want(t, "no one", ana.do("PUT", "/api/spaces/"+id+"/members/01JDZ0000000000000000000ZY", as("viewer"), nil), http.StatusBadRequest, "not_friend")
	want(t, "add bo", ana.do("PUT", bos, as("editor"), nil), http.StatusNoContent)
	want(t, "rename", ana.do("PATCH", "/api/spaces/"+id, map[string]string{"name": " Vercors  2 "}, nil), http.StatusNoContent)
	w.pull()
	sp := w.k.Spaces()
	if len(sp) != 1 || sp[0].Name != "Vercors 2" || len(sp[0].Members) != 2 || sp[0].Members[1].Role != spaces.Editor {
		t.Fatalf("at kipitid: %+v", sp)
	}
	if l := sharedOf(t, bo); len(l) != 1 || l[0] != (domain.Space{ID: id, Name: "Vercors 2", Role: domain.Editor, Linked: true}) {
		t.Fatalf("bo lists %+v", l)
	}
	want(t, "the last owner leaves", ana.do("DELETE", "/api/spaces/"+id+"/members/"+w.idOf("sub-ana"), nil, nil), http.StatusBadRequest, "last_space_owner")
	want(t, "bo leaves", bo.do("DELETE", bos, nil, nil), http.StatusNoContent)
	if ms := w.k.Spaces()[0].Members; len(ms) != 1 || len(sharedOf(t, bo)) != 0 {
		t.Errorf("bo left, at kipitid: %+v", ms)
	}
	paper := addTo(t, ana, id, "a.pdf", "a")
	want(t, "delete", ana.do("DELETE", "/api/spaces/"+id, nil, nil), http.StatusNoContent)
	want(t, "its paper", ana.do("GET", "/api/documents/"+paper, nil, nil), http.StatusNotFound, "not_found")
	if len(w.k.Spaces()) != 0 || len(sharedOf(t, ana)) != 0 {
		t.Errorf("left: %+v, %+v", w.k.Spaces(), sharedOf(t, ana))
	}
}

// A trip made in another app waits until someone who adds papers uses it here. Whoever is taken out there sees them no
// more; deleted there, they stay, in a space of kipitdocs's own.
func TestJourneySpaceMadeElsewhere(t *testing.T) {
	w, ana, bo, _ := friends(t)
	var id string
	trip := func(bos spaces.Role) {
		w.there(func(s *spaces.Service) (err error) {
			id, err = s.Create(t.Context(), "sub-ana", spaces.Space{Name: "Vercors", Kind: spaces.Trip, Members: []spaces.Member{{PersonID: "sub-bo", Role: bos}}})
			return err
		})
	}
	trip(spaces.Viewer)
	l := sharedOf(t, bo)
	if len(l) != 1 || !l[0].Waiting || !l[0].Linked || l[0].Name != "Vercors" {
		t.Fatalf("bo lists %+v", l)
	}
	base := "/api/spaces/" + l[0].ID
	want(t, "a viewer starts", bo.do("POST", base+"/start", nil, nil), http.StatusForbidden, "forbidden_role")
	want(t, "start", ana.do("POST", base+"/start", nil, nil), http.StatusNoContent)
	if l := sharedOf(t, bo); l[0].Waiting {
		t.Errorf("started: %+v", l)
	}
	ticket := addTo(t, ana, l[0].ID, "ticket.pdf", "train")
	want(t, "bo reads", bo.do("GET", "/api/documents/"+ticket, nil, nil), http.StatusOK)
	w.there(func(s *spaces.Service) error { return s.RemoveMember(t.Context(), "sub-ana", id, "sub-bo") })
	want(t, "bo, out", bo.do("GET", "/api/documents/"+ticket, nil, nil), http.StatusNotFound, "not_found")

	w.there(func(s *spaces.Service) error { return s.Delete(t.Context(), "sub-ana", id) })
	want(t, "deleted elsewhere", ana.do("GET", "/api/documents/"+ticket, nil, nil), http.StatusOK)
	if l := sharedOf(t, ana); len(l) != 1 || l[0].Linked || l[0].Role != domain.Owner {
		t.Errorf("deleted elsewhere: %+v", l)
	}

	// The first paper uses one too, added or moved in; one never used goes with kipitid's.
	for how, put := range map[string]func(space string){
		"added": func(space string) { addTo(t, bo, space, "b.pdf", "b") },
		"moved in": func(space string) {
			want(t, "move", bo.do("POST", "/api/documents/"+addDocument(t, bo, "c.pdf", "c")+"/move", map[string]string{"space": space}, nil), http.StatusNoContent)
		},
		"": func(string) {},
	} {
		trip(spaces.Editor)
		l := sharedOf(t, bo)
		put(l[0].ID)
		if now := sharedOf(t, bo)[0].Waiting; now != (how == "") {
			t.Errorf("%q: waiting %t", how, now)
		}
		w.there(func(s *spaces.Service) error { return s.Delete(t.Context(), "sub-ana", id) })
		if l := sharedOf(t, bo); (len(l) == 1) != (how != "") {
			t.Errorf("%q, then deleted elsewhere: %+v", how, l)
		} else if len(l) == 1 {
			want(t, "leave", bo.do("DELETE", "/api/spaces/"+l[0].ID+"/members/"+w.idOf("sub-bo"), nil, nil), http.StatusNoContent)
		}
	}
}

// A space from before is connected by an owner, once the people in it are their friends: no paper changes.
func TestJourneySpaceConnected(t *testing.T) {
	w, ana, bo, _ := friends(t)
	id := newSpace(t, ana, "Flat")
	want(t, "bo", ana.do("PUT", "/api/spaces/"+id+"/members/"+w.idOf("sub-bo"), as("editor"), nil), http.StatusNoContent)
	addTo(t, bo, id, "lease.pdf", "lease")
	w.deleteThere() // it is as one from before
	connect := "/api/spaces/" + id + "/connect"
	want(t, "an editor", bo.do("POST", connect, nil, nil), http.StatusForbidden, "forbidden_role")
	want(t, "unfriend", ana.do("DELETE", "/api/social/friends/"+w.idOf("sub-bo"), nil, nil), http.StatusNoContent)
	want(t, "no friends", ana.do("POST", connect, nil, nil), http.StatusBadRequest, "not_friend")
	if len(w.k.Spaces()) != 0 {
		t.Fatalf("refused, yet at kipitid: %+v", w.k.Spaces())
	}
	w.befriend("sub-ana", "sub-bo", true)
	w.pull()

	before := tables(t, w.app.path)
	want(t, "connect", ana.do("POST", connect, nil, nil), http.StatusNoContent)
	want(t, "connect again", ana.do("POST", connect, nil, nil), http.StatusNoContent)
	w.pull()
	if sp := w.k.Spaces(); len(sp) != 1 || sp[0].Name != "Flat" || len(sp[0].Members) != 2 {
		t.Fatalf("at kipitid: %+v", sp)
	}
	if ts := slices.DeleteFunc(differ(before, tables(t, w.app.path)), func(t string) bool { return t == "settings" || t == "sessions" }); !slices.Equal(ts, []string{"spaces"}) {
		t.Errorf("connecting changed %v", ts)
	}
	for _, c := range []*client{ana, bo} {
		if l := sharedOf(t, c); len(l) != 1 || l[0].ID != id || !l[0].Linked || l[0].Waiting {
			t.Errorf("listed %+v", l)
		}
	}
}

// Without kipitid a space is the app's own, and there is nothing to connect it to.
func TestJourneySpaceAlone(t *testing.T) {
	app := newTestApp(t)
	ana := app.setUp(t)
	id := newSpace(t, ana, "Home")
	want(t, "connect", ana.do("POST", "/api/spaces/"+id+"/connect", nil, nil), http.StatusConflict, "space_needs_kipitid")
	if l := sharedOf(t, ana); len(l) != 1 || l[0].Linked {
		t.Errorf("listed %+v", l)
	}
}
