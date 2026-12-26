package store

import (
	"context"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-mdm/internal/match"
	"github.com/1112145/open-mdm/internal/model"
)

const (
	// smallBatch records can lock their keys one by one and run beside other
	// writers. Larger batches take the whole domain.
	smallBatch = 20
)

type LinkInput struct {
	Type     string `json:"type"`
	Source   string `json:"source"`
	SourceID string `json:"source_id"`
}

type Input struct {
	Source     string            `json:"source"`
	SourceID   string            `json:"source_id"`
	Attributes map[string]string `json:"attributes"`
	UpdatedAt  time.Time         `json:"updated_at,omitzero"`
	// Links replaces the record's links; leave it out to keep them.
	Links []LinkInput `json:"links,omitzero"`
}

type Result struct {
	SourceRecordID int64  `json:"source_record_id"`
	GoldenID       string `json:"golden_id"`
}

// CheckInput reports whether a record may be stored at all.
func CheckInput(m *model.Model, r *Input) error {
	for _, s := range []string{r.Source, r.SourceID} {
		if s == "" || len(s) > 200 || strings.ContainsRune(s, 0) {
			return fmt.Errorf("%w: source and source_id are required, up to 200 characters", ErrInvalid)
		}
	}
	if err := m.Check(r.Attributes); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	for _, l := range r.Links {
		if !slices.ContainsFunc(m.Links, func(d model.Link) bool { return d.Name == l.Type }) || l.Source == "" || l.SourceID == "" {
			return fmt.Errorf("%w: unknown or incomplete link %q", ErrInvalid, l.Type)
		}
	}
	return nil
}

// Ingest saves source records, all or nothing, and updates the golden records
// they belong to. Sending the same batch twice is harmless.
func (s *Store) Ingest(ctx context.Context, entityType, actor string, in []Input) ([]Result, error) {
	var out []Result
	err := s.run(ctx, entityType, actor, len(in) > smallBatch, func(w *work) error {
		for i := range in {
			if err := CheckInput(w.m, &in[i]); err != nil {
				return fmt.Errorf("record %d: %w", i, err)
			}
		}
		var err error
		if out, err = w.ingest(ctx, in, len(in) > smallBatch); err != nil {
			return err
		}
		sources := map[string]int{}
		for _, r := range in {
			sources[r.Source]++
		}
		return audit(ctx, w.tx, actor, "load", entityType, "", map[string]any{"records": len(in), "sources": sources})
	})
	if err == nil {
		s.loaded.Add(int64(len(in)))
	}
	return out, err
}

type incoming struct {
	*Input
	member
	known    bool
	skip     bool // nothing new in it
	oldClean map[string]string
	oldKeys  []int64
	raw      map[string]string
	issues   map[string]string
	keys     []int64
	prepared match.Prepared
}

type identity struct{ source, id string }

// ingest processes records in order. A batch gives the same groups as sending
// its records one at a time.
func (w *work) ingest(ctx context.Context, in []Input, exclusive bool) ([]Result, error) {
	ids := make([]int64, 0, len(in))
	for len(in) > 0 {
		// A record that appears twice must see its own first version stored.
		seen := make(map[identity]bool, len(in))
		n := 0
		for n < len(in) && !seen[identity{in[n].Source, in[n].SourceID}] {
			seen[identity{in[n].Source, in[n].SourceID}] = true
			n++
		}
		part, err := w.ingestDistinct(ctx, in[:n], exclusive)
		if err != nil {
			return nil, err
		}
		ids, in = append(ids, part...), in[n:]
	}
	rows, err := w.tx.Query(ctx, `SELECT s.id, s.golden_id::text FROM unnest($1::bigint[]) WITH ORDINALITY u(id, n)
		JOIN source_records s ON s.id = u.id ORDER BY u.n`, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Result])
}

func (w *work) ingestDistinct(ctx context.Context, in []Input, exclusive bool) ([]int64, error) {
	recs := make([]incoming, len(in))
	sources, sourceIDs, locks := make([]string, len(in)), make([]string, len(in)), make([]int64, len(in))
	for i := range in {
		recs[i].Input = &in[i]
		sources[i], sourceIDs[i] = in[i].Source, in[i].SourceID
		locks[i] = match.IdentityKey(w.m, in[i].Source, in[i].SourceID)
	}
	if !exclusive {
		if err := w.lock(ctx, locks); err != nil {
			return nil, err
		}
	}
	if err := w.readKnown(ctx, recs, sources, sourceIDs); err != nil {
		return nil, err
	}
	ids := make([]int64, len(recs))
	for i := range recs {
		ids[i] = recs[i].id
	}
	return ids, w.process(ctx, recs, exclusive, false)
}

func (w *work) lock(ctx context.Context, keys []int64) error {
	keys = slices.Clone(keys)
	slices.Sort(keys)
	_, err := w.tx.Exec(ctx, `SELECT pg_advisory_xact_lock(k) FROM unnest($1::bigint[]) k`, slices.Compact(keys))
	return err
}

// readKnown fills in what is stored already and gives new records their ids.
func (w *work) readKnown(ctx context.Context, recs []incoming, sources, sourceIDs []string) error {
	at := make(map[identity]int, len(recs))
	for i := range recs {
		at[identity{sources[i], sourceIDs[i]}] = i
	}
	rows, err := w.tx.Query(ctx, `SELECT s.id, s.source, s.source_id, s.attributes, s.clean, s.keys, s.source_updated_at
		FROM unnest($2::text[], $3::text[]) u(source, source_id)
		JOIN source_records s ON s.entity_type = $1 AND s.source = u.source AND s.source_id = u.source_id`,
		w.m.Name, sources, sourceIDs)
	if err != nil {
		return err
	}
	var id int64
	var k identity
	var raw, clean map[string]string
	var keys []int64
	var updatedAt time.Time
	if _, err := pgx.ForEachRow(rows, []any{&id, &k.source, &k.id, &raw, &clean, &keys, &updatedAt}, func() error {
		r := &recs[at[k]]
		r.known, r.id, r.oldClean, r.oldKeys = true, id, clean, keys
		same := maps.Equal(trimmed(r.Attributes), raw)
		// Skip a record sent again, or one that arrives after a newer version.
		r.skip = r.Links == nil && same && (r.UpdatedAt.IsZero() || !r.UpdatedAt.After(updatedAt)) ||
			!r.UpdatedAt.IsZero() && r.UpdatedAt.Before(updatedAt)
		raw, clean, keys = nil, nil, nil
		return nil
	}); err != nil {
		return err
	}
	fresh := 0
	for i := range recs {
		if !recs[i].known {
			fresh++
		}
	}
	if fresh == 0 {
		return nil
	}
	rows, err = w.tx.Query(ctx, `SELECT nextval(pg_get_serial_sequence('source_records', 'id')) FROM generate_series(1, $1)`, fresh)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	slices.Sort(ids)
	for i := range recs {
		if !recs[i].known {
			recs[i].id, ids = ids[0], ids[1:]
		}
	}
	return nil
}

func trimmed(attrs map[string]string) map[string]string {
	out := make(map[string]string, len(attrs))
	for k, v := range attrs {
		if v = strings.TrimSpace(v); v != "" {
			out[k] = v
		}
	}
	return out
}

type candidate struct {
	id       int64
	prepared match.Prepared
}

type verdict struct {
	other    int64
	score    float64
	decision match.Decision
}

// process cleans, matches and merges records, then writes everything.
func (w *work) process(ctx context.Context, recs []incoming, exclusive, again bool) error {
	recs = slices.DeleteFunc(slices.Clone(recs), func(r incoming) bool { return r.skip })
	if len(recs) == 0 {
		return nil
	}
	codes, err := loadCodes(ctx, w.tx, w.m)
	if err != nil {
		return err
	}
	parallel(len(recs), func(i int) {
		r := &recs[i]
		r.raw = trimmed(r.Attributes)
		r.clean, r.issues = w.m.Clean(r.Source, r.raw, codes)
		r.prepared = match.Prepare(w.m, r.clean)
		r.keys = match.Keys(w.m, r.prepared)
		r.source, r.updatedAt = r.Source, r.UpdatedAt
		if r.updatedAt.IsZero() {
			r.updatedAt = w.now
		}
	})
	if !exclusive {
		// Also lock the keys being given up: another writer may have just found
		// this record through one of them.
		var all []int64
		for i := range recs {
			all = append(append(all, recs[i].keys...), recs[i].oldKeys...)
		}
		if err := w.lock(ctx, all); err != nil {
			return err
		}
	}

	stored, blocks, err := w.candidates(ctx, recs)
	if err != nil {
		return err
	}
	verdicts := w.compare(recs, stored, blocks)

	// Load the golden records that may change.
	var touched []int64
	for i := range recs {
		if recs[i].known {
			touched = append(touched, recs[i].id)
		}
		for _, v := range verdicts[i] {
			if v.decision == match.Auto && stored[v.other] != nil {
				touched = append(touched, v.other)
			}
		}
	}
	if len(touched) > 0 {
		if err := w.load(ctx, touched); err != nil {
			return err
		}
	}

	reviews := map[[2]int64]float64{}
	pairsOf := map[int64][][2]int64{}
	for i := range recs {
		r := &recs[i]
		// Earlier records of the batch met the stored version of this one.
		for _, p := range pairsOf[r.id] {
			delete(reviews, p)
		}
		reason := "source " + r.Source + " updated"
		if again {
			reason = "matched again with new rules"
		}
		mb := w.members[r.id]
		if mb == nil {
			mb = &r.member
			mb.cluster = w.create()
			mb.cluster.members[mb.id] = mb
			w.members[mb.id] = mb
		} else {
			mb.clean, mb.updatedAt = r.clean, r.updatedAt
		}
		mb.cluster.reason = reason
		for _, v := range verdicts[i] {
			other := w.members[v.other]
			if v.decision == match.Auto {
				if other == nil {
					continue // deleted while we waited
				}
				if w.join(mb, other, "matched automatically") {
					continue
				}
				// A person kept part of these groups apart; ask, do not override.
			}
			p := [2]int64{min(mb.id, v.other), max(mb.id, v.other)}
			reviews[p] = v.score
			pairsOf[v.other] = append(pairsOf[v.other], p)
		}
	}
	if err := w.save(ctx); err != nil {
		return err
	}
	if err := w.writeSources(ctx, recs); err != nil {
		return err
	}
	if err := w.dropStaleReviews(ctx, recs, reviews); err != nil {
		return err
	}
	return w.queueReviews(ctx, reviews)
}

// candidates finds the stored records that share a key with the new ones.
func (w *work) candidates(ctx context.Context, recs []incoming) (map[int64]*candidate, map[int64][]int64, error) {
	var keys []int64
	for i := range recs {
		keys = append(keys, recs[i].keys...)
	}
	slices.Sort(keys)
	keys = slices.Compact(keys)
	rows, err := w.tx.Query(ctx, `SELECT k, m.id FROM unnest($1::bigint[]) k CROSS JOIN LATERAL (
			SELECT source_record_id AS id FROM match_keys WHERE key = k ORDER BY source_record_id
				LIMIT CASE WHEN k & 1 = 1 THEN $2::int ELSE $3::int END) m`, keys, match.MaxBlock(1)+1, match.MaxBlock(0)+1)
	if err != nil {
		return nil, nil, err
	}
	blocks := make(map[int64][]int64, len(keys))
	var key, id int64
	if _, err := pgx.ForEachRow(rows, []any{&key, &id}, func() error {
		blocks[key] = append(blocks[key], id)
		return nil
	}); err != nil {
		return nil, nil, err
	}
	stored := map[int64]*candidate{}
	var ids []int64
	for k, b := range blocks {
		if len(b) > match.MaxBlock(k) {
			continue
		}
		for _, id := range b {
			if stored[id] == nil {
				stored[id] = &candidate{id: id}
				ids = append(ids, id)
			}
		}
	}
	if len(ids) == 0 {
		return stored, blocks, nil
	}
	// A large batch needs thousands of scattered rows. A bitmap scan fetches
	// them from disk in parallel, an index scan one by one, which is about 20
	// times slower once the table outgrows memory. The concurrency setting is 0
	// on platforms that cannot do this.
	large := len(ids) > 1000
	if large {
		if _, err := w.tx.Exec(ctx, `SELECT set_config('enable_indexscan', 'off', true),
			CASE WHEN current_setting('effective_io_concurrency')::int > 0 THEN set_config('effective_io_concurrency', '200', true) END`); err != nil {
			return nil, nil, err
		}
	}
	rows, err = w.tx.Query(ctx, `SELECT id, clean FROM source_records WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, nil, err
	}
	type row struct {
		ID    int64
		Clean map[string]string
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[row])
	if err != nil {
		return nil, nil, err
	}
	if large {
		if _, err := w.tx.Exec(ctx, `SET LOCAL enable_indexscan = on`); err != nil {
			return nil, nil, err
		}
	}
	parallel(len(found), func(i int) {
		stored[found[i].ID].prepared = match.Prepare(w.m, found[i].Clean)
	})
	return stored, blocks, nil
}

// compare scores each record against stored records and against the records
// before it in the batch.
func (w *work) compare(recs []incoming, stored map[int64]*candidate, blocks map[int64][]int64) [][]verdict {
	position := make(map[int64]int, len(recs))
	for i := range recs {
		position[recs[i].id] = i
	}
	// Which earlier records of this batch share each key.
	earlier := make([][]int, len(recs))
	inBatch := map[int64][]int{}
	crowded := make([]map[int64]bool, len(recs))
	for i := range recs {
		for _, k := range recs[i].keys {
			if len(blocks[k])+len(inBatch[k]) > match.MaxBlock(k) {
				if crowded[i] == nil {
					crowded[i] = map[int64]bool{}
				}
				crowded[i][k] = true
			} else {
				earlier[i] = append(earlier[i], inBatch[k]...)
			}
			inBatch[k] = append(inBatch[k], i)
		}
	}
	out := make([][]verdict, len(recs))
	parallel(len(recs), func(i int) {
		r := &recs[i]
		check := func(id int64, p match.Prepared) {
			if s, d := match.Score(w.m, r.prepared, p); d != match.NoMatch {
				out[i] = append(out[i], verdict{id, s, d})
			}
		}
		seen := map[int64]bool{r.id: true}
		for _, k := range r.keys {
			if crowded[i][k] {
				continue
			}
			for _, id := range blocks[k] {
				// An earlier record of this batch replaces its stored version.
				if p, ok := position[id]; seen[id] || ok && p < i {
					continue
				}
				seen[id] = true
				check(id, stored[id].prepared)
			}
		}
		for _, j := range earlier[i] {
			if id := recs[j].id; !seen[id] {
				seen[id] = true
				check(id, recs[j].prepared)
			}
		}
		slices.SortFunc(out[i], func(a, b verdict) int { return int(a.other - b.other) })
	})
	return out
}

func (w *work) writeSources(ctx context.Context, recs []incoming) error {
	var fresh, known []*incoming
	var dropKeys, dropIDs, linkIDs []int64
	var keys [][2]int64
	for i := range recs {
		r := &recs[i]
		if r.known {
			known = append(known, r)
		} else {
			fresh = append(fresh, r)
		}
		if !slices.Equal(r.keys, r.oldKeys) {
			for _, k := range r.oldKeys {
				if !slices.Contains(r.keys, k) {
					dropKeys, dropIDs = append(dropKeys, k), append(dropIDs, r.id)
				}
			}
			for _, k := range r.keys {
				if !slices.Contains(r.oldKeys, k) {
					keys = append(keys, [2]int64{k, r.id})
				}
			}
		}
		if r.Links != nil {
			linkIDs = append(linkIDs, r.id)
		}
	}
	if len(fresh) > 0 {
		if _, err := w.tx.CopyFrom(ctx, pgx.Identifier{"source_records"},
			[]string{"id", "entity_type", "source", "source_id", "attributes", "clean", "issues", "keys", "golden_id", "source_updated_at"},
			pgx.CopyFromSlice(len(fresh), func(i int) ([]any, error) {
				r := fresh[i]
				mb := w.members[r.id]
				return []any{mb.id, w.m.Name, r.Source, r.SourceID, r.raw, r.clean, r.issues, r.keys, mb.cluster.id, r.updatedAt}, nil
			})); err != nil {
			return err
		}
	}
	if len(known) > 0 {
		n := len(known)
		ids, raw, clean, issues, at := make([]int64, n), make([]map[string]string, n), make([]map[string]string, n), make([]map[string]string, n), make([]time.Time, n)
		var flat []int64
		ends := make([]int, n)
		for i, r := range known {
			ids[i], raw[i], clean[i], issues[i], at[i] = r.id, r.raw, r.clean, r.issues, r.updatedAt
			flat = append(flat, r.keys...)
			ends[i] = len(flat)
		}
		// Key lists differ in length, so they travel as one array plus ends.
		if _, err := w.tx.Exec(ctx, `UPDATE source_records s SET attributes = u.a, clean = u.c, issues = u.i, source_updated_at = u.t,
				keys = ($6::bigint[])[u.start + 1 : u.stop]
			FROM (SELECT *, lag(stop, 1, 0) OVER (ORDER BY n) AS start
				FROM unnest($1::bigint[], $2::jsonb[], $3::jsonb[], $4::jsonb[], $5::timestamptz[], $7::int[])
					WITH ORDINALITY x(id, a, c, i, t, stop, n)) u
			WHERE s.id = u.id`, ids, raw, clean, issues, at, flat, ends); err != nil {
			return err
		}
	}
	if len(dropKeys) > 0 {
		if _, err := w.tx.Exec(ctx, `DELETE FROM match_keys m USING unnest($1::bigint[], $2::bigint[]) u(k, id)
			WHERE m.key = u.k AND m.source_record_id = u.id`, dropKeys, dropIDs); err != nil {
			return err
		}
	}
	if len(keys) > 0 {
		slices.SortFunc(keys, func(a, b [2]int64) int { return slices.Compare(a[:], b[:]) })
		if _, err := w.tx.CopyFrom(ctx, pgx.Identifier{"match_keys"}, []string{"key", "source_record_id"},
			pgx.CopyFromSlice(len(keys), func(i int) ([]any, error) { return []any{keys[i][0], keys[i][1]}, nil })); err != nil {
			return err
		}
	}
	return w.writeLinks(ctx, recs, linkIDs)
}

func (w *work) writeLinks(ctx context.Context, recs []incoming, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	if _, err := w.tx.Exec(ctx, `DELETE FROM record_links WHERE from_id = ANY($1)`, ids); err != nil {
		return err
	}
	var links [][]any
	for i := range recs {
		seen := map[LinkInput]bool{}
		for _, l := range recs[i].Links {
			d := slices.IndexFunc(w.m.Links, func(d model.Link) bool { return d.Name == l.Type })
			if d < 0 || seen[l] {
				continue
			}
			seen[l] = true
			links = append(links, []any{recs[i].id, l.Type, w.m.Links[d].To, l.Source, l.SourceID})
		}
	}
	_, err := w.tx.CopyFrom(ctx, pgx.Identifier{"record_links"},
		[]string{"from_id", "type", "to_type", "to_source", "to_source_id"}, pgx.CopyFromRows(links))
	return err
}

// dropStaleReviews removes undecided pairs of changed records that no longer
// look alike, because a value or a rule changed.
func (w *work) dropStaleReviews(ctx context.Context, recs []incoming, reviews map[[2]int64]float64) error {
	var ids, a, b []int64
	for i := range recs {
		if recs[i].known {
			ids = append(ids, recs[i].id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	for p := range reviews {
		a, b = append(a, p[0]), append(b, p[1])
	}
	_, err := w.tx.Exec(ctx, `DELETE FROM match_reviews r USING (
			SELECT id FROM match_reviews WHERE status = 'pending' AND a_id = ANY($1)
			UNION SELECT id FROM match_reviews WHERE status = 'pending' AND b_id = ANY($1)) x
		WHERE r.id = x.id AND r.status = 'pending'
			AND (r.a_id, r.b_id) NOT IN (SELECT * FROM unnest($2::bigint[], $3::bigint[]))`, ids, a, b)
	return err
}

// queueReviews adds pairs for a person to decide. A decided pair stays decided.
func (w *work) queueReviews(ctx context.Context, reviews map[[2]int64]float64) error {
	if len(reviews) == 0 {
		return nil
	}
	n := len(reviews)
	a, b, scores := make([]int64, 0, n), make([]int64, 0, n), make([]float64, 0, n)
	for p, s := range reviews {
		a, b, scores = append(a, p[0]), append(b, p[1]), append(scores, s)
	}
	_, err := w.tx.Exec(ctx, `INSERT INTO match_reviews (entity_type, a_id, b_id, score)
		SELECT $1, u.a, u.b, u.s FROM unnest($2::bigint[], $3::bigint[], $4::float8[]) u(a, b, s)
		JOIN source_records x ON x.id = u.a JOIN source_records y ON y.id = u.b
		WHERE x.golden_id <> y.golden_id ORDER BY u.a, u.b
		ON CONFLICT (a_id, b_id) DO UPDATE SET score = excluded.score WHERE match_reviews.status = 'pending'`,
		w.m.Name, a, b, scores)
	return err
}

// parallel runs fn for 0..n-1 on all cores.
func parallel(n int, fn func(int)) {
	workers := min(runtime.GOMAXPROCS(0), n/32+1)
	if workers == 1 {
		for i := range n {
			fn(i)
		}
		return
	}
	var wg sync.WaitGroup
	const step = 32
	next := make(chan int)
	for range workers {
		wg.Go(func() {
			for from := range next {
				for i := from; i < min(from+step, n); i++ {
					fn(i)
				}
			}
		})
	}
	for i := 0; i < n; i += step {
		next <- i
	}
	close(next)
	wg.Wait()
}
