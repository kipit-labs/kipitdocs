package sqlite

import (
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"

	"github.com/kipit-labs/kipitdocs/internal/domain"
	"github.com/kipit-labs/kipitdocs/internal/ids"
)

func newDocument(t *testing.T, s *Store, owner, title string) string {
	t.Helper()
	d := domain.Document{ID: ids.New(), Title: title, Type: "application/pdf", Status: domain.Waiting, Hash: title, CreatedAt: time.Now()}
	if err := s.AddLooseFile(t.Context(), d.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDocument(t.Context(), owner, owner, d); err != nil {
		t.Fatal(err)
	}
	return d.ID
}

// Shared with a person the sync made, a document is there for the account they link later.
func TestHandOverShares(t *testing.T) {
	ctx := t.Context()
	s := newStore(t)
	if err := s.People(idp).UpsertUser(ctx, client.User{Subject: "sub-bo", Name: "Bo"}); err != nil {
		t.Fatal(err)
	}
	person, _ := bySubject(s, "sub-bo")
	ana, bo := newOwner(t, s, "ana@b.c").ID, newOwner(t, s, "bo@b.c").ID
	befriend(t, s, ana, person.ID, true)
	id := newDocument(t, s, ana, "lease")
	if err := s.PutShare(ctx, ana, id, person.ID, domain.Editor); err != nil {
		t.Fatal(err)
	}
	if err := s.HandOver(ctx, accounts.ExternalIdentity{UserID: bo, Issuer: idp, Subject: "sub-bo"}); err != nil {
		t.Fatal(err)
	}
	if d, err := s.GetShared(ctx, bo, id); err != nil || d.Shared.Role != domain.Editor || d.Shared.By.ID != ana {
		t.Errorf("as bo sees it: %+v, %v", d, err)
	}
}

// Off kipitid nobody can end a friendship, so what it shared is closed until the app is back on it.
func TestSharesCloseOffKipitid(t *testing.T) {
	ctx := t.Context()
	s := newStore(t)
	ana, bo := linked(t, s, "ana@b.c", "Ana", "sub-ana"), linked(t, s, "bo@b.c", "Bo", "sub-bo")
	befriend(t, s, ana.ID, bo.ID, true)
	id := newDocument(t, s, ana.ID, "lease")
	if err := s.PutShare(ctx, ana.ID, id, bo.ID, domain.Viewer); err != nil {
		t.Fatal(err)
	}
	if err := s.Leave(ctx, idp, ana.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetShared(ctx, bo.ID, id); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("off kipitid: %v", err)
	}
	if err := s.PutShare(ctx, ana.ID, id, bo.ID, domain.Viewer); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("sharing off kipitid: %v", err)
	}
	if err := s.Rejoin(ctx, idp); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetShared(ctx, bo.ID, id); err != nil {
		t.Errorf("back on it: %v", err)
	}
}
