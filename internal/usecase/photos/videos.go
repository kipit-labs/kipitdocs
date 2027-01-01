package photos

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/kipit-labs/kipitdocs/internal/domain"
	"github.com/kipit-labs/kipitdocs/internal/ids"
)

const (
	// unfinishedFor is how long a video may take to come whole.
	unfinishedFor = 7 * 24 * time.Hour
	maxName       = 255
	// settleEvery is how often a video whose move to the bucket failed is tried again.
	settleEvery = time.Hour
)

// Start is the video called name that me sends to the space, in pieces: the one under way when it is that one again.
// zone is the time zone it was taken in, "" for UTC.
func (s *Service) Start(ctx context.Context, me string, sp domain.Space, name string, size int64, zone string) (domain.VideoUpload, error) {
	if err := sp.Can(domain.Editor); err != nil {
		return domain.VideoUpload{}, err
	}
	name = strings.ToValidUTF8(strings.TrimSpace(name), "")
	if name == "" || len(name) > maxName || size < 1 {
		return domain.VideoUpload{}, domain.ErrInvalid
	}
	if size > domain.MaxVideoBytes {
		return domain.VideoUpload{}, domain.ErrFileTooBig
	}
	if _, err := time.LoadLocation(zone); err != nil {
		zone = ""
	}
	v, err := s.repo.StartVideo(ctx, me, sp.ID, domain.VideoUpload{ID: ids.New(), Name: name, Size: size, Zone: zone}, s.clock.Now().Add(unfinishedFor))
	if err == nil {
		v.Sent, err = s.files.Sent(ctx, v.ID)
	}
	return v, err
}

// Uploads are the videos me didn't finish sending to the space.
func (s *Service) Uploads(ctx context.Context, me string, sp domain.Space) ([]domain.VideoUpload, error) {
	vs, err := s.repo.ListVideos(ctx, me, sp.ID)
	for i := range vs {
		if err == nil {
			vs[i].Sent, err = s.files.Sent(ctx, vs[i].ID)
		}
	}
	return vs, err
}

// Piece adds r to the video id, which has at bytes: when it has more or less, r is left. It says how much came by now,
// and the photo it is once whole, for one that was already too: the answer to the last piece may get lost.
func (s *Service) Piece(ctx context.Context, me string, sp domain.Space, id string, at int64, r io.Reader) (int64, *domain.Photo, error) {
	if _, busy := s.coming.LoadOrStore(id, true); busy {
		return 0, nil, domain.ErrConflict
	}
	defer s.coming.Delete(id)
	v, err := s.repo.GetVideo(ctx, me, sp.ID, id)
	if domain.IsKind(err, domain.ErrNotFound) {
		p, err := s.repo.GetPhoto(ctx, me, sp.ID, id)
		return p.Size, &p, err
	}
	if err == nil {
		v.Sent, err = s.files.Sent(ctx, id)
	}
	if err != nil {
		return 0, nil, err
	}
	if at == v.Sent && at < v.Size {
		body := bufio.NewReader(io.LimitReader(r, v.Size-at))
		// Told before all of it came; one cut shorter than this is once it did.
		if head, _ := body.Peek(8); at == 0 && len(head) == 8 && string(head[4:]) != "ftyp" {
			return 0, nil, s.refuse(ctx, me, sp.ID, id)
		}
		if err := s.files.Append(ctx, id, at, body); err != nil {
			return 0, nil, err
		}
		if v.Sent, err = s.files.Sent(ctx, id); err != nil {
			return 0, nil, err
		}
	}
	if v.Sent < v.Size {
		return v.Sent, nil, nil
	}
	// Whole: kept even if who sent it is gone by now.
	p, err := s.finish(context.WithoutCancel(ctx), me, sp.ID, v)
	return v.Sent, &p, err
}

// refuse forgets the video id, which is none.
func (s *Service) refuse(ctx context.Context, me, space, id string) error {
	if err := s.repo.DropVideo(ctx, me, space, id); err != nil {
		return err
	}
	return domain.ErrInvalidFile
}

// finish makes the video, whole, a photo; one the space has already is that one.
func (s *Service) finish(ctx context.Context, me, space string, v domain.VideoUpload) (domain.Photo, error) {
	p, err := s.watch(ctx, v)
	if domain.IsKind(err, domain.ErrInvalid) {
		return p, s.refuse(ctx, me, space, v.ID)
	}
	if err != nil {
		return p, err
	}
	id := p.ID
	err = s.repo.AddPhoto(ctx, me, space, p)
	if domain.IsKind(err, domain.ErrConflict) {
		if id, err = s.repo.PhotoOf(ctx, space, p.Hash); err == nil {
			err = s.repo.DropVideo(ctx, me, space, v.ID)
		}
	}
	if err != nil {
		return p, err
	}
	select {
	case s.whole <- struct{}{}:
	default:
	}
	return s.repo.GetPhoto(ctx, me, space, id)
}

func (s *Service) watch(ctx context.Context, v domain.VideoUpload) (domain.Photo, error) {
	p := domain.Photo{ID: v.ID, Size: v.Size, CreatedAt: s.clock.Now()}
	f, err := s.files.Open(ctx, v.ID)
	if err != nil {
		return p, err
	}
	defer f.Close()
	zone, err := time.LoadLocation(v.Zone)
	if err != nil {
		return p, err
	}
	if p.Type, p.Look, err = s.reader.Watch(f, zone); err != nil {
		return p, err
	}
	h := sha256.New()
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return p, err
	}
	if _, err := io.Copy(h, f); err != nil {
		return p, err
	}
	p.Hash = hex.EncodeToString(h.Sum(nil))
	return p, nil
}

// Picture keeps what the video id, not whole yet, looks like.
func (s *Service) Picture(ctx context.Context, me string, sp domain.Space, id string, picture []byte) error {
	if _, err := s.repo.GetVideo(ctx, me, sp.ID, id); err != nil {
		return err
	}
	s.looking.Lock()
	small, err := s.reader.Small(picture)
	s.looking.Unlock()
	if err != nil {
		return err
	}
	return s.files.SaveThumb(ctx, id, small)
}

// Drop forgets the video id, on its way.
func (s *Service) Drop(ctx context.Context, me string, sp domain.Space, id string) error {
	return s.repo.DropVideo(ctx, me, sp.ID, id)
}

// Settle moves the videos that came to where files are kept.
func (s *Service) Settle(ctx context.Context) error {
	s.settling.Lock()
	defer s.settling.Unlock()
	ids, err := s.repo.VideoFiles(ctx)
	for _, id := range ids {
		if err == nil {
			err = s.files.Settle(ctx, id)
		}
	}
	return err
}

// Run settles the videos as they come, until ctx ends: moving one takes longer than who sent it would wait.
func (s *Service) Run(ctx context.Context, log *slog.Logger) {
	tick := time.NewTicker(settleEvery)
	defer tick.Stop()
	for {
		if err := s.Settle(ctx); err != nil && ctx.Err() == nil {
			log.Warn("moving videos to the bucket", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-s.whole:
		}
	}
}
