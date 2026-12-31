package documents

import (
	"context"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

var (
	ErrInvalidRole = domain.Coded(domain.ErrInvalid, "invalid_role", "a role is viewer or editor")
	// ErrNotFriend is the same for someone who isn't a friend and for nobody: it tells no one who has an account.
	ErrNotFriend = domain.Coded(domain.ErrInvalid, "not_friend", "a document is shared with friends only")
)

// Reach is the document id as me may see it: theirs, or a friend's shared with them. Get is for theirs alone.
func (s *Service) Reach(ctx context.Context, me, id string) (domain.Document, error) {
	d, err := s.repo.GetDocument(ctx, me, id)
	if domain.IsKind(err, domain.ErrNotFound) {
		return s.repo.GetShared(ctx, me, id)
	}
	return d, err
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
		return ErrNotFriend
	}
	return err
}

func (s *Service) Unshare(ctx context.Context, owner, id, user string) error {
	return s.repo.DeleteShare(ctx, owner, id, user)
}
