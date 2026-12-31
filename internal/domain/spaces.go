package domain

import (
	"context"
	"slices"
	"time"
)

// Owner runs a space: its name, its members, and what takes papers away from them. A shared document has none.
const Owner Role = "owner"

// roles are the roles there are, the most one may do first.
var roles = []Role{Owner, Editor, Viewer}

// Space is what documents, their tags and rules belong to. A person's own has their id, and them alone for ever.
type Space struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Personal bool   `json:"personal"`
	// Role is the reader's in it.
	Role Role `json:"role"`
	// Kipitid is the id of the space of kipitid's it is this app's part of, "" for one of the app's own; Linked is whether
	// it has one: its name and members are the same in every kipit app.
	Kipitid string `json:"-"`
	Linked  bool   `json:"linked,omitempty"`
	// Waiting is a space made in another kipit app and not used here yet.
	Waiting bool `json:"waiting,omitempty"`
}

// Can is ErrRole unless the reader's role in the space is at least least.
func (s Space) Can(least Role) error {
	if i := slices.Index(roles, s.Role); i < 0 || i > slices.Index(roles, least) {
		return ErrRole
	}
	return nil
}

// Member is a person of a space.
type Member = Share

// SpaceRepository keeps the spaces and their members. A space user isn't a member of is ErrNotFound.
type SpaceRepository interface {
	// ListSpaces are user's, their own first.
	ListSpaces(ctx context.Context, user string) ([]Space, error)
	GetSpace(ctx context.Context, user, id string) (Space, error)
	// GetKipitidSpace is GetSpace for kipitid's id of the space.
	GetKipitidSpace(ctx context.Context, user, kipitid string) (Space, error)
	// SpaceOf is the space document is in.
	SpaceOf(ctx context.Context, user, document string) (Space, error)

	// The rest is of shared spaces alone: a person's own is ErrNotFound.

	// CreateSpace makes a shared space with user as its owner. Made for a space of kipitid's, it takes the place of the one
	// its sync made.
	CreateSpace(ctx context.Context, user string, s Space, at time.Time) error
	RenameSpace(ctx context.Context, id, name string) error
	// DeleteSpace deletes it with its documents.
	DeleteSpace(ctx context.Context, id string) error
	ListMembers(ctx context.Context, id string) ([]Member, error)
	// PutMember has by, a member, add their friend user, or changes the role of a member: ErrNotFound when user is
	// neither, ErrConflict when it would leave the space without an owner.
	PutMember(ctx context.Context, by, id, user string, role Role) error
	// RemoveMember also ends the space with its last member, and makes someone else the owner after the last one.
	RemoveMember(ctx context.Context, id, user string) error
	// StartSpace has a space made in another app used here.
	StartSpace(ctx context.Context, id string) error
	// LinkSpace makes a space of the app's own its part of kipitid's, in place of the one its sync made.
	LinkSpace(ctx context.Context, id, kipitid string) error
	// OnKipitid is whether the user's account is linked to kipitid.
	OnKipitid(ctx context.Context, user string) (bool, error)
}
