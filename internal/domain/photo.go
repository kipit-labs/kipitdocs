package domain

import (
	"context"
	"io"
	"time"
)

// MaxPhotos is how many photos of a space are listed, the latest added.
const MaxPhotos = 3000

// Photo is a picture kept in a space for itself: not read for its text, and no document.
type Photo struct {
	ID string
	// AddedBy is nil once their account is gone.
	AddedBy *Person
	Type    string
	Size    int64
	Hash    string
	Look
	CreatedAt time.Time
	// Likes is how many like it, and Liked whether the reader does.
	Likes int
	Liked bool
}

// Look is what a photo's file says of it.
type Look struct {
	// Width and Height are as it is seen, turned the way it was taken.
	Width, Height int
	// TakenAt is what its camera's clock said, 2027-06-12T12:48:00, and Offset how far from UTC that was, +02:00: "" when it
	// doesn't say.
	TakenAt, Offset string
	// Place is where it was taken, nil when it doesn't say.
	Place *Place
	// Thumb is it small, as a JPEG; nil for a video, whose sender gives one.
	Thumb []byte
	// Seconds is how long a video lasts, 0 when it doesn't say.
	Seconds int
}

type Place struct{ Lat, Lon float64 }

// PhotoRepository keeps the photos. One of another space is ErrNotFound.
type PhotoRepository interface {
	VideoRepository

	// AddPhoto keeps p, added by the user by, whose file is noted by AddLooseFile; ErrConflict when the space has the same
	// file.
	AddPhoto(ctx context.Context, by, space string, p Photo) error
	// ListPhotos are the MaxPhotos last added, as they were taken, those that don't say last; GetPhoto one of them. Both for
	// the reader me.
	ListPhotos(ctx context.Context, me, space string) ([]Photo, error)
	GetPhoto(ctx context.Context, me, space, id string) (Photo, error)
	// PhotoOf is the id of the space's photo whose file has hash.
	PhotoOf(ctx context.Context, space, hash string) (string, error)
	LikePhoto(ctx context.Context, me, space, id string, like bool) error
	// DeletePhoto deletes it for good; its file is noted to go.
	DeletePhoto(ctx context.Context, space, id string) error

	AddLooseFile(ctx context.Context, id string, due time.Time) error
}

// PhotoReader looks at the photo of a file.
type PhotoReader interface {
	// Plain is the file r streams, as a JPEG with all its camera wrote in it when it is a HEIC, an iPhone's own format that
	// few browsers show; anything else as it is.
	Plain(ctx context.Context, r io.Reader) (io.Reader, error)
	// Look is ErrInvalidFile for what is no picture, or too large a one.
	Look(path string) (Look, error)
	// Watch looks at the video f and says its type, ErrInvalidFile for what is none. zone is where a time in UTC is told.
	Watch(f io.ReadSeeker, zone *time.Location) (mediaType string, l Look, err error)
	// Small is a picture as a thumbnail, ErrInvalidFile for what is none.
	Small(picture []byte) ([]byte, error)
}
