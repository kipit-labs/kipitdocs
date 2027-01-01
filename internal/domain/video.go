package domain

import (
	"context"
	"io"
	"strings"
	"time"
)

// MaxVideoBytes is what a video may be, at most.
const MaxVideoBytes = 2 << 30

// IsVideo is whether it is a video, kept among the photos as one of them.
func (p Photo) IsVideo() bool { return strings.HasPrefix(p.Type, "video/") }

// VideoUpload is a video coming in pieces, its sender's alone until it is whole: then it is a photo of the same id.
type VideoUpload struct {
	ID, Name string
	Size     int64
	// Zone is the time zone it was taken in, for a video that says its time in UTC.
	Zone string
	// Sent is how much of it came.
	Sent int64
}

// VideoRepository keeps the videos on their way. Another person's, or another space's, is ErrNotFound.
type VideoRepository interface {
	// StartVideo keeps v, whose file goes from due on unless AddPhoto made it a photo; the one under way when me is sending
	// a video of that name and size already.
	StartVideo(ctx context.Context, me, space string, v VideoUpload, due time.Time) (VideoUpload, error)
	GetVideo(ctx context.Context, me, space, id string) (VideoUpload, error)
	ListVideos(ctx context.Context, me, space string) ([]VideoUpload, error)
	// DropVideo forgets it; its file is noted to go.
	DropVideo(ctx context.Context, me, space, id string) error
	// VideoFiles are the ids of the videos kept whole, in every space.
	VideoFiles(ctx context.Context) ([]string, error)
}

// VideoStore keeps the videos' files, which come in pieces.
type VideoStore interface {
	// Sent is how much of the file id is there, 0 without one.
	Sent(ctx context.Context, id string) (int64, error)
	// Append adds r at the end of the file id, which has at bytes. What came stays, even when r ends in an error.
	Append(ctx context.Context, id string, at int64, r io.Reader) error
	// Settle moves the whole file id to where files are kept, when it isn't there. It is open to read all along.
	Settle(ctx context.Context, id string) error
}
