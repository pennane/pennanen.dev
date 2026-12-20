package discogs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/source/syncs"
	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

const SyncName = "discogs"

var errEmptyCollection = errors.New("discogs returned no copies while copies are recorded; nothing was removed")

const (
	CountCopiesSeen  = "copies-seen"
	CountCopiesAdded = "copies-added"
	CountCopiesGone  = "copies-gone"
	CountMatched     = "matched"
)

type Collection interface {
	Collection(ctx context.Context) ([]Copy, error)
	OriginalYear(ctx context.Context, masterID int64) (int, error)
	NameVariations(ctx context.Context, artistID int64) ([]string, error)
}

type Syncer struct {
	Store      *store.Store
	Collection Collection
}

type recorded struct {
	artists  map[string]json.RawMessage
	releases map[string]json.RawMessage
	takes    map[string]json.RawMessage
}

type knownItems struct {
	kindName   string
	holding    string
	candidates Candidates
}

func (s *Syncer) Work(ctx context.Context, p *syncs.Progress) error {
	copies, err := s.Collection.Collection(ctx)
	if err != nil {
		return err
	}
	p.Add(CountCopiesSeen, len(copies))
	stored, err := s.recorded(ctx)
	if err != nil {
		return err
	}
	if len(copies) == 0 && len(stored.takes) > 0 {
		return errEmptyCollection
	}
	albums, err := s.known(ctx, kind.Album, record.SourceSpotifyAlbum)
	if err != nil {
		return err
	}
	artists, err := s.known(ctx, kind.Artist, record.SourceSpotifyArtist)
	if err != nil {
		return err
	}
	releases := releasesOf(copies)
	credited := map[int64]reading.DiscogsArtist{}
	for _, artist := range artistsOf(releases) {
		artist, err := s.putArtist(ctx, p, stored, artists, artist)
		if err != nil {
			p.Problem("artist %s: %v", artist.Name, err)
		}
		credited[artist.ID] = artist
	}
	for _, c := range releases {
		if err := s.putRelease(ctx, p, stored, c); err != nil {
			p.Problem("%s: %v", c.Release.Title, err)
		}
	}
	for _, c := range releases {
		if err := s.matchAlbum(ctx, p, albums, credited, c.Release); err != nil {
			p.Problem("%s: %v", c.Release.Title, err)
		}
	}
	for _, c := range copies {
		if err := s.putTake(ctx, p, stored, c); err != nil {
			p.Problem("copy %d of %s: %v", c.InstanceID, c.Release.Title, err)
		}
	}
	if err := s.removeGoneTakes(ctx, p, stored, copies); err != nil {
		return err
	}
	return ctx.Err()
}

func (s *Syncer) recorded(ctx context.Context) (recorded, error) {
	var r recorded
	var err error
	if r.artists, err = s.Store.RecordedClaims(ctx, record.SourceDiscogsArtist); err != nil {
		return r, err
	}
	if r.releases, err = s.Store.RecordedClaims(ctx, record.SourceDiscogsRelease); err != nil {
		return r, err
	}
	r.takes, err = s.Store.RecordedClaims(ctx, record.SourceDiscogsTake)
	return r, err
}

func (s *Syncer) known(ctx context.Context, kindName, holding string) (*knownItems, error) {
	known, err := s.Store.KnownOfKind(ctx, kindName, holding)
	if err != nil {
		return nil, err
	}
	return &knownItems{kindName: kindName, holding: holding, candidates: NewCandidates(known)}, nil
}

func releasesOf(copies []Copy) []Copy {
	seen := map[int64]struct{}{}
	var releases []Copy
	for _, c := range copies {
		if _, already := seen[c.Release.ID]; already {
			continue
		}
		seen[c.Release.ID] = struct{}{}
		releases = append(releases, c)
	}
	return releases
}

func artistsOf(releases []Copy) []reading.DiscogsArtist {
	seen := map[int64]struct{}{}
	var artists []reading.DiscogsArtist
	for _, c := range releases {
		for _, credit := range c.Release.Artists {
			if _, already := seen[credit.ID]; already {
				continue
			}
			seen[credit.ID] = struct{}{}
			artists = append(artists, reading.DiscogsArtist{ID: credit.ID, Name: credit.Name})
		}
	}
	return artists
}

func discogsIdentity(source string, id int64) record.Identity {
	return record.Identity{Source: source, ExternalID: strconv.FormatInt(id, 10)}
}

func (s *Syncer) putArtist(ctx context.Context, p *syncs.Progress, stored recorded, artists *knownItems, artist reading.DiscogsArtist) (reading.DiscogsArtist, error) {
	id := discogsIdentity(record.SourceDiscogsArtist, artist.ID)
	artist, err := s.withNameVariations(ctx, p, stored.artists[id.ExternalID], artist)
	if err != nil {
		return artist, err
	}
	if _, err := putUnlessRecorded(p, stored.artists, id, artist, func(raw json.RawMessage) error {
		return s.Store.PutClaim(ctx, id, raw)
	}); err != nil {
		return artist, err
	}
	return artist, s.matchOnto(ctx, p, artists, id, func(c Candidates) (int64, Match) { return c.Artist(artist) })
}

func (s *Syncer) withNameVariations(ctx context.Context, p *syncs.Progress, raw json.RawMessage, artist reading.DiscogsArtist) (reading.DiscogsArtist, error) {
	if raw != nil {
		var before reading.DiscogsArtist
		if err := json.Unmarshal(raw, &before); err != nil {
			return artist, err
		}
		if before.VariationsLookup == reading.NameVariationsLookedUp {
			artist.VariationsLookup, artist.NameVariations = before.VariationsLookup, before.NameVariations
			return artist, nil
		}
	}
	variations, err := s.Collection.NameVariations(ctx, artist.ID)
	if errors.Is(err, ErrNotFound) {
		artist.VariationsLookup, artist.NameVariations = reading.NameVariationsLookedUp, nil
		return artist, nil
	}
	if err != nil {
		p.Problem("artist %s: %v", artist.Name, err)
		return artist, nil
	}
	artist.VariationsLookup, artist.NameVariations = reading.NameVariationsLookedUp, variations
	return artist, nil
}

func (s *Syncer) putRelease(ctx context.Context, p *syncs.Progress, stored recorded, c Copy) error {
	id := discogsIdentity(record.SourceDiscogsRelease, c.Release.ID)
	before, err := recordedRelease(stored.releases[id.ExternalID])
	if err != nil {
		return err
	}
	release := c.Release
	release.OriginalYear = before.OriginalYear
	if release.OriginalYear == 0 && release.MasterID > 0 {
		if release.OriginalYear, err = s.Collection.OriginalYear(ctx, release.MasterID); err != nil {
			p.Problem("%s: %v", release.Title, err)
		}
	}
	_, err = putUnlessRecorded(p, stored.releases, id, release, func(raw json.RawMessage) error {
		return s.Store.PutClaim(ctx, id, raw)
	})
	return err
}

func recordedRelease(raw json.RawMessage) (reading.DiscogsRelease, error) {
	var release reading.DiscogsRelease
	if raw == nil {
		return release, nil
	}
	return release, json.Unmarshal(raw, &release)
}

func (s *Syncer) matchAlbum(ctx context.Context, p *syncs.Progress, albums *knownItems, credited map[int64]reading.DiscogsArtist, release reading.DiscogsRelease) error {
	if len(release.Artists) == 0 {
		return nil
	}
	mainArtist, known := credited[release.Artists[0].ID]
	if !known {
		mainArtist = reading.DiscogsArtist{ID: release.Artists[0].ID, Name: release.Artists[0].Name}
	}
	id := discogsIdentity(record.SourceDiscogsRelease, release.ID)
	return s.matchOnto(ctx, p, albums, id, func(c Candidates) (int64, Match) {
		return c.Album(mainArtist, release.Title)
	})
}

func (s *Syncer) matchOnto(ctx context.Context, p *syncs.Progress, known *knownItems, id record.Identity, find func(Candidates) (int64, Match)) error {
	if _, err := s.Store.ClaimOf(ctx, id, known.holding); !errors.Is(err, store.ErrNotFound) {
		return err
	}
	itemID, match := find(known.candidates)
	if match != OneMatch {
		return nil
	}
	if err := s.Store.MatchOnto(ctx, id, itemID); err != nil {
		return err
	}
	if _, err := s.Store.ClaimOf(ctx, id, known.holding); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		return err
	}
	p.Add(CountMatched, 1)
	p.ChangedData()
	refreshed, err := s.known(ctx, known.kindName, known.holding)
	if err != nil {
		return err
	}
	*known = *refreshed
	return nil
}

func (s *Syncer) putTake(ctx context.Context, p *syncs.Progress, stored recorded, c Copy) error {
	id := discogsIdentity(record.SourceDiscogsTake, c.InstanceID)
	release := discogsIdentity(record.SourceDiscogsRelease, c.Release.ID)
	take := reading.DiscogsTake{InstanceID: c.InstanceID, ReleaseID: c.Release.ID, DateAdded: c.DateAdded, Folder: c.Folder}
	change, err := putUnlessRecorded(p, stored.takes, id, take, func(raw json.RawMessage) error {
		return s.Store.PutClaimAbout(ctx, id, release, raw)
	})
	if change == record.Added {
		p.Add(CountCopiesAdded, 1)
	}
	return err
}

func (s *Syncer) removeGoneTakes(ctx context.Context, p *syncs.Progress, stored recorded, copies []Copy) error {
	inCollection := map[string]struct{}{}
	for _, c := range copies {
		inCollection[strconv.FormatInt(c.InstanceID, 10)] = struct{}{}
	}
	for externalID := range stored.takes {
		if _, kept := inCollection[externalID]; kept {
			continue
		}
		if err := s.Store.RemoveClaim(ctx, record.Identity{Source: record.SourceDiscogsTake, ExternalID: externalID}); err != nil {
			return err
		}
		p.Add(CountCopiesGone, 1)
		p.ChangedData()
	}
	return nil
}

func putUnlessRecorded(p *syncs.Progress, stored map[string]json.RawMessage, id record.Identity, data any, put func(raw json.RawMessage) error) (record.Change, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	before, present := stored[id.ExternalID]
	if present && bytes.Equal(before, raw) {
		return record.Unchanged, nil
	}
	if err := put(raw); err != nil {
		return "", err
	}
	p.ChangedData()
	if present {
		return record.Changed, nil
	}
	return record.Added, nil
}
