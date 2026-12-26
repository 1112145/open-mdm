package match

import "github.com/1112145/open-mdm/internal/model"

type Decision int

const (
	NoMatch Decision = iota
	Review
	Auto
)

// Prepared is a record normalized once, ready to compare many times.
type Prepared map[string]string

func Prepare(m *model.Model, attrs map[string]string) Prepared {
	p := make(Prepared, len(attrs))
	for _, a := range m.Attributes {
		if n := Normalize(a.Normalizer, m.CountryCode, attrs[a.Name]); n != "" {
			p[a.Name] = n
		}
	}
	return p
}

// Keys returns the blocking keys. Only records sharing a key are compared.
func Keys(m *model.Model, p Prepared) []string {
	keys := make([]string, 0, len(m.Matching.Blocking))
	for _, name := range m.Matching.Blocking {
		if v, ok := p[name]; ok {
			a, _ := m.Attribute(name)
			keys = append(keys, name+":"+blockKey(a.Normalizer, v))
		}
	}
	return keys
}

// Score compares two records over the attributes both have.
func Score(m *model.Model, a, b Prepared) (float64, Decision) {
	var sum, weight float64
	for _, r := range m.Matching.Rules {
		x, okX := a[r.Attribute]
		y, okY := b[r.Attribute]
		if !okX || !okY {
			continue
		}
		weight += r.Weight
		if r.Comparator == "exact" {
			if x == y {
				sum += r.Weight
			}
		} else {
			sum += r.Weight * JaroWinkler(x, y)
		}
	}
	if weight == 0 {
		return 0, NoMatch
	}
	// Weights such as 0.4+0.35 are not exact in binary.
	const eps = 1e-9
	score, mm := sum/weight, m.Matching
	switch {
	case score+eps >= mm.AutoThreshold && weight+eps >= mm.AutoMinWeight:
		return score, Auto
	case score+eps >= mm.ReviewThreshold && weight+eps >= mm.ReviewMinWeight:
		return score, Review
	}
	return score, NoMatch
}

// JaroWinkler returns the similarity of two strings, from 0 to 1.
func JaroWinkler(s, t string) float64 {
	if s == t {
		return 1
	}
	a, b := []rune(s), []rune(t)
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	window := max(max(len(a), len(b))/2-1, 0)
	usedA, usedB := make([]bool, len(a)), make([]bool, len(b))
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
