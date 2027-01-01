package sqlite

import (
	"context"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

var _ domain.PhotoRepository = (*Store)(nil)

type photoRow struct {
	bun.BaseModel `bun:"table:photos,alias:p"`

	ID        string `bun:"id,pk"`
	SpaceID   string
	AddedBy   string `bun:",nullzero"`
	Type      string
	Size      int64
	Width     int
	Height    int
	Seconds   int
	TakenAt   string
	UTCOffset string `bun:"utc_offset"`
	Lat       *float64
	Lon       *float64
	Hash      string
	CreatedAt time.Time

	Likes      int    `bun:"likes,scanonly"`
	Liked      bool   `bun:"liked,scanonly"`
	ByName     string `bun:"by_name,scanonly"`
	ByPicture  string `bun:"by_picture,scanonly"`
	ByAvatarID string `bun:"by_avatar_id,scanonly"`
}

func (r photoRow) domain() domain.Photo {
	p := domain.Photo{ID: r.ID, Type: r.Type, Size: r.Size, Hash: r.Hash, CreatedAt: r.CreatedAt, Likes: r.Likes, Liked: r.Liked,
		Look: domain.Look{Width: r.Width, Height: r.Height, Seconds: r.Seconds, TakenAt: r.TakenAt, Offset: r.UTCOffset}}
	if r.AddedBy != "" {
		p.AddedBy = &domain.Person{ID: r.AddedBy, Name: r.ByName, Picture: r.ByPicture, AvatarID: r.ByAvatarID}
	}
	if r.Lat != nil && r.Lon != nil {
		p.Place = &domain.Place{Lat: *r.Lat, Lon: *r.Lon}
	}
	return p
}

func (s *Store) AddPhoto(ctx context.Context, by, space string, p domain.Photo) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		row := photoRow{ID: p.ID, SpaceID: space, AddedBy: by, Type: p.Type, Size: p.Size, Width: p.Width, Height: p.Height, Seconds: p.Seconds,
			TakenAt: p.TakenAt, UTCOffset: p.Offset, Hash: p.Hash, CreatedAt: stamp(p.CreatedAt)}
		if p.Place != nil {
			row.Lat, row.Lon = &p.Place.Lat, &p.Place.Lon
		}
		if _, err := tx.NewInsert().Model(&row).Exec(ctx); err != nil {
			return mapErr(err)
		}
		return affected(tx.NewRaw("DELETE FROM loose_files WHERE id = ?", p.ID).Exec(ctx)) // swept already: no file
	})
}

func (s *Store) photos(me, space string, to any) *bun.SelectQuery {
	return s.db.NewSelect().Model(to).ColumnExpr("p.*").
		ColumnExpr("(SELECT count(*) FROM photo_likes WHERE photo_id = p.id) AS likes").
		ColumnExpr("EXISTS (SELECT 1 FROM photo_likes WHERE photo_id = p.id AND user_id = ?) AS liked", me).
		ColumnExpr("coalesce(u.name, '') AS by_name, coalesce(u.picture, '') AS by_picture, coalesce(u.avatar_id, '') AS by_avatar_id").
		Join("LEFT JOIN users AS u ON u.id = p.added_by").Where("p.space_id = ?", space)
}

func (s *Store) ListPhotos(ctx context.Context, me, space string) ([]domain.Photo, error) {
	var rows []photoRow
	err := s.photos(me, space, &rows).Where("p.id IN (SELECT id FROM photos WHERE space_id = ? ORDER BY id DESC LIMIT ?)", space, domain.MaxPhotos).
		OrderExpr("p.taken_at = '', p.taken_at, p.id").Scan(ctx)
	out := make([]domain.Photo, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, mapErr(err)
}

func (s *Store) GetPhoto(ctx context.Context, me, space, id string) (domain.Photo, error) {
	var r photoRow
	err := s.photos(me, space, &r).Where("p.id = ?", id).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) PhotoOf(ctx context.Context, space, hash string) (id string, err error) {
	err = s.db.NewRaw("SELECT id FROM photos WHERE space_id = ? AND hash = ?", space, hash).Scan(ctx, &id)
	return id, mapErr(err)
}

func (s *Store) LikePhoto(ctx context.Context, me, space, id string, like bool) error {
	if _, err := s.GetPhoto(ctx, me, space, id); err != nil {
		return err
	}
	query := "DELETE FROM photo_likes WHERE photo_id = ? AND user_id = ?"
	if like {
		query = "INSERT INTO photo_likes (photo_id, user_id) VALUES (?, ?) ON CONFLICT DO NOTHING"
	}
	_, err := s.db.NewRaw(query, id, me).Exec(ctx)
	return mapErr(err)
}

func (s *Store) DeletePhoto(ctx context.Context, space, id string) error {
	return affected(s.db.NewRaw("DELETE FROM photos WHERE id = ? AND space_id = ?", id, space).Exec(ctx))
}
