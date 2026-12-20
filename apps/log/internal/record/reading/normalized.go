package reading

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

func withoutLatinAccents(s string) string {
	var kept []rune
	base := ' '
	for _, r := range norm.NFD.String(s) {
		if unicode.Is(unicode.Mn, r) && unicode.Is(unicode.Latin, base) {
			continue
		}
		if !unicode.Is(unicode.Mn, r) {
			base = r
		}
		kept = append(kept, r)
	}
	return norm.NFC.String(string(kept))
}

func Normalized(s string) string {
	withoutMarks := withoutLatinAccents(s)
	spelledOut := strings.ReplaceAll(strings.ToLower(withoutMarks), "&", " and ")
	words := strings.FieldsFunc(spelledOut, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	return strings.Join(words, " ")
}
