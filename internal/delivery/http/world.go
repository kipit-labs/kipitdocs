package http

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"

	"github.com/kipit-labs/kipitdocs/internal/domain"
	"github.com/kipit-labs/kipitdocs/internal/usecase/documents"
)

// The routes other kipit apps call, server to server, as a person: a pass kipitid signed for them is the credential
// (client.VerifyPass), a session is none. {kipitid} is the space's id at kipitid, the one every app knows.
const (
	// worldApp says which app this is, to one that knows only its client id, which the operator picked.
	worldApp    = "GET /api/world/v1/app"
	worldPapers = "GET /api/world/v1/spaces/{kipitid}/documents"
	worldAdd    = "POST /api/world/v1/spaces/{kipitid}/documents"
	worldPaper  = "GET /api/world/v1/spaces/{kipitid}/documents/{id}"

	worldPhotos      = "GET /api/world/v1/spaces/{kipitid}/photos"
	worldAddPhoto    = "POST /api/world/v1/spaces/{kipitid}/photos"
	worldPaperPhoto  = "POST /api/world/v1/spaces/{kipitid}/documents/{id}/photo"
	worldPhoto       = "GET /api/world/v1/spaces/{kipitid}/photos/{id}/file"
	worldThumb       = "GET /api/world/v1/spaces/{kipitid}/photos/{id}/thumb"
	worldLike        = "PUT /api/world/v1/spaces/{kipitid}/photos/{id}/like"
	worldUnlike      = "DELETE /api/world/v1/spaces/{kipitid}/photos/{id}/like"
	worldDeletePhoto = "DELETE /api/world/v1/spaces/{kipitid}/photos/{id}"

	worldStartVideo = "POST /api/world/v1/spaces/{kipitid}/videos"
	worldVideoPiece = "PATCH /api/world/v1/spaces/{kipitid}/videos/{id}"
	worldVideoThumb = "PUT /api/world/v1/spaces/{kipitid}/videos/{id}/thumb"
	worldDropVideo  = "DELETE /api/world/v1/spaces/{kipitid}/videos/{id}"
)

func (a *API) mountWorld(mux *http.ServeMux, s Services) {
	mux.HandleFunc(worldApp, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"app": "kipitdocs"})
	})
	mux.HandleFunc(worldPapers, a.asPerson(s, toRead, func(w http.ResponseWriter, r *http.Request, c worldCall) {
		p, err := s.Documents.Papers(r.Context(), c.space)
		a.reply(w, http.StatusOK, p, err)
	}))
	// The body is the file itself, ?name= what it is called.
	mux.HandleFunc(worldAdd, a.asPerson(s, toAdd, func(w http.ResponseWriter, r *http.Request, c worldCall) {
		defer takeFile(w, r)()
		p, err := s.Documents.AddPaper(r.Context(), c.user, c.space, r.URL.Query().Get("name"), r.Body)
		if err == nil {
			a.log.Info("document added from another app", "app", c.app, "user", c.user, "document", p.ID)
		}
		a.reply(w, http.StatusCreated, p, err)
	}))
	mux.HandleFunc(worldPaper, a.asPerson(s, toRead, func(w http.ResponseWriter, r *http.Request, c worldCall) {
		p, err := s.Documents.Paper(r.Context(), c.space, r.PathValue("id"))
		a.reply(w, http.StatusOK, p, err)
	}))
	a.mountWorldPhotos(mux, s)
	a.mountWorldVideos(mux, s)
}

// takeFile readies r's body to be a document's file, in the time and the size one may take. Deferred, what it returns
// reads the rest: a refusal is answered before the file is read, and the sender would see a cut connection instead.
func takeFile(w http.ResponseWriter, r *http.Request) func() {
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(documents.UploadTime)) // not every writer has one
	r.Body = http.MaxBytesReader(w, r.Body, domain.MaxFileBytes+1<<20)
	return func() { _, _ = io.Copy(io.Discard, r.Body) }
}

// worldCall is another app's request: the person it is for, in which space, and its client id.
type worldCall struct {
	user  string
	space domain.Space
	app   string
}

// access is what a route takes: a pass that lets its app write, and the least role in the space.
type access struct {
	write bool
	least domain.Role
}

var (
	toRead = access{false, domain.Viewer}
	toAdd  = access{true, domain.Editor}
	// toLike is for everyone who sees it.
	toLike = access{true, domain.Viewer}
)

// asPerson serves h for the space of the path as the person of the request's pass, when they have the access. What the person may do there is the space's rules, as for their own requests.
func (a *API) asPerson(s Services, to access, h func(w http.ResponseWriter, r *http.Request, c worldCall)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		p, err := a.oidc.VerifyPass(r.Context(), token)
		if errors.Is(err, client.ErrRefused) {
			err = domain.ErrUnauthorized
		}
		if err != nil {
			a.fail(w, err)
			return
		}
		if to.write && !p.Write {
			// No code of the catalogs': only an app's server reads it.
			writeError(w, http.StatusForbidden, "read_only_pass", "this pass is to read only", nil)
			return
		}
		u, err := s.Person(r.Context(), p.Subject)
		if domain.IsKind(err, domain.ErrNotFound) || err == nil && (u.BannedAt != nil || u.KipitidBanned) {
			err = accounts.ErrSignedOut
		}
		if err != nil {
			a.fail(w, err)
			return
		}
		sp, err := s.Spaces.AccessKipitid(r.Context(), u.ID, r.PathValue("kipitid"), to.least)
		if err != nil {
			a.fail(w, err)
			return
		}
		h(w, r, worldCall{user: u.ID, space: sp, app: p.Caller})
	}
}
