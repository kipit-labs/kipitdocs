package http

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/kipit-labs/kipitdocs/internal/domain"
	"github.com/kipit-labs/kipitdocs/internal/usecase/documents"
	"github.com/kipit-labs/kipitdocs/internal/usecase/spaces"
)

// mountShares serves who a document is shared with, to its owner alone.
func (a *API) mountShares(mux *http.ServeMux, ds *documents.Service) {
	mux.HandleFunc("GET /api/documents/{id}/shares", func(w http.ResponseWriter, r *http.Request) {
		shares, err := ds.Shares(r.Context(), a.me(r).ID, r.PathValue("id"))
		a.reply(w, http.StatusOK, shares, err)
	})
	mux.HandleFunc("PUT /api/documents/{id}/shares/{user}", func(w http.ResponseWriter, r *http.Request) {
		role, err := roleIn(w, r)
		if err == nil {
			err = ds.Share(r.Context(), a.me(r).ID, r.PathValue("id"), r.PathValue("user"), role)
		}
		a.reply(w, http.StatusNoContent, nil, err)
	})
	mux.HandleFunc("DELETE /api/documents/{id}/shares/{user}", func(w http.ResponseWriter, r *http.Request) {
		a.reply(w, http.StatusNoContent, nil, ds.Unshare(r.Context(), a.me(r).ID, r.PathValue("id"), r.PathValue("user")))
	})
}

// mountSpaces serves the spaces the person is a member of: any other is a 404.
func (a *API) mountSpaces(mux *http.ServeMux, ss *spaces.Service) {
	name := func(w http.ResponseWriter, r *http.Request) (string, error) {
		var in struct{ Name string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
			return "", fmt.Errorf("%w: %w", domain.ErrInvalid, err)
		}
		return in.Name, nil
	}
	mux.HandleFunc("GET /api/spaces", func(w http.ResponseWriter, r *http.Request) {
		list, err := ss.List(r.Context(), a.me(r).ID)
		a.reply(w, http.StatusOK, list, err)
	})
	mux.HandleFunc("POST /api/spaces", func(w http.ResponseWriter, r *http.Request) {
		n, err := name(w, r)
		if err != nil {
			a.fail(w, err)
			return
		}
		sp, err := ss.Create(r.Context(), a.me(r).ID, n)
		a.reply(w, http.StatusCreated, sp, err)
	})
	mux.HandleFunc("PATCH /api/spaces/{space}", func(w http.ResponseWriter, r *http.Request) {
		n, err := name(w, r)
		if err == nil {
			err = ss.Rename(r.Context(), a.me(r).ID, r.PathValue("space"), n)
		}
		a.reply(w, http.StatusNoContent, nil, err)
	})
	mux.HandleFunc("DELETE /api/spaces/{space}", func(w http.ResponseWriter, r *http.Request) {
		a.reply(w, http.StatusNoContent, nil, ss.Delete(r.Context(), a.me(r).ID, r.PathValue("space")))
	})
	mux.HandleFunc("POST /api/spaces/{space}/start", func(w http.ResponseWriter, r *http.Request) {
		a.reply(w, http.StatusNoContent, nil, ss.Start(r.Context(), a.me(r).ID, r.PathValue("space")))
	})
	mux.HandleFunc("POST /api/spaces/{space}/connect", func(w http.ResponseWriter, r *http.Request) {
		a.reply(w, http.StatusNoContent, nil, ss.Link(r.Context(), a.me(r).ID, r.PathValue("space")))
	})
	mux.HandleFunc("GET /api/spaces/{space}/members", func(w http.ResponseWriter, r *http.Request) {
		members, err := ss.Members(r.Context(), a.me(r).ID, r.PathValue("space"))
		a.reply(w, http.StatusOK, members, err)
	})
	mux.HandleFunc("PUT /api/spaces/{space}/members/{user}", func(w http.ResponseWriter, r *http.Request) {
		role, err := roleIn(w, r)
		if err == nil {
			err = ss.PutMember(r.Context(), a.me(r).ID, r.PathValue("space"), r.PathValue("user"), role)
		}
		a.reply(w, http.StatusNoContent, nil, err)
	})
	mux.HandleFunc("DELETE /api/spaces/{space}/members/{user}", func(w http.ResponseWriter, r *http.Request) {
		a.reply(w, http.StatusNoContent, nil, ss.RemoveMember(r.Context(), a.me(r).ID, r.PathValue("space"), r.PathValue("user")))
	})
}

// roleIn is the role in the body.
func roleIn(w http.ResponseWriter, r *http.Request) (domain.Role, error) {
	var in struct{ Role domain.Role }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		return "", fmt.Errorf("%w: %w", domain.ErrInvalid, err)
	}
	return in.Role, nil
}
