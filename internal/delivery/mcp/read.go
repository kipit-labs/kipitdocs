package mcp

import (
	"context"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

// textSize is how many characters of a document's text a call gives: about ten pages.
const textSize = 20_000

func (t *tools) addReads(srv *mcp.Server) {
	no := false
	reads := func(name, title, description string) *mcp.Tool {
		return &mcp.Tool{Name: name, Title: title, Description: description,
			Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &no}}
	}
	add(t, srv, reads("search_documents", "Search documents",
		"The documents with every word of query in their title or text, the closest first; without a query, all of them, the latest dated first. 50 a page, without their text."),
		t.searchDocuments)
	add(t, srv, reads("get_document", "Read a document", "A document with the text read in it, 20 000 characters a call."), t.getDocument)
	add(t, srv, reads("list_tags", "List tags", "The tags and how many documents have each."), t.listTags)
}

// document is one as an agent sees it.
type document struct {
	ID      string        `json:"id"`
	Title   string        `json:"title"`
	Date    string        `json:"date,omitempty" jsonschema:"the day on the document, YYYY-MM-DD; left out when none was found"`
	Tags    []string      `json:"tags"`
	Pages   int           `json:"pages,omitempty" jsonschema:"left out until it is read"`
	Status  domain.Status `json:"status" jsonschema:"waiting (its text isn't read yet), read or failed (it couldn't be read)"`
	AddedAt time.Time     `json:"addedAt"`
	Excerpt string        `json:"excerpt,omitempty" jsonschema:"where in its text the query matched"`
}

// unmarked takes away what marks the matches in a snippet.
var unmarked = strings.NewReplacer("\x02", "", "\x03", "")

func documentOf(d domain.Document) document {
	return document{ID: d.ID, Title: d.Title, Date: d.Date, Tags: d.Tags, Pages: d.Pages, Status: d.Status, AddedAt: d.CreatedAt,
		Excerpt: unmarked.Replace(d.Snippet)}
}

type searchIn struct {
	Query string `json:"query,omitempty" jsonschema:"words, or the starts of words, accents and capitals or not"`
	Tag   string `json:"tag,omitempty" jsonschema:"only the documents with this tag, written as list_tags does"`
	Skip  int    `json:"skip,omitempty" jsonschema:"the last answer's next, for the page after"`
}

type searchOut struct {
	Documents []document `json:"documents"`
	Next      int        `json:"next,omitempty" jsonschema:"skip for the next page; left out on the last"`
}

func (t *tools) searchDocuments(ctx context.Context, owner string, in searchIn) (searchOut, error) {
	p, err := t.docs.List(ctx, owner, domain.Kept, in.Query, in.Tag, in.Skip)
	if err != nil {
		return searchOut{}, err
	}
	out := searchOut{Documents: make([]document, len(p.Documents)), Next: p.Next}
	for i, d := range p.Documents {
		out.Documents[i] = documentOf(d)
	}
	return out, nil
}

type getIn struct {
	ID   string `json:"id"`
	Skip int    `json:"skip,omitempty" jsonschema:"the last answer's next, for the rest of a long text"`
}

type getOut struct {
	document
	Text string `json:"text"`
	Next int    `json:"next,omitempty" jsonschema:"skip for the rest of the text; left out at its end"`
}

func (t *tools) getDocument(ctx context.Context, owner string, in getIn) (getOut, error) {
	d, err := t.docs.Get(ctx, owner, in.ID)
	if err != nil {
		return getOut{}, err
	}
	if d.DeletedAt != nil { // its owner threw it away: no search gives it either
		return getOut{}, domain.ErrNotFound
	}
	text := []rune(d.Text)
	start := min(max(in.Skip, 0), len(text))
	end := min(start+textSize, len(text))
	out := getOut{document: documentOf(d), Text: string(text[start:end])}
	if end < len(text) {
		out.Next = end
	}
	return out, nil
}

type tagsOut struct {
	Tags []domain.Tag `json:"tags"`
}

func (t *tools) listTags(ctx context.Context, owner string, _ struct{}) (tagsOut, error) {
	tags, err := t.docs.Tags(ctx, owner)
	return tagsOut{tags}, err
}
