package api

import (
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

func (s *Server) ownedAlbums(w http.ResponseWriter, r *http.Request) {
	owned, err := s.Store.OwnedAlbums(r.Context())
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	for i := range owned {
		if owned[i].Sleeve, err = s.Store.SleeveOf(r.Context(), owned[i].ItemID); err != nil {
			respond(w, 0, nil, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, owned)
}

func (s *Server) setSleevePhoto(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var photo store.SleevePhoto
	if !ok || !readJSON(w, r, &photo) {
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
	for _, held := range []images.Wanted{
		{Name: photo.Original, Destination: images.Original},
		{Name: photo.Display, Destination: images.Shown},
	} {
		name := held.Name
		if !images.IsName(name) {
			writeError(w, http.StatusUnprocessableEntity, name+" is not an image name")
			return
		}
		stored, err := s.Images.Has(r.Context(), held.Destination, name)
		if err != nil {
			respond(w, 0, nil, err)
			return
		}
		if !stored {
			writeError(w, http.StatusUnprocessableEntity, "upload the image first: "+name)
			return
		}
	}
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
