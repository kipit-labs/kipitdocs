package ocr

import (
	"fmt"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

// Photos looks at photos, without reading their text.
type Photos struct{}

var _ domain.PhotoReader = Photos{}

func (Photos) Look(path string) (domain.Look, error) {
	img, x, err := pictureExif(path)
	if err != nil {
		return domain.Look{}, fmt.Errorf("%w: %w", domain.ErrInvalidFile, err)
	}
	var l domain.Look
	l.Width, l.Height = turnedSize(img.Bounds().Dx(), img.Bounds().Dy(), x.orientation())
	l.TakenAt, l.Offset = x.taken()
	l.Place = x.place()
	l.Thumb, err = thumbnail(img, x.orientation())
	return l, err
}
