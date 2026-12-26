// Package match holds the pure matching logic: normalizing, blocking, scoring.
package match

import (
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Normalize turns a raw value into its comparable form.
func Normalize(kind, countryCode, v string) string {
	switch kind {
	case "email":
		return strings.ToLower(strings.TrimSpace(v))
	case "phone":
		return phone(countryCode, v)
	default:
		return Fold(v)
	}
}

// Fold lowercases, strips accents (including Vietnamese đ) and reduces
// everything that is not a letter or digit to single spaces.
func Fold(v string) string {
	var b strings.Builder
	b.Grow(len(v))
	space := false
	for _, r := range norm.NFD.String(strings.ToLower(v)) {
		switch {
		case unicode.Is(unicode.Mn, r):
			continue
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			if r == 'đ' {
				r = 'd'
			}
			b.WriteRune(r)
		default:
			space = true
		}
	}
	return b.String()
}

// phone reduces a number to country code plus digits, so that
// "090 123 4567", "+84 90 123 4567" and "0084901234567" are equal.
func phone(countryCode, v string) string {
	v = strings.TrimSpace(v)
	international := strings.HasPrefix(v, "+")
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, v)
	switch {
	case international || digits == "":
		return digits
	case strings.HasPrefix(digits, "00"):
		return digits[2:]
	case strings.HasPrefix(digits, "0"):
		return countryCode + digits[1:]
	default:
		return digits
	}
}

// blockKey groups values worth comparing. Names ignore word order.
func blockKey(kind, normalized string) string {
	if kind != "name" {
		return normalized
	}
	words := strings.Fields(normalized)
	slices.Sort(words)
	return strings.Join(words, " ")
}
