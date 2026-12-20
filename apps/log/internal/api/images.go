package api

import (
	"github.com/pennane/pennanen.dev/apps/log/internal/platform/images"
	"net/http"
	"time"
)

const mostImagesPerPresign = 8

type PresignRequest struct {
	Images []images.Wanted `json:"images"`
}

func (s *Server) presignImages(w http.ResponseWriter, r *http.Request) {
	var request PresignRequest
	if !readJSON(w, r, &request) {
		return
	}
	if s.Images == nil {
		writeError(w, http.StatusServiceUnavailable, "images are not configured")
		return
	}
	if len(request.Images) == 0 || len(request.Images) > mostImagesPerPresign {
		writeError(w, http.StatusBadRequest, "name between one and eight images and where each goes")
		return
	}
	presigned, err := s.Images.Presign(request.Images, time.Now())
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, presigned)
}

func (s *Server) serveImage(w http.ResponseWriter, r *http.Request) {
	s.Images.Redirect(w, r)
}
