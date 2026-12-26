package store

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
)

// Decide records a person's answer for a pair: merge it, or keep it apart.
func (s *Store) Decide(ctx context.Context, reviewID int64, merge bool, actor string) error {
	entityType, err := s.typeOf(ctx, `SELECT entity_type FROM match_reviews WHERE id = $1`, reviewID)
	if err != nil {
		return err
	}
	return s.run(ctx, entityType, actor, false, func(w *work) error {
		var a, b int64
		var status string
		if err := w.tx.QueryRow(ctx, `SELECT a_id, b_id, status FROM match_reviews WHERE id = $1 FOR UPDATE`, reviewID).
			Scan(&a, &b, &status); err != nil {
			return missing(err)
		}
		if status != "pending" {
			return fmt.Errorf("%w: pair was already decided (%s)", ErrConflict, status)
		}
		if err := w.load(ctx, []int64{a, b}); err != nil {
			return err
		}
		x, y := w.members[a], w.members[b]
		if x == nil || y == nil {
			return ErrNotFound
		}
		next, action := "rejected", "keep apart"
		if merge {
			next, action = "merged", "merge"
			if !w.join(x, y, "merged by a steward") {
				return fmt.Errorf("%w: a pair in these groups was kept apart earlier", ErrConflict)
			}
		} else if x.cluster == y.cluster {
			return fmt.Errorf("%w: the records are already merged; split one instead", ErrConflict)
		}
		if _, err := w.tx.Exec(ctx, `UPDATE match_reviews SET status = $2, decided_at = now(), decided_by = $3 WHERE id = $1`,
			reviewID, next, actor); err != nil {
			return err
		}
		if err := w.save(ctx); err != nil {
			return err
		}
		return audit(ctx, w.tx, actor, action, entityType, x.cluster.id, map[string]any{"source_records": []int64{a, b}})
	})
}

// Split moves a source record out of its golden record into a new one, and
// remembers the decision so that matching does not join them again.
func (s *Store) Split(ctx context.Context, sourceRecordID int64, actor string) (string, error) {
	entityType, err := s.typeOf(ctx, `SELECT entity_type FROM source_records WHERE id = $1`, sourceRecordID)
	if err != nil {
		return "", err
	}
	var created string
	err = s.run(ctx, entityType, actor, false, func(w *work) error {
		if err := w.load(ctx, []int64{sourceRecordID}); err != nil {
			return err
		}
		mb := w.members[sourceRecordID]
		if mb == nil {
			return ErrNotFound
		}
		old := mb.cluster
		if len(old.members) == 1 {
			return fmt.Errorf("%w: the golden record has only this source", ErrConflict)
		}
		delete(old.members, mb.id)
		c := w.create()
		c.members[mb.id] = mb
		mb.cluster, mb.moved = c, true
		c.reason, old.reason = "split by a steward", "split by a steward"
		created = c.id
		if _, err := w.tx.Exec(ctx, `INSERT INTO match_reviews (entity_type, a_id, b_id, score, status, decided_at, decided_by)
			SELECT $1, least(o, $2), greatest(o, $2), 0, 'rejected', now(), $4 FROM unnest($3::bigint[]) o ORDER BY 2, 3
			ON CONFLICT (a_id, b_id) DO UPDATE SET status = 'rejected', decided_at = now(), decided_by = $4`,
			entityType, mb.id, memberIDs(old), actor); err != nil {
			return err
		}
		if err := w.save(ctx); err != nil {
			return err
		}
		return audit(ctx, w.tx, actor, "split", entityType, old.id, map[string]any{"source_record": mb.id, "new_golden_id": c.id})
	})
	return created, err
}

func memberIDs(c *cluster) []int64 {
	ids := make([]int64, 0, len(c.members))
	for id := range c.members {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// SetValue corrects one golden value by hand. A nil value removes the
// correction, so that the sources decide again.
func (s *Store) SetValue(ctx context.Context, goldenID, attribute string, value *string, actor string) error {
	return s.onGolden(ctx, goldenID, actor, false, func(w *work, c *cluster) error {
		a, ok := w.m.Attribute(attribute)
		if !ok {
			return fmt.Errorf("%w: unknown attribute %q", ErrInvalid, attribute)
		}
		action := "correct value"
		if value == nil {
			action = "remove correction"
			if _, ok := c.overrides[attribute]; !ok {
				return ErrNotFound
			}
			delete(c.overrides, attribute)
			c.reason = "correction of " + a.Label + " removed"
		} else {
			if *value == "" {
				return fmt.Errorf("%w: the value is empty", ErrInvalid)
			}
			if err := a.CheckValue(*value); err != nil {
				return fmt.Errorf("%w: %w", ErrInvalid, err)
			}
			c.overrides[attribute] = override{*value, actor, w.now}
			c.reason = a.Label + " corrected by a steward"
		}
		c.movedOver = true
		if err := w.save(ctx); err != nil {
			return err
		}
		return audit(ctx, w.tx, actor, action, w.m.Name, goldenID, map[string]any{"attribute": attribute})
	})
}

func (s *Store) onGolden(ctx context.Context, goldenID, actor string, exclusive bool, fn func(*work, *cluster) error) error {
	entityType, err := s.typeOf(ctx, `SELECT entity_type FROM golden_records WHERE id = $1::uuid`, goldenID)
	if err != nil {
		return err
	}
	return s.run(ctx, entityType, actor, exclusive, func(w *work) error {
		if err := w.loadGolden(ctx, []string{goldenID}); err != nil {
			return err
		}
		c := w.clusters[goldenID]
		if c == nil || len(c.members) == 0 {
			return ErrNotFound // merged away or deleted
		}
		return fn(w, c)
	})
}

// DeleteSource removes one source record. Its golden record is rebuilt, or
// retired when nothing is left.
func (s *Store) DeleteSource(ctx context.Context, sourceRecordID int64, actor string) error {
	entityType, err := s.typeOf(ctx, `SELECT entity_type FROM source_records WHERE id = $1`, sourceRecordID)
	if err != nil {
		return err
	}
	// Exclusive, because a load may be comparing with this record right now.
	return s.run(ctx, entityType, actor, true, func(w *work) error {
		if err := w.load(ctx, []int64{sourceRecordID}); err != nil {
			return err
		}
		mb := w.members[sourceRecordID]
		if mb == nil {
			return ErrNotFound
		}
		c := mb.cluster
		if err := w.drop(ctx, []int64{mb.id}); err != nil {
			return err
		}
		c.reason = "source " + mb.source + " deleted"
		if err := w.save(ctx); err != nil {
			return err
		}
		return audit(ctx, w.tx, actor, "delete source record", entityType, c.id, map[string]any{"source_record": mb.id, "source": mb.source})
	})
}

// drop deletes source records. It needs an exclusive run.
func (w *work) drop(ctx context.Context, ids []int64) error {
	if _, err := w.tx.Exec(ctx, `DELETE FROM match_keys m USING source_records s
		WHERE s.id = ANY($1) AND m.key = ANY(s.keys) AND m.source_record_id = s.id`, ids); err != nil {
		return err
	}
	if _, err := w.tx.Exec(ctx, `DELETE FROM source_records WHERE id = ANY($1)`, ids); err != nil {
		return err
	}
	for _, id := range ids {
		delete(w.members[id].cluster.members, id)
		delete(w.members, id)
	}
	return nil
}

// Erase removes everything known about one person: the source records, the
// golden record, corrections, and every history value they supplied, also in
// golden records they were once merged into.
func (s *Store) Erase(ctx context.Context, goldenID, actor string) error {
	return s.onGolden(ctx, goldenID, actor, true, func(w *work, c *cluster) error {
		ids := memberIDs(c)
		// Loads that are still running or keep refused rows.
		if _, err := w.tx.Exec(ctx, `DELETE FROM job_rows j USING source_records s WHERE s.id = ANY($1)
			AND j.record->>'source' = s.source AND j.record->>'source_id' = s.source_id`, ids); err != nil {
			return err
		}
		if err := w.drop(ctx, ids); err != nil {
			return err
		}
		if err := w.save(ctx); err != nil {
			return err
		}
		// This record and all that were merged into it.
		const absorbed = `WITH RECURSIVE gone AS (SELECT unnest($1::uuid[]) AS id UNION
			SELECT g.id FROM golden_records g JOIN gone ON g.merged_into = gone.id) `
		if _, err := w.tx.Exec(ctx, absorbed+`UPDATE golden_history h SET attributes = '{}', provenance = '{}'
			FROM gone WHERE h.golden_id = gone.id`, []string{goldenID}); err != nil {
			return err
		}
		// Golden records these sources were once split from still hold their
		// values in older versions.
		rows, err := w.tx.Query(ctx, `SELECT DISTINCT golden_id::text FROM audit_log
			WHERE action = 'split' AND (details->>'source_record')::bigint = ANY($1)`, ids)
		if err != nil {
			return err
		}
		former, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		if _, err := w.tx.Exec(ctx, absorbed+`UPDATE golden_history h SET attributes = h.attributes - x.names, provenance = h.provenance - x.names
			FROM (SELECT golden_id, version, array_agg(p.key) AS names FROM golden_history JOIN gone ON gone.id = golden_id, jsonb_each_text(provenance) p
				WHERE p.value::bigint = ANY($2) GROUP BY 1, 2) x
			WHERE h.golden_id = x.golden_id AND h.version = x.version`, former, ids); err != nil {
			return err
		}
		return audit(ctx, w.tx, actor, "erase", w.m.Name, goldenID, map[string]any{"source_records": len(ids)})
	})
}

func (s *Store) typeOf(ctx context.Context, sql string, id any) (string, error) {
	var t string
	err := s.pool.QueryRow(ctx, sql, id).Scan(&t)
	return t, missing(err)
}

func missing(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
