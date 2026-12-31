package documents

import (
	"context"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

var (
	// ErrDuplicateThere is a move to a space that has the file already.
	ErrDuplicateThere = domain.Coded(domain.ErrConflict, "duplicate_in_space", "this space already has this file, maybe in its trash")
	ErrInvalidRole    = domain.Coded(domain.ErrInvalid, "invalid_role", "a role is viewer or editor")
)

// Reach is the document id as me may see it: of their own space or a shared one, or a friend's shared with them. Get is
// for their own space alone.
func (s *Service) Reach(ctx context.Context, me, id string) (domain.Document, error) {
	sp, err := s.repo.SpaceOf(ctx, me, id)
	if domain.IsKind(err, domain.ErrNotFound) {
		return s.repo.GetShared(ctx, me, id)
	} else if err != nil {
		return domain.Document{}, err
	}
	d, err := s.repo.GetDocument(ctx, sp.ID, id)
	if !sp.Personal {
		d.Space = &sp
	}
	return d, err
}

// at is the space the document id is in, when me may do there what needs at least least.
func (s *Service) at(ctx context.Context, me, id string, least domain.Role) (string, error) {
	sp, err := s.repo.SpaceOf(ctx, me, id)
	if err != nil {
		return "", err
	}
	return sp.ID, sp.Can(least)
}

// Move takes the document to the space to, me's own for "", where they add documents. Out of a shared space, it is its
// owners' to do: the others lose it.
func (s *Service) Move(ctx context.Context, me, id, to string) error {
	from, err := s.at(ctx, me, id, domain.Owner)
	if err != nil {
		return err
	}
	if to == "" {
		to = me
	}
	sp, err := s.repo.GetSpace(ctx, me, to)
	if err != nil {
		return err
	}
	if err := sp.Can(domain.Editor); err != nil {
		return err
	}
	if to == from {
		return nil
	}
	err = s.repo.MoveDocument(ctx, from, id, to)
	if domain.IsKind(err, domain.ErrConflict) {
		return ErrDuplicateThere
	}
	return err
}

// kept is ErrNotFound unless the document is owner's, out of the trash.
func (s *Service) kept(ctx context.Context, owner, id string) error {
	d, err := s.repo.GetDocument(ctx, owner, id)
	if err == nil && d.DeletedAt != nil {
		return domain.ErrNotFound
	}
	return err
}

// Shares are the friends owner's document is shared with.
func (s *Service) Shares(ctx context.Context, owner, id string) ([]domain.Share, error) {
	if err := s.kept(ctx, owner, id); err != nil {
		return nil, err
	}
	return s.repo.ListShares(ctx, owner, id)
}

// Share shows owner's document to their friend user, or changes what they may do with it.
func (s *Service) Share(ctx context.Context, owner, id, user string, role domain.Role) error {
	if err := s.kept(ctx, owner, id); err != nil {
		return err
	}
	if role != domain.Viewer && role != domain.Editor {
		return ErrInvalidRole
	}
	err := s.repo.PutShare(ctx, owner, id, user, role)
	if domain.IsKind(err, domain.ErrNotFound) {
		return domain.ErrNotFriend
	}
	return err
}

func (s *Service) Unshare(ctx context.Context, owner, id, user string) error {
	return s.repo.DeleteShare(ctx, owner, id, user)
}
