package api

import (
	"errors"
	"net/http"

	"github.com/pennane/pennanen.dev/apps/log/internal/platform/images"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
)

type PublicSleeve struct {
	Front string `json:"front,omitempty"`
	Back  string `json:"back,omitempty"`
}

func publicSleeveOf(sleeve *store.Sleeve) *PublicSleeve {
	if sleeve == nil {
		return nil
	}
	public := &PublicSleeve{}
	if sleeve.Front != nil {
		public.Front = sleeve.Front.Display
	}
	if sleeve.Back != nil {
		public.Back = sleeve.Back.Display
	}
	return public
}

type SleevePhotoUpload struct {
	Image string `json:"image"`
}

func (s *Server) setSleevePhoto(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var upload SleevePhotoUpload
	if !ok || !readJSON(w, r, &upload) {
		return
	}
	side, err := store.ParseSleeveSide(r.PathValue("side"))
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	if s.Images == nil {
		writeError(w, http.StatusServiceUnavailable, "images are not configured")
		return
	}
	original, err := s.Images.Read(upload.Image)
	if errors.Is(err, images.ErrNotFound) {
		writeError(w, http.StatusUnprocessableEntity, "upload the image first: "+err.Error())
		return
	}
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	saved, err := s.Images.SaveWithDisplaySize(r.Context(), original)
	if errors.Is(err, images.ErrNotAnImage) {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	photo := store.SleevePhoto{Original: saved.Original, Display: saved.Display}
	s.mutatedItem(w, r, id, s.Store.SetSleevePhoto(r.Context(), id, side, photo))
}

func (s *Server) removeSleevePhoto(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	side, err := store.ParseSleeveSide(r.PathValue("side"))
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	s.mutatedItem(w, r, id, s.Store.RemoveSleevePhoto(r.Context(), id, side))
}
