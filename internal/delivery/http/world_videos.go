package http

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/kipit-labs/kipitdocs/internal/domain"
)

// videoOfWorld is what a video has over a photo.
type videoOfWorld struct {
	// Seconds is how long it lasts, 0 when it doesn't say.
	Seconds int   `json:"seconds"`
	Size    int64 `json:"size"`
}

// uploadOfWorld is a video on its way: Sent of its Size came.
type uploadOfWorld struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
	Sent int64  `json:"sent"`
}

func uploadFor(v domain.VideoUpload) uploadOfWorld {
	return uploadOfWorld{ID: v.ID, Name: v.Name, Size: v.Size, Sent: v.Sent}
}

func uploadsFor(ctx context.Context, s Services, c worldCall) ([]uploadOfWorld, error) {
	vs, err := s.Photos.Uploads(ctx, c.user, c.space)
	out := make([]uploadOfWorld, len(vs))
	for i, v := range vs {
		out[i] = uploadFor(v)
	}
	return out, err
}

// pieceOfWorld answers a piece: how much came by now, and the photo the video is once all did.
type pieceOfWorld struct {
	Sent  int64         `json:"sent"`
	Photo *photoOfWorld `json:"photo,omitempty"`
}

func (a *API) mountWorldVideos(mux *http.ServeMux, s Services) {
	// The same name and size again is the one under way.
	mux.HandleFunc(worldStartVideo, a.asPerson(s, toAdd, func(w http.ResponseWriter, r *http.Request, c worldCall) {
		var in struct {
			Name string `json:"name"`
			Size int64  `json:"size"`
			Zone string `json:"zone"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
			a.fail(w, fmt.Errorf("%w: %w", domain.ErrInvalid, err))
			return
		}
		v, err := s.Photos.Start(r.Context(), c.user, c.space, in.Name, in.Size, in.Zone)
		a.reply(w, http.StatusOK, uploadFor(v), err)
	}))
	// The body is what comes after the first ?at= bytes. At another place than where the video is, nothing is kept: the
	// answer says where to go on from.
	mux.HandleFunc(worldVideoPiece, a.asPerson(s, toAdd, func(w http.ResponseWriter, r *http.Request, c worldCall) {
		defer takeFile(w, r)()
		at, err := strconv.ParseInt(r.URL.Query().Get("at"), 10, 64)
		if err != nil {
			a.fail(w, domain.ErrInvalid)
			return
		}
		sent, p, err := s.Photos.Piece(r.Context(), c.user, c.space, r.PathValue("id"), at, r.Body)
		out := pieceOfWorld{Sent: sent}
		if err == nil && p != nil {
			photo := photoFor(c, *p)
			out.Photo = &photo
			a.log.Info("video added from another app", "app", c.app, "user", c.user, "photo", p.ID)
		}
		a.reply(w, http.StatusOK, out, err)
	}))
	// A picture of it, which its sender's browser draws: this server plays no video.
	mux.HandleFunc(worldVideoThumb, a.asPerson(s, toAdd, func(w http.ResponseWriter, r *http.Request, c worldCall) {
		defer takeFile(w, r)()
		picture, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
		if err != nil {
			a.fail(w, domain.ErrFileTooBig)
			return
		}
		a.reply(w, http.StatusNoContent, nil, s.Photos.Picture(r.Context(), c.user, c.space, r.PathValue("id"), picture))
	}))
	mux.HandleFunc(worldDropVideo, a.asPerson(s, toAdd, func(w http.ResponseWriter, r *http.Request, c worldCall) {
		a.reply(w, http.StatusNoContent, nil, s.Photos.Drop(r.Context(), c.user, c.space, r.PathValue("id")))
	}))
}
