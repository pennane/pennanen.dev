package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"

	"github.com/pennane/pennanen.dev/apps/log/internal/world/genre"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

type GenreArtist struct {
	Slug    string `json:"slug"`
	Title   string `json:"title"`
	Picture string `json:"picture,omitempty"`
}

type ArtistGenres struct {
	genre.Tree
	Artists map[int64]GenreArtist `json:"artists"`
}

const noPicture = "''"

func thumbnailOf(k kind.Kind) string {
	pictures := k.Pictures()
	at := slices.IndexFunc(pictures, func(p kind.PictureField) bool { return p.Shape == kind.Square })
	if at < 0 && len(pictures) > 0 {
		at = 0
	}
	if at < 0 {
		return noPicture
	}
	return "coalesce(" + verdictOfItem(pictures[at].Key) + ", " + noPicture + ")"
}

func (s *Store) ArtistGenres(ctx context.Context) (*ArtistGenres, error) {
	return s.genres.get(struct{}{}, func() (*ArtistGenres, error) { return s.readArtistGenres(ctx) })
}

func (s *Store) readArtistGenres(ctx context.Context) (*ArtistGenres, error) {
	artistKind, _ := kind.Get(kind.Artist)
	thumbnail := thumbnailOf(artistKind)
	listed, err := s.publicIDs(ctx, kind.Artist, Listed)
	if err != nil {
		return nil, err
	}
	artists := []genre.Artist{}
	named := map[int64]GenreArtist{}
	err = forChunks(listed, func(chunk []int64) error {
		rows, err := s.db.QueryContext(ctx, `
			SELECT i.id, i.slug, coalesce(`+verdictOfItem(kind.FieldTitle)+`, i.slug), `+thumbnail+`, `+verdictOfItem(kind.FieldGenres)+`, `+measuredOfItem(kind.FieldPlays)+`
			FROM item i WHERE i.id IN (`+placeholders(len(chunk))+`)`, int64sAsArgs(chunk)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var a genre.Artist
			var name GenreArtist
			var genres sql.NullString
			if err := rows.Scan(&a.ItemID, &name.Slug, &name.Title, &name.Picture, &genres, &a.Plays); err != nil {
				return err
			}
			if genres.Valid {
				if err := json.Unmarshal([]byte(genres.String), &a.Genres); err != nil {
					return err
				}
			}
			artists = append(artists, a)
			named[a.ItemID] = name
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	tree := genre.Build(artists)
	shown := map[int64]GenreArtist{}
	for _, g := range tree.Genres {
		for _, id := range g.Top {
			shown[id] = named[id]
		}
		if g.Itself != nil {
			for _, id := range g.Itself.Top {
				shown[id] = named[id]
			}
		}
	}
	return &ArtistGenres{Tree: tree, Artists: shown}, nil
}
