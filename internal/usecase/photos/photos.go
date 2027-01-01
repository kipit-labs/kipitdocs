// Package photos keeps the photos of shared spaces, which other kipit apps add and show.
package photos

import (
	"context"
	"io"
	"sync"
	"time"

	"github.com/kipit-labs/kipitdocs/internal/domain"
	"github.com/kipit-labs/kipitdocs/internal/ids"
)

// unsentAfter is when a file no photo came to have goes: past the time one may take to come.
const unsentAfter = time.Hour

type Service struct {
	repo   domain.PhotoRepository
	files  domain.FileStore
	reader domain.PhotoReader
	clock  domain.Clock
	// looking has one photo looked at at a time: each takes its pixels in memory.
	looking sync.Mutex
	// coming are the videos a piece of is being written.
	coming sync.Map
	// settling has one Settle at a time: a second would take what the first moved for deleted.
	settling sync.Mutex
	// whole says a video is, for Run.
	whole chan struct{}
}

func NewService(repo domain.PhotoRepository, files domain.FileStore, reader domain.PhotoReader, clock domain.Clock) *Service {
	return &Service{repo: repo, files: files, reader: reader, clock: clock, whole: make(chan struct{}, 1)}
}

// Add keeps the photo r streams as one me adds to the space; one it has already is that one.
func (s *Service) Add(ctx context.Context, me string, sp domain.Space, r io.Reader) (domain.Photo, error) {
	if err := sp.Can(domain.Editor); err != nil {
		return domain.Photo{}, err
	}
	p := domain.Photo{ID: ids.New(), CreatedAt: s.clock.Now()}
	// Noted as no photo's before it is written: whatever happens until AddPhoto, the file goes (documents.Sweep).
	if err := s.repo.AddLooseFile(ctx, p.ID, p.CreatedAt.Add(unsentAfter)); err != nil {
		return p, err
	}
	err := s.keep(ctx, me, sp.ID, &p, r)
	if err == nil {
		return s.repo.GetPhoto(ctx, me, sp.ID, p.ID)
	}
	_ = s.files.Remove(context.WithoutCancel(ctx), p.ID) // else within the hour
	if domain.IsKind(err, domain.ErrConflict) {
		id, err := s.repo.PhotoOf(ctx, sp.ID, p.Hash)
		if err != nil {
			return p, err
		}
		return s.repo.GetPhoto(ctx, me, sp.ID, id)
	}
	return p, err
}

func (s *Service) keep(ctx context.Context, me, space string, p *domain.Photo, r io.Reader) error {
	r, err := s.reader.Plain(ctx, r)
	if err != nil {
		return err
	}
	f, err := s.files.Save(ctx, p.ID, r)
	if err != nil {
		return err
	}
	if f.Type == "application/pdf" {
		return domain.ErrInvalidFile
	}
	p.Type, p.Size, p.Hash = f.Type, f.Size, f.Hash
	path, done, err := s.files.Local(ctx, p.ID)
	if err != nil {
		return err
	}
	defer done()
	s.looking.Lock()
	p.Look, err = s.reader.Look(path)
	s.looking.Unlock()
	if err != nil {
		return err
	}
	if err := s.files.SaveThumb(ctx, p.ID, p.Thumb); err != nil {
		return err
	}
	return s.repo.AddPhoto(ctx, me, space, *p)
}

func (s *Service) List(ctx context.Context, me string, sp domain.Space) ([]domain.Photo, error) {
	return s.repo.ListPhotos(ctx, me, sp.ID)
}

// Open is the photo and its file, or its thumbnail.
func (s *Service) Open(ctx context.Context, me string, sp domain.Space, id string, thumb bool) (domain.Photo, io.ReadSeekCloser, error) {
	p, err := s.repo.GetPhoto(ctx, me, sp.ID, id)
	if err != nil {
		return p, nil, err
	}
	open := s.files.Open
	if thumb {
		open = s.files.OpenThumb
	}
	f, err := open(ctx, id)
	return p, f, err
}

// Like has me like the photo, or no more. Everyone in the space may.
func (s *Service) Like(ctx context.Context, me string, sp domain.Space, id string, like bool) error {
	return s.repo.LikePhoto(ctx, me, sp.ID, id, like)
}

// CanDelete is whether me may delete the photo: they added it and may still add some, or they own the space.
func CanDelete(me string, sp domain.Space, p domain.Photo) bool {
	return sp.Role == domain.Owner || sp.Can(domain.Editor) == nil && p.AddedBy != nil && p.AddedBy.ID == me
}

func (s *Service) Delete(ctx context.Context, me string, sp domain.Space, id string) error {
	p, err := s.repo.GetPhoto(ctx, me, sp.ID, id)
	if err != nil {
		return err
	}
	if !CanDelete(me, sp, p) {
		return domain.ErrRole
	}
	return s.repo.DeletePhoto(ctx, sp.ID, id)
}
