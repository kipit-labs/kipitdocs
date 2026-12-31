package ocr

import (
	"context"
	"errors"
	"os"
	"syscall/js"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

// Page reads with the page the demo runs in (web/src/demo/reader.ts): a browser runs no programs.
type Page struct{}

var _ domain.Reader = Page{}

// Read calls the page's kipitRead(bytes, mediaType), a promise of {text, pages, thumb}.
func (Page) Read(ctx context.Context, path, mediaType string) (domain.Reading, error) {
	file, err := os.ReadFile(path)
	if err != nil {
		return domain.Reading{}, err
	}
	bytes := js.Global().Get("Uint8Array").New(len(file))
	js.CopyBytesToJS(bytes, file)

	read, failed := make(chan domain.Reading, 1), make(chan error, 1)
	onRead := js.FuncOf(func(_ js.Value, args []js.Value) any {
		r := domain.Reading{Text: args[0].Get("text").String(), Pages: args[0].Get("pages").Int()}
		if thumb := args[0].Get("thumb"); !thumb.IsNull() {
			r.Thumb = make([]byte, thumb.Length())
			js.CopyBytesToGo(r.Thumb, thumb)
		}
		read <- r
		return nil
	})
	defer onRead.Release()
	onError := js.FuncOf(func(_ js.Value, args []js.Value) any {
		failed <- errors.New(js.Global().Get("String").Invoke(args[0]).String())
		return nil
	})
	defer onError.Release()
	js.Global().Call("kipitRead", bytes, mediaType).Call("then", onRead, onError)

	select {
	case r := <-read:
		return r, nil
	case err := <-failed:
		return domain.Reading{}, err
	case <-ctx.Done():
		return domain.Reading{}, ctx.Err()
	}
}
