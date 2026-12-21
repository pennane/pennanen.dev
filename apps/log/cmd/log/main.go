package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/api"
	"github.com/pennane/pennanen.dev/apps/log/internal/platform/backup"
	"github.com/pennane/pennanen.dev/apps/log/internal/platform/db"
	"github.com/pennane/pennanen.dev/apps/log/internal/platform/images"
	"github.com/pennane/pennanen.dev/apps/log/internal/platform/jobs"
	"github.com/pennane/pennanen.dev/apps/log/internal/platform/revalidate"
	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/rule"
	"github.com/pennane/pennanen.dev/apps/log/internal/sleeves"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/books"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/discogs"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/finna"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/igdb"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/letterboxd"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/openlibrary"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/spotify"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/steam"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/syncs"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/tmdb"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/take"
	"github.com/pennane/pennanen.dev/apps/log/internal/world"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

const (
	importSleevesCommand = "import-sleeves"
	moveImagesCommand    = "move-images"
)

func main() {
	commands := map[string]func([]string) error{
		importSleevesCommand: importSleeves,
		moveImagesCommand:    moveImages,
	}
	if len(os.Args) > 1 {
		if command, known := commands[os.Args[1]]; known {
			if err := command(os.Args[2:]); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		}
	}
	if err := run(); err != nil {
		slog.Error("log stopped", "err", err)
		os.Exit(1)
	}
}

func importSleeves(args []string) error {
	flags := flag.NewFlagSet(importSleevesCommand, flag.ContinueOnError)
	check := flags.Bool("check", false, "list what would match without writing anything")
	apiURL := flags.String("api", os.Getenv("LOG_API_URL"), "the live log's address; LOG_API_URL")
	flags.Usage = func() {
		fmt.Fprintf(flags.Output(), "usage: log %s [-check] [-api URL] <dir>\nneeds LOG_ADMIN_TOKEN, and for writing R2_ACCOUNT_ID and IMAGES_R2_*\n", importSleevesCommand)
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		flags.Usage()
		return errors.New("name one directory of sleeve photos")
	}
	token := os.Getenv("LOG_ADMIN_TOKEN")
	if *apiURL == "" || token == "" {
		return errors.New("the live log's address (-api or LOG_API_URL) and LOG_ADMIN_TOKEN are needed")
	}
	mode := sleeves.Writing
	if *check {
		mode = sleeves.Checking
	}
	var bucket *images.Bucket
	if mode == sleeves.Writing {
		var configured bool
		if bucket, configured = imagesFromEnv(); !configured || bucket.Originals.Bucket == "" {
			return errors.New("R2_ACCOUNT_ID and IMAGES_R2_BUCKET, IMAGES_R2_ORIGINALS_BUCKET (for sleeves), IMAGES_R2_ACCESS_KEY_ID, IMAGES_R2_SECRET_ACCESS_KEY are needed to upload photos")
		}
	}
	report, err := sleeves.Import(context.Background(), sleeves.API{BaseURL: *apiURL, Token: token}, bucket, flags.Arg(0), mode)
	report.Print(os.Stdout)
	return err
}

func moveImages(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: log %s <image directory>", moveImagesCommand)
	}
	bucket, configured := imagesFromEnv()
	if !configured {
		return errors.New("R2_ACCOUNT_ID and IMAGES_R2_BUCKET, IMAGES_R2_ACCESS_KEY_ID, IMAGES_R2_SECRET_ACCESS_KEY are needed")
	}
	moved, err := bucket.Move(context.Background(), args[0])
	moved.Print(os.Stdout)
	if err != nil {
		return err
	}
	if len(moved.Failed) > 0 {
		return errors.New("some images did not verify")
	}
	return nil
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dbPath := env("LOG_DB", "log.db")
	database, err := db.Open(ctx, dbPath)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer database.Close()
	records := record.New(database, reading.ReadRecord, reading.ReadersVersion)
	derived := world.New(database, records)
	st := store.New(database, records, derived, []rule.Proposer{letterboxd.Proposer, spotify.Proposer, steam.Proposer, discogs.Proposer, books.ShelfProposer, books.AuthorProposer})

	notifier := &revalidate.Notifier{
		URL:      os.Getenv("REVALIDATE_URL"),
		Secret:   os.Getenv("REVALIDATE_SECRET"),
		Tags:     []string{"log"},
		Debounce: 5 * time.Second,
	}

	pictures, picturesConfigured := imagesFromEnv()
	if !picturesConfigured {
		slog.Warn("IMAGES_R2_* settings missing; image uploads disabled")
	}

	server := &api.Server{Store: st, AdminToken: os.Getenv("LOG_ADMIN_TOKEN"), Images: pictures, Finna: finna.NewClient(), OpenLibrary: openlibrary.NewClient()}
	server.Readiness.Set(api.Starting)
	if server.AdminToken == "" {
		slog.Warn("LOG_ADMIN_TOKEN is empty; admin endpoints will refuse every request")
	}

	var daily, hourly []jobs.Job
	newSync := func(name, source string, work syncs.Work, onChange func()) (*syncs.Sync, error) {
		sync, err := syncs.New(ctx, name, source, work, st, onChange)
		if err != nil {
			return nil, err
		}
		server.Syncs = append(server.Syncs, sync)
		return sync, nil
	}
	addSync := func(name, source string, work syncs.Work) error {
		sync, err := newSync(name, source, work, leaveTheSiteUntilTheWeeklyRefresh)
		if err != nil {
			return err
		}
		daily = append(daily, sync.Job())
		return nil
	}

	if key, id := os.Getenv("STEAM_API_KEY"), os.Getenv("STEAM_ID"); key != "" && id != "" {
		if err := addSync(steam.SyncName, record.SourceSteam, steam.NewSyncer(st, steam.NewClient(key, id)).Work); err != nil {
			return err
		}
	} else {
		slog.Warn("STEAM_API_KEY or STEAM_ID missing; steam sync disabled")
	}

	if id, secret := os.Getenv("IGDB_CLIENT_ID"), os.Getenv("IGDB_CLIENT_SECRET"); id != "" && secret != "" {
		server.IGDB = igdb.NewClient(id, secret)
		if err := addSync(igdb.SyncName, record.SourceSteam, igdb.NewMatcher(st, server.IGDB).Work); err != nil {
			return err
		}
	} else {
		slog.Warn("IGDB_CLIENT_ID or IGDB_CLIENT_SECRET missing; igdb disabled")
	}

	var letterboxdPages tmdb.LetterboxdPages
	if username := os.Getenv("LETTERBOXD_USERNAME"); username != "" {
		client := letterboxd.NewClient(username)
		letterboxdPages = client
		server.Letterboxd = letterboxd.NewSyncer(st, client)
		if err := addSync(letterboxd.SyncName, record.SourceLetterboxd, server.Letterboxd.Work); err != nil {
			return err
		}
	} else {
		slog.Warn("LETTERBOXD_USERNAME missing; letterboxd sync disabled")
	}

	if token := os.Getenv("TMDB_READ_TOKEN"); token != "" {
		server.TMDB = tmdb.NewClient(token)
		if err := addSync(tmdb.SyncName, record.SourceLetterboxd, tmdb.NewMatcher(st, server.TMDB, letterboxdPages).Work); err != nil {
			return err
		}
	} else {
		slog.Warn("TMDB_READ_TOKEN missing; tmdb matching disabled")
	}

	if id, secret := os.Getenv("SPOTIFY_CLIENT_ID"), os.Getenv("SPOTIFY_CLIENT_SECRET"); id != "" && secret != "" {
		server.Spotify = spotify.NewClient(id, secret, st)
		syncer := spotify.NewSyncer(st, server.Spotify)
		if err := addSync(spotify.SyncName, record.SourceSpotify, syncer.Work); err != nil {
			return err
		}
		plays, err := newSync(spotify.PlaysSyncName, record.SourceSpotify, syncer.WorkPlays, leaveTheSiteUntilTheWeeklyRefresh)
		if err != nil {
			return err
		}
		hourly = append(hourly, plays.Job())
		server.SpotifyHistory = spotify.NewHistory(st, server.Spotify)
		if _, err := newSync(spotify.HistorySyncName, record.SourceSpotify, server.SpotifyHistory.Work, leaveTheSiteUntilTheWeeklyRefresh); err != nil {
			return err
		}
	} else {
		slog.Warn("SPOTIFY_CLIENT_ID or SPOTIFY_CLIENT_SECRET missing; spotify sync disabled")
	}

	if username, token := os.Getenv("DISCOGS_USERNAME"), os.Getenv("DISCOGS_TOKEN"); username != "" && token != "" {
		syncer := &discogs.Syncer{Store: st, Collection: discogs.NewClient(username, token)}
		if err := addSync(discogs.SyncName, record.SourceDiscogs, syncer.Work); err != nil {
			return err
		}
	} else {
		slog.Warn("DISCOGS_USERNAME or DISCOGS_TOKEN missing; discogs sync disabled")
	}

	if err := addSync(books.FactsSyncName, books.AuthorProposer.Source, books.NewFacts(st, api.BookSites()).Work); err != nil {
		return err
	}

	if target, configured := r2FromEnv(); configured {
		b := &backup.Backup{DB: database, ScratchDir: filepath.Dir(dbPath), Target: target}
		server.Backup = b.Run
		daily = append(daily, jobs.Job{Name: "backup", Run: func(ctx context.Context) error {
			key, err := b.Run(ctx)
			if err == nil {
				slog.Info("backup uploaded", "key", key)
			}
			return err
		}})
	} else {
		slog.Warn("R2 settings missing; backups disabled")
	}

	siteRefresh := []jobs.Job{{Name: "site-refresh", Run: func(context.Context) error {
		notifier.Changed()
		return nil
	}}}

	go jobs.RunDaily(ctx, 4, 0, daily)
	go jobs.RunWeekly(ctx, time.Monday, 5, 0, siteRefresh)
	go jobs.RunEvery(ctx, time.Hour, hourly)

	httpServer := &http.Server{
		Addr:              env("LOG_ADDR", "127.0.0.1:3005"),
		Handler:           server.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		httpServer.Shutdown(shutdown)
	}()
	started := make(chan error, 1)
	go func() { started <- startUp(ctx, database, st, &server.Readiness) }()
	served := make(chan error, 1)
	go func() { served <- httpServer.ListenAndServe() }()
	slog.Info("log listening", "addr", httpServer.Addr, "db", dbPath)
	for {
		select {
		case err := <-started:
			if err != nil {
				return err
			}
			started = nil
		case err := <-served:
			if errors.Is(err, http.ErrServerClosed) {
				return nil
			}
			return err
		}
	}
}

func startUp(ctx context.Context, database *sql.DB, st *store.Store, readiness *api.Readiness) error {
	readiness.Set(api.Rebuilding)
	if err := take.WriteKindStatuses(ctx, database, kind.All()); err != nil {
		return fmt.Errorf("write kind statuses: %w", err)
	}
	reread, err := st.RereadClaims(ctx)
	if err != nil {
		return fmt.Errorf("re-read claims: %w", err)
	}
	slog.Info("claims re-read at start", "count", reread)
	if err := st.ProposeAll(ctx); err != nil {
		return fmt.Errorf("propose at start: %w", err)
	}
	readiness.Set(api.Serving)
	slog.Info("log serving")
	return nil
}

func leaveTheSiteUntilTheWeeklyRefresh() {}

func r2FromEnv() (backup.R2, bool) {
	r := backup.R2{
		AccountID:       os.Getenv("R2_ACCOUNT_ID"),
		AccessKeyID:     os.Getenv("R2_ACCESS_KEY_ID"),
		SecretAccessKey: os.Getenv("R2_SECRET_ACCESS_KEY"),
		Bucket:          os.Getenv("R2_BUCKET"),
	}
	return r, r.AccountID != "" && r.AccessKeyID != "" && r.SecretAccessKey != "" && r.Bucket != ""
}

func imagesFromEnv() (*images.Bucket, bool) {
	bucket := &images.Bucket{
		R2: backup.R2{
			AccountID:       os.Getenv("R2_ACCOUNT_ID"),
			AccessKeyID:     os.Getenv("IMAGES_R2_ACCESS_KEY_ID"),
			SecretAccessKey: os.Getenv("IMAGES_R2_SECRET_ACCESS_KEY"),
			Bucket:          os.Getenv("IMAGES_R2_BUCKET"),
		},
		Originals: backup.R2{
			AccountID:       os.Getenv("R2_ACCOUNT_ID"),
			AccessKeyID:     os.Getenv("IMAGES_R2_ACCESS_KEY_ID"),
			SecretAccessKey: os.Getenv("IMAGES_R2_SECRET_ACCESS_KEY"),
			Bucket:          os.Getenv("IMAGES_R2_ORIGINALS_BUCKET"),
		},
		PublicURL: os.Getenv("IMAGES_PUBLIC_URL"),
	}
	r2 := bucket.R2
	if r2.AccountID == "" || r2.AccessKeyID == "" || r2.SecretAccessKey == "" || r2.Bucket == "" {
		return nil, false
	}
	return bucket, true
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
