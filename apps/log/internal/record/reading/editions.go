package reading

import (
	"regexp"
	"strings"
)

var (
	trailingMark        = regexp.MustCompile(`^(.*\S)(?:\s*\(([^()]*)\)|\s*\[([^\[\]]*)\]| - ([^()\[\]]+))$`)
	editionWords        = regexp.MustCompile(`(?i)\b(?:remaster|master\b|deluxe|edition|expanded|anniversary|bonus|version)`)
	anotherReleaseWords = regexp.MustCompile(`(?i)\b(?:remix|live\b|soundtrack|broadway|international|acoustic|instrumental|demo\b|taylor|orchestral|a cappella|karaoke|session|commentary|cast\b)`)
)

func ReleaseTitle(title string) string {
	release := strings.TrimSpace(title)
	for {
		parts := trailingMark.FindStringSubmatch(release)
		if parts == nil || !marksAnEdition(parts[2]+parts[3]+parts[4]) {
			return release
		}
		release = parts[1]
	}
}

func marksAnEdition(mark string) bool {
	return editionWords.MatchString(mark) && !anotherReleaseWords.MatchString(mark)
}
