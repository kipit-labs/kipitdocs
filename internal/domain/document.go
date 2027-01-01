package domain

import (
	"context"
	"io"
	"time"
)

// What a document's file may be, at most.
const (
	MaxFileBytes = 50 << 20
	MaxPixels    = 50_000_000
	// MaxTags is how many tags a document has, at most.
	MaxTags = 20
)

var (
	ErrInvalidFile = Coded(ErrInvalid, "invalid_file", "a document is a PDF, JPEG or PNG file")
	// The translation of this one says the limit above: change them together.
	ErrFileTooBig = Coded(ErrInvalid, "file_too_big", "a document is 50 MB at most")
	// ErrDuplicate is a file its owner already has, byte for byte.
	ErrDuplicate = Coded(ErrConflict, "duplicate_document", "you already have this file")
)

// Status is where the reading of a document is.
type Status string

const (
	Waiting Status = "waiting"
	Read    Status = "read"
	Failed  Status = "failed"
)

// Document is a file kept in a space, with the text read in it. It is its members' alone; one of a person's own space,
// also the friends' they share it with (ShareRepository).
type Document struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Type is its media type, read from its bytes.
	Type string `json:"type"`
	Size int64  `json:"size"`
	// Pages is 0 until it is read.
	Pages int `json:"pages"`
	// Date is the day on the document (YYYY-MM-DD), found in its text or typed; "" for none.
	Date   string   `json:"date"`
	Tags   []string `json:"tags"`
	Status Status   `json:"status"`
	// Thumb says it has a thumbnail.
	Thumb     bool      `json:"thumb"`
	CreatedAt time.Time `json:"createdAt"`
	// Sorted says its owner wants it as it is: it isn't to sort, even without a tag or a date.
	Sorted bool `json:"sorted"`
	// DeletedAt is when it went to the trash; nil when it isn't there.
	DeletedAt *time.Time `json:"deletedAt,omitempty"`
	// Snippet is where a search matched, each match between \x02 and \x03; "" without a search.
	Snippet string `json:"snippet,omitempty"`
	// Text is only in the document asked for by its id.
	Text string `json:"text,omitempty"`
	// Hash is the SHA-256 of the file.
	Hash string `json:"-"`
	// Shared is set on a friend's document, as the person it is shared with sees it: without its tags.
	Shared *Shared `json:"shared,omitempty"`
	// Space is set on a document of a shared space asked for by its id: where it is, and what the reader may do.
	Space *Space `json:"space,omitempty"`
	// AddedBy is who added it, in a document asked for by its id; nil when it isn't known: their account is gone, or it was
	// in a shared space before this was kept.
	AddedBy *Person `json:"addedBy,omitempty"`
}

// Tag is one of a person's tags and how many of their documents have it.
type Tag struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// View is a part of a person's documents.
type View string

const (
	Kept View = ""
	// ToSort is those kept, read, without a tag or a date, but those Sorted.
	ToSort View = "to-sort"
	Trash  View = "trash"
	// SharedWithMe is their friends' documents, shared with them: none of the others has any.
	SharedWithMe View = "shared"
)

// Counts are how many documents a person has to sort and waiting to be read.
type Counts struct {
	ToSort  int `json:"toSort"`
	Waiting int `json:"waiting"`
}

// Found is what a document's text says it is. Title replaces Was alone: a title changed meanwhile stays; Date only fills
// one missing.
type Found struct {
	Was, Title, Date string
}

// DocumentFilter picks documents of View: those with every word of Words (or a word starting so), and Tag, when set.
type DocumentFilter struct {
	View   View
	Words  []string
	Tag    string
	Offset int
	Limit  int
}

// DocumentRepository keeps the documents. Every method that takes space, a person's own having their id, finds that one's
// alone, ErrNotFound for any other's.
type DocumentRepository interface {
	TagRuleRepository
	ShareRepository
	SpaceRepository

	// AddDocument keeps d, added by the user by, whose file is noted by AddLooseFile; ErrConflict when the space has the
	// same file.
	AddDocument(ctx context.Context, by, space string, d Document) error
	// ListDocuments are the matching ones: the closest to the words first, else the latest dated.
	ListDocuments(ctx context.Context, space string, f DocumentFilter) ([]Document, error)
	GetDocument(ctx context.Context, space, id string) (Document, error)
	CountDocuments(ctx context.Context, space string) (Counts, error)
	// EditDocument saves d's title, date, tags and Sorted.
	EditDocument(ctx context.Context, space string, d Document) error
	// MoveDocument takes the document id, out of the trash, from the space from to to, and ends its shares; ErrConflict when
	// to has the same file.
	MoveDocument(ctx context.Context, from, id, to string) error
	// TrashDocument moves it to the trash, RestoreDocument back; ErrNotFound when it is already where it goes.
	TrashDocument(ctx context.Context, space, id string) error
	RestoreDocument(ctx context.Context, space, id string) error
	// RestoreFile restores the document in space's trash whose file has hash, and returns its id.
	RestoreFile(ctx context.Context, space, hash string) (string, error)
	// GetFile is the document of space whose file has hash.
	GetFile(ctx context.Context, space, hash string) (Document, error)
	// DeleteTrashed deletes the document id of space's trash for good, or all of it for ""; their files are noted to go.
	DeleteTrashed(ctx context.Context, space, id string) error
	// PurgeTrash deletes for good what went to the trash, whoever's, before before.
	PurgeTrash(ctx context.Context, before time.Time) error
	// ListTags are the tags of the documents kept.
	ListTags(ctx context.Context, space string) ([]Tag, error)

	// NextToRead is the oldest document waiting, whoever's; ErrNotFound for none.
	NextToRead(ctx context.Context) (Document, error)
	// SaveReading keeps what was read in document id and applies its space's tag rules; Failed, what was read before stays.
	// ErrNotFound once it is deleted.
	SaveReading(ctx context.Context, id string, status Status, r Reading, found Found) error
	// ReadAgain makes the document wait to be read.
	ReadAgain(ctx context.Context, space, id string) error

	// AddLooseFile notes the file id before it is written: AddDocument takes the note away, else the file is to go from
	// due on.
	AddLooseFile(ctx context.Context, id string, due time.Time) error
	// LooseFiles are the files to remove by now, limit at most; ForgetLooseFiles takes away the notes of those removed.
	LooseFiles(ctx context.Context, limit int) ([]string, error)
	ForgetLooseFiles(ctx context.Context, ids []string) error
}

// File is what a saved file is.
type File struct {
	Type string
	Size int64
	Hash string
}

// FileStore keeps the documents' files, as they came.
type FileStore interface {
	VideoStore

	// Save keeps the file r streams: ErrInvalidFile or ErrFileTooBig when it can't be a document.
	Save(ctx context.Context, id string, r io.Reader) (File, error)
	// Open is ErrNotFound without the file.
	Open(ctx context.Context, id string) (io.ReadSeekCloser, error)
	// SaveThumb keeps the thumbnail of file id, in place of the one it has; OpenThumb is ErrNotFound without one.
	SaveThumb(ctx context.Context, id string, jpeg []byte) error
	OpenThumb(ctx context.Context, id string) (io.ReadSeekCloser, error)
	// Remove removes the file and its thumbnail.
	Remove(ctx context.Context, id string) error
	// Local is a path to the file on the disk, for the programs that read it, until done is called; ErrNotFound without the
	// file.
	Local(ctx context.Context, id string) (path string, done func(), err error)
}

// Reading is the text read in a file.
type Reading struct {
	Text  string
	Pages int
	// Thumb is the first page, small, as a JPEG; nil when it can't be drawn. A text not read may come with one.
	Thumb []byte
}

// Reader reads the text of a file: what a PDF holds, else what its pages show.
type Reader interface {
	Read(ctx context.Context, path, mediaType string) (Reading, error)
}
