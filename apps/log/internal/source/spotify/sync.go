package spotify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/syncs"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
)

const (
	SyncName      = "spotify"
	PlaysSyncName = "spotify-plays"
)

type Syncer struct {
	Store  *store.Store
	Client *Client
	Now    func() time.Time
}

func NewSyncer(s *store.Store, c *Client) *Syncer {
	return &Syncer{Store: s, Client: c, Now: time.Now}
}

type snapshot struct {
	recorder *Recorder
	p        *syncs.Progress
	start    string
	day      string
}

type track struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Album json.RawMessage `json:"album"`
}

func (s *Syncer) snapshotNow(p *syncs.Progress) snapshot {
	now := s.Now().UTC()
	return snapshot{
		recorder: NewRecorder(s.Store),
		p:        p,
		start:    now.Format(time.RFC3339),
		day:      now.Format(time.DateOnly),
	}
}

func (s *Syncer) WorkPlays(ctx context.Context, p *syncs.Progress) error {
	snap := s.snapshotNow(p)
	plays, err := s.Client.RecentlyPlayed(ctx)
	if errors.Is(err, ErrNotConnected) {
		return nil
	}
	if err != nil {
		return err
	}
	newlyPlayed := snap.plays(ctx, plays)
	snap.recorder.RefreshClaims(ctx, p, s.Client)
	unknown, err := unknownTracks(ctx, s.Store, slices.Compact(slices.Sorted(slices.Values(newlyPlayed))))
	if err != nil {
		return err
	}
	knowPlayedTracks(ctx, s.Store, s.Client, p, unknown)
	return fillTracklists(ctx, s.Store, s.Client, p)
}

func (s *Syncer) Work(ctx context.Context, p *syncs.Progress) error {
	snap := s.snapshotNow(p)
	check := listCheckedCleanly
	for _, timeRange := range TimeRanges {
		artists, err := s.Client.TopArtists(ctx, timeRange)
		if err != nil {
			return err
		}
		p.ChangedData()
		check = check.and(snap.topArtists(ctx, timeRange, artists))
	}
	for _, timeRange := range TimeRanges {
		tracks, err := s.Client.TopTracks(ctx, timeRange)
		if err != nil {
			return err
		}
		p.ChangedData()
		check = check.and(snap.topTracks(ctx, timeRange, tracks))
	}
	if check == listCheckedCleanly {
		snap.topListsChecked(ctx)
	}
	saved, err := s.Client.SavedAlbums(ctx)
	if err != nil {
		return err
	}
	stillSaved, err := savedIDs(saved)
	if err != nil {
		return err
	}
	if err := s.saves(ctx, snap, saved); err != nil {
		return err
	}
	if err := s.unsaves(ctx, snap, stillSaved); err != nil {
		return err
	}
	snap.recorder.RefreshClaims(ctx, p, s.Client)
	if err := s.Store.Propose(ctx, record.SourceSpotify); err != nil {
		p.Problem("logging and weighing what the rules say: %v", err)
	}
	if err := fillTracklists(ctx, s.Store, s.Client, p); err != nil {
		return err
	}
	unknown, err := s.Store.ObservedButUnknown(ctx, ObservationSource, record.SignalPlay, record.SourceSpotifyTrackID)
	if err != nil {
		return err
	}
	knowPlayedTracks(ctx, s.Store, s.Client, p, unknown)
	return knowCreditedArtists(ctx, s.Store, s.Client, p)
}

const topHundred = "top-100"

type topTrackEntry struct {
	Track string `json:"track"`
	Album string `json:"album"`
}

type topListData struct {
	Range   TimeRange `json:"range"`
	Day     string    `json:"day"`
	Depth   string    `json:"depth"`
	Entries any       `json:"entries"`
}

type listCheck string

const (
	listCheckedCleanly      listCheck = "checked-cleanly"
	listCheckedWithProblems listCheck = "checked-with-problems"
)

func (c listCheck) and(other listCheck) listCheck {
	if c == listCheckedWithProblems {
		return c
	}
	return other
}

type listChange string

const (
	listUnchanged listChange = "unchanged"
	listChanged   listChange = "changed"
)

func (n snapshot) topArtists(ctx context.Context, timeRange TimeRange, artists []json.RawMessage) listCheck {
	entries := make([]*string, 0, len(artists))
	for place, raw := range artists {
		var ref reference
		if err := json.Unmarshal(raw, &ref); err != nil || ref.ID == "" {
			n.p.Problem("top artist %s place %d: no artist id", timeRange, place+1)
			entries = append(entries, nil)
			continue
		}
		if _, err := n.recorder.KnowArtist(ctx, n.p, raw, Full); err != nil {
			n.p.Problem("top artist %s: %v", ref.Name, err)
		}
		entries = append(entries, &ref.ID)
	}
	return n.topList(ctx, record.SignalTopArtistList, timeRange, entries)
}

func (n snapshot) topTracks(ctx context.Context, timeRange TimeRange, tracks []json.RawMessage) listCheck {
	entries := make([]*topTrackEntry, 0, len(tracks))
	for place, raw := range tracks {
		entry, err := topTrackEntryOf(raw)
		if err != nil {
			n.p.Problem("top track %s place %d: %v", timeRange, place+1, err)
			entries = append(entries, nil)
			continue
		}
		var t track
		if err := json.Unmarshal(raw, &t); err != nil {
			n.p.Problem("top track %s: %v", entry.Track, err)
		} else if _, err := n.recorder.KnowAlbum(ctx, n.p, t.Album, Simplified); err != nil {
			n.p.Problem("top track %s: %v", t.Name, err)
		}
		entries = append(entries, &entry)
	}
	return n.topList(ctx, record.SignalTopTrackList, timeRange, entries)
}

func topTrackEntryOf(raw json.RawMessage) (topTrackEntry, error) {
	var t struct {
		ID    string `json:"id"`
		Album struct {
			ID string `json:"id"`
		} `json:"album"`
	}
	if err := json.Unmarshal(raw, &t); err != nil {
		return topTrackEntry{}, err
	}
	if t.ID == "" || t.Album.ID == "" {
		return topTrackEntry{}, errors.New("no track or album id")
	}
	return topTrackEntry{Track: t.ID, Album: t.Album.ID}, nil
}

func (n snapshot) topList(ctx context.Context, signal string, timeRange TimeRange, entries any) listCheck {
	about := record.Identity{Source: ObservationSource, ExternalID: fmt.Sprintf("%s:%s", signal, timeRange)}
	change, err := n.changeFromNewestList(ctx, about, entries)
	if err != nil {
		n.p.Problem("%s %s: %v", signal, timeRange, err)
		return listCheckedWithProblems
	}
	if change == listUnchanged {
		return listCheckedCleanly
	}
	key := fmt.Sprintf("%s:%s:%s", signal, timeRange, n.day)
	data := topListData{Range: timeRange, Day: n.day, Depth: topHundred, Entries: entries}
	if _, err := n.recorder.Observe(ctx, n.p, about, signal, key, n.start, CountSnapshots, data); err != nil {
		n.p.Problem("%s %s: %v", signal, timeRange, err)
		return listCheckedWithProblems
	}
	return listCheckedCleanly
}

func (n snapshot) changeFromNewestList(ctx context.Context, about record.Identity, entries any) (listChange, error) {
	newest, err := n.recorder.Store.NewestObservation(ctx, about)
	if errors.Is(err, store.ErrNotFound) {
		return listChanged, nil
	}
	if err != nil {
		return "", err
	}
	var stored struct {
		Entries []any `json:"entries"`
	}
	if err := json.Unmarshal(newest.Data, &stored); err != nil {
		return "", err
	}
	fresh, err := asPlainJSON(entries)
	if err != nil {
		return "", err
	}
	if reflect.DeepEqual(stored.Entries, fresh) {
		return listUnchanged, nil
	}
	return listChanged, nil
}

func asPlainJSON(entries any) ([]any, error) {
	encoded, err := json.Marshal(entries)
	if err != nil {
		return nil, err
	}
	var plain []any
	err = json.Unmarshal(encoded, &plain)
	return plain, err
}

func (n snapshot) topListsChecked(ctx context.Context) {
	data, err := json.Marshal(map[string]string{"day": n.day})
	if err != nil {
		n.p.Problem("top lists checked: %v", err)
		return
	}
	_, err = n.recorder.Store.Observe(ctx, record.Observation{
		About:      record.Identity{Source: ObservationSource, ExternalID: record.SignalTopListsChecked},
		Source:     ObservationSource,
		Signal:     record.SignalTopListsChecked,
		Key:        fmt.Sprintf("%s:%s", record.SignalTopListsChecked, n.day),
		ObservedAt: n.start,
		Data:       data,
	})
	if err != nil {
		n.p.Problem("top lists checked: %v", err)
	}
}

func (n snapshot) plays(ctx context.Context, plays []Play) []string {
	newlyPlayed := []string{}
	for _, play := range plays {
		var t track
		if err := json.Unmarshal(play.Track, &t); err != nil {
			n.p.Problem("play: %v", err)
			continue
		}
		if t.ID == "" {
			continue
		}
		album, err := n.recorder.KnowAlbum(ctx, n.p, t.Album, Simplified)
		if err != nil {
			n.p.Problem("play %s: %v", t.Name, err)
			continue
		}
		about := record.Identity{Source: record.SourceSpotifyTrackID, ExternalID: t.ID}
		key := fmt.Sprintf("%s:%s:%s", record.SignalPlay, play.PlayedAt, t.ID)
		data := map[string]any{"trackId": t.ID, "trackName": t.Name, "playedAt": play.PlayedAt, "albumId": album.ExternalID}
		outcome, err := n.recorder.Observe(ctx, n.p, about, record.SignalPlay, key, play.PlayedAt, CountPlays, data)
		if err != nil {
			n.p.Problem("play %s: %v", t.Name, err)
			continue
		}
		if outcome == store.Observed {
			n.p.ChangedData()
			newlyPlayed = append(newlyPlayed, t.ID)
		}
	}
	return newlyPlayed
}

func (s *Syncer) saves(ctx context.Context, n snapshot, saved []SavedAlbum) error {
	unsavedAlbums, err := s.Store.IdentitiesLastObservedAs(ctx, ObservationSource, []string{record.SignalSaved, record.SignalUnsaved}, record.SignalUnsaved)
	if err != nil {
		return err
	}
	wasUnsaved := map[record.Identity]struct{}{}
	for _, album := range unsavedAlbums {
		wasUnsaved[album] = struct{}{}
	}
	n.recordSaves(ctx, saved, wasUnsaved)
	return nil
}

func (n snapshot) recordSaves(ctx context.Context, saved []SavedAlbum, wasUnsaved map[record.Identity]struct{}) {
	for _, save := range saved {
		about, err := n.recorder.KnowAlbum(ctx, n.p, save.Album, Full)
		if err != nil {
			n.p.Problem("saved album: %v", err)
			continue
		}
		var ref reference
		if err := json.Unmarshal(save.Album, &ref); err != nil {
			n.p.Problem("saved album: %v", err)
			continue
		}
		key := fmt.Sprintf("%s:%s:%s", record.SignalSaved, ref.ID, save.AddedAt)
		if _, err := n.recorder.Observe(ctx, n.p, about, record.SignalSaved, key, save.AddedAt, CountSaves, map[string]any{"addedAt": save.AddedAt}); err != nil {
			n.p.Problem("saved %s: %v", ref.Name, err)
		}
		if _, unsaved := wasUnsaved[about]; unsaved {
			resavedKey := fmt.Sprintf("%s:%s:%s:%s", record.SignalSaved, ref.ID, save.AddedAt, n.day)
			if _, err := n.recorder.Observe(ctx, n.p, about, record.SignalSaved, resavedKey, n.start, CountSaves, map[string]any{"addedAt": save.AddedAt}); err != nil {
				n.p.Problem("saved again %s: %v", ref.Name, err)
			}
		}
	}
}

func savedIDs(saved []SavedAlbum) (map[string]struct{}, error) {
	ids := map[string]struct{}{}
	for _, save := range saved {
		var ref reference
		if err := json.Unmarshal(save.Album, &ref); err != nil {
			return nil, fmt.Errorf("saved albums: %w", err)
		}
		if ref.ID == "" {
			return nil, errors.New("saved albums: an album without an id")
		}
		ids[ref.ID] = struct{}{}
	}
	return ids, nil
}

func (s *Syncer) unsaves(ctx context.Context, n snapshot, stillSaved map[string]struct{}) error {
	wasSaved, err := s.Store.IdentitiesLastObservedAs(ctx, ObservationSource, []string{record.SignalSaved, record.SignalUnsaved}, record.SignalSaved)
	if err != nil {
		return err
	}
	for _, album := range wasSaved {
		if _, still := stillSaved[album.ExternalID]; still {
			continue
		}
		key := fmt.Sprintf("%s:%s:%s", record.SignalUnsaved, album.ExternalID, n.day)
		if _, err := n.recorder.Observe(ctx, n.p, album, record.SignalUnsaved, key, n.start, CountUnsaves, map[string]any{"day": n.day}); err != nil {
			n.p.Problem("unsaved %s: %v", album.ExternalID, err)
		}
	}
	return nil
}
