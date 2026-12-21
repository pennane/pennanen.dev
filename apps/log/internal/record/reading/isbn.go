package reading

import (
	"regexp"
	"strings"
)

var isbnShape = regexp.MustCompile(`^[0-9-]+[0-9Xx]$`)

func ISBNDigits(listed string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(listed), " ")
	if !isbnShape.MatchString(first) {
		return ""
	}
	return strings.ReplaceAll(strings.ToUpper(first), "-", "")
}

func ValidISBN(digits string) bool {
	switch len(digits) {
	case 10:
		return validISBN10(digits)
	case 13:
		return validISBN13(digits)
	}
	return false
}

func ISBN13(text string) string {
	digits := ISBNDigits(text)
	switch {
	case !ValidISBN(digits):
		return ""
	case len(digits) == 13:
		return digits
	}
	return withCheckDigit("978" + digits[:9])
}

func validISBN10(isbn string) bool {
	sum := 0
	for i, digit := range isbn {
		value := int(digit - '0')
		if digit == 'X' && i == 9 {
			value = 10
		} else if digit < '0' || digit > '9' {
			return false
		}
		sum += value * (10 - i)
	}
	return sum%11 == 0
}

func validISBN13(isbn string) bool {
	return isbnSum(isbn) >= 0 && isbnSum(isbn)%10 == 0
}

func withCheckDigit(twelve string) string {
	return twelve + string(rune('0'+(10-isbnSum(twelve)%10)%10))
}

func isbnSum(digits string) int {
	sum := 0
	for i, digit := range digits {
		if digit < '0' || digit > '9' {
			return -1
		}
		weight := 1
		if i%2 == 1 {
			weight = 3
		}
		sum += int(digit-'0') * weight
	}
	return sum
}
