package ocr

import (
	"bytes"
	"fmt"
	"image"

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

func (Photos) Small(picture []byte) ([]byte, error) {
	c, _, err := image.DecodeConfig(bytes.NewReader(picture))
	if err != nil || c.Width <= 0 || c.Height <= 0 || c.Width > domain.MaxPixels/c.Height {
		return nil, domain.ErrInvalidFile
	}
	img, _, err := image.Decode(bytes.NewReader(picture))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", domain.ErrInvalidFile, err)
	}
	return thumbnail(img, 1)
}
