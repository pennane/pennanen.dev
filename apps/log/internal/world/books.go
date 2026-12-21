package world

import (
	"github.com/pennane/pennanen.dev/apps/log/internal/record"
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"github.com/pennane/pennanen.dev/apps/log/internal/world/kind"
)

func deriveBookCredits(id record.Identity, credits map[string]any) Derivation {
	derived := aboutTheIdentityIn(id)
	for _, book := range derived.About {
		derived.Links = authorLinks(book, credits)
	}
	return derived
}

func authorLinks(book record.Identity, credits map[string]any) []AssertedLink {
	links := []AssertedLink{}
	linked := map[string]struct{}{}
	credit := func(linkType, writtenName string) {
		name := reading.Normalized(writtenName)
		if _, already := linked[name]; already || name == "" {
			return
		}
		linked[name] = struct{}{}
		links = append(links, AssertedLink{From: book, Type: linkType, To: record.Identity{Source: record.SourceAuthorName, ExternalID: name}})
	}
	credit(kind.LinkBy, stringOf(credits["main"]))
	for _, name := range stringsOf(credits["with"]) {
		credit(kind.LinkWith, name)
	}
	return links
}

func deriveBookVersion(id record.Identity, version map[string]any) Derivation {
	derived := aboutTheIdentityIn(id)
	for _, book := range derived.About {
		linkTo := func(linkType string, identities ...string) {
			for _, to := range parseAll(identities...) {
				derived.Links = append(derived.Links, AssertedLink{From: book, Type: linkType, To: to})
			}
		}
		linkTo(kind.LinkVersionOf, stringOf(version["work"]))
		linkTo(kind.LinkContains, stringsOf(version["contains"])...)
		linkTo(kind.LinkReadIn, stringOf(version["read_in"]))
	}
	return derived
}
