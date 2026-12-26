package store

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-mdm/internal/match"
)

const goldenColumns = `g.id::text, g.entity_type, g.attributes, g.provenance, g.version, g.updated_at,
	(SELECT count(*) FROM source_records s WHERE s.golden_id = g.id)`

func scanGolden(row pgx.CollectableRow) (Golden, error) {
	var g Golden
	err := row.Scan(&g.ID, &g.EntityType, &g.Attributes, &g.Provenance, &g.Version, &g.UpdatedAt, &g.Sources)
	return g, err
}

func scanSource(row pgx.CollectableRow) (SourceRecord, error) {
	var r SourceRecord
	err := row.Scan(&r.ID, &r.Source, &r.SourceID, &r.Attributes, &r.UpdatedAt)
	return r, err
}

// ListGolden pages by id: pass the last id seen as after ("" for the start).
func (s *Store) ListGolden(ctx context.Context, entityType, query, after string, limit int) ([]Golden, error) {
	// Folding leaves only letters, digits and spaces, so no LIKE wildcards survive.
	pattern := "%" + strings.ReplaceAll(match.Fold(query), " ", "%") + "%"
	if after == "" {
		after = "00000000-0000-0000-0000-000000000000"
	}
	rows, err := s.pool.Query(ctx, `SELECT `+goldenColumns+` FROM golden_records g
		WHERE g.entity_type = $1 AND g.merged_into IS NULL AND g.id > $2::uuid
		  AND ($3 = '%%' OR g.search_text LIKE $3)
		ORDER BY g.id LIMIT $4`, entityType, after, pattern, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanGolden)
}

// GetGolden returns one record. The id of an absorbed record leads to its survivor.
func (s *Store) GetGolden(ctx context.Context, id string) (*GoldenDetail, error) {
	rows, err := s.pool.Query(ctx, `WITH RECURSIVE chain AS (
			SELECT id, merged_into FROM golden_records WHERE id = $1::uuid
			UNION ALL
			SELECT g.id, g.merged_into FROM golden_records g JOIN chain c ON g.id = c.merged_into)
		SELECT `+goldenColumns+` FROM golden_records g JOIN chain c ON c.id = g.id WHERE c.merged_into IS NULL`, id)
	if err != nil {
		return nil, err
	}
	g, err := pgx.CollectExactlyOneRow(rows, scanGolden)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	d := &GoldenDetail{Golden: g}
	rows, err = s.pool.Query(ctx, `SELECT id, source, source_id, attributes, source_updated_at
		FROM source_records WHERE golden_id = $1::uuid ORDER BY id`, g.ID)
	if err != nil {
		return nil, err
	}
	if d.Records, err = pgx.CollectRows(rows, scanSource); err != nil {
		return nil, err
	}
	rows, err = s.pool.Query(ctx, `SELECT version, attributes, reason, changed_at
		FROM golden_history WHERE golden_id = $1::uuid ORDER BY version DESC LIMIT 50`, g.ID)
	if err != nil {
		return nil, err
	}
	d.History, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Change])
	return d, err
}

// ListReviews returns pending pairs, strongest first. Pairs that already ended
// up in the same golden record need no decision and are skipped.
func (s *Store) ListReviews(ctx context.Context, entityType string, limit int) ([]ReviewItem, error) {
	rows, err := s.pool.Query(ctx, `SELECT r.id, r.score,
			a.id, a.source, a.source_id, a.attributes, a.source_updated_at,
			b.id, b.source, b.source_id, b.attributes, b.source_updated_at
		FROM match_reviews r
		JOIN source_records a ON a.id = r.a_id
		JOIN source_records b ON b.id = r.b_id
		WHERE r.entity_type = $1 AND r.status = 'pending' AND a.golden_id <> b.golden_id
		ORDER BY r.score DESC, r.id LIMIT $2`, entityType, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ReviewItem, error) {
		var i ReviewItem
		err := row.Scan(&i.ID, &i.Score,
			&i.A.ID, &i.A.Source, &i.A.SourceID, &i.A.Attributes, &i.A.UpdatedAt,
			&i.B.ID, &i.B.Source, &i.B.SourceID, &i.B.Attributes, &i.B.UpdatedAt)
		return i, err
	})
}
