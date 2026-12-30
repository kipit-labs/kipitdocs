package sqlite

import (
	"context"
	"strings"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

var _ domain.TagRuleRepository = (*Store)(nil)

type tagRuleRow struct {
	bun.BaseModel `bun:"table:tag_rules,alias:r"`

	ID      string `bun:"id,pk"`
	OwnerID string
	Text    string
	Tag     string
}

// ruled is what a rule's tag goes to: the documents with its words that lack the tag and have room for it. Its values
// are ruledBy's.
const ruled = ` FROM documents_fts JOIN documents AS d ON d.seq = documents_fts.rowid
	WHERE documents_fts MATCH ? AND d.owner_id = ? AND d.deleted_at IS NULL
	AND NOT EXISTS (SELECT 1 FROM document_tags WHERE document_id = d.id AND lower(name) = lower(?))
	AND (SELECT count(*) FROM document_tags WHERE document_id = d.id) < ?`

func ruledBy(r tagRuleRow) []any {
	// Quoted, its words follow each other, and none is an operator of FTS5.
	return []any{`"` + strings.Join(domain.Words(r.Text), " ") + `"`, r.OwnerID, r.Tag, domain.MaxTags}
}

func (s *Store) ListTagRules(ctx context.Context, owner string) ([]domain.TagRule, error) {
	rows, err := tagRules(ctx, s.db, owner)
	if err != nil {
		return nil, err
	}
	out := make([]domain.TagRule, len(rows))
	for i, r := range rows {
		out[i] = domain.TagRule{ID: r.ID, Text: r.Text, Tag: r.Tag}
		if err := s.db.NewRaw("SELECT count(*)"+ruled, ruledBy(r)...).Scan(ctx, &out[i].Missing); err != nil {
			return nil, mapErr(err)
		}
	}
	return out, nil
}

func tagRules(ctx context.Context, db bun.IDB, owner string) ([]tagRuleRow, error) {
	var rows []tagRuleRow
	err := db.NewSelect().Model(&rows).Where("owner_id = ?", owner).Order("id").Scan(ctx)
	return rows, mapErr(err)
}

func (s *Store) AddTagRule(ctx context.Context, owner string, r domain.TagRule) error {
	_, err := s.db.NewInsert().Model(&tagRuleRow{ID: r.ID, OwnerID: owner, Text: r.Text, Tag: r.Tag}).
		On("CONFLICT (owner_id, text, tag) DO NOTHING").Exec(ctx)
	return mapErr(err)
}

func (s *Store) DeleteTagRule(ctx context.Context, owner, id string) error {
	return affected(s.db.NewDelete().Model((*tagRuleRow)(nil)).Where("id = ? AND owner_id = ?", id, owner).Exec(ctx))
}

func (s *Store) ApplyTagRule(ctx context.Context, owner, id string) error {
	var r tagRuleRow
	if err := s.db.NewSelect().Model(&r).Where("id = ? AND owner_id = ?", id, owner).Scan(ctx); err != nil {
		return mapErr(err)
	}
	return applyTagRule(ctx, s.db, r, "")
}

// applyTagRule gives r's tag to the document id, or for "" to all that lack it.
func applyTagRule(ctx context.Context, db bun.IDB, r tagRuleRow, id string) error {
	_, err := db.NewRaw("INSERT INTO document_tags (document_id, name) SELECT d.id, ?"+ruled+" AND (? = '' OR d.id = ?)",
		append(append([]any{r.Tag}, ruledBy(r)...), id, id)...).Exec(ctx)
	return mapErr(err)
}
