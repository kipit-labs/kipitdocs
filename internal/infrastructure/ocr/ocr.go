// Package ocr reads the text of documents with programs of the system: poppler's for PDFs (pdftotext, pdftoppm) and
// tesseract for what is only a picture. Each runs for one page then ends, its memory with it.
package ocr

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

const (
	languages = "fra+eng"
	// maxPages is how many pages of a PDF are read as pictures.
	// shortcut: the text of later scanned pages isn't found, raise it if documents are longer.
	maxPages = 200
	// pageSide is the longest side of a PDF's page drawn, in pixels: A4 at 300 dpi.
	pageSide = 3508
	// thumbSide is the longest side of a thumbnail, in pixels.
	thumbSide = 480
	pageTime  = 2 * time.Minute
	// minText is how many letters and digits a PDF's page holds to be taken as text: a scan may hold a stamp's few.
	minText = 20
)

// System reads with the programs installed.
type System struct{}

var _ domain.Reader = System{}

// Check is an error naming the first program missing.
func Check() error {
	for _, p := range []string{"tesseract", "pdftotext", "pdftoppm"} {
		if _, err := exec.LookPath(p); err != nil {
			return err
		}
	}
	return nil
}

func (System) Read(ctx context.Context, path, mediaType string) (domain.Reading, error) {
	if mediaType == "application/pdf" {
		return readPDF(ctx, path)
	}
	img, turned, err := picture(path)
	if err != nil {
		return domain.Reading{}, err
	}
	small, err := thumbnail(img, turned)
	if err != nil {
		return domain.Reading{}, err
	}
	text, err := readPicture(ctx, pgm(img, turned))
	return domain.Reading{Text: text, Pages: 1, Thumb: small}, err
}

func readPDF(ctx context.Context, path string) (domain.Reading, error) {
	text, pages, err := readPages(ctx, path)
	r := domain.Reading{Text: text, Pages: pages}
	// A first page that can't be drawn only leaves the document without a thumbnail.
	small, drawErr := run(ctx, nil, "pdftoppm", "-jpeg", "-singlefile", "-f", "1", "-l", "1", "-scale-to", strconv.Itoa(thumbSide), path)
	if drawErr == nil && len(small) > 0 {
		r.Thumb = small
	}
	return r, err
}

// readPages is the text of the PDF at path and how many pages it has.
func readPages(ctx context.Context, path string) (string, int, error) {
	out, err := run(ctx, nil, "pdftotext", "-layout", "-enc", "UTF-8", path, "-")
	if err != nil {
		return "", 0, err
	}
	// Each page ends with a form feed.
	pages := strings.Split(strings.TrimSuffix(string(out), "\f"), "\f")
	for i, text := range pages {
		if count(text) >= minText || i >= maxPages {
			continue
		}
		n := strconv.Itoa(i + 1)
		img, err := run(ctx, nil, "pdftoppm", "-gray", "-scale-to", strconv.Itoa(pageSide), "-f", n, "-l", n, path)
		if err != nil {
			return "", 0, err
		}
		read, err := readPicture(ctx, img)
		if err != nil {
			return "", 0, err
		}
		if count(read) > count(text) {
			pages[i] = read
		}
	}
	return strings.TrimSpace(strings.Join(pages, "\n\n")), len(pages), nil
}

// fullPage is how many letters and digits a page read well has, from which it isn't read a second time.
const fullPage = 1500

// readPicture reads the picture img, as a page evenly lit or not. That may leave out a receipt's column of prices without a
// doubt on the rest, and can't make out a receipt on a dark table: what isn't a full page is read again as one block of
// lines, and the surest of both kept.
func readPicture(ctx context.Context, img []byte) (string, error) {
	first, err := tesseract(ctx, img, "3", "2") // the page's layout, a threshold for each part of it
	if err != nil {
		return "", err
	}
	threshold := "0" // one for all
	if first.sure >= 100 && first.unsure*4 < first.sure {
		if first.sure >= fullPage {
			return first.text, nil
		}
		threshold = "2" // it suits the light: the other is slow on a page in a shadow, for nothing
	}
	second, err := tesseract(ctx, img, "6", threshold)
	if err != nil {
		return "", err
	}
	if second.score() > first.score() {
		return second.text, nil
	}
	return first.text, nil
}

// reading is a text and how many of its letters and digits tesseract is sure of, or not.
type reading struct {
	text         string
	sure, unsure int
}

func (r reading) score() int { return r.sure - r.unsure }

func tesseract(ctx context.Context, img []byte, layout, threshold string) (reading, error) {
	out, err := run(ctx, img, "tesseract", "stdin", "stdout", "-l", languages, "--psm", layout, "-c", "thresholding_method="+threshold, "tsv")
	if err != nil {
		return reading{}, err
	}
	return parse(string(out)), nil
}

// sureFrom is the confidence, of 100, from which a word is sure.
const sureFrom = 70

// parse reads tesseract's TSV: a row for each word, with its block, paragraph and line.
func parse(tsv string) reading {
	var r reading
	var b strings.Builder
	var line, block string
	for row := range strings.Lines(tsv) {
		f := strings.SplitN(strings.TrimRight(row, "\r\n"), "\t", 12)
		if len(f) < 12 || f[0] != "5" || strings.TrimSpace(f[11]) == "" {
			continue
		}
		switch at := strings.Join(f[1:5], "."); {
		case b.Len() == 0:
			line, block = at, f[2]
		case at == line:
			b.WriteByte(' ')
		default:
			b.WriteByte('\n')
			if f[2] != block {
				b.WriteByte('\n')
			}
			line, block = at, f[2]
		}
		b.WriteString(f[11])
		if conf, err := strconv.ParseFloat(f[10], 64); err == nil && conf >= sureFrom {
			r.sure += count(f[11])
		} else {
			r.unsure += count(f[11])
		}
	}
	r.text = b.String()
	return r
}

// count is how many letters and digits s has.
func count(s string) int {
	n := 0
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			n++
		}
	}
	return n
}

// maxOutput bounds what a program may answer: a page drawn is 12 MB, a book's text far less.
const maxOutput = 64 << 20

func run(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, pageTime)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	// One core: the app keeps the others.
	cmd.Env = append(os.Environ(), "OMP_THREAD_LIMIT=1")
	cmd.WaitDelay = 5 * time.Second
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &limited{w: &stderr, left: 2 << 10}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	out, readErr := io.ReadAll(io.LimitReader(stdout, maxOutput+1))
	if len(out) > maxOutput {
		readErr = errors.New("its output is too large")
		cancel()
	}
	if err := errors.Join(readErr, cmd.Wait()); err != nil {
		return nil, fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// limited keeps the first left bytes.
type limited struct {
	w    io.Writer
	left int
}

func (l *limited) Write(p []byte) (int, error) {
	n, err := l.w.Write(p[:min(len(p), l.left)])
	l.left -= n
	if err != nil {
		return n, err
	}
	return len(p), nil
}
