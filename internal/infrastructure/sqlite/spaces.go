package sqlite

import (
	"context"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

var _ domain.SpaceRepository = (*Store)(nil)

// mySpaces are the spaces of user, its argument, with their role in each.
const mySpaces = `SELECT s.id, s.name, s.owner_id IS NOT NULL AS personal, s.waiting,
	coalesce(s.kipitid_space, '') AS kipitid, s.kipitid_space IS NOT NULL AS linked, m.role FROM spaces AS s
	JOIN space_members AS m ON m.space_id = s.id AND m.user_id = ?`

func (s *Store) ListSpaces(ctx context.Context, user string) ([]domain.Space, error) {
	out := []domain.Space{}
	err := s.db.NewRaw(mySpaces+" ORDER BY s.owner_id IS NULL, lower(s.name), s.id", user).Scan(ctx, &out)
	return out, mapErr(err)
}

func (s *Store) GetSpace(ctx context.Context, user, id string) (domain.Space, error) {
	var sp domain.Space
	err := s.db.NewRaw(mySpaces+" WHERE s.id = ?", user, id).Scan(ctx, &sp)
	return sp, mapErr(err)
}

func (s *Store) GetKipitidSpace(ctx context.Context, user, kipitid string) (domain.Space, error) {
	var sp domain.Space
	err := s.db.NewRaw(mySpaces+" WHERE s.kipitid_space = ?", user, kipitid).Scan(ctx, &sp)
	return sp, mapErr(err)
}

func (s *Store) SpaceOf(ctx context.Context, user, document string) (domain.Space, error) {
	var sp domain.Space
	err := s.db.NewRaw(mySpaces+" WHERE s.id = (SELECT space_id FROM documents WHERE id = ?)", user, document).Scan(ctx, &sp)
	return sp, mapErr(err)
}

func (s *Store) CreateSpace(ctx context.Context, user string, sp domain.Space, at time.Time) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := dropCopy(ctx, tx, sp.Kipitid); err != nil {
			return err
		}
		if _, err := tx.NewRaw("INSERT INTO spaces (id, name, created_at, kipitid_space) VALUES (?, ?, ?, nullif(?, ''))", sp.ID, sp.Name, stamp(at), sp.Kipitid).
			Exec(ctx); err != nil {
			return mapErr(err)
		}
		_, err := tx.NewRaw("INSERT INTO space_members (space_id, user_id, role, created_at) VALUES (?, ?, ?, ?)",
			sp.ID, user, domain.Owner, stamp(at)).Exec(ctx)
		return mapErr(err)
	})
}

func (s *Store) RenameSpace(ctx context.Context, id, name string) error {
	return affected(s.db.NewRaw("UPDATE spaces SET name = ? WHERE id = ? AND owner_id IS NULL", name, id).Exec(ctx))
}

func (s *Store) DeleteSpace(ctx context.Context, id string) error {
	return affected(s.db.NewRaw("DELETE FROM spaces WHERE id = ? AND owner_id IS NULL", id).Exec(ctx))
}

func (s *Store) ListMembers(ctx context.Context, id string) ([]domain.Member, error) {
	return people(ctx, s.db.NewRaw(`SELECT u.id, u.name, u.picture, u.avatar_id, m.role FROM space_members AS m
		JOIN users AS u ON u.id = m.user_id WHERE m.space_id = ? ORDER BY lower(u.name), u.id`, id))
}

func (s *Store) PutMember(ctx context.Context, by, id, user string, role domain.Role) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		err := affected(tx.NewRaw("UPDATE space_members SET role = ? WHERE space_id = ? AND user_id = ?", role, id, user).Exec(ctx))
		if domain.IsKind(err, domain.ErrNotFound) {
			return affected(tx.NewRaw(`INSERT INTO space_members (space_id, user_id, role, created_at)
				SELECT s.id, u.id, ?, ? FROM spaces AS s JOIN space_members AS m ON m.space_id = s.id AND m.user_id = ?
				JOIN users AS u ON u.id = ? WHERE s.id = ? AND s.owner_id IS NULL AND `+areFriends("m.user_id", "u.id"),
				role, now(), by, user, id).Exec(ctx))
		} else if err != nil {
			return err
		}
		var owned bool
		if err := tx.NewRaw("SELECT EXISTS (SELECT 1 FROM space_members WHERE space_id = ? AND role = ?)", id, domain.Owner).Scan(ctx, &owned); err != nil {
			return mapErr(err)
		}
		if !owned {
			return domain.ErrConflict // undone with the transaction
		}
		return nil
	})
}

func (s *Store) RemoveMember(ctx context.Context, id, user string) error {
	return affected(s.db.NewRaw(`DELETE FROM space_members WHERE space_id = ? AND user_id = ?
		AND space_id IN (SELECT id FROM spaces WHERE owner_id IS NULL)`, id, user).Exec(ctx))
}

// moveMembers gives account the shared spaces of person from, in the transaction deleting them.
func moveMembers(ctx context.Context, tx bun.Tx, from, to string) error {
	_, err := tx.NewRaw(`INSERT OR IGNORE INTO space_members SELECT space_id, ?, role, created_at FROM space_members
		WHERE user_id = ? AND space_id IN (SELECT id FROM spaces WHERE owner_id IS NULL)`, to, from).Exec(ctx)
	return mapErr(err)
}

func (s *Store) MoveDocument(ctx context.Context, from, id, to string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := affected(tx.NewRaw("UPDATE documents SET space_id = ? WHERE id = ? AND space_id = ? AND deleted_at IS NULL", to, id, from).
			Exec(ctx)); err != nil {
			return err
		}
		_, err := tx.NewRaw("DELETE FROM document_shares WHERE document_id = ?", id).Exec(ctx)
		return mapErr(err)
	})
}
