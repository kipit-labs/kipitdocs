package http

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/kipit-labs/kipitdocs/internal/domain"
	"github.com/kipit-labs/kipitdocs/internal/usecase/documents"
)

// me is the signed-in user; every documents route is behind Protect.
func (a *API) me(r *http.Request) domain.User {
	u, _, _ := a.acc.User(r)
	return u
}

// reply answers v with status, or err; a nil v is no content.
func (a *API) reply(w http.ResponseWriter, status int, v any, err error) {
	switch {
	case err != nil:
		a.fail(w, err)
	case v == nil:
		w.WriteHeader(status)
	default:
		writeJSON(w, status, v)
	}
}

// inSpace serves the space ?space= names, the person's own without it, to who may do there what needs at least least.
func (a *API) inSpace(least domain.Role, h func(w http.ResponseWriter, r *http.Request, space string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		space, err := a.spaces.Access(r.Context(), a.me(r).ID, r.URL.Query().Get("space"), least)
		if err != nil {
			a.fail(w, err)
			return
		}
		h(w, r, space)
	}
}

// mountDocuments serves the documents of the person's spaces, and those shared with them: any other is a 404.
func (a *API) mountDocuments(mux *http.ServeMux, ds *documents.Service) {
	mux.HandleFunc("GET /api/documents", a.inSpace(domain.Viewer, func(w http.ResponseWriter, r *http.Request, space string) {
		q := r.URL.Query()
		offset, _ := strconv.Atoi(q.Get("offset"))
		p, err := ds.List(r.Context(), space, domain.View(q.Get("view")), q.Get("q"), q.Get("tag"), offset)
		a.reply(w, http.StatusOK, p, err)
	}))
	// The body is the file itself, ?name= what it is called.
	mux.HandleFunc("POST /api/documents", a.inSpace(domain.Editor, func(w http.ResponseWriter, r *http.Request, space string) {
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(documents.UploadTime)) // not every writer has one
		r.Body = http.MaxBytesReader(w, r.Body, domain.MaxFileBytes+1<<20)
		// A refusal is answered before the file is read: the rest is, or the browser sees a cut connection instead.
		defer func() { _, _ = io.Copy(io.Discard, r.Body) }()
		d, err := ds.Add(r.Context(), a.me(r).ID, space, r.URL.Query().Get("name"), r.Body)
		a.reply(w, http.StatusCreated, d, err)
	}))
	mux.HandleFunc("GET /api/documents/counts", a.inSpace(domain.Viewer, func(w http.ResponseWriter, r *http.Request, space string) {
		c, err := ds.Counts(r.Context(), space)
		a.reply(w, http.StatusOK, c, err)
	}))
	mux.HandleFunc("GET /api/documents/{id}", func(w http.ResponseWriter, r *http.Request) {
		d, err := ds.Reach(r.Context(), a.me(r).ID, r.PathValue("id"))
		a.reply(w, http.StatusOK, d, err)
	})
	mux.HandleFunc("PATCH /api/documents/{id}", func(w http.ResponseWriter, r *http.Request) {
		var e documents.Edit
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&e); err != nil {
			a.fail(w, fmt.Errorf("%w: %w", domain.ErrInvalid, err))
			return
		}
		d, err := ds.Edit(r.Context(), a.me(r).ID, r.PathValue("id"), e)
		a.reply(w, http.StatusOK, d, err)
	})
	mux.HandleFunc("DELETE /api/documents/{id}", func(w http.ResponseWriter, r *http.Request) {
		a.reply(w, http.StatusNoContent, nil, ds.Trash(r.Context(), a.me(r).ID, r.PathValue("id")))
	})
	mux.HandleFunc("POST /api/documents/{id}/restore", func(w http.ResponseWriter, r *http.Request) {
		a.reply(w, http.StatusNoContent, nil, ds.Restore(r.Context(), a.me(r).ID, r.PathValue("id")))
	})
	mux.HandleFunc("DELETE /api/trash", a.inSpace(domain.Owner, func(w http.ResponseWriter, r *http.Request, space string) {
		a.reply(w, http.StatusNoContent, nil, ds.EmptyTrash(r.Context(), space))
	}))
	mux.HandleFunc("DELETE /api/trash/{id}", func(w http.ResponseWriter, r *http.Request) {
		a.reply(w, http.StatusNoContent, nil, ds.DeleteTrashed(r.Context(), a.me(r).ID, r.PathValue("id")))
	})
	mux.HandleFunc("POST /api/documents/{id}/move", func(w http.ResponseWriter, r *http.Request) {
		var to struct{ Space string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&to); err != nil {
			a.fail(w, fmt.Errorf("%w: %w", domain.ErrInvalid, err))
			return
		}
		a.reply(w, http.StatusNoContent, nil, ds.Move(r.Context(), a.me(r).ID, r.PathValue("id"), to.Space))
	})
	mux.HandleFunc("POST /api/documents/{id}/read", func(w http.ResponseWriter, r *http.Request) {
		a.reply(w, http.StatusNoContent, nil, ds.ReadAgain(r.Context(), a.me(r).ID, r.PathValue("id")))
	})
	mux.HandleFunc("GET /api/documents/{id}/file", func(w http.ResponseWriter, r *http.Request) {
		d, f, err := ds.Open(r.Context(), a.me(r).ID, r.PathValue("id"))
		if err != nil {
			a.fail(w, err)
			return
		}
		defer f.Close()
		h := w.Header()
		h.Set("Content-Type", d.Type)
		h.Set("Cache-Control", "private, no-cache")
		h.Set("ETag", `"`+d.ID+`"`)
		// The document's page shows it in a frame. A PDF, JPEG or PNG by its own bytes, and never sniffed: no page of ours.
		h.Set("X-Frame-Options", "SAMEORIGIN")
		h.Set("Content-Security-Policy", "frame-ancestors 'self'")
		http.ServeContent(w, r, "", time.Time{}, f)
	})
	mux.HandleFunc("GET /api/documents/{id}/thumb", func(w http.ResponseWriter, r *http.Request) {
		etag := `"` + r.PathValue("id") + `-thumb"`
		// The browser has it: whose it is is checked, and the bucket isn't asked.
		if r.Header.Get("If-None-Match") == etag {
			if _, err := ds.Reach(r.Context(), a.me(r).ID, r.PathValue("id")); err != nil {
				a.fail(w, err)
				return
			}
			w.WriteHeader(http.StatusNotModified)
			return
		}
		f, err := ds.OpenThumb(r.Context(), a.me(r).ID, r.PathValue("id"))
		if err != nil {
			a.fail(w, err)
			return
		}
		defer f.Close()
		h := w.Header()
		h.Set("Content-Type", "image/jpeg")
		h.Set("Cache-Control", "private, no-cache")
		h.Set("ETag", etag)
		http.ServeContent(w, r, "", time.Time{}, f)
	})
	mux.HandleFunc("GET /api/tags", a.inSpace(domain.Viewer, func(w http.ResponseWriter, r *http.Request, space string) {
		tags, err := ds.Tags(r.Context(), space)
		a.reply(w, http.StatusOK, tags, err)
	}))
	mux.HandleFunc("GET /api/tag-rules", a.inSpace(domain.Viewer, func(w http.ResponseWriter, r *http.Request, space string) {
		rules, err := ds.TagRules(r.Context(), space)
		a.reply(w, http.StatusOK, rules, err)
	}))
	mux.HandleFunc("POST /api/tag-rules", a.inSpace(domain.Editor, func(w http.ResponseWriter, r *http.Request, space string) {
		var rule struct{ Text, Tag string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&rule); err != nil {
			a.fail(w, fmt.Errorf("%w: %w", domain.ErrInvalid, err))
			return
		}
		a.reply(w, http.StatusNoContent, nil, ds.AddTagRule(r.Context(), space, rule.Text, rule.Tag))
	}))
	mux.HandleFunc("DELETE /api/tag-rules/{id}", a.inSpace(domain.Editor, func(w http.ResponseWriter, r *http.Request, space string) {
		a.reply(w, http.StatusNoContent, nil, ds.DeleteTagRule(r.Context(), space, r.PathValue("id")))
	}))
	mux.HandleFunc("POST /api/tag-rules/{id}/apply", a.inSpace(domain.Editor, func(w http.ResponseWriter, r *http.Request, space string) {
		a.reply(w, http.StatusNoContent, nil, ds.ApplyTagRule(r.Context(), space, r.PathValue("id")))
	}))
}
