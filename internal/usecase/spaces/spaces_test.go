package spaces

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

// fakeRepo has one space; a write it was not expected to get panics on the nil interface or counts here.
type fakeRepo struct {
	domain.SpaceRepository
	space  domain.Space
	put    error
	writes int
}

func (f *fakeRepo) GetSpace(context.Context, string, string) (domain.Space, error) {
	return f.space, nil
}

func (f *fakeRepo) CreateSpace(context.Context, string, domain.Space, time.Time) error {
	f.writes++
	return nil
}

func (f *fakeRepo) RenameSpace(context.Context, string, string) error { f.writes++; return nil }

func (f *fakeRepo) DeleteSpace(context.Context, string) error { f.writes++; return nil }

func (f *fakeRepo) ListMembers(context.Context, string) ([]domain.Member, error) { return nil, nil }

func (f *fakeRepo) PutMember(context.Context, string, string, string, domain.Role) error {
	f.writes++
	return f.put
}

func (f *fakeRepo) RemoveMember(context.Context, string, string) error { f.writes++; return nil }

// actions are what someone called me does to space s.
var actions = map[string]func(*Service) error{
	"rename":  func(s *Service) error { return s.Rename(context.Background(), "me", "s", "Home") },
	"delete":  func(s *Service) error { return s.Delete(context.Background(), "me", "s") },
	"add":     func(s *Service) error { return s.PutMember(context.Background(), "me", "s", "bo", domain.Viewer) },
	"remove":  func(s *Service) error { return s.RemoveMember(context.Background(), "me", "s", "bo") },
	"leave":   func(s *Service) error { return s.RemoveMember(context.Background(), "me", "s", "me") },
	"members": func(s *Service) error { _, err := s.Members(context.Background(), "me", "s"); return err },
}

func TestWhoRunsASpace(t *testing.T) {
	anyone := map[string]bool{"leave": true, "members": true}
	for name, act := range actions {
		for _, role := range []domain.Role{domain.Owner, domain.Editor, domain.Viewer} {
			repo := &fakeRepo{space: domain.Space{ID: "s", Role: role}}
			var want error
			if role != domain.Owner && !anyone[name] {
				want = domain.ErrRole
			}
			if err := act(NewService(repo, domain.SystemClock{})); !errors.Is(err, want) {
				t.Errorf("%s as %s: %v, want %v", name, role, err, want)
			}
			if want != nil && repo.writes != 0 {
				t.Errorf("%s as %s wrote", name, role)
			}
		}
		repo := &fakeRepo{space: domain.Space{ID: "me", Personal: true, Role: domain.Owner}}
		if err := act(NewService(repo, domain.SystemClock{})); !errors.Is(err, domain.ErrNotFound) || repo.writes != 0 {
			t.Errorf("%s on one's own space: %v, %d writes", name, err, repo.writes)
		}
	}
}

func TestSpaceName(t *testing.T) {
	for name, want := range map[string]string{
		"  Our \n home ":        "Our home",
		strings.Repeat("é", 60): strings.Repeat("é", 60),
		strings.Repeat("é", 61): "",
		" \t ":                  "",
	} {
		sp, err := NewService(&fakeRepo{}, domain.SystemClock{}).Create(context.Background(), "me", name)
		if want == "" {
			if !errors.Is(err, ErrInvalidName) {
				t.Errorf("%q: %v", name, err)
			}
		} else if err != nil || sp.Name != want || sp.Role != domain.Owner {
			t.Errorf("%q: %+v, %v", name, sp, err)
		}
	}
}

func TestPutMemberErrors(t *testing.T) {
	put := func(role domain.Role, repoErr error) error {
		repo := &fakeRepo{space: domain.Space{ID: "s", Role: domain.Owner}, put: repoErr}
		return NewService(repo, domain.SystemClock{}).PutMember(context.Background(), "me", "s", "bo", role)
	}
	for _, c := range []struct {
		role       domain.Role
		repo, want error
	}{
		{"admin", nil, ErrInvalidRole},
		{"", nil, ErrInvalidRole},
		{domain.Editor, domain.ErrNotFound, domain.ErrNotFriend},
		{domain.Editor, domain.ErrConflict, ErrLastOwner},
		{domain.Editor, nil, nil},
	} {
		if err := put(c.role, c.repo); !errors.Is(err, c.want) {
			t.Errorf("%q, %v: %v, want %v", c.role, c.repo, err, c.want)
		}
	}
}
