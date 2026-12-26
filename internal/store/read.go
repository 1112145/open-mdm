package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-mdm/internal/match"
	"github.com/1112145/open-mdm/internal/model"
)

type SourceRecord struct {
	ID         int64             `json:"id"`
	Source     string            `json:"source"`
	SourceID   string            `json:"source_id"`
	Attributes map[string]string `json:"attributes"`
	Issues     map[string]string `json:"issues"`
	UpdatedAt  time.Time         `json:"updated_at"`
}

type Golden struct {
	ID         string            `json:"id"`
	EntityType string            `json:"entity_type"`
	Attributes map[string]string `json:"attributes"`
	// Provenance names the source record behind each value; 0 is a person.
	Provenance map[string]int64 `json:"provenance"`
	Version    int              `json:"version"`
	UpdatedAt  time.Time        `json:"updated_at"`
	Sources    int              `json:"source_count"`
}

type Change struct {
	Version    int               `json:"version"`
	Attributes map[string]string `json:"attributes"`
	Reason     string            `json:"reason"`
	Actor      string            `json:"actor"`
	ChangedAt  time.Time         `json:"changed_at"`
}

type Correction struct {
	Attribute string    `json:"attribute"`
	Actor     string    `json:"actor"`
	CreatedAt time.Time `json:"created_at"`
}

// LinkView is one link seen from a golden record. Incoming links point at it.
type LinkView struct {
	Type       string `json:"type"`
	Incoming   bool   `json:"incoming"`
	EntityType string `json:"entity_type"`
	Source     string `json:"source"`
	SourceID   string `json:"source_id"`
	GoldenID   string `json:"golden_id"` // empty until the target arrives
	Name       string `json:"name"`
}

type GoldenDetail struct {
	Golden
	Records     []SourceRecord `json:"records"`
	Corrections []Correction   `json:"corrections"`
	Links       []LinkView     `json:"links"`
	History     []Change       `json:"history"`
}

type ReviewItem struct {
	ID    int64        `json:"id"`
	Score float64      `json:"score"`
	A     SourceRecord `json:"a"`
	B     SourceRecord `json:"b"`
	Parts []match.Part `json:"parts"`
}

const (
	goldenColumns = `g.id::text, g.entity_type, g.attributes, g.provenance, g.version, g.updated_at,
	(SELECT count(*) FROM source_records s WHERE s.golden_id = g.id)`
	live = `g.merged_into IS NULL AND g.retired_at IS NULL`
)

func scanGolden(row pgx.CollectableRow) (Golden, error) {
	var g Golden
	err := row.Scan(&g.ID, &g.EntityType, &g.Attributes, &g.Provenance, &g.Version, &g.UpdatedAt, &g.Sources)
	return g, err
}

// ListGolden pages by id: pass the last id seen as after ("" for the start).
func (s *Store) ListGolden(ctx context.Context, entityType, query, after string, limit int) ([]Golden, error) {
	if after == "" {
		after = "00000000-0000-0000-0000-000000000000"
	}
	folded := match.Fold(query)
	if folded == "" {
		rows, err := s.pool.Query(ctx, `SELECT `+goldenColumns+` FROM golden_records g
			WHERE g.entity_type = $1 AND `+live+` AND g.id > $2::uuid ORDER BY g.id LIMIT $3`, entityType, after, limit)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, scanGolden)
	}
	// Folding leaves only letters, digits and spaces, so no LIKE wildcards
	// survive. One pattern per word lets the index narrow by all of them.
	args := []any{entityType, after, limit}
	where := ""
	for _, word := range strings.Fields(folded) {
		args = append(args, "%"+word+"%")
		where += fmt.Sprintf(" AND g.search_text LIKE $%d", len(args))
	}
	rows, err := s.pool.Query(ctx, `SELECT `+goldenColumns+` FROM golden_records g
		WHERE g.entity_type = $1 AND `+live+` AND g.id > $2::uuid`+where+` ORDER BY g.id LIMIT $3`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanGolden)
}

// Lookup finds golden records by a source id, or by an exact attribute value
// after normalizing. Only attributes used for blocking can be looked up.
func (s *Store) Lookup(ctx context.Context, entityType, source, sourceID, attribute, value string) ([]Golden, error) {
	var rows pgx.Rows
	var err error
	if attribute == "" {
		rows, err = s.pool.Query(ctx, `SELECT `+goldenColumns+` FROM golden_records g WHERE g.id =
			(SELECT golden_id FROM source_records WHERE entity_type = $1 AND source = $2 AND source_id = $3)`, entityType, source, sourceID)
	} else {
		m, merr := s.Model(ctx, entityType)
		if merr != nil {
			return nil, merr
		}
		a, ok := m.Attribute(attribute)
		blocked := false
		for _, b := range m.Matching.Blocking {
			blocked = blocked || b == attribute
		}
		if !ok || !blocked {
			return nil, fmt.Errorf("%w: %q is not a lookup attribute", ErrInvalid, attribute)
		}
		key := match.Key(m, attribute, match.Normalize(a, m.CountryCode, value))
		rows, err = s.pool.Query(ctx, `SELECT `+goldenColumns+` FROM golden_records g WHERE g.entity_type = $2 AND g.id = ANY(ARRAY(
			SELECT s.golden_id FROM match_keys k JOIN source_records s ON s.id = k.source_record_id WHERE k.key = $1 LIMIT 200))`, key, entityType)
	}
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanGolden)
}

const sourceColumns = `id, source, source_id, attributes, issues, source_updated_at`

func scanSource(row pgx.CollectableRow) (SourceRecord, error) {
	var r SourceRecord
	err := row.Scan(&r.ID, &r.Source, &r.SourceID, &r.Attributes, &r.Issues, &r.UpdatedAt)
	return r, err
}

// GetGolden returns one record. The id of an absorbed record leads to its survivor.
func (s *Store) GetGolden(ctx context.Context, id string) (*GoldenDetail, error) {
	d := &GoldenDetail{}
	// One snapshot, so that values and sources belong together.
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `WITH RECURSIVE chain AS (
				SELECT id, merged_into FROM golden_records WHERE id = $1::uuid
				UNION ALL
				SELECT g.id, g.merged_into FROM golden_records g JOIN chain c ON g.id = c.merged_into)
			SELECT `+goldenColumns+` FROM golden_records g JOIN chain c ON c.id = g.id WHERE `+live, id)
		if err != nil {
			return err
		}
		if d.Golden, err = pgx.CollectExactlyOneRow(rows, scanGolden); err != nil {
			return missing(err)
		}
		if rows, err = tx.Query(ctx, `SELECT `+sourceColumns+` FROM source_records WHERE golden_id = $1::uuid ORDER BY id`, d.ID); err != nil {
			return err
		}
		if d.Records, err = pgx.CollectRows(rows, scanSource); err != nil {
			return err
		}
		if rows, err = tx.Query(ctx, `SELECT attribute, actor, created_at FROM golden_overrides WHERE golden_id = $1::uuid ORDER BY 1`, d.ID); err != nil {
			return err
		}
		if d.Corrections, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Correction]); err != nil {
			return err
		}
		if d.Links, err = s.links(ctx, tx, d.EntityType, d.ID); err != nil {
			return err
		}
		if rows, err = tx.Query(ctx, `SELECT version, attributes, reason, actor, changed_at
			FROM golden_history WHERE golden_id = $1::uuid ORDER BY version DESC LIMIT 50`, d.ID); err != nil {
			return err
		}
		d.History, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Change])
		return err
	})
	if err != nil {
		return nil, err
	}
	return d, nil
}

func (s *Store) links(ctx context.Context, q querier, entityType, goldenID string) ([]LinkView, error) {
	rows, err := q.Query(ctx, `SELECT DISTINCT * FROM (
		SELECT l.type, false, l.to_type, l.to_source, l.to_source_id, coalesce(g.id::text, ''), g.attributes
		FROM source_records s JOIN record_links l ON l.from_id = s.id
		LEFT JOIN source_records t ON t.entity_type = l.to_type AND t.source = l.to_source AND t.source_id = l.to_source_id
		LEFT JOIN golden_records g ON g.id = t.golden_id
		WHERE s.golden_id = $1::uuid
		UNION ALL
		SELECT l.type, true, f.entity_type, f.source, f.source_id, g.id::text, g.attributes
		FROM source_records s JOIN record_links l ON l.to_type = $2 AND l.to_source = s.source AND l.to_source_id = s.source_id
		JOIN source_records f ON f.id = l.from_id JOIN golden_records g ON g.id = f.golden_id
		WHERE s.golden_id = $1::uuid) x ORDER BY 2, 1, 3, 4, 5 LIMIT 500`, goldenID, entityType)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (LinkView, error) {
		var l LinkView
		var attrs map[string]string
		if err := row.Scan(&l.Type, &l.Incoming, &l.EntityType, &l.Source, &l.SourceID, &l.GoldenID, &attrs); err != nil {
			return l, err
		}
		l.Name = attrs["name"]
		return l, nil
	})
	if err != nil {
		return nil, err
	}
	// Several sources of one record may state the same link.
	seen := map[[3]string]bool{}
	kept := out[:0]
	for _, l := range out {
		k := [3]string{l.Type, fmt.Sprint(l.Incoming), l.GoldenID}
		if l.GoldenID != "" && seen[k] {
			continue
		}
		seen[k] = true
		if l.Name == "" && l.GoldenID != "" {
			l.Name = s.title(ctx, l.EntityType, l.GoldenID)
		}
		kept = append(kept, l)
	}
	return kept, nil
}

// title falls back to the first attribute of a domain without a "name".
func (s *Store) title(ctx context.Context, entityType, goldenID string) string {
	m, err := s.Model(ctx, entityType)
	if err != nil {
		return ""
	}
	var v *string
	_ = s.pool.QueryRow(ctx, `SELECT attributes->>$2 FROM golden_records WHERE id = $1::uuid`, goldenID, m.Attributes[0].Name).Scan(&v)
	if v == nil {
		return ""
	}
	return *v
}

// ListReviews returns pending pairs, strongest first. Pairs that already ended
// up in the same golden record need no decision and are skipped.
func (s *Store) ListReviews(ctx context.Context, entityType string, limit int) ([]ReviewItem, error) {
	m, err := s.Model(ctx, entityType)
	if err != nil {
		return nil, err
	}
	codes, err := loadCodes(ctx, s.pool, m)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT r.id, r.score,
			a.id, a.source, a.source_id, a.attributes, a.issues, a.source_updated_at,
			b.id, b.source, b.source_id, b.attributes, b.issues, b.source_updated_at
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
			&i.A.ID, &i.A.Source, &i.A.SourceID, &i.A.Attributes, &i.A.Issues, &i.A.UpdatedAt,
			&i.B.ID, &i.B.Source, &i.B.SourceID, &i.B.Attributes, &i.B.Issues, &i.B.UpdatedAt)
		_, _, i.Parts = match.Explain(m, prepareRaw(m, codes, &i.A), prepareRaw(m, codes, &i.B))
		return i, err
	})
}

func prepareRaw(m *model.Model, codes *codeTable, r *SourceRecord) match.Prepared {
	clean, _ := m.Clean(r.Source, r.Attributes, codes)
	return match.Prepare(m, clean)
}

type AuditEntry struct {
	ID         int64           `json:"id"`
	At         time.Time       `json:"at"`
	Actor      string          `json:"actor"`
	Action     string          `json:"action"`
	EntityType string          `json:"entity_type"`
	GoldenID   string          `json:"golden_id"`
	Details    json.RawMessage `json:"details"`
}

const auditColumns = `id, at, actor, action, coalesce(entity_type, ''), coalesce(golden_id::text, ''), details`

// ListAudit returns entries newest first. Pass the last id seen as before.
func (s *Store) ListAudit(ctx context.Context, before int64, limit int) ([]AuditEntry, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+auditColumns+` FROM audit_log
		WHERE $1 = 0 OR id < $1 ORDER BY id DESC LIMIT $2`, before, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[AuditEntry])
}

// Export gathers everything held about one golden record.
type Export struct {
	*GoldenDetail
	History []Change     `json:"history"`
	Former  []Change     `json:"history_of_merged_records"`
	Audit   []AuditEntry `json:"audit"`
}

func (s *Store) Export(ctx context.Context, id, actor string) (*Export, error) {
	d, err := s.GetGolden(ctx, id)
	if err != nil {
		return nil, err
	}
	e := &Export{GoldenDetail: d}
	const columns = `SELECT h.version, h.attributes, h.reason, h.actor, h.changed_at FROM golden_history h `
	rows, err := s.pool.Query(ctx, columns+`WHERE h.golden_id = $1::uuid ORDER BY h.version`, d.ID)
	if err != nil {
		return nil, err
	}
	if e.History, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Change]); err != nil {
		return nil, err
	}
	const absorbed = `WITH RECURSIVE gone AS (SELECT id FROM golden_records WHERE merged_into = $1::uuid UNION
		SELECT g.id FROM golden_records g JOIN gone ON g.merged_into = gone.id) `
	if rows, err = s.pool.Query(ctx, absorbed+columns+`JOIN gone ON gone.id = h.golden_id ORDER BY h.changed_at`, d.ID); err != nil {
		return nil, err
	}
	if e.Former, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Change]); err != nil {
		return nil, err
	}
	if rows, err = s.pool.Query(ctx, `SELECT `+auditColumns+` FROM audit_log WHERE golden_id = $1::uuid ORDER BY id`, d.ID); err != nil {
		return nil, err
	}
	if e.Audit, err = pgx.CollectRows(rows, pgx.RowToStructByPos[AuditEntry]); err != nil {
		return nil, err
	}
	return e, audit(ctx, s.pool, actor, "export", d.EntityType, d.ID, nil)
}
