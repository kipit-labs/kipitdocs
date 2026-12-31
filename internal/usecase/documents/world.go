package documents

import (
	"context"
	"io"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

// maxPaperText is how much of a document's text another app gets, in characters: a ticket's, whole.
const maxPaperText = 20_000

// Papers are a shared space's documents as another kipit app shows them: the first of the list, More when there are
// others.
type Papers struct {
	// Space is its id here.
	Space string `json:"space"`
	// CanAdd is whether the person may add one.
	CanAdd    bool    `json:"canAdd"`
	Documents []Paper `json:"documents"`
	More      bool    `json:"more"`
}

// Paper is one of them; its Text is only in the one asked for by its id.
type Paper struct {
	ID     string        `json:"id"`
	Title  string        `json:"title"`
	Type   string        `json:"type"`
	Date   string        `json:"date"`
	Status domain.Status `json:"status"`
	Text   string        `json:"text,omitempty"`
}

func paperOf(d domain.Document) Paper {
	return Paper{ID: d.ID, Title: d.Title, Type: d.Type, Date: d.Date, Status: d.Status}
}

func (s *Service) Papers(ctx context.Context, sp domain.Space) (Papers, error) {
	page, err := s.List(ctx, sp.ID, domain.Kept, "", "", 0)
	out := Papers{Space: sp.ID, CanAdd: sp.Can(domain.Editor) == nil, Documents: make([]Paper, len(page.Documents)), More: page.Next > 0}
	for i, d := range page.Documents {
		out.Documents[i] = paperOf(d)
	}
	return out, err
}

// AddPaper is Add, but for a file the space has already: that document.
func (s *Service) AddPaper(ctx context.Context, me string, sp domain.Space, name string, r io.Reader) (Paper, error) {
	d, _, err := s.add(ctx, me, sp.ID, name, r)
	return paperOf(d), err
}

// Paper is the space's document id, with its text once read; not one in the trash.
func (s *Service) Paper(ctx context.Context, sp domain.Space, id string) (Paper, error) {
	d, err := s.repo.GetDocument(ctx, sp.ID, id)
	if err != nil {
		return Paper{}, err
	}
	if d.DeletedAt != nil {
		return Paper{}, domain.ErrNotFound
	}
	p := paperOf(d)
	p.Text = d.Text
	if t := []rune(d.Text); len(t) > maxPaperText {
		p.Text = string(t[:maxPaperText])
	}
	return p, nil
}
