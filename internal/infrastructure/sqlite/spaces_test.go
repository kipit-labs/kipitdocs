package sqlite

import (
	"io/fs"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

// migrationsBefore are the migrations of the versions before version.
func migrationsBefore(t *testing.T, version string) fstest.MapFS {
	t.Helper()
	names, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	before := fstest.MapFS{}
	for _, n := range names {
		if n < "migrations/"+version {
			b, err := migrations.ReadFile(n)
			if err != nil {
				t.Fatal(err)
			}
			before[filepath.Base(n)] = &fstest.MapFile{Data: b}
		}
	}
	return before
}

// What is in a person's own space was theirs to add; who added what a shared one has already is unknown.
func TestAddedByMigration(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "k.db")
	db, err := openDB(ctx, path, migrationsBefore(t, "00008"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, email, password_hash, name, created_at) VALUES ('ana', 'ana@b.c', '', 'Ana', '2026-01-01T00:00:00Z');
		INSERT INTO spaces (id, name, created_at) VALUES ('home', 'Home', '2026-01-01T00:00:00Z');
		INSERT INTO documents (id, space_id, title, type, size, status, hash, created_at) VALUES
			('hers', 'ana', 'Lease', 'application/pdf', 9, 'read', 'h1', '2026-01-02T00:00:00Z'),
			('shared', 'home', 'Bill', 'application/pdf', 9, 'read', 'h2', '2026-01-02T00:00:00Z');`); err != nil {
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
	if d, err := s.GetDocument(ctx, "ana", "hers"); err != nil || d.AddedBy == nil || d.AddedBy.ID != "ana" || d.AddedBy.Name != "Ana" {
		t.Errorf("ana's own: %+v, %v", d.AddedBy, err)
	}
	if d, err := s.GetDocument(ctx, "home", "shared"); err != nil || d.AddedBy != nil {
		t.Errorf("a shared space's: %+v, %v", d.AddedBy, err)
	}
}

// Before spaces, everything was a user's: upgraded, it is all in their own space, found, tagged, shared and deleted as
// before.
func TestSpacesMigrationKeepsEverything(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "k.db")
	before := migrationsBefore(t, "00007")
	db, err := openDB(ctx, path, before)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, email, password_hash, name, created_at) VALUES ('ana', 'ana@b.c', '', 'Ana', '2026-01-01T00:00:00Z'), ('bo', 'bo@b.c', '', 'Bo', '2026-01-01T00:00:00Z');
		INSERT INTO friendships (user_a, user_b, requested_by, created_at, accepted_at) VALUES ('ana', 'bo', 'ana', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z');
		INSERT INTO documents (seq, id, owner_id, title, type, size, pages, date, status, text, hash, created_at, thumb, sorted, deleted_at) VALUES
			(3, 'lease', 'ana', 'Lease', 'application/pdf', 9, 2, '2026-10-02', 'read', 'rent réglé', 'h1', '2026-01-02T00:00:00Z', 1, 1, NULL),
			(7, 'old', 'ana', 'Old', 'image/png', 5, 1, '', 'failed', '', 'h2', '2026-01-03T00:00:00Z', 0, 0, '2026-01-04T00:00:00Z');
		INSERT INTO document_tags VALUES ('lease', 'Home'), ('lease', 'Paid');
		INSERT INTO document_shares VALUES ('lease', 'bo', 'editor', '2026-01-02T00:00:00Z');
		INSERT INTO tag_rules VALUES ('r1', 'ana', 'rent', 'Home');`); err != nil {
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

	docs, err := s.ListDocuments(ctx, "ana", domain.DocumentFilter{Words: []string{"regle"}, Tag: "Paid", Limit: 9})
	if err != nil || len(docs) != 1 || docs[0].ID != "lease" || !slices.Equal(docs[0].Tags, []string{"Home", "Paid"}) || !docs[0].Sorted ||
		!docs[0].Thumb || docs[0].Pages != 2 || docs[0].Date != "2026-10-02" {
		t.Errorf("ana finds %+v, %v", docs, err)
	}
	if docs, err := s.ListDocuments(ctx, "ana", domain.DocumentFilter{View: domain.Trash, Limit: 9}); err != nil || len(docs) != 1 || docs[0].ID != "old" {
		t.Errorf("ana's trash = %+v, %v", docs, err)
	}
	if rules, err := s.ListTagRules(ctx, "ana"); err != nil || len(rules) != 1 || rules[0].Tag != "Home" {
		t.Errorf("ana's rules = %+v, %v", rules, err)
	}
	if d, err := s.GetShared(ctx, "bo", "lease"); err != nil || d.Shared.Role != domain.Editor {
		t.Errorf("shared with bo: %+v, %v", d, err)
	}
	if files, err := s.LooseFiles(ctx, 9); err != nil || len(files) != 0 {
		t.Errorf("files to remove after the upgrade: %v, %v", files, err)
	}
	if sp, err := s.ListSpaces(ctx, "ana"); err != nil || len(sp) != 1 || !sp[0].Personal {
		t.Errorf("ana's spaces = %+v, %v", sp, err)
	}
	var broken []string
	if err := s.db.NewRaw(`SELECT "table" FROM pragma_foreign_key_check`).Scan(ctx, &broken); err != nil || len(broken) != 0 {
		t.Errorf("broken references: %v, %v", broken, err)
	}
	if _, err := s.db.ExecContext(ctx, "INSERT INTO documents_fts (documents_fts, rank) VALUES ('integrity-check', 1)"); err != nil {
		t.Errorf("the search index: %v", err)
	}
	if _, err := s.db.ExecContext(ctx, "DELETE FROM users WHERE id = 'ana'"); err != nil {
		t.Fatal(err)
	}
	if files, err := s.LooseFiles(ctx, 9); err != nil || len(files) != 2 {
		t.Errorf("files to remove after ana: %v, %v", files, err)
	}
}

// The first editor owns a space its last owner left, before any viewer.
func TestSpacePassesToAnEditor(t *testing.T) {
	ctx := t.Context()
	s := newStore(t)
	ana, bo, cy := newOwner(t, s, "ana@b.c").ID, newOwner(t, s, "bo@b.c").ID, newOwner(t, s, "cy@b.c").ID
	befriend(t, s, ana, bo, true)
	befriend(t, s, ana, cy, true)
	if err := s.CreateSpace(ctx, ana, domain.Space{ID: "home", Name: "Home"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	for user, role := range map[string]domain.Role{bo: domain.Viewer, cy: domain.Editor} {
		if err := s.PutMember(ctx, ana, "home", user, role); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.RemoveMember(ctx, "home", ana); err != nil {
		t.Fatal(err)
	}
	if sp, err := s.GetSpace(ctx, cy, "home"); err != nil || sp.Role != domain.Owner {
		t.Errorf("cy's = %+v, %v", sp, err)
	}
	if sp, err := s.GetSpace(ctx, bo, "home"); err != nil || sp.Role != domain.Viewer {
		t.Errorf("bo's = %+v, %v", sp, err)
	}
}

// Added to a space before they ever signed in here, a person has it on the account they link.
func TestHandOverSpaces(t *testing.T) {
	ctx := t.Context()
	s := newStore(t)
	if err := s.People(idp).UpsertUser(ctx, client.User{Subject: "sub-bo", Name: "Bo"}); err != nil {
		t.Fatal(err)
	}
	person, _ := bySubject(s, "sub-bo")
	ana, bo := newOwner(t, s, "ana@b.c").ID, newOwner(t, s, "bo@b.c").ID
	befriend(t, s, ana, person.ID, true)
	if err := s.CreateSpace(ctx, ana, domain.Space{ID: "home", Name: "Home"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.PutMember(ctx, ana, "home", person.ID, domain.Editor); err != nil {
		t.Fatal(err)
	}
	if err := s.HandOver(ctx, accounts.ExternalIdentity{UserID: bo, Issuer: idp, Subject: "sub-bo"}); err != nil {
		t.Fatal(err)
	}
	if sp, err := s.ListSpaces(ctx, bo); err != nil || len(sp) != 2 || sp[0].ID != bo || sp[1].Role != domain.Editor {
		t.Errorf("bo's spaces = %+v, %v", sp, err)
	}
}
