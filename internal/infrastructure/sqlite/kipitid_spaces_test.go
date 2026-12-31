package sqlite

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/social/spaces"

	"github.com/kipit-labs/kipitdocs/internal/domain"
	"github.com/kipit-labs/kipitdocs/internal/ids"
)

// theirs is the only shared space user lists.
func theirs(t *testing.T, s *Store, user string) domain.Space {
	t.Helper()
	list, err := s.ListSpaces(t.Context(), user)
	if err != nil || len(list) != 2 {
		t.Fatalf("lists %+v, %v", list, err)
	}
	return list[1]
}

func put(t *testing.T, s *Store, id string, ms ...spaces.Member) {
	t.Helper()
	if err := (SyncedSpaces{s}).PutSpace(t.Context(), spaces.Space{ID: id, Name: "Vercors", Kind: spaces.Trip, Members: ms}); err != nil {
		t.Fatal(err)
	}
}

func paperIn(t *testing.T, s *Store, by, space string) string {
	t.Helper()
	d := domain.Document{ID: ids.New(), Title: "Ticket", Type: "application/pdf", Status: domain.Waiting, Hash: "h", CreatedAt: time.Now()}
	if err := s.AddLooseFile(t.Context(), d.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDocument(t.Context(), by, space, d); err != nil {
		t.Fatal(err)
	}
	return d.ID
}

// A space of kipitid's nobody the app knows is in any more keeps its papers, even once an account it had is gone, for who
// comes back. Deleted at kipitid, it is the app's own: someone in it owns it.
func TestSyncedSpaceEmptiedAndBack(t *testing.T) {
	ctx := t.Context()
	s := newStore(t)
	ana, bo, cy := newOwner(t, s, "ana@b.c").ID, newOwner(t, s, "bo@b.c").ID, newOwner(t, s, "cy@b.c").ID
	for range 2 { // applied twice, it is one
		put(t, s, "k1", spaces.Member{PersonID: cy, Role: spaces.Viewer}, spaces.Member{PersonID: bo, Role: spaces.Editor}, spaces.Member{PersonID: ana, Role: spaces.Owner})
	}
	sp := theirs(t, s, bo)
	if !sp.Waiting || sp.Role != domain.Editor || sp.Kipitid != "k1" {
		t.Errorf("new: %+v", sp)
	}
	paper := paperIn(t, s, bo, sp.ID)
	for _, id := range []string{"k1", "none"} {
		if err := (SyncedSpaces{s}).EmptySpace(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.GetSpace(ctx, bo, sp.ID); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("bo still in: %v", err)
	}
	put(t, s, "k1", spaces.Member{PersonID: ana, Role: spaces.Owner})
	if err := s.DeleteUser(ctx, ana); err != nil { // the last one there
		t.Fatal(err)
	}
	put(t, s, "k1", spaces.Member{PersonID: cy, Role: spaces.Viewer}, spaces.Member{PersonID: bo, Role: spaces.Editor})
	if back := theirs(t, s, bo); back.ID != sp.ID || back.Role != domain.Editor || back.Waiting {
		t.Fatalf("back: %+v", back)
	}
	if err := (SyncedSpaces{s}).UnlinkSpace(ctx, "k1"); err != nil {
		t.Fatal(err)
	}
	if b, c := theirs(t, s, bo), theirs(t, s, cy); b.Linked || b.Role != domain.Owner || c.Role != domain.Viewer {
		t.Errorf("unlinked: %+v, %+v", b, c)
	}
	if _, err := s.GetDocument(ctx, sp.ID, paper); err != nil {
		t.Errorf("its paper: %v", err)
	}
	// Emptied, then deleted at kipitid: nobody is left to see its papers.
	put(t, s, "k2", spaces.Member{PersonID: cy, Role: spaces.Owner})
	list, _ := s.ListSpaces(ctx, cy)
	for _, l := range list {
		if l.Kipitid == "k2" {
			paper = paperIn(t, s, cy, l.ID)
		}
	}
	if err := (SyncedSpaces{s}).EmptySpace(ctx, "k2"); err != nil {
		t.Fatal(err)
	}
	if err := (SyncedSpaces{s}).UnlinkSpace(ctx, "k2"); err != nil {
		t.Fatal(err)
	}
	if files, err := s.LooseFiles(ctx, 9); err != nil || len(files) != 1 || files[0] != paper {
		t.Errorf("files to remove: %v, %v", files, err)
	}
}

// Leaving kipitid, the app keeps the spaces used here as its own; a server still running brings nothing back.
func TestSyncedSpaceAfterLeavingKipitid(t *testing.T) {
	ctx := t.Context()
	s := newStore(t)
	ana := linked(t, s, "ana@b.c", "Ana", "sub-ana").ID
	put(t, s, "used", spaces.Member{PersonID: ana, Role: spaces.Viewer})
	used := theirs(t, s, ana).ID
	if err := s.StartSpace(ctx, used); err != nil {
		t.Fatal(err)
	}
	put(t, s, "waiting", spaces.Member{PersonID: ana, Role: spaces.Owner})
	if err := s.Leave(ctx, idp, ana); err != nil {
		t.Fatal(err)
	}
	if sp := theirs(t, s, ana); sp.ID != used || sp.Linked || sp.Role != domain.Owner {
		t.Errorf("left with %+v", sp)
	}
	if err := (SyncedSpaces{s}).PutSpace(ctx, spaces.Space{ID: "k2", Name: "x", Members: []spaces.Member{{PersonID: ana, Role: spaces.Owner}}}); err == nil {
		t.Error("written after leaving kipitid")
	}
}

// Someone deleting their account here is still in kipitid's spaces: they find them again when they sign in.
func TestSyncedSpaceAfterLeavingApp(t *testing.T) {
	s := newStore(t)
	ana := linked(t, s, "ana@b.c", "Ana", "sub-ana").ID
	put(t, s, "k1", spaces.Member{PersonID: ana, Role: spaces.Owner})
	was := theirs(t, s, ana)
	if err := s.LeaveUser(t.Context(), ana); err != nil {
		t.Fatal(err)
	}
	if sp := theirs(t, s, ana); sp != was {
		t.Errorf("after: %+v, was %+v", sp, was)
	}
}

// Shared spaces from before kipitid's are the app's own, used, with everything they had; its own rules still hold.
func TestKipitidSpacesMigration(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "k.db")
	db, err := openDB(ctx, path, migrationsBefore(t, "00009"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, email, password_hash, name, created_at) VALUES ('ana', 'ana@b.c', '', 'Ana', '2026-01-01T00:00:00Z'), ('bo', 'bo@b.c', '', 'Bo', '2026-01-01T00:00:00Z');
		INSERT INTO spaces (id, name, created_at) VALUES ('home', 'Home', '2026-01-01T00:00:00Z');
		INSERT INTO space_members VALUES ('home', 'ana', 'owner', '2026-01-01T00:00:00Z'), ('home', 'bo', 'viewer', '2026-01-01T00:00:00Z');
		INSERT INTO documents (id, space_id, title, type, size, status, hash, created_at, added_by) VALUES
			('lease', 'home', 'Lease', 'application/pdf', 9, 'read', 'h1', '2026-01-02T00:00:00Z', 'ana');`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if sp := theirs(t, s, "bo"); sp != (domain.Space{ID: "home", Name: "Home", Role: domain.Viewer}) {
		t.Errorf("bo's = %+v", sp)
	}
	if err := s.DeleteUser(ctx, "ana"); err != nil {
		t.Fatal(err)
	}
	if sp := theirs(t, s, "bo"); sp.Role != domain.Owner {
		t.Errorf("ana gone: %+v", sp)
	}
	if err := s.DeleteUser(ctx, "bo"); err != nil {
		t.Fatal(err)
	}
	if files, err := s.LooseFiles(ctx, 9); err != nil || len(files) != 1 {
		t.Errorf("files to remove: %v, %v", files, err)
	}
}
