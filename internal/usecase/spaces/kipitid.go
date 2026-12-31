package spaces

import (
	"context"

	"github.com/kipit-labs/kipitid/social/spaces"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

// Kipitid acts on kipitid's spaces, as user by: what it takes is pulled before it returns. The rules are its own.
type Kipitid interface {
	Create(ctx context.Context, by string, sp spaces.Space) (string, error)
	Edit(ctx context.Context, by, id string, c spaces.Change) error
	SetMember(ctx context.Context, by, id, person string, role spaces.Role) error
	RemoveMember(ctx context.Context, by, id, person string) error
	Delete(ctx context.Context, by, id string) error
}

// Connect has the shared spaces of people linked to kipitid made there, for every kipit app, and changed there. The
// documents, tags and rules stay kipitdocs's.
func (s *Service) Connect(there Kipitid) { s.kipitid = there }

// linked is whether sp is a space of kipitid's.
func (s *Service) linked(sp domain.Space) bool { return sp.Linked && s.kipitid != nil }

func (s *Service) onKipitid(ctx context.Context, me string) (bool, error) {
	if s.kipitid == nil {
		return false, nil
	}
	return s.repo.OnKipitid(ctx, me)
}

// createThere makes a space at kipitid, by me and with the others of members: its id there. kipitdocs doesn't ask what it
// is for.
func (s *Service) createThere(ctx context.Context, me, name string, members []domain.Member) (string, error) {
	sp := spaces.Space{Name: name, Kind: spaces.Other}
	for _, m := range members {
		if m.User.ID != me {
			sp.Members = append(sp.Members, spaces.Member{PersonID: m.User.ID, Role: spaces.Role(m.Role)})
		}
	}
	id, err := s.kipitid.Create(ctx, me, sp)
	return id, stranger(err)
}

// stranger is err, but for someone kipitid doesn't know: as for anyone who isn't a friend.
func stranger(err error) error {
	if domain.IsKind(err, domain.ErrNotFound) {
		return domain.ErrNotFriend
	}
	return err
}

// Link makes a space of the app's own one of kipitid's, with the people in it, whom the owner me is friends with. What
// kipitdocs has in it stays as it is.
func (s *Service) Link(ctx context.Context, me, id string) error {
	sp, err := s.shared(ctx, me, id, domain.Owner)
	if err != nil || sp.Linked {
		return err
	}
	if there, err := s.onKipitid(ctx, me); err != nil {
		return err
	} else if !there {
		return ErrNeedsKipitid
	}
	members, err := s.repo.ListMembers(ctx, id)
	if err != nil {
		return err
	}
	there, err := s.createThere(ctx, me, sp.Name, members)
	if err != nil {
		return err
	}
	if err := s.repo.LinkSpace(ctx, id, there); err != nil {
		_ = s.kipitid.Delete(ctx, me, there)
		return err
	}
	return nil
}

// Start has a space made in another kipit app used here: the switcher lists it.
func (s *Service) Start(ctx context.Context, me, id string) error {
	if _, err := s.shared(ctx, me, id, domain.Editor); err != nil {
		return err
	}
	return s.repo.StartSpace(ctx, id)
}
