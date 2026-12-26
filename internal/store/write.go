package store

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-mdm/internal/match"
	"github.com/1112145/open-mdm/internal/model"
)

// maxCandidates caps comparisons per record, so one very common value cannot
// stall loading.
const maxCandidates = 500

type Input struct {
	Source     string            `json:"source"`
	SourceID   string            `json:"source_id"`
	Attributes map[string]string `json:"attributes"`
	UpdatedAt  time.Time         `json:"updated_at"`
}

type Result struct {
	SourceRecordID int64  `json:"source_record_id"`
	GoldenID       string `json:"golden_id"`
}

// write runs fn in a transaction that holds the domain's write lock. Matching
// reads what other writers just wrote, so writers of one domain take turns.
func (s *Store) write(ctx context.Context, entityType string, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(727002, hashtext($1))`, entityType); err != nil {
			return err
		}
		// Every query below looks rows up by key. While tables are new and have
		// no statistics, the planner would scan them whole instead.
		if _, err := tx.Exec(ctx, `SET LOCAL enable_seqscan = off`); err != nil {
			return err
		}
		return fn(tx)
	})
}

// Ingest saves a batch of source records, all or nothing, and updates the
// golden records they belong to. Sending the same batch twice is harmless.
func (s *Store) Ingest(ctx context.Context, m *model.Model, in []Input) ([]Result, error) {
	ids := make([]int64, len(in))
	out := make([]Result, len(in))
	err := s.write(ctx, m.Name, func(tx pgx.Tx) error {
		for i, r := range in {
			id, err := ingestOne(ctx, tx, m, r)
			if err != nil {
				return fmt.Errorf("record %d (%s/%s): %w", i, r.Source, r.SourceID, err)
			}
			ids[i] = id
		}
		// A later record may have merged an earlier one, so read ids at the end.
		for i, id := range ids {
			g, err := goldenOf(ctx, tx, id)
			if err != nil {
				return err
			}
			out[i] = Result{SourceRecordID: id, GoldenID: g}
		}
		return nil
	})
	return out, err
}

func ingestOne(ctx context.Context, tx pgx.Tx, m *model.Model, r Input) (int64, error) {
	attrs := maps.Clone(r.Attributes)
	maps.DeleteFunc(attrs, func(_, v string) bool { return strings.TrimSpace(v) == "" })

	var id int64
	var old map[string]string
	var oldTime time.Time
	err := tx.QueryRow(ctx, `SELECT id, attributes, source_updated_at FROM source_records
		WHERE entity_type = $1 AND source = $2 AND source_id = $3`, m.Name, r.Source, r.SourceID).Scan(&id, &old, &oldTime)
	known := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}
	switch {
	case known && r.UpdatedAt.IsZero() && maps.Equal(old, attrs):
		return id, nil // the same record sent again
	case known && !r.UpdatedAt.IsZero() && r.UpdatedAt.Before(oldTime):
		return id, nil // arrived late; a newer version is already stored
	case r.UpdatedAt.IsZero():
		r.UpdatedAt = time.Now()
	}
	if known {
		_, err = tx.Exec(ctx, `UPDATE source_records SET attributes = $2, source_updated_at = $3 WHERE id = $1`,
			id, attrs, r.UpdatedAt)
	} else {
		err = tx.QueryRow(ctx, `WITH g AS (INSERT INTO golden_records (entity_type) VALUES ($1) RETURNING id)
			INSERT INTO source_records (entity_type, source, source_id, attributes, source_updated_at, golden_id)
			SELECT $1, $2, $3, $4, $5, g.id FROM g RETURNING id`,
			m.Name, r.Source, r.SourceID, attrs, r.UpdatedAt).Scan(&id)
	}
	if err != nil {
		return 0, err
	}

	prepared := match.Prepare(m, attrs)
	keys := match.Keys(m, prepared)
	if _, err := tx.Exec(ctx, `DELETE FROM match_keys WHERE source_record_id = $1`, id); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO match_keys (entity_type, key, source_record_id)
		SELECT $1, k, $3 FROM unnest($2::text[]) k`, m.Name, keys, id); err != nil {
		return 0, err
	}

	rows, err := tx.Query(ctx, `SELECT s.id, s.source, s.source_id, s.attributes, s.source_updated_at
		FROM source_records s WHERE s.id = ANY(ARRAY(
			SELECT DISTINCT source_record_id FROM match_keys
			WHERE entity_type = $1 AND key = ANY($2) AND source_record_id <> $3
			ORDER BY source_record_id LIMIT $4))
		ORDER BY s.id`, m.Name, keys, id, maxCandidates)
	if err != nil {
		return 0, err
	}
	candidates, err := pgx.CollectRows(rows, scanSource)
	if err != nil {
		return 0, err
	}
	for _, c := range candidates {
		score, decision := match.Score(m, prepared, match.Prepare(m, c.Attributes))
		if decision == match.NoMatch {
			continue
		}
		if decision == match.Auto {
			err := mergeSources(ctx, tx, m, id, c.ID, "matched automatically")
			if err == nil {
				continue
			}
			if !errors.Is(err, ErrConflict) {
				return 0, err
			}
			// A person said these are different; ask instead of overriding.
		}
		if err := queueReview(ctx, tx, m.Name, id, c.ID, score); err != nil {
			return 0, err
		}
	}

	golden, err := goldenOf(ctx, tx, id)
	if err != nil {
		return 0, err
	}
	return id, publish(ctx, tx, m, golden, "source "+r.Source+" updated")
}

func goldenOf(ctx context.Context, tx pgx.Tx, sourceRecordID int64) (string, error) {
	var g string
	err := tx.QueryRow(ctx, `SELECT golden_id::text FROM source_records WHERE id = $1`, sourceRecordID).Scan(&g)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return g, err
}

// queueReview adds a pair for a person to decide. A decided pair stays decided.
func queueReview(ctx context.Context, tx pgx.Tx, entityType string, a, b int64, score float64) error {
	_, err := tx.Exec(ctx, `INSERT INTO match_reviews (entity_type, a_id, b_id, score)
		SELECT $1, $2, $3, $4 WHERE (SELECT golden_id FROM source_records WHERE id = $2)
			<> (SELECT golden_id FROM source_records WHERE id = $3)
		ON CONFLICT (a_id, b_id) DO UPDATE SET score = excluded.score WHERE match_reviews.status = 'pending'`,
		entityType, min(a, b), max(a, b), score)
	return err
}

// mergeSources puts two source records, and everything already merged with
// them, under one golden record. It returns ErrConflict when a person has
// rejected any pair that the merge would join.
func mergeSources(ctx context.Context, tx pgx.Tx, m *model.Model, a, b int64, reason string) error {
	ga, err := goldenOf(ctx, tx, a)
	if err != nil {
		return err
	}
	gb, err := goldenOf(ctx, tx, b)
	if err != nil {
		return err
	}
	if ga == gb {
		return nil
	}
	var rejected bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM source_records x
		JOIN source_records y ON y.golden_id = $2::uuid
		JOIN match_reviews r ON r.a_id = least(x.id, y.id) AND r.b_id = greatest(x.id, y.id)
		WHERE x.golden_id = $1::uuid AND r.status = 'rejected')`, ga, gb).Scan(&rejected); err != nil {
		return err
	}
	if rejected {
		return ErrConflict
	}
	// The older golden record survives, so ids other systems hold stay stable.
	var winner, loser string
	if err := tx.QueryRow(ctx, `SELECT min(id::text) FILTER (WHERE rn = 1), min(id::text) FILTER (WHERE rn = 2)
		FROM (SELECT id, row_number() OVER (ORDER BY version = 0, created_at, id) rn
			FROM golden_records WHERE id = ANY($1::uuid[])) t`, []string{ga, gb}).Scan(&winner, &loser); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE source_records SET golden_id = $1::uuid WHERE golden_id = $2::uuid`, winner, loser); err != nil {
		return err
	}
	// A record that was never published has no readers, so it can simply go.
	if _, err := tx.Exec(ctx, `DELETE FROM golden_records WHERE id = $1::uuid AND version = 0`, loser); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE golden_records SET merged_into = $1::uuid, updated_at = now() WHERE id = $2::uuid`, winner, loser); err != nil {
		return err
	}
	return publish(ctx, tx, m, winner, reason)
}

// publish rebuilds a golden record from its sources and records the change.
// Nothing is written when the result is the same as before.
func publish(ctx context.Context, tx pgx.Tx, m *model.Model, goldenID, reason string) error {
	rows, err := tx.Query(ctx, `SELECT id, source, source_id, attributes, source_updated_at
		FROM source_records WHERE golden_id = $1::uuid ORDER BY id`, goldenID)
	if err != nil {
		return err
	}
	sources, err := pgx.CollectRows(rows, scanSource)
	if err != nil {
		return err
	}
	attrs, provenance := Survive(m, sources)
	words := make([]string, 0, len(attrs))
	for _, a := range m.Attributes {
		if v, ok := attrs[a.Name]; ok {
			words = append(words, match.Fold(v))
		}
	}
	_, err = tx.Exec(ctx, `WITH changed AS (
			UPDATE golden_records SET attributes = $2, provenance = $3, search_text = $4,
				version = version + 1, updated_at = now()
			WHERE id = $1::uuid AND (version = 0 OR attributes <> $2 OR provenance <> $3)
			RETURNING id, version, attributes)
		INSERT INTO golden_history (golden_id, version, attributes, reason)
		SELECT id, version, attributes, $5 FROM changed`,
		goldenID, attrs, provenance, strings.Join(words, " "), reason)
	return err
}

// Survive picks each golden value from the source records that have one.
func Survive(m *model.Model, sources []SourceRecord) (map[string]string, map[string]int64) {
	attrs, provenance := map[string]string{}, map[string]int64{}
	rank := func(source string) int {
		if i := slices.Index(m.SourcePriority, source); i >= 0 {
			return i
		}
		return len(m.SourcePriority)
	}
	for _, a := range m.Attributes {
		var best *SourceRecord
		for i := range sources {
			s := &sources[i]
			if s.Attributes[a.Name] == "" {
				continue
			}
			better := best == nil
			if best != nil {
				newer := s.UpdatedAt.After(best.UpdatedAt)
				if a.Survivorship == "source_priority" {
					rs, rb := rank(s.Source), rank(best.Source)
					better = rs < rb || rs == rb && newer
				} else {
					better = newer
				}
			}
			if better {
				best = s
			}
		}
		if best != nil {
			attrs[a.Name], provenance[a.Name] = best.Attributes[a.Name], best.ID
		}
	}
	return attrs, provenance
}

// Decide records a person's answer for a pair: merge it, or keep it apart.
func (s *Store) Decide(ctx context.Context, reviewID int64, merge bool) error {
	var entityType string
	err := s.pool.QueryRow(ctx, `SELECT entity_type FROM match_reviews WHERE id = $1`, reviewID).Scan(&entityType)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	m, ok := s.Models[entityType]
	if !ok {
		return fmt.Errorf("model %q is not loaded", entityType)
	}
	return s.write(ctx, entityType, func(tx pgx.Tx) error {
		var a, b int64
		var status string
		if err := tx.QueryRow(ctx, `SELECT a_id, b_id, status FROM match_reviews WHERE id = $1`, reviewID).
			Scan(&a, &b, &status); err != nil {
			return err
		}
		if status != "pending" {
			return fmt.Errorf("%w: pair was already decided (%s)", ErrConflict, status)
		}
		next := "rejected"
		if merge {
			next = "merged"
			if err := mergeSources(ctx, tx, m, a, b, "merged by a steward"); err != nil {
				if errors.Is(err, ErrConflict) {
					return fmt.Errorf("%w: a pair in these groups was rejected earlier", ErrConflict)
				}
				return err
			}
		} else {
			ga, err := goldenOf(ctx, tx, a)
			if err != nil {
				return err
			}
			gb, err := goldenOf(ctx, tx, b)
			if err != nil {
				return err
			}
			if ga == gb {
				return fmt.Errorf("%w: the records are already merged; split one instead", ErrConflict)
			}
		}
		_, err := tx.Exec(ctx, `UPDATE match_reviews SET status = $2, decided_at = now() WHERE id = $1`, reviewID, next)
		return err
	})
}

// Split moves a source record out of its golden record into a new one, and
// remembers the decision so that matching does not join them again.
func (s *Store) Split(ctx context.Context, sourceRecordID int64) (string, error) {
	var entityType, created string
	err := s.pool.QueryRow(ctx, `SELECT entity_type FROM source_records WHERE id = $1`, sourceRecordID).Scan(&entityType)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	m, ok := s.Models[entityType]
	if !ok {
		return "", fmt.Errorf("model %q is not loaded", entityType)
	}
	err = s.write(ctx, entityType, func(tx pgx.Tx) error {
		old, err := goldenOf(ctx, tx, sourceRecordID)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO match_reviews (entity_type, a_id, b_id, score, status, decided_at)
			SELECT $1, least(id, $2), greatest(id, $2), 0, 'rejected', now()
			FROM source_records WHERE golden_id = $3::uuid AND id <> $2
			ON CONFLICT (a_id, b_id) DO UPDATE SET status = 'rejected', decided_at = now()`, entityType, sourceRecordID, old)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("%w: the golden record has only this source", ErrConflict)
		}
		if err := tx.QueryRow(ctx, `INSERT INTO golden_records (entity_type) VALUES ($1) RETURNING id::text`, entityType).Scan(&created); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE source_records SET golden_id = $1::uuid WHERE id = $2`, created, sourceRecordID); err != nil {
			return err
		}
		if err := publish(ctx, tx, m, created, "split by a steward"); err != nil {
			return err
		}
		return publish(ctx, tx, m, old, "split by a steward")
	})
	return created, err
}
