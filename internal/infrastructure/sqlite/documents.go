package sqlite

import (
	"context"
	"strings"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

var _ domain.DocumentRepository = (*Store)(nil)

type documentRow struct {
	bun.BaseModel `bun:"table:documents,alias:d"`

	Seq       int64  `bun:"seq,pk,autoincrement"`
	ID        string `bun:"id"`
	SpaceID   string
	AddedBy   string `bun:",nullzero"`
	Title     string
	Type      string
	Size      int64
	Pages     int
	Date      string
	Status    domain.Status
	Thumb     bool
	Text      string
	Hash      string
	CreatedAt time.Time
	Sorted    bool
	DeletedAt *time.Time
	Snippet   string   `bun:"snippet,scanonly"`
	Tags      []tagRow `bun:"rel:has-many,join:id=document_id"`
	// Of sharedWith alone.
	ShareRole  domain.Role `bun:"share_role,scanonly"`
	ByName     string      `bun:"by_name,scanonly"`
	ByPicture  string      `bun:"by_picture,scanonly"`
	ByAvatarID string      `bun:"by_avatar_id,scanonly"`
}

type tagRow struct {
	bun.BaseModel `bun:"table:document_tags,alias:t"`

	DocumentID string `bun:"document_id,pk"`
	Name       string `bun:"name,pk"`
}

func (r documentRow) domain() domain.Document {
	tags := make([]string, len(r.Tags))
	for i, t := range r.Tags {
		tags[i] = t.Name
	}
	var shared *domain.Shared
	if r.ShareRole != "" {
		shared = &domain.Shared{By: domain.Person{ID: r.SpaceID, Name: r.ByName, Picture: r.ByPicture, AvatarID: r.ByAvatarID}, Role: r.ShareRole}
	}
	return domain.Document{ID: r.ID, Title: r.Title, Type: r.Type, Size: r.Size, Pages: r.Pages, Date: r.Date, Tags: tags,
		Status: r.Status, Thumb: r.Thumb, CreatedAt: r.CreatedAt, Sorted: r.Sorted, DeletedAt: r.DeletedAt, Snippet: r.Snippet, Text: r.Text, Hash: r.Hash,
		Shared: shared}
}

func (s *Store) AddDocument(ctx context.Context, by, space string, d domain.Document) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		row := documentRow{ID: d.ID, SpaceID: space, AddedBy: by, Title: d.Title, Type: d.Type, Size: d.Size, Date: d.Date, Status: d.Status,
			Hash: d.Hash, CreatedAt: stamp(d.CreatedAt)}
		if _, err := tx.NewInsert().Model(&row).Exec(ctx); err != nil {
			return mapErr(err)
		}
		return affected(tx.NewRaw("DELETE FROM loose_files WHERE id = ?", d.ID).Exec(ctx)) // swept already: no file
	})
}

const toSort = `d.deleted_at IS NULL AND d.sorted = 0 AND d.status != 'waiting'
	AND (d.date = '' OR NOT EXISTS (SELECT 1 FROM document_tags WHERE document_id = d.id))`

var views = map[domain.View]string{domain.Kept: "d.deleted_at IS NULL", domain.ToSort: toSort, domain.Trash: "d.deleted_at IS NOT NULL"}

func (s *Store) CountDocuments(ctx context.Context, space string) (domain.Counts, error) {
	var c domain.Counts
	err := s.db.NewRaw("SELECT count(*) FILTER (WHERE "+toSort+"), count(*) FILTER (WHERE d.deleted_at IS NULL AND d.status = 'waiting')"+
		" FROM documents AS d WHERE d.space_id = ?", space).Scan(ctx, &c.ToSort, &c.Waiting)
	return c, mapErr(err)
}

func byName(q *bun.SelectQuery) *bun.SelectQuery { return q.OrderExpr("lower(t.name)") }

func (s *Store) ListDocuments(ctx context.Context, space string, f domain.DocumentFilter) ([]domain.Document, error) {
	var rows []documentRow
	q := s.db.NewSelect().Model(&rows).ExcludeColumn("text")
	if f.View == domain.SharedWithMe {
		q = sharedWith(q, space) // a person's own space has their id
	} else {
		q = q.Relation("Tags", byName).Where("d.space_id = ?", space).Where(views[f.View])
	}
	if len(f.Words) > 0 {
		terms := make([]string, len(f.Words))
		for i, w := range f.Words { // letters and digits alone, and quoted: no word is an operator of FTS5
			terms[i] = `"` + strings.ReplaceAll(w, `"`, "") + `"*`
		}
		q = q.Join("JOIN documents_fts ON documents_fts.rowid = d.seq").Where("documents_fts MATCH ?", strings.Join(terms, " ")).
			ColumnExpr("snippet(documents_fts, 1, char(2), char(3), '…', 16) AS snippet").
			// The title counts ten times the text.
			OrderExpr("bm25(documents_fts, 10.0, 1.0)")
	}
	if f.Tag != "" {
		q = q.Where("EXISTS (SELECT 1 FROM document_tags WHERE document_id = d.id AND name = ?)", f.Tag)
	}
	if f.View == domain.Trash { // the next to go last
		q = q.OrderExpr("d.deleted_at DESC")
	}
	err := q.OrderExpr("coalesce(nullif(d.date, ''), substr(d.created_at, 1, 10)) DESC, d.seq DESC").
		Limit(f.Limit).Offset(f.Offset).Scan(ctx)
	out := make([]domain.Document, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, mapErr(err)
}

func (s *Store) GetDocument(ctx context.Context, space, id string) (domain.Document, error) {
	var r documentRow
	err := s.db.NewSelect().Model(&r).Relation("Tags", byName).Where("d.id = ? AND d.space_id = ?", id, space).Scan(ctx)
	d := r.domain()
	if err != nil || r.AddedBy == "" {
		return d, mapErr(err)
	}
	d.AddedBy = &domain.Person{}
	err = s.db.NewRaw("SELECT id, name, picture, avatar_id FROM users WHERE id = ?", r.AddedBy).
		Scan(ctx, &d.AddedBy.ID, &d.AddedBy.Name, &d.AddedBy.Picture, &d.AddedBy.AvatarID)
	return d, mapErr(err)
}

func (s *Store) EditDocument(ctx context.Context, space string, d domain.Document) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := affected(tx.NewUpdate().Model((*documentRow)(nil)).Set("title = ?, date = ?, sorted = ?", d.Title, d.Date, d.Sorted).
			Where("id = ? AND space_id = ?", d.ID, space).Exec(ctx)); err != nil {
			return err
		}
		if _, err := tx.NewDelete().Model((*tagRow)(nil)).Where("document_id = ?", d.ID).Exec(ctx); err != nil || len(d.Tags) == 0 {
			return mapErr(err)
		}
		rows := make([]tagRow, len(d.Tags))
		for i, t := range d.Tags {
			rows[i] = tagRow{DocumentID: d.ID, Name: t}
		}
		_, err := tx.NewInsert().Model(&rows).Exec(ctx)
		return mapErr(err)
	})
}

func (s *Store) TrashDocument(ctx context.Context, space, id string) error {
	return affected(s.db.NewUpdate().Model((*documentRow)(nil)).Set("deleted_at = ?", now()).
		Where("id = ? AND space_id = ? AND deleted_at IS NULL", id, space).Exec(ctx))
}

func (s *Store) RestoreDocument(ctx context.Context, space, id string) error {
	return affected(s.db.NewUpdate().Model((*documentRow)(nil)).Set("deleted_at = NULL").
		Where("id = ? AND space_id = ? AND deleted_at IS NOT NULL", id, space).Exec(ctx))
}

func (s *Store) RestoreFile(ctx context.Context, space, hash string) (string, error) {
	var id string
	err := s.db.NewRaw("UPDATE documents SET deleted_at = NULL WHERE space_id = ? AND hash = ? AND deleted_at IS NOT NULL RETURNING id",
		space, hash).Scan(ctx, &id)
	return id, mapErr(err)
}

func (s *Store) GetFile(ctx context.Context, space, hash string) (domain.Document, error) {
	var r documentRow
	err := s.db.NewSelect().Model(&r).Where("d.space_id = ? AND d.hash = ?", space, hash).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) DeleteTrashed(ctx context.Context, space, id string) error {
	q := s.db.NewDelete().Model((*documentRow)(nil)).Where("space_id = ? AND deleted_at IS NOT NULL", space)
	if id == "" {
		_, err := q.Exec(ctx)
		return mapErr(err)
	}
	return affected(q.Where("id = ?", id).Exec(ctx))
}

func (s *Store) PurgeTrash(ctx context.Context, before time.Time) error {
	_, err := s.db.NewDelete().Model((*documentRow)(nil)).Where("deleted_at < ?", stamp(before)).Exec(ctx)
	return mapErr(err)
}

func (s *Store) ListTags(ctx context.Context, space string) ([]domain.Tag, error) {
	out := []domain.Tag{}
	err := s.db.NewRaw(`SELECT t.name, count(*) AS count FROM document_tags AS t JOIN documents AS d ON d.id = t.document_id
		WHERE d.space_id = ? AND d.deleted_at IS NULL GROUP BY t.name ORDER BY lower(t.name)`, space).Scan(ctx, &out)
	return out, mapErr(err)
}

func (s *Store) NextToRead(ctx context.Context) (domain.Document, error) {
	var r documentRow
	err := s.db.NewSelect().Model(&r).Where("d.status = ? AND d.deleted_at IS NULL", domain.Waiting).Order("d.seq").Limit(1).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) SaveReading(ctx context.Context, id string, status domain.Status, r domain.Reading, found domain.Found) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var space string
		q := tx.NewUpdate().Model((*documentRow)(nil)).Set("status = ?", status)
		if status == domain.Failed { // what was read before stays: its file may be gone
			q = q.Set("thumb = MAX(thumb, ?)", r.Thumb != nil)
		} else {
			q = q.Set("text = ?, pages = ?, thumb = ?", r.Text, r.Pages, r.Thumb != nil)
		}
		if err := q.
			Set("title = CASE WHEN title = ? THEN ? ELSE title END", found.Was, found.Title).
			Set("date = CASE WHEN date = '' THEN ? ELSE date END", found.Date).
			Where("id = ?", id).Returning("space_id").Scan(ctx, &space); err != nil {
			return mapErr(err)
		}
		rules, err := tagRules(ctx, tx, space)
		if err != nil {
			return err
		}
		for _, r := range rules {
			if err := applyTagRule(ctx, tx, r, id); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) ReadAgain(ctx context.Context, space, id string) error {
	return affected(s.db.NewUpdate().Model((*documentRow)(nil)).Set("status = ?", domain.Waiting).
		Where("id = ? AND space_id = ?", id, space).Exec(ctx))
}

func (s *Store) AddLooseFile(ctx context.Context, id string, due time.Time) error {
	_, err := s.db.NewRaw("INSERT INTO loose_files (id, due_at) VALUES (?, ?)", id, stamp(due)).Exec(ctx)
	return mapErr(err)
}

func (s *Store) LooseFiles(ctx context.Context, limit int) ([]string, error) {
	var ids []string
	err := s.db.NewRaw("SELECT id FROM loose_files WHERE due_at <= ? ORDER BY due_at LIMIT ?", now(), limit).Scan(ctx, &ids)
	return ids, mapErr(err)
}

func (s *Store) ForgetLooseFiles(ctx context.Context, ids []string) error {
	_, err := s.db.NewRaw("DELETE FROM loose_files WHERE id IN (?)", bun.List(ids)).Exec(ctx)
	return mapErr(err)
}
