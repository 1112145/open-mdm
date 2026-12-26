package match

import (
	"math"

	"github.com/1112145/open-mdm/internal/model"
)

// Pair is two prepared records found through a shared value of Through.
type Pair struct {
	Through string
	A, B    Prepared
}

// Sample is what training needs to know about a domain.
type Sample struct {
	Records int        // records in the domain
	Values  []Prepared // a random sample of records
	Random  []Pair     // pairs drawn at random, nearly all of them different
	// Shared holds pairs that agree on a blocking attribute, and Partners how
	// many such pairs a record has on average.
	Shared   []Pair
	Partners map[string]float64
}

const (
	commonShare = 0.0005 // a value held by more records than this is common
	maxCommon   = 1000
)

// Train estimates a Fellegi-Sunter model without labelled data. Pairs that
// share one attribute tell how often the other attributes agree for the same
// thing; random pairs tell how often they agree by chance.
func Train(m *model.Model, s *Sample) *model.Statistical {
	st := &model.Statistical{Attributes: map[string]model.Level{}, Auto: 0.999, Review: 0.5}
	compared := make([]string, 0, len(m.Matching.Rules))
	for _, r := range m.Matching.Rules {
		compared = append(compared, r.Attribute)
	}

	// Chance agreement first.
	floor := 1 / (2 * float64(max(s.Records, 2)))
	u := map[string][3]float64{}
	common := map[string]map[string]float64{}
	for _, a := range compared {
		counts, n := map[string]int{}, 0
		for _, v := range s.Values {
			if x, ok := v[a]; ok {
				counts[x]++
				n++
			}
		}
		same := 0.0
		common[a] = map[string]float64{}
		if n > 1 {
			for v, c := range counts {
				share := float64(c) / float64(n)
				if c >= 5 && share > commonShare && len(common[a]) < maxCommon {
					common[a][v] = share
				} else {
					same += float64(c) * float64(c-1) / (float64(n) * float64(n-1))
				}
			}
		}
		close, seen := 0.5, 1.0
		for _, p := range s.Random {
			x, okX := p.A[a]
			y, okY := p.B[a]
			if okX && okY {
				seen++
				if outcome(comparatorOf(m, a), x, y) == 1 {
					close++
				}
			}
		}
		exact := clamp(max(same, floor))
		u[a] = [3]float64{exact, clamp(close / seen), clamp(1 - exact - close/seen)}
	}

	// Agreement within true pairs, learned from each blocking attribute in turn
	// about all the others.
	total := map[string][3]float64{}
	weight := map[string]float64{}
	matches := map[string]float64{}
	for _, through := range m.Matching.Blocking {
		var pairs []Pair
		for _, p := range s.Shared {
			if p.Through == through {
				pairs = append(pairs, p)
			}
		}
		if len(pairs) < 20 {
			continue
		}
		prior, levels := expectationMaximization(m, compared, through, pairs, u)
		matches[through] = prior * s.Partners[through]
		for a, l := range levels {
			w := prior * float64(len(pairs))
			t := total[a]
			for i := range 3 {
				t[i] += w * l[i]
			}
			total[a], weight[a] = t, weight[a]+w
		}
	}
	perRecord := 0.0
	for _, a := range compared {
		l := model.Level{M: [3]float64{0.85, 0.1, 0.05}, U: u[a], Common: common[a]}
		if weight[a] >= 10 {
			for i := range 3 {
				l.M[i] = clamp(total[a][i] / weight[a])
			}
		}
		st.Attributes[a] = l
		if n, ok := matches[a]; ok {
			// Only pairs that agree on a were seen; scale up to all of them.
			perRecord = max(perRecord, n/l.M[0])
		}
	}
	st.Prior = min(max(perRecord/float64(max(s.Records-1, 1)), 1e-9), 0.5)
	return st
}

func expectationMaximization(m *model.Model, compared []string, through string, pairs []Pair, u map[string][3]float64) (float64, map[string][3]float64) {
	type row struct{ outcomes []int } // -1 where a value is missing
	rows := make([]row, len(pairs))
	var attrs []string
	for _, a := range compared {
		if a != through {
			attrs = append(attrs, a)
		}
	}
	for i, p := range pairs {
		rows[i].outcomes = make([]int, len(attrs))
		for j, a := range attrs {
			rows[i].outcomes[j] = -1
			x, okX := p.A[a]
			y, okY := p.B[a]
			if okX && okY {
				rows[i].outcomes[j] = outcome(comparatorOf(m, a), x, y)
			}
		}
	}
	prior := 0.5
	ms := make([][3]float64, len(attrs))
	for j := range ms {
		ms[j] = [3]float64{0.85, 0.1, 0.05}
	}
	for range 50 {
		sum := 0.0
		counts := make([][3]float64, len(attrs))
		for _, r := range rows {
			yes, no := prior, 1-prior
			for j, o := range r.outcomes {
				if o >= 0 {
					yes *= ms[j][o]
					no *= u[attrs[j]][o]
				}
			}
			p := yes / (yes + no)
			sum += p
			for j, o := range r.outcomes {
				if o >= 0 {
					counts[j][o] += p
				}
			}
		}
		prior = clamp(sum / float64(len(rows)))
		for j := range ms {
			n := counts[j][0] + counts[j][1] + counts[j][2] + 3
			for i := range 3 {
				ms[j][i] = clamp((counts[j][i] + 1) / n)
			}
		}
	}
	out := map[string][3]float64{}
	for j, a := range attrs {
		out[a] = ms[j]
	}
	return prior, out
}

func clamp(p float64) float64 { return math.Min(math.Max(p, 1e-9), 1-1e-9) }
