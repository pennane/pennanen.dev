package api

import (
	"net/http"
	"slices"

	"github.com/pennane/pennanen.dev/apps/log/internal/store"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/verdict"
)

func photoIsTheirPicture(kindName string) bool {
	k, known := kind.Get(kindName)
	return known && len(k.Pictures()) == 0
}

func (s *Server) authorsShownThroughTheirBooks(r *http.Request, k kind.Kind) (func(itemID int64) bool, error) {
	if k.Name != kind.Author {
		return func(int64) bool { return true }, nil
	}
	shown, err := s.Store.PublicOrder(r.Context(), k.Name, store.Everything)
	if err != nil {
		return nil, err
	}
	return func(itemID int64) bool { return slices.Contains(shown, itemID) }, nil
}

type bookAddresses map[int64]store.BookAddress

func (s *Server) bookAddressesOf(r *http.Request, views []store.ItemView) (bookAddresses, error) {
	books := []int64{}
	for _, v := range views {
		if v.Kind == kind.Book {
			books = append(books, v.ID)
		}
	}
	return s.Store.BookAddresses(r.Context(), books)
}

func (a bookAddresses) slugOf(v store.ItemView) string {
	if address, found := a[v.ID]; found {
		return address.Slug
	}
	return v.Slug
}

type viewsByID map[int64]store.ItemView

func (s *Server) viewsOf(r *http.Request, itemIDs []int64) (viewsByID, error) {
	views, err := s.Store.GetItems(r.Context(), itemIDs)
	if err != nil {
		return nil, err
	}
	byID := viewsByID{}
	for _, v := range views {
		byID[v.ID] = v
	}
	return byID, nil
}

func (b viewsByID) in(itemIDs []int64) []store.ItemView {
	views := make([]store.ItemView, 0, len(itemIDs))
	for _, id := range itemIDs {
		views = append(views, b[id])
	}
	return views
}

func (s *Server) publicBook(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	book, err := s.Store.PublicBookAt(r.Context(), slug)
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	versions, err := s.viewsOf(r, book.Versions)
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	ranks, err := s.publicRanks(r, kind.Book)
	if err != nil {
		respond(w, 0, nil, err)
		return
	}
	speaker := versions[book.Versions[0]]
	rank, ranked := ranks[speaker.ID]
	item := withRank(publicItem(speaker), rank, ranked)
	item.Slug = slug
	item.Prose = speaker.Entry.Prose
	item.Sleeve = publicSleeveOf(speaker.Sleeve)
	for _, v := range versions.in(book.Versions) {
		item.Versions = append(item.Versions, publicVersionOf(v, ranks))
	}
	if item.By, err = s.publicAuthorsOf(r, speaker.ID); err != nil {
		respond(w, 0, nil, err)
		return
	}
	if item.Contents, err = s.publicContentsOf(r, book.Contents); err != nil {
		respond(w, 0, nil, err)
		return
	}
	if item.AlsoIn, err = s.publicCollectionsOf(r, book.AlsoIn); err != nil {
		respond(w, 0, nil, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func publicVersionOf(v store.ItemView, ranks map[int64]PublicRank) PublicVersion {
	version := PublicVersion{
		Anchor: v.Slug,
		Fields: withoutPrivateFields(v.Kind, v.Verdicts.Values),
		Status: v.Entry.Status,
		Scores: v.Entry.EveryScore(),
		Blurb:  v.Entry.Blurb,
		Prose:  v.Entry.Prose,
		Takes:  publicTakes(v.Takes),
		Sleeve: publicSleeveOf(v.Sleeve),
	}
	if rank, ranked := ranks[v.ID]; ranked {
		version.Rank = &rank
	}
	return version
}

func (s *Server) publicAuthorsOf(r *http.Request, bookID int64) ([]PublicWhole, error) {
	isPublic, err := s.publicRule(r)
	if err != nil {
		return nil, err
	}
	names, err := s.publicNamesOfAuthors(r, isPublic, bookID)
	if err != nil {
		return nil, err
	}
	named := []PublicWhole{}
	for _, name := range names {
		named = append(named, PublicWhole{Kind: kind.Author, Title: name.Title, Slug: name.Slug})
	}
	return named, nil
}

func (s *Server) publicNamesOfAuthors(r *http.Request, isPublic publicRule, bookID int64) ([]PublicName, error) {
	authorIDs, err := s.Store.AuthorsOf(r.Context(), bookID)
	if err != nil {
		return nil, err
	}
	authors, err := s.viewsOf(r, authorIDs)
	if err != nil {
		return nil, err
	}
	names := []PublicName{}
	for _, author := range authors.in(authorIDs) {
		name := PublicName{Title: verdict.Title(author.Verdicts)}
		if isPublic(author) {
			name.Slug = author.Slug
		}
		names = append(names, name)
	}
	return names, nil
}

func (s *Server) publicContentsOf(r *http.Request, contents []store.Contained) ([]PublicContent, error) {
	named := []int64{}
	for _, contained := range contents {
		named = append(named, contained.Work, contained.Speaker)
	}
	views, err := s.viewsOf(r, named)
	if err != nil {
		return nil, err
	}
	addresses, err := s.Store.BookAddresses(r.Context(), named)
	if err != nil {
		return nil, err
	}
	public := []PublicContent{}
	for _, contained := range contents {
		speaker, speaks := views[contained.Speaker]
		if !speaks {
			public = append(public, PublicContent{Title: verdict.Title(views[contained.Work].Verdicts)})
			continue
		}
		public = append(public, PublicContent{Title: verdict.Title(speaker.Verdicts), Slug: addresses[speaker.ID].Slug})
	}
	return public, nil
}

func (s *Server) publicCollectionsOf(r *http.Request, collectionIDs []int64) ([]PublicWhole, error) {
	views, err := s.viewsOf(r, collectionIDs)
	if err != nil {
		return nil, err
	}
	addresses, err := s.Store.BookAddresses(r.Context(), collectionIDs)
	if err != nil {
		return nil, err
	}
	public := []PublicWhole{}
	for _, collection := range views.in(collectionIDs) {
		address := addresses[collection.ID]
		public = append(public, PublicWhole{Kind: kind.Book, Slug: address.Slug, Anchor: address.Anchor, Title: verdict.Title(collection.Verdicts)})
	}
	return public, nil
}
