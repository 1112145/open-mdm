package store

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/1112145/open-mdm/internal/match"
	"github.com/1112145/open-mdm/internal/model"
)

// member is a source record as the matcher sees it.
type member struct {
	id        int64
	source    string
	clean     map[string]string
	updatedAt time.Time
	cluster   *cluster
	moved     bool // golden_id must be written
}

type override struct {
	value, actor string
	createdAt    time.Time
}

// cluster is a golden record with everything that decides its values.
type cluster struct {
	id         string
	isNew      bool // not in the database yet
	version    int
	createdAt  time.Time
	attrs      map[string]string
	provenance map[string]int64
	members    map[int64]*member
	overrides  map[string]override
	into       *cluster // set when merged away
	movedOver  bool     // overrides must be rewritten
	reason     string   // non-empty when the record may have changed
}

// work is one transaction's view of the golden records it touches. Every
// change goes through it, so history and the change feed are never missed.
type work struct {
	tx       pgx.Tx
	m        *model.Model
	actor    string
	now      time.Time
	clusters map[string]*cluster
	members  map[int64]*member
	rejected map[int64]map[int64]bool
	order    []*cluster // in the order they were loaded or created
}

// run executes fn in a transaction. Writers of one domain normally share it;
// exclusive keeps everyone else out, which bulk loading needs.
func (s *Store) run(ctx context.Context, entityType, actor string, exclusive bool, fn func(*work) error) error {
	lock := `SELECT pg_advisory_xact_lock_shared(727002, hashtext($1))`
	if exclusive {
		lock = `SELECT pg_advisory_xact_lock(727002, hashtext($1))`
	}
	for attempt := 1; ; attempt++ {
		err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, lock, entityType); err != nil {
				return err
			}
			// Every query of a writer looks rows up by key. While tables are new
			// and have no statistics, the planner would scan them whole instead.
			if _, err := tx.Exec(ctx, `SET LOCAL enable_seqscan = off`); err != nil {
				return err
			}
			m, err := s.model(ctx, tx, entityType)
			if err != nil {
				return err
			}
			return fn(newWork(tx, m, actor))
		})
		// Two writers can still wait for each other's golden records. PostgreSQL
		// cancels one of them, and it starts over.
		var pg *pgconn.PgError
		if attempt < 10 && errors.As(err, &pg) && pg.Code == "40P01" {
			continue
		}
		return err
	}
}

func newWork(tx pgx.Tx, m *model.Model, actor string) *work {
	return &work{tx: tx, m: m, actor: actor, now: time.Now().Truncate(time.Microsecond),
		clusters: map[string]*cluster{}, members: map[int64]*member{}, rejected: map[int64]map[int64]bool{}}
}

func (w *work) add(c *cluster) {
	w.clusters[c.id] = c
	w.order = append(w.order, c)
}

func (w *work) create() *cluster {
	c := &cluster{id: newID(w.now), isNew: true, createdAt: w.now, members: map[int64]*member{}, overrides: map[string]override{}}
	w.add(c)
	return c
}

// load locks the golden records of the given source records and reads them. A
// record may move to another golden record while we wait for the lock, so it
// looks again until nothing is missing.
func (w *work) load(ctx context.Context, sourceRecordIDs []int64) error {
	for {
		rows, err := w.tx.Query(ctx, `SELECT DISTINCT golden_id::text FROM source_records WHERE id = ANY($1)`, sourceRecordIDs)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		ids = slices.DeleteFunc(ids, func(id string) bool { return w.clusters[id] != nil })
		if len(ids) == 0 {
			return nil
		}
		if err := w.loadGolden(ctx, ids); err != nil {
			return err
		}
	}
}

func (w *work) loadGolden(ctx context.Context, ids []string) error {
	rows, err := w.tx.Query(ctx, `SELECT id::text, version, created_at, attributes, provenance
		FROM golden_records WHERE id = ANY($1::uuid[]) AND entity_type = $2 ORDER BY id FOR UPDATE`, ids, w.m.Name)
	if err != nil {
		return err
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*cluster, error) {
		c := &cluster{members: map[int64]*member{}, overrides: map[string]override{}}
		return c, row.Scan(&c.id, &c.version, &c.createdAt, &c.attrs, &c.provenance)
	})
	if err != nil {
		return err
	}
	for _, c := range found {
		w.add(c)
	}
	rows, err = w.tx.Query(ctx, `SELECT id, source, clean, source_updated_at, golden_id::text
		FROM source_records WHERE golden_id = ANY($1::uuid[]) ORDER BY id`, ids)
	if err != nil {
		return err
	}
	var goldenID string
	var memberIDs []int64
	mb := member{}
	if _, err := pgx.ForEachRow(rows, []any{&mb.id, &mb.source, &mb.clean, &mb.updatedAt, &goldenID}, func() error {
		c := mb
		c.cluster = w.clusters[goldenID]
		c.cluster.members[c.id] = &c
		w.members[c.id] = &c
		memberIDs = append(memberIDs, c.id)
		mb = member{}
		return nil
	}); err != nil {
		return err
	}
	rows, err = w.tx.Query(ctx, `SELECT golden_id::text, attribute, value, actor, created_at
		FROM golden_overrides WHERE golden_id = ANY($1::uuid[])`, ids)
	if err != nil {
		return err
	}
	var attribute string
	var o override
	if _, err := pgx.ForEachRow(rows, []any{&goldenID, &attribute, &o.value, &o.actor, &o.createdAt}, func() error {
		w.clusters[goldenID].overrides[attribute] = o
		return nil
	}); err != nil {
		return err
	}
	return w.loadRejected(ctx, memberIDs)
}

func (w *work) loadRejected(ctx context.Context, ids []int64) error {
	rows, err := w.tx.Query(ctx, `SELECT a_id, b_id FROM match_reviews WHERE status = 'rejected' AND a_id = ANY($1)
		UNION SELECT a_id, b_id FROM match_reviews WHERE status = 'rejected' AND b_id = ANY($1)`, ids)
	if err != nil {
		return err
	}
	var a, b int64
	_, err = pgx.ForEachRow(rows, []any{&a, &b}, func() error {
		w.reject(a, b)
		return nil
	})
	return err
}

func (w *work) reject(a, b int64) {
	for _, p := range [][2]int64{{a, b}, {b, a}} {
		if w.rejected[p[0]] == nil {
			w.rejected[p[0]] = map[int64]bool{}
		}
		w.rejected[p[0]][p[1]] = true
	}
}

// join puts two source records, and everything already merged with them, under
// one golden record. It returns false when a person has kept any pair apart
// that the merge would join.
func (w *work) join(a, b *member, reason string) bool {
	x, y := a.cluster, b.cluster
	if x == y {
		return true
	}
	small, large := x, y
	if len(small.members) > len(large.members) {
		small, large = large, small
	}
	for id := range small.members {
		for other := range w.rejected[id] {
			if large.members[other] != nil {
				return false
			}
		}
	}
	// The older published record survives, so ids held elsewhere stay stable.
	if cmp.Or(compareBool(x.version == 0, y.version == 0), x.createdAt.Compare(y.createdAt), strings.Compare(x.id, y.id)) > 0 {
		x, y = y, x
	}
	for id, mb := range y.members {
		mb.cluster, mb.moved = x, true
		x.members[id] = mb
	}
	for name, o := range y.overrides {
		if _, taken := x.overrides[name]; !taken {
			x.overrides[name] = o
			x.movedOver = true
		}
	}
	y.members, y.into = map[int64]*member{}, x
	x.reason, y.reason = reason, reason
	return true
}

func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case b:
		return -1
	}
	return 1
}

// survive picks each golden value: a person's correction first, then the best
// source. A provenance of 0 means a person entered the value.
func (w *work) survive(c *cluster) (map[string]string, map[string]int64) {
	attrs, provenance := map[string]string{}, map[string]int64{}
	rank := func(source string) int {
		if i := slices.Index(w.m.SourcePriority, source); i >= 0 {
			return i
		}
		return len(w.m.SourcePriority)
	}
	for i := range w.m.Attributes {
		a := &w.m.Attributes[i]
		if o, ok := c.overrides[a.Name]; ok {
			attrs[a.Name], provenance[a.Name] = o.value, 0
			continue
		}
		var best *member
		for _, mb := range c.members {
			if mb.clean[a.Name] == "" {
				continue
			}
			if best == nil {
				best = mb
				continue
			}
			byRank := 0
			if a.Survivorship == "source_priority" {
				byRank = cmp.Compare(rank(mb.source), rank(best.source))
			}
			if cmp.Or(byRank, best.updatedAt.Compare(mb.updatedAt), cmp.Compare(mb.id, best.id)) < 0 {
				best = mb
			}
		}
		if best != nil {
			attrs[a.Name], provenance[a.Name] = best.clean[a.Name], best.id
		}
	}
	return attrs, provenance
}

func searchText(m *model.Model, attrs map[string]string) string {
	words := make([]string, 0, len(attrs))
	for i := range m.Attributes {
		if v := attrs[m.Attributes[i].Name]; v != "" {
			words = append(words, match.Fold(v))
		}
	}
	return strings.Join(words, " ")
}

type goldenRow struct {
	c      *cluster
	kind   string
	into   *string
	reason string
}

// save writes every golden record that changed, with its history and events.
func (w *work) save(ctx context.Context) error {
	var created, updated, gone []goldenRow
	for _, c := range w.order {
		switch {
		case c.into != nil:
			if !c.isNew {
				root := c.into
				for root.into != nil {
					root = root.into
				}
				gone = append(gone, goldenRow{c: c, kind: "merged", into: &root.id})
			}
		case len(c.members) == 0:
			if !c.isNew {
				gone = append(gone, goldenRow{c: c, kind: "deleted"})
			}
		case c.isNew || c.reason != "":
			attrs, provenance := w.survive(c)
			if !c.isNew && maps.Equal(attrs, c.attrs) && maps.Equal(provenance, c.provenance) {
				continue
			}
			c.attrs, c.provenance = attrs, provenance
			c.version++
			r := goldenRow{c: c, kind: "updated", reason: c.reason}
			if c.isNew {
				r.kind = "created"
				created = append(created, r)
			} else {
				updated = append(updated, r)
			}
		}
	}

	if len(created) > 0 {
		if _, err := w.tx.CopyFrom(ctx, pgx.Identifier{"golden_records"},
			[]string{"id", "entity_type", "attributes", "provenance", "search_text", "version", "created_at", "updated_at"},
			pgx.CopyFromSlice(len(created), func(i int) ([]any, error) {
				c := created[i].c
				return []any{c.id, w.m.Name, c.attrs, c.provenance, searchText(w.m, c.attrs), c.version, c.createdAt, w.now}, nil
			})); err != nil {
			return err
		}
	}
	if len(updated) > 0 {
		ids, attrs, prov, text, versions := make([]string, len(updated)), make([]map[string]string, len(updated)),
			make([]map[string]int64, len(updated)), make([]string, len(updated)), make([]int, len(updated))
		for i, r := range updated {
			ids[i], attrs[i], prov[i], text[i], versions[i] = r.c.id, r.c.attrs, r.c.provenance, searchText(w.m, r.c.attrs), r.c.version
		}
		if _, err := w.tx.Exec(ctx, `UPDATE golden_records g SET attributes = u.a, provenance = u.p, search_text = u.t,
				version = u.v, updated_at = $6
			FROM unnest($1::uuid[], $2::jsonb[], $3::jsonb[], $4::text[], $5::int[]) u(id, a, p, t, v) WHERE g.id = u.id`,
			ids, attrs, prov, text, versions, w.now); err != nil {
			return err
		}
	}
	if err := w.saveMoves(ctx); err != nil {
		return err
	}
	if len(gone) > 0 {
		ids, into := make([]string, len(gone)), make([]*string, len(gone))
		for i, r := range gone {
			ids[i], into[i] = r.c.id, r.into
		}
		// The values live on in the surviving record; keep no copy here.
		if _, err := w.tx.Exec(ctx, `UPDATE golden_records g SET merged_into = u.m,
				retired_at = CASE WHEN u.m IS NULL THEN $3::timestamptz END,
				attributes = '{}', provenance = '{}', search_text = '', updated_at = $3
			FROM unnest($1::uuid[], $2::uuid[]) u(id, m) WHERE g.id = u.id`, ids, into, w.now); err != nil {
			return err
		}
		if _, err := w.tx.Exec(ctx, `DELETE FROM golden_overrides WHERE golden_id = ANY($1::uuid[])`, ids); err != nil {
			return err
		}
	}

	published := slices.Concat(created, updated)
	if len(published) > 0 {
		if _, err := w.tx.CopyFrom(ctx, pgx.Identifier{"golden_history"},
			[]string{"golden_id", "version", "attributes", "provenance", "reason", "actor", "changed_at"},
			pgx.CopyFromSlice(len(published), func(i int) ([]any, error) {
				r := published[i]
				return []any{r.c.id, r.c.version, r.c.attrs, r.c.provenance, cmp.Or(r.reason, "created"), w.actor, w.now}, nil
			})); err != nil {
			return err
		}
	}
	defer w.settle()
	events := slices.Concat(published, gone)
	if len(events) > 0 {
		if _, err := w.tx.CopyFrom(ctx, pgx.Identifier{"changes"},
			[]string{"entity_type", "golden_id", "version", "kind", "merged_into", "at"},
			pgx.CopyFromSlice(len(events), func(i int) ([]any, error) {
				r := events[i]
				var into any
				if r.into != nil {
					into = *r.into
				}
				return []any{w.m.Name, r.c.id, r.c.version, r.kind, into, w.now}, nil
			})); err != nil {
			return err
		}
	}
	return nil
}

// settle marks everything as written, so that the work can go on.
func (w *work) settle() {
	w.order = slices.DeleteFunc(w.order, func(c *cluster) bool { return c.into != nil || len(c.members) == 0 })
	for _, c := range w.order {
		c.isNew, c.movedOver, c.reason = false, false, ""
	}
	for _, mb := range w.members {
		mb.moved = false
	}
}

func (w *work) saveMoves(ctx context.Context) error {
	var ids []int64
	var golden []string
	for id, mb := range w.members {
		if mb.moved {
			ids, golden = append(ids, id), append(golden, mb.cluster.id)
		}
	}
	if len(ids) > 0 {
		if _, err := w.tx.Exec(ctx, `UPDATE source_records s SET golden_id = u.g
			FROM unnest($1::bigint[], $2::uuid[]) u(id, g) WHERE s.id = u.id`, ids, golden); err != nil {
			return err
		}
	}
	for _, c := range w.order {
		if !c.movedOver || c.into != nil {
			continue
		}
		if _, err := w.tx.Exec(ctx, `DELETE FROM golden_overrides WHERE golden_id = $1::uuid`, c.id); err != nil {
			return err
		}
		for name, o := range c.overrides {
			if _, err := w.tx.Exec(ctx, `INSERT INTO golden_overrides (golden_id, attribute, value, actor, created_at)
				VALUES ($1::uuid, $2, $3, $4, $5)`, c.id, name, o.value, o.actor, o.createdAt); err != nil {
				return err
			}
		}
	}
	return nil
}
