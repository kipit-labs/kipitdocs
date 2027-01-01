package sqlite

import (
	"context"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

const videoCols = "SELECT id, name, size, zone FROM video_uploads WHERE user_id = ? AND space_id = ?"

type videoRow struct {
	ID, Name string
	Size     int64
	Zone     string
}

func (r videoRow) domain() domain.VideoUpload {
	return domain.VideoUpload{ID: r.ID, Name: r.Name, Size: r.Size, Zone: r.Zone}
}

func (s *Store) StartVideo(ctx context.Context, me, space string, v domain.VideoUpload, due time.Time) (domain.VideoUpload, error) {
	var r videoRow
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		err := mapErr(tx.NewRaw(videoCols+" AND name = ? AND size = ?", me, space, v.Name, v.Size).Scan(ctx, &r))
		if !domain.IsKind(err, domain.ErrNotFound) {
			return err
		}
		r = videoRow{ID: v.ID, Name: v.Name, Size: v.Size, Zone: v.Zone}
		if _, err := tx.NewRaw("INSERT INTO loose_files (id, due_at) VALUES (?, ?)", v.ID, stamp(due)).Exec(ctx); err != nil {
			return err
		}
		_, err = tx.NewRaw("INSERT INTO video_uploads (id, space_id, user_id, name, size, zone) VALUES (?, ?, ?, ?, ?, ?)",
			v.ID, space, me, v.Name, v.Size, v.Zone).Exec(ctx)
		return err
	})
	return r.domain(), mapErr(err)
}

func (s *Store) GetVideo(ctx context.Context, me, space, id string) (domain.VideoUpload, error) {
	var r videoRow
	err := s.db.NewRaw(videoCols+" AND id = ?", me, space, id).Scan(ctx, &r)
	return r.domain(), mapErr(err)
}

func (s *Store) ListVideos(ctx context.Context, me, space string) ([]domain.VideoUpload, error) {
	var rows []videoRow
	err := s.db.NewRaw(videoCols+" ORDER BY id", me, space).Scan(ctx, &rows)
	out := make([]domain.VideoUpload, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, mapErr(err)
}

func (s *Store) DropVideo(ctx context.Context, me, space, id string) error {
	return affected(s.db.NewRaw("DELETE FROM video_uploads WHERE id = ? AND user_id = ? AND space_id = ?", id, me, space).Exec(ctx))
}

func (s *Store) VideoFiles(ctx context.Context) (ids []string, err error) {
	err = s.db.NewRaw("SELECT id FROM photos WHERE type LIKE 'video/%' ORDER BY id").Scan(ctx, &ids)
	return ids, mapErr(err)
}
