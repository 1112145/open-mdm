package store

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/jackc/pgx/v5"
)

// MaxCheck is how many records can be checked at once. So few lock only their
// own keys, and nobody else has to wait.
const MaxCheck = smallBatch

// Check says what loading a record would do.
type Check struct {
	// Problem is why the record would be refused. Everything else is empty then.
	Problem string
	// Outcome is "new", "joins", "updates" or "unchanged".
	Outcome string
	// GoldenID is the golden record that it would be part of. For a new one it
	// says only which records of the batch would share it.
	GoldenID string
	// New is true if this golden record does not exist yet.
	New bool
	// Issues are the values that would not be used, and why.
	Issues map[string]string
	// Asks are the records about which a person would have to decide.
	Asks []Likeness
}

// Likeness is another record that may be the same.
type Likeness struct {
	Source, SourceID, GoldenID string
	Score                      float64
}

var errOnlyChecking = errors.New("only checking")

type storedRecord struct {
	id        int64
	golden    string
	newGolden bool
	attrs     map[string]string
	issues    map[string]string
	updatedAt time.Time
}

// Check loads records as Ingest does, looks at the result and takes everything
// back. Records that would be refused do not stop the others.
func (s *Store) Check(ctx context.Context, entityType string, in []Input) ([]Check, error) {
	if len(in) == 0 || len(in) > MaxCheck {
		return nil, fmt.Errorf("%w: check 1 to %d records at once", ErrInvalid, MaxCheck)
	}
	var out []Check
	err := s.run(ctx, entityType, "check", false, func(w *work) error {
		out = make([]Check, len(in))
		var good []Input
		var at []int // the place of each good record in the batch
		for i := range in {
			if err := CheckInput(w.m, &in[i]); err != nil {
				out[i].Problem = err.Error()
				continue
			}
			good, at = append(good, in[i]), append(at, i)
		}
		if len(good) == 0 {
			return errOnlyChecking
		}
		before, err := w.stored(ctx, good)
		if err != nil {
			return err
		}
		if _, err := w.ingest(ctx, good, false); err != nil {
			return err
		}
		after, err := w.stored(ctx, good)
		if err != nil {
			return err
		}
		asks, err := w.asks(ctx, after)
		if err != nil {
			return err
		}
		for n, r := range good {
			k := identity{r.Source, r.SourceID}
			old, known := before[k]
			now := after[k]
			c := Check{Outcome: "updates", GoldenID: now.golden, New: now.newGolden, Issues: now.issues, Asks: asks[now.id]}
			switch {
			case !known && now.newGolden:
				c.Outcome = "new"
			case !known:
				c.Outcome = "joins"
			case old.golden == now.golden && old.updatedAt.Equal(now.updatedAt) && maps.Equal(old.attrs, now.attrs):
				c.Outcome = "unchanged"
			}
			out[at[n]] = c
		}
		return errOnlyChecking
	})
	if errors.Is(err, errOnlyChecking) {
		err = nil
	}
	return out, err
}

// stored reads the records of a batch as they are now.
func (w *work) stored(ctx context.Context, in []Input) (map[identity]storedRecord, error) {
	sources, ids := make([]string, len(in)), make([]string, len(in))
	for i, r := range in {
		sources[i], ids[i] = r.Source, r.SourceID
	}
	rows, err := w.tx.Query(ctx, `SELECT s.id, s.source, s.source_id, s.golden_id::text, g.created_at = $4, s.attributes, s.issues, s.source_updated_at
		FROM (SELECT DISTINCT * FROM unnest($2::text[], $3::text[]) u(source, source_id)) u
		JOIN source_records s ON s.entity_type = $1 AND s.source = u.source AND s.source_id = u.source_id
		JOIN golden_records g ON g.id = s.golden_id`, w.m.Name, sources, ids, w.now)
	if err != nil {
		return nil, err
	}
	out := map[identity]storedRecord{}
	_, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (struct{}, error) {
		var k identity
		var r storedRecord
		err := row.Scan(&r.id, &k.source, &k.id, &r.golden, &r.newGolden, &r.attrs, &r.issues, &r.updatedAt)
		out[k] = r
		return struct{}{}, err
	})
	return out, err
}

// asks returns the records with which each of these waits for a decision.
func (w *work) asks(ctx context.Context, of map[identity]storedRecord) (map[int64][]Likeness, error) {
	ids := make([]int64, 0, len(of))
	for _, r := range of {
		ids = append(ids, r.id)
	}
	rows, err := w.tx.Query(ctx, `SELECT x.id, o.source, o.source_id, o.golden_id::text, r.score
		FROM unnest($1::bigint[]) x(id)
		JOIN match_reviews r ON r.status = 'pending' AND x.id IN (r.a_id, r.b_id)
		JOIN source_records o ON o.id = r.a_id + r.b_id - x.id
		ORDER BY x.id, r.score DESC`, ids)
	if err != nil {
		return nil, err
	}
	out := map[int64][]Likeness{}
	var id int64
	var l Likeness
	_, err = pgx.ForEachRow(rows, []any{&id, &l.Source, &l.SourceID, &l.GoldenID, &l.Score}, func() error {
		out[id] = append(out[id], l)
		return nil
	})
	return out, err
}

// Source is a system that has sent records to a domain.
type Source struct {
	EntityType string `json:"domain"`
	Name       string `json:"source"`
	Records    int64  `json:"records"`
	// Flagged counts the records with a value that is not used.
	Flagged int64 `json:"records_with_unused_values"`
}

// Sources counts the records of every source in every domain. Both counts have
// an index, because the table can be large.
func (s *Store) Sources(ctx context.Context) ([]Source, error) {
	rows, err := s.pool.Query(ctx, `WITH flagged AS (
			SELECT entity_type, source, count(*) AS n FROM source_records WHERE issues <> '{}' GROUP BY 1, 2)
		SELECT a.entity_type, a.source, a.n, coalesce(f.n, 0)
		FROM (SELECT entity_type, source, count(*) AS n FROM source_records GROUP BY 1, 2) a
		LEFT JOIN flagged f USING (entity_type, source) ORDER BY 1, 2`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Source])
}
