package match

import (
	"math"

	"github.com/1112145/open-mdm/internal/model"
)

type Decision int

const (
	NoMatch Decision = iota
	Review
	Auto
)

func (d Decision) String() string { return [...]string{"none", "review", "auto"}[d] }

// Part explains one attribute's share of a score.
type Part struct {
	Attribute  string  `json:"attribute"`
	Similarity float64 `json:"similarity"`
	// Effect is the share of the score for the weighted method. For the
	// statistical method it is in bits: each bit doubles or halves the odds.
	Effect float64 `json:"effect"`
}

// Score compares two records over the attributes both have.
func Score(m *model.Model, a, b Prepared) (float64, Decision) {
	return score(m, a, b, nil)
}

// Explain is Score with the reasons.
func Explain(m *model.Model, a, b Prepared) (float64, Decision, []Part) {
	parts := []Part{}
	s, d := score(m, a, b, &parts)
	return s, d, parts
}

func score(m *model.Model, a, b Prepared, parts *[]Part) (float64, Decision) {
	if m.Matching.Method == "statistical" {
		return statistical(m, a, b, parts)
	}
	var sum, weight float64
	for _, r := range m.Matching.Rules {
		x, okX := a[r.Attribute]
		y, okY := b[r.Attribute]
		if !okX || !okY {
			continue
		}
		weight += r.Weight
		s := similarity(r.Comparator, x, y)
		sum += r.Weight * s
		if parts != nil {
			*parts = append(*parts, Part{r.Attribute, s, r.Weight * s})
		}
	}
	if weight == 0 {
		return 0, NoMatch
	}
	if parts != nil {
		for i := range *parts {
			(*parts)[i].Effect /= weight
		}
	}
	return sum / weight, decide(&m.Matching, sum/weight, weight)
}

func decide(g *model.Matching, score, weight float64) Decision {
	const eps = 1e-9 // weights such as 0.4+0.35 are not exact in binary
	switch {
	case score+eps >= g.AutoThreshold && weight+eps >= g.AutoMinWeight:
		return Auto
	case score+eps >= g.ReviewThreshold && weight+eps >= g.ReviewMinWeight:
		return Review
	}
	return NoMatch
}

func similarity(comparator, x, y string) float64 {
	if x == y {
		return 1
	}
	switch comparator {
	case "jaro_winkler":
		return JaroWinkler(x, y)
	case "typo":
		if len(x) >= 6 && len(y) >= 6 && oneEdit(x, y) {
			return 0.8
		}
	}
	return 0
}

// outcome sorts a comparison into exact (0), close (1) or different (2).
func outcome(comparator, x, y string) int {
	s := similarity(comparator, x, y)
	switch {
	case s == 1:
		return 0
	case comparator == "jaro_winkler" && s >= 0.9, comparator == "typo" && s > 0:
		return 1
	}
	return 2
}

func comparatorOf(m *model.Model, attribute string) string {
	for _, r := range m.Matching.Rules {
		if r.Attribute == attribute {
			return r.Comparator
		}
	}
	return "exact"
}

func statistical(m *model.Model, a, b Prepared, parts *[]Part) (float64, Decision) {
	st := m.Matching.Statistical
	bits := math.Log2(st.Prior / (1 - st.Prior))
	compared := 0
	for _, r := range m.Matching.Rules {
		l, ok := st.Attributes[r.Attribute]
		x, okX := a[r.Attribute]
		y, okY := b[r.Attribute]
		if !ok || !okX || !okY {
			continue
		}
		compared++
		o := outcome(r.Comparator, x, y)
		u := l.U[o]
		if o == 0 {
			// Two different things share a common value more easily.
			if f, common := l.Common[x]; common {
				u = max(f, 1e-9)
			}
		}
		effect := math.Log2(l.M[o] / u)
		bits += effect
		if parts != nil {
			*parts = append(*parts, Part{r.Attribute, similarity(r.Comparator, x, y), effect})
		}
	}
	p := 1 / (1 + math.Exp2(-bits))
	switch {
	case compared < 2: // one shared attribute is never enough
		return p, NoMatch
	case p >= st.Auto:
		return p, Auto
	case p >= st.Review:
		return p, Review
	}
	return p, NoMatch
}

// oneEdit reports whether one inserted, dropped, changed or swapped character
// turns x into y.
func oneEdit(x, y string) bool {
	a, b := []rune(x), []rune(y)
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(b)-len(a) > 1 {
		return false
	}
	i := 0
	for i < len(a) && a[i] == b[i] {
		i++
	}
	if len(a) < len(b) {
		return string(a[i:]) == string(b[i+1:])
	}
	if i == len(a) {
		return true
	}
	if string(a[i+1:]) == string(b[i+1:]) {
		return true
	}
	return i+1 < len(a) && a[i] == b[i+1] && a[i+1] == b[i] && string(a[i+2:]) == string(b[i+2:])
}

// JaroWinkler returns the similarity of two strings, from 0 to 1.
func JaroWinkler(s, t string) float64 {
	if s == t {
		return 1
	}
	if isASCII(s) && isASCII(t) {
		return jaroWinkler([]byte(s), []byte(t))
	}
	return jaroWinkler([]rune(s), []rune(t))
}

func jaroWinkler[T byte | rune](a, b []T) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	window := max(max(len(a), len(b))/2-1, 0)
	var bufA, bufB [64]bool
	usedA, usedB := bufA[:], bufB[:]
	if len(a) > 64 || len(b) > 64 {
		usedA, usedB = make([]bool, len(a)), make([]bool, len(b))
	}
	matches := 0
	for i := range a {
		for j := max(i-window, 0); j < min(i+window+1, len(b)); j++ {
			if !usedB[j] && a[i] == b[j] {
				usedA[i], usedB[j] = true, true
				matches++
				break
			}
		}
	}
	if matches == 0 {
		return 0
	}
	swaps, k := 0, 0
	for i := range a {
		if !usedA[i] {
			continue
		}
		for !usedB[k] {
			k++
		}
		if a[i] != b[k] {
			swaps++
		}
		k++
	}
	n := float64(matches)
	jaro := (n/float64(len(a)) + n/float64(len(b)) + (n-float64(swaps)/2)/n) / 3
	prefix := 0
	for prefix < min(4, len(a), len(b)) && a[prefix] == b[prefix] {
		prefix++
	}
	return jaro + float64(prefix)*0.1*(1-jaro)
}
