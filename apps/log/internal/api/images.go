package api

import (
	"net/http"
	"time"
)

const mostImagesPerPresign = 8

type PresignRequest struct {
	Names []string `json:"names"`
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
	if len(request.Names) == 0 || len(request.Names) > mostImagesPerPresign {
		writeError(w, http.StatusBadRequest, "name between one and eight images")
		return
	}
	presigned, err := s.Images.Presign(request.Names, time.Now())
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, presigned)
}

func (s *Server) serveImage(w http.ResponseWriter, r *http.Request) {
	s.Images.Redirect(w, r)
}
