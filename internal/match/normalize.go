// Package match holds the pure matching logic: normalizing, blocking, scoring.
package match

import (
	"hash/fnv"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/1112145/open-mdm/internal/model"
)

// Normalize turns a value into its comparable form.
func Normalize(a *model.Attribute, countryCode, v string) string {
	switch a.Normalizer {
	case "email":
		return strings.ToLower(strings.TrimSpace(v))
	case "phone":
		return phone(countryCode, v)
	case "code":
		return strings.ReplaceAll(Fold(v), " ", "")
	default:
		return dropWords(Fold(v), a.IgnoreWords)
	}
}

// Fold lowercases, strips accents (including Vietnamese đ) and reduces
// everything that is not a letter or digit to single spaces.
func Fold(v string) string {
	var b strings.Builder
	b.Grow(len(v))
	space := false
	put := func(r rune) {
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteRune(r)
	}
	v = strings.ToLower(v)
	if !isASCII(v) {
		v = norm.NFD.String(v)
	}
	for _, r := range v {
		switch {
		case r == 'đ':
			put('d')
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			put(r)
		case unicode.Is(unicode.Mn, r):
		default:
			space = true
		}
	}
	return b.String()
}

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// dropWords removes phrases, unless nothing would remain.
func dropWords(folded string, phrases []string) string {
	if len(phrases) == 0 {
		return folded
	}
	out := " " + folded + " "
	for _, p := range phrases {
		out = strings.ReplaceAll(out, " "+Fold(p)+" ", " ")
	}
	if out = strings.Join(strings.Fields(out), " "); out == "" {
		return folded
	}
	return out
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

// Prepared is a record normalized once, ready to compare many times.
type Prepared map[string]string

func Prepare(m *model.Model, clean map[string]string) Prepared {
	p := make(Prepared, len(clean))
	for i := range m.Attributes {
		a := &m.Attributes[i]
		if v, ok := clean[a.Name]; ok {
			if n := Normalize(a, m.CountryCode, v); n != "" {
				p[a.Name] = n
			}
		}
	}
	return p
}

// Key hashes one attribute value for exact lookup and blocking.
func Key(m *model.Model, attribute, normalized string) int64 {
	if a, ok := m.Attribute(attribute); ok && a.Normalizer == "name" {
		// Names ignore word order.
		words := strings.Fields(normalized)
		slices.Sort(words)
		normalized = strings.Join(words, " ")
	}
	return hash(m.Name, attribute, normalized) &^ 1
}

// MaxBlock is how many records may share a key before it stops being evidence.
// It keeps placeholders such as "none@example.com" from joining strangers, and
// common values from stalling a load. Partial keys, which carry less evidence,
// are marked by their lowest bit and get a lower limit.
func MaxBlock(key int64) int {
	if key&1 == 1 {
		return 20
	}
	return 100
}

// Hash gives a lock or key number for a list of parts.
func hash(parts ...string) int64 {
	h := fnv.New64a()
	for _, p := range parts {
		_, _ = h.Write([]byte(p))
		_, _ = h.Write([]byte{0})
	}
	return int64(h.Sum64()) //nolint:gosec // any 64 bits will do
}

// IdentityKey names a source record for locking.
func IdentityKey(m *model.Model, source, sourceID string) int64 {
	return hash(m.Name, "\x01identity", source, sourceID)
}

// Keys returns the blocking keys, sorted and unique. Only records that share a
// key are compared.
func Keys(m *model.Model, p Prepared) []int64 {
	g := &m.Matching
	keys := make([]int64, 0, len(g.Blocking)+4)
	for _, name := range g.Blocking {
		if v, ok := p[name]; ok {
			keys = append(keys, Key(m, name, v))
		}
	}
	if t := g.TypoBlocking; t != nil && p[t.Name] != "" {
		initials := initialsOf(p[t.Name])
		for _, name := range t.With {
			v, _, _ := strings.Cut(p[name], "@")
			r := []rune(v)
			// One typo leaves at least one end of the value intact.
			if n := len(r) / 2; n >= 3 {
				keys = append(keys, hash(m.Name, name, "\x01start", initials, string(r[:n]))|1,
					hash(m.Name, name, "\x01end", initials, string(r[len(r)-n:]))|1)
			}
		}
	}
	slices.Sort(keys)
	return slices.Compact(keys)
}

func initialsOf(name string) string {
	words := strings.Fields(name)
	out := make([]rune, 0, len(words))
	for _, w := range words {
		r, _ := utf8.DecodeRuneInString(w)
		out = append(out, r)
	}
	slices.Sort(out)
	return string(out)
}
