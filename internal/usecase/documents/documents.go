// Package documents holds the documents of a space, a person's own having their id: adding, finding and changing them, and reading their text.
package documents

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/kipit-labs/kipitdocs/internal/domain"
	"github.com/kipit-labs/kipitdocs/internal/ids"
)

const (
	MaxTitle = 200
	MaxTag   = 40
	// trashTime is how long a document stays in the trash. The app says so: change its words together.
	trashTime = 30 * 24 * time.Hour
	// maxWords is how many words of a search count.
	maxWords = 20
	pageSize = 50

	// UploadTime is how long a file may take to come: past unsentAfter it goes, as no document has it.
	UploadTime  = 10 * time.Minute
	unsentAfter = time.Hour
	// sweepEvery is how often the files no document has are removed, sweepBatch at a time.
	sweepEvery = time.Minute
	sweepBatch = 500
	// readTime is how long one document may take to read.
	readTime = 30 * time.Minute
)

var (
	ErrInvalidTitle = domain.Coded(domain.ErrInvalid, "invalid_title", "a title is 1 to 200 characters")
	ErrInvalidDate  = domain.Coded(domain.ErrInvalid, "invalid_date", "a date is YYYY-MM-DD")
	ErrInvalidTags  = domain.Coded(domain.ErrInvalid, "invalid_tags", "a document has 20 tags at most, of 1 to 40 characters")
)

type Service struct {
	repo   domain.DocumentRepository
	files  domain.FileStore
	reader domain.Reader
	clock  domain.Clock
	// wake says a document waits.
	wake chan struct{}
}

func NewService(repo domain.DocumentRepository, files domain.FileStore, reader domain.Reader, clock domain.Clock) *Service {
	return &Service{repo: repo, files: files, reader: reader, clock: clock, wake: make(chan struct{}, 1)}
}

// Add keeps the file r streams as a document me adds to space, titled after its name, and has it read.
func (s *Service) Add(ctx context.Context, me, space, name string, r io.Reader) (domain.Document, error) {
	d, had, err := s.add(ctx, me, space, name, r)
	if had {
		return domain.Document{}, domain.ErrDuplicate
	}
	return d, err
}

// add is Add; had says the space has the file already, in d.
func (s *Service) add(ctx context.Context, me, space, name string, r io.Reader) (d domain.Document, had bool, err error) {
	d = domain.Document{ID: ids.New(), Title: titleOf(name), Tags: []string{}, Status: domain.Waiting, CreatedAt: s.clock.Now()}
	// Noted as no document's before it is written: whatever happens until AddDocument, the file goes.
	if err := s.repo.AddLooseFile(ctx, d.ID, s.clock.Now().Add(unsentAfter)); err != nil {
		return domain.Document{}, false, err
	}
	f, err := s.files.Save(ctx, d.ID, r)
	if err != nil {
		return domain.Document{}, false, err
	}
	d.Type, d.Size, d.Hash = f.Type, f.Size, f.Hash
	if err := s.repo.AddDocument(ctx, me, space, d); domain.IsKind(err, domain.ErrConflict) {
		_ = s.files.Remove(ctx, d.ID) // else within the hour, by Sweep
		// In the trash, it is wanted again.
		id, err := s.repo.RestoreFile(ctx, space, f.Hash)
		if domain.IsKind(err, domain.ErrNotFound) {
			d, err := s.repo.GetFile(ctx, space, f.Hash)
			return d, err == nil, err
		} else if err != nil {
			return domain.Document{}, false, err
		}
		s.poke()
		d, err := s.repo.GetDocument(ctx, space, id)
		return d, false, err
	} else if err != nil {
		return domain.Document{}, false, err
	}
	s.poke()
	return d, false, nil
}

// titleOf is the title a file's name gives, without its extension.
func titleOf(name string) string {
	name = strings.TrimSuffix(name, filepath.Ext(name))
	name = strings.Join(strings.FieldsFunc(name, func(r rune) bool { return r == '_' || unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	name = strings.ToValidUTF8(name, "")
	if r := []rune(name); len(r) > MaxTitle {
		name = string(r[:MaxTitle])
	}
	if name == "" {
		return "Document"
	}
	return name
}

// Page is a part of a list; Next is the offset of the one after, 0 for none.
type Page struct {
	Documents []domain.Document `json:"documents"`
	Next      int               `json:"next,omitempty"`
}

// List is space's documents of view, or for SharedWithMe those shared with whose own it is, with every word of q and
// tag, when given, from offset on.
func (s *Service) List(ctx context.Context, space string, view domain.View, q, tag string, offset int) (Page, error) {
	switch view {
	case domain.ToSort, domain.Trash:
	case domain.SharedWithMe: // its tags are its owner's: it isn't found by them
		tag = ""
	default:
		view = domain.Kept
	}
	words := domain.Words(q)
	if len(words) == 0 && strings.TrimSpace(q) != "" { // "€" is no word: it finds nothing rather than everything
		return Page{Documents: []domain.Document{}}, nil
	}
	offset = max(offset, 0)
	docs, err := s.repo.ListDocuments(ctx, space, domain.DocumentFilter{View: view, Words: words[:min(len(words), maxWords)], Tag: tag,
		Offset: offset, Limit: pageSize + 1})
	p := Page{Documents: docs}
	if len(docs) > pageSize {
		p.Documents, p.Next = docs[:pageSize], offset+pageSize
	}
	return p, err
}

func (s *Service) Counts(ctx context.Context, space string) (domain.Counts, error) {
	return s.repo.CountDocuments(ctx, space)
}

// Get is a document of owner's own space: what an agent may read.
func (s *Service) Get(ctx context.Context, owner, id string) (domain.Document, error) {
	return s.repo.GetDocument(ctx, owner, id)
}

// Open is the document in me's Reach and its file.
func (s *Service) Open(ctx context.Context, me, id string) (domain.Document, io.ReadSeekCloser, error) {
	d, err := s.Reach(ctx, me, id)
	if err != nil {
		return d, nil, err
	}
	f, err := s.files.Open(ctx, id)
	return d, f, err
}

// Edit is a change to a document; nil fields stay.
type Edit struct {
	Title *string `json:"title"`
	// Date is "" for none.
	Date *string   `json:"date"`
	Tags *[]string `json:"tags"`
	// Sorted takes it out of those to sort, as it is.
	Sorted *bool `json:"sorted"`
}

// OpenThumb is the thumbnail of the document id in me's Reach.
func (s *Service) OpenThumb(ctx context.Context, me, id string) (io.ReadSeekCloser, error) {
	if _, err := s.Reach(ctx, me, id); err != nil {
		return nil, err
	}
	return s.files.OpenThumb(ctx, id)
}

// Edit changes the document id in me's Reach; a friend's, as Editor, its title and date alone.
func (s *Service) Edit(ctx context.Context, me, id string, e Edit) (domain.Document, error) {
	d, err := s.Reach(ctx, me, id)
	if err != nil {
		return d, err
	}
	if d.Shared != nil && (d.Shared.Role != domain.Editor || e.Tags != nil || e.Sorted != nil) {
		return d, domain.ErrRole
	}
	space := me
	if d.Space != nil {
		if err := d.Space.Can(domain.Editor); err != nil {
			return d, err
		}
		space = d.Space.ID
	}
	if e.Title != nil {
		d.Title = strings.TrimSpace(*e.Title)
		if n := utf8.RuneCountInString(d.Title); n == 0 || n > MaxTitle {
			return d, ErrInvalidTitle
		}
	}
	if e.Date != nil {
		if _, err := time.Parse(time.DateOnly, *e.Date); err != nil && *e.Date != "" {
			return d, ErrInvalidDate
		}
		d.Date = *e.Date
	}
	if e.Tags != nil {
		d.Tags = []string{}
		for _, t := range *e.Tags {
			t, ok := cleanTag(t)
			if !ok {
				return d, ErrInvalidTags
			}
			if !slices.ContainsFunc(d.Tags, func(o string) bool { return strings.EqualFold(o, t) }) {
				d.Tags = append(d.Tags, t)
			}
		}
		if len(d.Tags) > domain.MaxTags {
			return d, ErrInvalidTags
		}
	}
	if e.Sorted != nil {
		d.Sorted = *e.Sorted
	}
	if d.Shared != nil {
		return d, s.repo.EditShared(ctx, me, d)
	}
	return d, s.repo.EditDocument(ctx, space, d)
}

// Trash moves the document to the trash, where it stays trashTime.
func (s *Service) Trash(ctx context.Context, me, id string) error {
	space, err := s.at(ctx, me, id, domain.Editor)
	if err != nil {
		return err
	}
	return s.repo.TrashDocument(ctx, space, id)
}

func (s *Service) Restore(ctx context.Context, me, id string) error {
	space, err := s.at(ctx, me, id, domain.Editor)
	if err != nil {
		return err
	}
	if err := s.repo.RestoreDocument(ctx, space, id); err != nil {
		return err
	}
	s.poke() // it may not have been read yet
	return nil
}

// DeleteTrashed deletes the document of the trash for good, which in a shared space its owners alone do. Sweep removes
// the file.
func (s *Service) DeleteTrashed(ctx context.Context, me, id string) error {
	space, err := s.at(ctx, me, id, domain.Owner)
	if err != nil {
		return err
	}
	return s.repo.DeleteTrashed(ctx, space, id)
}

// EmptyTrash is DeleteTrashed of all of space's trash.
func (s *Service) EmptyTrash(ctx context.Context, space string) error {
	return s.repo.DeleteTrashed(ctx, space, "")
}

func (s *Service) Tags(ctx context.Context, space string) ([]domain.Tag, error) {
	return s.repo.ListTags(ctx, space)
}

// ReadAgain has the document read once more.
func (s *Service) ReadAgain(ctx context.Context, me, id string) error {
	space, err := s.at(ctx, me, id, domain.Editor)
	if err != nil {
		return err
	}
	if err := s.repo.ReadAgain(ctx, space, id); err != nil {
		return err
	}
	s.poke()
	return nil
}

func (s *Service) poke() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// ReadWaiting reads the documents waiting, one at a time: reading takes a whole core.
func (s *Service) ReadWaiting(ctx context.Context, log *slog.Logger) error {
	for {
		d, err := s.repo.NextToRead(ctx)
		if domain.IsKind(err, domain.ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		status := domain.Read
		reading, err := s.read(ctx, d)
		if ctx.Err() != nil { // stopping: it still waits, for the next start
			return ctx.Err()
		}
		if errors.Is(err, errNoFile) { // the bucket is down, say: it still waits, for the next minute
			return err
		}
		if err != nil {
			log.Warn("reading a document", "id", d.ID, "err", err)
			status = domain.Failed
		}
		if reading.Thumb != nil {
			if err := s.files.SaveThumb(ctx, d.ID, reading.Thumb); err != nil {
				log.Warn("keeping a thumbnail", "id", d.ID, "err", err)
				reading.Thumb = nil
			}
		}
		found := domain.Found{Was: d.Title, Title: d.Title, Date: FindDate(reading.Text, s.clock.Now())}
		if title := FindTitle(reading.Text); title != "" && isMachineName(d.Title) {
			found.Title = title
		}
		err = s.repo.SaveReading(ctx, d.ID, status, reading, found)
		if domain.IsKind(err, domain.ErrNotFound) { // deleted meanwhile: its file may be gone before its thumbnail came
			err = s.files.Remove(ctx, d.ID)
		}
		if err != nil {
			return err
		}
	}
}

// errNoFile is a file that can't be had for now, whatever is in it.
var errNoFile = errors.New("the document's file can't be had")

func (s *Service) read(ctx context.Context, d domain.Document) (domain.Reading, error) {
	ctx, cancel := context.WithTimeout(ctx, readTime)
	defer cancel()
	path, done, err := s.files.Local(ctx, d.ID)
	if domain.IsKind(err, domain.ErrNotFound) {
		return domain.Reading{}, err
	} else if err != nil {
		return domain.Reading{}, fmt.Errorf("%w: %w", errNoFile, err)
	}
	defer done()
	return s.reader.Read(ctx, path, d.Type)
}

// Sweep empties the trash of what stayed its time, and removes the files no document has any more, or none came to have.
func (s *Service) Sweep(ctx context.Context) error {
	if err := s.repo.PurgeTrash(ctx, s.clock.Now().Add(-trashTime)); err != nil {
		return err
	}
	for {
		ids, err := s.repo.LooseFiles(ctx, sweepBatch)
		if err != nil || len(ids) == 0 {
			return err
		}
		for _, id := range ids {
			if err := s.files.Remove(ctx, id); err != nil {
				return err
			}
		}
		if err := s.repo.ForgetLooseFiles(ctx, ids); err != nil {
			return err
		}
	}
}

// Run reads the documents as they come and sweeps the files, until ctx ends.
func (s *Service) Run(ctx context.Context, log *slog.Logger) {
	go every(ctx, nil, func() {
		if err := s.Sweep(ctx); err != nil && ctx.Err() == nil {
			log.Warn("removing files", "err", err)
		}
	})
	every(ctx, s.wake, func() {
		if err := s.ReadWaiting(ctx, log); err != nil && ctx.Err() == nil {
			log.Warn("reading documents", "err", err)
		}
	})
}

// every runs f now, each time wake says so and at least every sweepEvery, until ctx ends.
func every(ctx context.Context, wake <-chan struct{}, f func()) {
	tick := time.NewTicker(sweepEvery)
	defer tick.Stop()
	for {
		f()
		select {
		case <-ctx.Done():
			return
		case <-wake:
		case <-tick.C:
		}
	}
}
