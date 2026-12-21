package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/pennane/pennanen.dev/apps/log/internal/platform/images"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/finna"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/igdb"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/letterboxd"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/openlibrary"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/spotify"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/syncs"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/tmdb"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

type Server struct {
	Store          *store.Store
	AdminToken     string
	Syncs          []*syncs.Sync
	IGDB           *igdb.Client
	TMDB           *tmdb.Client
	Letterboxd     *letterboxd.Syncer
	Spotify        *spotify.Client
	SpotifyHistory *spotify.History
	Backup         func(ctx context.Context) (string, error)
	Images         *images.Bucket
	Readiness      Readiness
	Finna          *finna.Client
	OpenLibrary    *openlibrary.Client
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("GET /public/items", s.whenServing(s.publicItems))
	mux.HandleFunc("GET /public/items/{kind}/{slug}", s.whenServing(s.publicItem))
	mux.HandleFunc("GET /public/kinds/{kind}", s.whenServing(s.publicKind))
	mux.HandleFunc("GET /public/kinds/{kind}/to-read", s.whenServing(s.publicToRead))
	mux.HandleFunc("GET /public/presentation", s.whenServing(s.publicPresentation))
	mux.HandleFunc("GET /images/{name}", s.serveImage)

	admin := http.NewServeMux()
	admin.HandleFunc("GET /admin/kinds", s.kinds)
	admin.HandleFunc("GET /admin/settings", s.adminSettings)
	admin.HandleFunc("PUT /admin/settings/axes", s.putAxes)
	admin.HandleFunc("PUT /admin/settings/kinds/{kind}", s.putKindSettings)
	admin.HandleFunc("PUT /admin/settings/tag-titles", s.putTagTitles)
	admin.HandleFunc("PUT /admin/settings/kind-order", s.putKindOrder)
	admin.HandleFunc("GET /admin/items", s.listItems)
	admin.HandleFunc("GET /admin/items/count", s.countItems)
	admin.HandleFunc("POST /admin/items", s.createItem)
	admin.HandleFunc("GET /admin/items/{id}", s.getItem)
	admin.HandleFunc("DELETE /admin/items/{id}", s.deleteItem)
	admin.HandleFunc("PATCH /admin/items/{id}/fields", s.changeFields)
	admin.HandleFunc("PATCH /admin/items/{id}/entry", s.changeEntry)
	admin.HandleFunc("PUT /admin/items/{id}/place", s.placeEntry)
	admin.HandleFunc("PUT /admin/items/{id}/sleeve/{side}", s.setSleevePhoto)
	admin.HandleFunc("DELETE /admin/items/{id}/sleeve/{side}", s.removeSleevePhoto)
	admin.HandleFunc("GET /admin/albums/owned", s.ownedAlbums)
	admin.HandleFunc("GET /admin/entries", s.listEntries)
	admin.HandleFunc("GET /admin/tags", s.tagsInUse)
	admin.HandleFunc("POST /admin/entries/change", s.changeEntries)
	admin.HandleFunc("PUT /admin/items/{id}/takes/{source}/{field}", s.setTakeFieldVisibility)
	admin.HandleFunc("POST /admin/relations", s.addRelation)
	admin.HandleFunc("DELETE /admin/relations", s.removeRelation)
	admin.HandleFunc("GET /admin/igdb/search", s.searchIGDB)
	admin.HandleFunc("POST /admin/items/from-igdb", s.addFromIGDB)
	admin.HandleFunc("PUT /admin/items/{id}/igdb", s.matchIGDB)
	admin.HandleFunc("PUT /admin/items/{id}/igdb/none", s.matchIGDBNone)
	admin.HandleFunc("GET /admin/tmdb/search", s.searchTMDB)
	admin.HandleFunc("POST /admin/items/from-tmdb", s.addFromTMDB)
	admin.HandleFunc("PUT /admin/items/{id}/tmdb", s.matchTMDB)
	admin.HandleFunc("PUT /admin/items/{id}/tmdb/none", s.matchTMDBNone)
	admin.HandleFunc("GET /admin/sync", s.syncReports)
	admin.HandleFunc("GET /admin/sync/{name}", s.syncReport)
	admin.HandleFunc("POST /admin/sync/{name}", s.startSync)
	admin.HandleFunc("POST /admin/letterboxd/export", s.importLetterboxdExport)
	admin.HandleFunc("POST /admin/books/import/{site}", s.importBooks)
	admin.HandleFunc("GET /admin/books/held", s.heldBooks)
	admin.HandleFunc("POST /admin/books/held/{id}", s.answerHeldBook)
	admin.HandleFunc("GET /admin/books/unclear-authors", s.unclearAuthors)
	admin.HandleFunc("PUT /admin/books/{id}/credits", s.putBookCredits)
	admin.HandleFunc("GET /admin/books/unchecked-titles", s.uncheckedTitles)
	admin.HandleFunc("POST /admin/books/{id}/titles/accept", s.acceptTitles)
	admin.HandleFunc("GET /admin/books/search", s.searchBooks)
	admin.HandleFunc("POST /admin/items/from-book", s.addBook)
	admin.HandleFunc("GET /admin/books/{id}/edition", s.bookEdition)
	admin.HandleFunc("PUT /admin/books/{id}/edition", s.chooseBookEdition)
	admin.HandleFunc("PUT /admin/books/{id}/work", s.decideBookWork)
	admin.HandleFunc("PUT /admin/books/{id}/main", s.makeMainVersion)
	admin.HandleFunc("PUT /admin/books/{id}/contents", s.setBookContents)
	admin.HandleFunc("PUT /admin/books/{id}/read-in", s.setReadIn)
	admin.HandleFunc("DELETE /admin/books/{id}/read-in", s.clearReadIn)
	admin.HandleFunc("GET /admin/spotify", s.spotifyConnection)
	admin.HandleFunc("GET /admin/spotify/authorize", s.spotifyAuthorize)
	admin.HandleFunc("POST /admin/spotify/connect", s.spotifyConnect)
	admin.HandleFunc("POST /admin/spotify/history", s.addSpotifyHistory)
	admin.HandleFunc("POST /admin/backup", s.backupNow)
	admin.HandleFunc("POST /admin/images/presign", s.presignImages)
	mux.Handle("/admin/", s.requireAdmin(admin))

	return mux
}

func (s *Server) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		presented := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if s.AdminToken == "" || subtle.ConstantTimeCompare([]byte(presented), []byte(s.AdminToken)) != 1 {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}

type adminKind struct {
	kind.Kind
	Axes store.Axes `json:"axes"`
}

func (s *Server) kinds(w http.ResponseWriter, r *http.Request) {
	axes, err := s.Store.Axes(r.Context())
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	settings, err := s.Store.AllKindSettings(r.Context())
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	kinds := []adminKind{}
	for _, k := range kind.Listed() {
		k.StatusesShown = settings[k.Name].StatusesShown
		used := store.Axes{}
		for _, key := range settings[k.Name].Axes {
			if axis, found := axes.Find(key); found {
				used = append(used, axis)
			}
		}
		kinds = append(kinds, adminKind{Kind: k, Axes: used})
	}
	writeJSON(w, http.StatusOK, kinds)
}

func (s *Server) putAxes(w http.ResponseWriter, r *http.Request) {
	var body store.Axes
	if !readJSON(w, r, &body) {
		return
	}
	axes, err := s.Store.SetAxes(r.Context(), body)
	respond(w, http.StatusOK, axes, err)
}

func (s *Server) putKindSettings(w http.ResponseWriter, r *http.Request) {
	k, known := kind.GetListed(r.PathValue("kind"))
	if !known {
		respond(w, 0, nil, store.ErrNotFound)
		return
	}
	body, err := s.Store.KindSettings(r.Context(), k)
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	if !readJSON(w, r, &body) {
		return
	}
	settings, err := s.Store.SetKindSettings(r.Context(), k, body)
	respond(w, http.StatusOK, settings, err)
}

func (s *Server) putTagTitles(w http.ResponseWriter, r *http.Request) {
	var body store.TagTitles
	if !readJSON(w, r, &body) {
		return
	}
	titles, err := s.Store.SetTagTitles(r.Context(), body)
	respond(w, http.StatusOK, titles, err)
}

func (s *Server) putKindOrder(w http.ResponseWriter, r *http.Request) {
	var body store.KindOrder
	if !readJSON(w, r, &body) {
		return
	}
	order, err := s.Store.SetKindOrder(r.Context(), body)
	respond(w, http.StatusOK, order, err)
}

func (s *Server) listItems(w http.ResponseWriter, r *http.Request) {
	filter, ok := itemFilterOf(w, r)
	if !ok {
		return
	}
	views, err := s.Store.ListItems(r.Context(), filter)
	respond(w, http.StatusOK, orEmpty(views), err)
}

func (s *Server) countItems(w http.ResponseWriter, r *http.Request) {
	filter, ok := itemFilterOf(w, r)
	if !ok {
		return
	}
	count, err := s.Store.CountItems(r.Context(), filter)
	respond(w, http.StatusOK, map[string]int{"count": count}, err)
}

func itemFilterOf(w http.ResponseWriter, r *http.Request) (store.ItemFilter, bool) {
	q := r.URL.Query()
	filter := store.ItemFilter{
		Kind:       q.Get("kind"),
		Status:     q.Get("status"),
		Visibility: store.Visibility(q.Get("visibility")),
		Suggested:  q.Get("suggested"),
		Dismissal:  store.DismissalChange(q.Get("dismissal")),
		Tag:        store.NormalizeTag(q.Get("tag")),
		Query:      q.Get("q"),
		Needs:      store.Need(q.Get("needs")),
	}
	if limit := q.Get("limit"); limit != "" {
		n, err := strconv.Atoi(limit)
		if err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, "limit takes a positive number")
			return store.ItemFilter{}, false
		}
		filter.Limit = n
	}
	return filter, true
}

func (s *Server) createItem(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Kind   string         `json:"kind"`
		Title  string         `json:"title"`
		Fields map[string]any `json:"fields"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	id, err := s.Store.CreateItem(r.Context(), body.Kind, body.Title, body.Fields)
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	view, err := s.Store.GetItem(r.Context(), id)
	respond(w, http.StatusCreated, view, err)
}

func (s *Server) getItem(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	view, err := s.Store.GetItem(r.Context(), id)
	respond(w, http.StatusOK, view, err)
}

func (s *Server) deleteItem(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	release, err := s.Store.HoldBooksIfOneOfThem(r.Context(), id)
	defer release()
	if err == nil {
		err = s.Store.DeleteItem(r.Context(), id)
	}
	s.mutated(w, err)
}

func (s *Server) changeFields(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var changes map[string]any
	if !ok || !readJSON(w, r, &changes) {
		return
	}
	release, err := s.Store.HoldBooksIfOneOfThem(r.Context(), id)
	defer release()
	if err == nil {
		err = s.Store.ChangeOverride(r.Context(), id, changes)
	}
	s.mutatedItem(w, r, id, err)
}

func (s *Server) changeEntry(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var change store.EntryChange
	if !ok || !readJSON(w, r, &change) {
		return
	}
	release, err := s.Store.HoldBooksIfOneOfThem(r.Context(), id)
	defer release()
	if err == nil {
		err = s.Store.ChangeEntry(r.Context(), id, change)
	}
	s.mutatedItem(w, r, id, err)
}

func (s *Server) changeEntries(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ItemIDs []int64           `json:"itemIds"`
		Change  store.EntryChange `json:"change"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	release, err := s.Store.HoldBooksIfAnyOfThem(r.Context(), body.ItemIDs)
	defer release()
	if err == nil {
		err = s.Store.ChangeEntries(r.Context(), body.ItemIDs, body.Change)
	}
	s.mutated(w, err)
}

func (s *Server) addRelation(w http.ResponseWriter, r *http.Request) {
	var rel store.Relation
	if !readJSON(w, r, &rel) {
		return
	}
	s.mutated(w, s.Store.AddRelation(r.Context(), rel))
}

func (s *Server) removeRelation(w http.ResponseWriter, r *http.Request) {
	var rel store.Relation
	if !readJSON(w, r, &rel) {
		return
	}
	s.mutated(w, s.Store.RemoveRelation(r.Context(), rel))
}

func (s *Server) setTakeFieldVisibility(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body struct {
		Visibility store.TakeFieldVisibility `json:"visibility"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	err := s.Store.SetTakeFieldVisibility(r.Context(), id, r.PathValue("source"), r.PathValue("field"), body.Visibility)
	s.mutatedItem(w, r, id, err)
}

func (s *Server) syncReports(w http.ResponseWriter, r *http.Request) {
	reports := make([]syncs.Report, 0, len(s.Syncs))
	for _, sync := range s.Syncs {
		reports = append(reports, sync.Last())
	}
	writeJSON(w, http.StatusOK, reports)
}

func (s *Server) syncReport(w http.ResponseWriter, r *http.Request) {
	if sync, found := s.findSync(w, r); found {
		writeJSON(w, http.StatusOK, sync.Last())
	}
}

func (s *Server) startSync(w http.ResponseWriter, r *http.Request) {
	sync, found := s.findSync(w, r)
	if !found {
		return
	}
	if err := sync.Start(context.WithoutCancel(r.Context())); errors.Is(err, syncs.ErrAlreadyRunning) {
		writeJSON(w, http.StatusConflict, sync.Last())
		return
	}
	writeJSON(w, http.StatusAccepted, sync.Last())
}

func (s *Server) findSync(w http.ResponseWriter, r *http.Request) (*syncs.Sync, bool) {
	name := r.PathValue("name")
	i := slices.IndexFunc(s.Syncs, func(sync *syncs.Sync) bool { return sync.Name() == name })
	if i < 0 {
		writeError(w, http.StatusNotImplemented, name+" is not configured")
		return nil, false
	}
	return s.Syncs[i], true
}

func (s *Server) tagsInUse(w http.ResponseWriter, r *http.Request) {
	tags, err := s.Store.TagsInUse(r.Context())
	respond(w, http.StatusOK, tags, err)
}

func (s *Server) backupNow(w http.ResponseWriter, r *http.Request) {
	if s.Backup == nil {
		writeError(w, http.StatusNotImplemented, "backups are not configured")
		return
	}
	key, err := s.Backup(r.Context())
	respond(w, http.StatusOK, map[string]string{"key": key}, err)
}

func (s *Server) mutated(w http.ResponseWriter, err error) {
	respond(w, http.StatusNoContent, nil, err)
}

func (s *Server) mutatedItem(w http.ResponseWriter, r *http.Request, id int64, err error) {
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	view, err := s.Store.GetItem(r.Context(), id)
	respond(w, http.StatusOK, view, err)
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id must be a number")
		return 0, false
	}
	return id, true
}

const maxBodyBytes = 1 << 20

func readJSON(w http.ResponseWriter, r *http.Request, into any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

func respond(w http.ResponseWriter, status int, body any, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, store.ErrInvalid):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, err.Error())
	case err != nil:
		slog.Error("request failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	case status == http.StatusNoContent:
		w.WriteHeader(status)
	default:
		writeJSON(w, status, body)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}

func orEmpty[T any](xs []T) []T {
	if xs == nil {
		return []T{}
	}
	return xs
}
