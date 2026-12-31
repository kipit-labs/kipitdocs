package domain

import (
	"context"

	"github.com/kipit-labs/kipitid/social"
)

// Role is what a person may do with what isn't theirs alone: a viewer sees it, an editor changes it too.
type Role string

const (
	Editor Role = "editor"
	Viewer Role = "viewer"
)

var (
	// ErrRole is something the person's role doesn't allow.
	ErrRole = Coded(ErrForbidden, "forbidden_role", "your role doesn't allow it")
	// ErrNotFriend is the same for someone who isn't a friend and for nobody: it tells no one who has an account.
	ErrNotFriend = Coded(ErrInvalid, "not_friend", "you share with friends only")
	// ErrFriendsNeedKipitid is a friend asked for who has no account at kipitid.
	ErrFriendsNeedKipitid = Coded(ErrConflict, "friends_need_kipitid", "only accounts linked to kipitid can be friends")
)

// Person is what others see of an account.
type Person = social.Person

// Share is a person something is shared with.
type Share struct {
	User Person `json:"user"`
	Role Role   `json:"role"`
}

// Shared is whose document it is, and what the person it is shared with may do.
type Shared struct {
	By   Person `json:"by"`
	Role Role   `json:"role"`
}

// ShareRepository keeps who a document of a person's own space is shared with. A share holds while the two are friends and the document is out
// of the trash.
type ShareRepository interface {
	// GetShared is the document id shared with user, without its owner's tags; ErrNotFound when none is.
	GetShared(ctx context.Context, user, id string) (Document, error)
	// EditShared saves d's title and date; ErrNotFound unless it is shared with user as Editor.
	EditShared(ctx context.Context, user string, d Document) error
	// ListShares are the friends owner's document id is shared with.
	ListShares(ctx context.Context, owner, id string) ([]Share, error)
	// PutShare shares it with user, or changes their role; ErrNotFound when it isn't owner's or they aren't friends.
	PutShare(ctx context.Context, owner, id, user string, role Role) error
	DeleteShare(ctx context.Context, owner, id, user string) error
}
