package api

import (
	"net/http"

	"github.com/pennane/pennanen.dev/apps/log/internal/source/spotify"
)

func (s *Server) addSpotifyHistory(w http.ResponseWriter, r *http.Request) {
	if s.SpotifyHistory == nil {
		writeError(w, http.StatusNotImplemented, "spotify is not configured")
		return
	}
	var rows []spotify.HistoryRow
	if !readJSON(w, r, &rows) {
		return
	}
	pending, err := s.SpotifyHistory.Add(rows)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"pending": pending})
}
