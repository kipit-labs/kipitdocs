// Package spaces holds what documents belong to: a person's own space, the ones they share, and who may do what there.
package spaces

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/kipit-labs/kipitid/social/spaces"

	"github.com/kipit-labs/kipitdocs/internal/domain"
	"github.com/kipit-labs/kipitdocs/internal/ids"
)

const maxName = 60

var (
	ErrInvalidName = domain.Coded(domain.ErrInvalid, "invalid_space_name", "a space's name is 1 to 60 characters")
	ErrInvalidRole = domain.Coded(domain.ErrInvalid, "invalid_member_role", "a member is an owner, an editor or a viewer")
	// ErrNeedsKipitid is a space to connect by someone whose account kipitid doesn't know.
	ErrNeedsKipitid = domain.Coded(domain.ErrConflict, "space_needs_kipitid", "your account isn't linked to kipitid")
	ErrLastOwner    = domain.Coded(domain.ErrConflict, "last_space_owner", "a space needs an owner: make someone else one first")
)

type Service struct {
	repo  domain.SpaceRepository
	clock domain.Clock
	// kipitid acts on the spaces it holds; nil when not connected.
	kipitid Kipitid
}

func NewService(repo domain.SpaceRepository, clock domain.Clock) *Service {
	return &Service{repo: repo, clock: clock}
}

func (s *Service) List(ctx context.Context, me string) ([]domain.Space, error) {
	return s.repo.ListSpaces(ctx, me)
}

// Access is the space id, me's own for "", when they may do there what needs at least least.
func (s *Service) Access(ctx context.Context, me, id string, least domain.Role) (string, error) {
	if id == "" {
		return me, nil
	}
	sp, err := s.repo.GetSpace(ctx, me, id)
	if err != nil {
		return "", err
	}
	return sp.ID, sp.Can(least)
}

// AccessKipitid is Access for kipitid's id of the space.
func (s *Service) AccessKipitid(ctx context.Context, me, kipitid string, least domain.Role) (domain.Space, error) {
	sp, err := s.repo.GetKipitidSpace(ctx, me, kipitid)
	if err != nil {
		return sp, err
	}
	return sp, sp.Can(least)
}

// shared is Access to a shared space: nobody joins a person's own, renames nor deletes it.
func (s *Service) shared(ctx context.Context, me, id string, least domain.Role) (domain.Space, error) {
	sp, err := s.repo.GetSpace(ctx, me, id)
	if err != nil {
		return sp, err
	}
	if sp.Personal {
		return sp, domain.ErrNotFound
	}
	return sp, sp.Can(least)
}

func cleanName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if n := utf8.RuneCountInString(name); n == 0 || n > maxName {
		return "", ErrInvalidName
	}
	return name, nil
}

func (s *Service) Create(ctx context.Context, me, name string) (domain.Space, error) {
	name, err := cleanName(name)
	if err != nil {
		return domain.Space{}, err
	}
	sp := domain.Space{ID: ids.New(), Name: name, Role: domain.Owner}
	if sp.Linked, err = s.onKipitid(ctx, me); err != nil {
		return domain.Space{}, err
	}
	if sp.Linked {
		if sp.Kipitid, err = s.createThere(ctx, me, name, nil); err != nil {
			return domain.Space{}, err
		}
	}
	err = s.repo.CreateSpace(ctx, me, sp, s.clock.Now())
	if err != nil && sp.Linked {
		_ = s.kipitid.Delete(ctx, me, sp.Kipitid)
	}
	return sp, err
}

func (s *Service) Rename(ctx context.Context, me, id, name string) error {
	sp, err := s.shared(ctx, me, id, domain.Owner)
	if err != nil {
		return err
	}
	if name, err = cleanName(name); err != nil {
		return err
	}
	if s.linked(sp) {
		return s.kipitid.Edit(ctx, me, sp.Kipitid, spaces.Change{Name: &name})
	}
	return s.repo.RenameSpace(ctx, id, name)
}

// Delete deletes the space and every document in it, for good. kipitid's goes from every app, each keeping what it has in it.
func (s *Service) Delete(ctx context.Context, me, id string) error {
	sp, err := s.shared(ctx, me, id, domain.Owner)
	if err != nil {
		return err
	}
	if !s.linked(sp) {
		return s.repo.DeleteSpace(ctx, id)
	}
	if err := s.kipitid.Delete(ctx, me, sp.Kipitid); err != nil {
		return err
	}
	if err := s.repo.DeleteSpace(ctx, id); !domain.IsKind(err, domain.ErrNotFound) { // the pull took one never used
		return err
	}
	return nil
}

func (s *Service) Members(ctx context.Context, me, id string) ([]domain.Member, error) {
	if _, err := s.shared(ctx, me, id, domain.Viewer); err != nil {
		return nil, err
	}
	return s.repo.ListMembers(ctx, id)
}

// PutMember adds me's friend user to the space, or changes a member's role.
func (s *Service) PutMember(ctx context.Context, me, id, user string, role domain.Role) error {
	sp, err := s.shared(ctx, me, id, domain.Owner)
	if err != nil {
		return err
	}
	if (domain.Space{Role: role}).Can(domain.Viewer) != nil {
		return ErrInvalidRole
	}
	if s.linked(sp) {
		return stranger(s.kipitid.SetMember(ctx, me, sp.Kipitid, user, spaces.Role(role)))
	}
	err = s.repo.PutMember(ctx, me, id, user, role)
	switch {
	case domain.IsKind(err, domain.ErrNotFound):
		return domain.ErrNotFriend
	case domain.IsKind(err, domain.ErrConflict):
		return ErrLastOwner
	}
	return err
}

// RemoveMember has an owner remove anyone, and anyone leave. What they added stays.
func (s *Service) RemoveMember(ctx context.Context, me, id, user string) error {
	least := domain.Owner
	if user == me {
		least = domain.Viewer
	}
	sp, err := s.shared(ctx, me, id, least)
	if err != nil {
		return err
	}
	if s.linked(sp) {
		return s.kipitid.RemoveMember(ctx, me, sp.Kipitid, user)
	}
	return s.repo.RemoveMember(ctx, id, user)
}
