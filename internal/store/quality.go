package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-mdm/internal/match"
	"github.com/1112145/open-mdm/internal/model"
)

// Quality says how well a set of match rules agrees with people. Shares count
// each sampled pair by how many real pairs it stands for. Pairs that share no
// key are never compared, so recall covers compared pairs only.
type Quality struct {
	Labelled      int     `json:"labelled"`
	Same          int     `json:"same"`
	AutoPrecision float64 `json:"auto_precision"` // of merged pairs, how many are right
	AutoRecall    float64 `json:"auto_recall"`    // of true pairs, how many merge by themselves
	Found         float64 `json:"found"`          // of true pairs, how many merge or go to review
	ReviewShare   float64 `json:"review_share"`   // of all pairs, how many go to review
}

type labelled struct {
	a, b    match.Prepared
	weight  float64
	same    bool
	sampled bool // drawn for measuring, not a decided review
}

func measure(m *model.Model, pairs []labelled) Quality {
	var q Quality
	var all, same, auto, autoSame, found, review float64
	for _, p := range pairs {
		_, d := match.Score(m, p.a, p.b)
		q.Labelled++
		all += p.weight
		if p.same {
			q.Same++
			same += p.weight
			if d != match.NoMatch {
				found += p.weight
			}
		}
		switch d {
		case match.Auto:
			auto += p.weight
			if p.same {
				autoSame += p.weight
			}
		case match.Review:
			review += p.weight
		}
	}
	share := func(x, of float64) float64 {
		if of == 0 {
			return 0
		}
		return x / of
	}
	q.AutoPrecision, q.AutoRecall, q.Found, q.ReviewShare = share(autoSame, auto), share(autoSame, same), share(found, same), share(review, all)
	return q
}

type sourceRow struct {
	ID         int64
	Source     string
	Attributes map[string]string
	Keys       []int64
}

func (s *Store) randomSources(ctx context.Context, entityType string, n int) ([]sourceRow, int, error) {
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM source_records WHERE entity_type = $1`, entityType).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, `SELECT id, source, attributes, keys FROM source_records
		WHERE entity_type = $1 AND random() < $2 ORDER BY random() LIMIT $3`, entityType, min(1, 1.5*float64(n)/float64(max(total, 1))+0.001), n)
	if err != nil {
		return nil, 0, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[sourceRow])
	return out, total, err
}

// partners returns the stored records that share a key with each given one.
func (s *Store) partners(ctx context.Context, from []sourceRow) (map[int64]sourceRow, map[int64][]int64, error) {
	var keys []int64
	for _, r := range from {
		keys = append(keys, r.Keys...)
	}
	slices.Sort(keys)
	keys = slices.Compact(keys)
	rows, err := s.pool.Query(ctx, `SELECT k, m.id FROM unnest($1::bigint[]) k CROSS JOIN LATERAL (
		SELECT source_record_id AS id FROM match_keys WHERE key = k LIMIT $2) m`, keys, match.MaxBlock(0)+1)
	if err != nil {
		return nil, nil, err
	}
	blocks := map[int64][]int64{}
	var k, id int64
	if _, err := pgx.ForEachRow(rows, []any{&k, &id}, func() error { blocks[k] = append(blocks[k], id); return nil }); err != nil {
		return nil, nil, err
	}
	var ids []int64
	for k, b := range blocks {
		if len(b) > match.MaxBlock(k) {
			delete(blocks, k)
			continue
		}
		ids = append(ids, b...)
	}
	slices.Sort(ids)
	if rows, err = s.pool.Query(ctx, `SELECT id, source, attributes, keys FROM source_records WHERE id = ANY($1)`, slices.Compact(ids)); err != nil {
		return nil, nil, err
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[sourceRow])
	if err != nil {
		return nil, nil, err
	}
	byID := make(map[int64]sourceRow, len(found))
	for _, r := range found {
		byID[r.ID] = r
	}
	out := make(map[int64][]int64, len(from))
	for _, r := range from {
		for _, k := range r.Keys {
			for _, id := range blocks[k] {
				if _, ok := byID[id]; ok && id != r.ID {
					out[r.ID] = append(out[r.ID], id)
				}
			}
		}
		slices.Sort(out[r.ID])
		out[r.ID] = slices.Compact(out[r.ID])
	}
	return byID, out, nil
}

func prepareWith(m *model.Model, codes *codeTable, r sourceRow) match.Prepared {
	clean, _ := m.Clean(r.Source, r.Attributes, codes)
	return match.Prepare(m, clean)
}

// DrawSample picks pairs for labelling: some that merge, some that go to
// review and some that do neither. Labels given earlier are kept.
func (s *Store) DrawSample(ctx context.Context, entityType string, perKind int, actor string) (int, error) {
	m, err := s.Model(ctx, entityType)
	if err != nil {
		return 0, err
	}
	codes, err := loadCodes(ctx, s.pool, m)
	if err != nil {
		return 0, err
	}
	from, _, err := s.randomSources(ctx, entityType, 5000)
	if err != nil {
		return 0, err
	}
	byID, partners, err := s.partners(ctx, from)
	if err != nil {
		return 0, err
	}
	kinds := map[match.Decision][][2]int64{}
	seen := map[[2]int64]bool{}
	for _, r := range from {
		a := prepareWith(m, codes, r)
		for _, id := range partners[r.ID] {
			p := [2]int64{min(r.ID, id), max(r.ID, id)}
			if seen[p] {
				continue
			}
			seen[p] = true
			_, d := match.Score(m, a, prepareWith(m, codes, byID[id]))
			kinds[d] = append(kinds[d], p)
		}
	}
	var a, b []int64
	var weights []float64
	for _, pairs := range kinds {
		n := min(perKind, len(pairs))
		rand.Shuffle(len(pairs), func(i, j int) { pairs[i], pairs[j] = pairs[j], pairs[i] })
		for _, p := range pairs[:n] {
			a, b, weights = append(a, p[0]), append(b, p[1]), append(weights, float64(len(pairs))/float64(n))
		}
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM quality_pairs WHERE entity_type = $1 AND same IS NULL`, entityType); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO quality_pairs (entity_type, a_id, b_id, weight)
			SELECT $1, u.a, u.b, u.w FROM unnest($2::bigint[], $3::bigint[], $4::float8[]) u(a, b, w)
			JOIN source_records x ON x.id = u.a JOIN source_records y ON y.id = u.b
			ORDER BY random() ON CONFLICT (a_id, b_id) DO NOTHING`, entityType, a, b, weights); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "draw quality sample", entityType, "", map[string]any{"pairs": len(a)})
	})
	return len(a), err
}

// UnlabelledPairs returns sampled pairs that wait for a label. The score is
// left out on purpose, so that it cannot sway the person.
func (s *Store) UnlabelledPairs(ctx context.Context, entityType string, limit int) ([]ReviewItem, int, error) {
	var left int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM quality_pairs WHERE entity_type = $1 AND same IS NULL`, entityType).Scan(&left); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, `SELECT q.id,
			a.id, a.source, a.source_id, a.attributes, a.issues, a.source_updated_at,
			b.id, b.source, b.source_id, b.attributes, b.issues, b.source_updated_at
		FROM quality_pairs q JOIN source_records a ON a.id = q.a_id JOIN source_records b ON b.id = q.b_id
		WHERE q.entity_type = $1 AND q.same IS NULL ORDER BY q.id LIMIT $2`, entityType, limit)
	if err != nil {
		return nil, 0, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ReviewItem, error) {
		i := ReviewItem{Parts: []match.Part{}}
		err := row.Scan(&i.ID,
			&i.A.ID, &i.A.Source, &i.A.SourceID, &i.A.Attributes, &i.A.Issues, &i.A.UpdatedAt,
			&i.B.ID, &i.B.Source, &i.B.SourceID, &i.B.Attributes, &i.B.Issues, &i.B.UpdatedAt)
		return i, err
	})
	return items, left, err
}

func (s *Store) LabelPair(ctx context.Context, id int64, same bool, actor string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE quality_pairs SET same = $2, actor = $3, labelled_at = now() WHERE id = $1`, id, same, actor)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// labels returns sampled pairs with their label and, for learning, the reviews
// people decided.
func (s *Store) labels(ctx context.Context, m *model.Model, withReviews bool) ([]labelled, error) {
	codes, err := loadCodes(ctx, s.pool, m)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT q.weight, q.same, true, a.source, a.attributes, b.source, b.attributes
		FROM quality_pairs q JOIN source_records a ON a.id = q.a_id JOIN source_records b ON b.id = q.b_id
		WHERE q.entity_type = $1 AND q.same IS NOT NULL
		UNION ALL
		SELECT 1, r.status = 'merged', false, a.source, a.attributes, b.source, b.attributes
		FROM match_reviews r JOIN source_records a ON a.id = r.a_id JOIN source_records b ON b.id = r.b_id
		WHERE $2 AND r.entity_type = $1 AND r.status <> 'pending'
			AND NOT EXISTS (SELECT 1 FROM quality_pairs q WHERE q.a_id = r.a_id AND q.b_id = r.b_id AND q.same IS NOT NULL)`,
		m.Name, withReviews)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (labelled, error) {
		var l labelled
		var a, b sourceRow
		err := row.Scan(&l.weight, &l.same, &l.sampled, &a.Source, &a.Attributes, &b.Source, &b.Attributes)
		l.a, l.b = prepareWith(m, codes, a), prepareWith(m, codes, b)
		return l, err
	})
}

// Compare measures the current rules and, if given, proposed ones.
type Compare struct {
	Current  Quality         `json:"current"`
	Proposed *Quality        `json:"proposed,omitempty"`
	Model    json.RawMessage `json:"model,omitempty"` // the proposed model
	BasedOn  int             `json:"based_on"`
	Note     string          `json:"note,omitempty"`
}

func (s *Store) Quality(ctx context.Context, entityType string, proposed *model.Model) (*Compare, error) {
	m, err := s.Model(ctx, entityType)
	if err != nil {
		return nil, err
	}
	pairs, err := s.labels(ctx, m, false)
	if err != nil {
		return nil, err
	}
	out := &Compare{Current: measure(m, pairs), BasedOn: m.Version}
	if proposed != nil {
		// Prepared values depend on the model, so read them again under it.
		if pairs, err = s.labels(ctx, proposed, false); err != nil {
			return nil, err
		}
		q := measure(proposed, pairs)
		out.Proposed = &q
	}
	return out, nil
}

func clone(m *model.Model) (*model.Model, error) {
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	return model.Parse(raw)
}

func (c *Compare) propose(m *model.Model) error {
	var err error
	c.Model, err = json.Marshal(m)
	return err
}

// TrainStatistical fits the statistical method to the stored records. It only
// proposes a model; an administrator decides.
func (s *Store) TrainStatistical(ctx context.Context, entityType string) (*Compare, error) {
	m, err := s.Model(ctx, entityType)
	if err != nil {
		return nil, err
	}
	codes, err := loadCodes(ctx, s.pool, m)
	if err != nil {
		return nil, err
	}
	from, total, err := s.randomSources(ctx, entityType, 20000)
	if err != nil {
		return nil, err
	}
	if len(from) < 500 {
		return nil, fmt.Errorf("%w: training needs at least 500 records", ErrConflict)
	}
	sample := &match.Sample{Records: total, Values: make([]match.Prepared, len(from)), Partners: map[string]float64{}}
	parallel(len(from), func(i int) { sample.Values[i] = prepareWith(m, codes, from[i]) })
	for range 100_000 {
		i, j := rand.IntN(len(from)), rand.IntN(len(from))
		if i != j {
			sample.Random = append(sample.Random, match.Pair{A: sample.Values[i], B: sample.Values[j]})
		}
	}
	part := from[:min(len(from), 10000)]
	byID, partners, err := s.partners(ctx, part)
	if err != nil {
		return nil, err
	}
	for i, r := range part {
		a := sample.Values[i]
		for _, id := range partners[r.ID] {
			b := prepareWith(m, codes, byID[id])
			for _, name := range m.Matching.Blocking {
				if a[name] != "" && b[name] != "" && match.Key(m, name, a[name]) == match.Key(m, name, b[name]) {
					sample.Shared = append(sample.Shared, match.Pair{Through: name, A: a, B: b})
					sample.Partners[name] += 1 / float64(len(part))
				}
			}
		}
	}
	p, err := clone(m)
	if err != nil {
		return nil, err
	}
	p.Matching.Method, p.Matching.Statistical = "statistical", match.Train(m, sample)
	if err := p.Validate(); err != nil {
		return nil, err
	}
	out, err := s.Quality(ctx, entityType, p)
	if err != nil {
		return nil, err
	}
	if out.Current.Labelled < minLabels {
		out.Note = fmt.Sprintf("Only %d labelled pairs; label at least %d before trusting this comparison.", out.Current.Labelled, minLabels)
	}
	return out, out.propose(p)
}

const (
	minLabels     = 60
	wantPrecision = 0.99
)

// Suggest looks for weights and thresholds that agree better with what people
// decided. It learns from half of the pairs and reports on the other half.
func (s *Store) Suggest(ctx context.Context, entityType string) (*Compare, error) {
	m, err := s.Model(ctx, entityType)
	if err != nil {
		return nil, err
	}
	if m.Matching.Method == "statistical" {
		return nil, fmt.Errorf("%w: suggestions work with the weighted method; train the statistical one again instead", ErrConflict)
	}
	pairs, err := s.labels(ctx, m, true)
	if err != nil {
		return nil, err
	}
	same := 0
	for _, p := range pairs {
		if p.same {
			same++
		}
	}
	if len(pairs) < minLabels || same < 10 || len(pairs)-same < 10 {
		return nil, fmt.Errorf("%w: suggestions need at least %d decided pairs, with 10 of each answer; there are %d same and %d different",
			ErrConflict, minLabels, same, len(pairs)-same)
	}
	r := rand.New(rand.NewPCG(1, 1)) //nolint:gosec // the same pairs give the same suggestion
	r.Shuffle(len(pairs), func(i, j int) { pairs[i], pairs[j] = pairs[j], pairs[i] })
	learn, test := pairs[:len(pairs)/2], pairs[len(pairs)/2:]
	best, err := clone(m)
	if err != nil {
		return nil, err
	}
	value := goodness(measure(best, learn))
	total := 0.0
	for _, rule := range m.Matching.Rules {
		total += rule.Weight
	}
	for range 3000 {
		p := *best
		p.Matching.Rules = slices.Clone(best.Matching.Rules)
		sum := 0.0
		for i := range p.Matching.Rules {
			if r.IntN(2) == 0 {
				p.Matching.Rules[i].Weight *= 0.7 + 0.6*r.Float64()
			}
			sum += p.Matching.Rules[i].Weight
		}
		for i := range p.Matching.Rules {
			p.Matching.Rules[i].Weight = round(p.Matching.Rules[i].Weight * total / sum)
		}
		g := &p.Matching
		g.AutoThreshold = round(min(max(g.AutoThreshold+0.1*(r.Float64()-0.5), 0.5), 0.99))
		g.ReviewThreshold = round(min(max(g.ReviewThreshold+0.1*(r.Float64()-0.5), 0.3), g.AutoThreshold))
		g.AutoMinWeight = round(min(max(g.AutoMinWeight+0.1*(r.Float64()-0.5), 0.3*total), total))
		if p.Validate() != nil {
			continue
		}
		if v := goodness(measure(&p, learn)); v > value+1e-9 {
			best, value = &p, v
		}
	}
	out := &Compare{Current: measure(m, test), BasedOn: m.Version}
	q := measure(best, test)
	out.Proposed = &q
	if goodness(q) <= goodness(out.Current) {
		out.Proposed = nil
		out.Note = "No better rules were found. The current ones agree with people as well as any tried."
		return out, nil
	}
	return out, out.propose(best)
}

// goodness puts wrong merges far above everything else, then rewards merging
// and finding true pairs, and mildly punishes work for people.
func goodness(q Quality) float64 {
	v := q.AutoRecall + 2*q.Found - 0.3*q.ReviewShare
	if q.AutoRecall > 0 && q.AutoPrecision < wantPrecision {
		v -= 20 * (wantPrecision - q.AutoPrecision)
	}
	return v
}

func round(x float64) float64 { return float64(int(x*1000+0.5)) / 1000 }

// Effect estimates what a new model would do, from a random sample.
type Effect struct {
	Sampled int `json:"sampled"`
	Pairs   int `json:"pairs"`
	// Pairs whose decision changes, such as "review > auto".
	Moves map[string]int `json:"moves"`
	// Values that become unusable or usable under the new checks.
	NewIssues   int `json:"new_issues"`
	FixedIssues int `json:"fixed_issues"`
}

func (s *Store) Preview(ctx context.Context, next *model.Model) (*Effect, error) {
	if err := next.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	e := &Effect{Moves: map[string]int{}}
	now, err := s.Model(ctx, next.Name)
	if err != nil {
		return e, nilIfMissing(err) // a new domain has nothing to change
	}
	codes, err := loadCodes(ctx, s.pool, now)
	if err != nil {
		return nil, err
	}
	nextCodes, err := loadCodes(ctx, s.pool, next)
	if err != nil {
		return nil, err
	}
	from, _, err := s.randomSources(ctx, next.Name, 2000)
	if err != nil {
		return nil, err
	}
	byID, partners, err := s.partners(ctx, from)
	if err != nil {
		return nil, err
	}
	e.Sampled = len(from)
	for _, r := range from {
		_, before := now.Clean(r.Source, r.Attributes, codes)
		_, after := next.Clean(r.Source, r.Attributes, nextCodes)
		for k := range after {
			if before[k] == "" {
				e.NewIssues++
			}
		}
		for k := range before {
			if after[k] == "" {
				e.FixedIssues++
			}
		}
		a, b := prepareWith(now, codes, r), prepareWith(next, nextCodes, r)
		for _, id := range partners[r.ID] {
			o := byID[id]
			_, x := match.Score(now, a, prepareWith(now, codes, o))
			_, y := match.Score(next, b, prepareWith(next, nextCodes, o))
			e.Pairs++
			if x != y {
				e.Moves[x.String()+" > "+y.String()]++
			}
		}
	}
	return e, nil
}

func nilIfMissing(err error) error {
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}
