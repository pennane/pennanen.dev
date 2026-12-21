package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/letterboxd"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/syncs"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/tmdb"
)

const (
	LetterboxdExportSyncName = "letterboxd-export"
	maxLetterboxdExportBytes = 32 << 20
)

func (s *Server) importLetterboxdExport(w http.ResponseWriter, r *http.Request) {
	if s.Letterboxd == nil {
		writeError(w, http.StatusNotImplemented, "letterboxd is not configured")
		return
	}
	archive, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxLetterboxdExportBytes))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "the export is larger than 32 MB")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	export, err := letterboxd.ParseExport(archive)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	run, err := syncs.New(r.Context(), LetterboxdExportSyncName, record.SourceLetterboxd, func(ctx context.Context, p *syncs.Progress) error {
		return s.Letterboxd.Import(ctx, p, export)
	}, s.Store, nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	report := run.Run(context.WithoutCancel(r.Context()))
	s.startIfConfigured(r.Context(), tmdb.SyncName)
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) startIfConfigured(ctx context.Context, syncName string) {
	i := slices.IndexFunc(s.Syncs, func(sync *syncs.Sync) bool { return sync.Name() == syncName })
	if i >= 0 {
		s.Syncs[i].Start(context.WithoutCancel(ctx))
	}
}
