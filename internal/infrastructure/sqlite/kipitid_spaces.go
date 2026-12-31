package sqlite

import (
	"context"
	"time"

	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social/spaces"
	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitdocs/internal/ids"
)

// SyncedSpaces is the store as kipitid's sync writes the spaces it holds: ids are kipitid's, each space here has its own.
type SyncedSpaces struct{ *Store }

var _ client.SpaceCopy = SyncedSpaces{}

// PutSpace gives the space here the name and the members of kipitid's sp. One not here yet is made waiting.
func (s SyncedSpaces) PutSpace(ctx context.Context, sp spaces.Space) error {
	return s.synced(ctx, func(ctx context.Context, tx bun.Tx) error {
		var id string
		if err := tx.NewRaw(`INSERT INTO spaces (id, name, created_at, kipitid_space, waiting) VALUES (?, ?, ?, ?, 1)
			ON CONFLICT (kipitid_space) DO UPDATE SET name = excluded.name RETURNING id`, ids.New(), sp.Name, now(), sp.ID).Scan(ctx, &id); err != nil {
			return mapErr(err)
		}
		in := []string{""} // NOT IN (NULL), of no ids, holds for nobody
		for _, m := range sp.Members {
			in = append(in, m.PersonID)
			if _, err := tx.NewRaw(`INSERT INTO space_members (space_id, user_id, role, created_at) VALUES (?, ?, ?, ?)
				ON CONFLICT DO UPDATE SET role = excluded.role`, id, m.PersonID, m.Role, now()).Exec(ctx); err != nil {
				return mapErr(err)
			}
		}
		_, err := tx.NewRaw("DELETE FROM space_members WHERE space_id = ? AND user_id NOT IN (?)", id, bun.List(in)).Exec(ctx)
		return mapErr(err)
	})
}

// EmptySpace takes everyone out of the space: its documents stay, for who comes back.
func (s SyncedSpaces) EmptySpace(ctx context.Context, id string) error {
	return s.synced(ctx, func(ctx context.Context, tx bun.Tx) error {
		_, err := tx.NewRaw("DELETE FROM space_members WHERE space_id = (SELECT id FROM spaces WHERE kipitid_space = ?)", id).Exec(ctx)
		return mapErr(err)
	})
}

func (s SyncedSpaces) UnlinkSpace(ctx context.Context, id string) error {
	return s.synced(ctx, func(ctx context.Context, tx bun.Tx) error { return unlinkSpaces(ctx, tx, "kipitid_space = ?", id) })
}

// unlinkSpaces makes kipitid's spaces where holds the app's own, with the members they have. One never used here goes,
// and one with nobody left.
func unlinkSpaces(ctx context.Context, tx bun.Tx, where string, args ...any) error {
	if _, err := tx.NewRaw("DELETE FROM spaces WHERE waiting = 1 AND "+where, args...).Exec(ctx); err != nil {
		return mapErr(err)
	}
	var unlinked []string
	if err := tx.NewRaw("UPDATE spaces SET kipitid_space = NULL WHERE "+where+" RETURNING id", args...).Scan(ctx, &unlinked); err != nil {
		return mapErr(err)
	}
	for _, id := range unlinked {
		if _, err := tx.NewRaw("DELETE FROM spaces WHERE id = ? AND NOT EXISTS (SELECT 1 FROM space_members WHERE space_id = spaces.id)", id).
			Exec(ctx); err != nil {
			return mapErr(err)
		}
		// Those kipitid lets in here may be without an owner: the first of those with the most to say is one now.
		if _, err := tx.NewRaw(`UPDATE space_members SET role = 'owner' WHERE space_id = ?0
			AND NOT EXISTS (SELECT 1 FROM space_members WHERE space_id = ?0 AND role = 'owner')
			AND user_id = (SELECT user_id FROM space_members WHERE space_id = ?0
				ORDER BY role != 'editor', created_at, user_id LIMIT 1)`, id).Exec(ctx); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

func (s *Store) OnKipitid(ctx context.Context, user string) (bool, error) {
	ok, err := s.db.NewSelect().Model((*identityRow)(nil)).Where("user_id = ? AND issuer NOT LIKE ?", user, keptIssuers).Exists(ctx)
	return ok, mapErr(err)
}

func (s *Store) LinkSpace(ctx context.Context, id, kipitid string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := dropCopy(ctx, tx, kipitid); err != nil {
			return err
		}
		return affected(tx.NewRaw("UPDATE spaces SET kipitid_space = ? WHERE id = ? AND owner_id IS NULL AND kipitid_space IS NULL", kipitid, id).Exec(ctx))
	})
}

// dropCopy deletes what the sync made of kipitid's space, still waiting, for the one it is made or linked for.
func dropCopy(ctx context.Context, tx bun.Tx, kipitid string) error {
	_, err := tx.NewRaw("DELETE FROM spaces WHERE kipitid_space = ? AND waiting = 1", kipitid).Exec(ctx)
	return mapErr(err)
}

func (s *Store) StartSpace(ctx context.Context, id string) error {
	return affected(s.db.NewRaw("UPDATE spaces SET waiting = 0 WHERE id = ? AND owner_id IS NULL", id).Exec(ctx))
}

// kipitidMember is someone's place in a space of kipitid's.
type kipitidMember struct {
	SpaceID, Role string
	CreatedAt     time.Time
}

// kipitidPlaces are user's, to give back (putPlaces) to who is made again in their place.
func kipitidPlaces(ctx context.Context, tx bun.Tx, user string) (ms []kipitidMember, err error) {
	err = tx.NewRaw(`SELECT space_id, role, created_at FROM space_members
		WHERE user_id = ? AND space_id IN (SELECT id FROM spaces WHERE kipitid_space IS NOT NULL)`, user).Scan(ctx, &ms)
	return ms, mapErr(err)
}

func putPlaces(ctx context.Context, tx bun.Tx, user string, ms []kipitidMember) error {
	for _, m := range ms {
		if _, err := tx.NewRaw("INSERT INTO space_members (space_id, user_id, role, created_at) VALUES (?, ?, ?, ?)",
			m.SpaceID, user, m.Role, stamp(m.CreatedAt)).Exec(ctx); err != nil {
			return mapErr(err)
		}
	}
	return nil
}
