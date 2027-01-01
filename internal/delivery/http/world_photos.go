package http

import (
	"net/http"
	"time"

	"github.com/kipit-labs/kipitdocs/internal/domain"
	"github.com/kipit-labs/kipitdocs/internal/usecase/photos"
)

// worldPhotosOf are a space's photos as another app shows them. More is whether the first added are left out.
type worldPhotosOf struct {
	CanAdd bool           `json:"canAdd"`
	Photos []photoOfWorld `json:"photos"`
	More   bool           `json:"more"`
	// Uploads are the videos they didn't finish sending; nil when they may send none.
	Uploads []uploadOfWorld `json:"uploads"`
}

// photoOfWorld is one: its place isn't said, though its file may. By is who added it, by their id at kipitid, nil once
// they are gone.
type photoOfWorld struct {
	ID string       `json:"id"`
	By *worldPerson `json:"by,omitempty"`
	// TakenAt is what the camera's clock said, 2027-06-12T12:48:00, "" when it didn't.
	TakenAt   string    `json:"takenAt"`
	AddedAt   time.Time `json:"addedAt"`
	Width     int       `json:"width"`
	Height    int       `json:"height"`
	Likes     int       `json:"likes"`
	Liked     bool      `json:"liked"`
	CanDelete bool      `json:"canDelete"`
	// Video is set on a video.
	Video *videoOfWorld `json:"video,omitempty"`
}

type worldPerson struct {
	Kipitid string `json:"kipitid"`
	Name    string `json:"name"`
}

func photoFor(c worldCall, p domain.Photo) photoOfWorld {
	out := photoOfWorld{ID: p.ID, TakenAt: p.TakenAt, AddedAt: p.CreatedAt, Width: p.Width, Height: p.Height, Likes: p.Likes, Liked: p.Liked,
		CanDelete: photos.CanDelete(c.user, c.space, p)}
	if p.AddedBy != nil {
		out.By = &worldPerson{Kipitid: p.AddedBy.AvatarID, Name: p.AddedBy.Name}
	}
	if p.IsVideo() {
		out.Video = &videoOfWorld{Seconds: p.Seconds, Size: p.Size}
	}
	return out
}

func (a *API) mountWorldPhotos(mux *http.ServeMux, s Services) {
	mux.HandleFunc(worldPhotos, a.asPerson(s, toRead, func(w http.ResponseWriter, r *http.Request, c worldCall) {
		ps, err := s.Photos.List(r.Context(), c.user, c.space)
		out := worldPhotosOf{CanAdd: c.space.Can(domain.Editor) == nil, Photos: make([]photoOfWorld, len(ps)), More: len(ps) == domain.MaxPhotos}
		for i, p := range ps {
			out.Photos[i] = photoFor(c, p)
		}
		if err == nil && out.CanAdd {
			out.Uploads, err = uploadsFor(r.Context(), s, c)
		}
		a.reply(w, http.StatusOK, out, err)
	}))
	// The body is the photo itself.
	mux.HandleFunc(worldAddPhoto, a.asPerson(s, toAdd, func(w http.ResponseWriter, r *http.Request, c worldCall) {
		defer takeFile(w, r)()
		p, err := s.Photos.Add(r.Context(), c.user, c.space, r.Body)
		if err == nil {
			a.log.Info("photo added from another app", "app", c.app, "user", c.user, "photo", p.ID)
		}
		a.reply(w, http.StatusCreated, photoFor(c, p), err)
	}))
	// A document that turned out to be one.
	mux.HandleFunc(worldPaperPhoto, a.asPerson(s, toAdd, func(w http.ResponseWriter, r *http.Request, c worldCall) {
		f, err := s.Documents.PaperFile(r.Context(), c.space, r.PathValue("id"))
		if err != nil {
			a.fail(w, err)
			return
		}
		defer f.Close()
		p, err := s.Photos.Add(r.Context(), c.user, c.space, f)
		if err == nil {
			err = s.Documents.NoPaper(r.Context(), c.user, c.space, r.PathValue("id"))
		}
		a.reply(w, http.StatusCreated, photoFor(c, p), err)
	}))
	open := func(thumb bool) http.HandlerFunc {
		return a.asPerson(s, toRead, func(w http.ResponseWriter, r *http.Request, c worldCall) {
			p, f, err := s.Photos.Open(r.Context(), c.user, c.space, r.PathValue("id"), thumb)
			if err != nil {
				a.fail(w, err)
				return
			}
			defer f.Close()
			if thumb {
				p.Type = "image/jpeg"
			}
			w.Header().Set("Content-Type", p.Type)
			http.ServeContent(w, r, "", time.Time{}, f)
		})
	}
	mux.HandleFunc(worldPhoto, open(false))
	mux.HandleFunc(worldThumb, open(true))
	like := func(like bool) http.HandlerFunc {
		return a.asPerson(s, toLike, func(w http.ResponseWriter, r *http.Request, c worldCall) {
			a.reply(w, http.StatusNoContent, nil, s.Photos.Like(r.Context(), c.user, c.space, r.PathValue("id"), like))
		})
	}
	mux.HandleFunc(worldLike, like(true))
	mux.HandleFunc(worldUnlike, like(false))
	mux.HandleFunc(worldDeletePhoto, a.asPerson(s, toAdd, func(w http.ResponseWriter, r *http.Request, c worldCall) {
		a.reply(w, http.StatusNoContent, nil, s.Photos.Delete(r.Context(), c.user, c.space, r.PathValue("id")))
	}))
}
