package kind

import (
	"github.com/pennane/pennanen.dev/apps/log/internal/record"
)

const (
	Book   = "book"
	Work   = "work"
	Author = "author"

	Reading = "reading"
	Read    = "read"

	FieldEnglishTitle  = "english_title"
	FieldOriginalTitle = "original_title"
	FieldFirstYear     = "first_published"
)

var storyGraphTake = Take{
	Source:        record.SourceStoryGraphTake,
	PrivateFields: []string{"shelf_since", "date_added"},
	Fields: []Field{
		{Name: "rating", Type: Number},
		{Name: "last_read", Type: PartialDate},
	},
}

func inheritedFromTheWork(name string, fieldType FieldType) Field {
	return Field{Name: name, Type: fieldType, SourcesBestFirstAfterAP: []string{}, InheritedThrough: LinkVersionOf}
}

func init() {
	register(Kind{
		Name:            Book,
		DefaultTitle:    "books",
		Statuses:        []string{Untriaged, Want, Reading, Read, Dropped},
		StatusesToScore: []string{Reading, Read, Dropped},
		StatusesShown:   []string{Reading, Read, Dropped},
		DefaultAxes:     []string{Prestige, Quality},
		RankedAxis:      Prestige,
		Wanting:         WantedIsAReadingList,
		Fields: []Field{
			{Name: FieldTitle, Type: Text, SourcesBestFirstAfterAP: []string{record.SourceBookEdition, record.SourceStoryGraph}},
			inheritedFromTheWork(FieldEnglishTitle, Text),
			inheritedFromTheWork(FieldOriginalTitle, Text),
			inheritedFromTheWork(FieldFirstYear, PartialDate),
			{Name: "authors", Type: StringList, SourcesBestFirstAfterAP: []string{record.SourceBookCredits}},
			{Name: "translators", Type: StringList, SourcesBestFirstAfterAP: []string{record.SourceBookEdition}},
			{Name: "format", Type: Text, SourcesBestFirstAfterAP: []string{record.SourceBookEdition, record.SourceStoryGraph}},
			{Name: "language", Type: Text, SourcesBestFirstAfterAP: []string{record.SourceBookEdition}},
			{Name: "publisher", Type: Text, SourcesBestFirstAfterAP: []string{record.SourceBookEdition}},
			{Name: "published", Type: PartialDate, SourcesBestFirstAfterAP: []string{record.SourceBookEdition}},
			{Name: "pages", Type: Int, SourcesBestFirstAfterAP: []string{record.SourceBookEdition}},
			{Name: "isbn", Type: Text, SourcesBestFirstAfterAP: []string{record.SourceBookEdition}},
		},
		Takes: []Take{storyGraphTake},
	})
	register(Kind{
		Name:            Work,
		DefaultTitle:    "works",
		Statuses:        []string{},
		StatusesToScore: []string{},
		StatusesShown:   []string{},
		DefaultAxes:     []string{},
		IdentitySource:  record.SourceWikidata,
		Listing:         NeverListed,
		Fields: []Field{
			{Name: FieldTitle, Type: Text, SourcesBestFirstAfterAP: []string{record.SourceBookWork}},
			{Name: FieldEnglishTitle, Type: Text, SourcesBestFirstAfterAP: []string{record.SourceWikidata}},
			{Name: FieldOriginalTitle, Type: Text, SourcesBestFirstAfterAP: []string{record.SourceWikidata, record.SourceFinnaTitle}},
			{Name: FieldFirstYear, Type: PartialDate, SourcesBestFirstAfterAP: []string{record.SourceWikidata, record.SourceOpenLibrary}},
		},
	})
	register(Kind{
		Name:            Author,
		DefaultTitle:    "authors",
		Statuses:        []string{Untriaged, Want, Reading, Read},
		StatusesToScore: []string{Reading, Read},
		StatusesShown:   []string{Reading, Read},
		DefaultAxes:     []string{Prestige, Quality},
		RankedAxis:      Prestige,
		IdentitySource:  record.SourceWikidataAuthor,
		Fields: []Field{
			{Name: FieldTitle, Type: Text, SourcesBestFirstAfterAP: []string{record.SourceWikidataAuthor, record.SourceAuthorName}},
			{Name: "born", Type: PartialDate, SourcesBestFirstAfterAP: []string{record.SourceWikidataAuthor}},
			{Name: "died", Type: PartialDate, SourcesBestFirstAfterAP: []string{record.SourceWikidataAuthor}},
			{Name: "country", Type: Text, SourcesBestFirstAfterAP: []string{record.SourceWikidataAuthor}},
		},
	})
}
