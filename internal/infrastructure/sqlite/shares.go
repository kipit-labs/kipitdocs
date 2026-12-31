package sqlite

import (
	"context"
	"strings"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

var _ domain.ShareRepository = (*Store)(nil)

// areFriends holds while the people of columns a and b are friends. A document's space is its owner's id, or a shared
// space's, which is no one's friend. Off kipitid nobody is: a friendship kept from it
// can't be ended here.
func areFriends(a, b string) string {
	return strings.NewReplacer("$a", a, "$b", b).Replace(`EXISTS (SELECT 1 FROM friendships AS f
		WHERE f.user_a = min($a, $b) AND f.user_b = max($a, $b) AND f.accepted_at IS NOT NULL)
		AND NOT EXISTS (SELECT 1 FROM blocks AS b WHERE (b.blocker_id = $a AND b.blocked_id = $b) OR (b.blocker_id = $b AND b.blocked_id = $a))
		AND NOT EXISTS (SELECT 1 FROM settings WHERE key = '` + leftSetting + `')`)
}

// sharedWith makes q, of documents, those shared with user, with who shares them and the role.
func sharedWith(q *bun.SelectQuery, user string) *bun.SelectQuery {
	return q.Join("JOIN document_shares AS s ON s.document_id = d.id AND s.user_id = ?", user).
		Join("JOIN users AS o ON o.id = d.space_id").
		ColumnExpr("s.role AS share_role, o.name AS by_name, o.picture AS by_picture, o.avatar_id AS by_avatar_id").
		Where("d.deleted_at IS NULL AND " + areFriends("d.space_id", "s.user_id"))
}

func (s *Store) GetShared(ctx context.Context, user, id string) (domain.Document, error) {
	var r documentRow
	err := sharedWith(s.db.NewSelect().Model(&r).ColumnExpr("d.*"), user).Where("d.id = ?", id).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) EditShared(ctx context.Context, user string, d domain.Document) error {
	return affected(s.db.NewUpdate().Model((*documentRow)(nil)).Set("title = ?, date = ?", d.Title, d.Date).
		Where("d.id = ? AND d.deleted_at IS NULL", d.ID).
		Where("EXISTS (SELECT 1 FROM document_shares AS s WHERE s.document_id = d.id AND s.user_id = ? AND s.role = ? AND "+
			areFriends("d.space_id", "s.user_id")+")", user, domain.Editor).Exec(ctx))
}

func (s *Store) ListShares(ctx context.Context, owner, id string) ([]domain.Share, error) {
	return people(ctx, s.db.NewRaw(`SELECT u.id, u.name, u.picture, u.avatar_id, s.role FROM document_shares AS s
		JOIN documents AS d ON d.id = s.document_id JOIN users AS u ON u.id = s.user_id
		WHERE d.id = ? AND d.space_id = ? AND `+areFriends("d.space_id", "s.user_id")+` ORDER BY lower(u.name), u.id`, id, owner))
}

// people are the rows of q: a user's id, name, picture, avatar_id, and their role.
func people(ctx context.Context, q *bun.RawQuery) ([]domain.Share, error) {
	var rows []struct {
		ID, Name, Picture, AvatarID string
		Role                        domain.Role
	}
	err := q.Scan(ctx, &rows)
	out := make([]domain.Share, len(rows))
	for i, r := range rows {
		out[i] = domain.Share{User: domain.Person{ID: r.ID, Name: r.Name, Picture: r.Picture, AvatarID: r.AvatarID}, Role: r.Role}
	}
	return out, mapErr(err)
}

func (s *Store) PutShare(ctx context.Context, owner, id, user string, role domain.Role) error {
	return affected(s.db.NewRaw(`INSERT INTO document_shares (document_id, user_id, role, created_at)
		SELECT d.id, u.id, ?, ? FROM documents AS d JOIN users AS u ON u.id = ?
		WHERE d.id = ? AND d.space_id = ? AND d.deleted_at IS NULL AND `+areFriends("d.space_id", "u.id")+`
		ON CONFLICT (document_id, user_id) DO UPDATE SET role = excluded.role`, role, now(), user, id, owner).Exec(ctx))
}

func (s *Store) DeleteShare(ctx context.Context, owner, id, user string) error {
	return affected(s.db.NewRaw(`DELETE FROM document_shares WHERE document_id = ? AND user_id = ?
		AND document_id IN (SELECT id FROM documents WHERE space_id = ?)`, id, user, owner).Exec(ctx))
}

// moveShares gives account what is shared with person from, in the transaction deleting them, once their friendships are
// the account's.
func moveShares(ctx context.Context, tx bun.Tx, from, to string) error {
	_, err := tx.NewRaw(`INSERT OR IGNORE INTO document_shares SELECT s.document_id, ?, s.role, s.created_at FROM document_shares AS s
		JOIN documents AS d ON d.id = s.document_id WHERE s.user_id = ? AND d.space_id != ?`, to, from, to).Exec(ctx)
	return mapErr(err)
}
