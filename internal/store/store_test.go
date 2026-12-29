package store

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/1112145/open-mdm/internal/model"
	"github.com/1112145/open-mdm/internal/testdb"
	"github.com/1112145/open-mdm/models"
)

func open(t testing.TB) *Store {
	t.Helper()
	url := testdb.URL(t)
	seed, err := model.Load(models.FS)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(t.Context(), url, seed)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func rec(source, id string, kv ...string) Input {
	a := map[string]string{}
	for i := 0; i < len(kv); i += 2 {
		a[kv[i]] = kv[i+1]
	}
	return Input{Source: source, SourceID: id, Attributes: a}
}

// random makes records with many duplicates, typos and shared contacts.
func random(r *rand.Rand, n int) []Input {
	names := strings.Fields("An Binh Cuong Dung Ha Hoa Lan Long Mai Nam Phuc Quan Son Trang Tu")
	pick := func() string { return names[r.IntN(len(names))] }
	out := make([]Input, 0, n)
	for i := range n {
		person := r.IntN(n / 3)
		p := rand.New(rand.NewPCG(uint64(person), 7))
		name := fmt.Sprintf("%s %s %s", names[p.IntN(15)], names[p.IntN(15)], names[p.IntN(15)])
		email := fmt.Sprintf("person%d@example.com", person*37)
		phone := fmt.Sprintf("09%08d", p.IntN(1e8))
		switch r.IntN(6) {
		case 0:
			name = pick() + " " + name
		case 1:
			email = ""
		case 2:
			phone = phone[:9] + fmt.Sprint(r.IntN(10))
		case 3:
			phone = "0911111111"
		}
		id := fmt.Sprint(i)
		if r.IntN(10) == 0 {
			id = fmt.Sprint(r.IntN(i + 1)) // an update of an earlier record
		}
		in := rec([]string{"crm", "erp", "web"}[r.IntN(3)], id, "name", name, "email", email, "phone", phone)
		in.UpdatedAt = time.Unix(int64(1_700_000_000+i), 0)
		out = append(out, in)
	}
	return out
}

func load(t testing.TB, s *Store, in []Input, size int) {
	t.Helper()
	for c := range slices.Chunk(in, size) {
		if _, err := s.Ingest(t.Context(), "customer", "test", c); err != nil {
			t.Fatal(err)
		}
	}
}

// state describes groups, golden values and reviews without generated ids.
func state(t testing.TB, s *Store) string {
	t.Helper()
	rows, err := s.pool.Query(t.Context(), `
		SELECT 'group ' || string_agg(s.source || '/' || s.source_id, ' ' ORDER BY s.source, s.source_id) || ' ' || g.attributes::text
		FROM source_records s JOIN golden_records g ON g.id = s.golden_id AND g.merged_into IS NULL GROUP BY g.id
		UNION ALL SELECT 'review ' || least(x, y) || ' ' || greatest(x, y) || ' ' || round(score::numeric, 6) || ' ' || status FROM (
			SELECT a.source || '/' || a.source_id x, b.source || '/' || b.source_id y, score, status
			FROM match_reviews r JOIN source_records a ON a.id = a_id JOIN source_records b ON b.id = b_id
			WHERE a.golden_id <> b.golden_id) r`)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for rows.Next() {
		var l string
		if err := rows.Scan(&l); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, l)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	slices.Sort(lines)
	return strings.Join(lines, "\n")
}

// check verifies rules that must hold after any sequence of operations.
func check(t testing.TB, s *Store) {
	t.Helper()
	for name, sql := range map[string]string{
		"live golden record without sources": `SELECT count(*) FROM golden_records g WHERE merged_into IS NULL AND retired_at IS NULL
			AND NOT EXISTS (SELECT 1 FROM source_records WHERE golden_id = g.id)`,
		"source under a merged or retired record": `SELECT count(*) FROM source_records s JOIN golden_records g ON g.id = s.golden_id
			WHERE g.merged_into IS NOT NULL OR g.retired_at IS NOT NULL`,
		"history that differs from the record": `SELECT count(*) FROM golden_records g LEFT JOIN golden_history h ON h.golden_id = g.id AND h.version = g.version
			WHERE g.merged_into IS NULL AND g.retired_at IS NULL AND h.attributes IS DISTINCT FROM g.attributes`,
		"rejected pair in one group": `SELECT count(*) FROM match_reviews r JOIN source_records a ON a.id = a_id JOIN source_records b ON b.id = b_id
			WHERE status = 'rejected' AND a.golden_id = b.golden_id`,
		"wrong match keys": `SELECT count(*) FROM (SELECT id, k FROM source_records, unnest(keys) k) s
			FULL JOIN match_keys m ON m.source_record_id = s.id AND m.key = s.k WHERE m.key IS NULL OR s.id IS NULL`,
		"golden record without events": `SELECT count(*) FROM golden_records g WHERE version <> (SELECT count(*) FROM changes c
			WHERE c.golden_id = g.id AND kind IN ('created', 'updated'))`,
	} {
		var n int
		if err := s.pool.QueryRow(t.Context(), sql).Scan(&n); err != nil {
			t.Fatal(name, err)
		}
		if n != 0 {
			t.Errorf("%s: %d", name, n)
		}
	}
}

func TestBatchEqualsOneByOne(t *testing.T) {
	for seed := range uint64(4) {
		in := random(rand.New(rand.NewPCG(seed, 1)), 400)
		one, batch := open(t), open(t)
		load(t, one, in, 1)
		load(t, batch, in, 150)
		check(t, one)
		check(t, batch)
		a, b := state(t, one), state(t, batch)
		if a != b {
			t.Fatalf("seed %d: results differ\none by one:\n%s\n\nin batches:\n%s", seed, diff(a, b), diff(b, a))
		}
		if !strings.Contains(a, "review ") || strings.Count(a, "group ") > 390 {
			t.Fatal("the test data has too few duplicates to prove anything")
		}
	}
}

func diff(a, b string) string {
	other := strings.Split(b, "\n")
	return strings.Join(slices.DeleteFunc(strings.Split(a, "\n"), func(l string) bool { return slices.Contains(other, l) }), "\n")
}

// Writers, stewards and deletes all at once must leave a consistent state.
func TestConcurrentWriters(t *testing.T) {
	s := open(t)
	in := random(rand.New(rand.NewPCG(9, 9)), 600)
	load(t, s, in[:200], 100)
	var wg sync.WaitGroup
	run := func(fn func() error) {
		wg.Go(func() {
			if err := fn(); err != nil {
				t.Error(err)
			}
		})
	}
	for w := range 6 {
		run(func() error {
			for i := 200 + w; i < len(in); i += 6 {
				if _, err := s.Ingest(t.Context(), "customer", "test", in[i:i+1]); err != nil {
					return err
				}
			}
			return nil
		})
	}
	run(func() error {
		for range 40 {
			items, err := s.ListReviews(t.Context(), "customer", 5)
			if err != nil {
				return err
			}
			for i, r := range items {
				if err := s.Decide(t.Context(), r.ID, i%2 == 0, "steward"); err != nil && !isExpected(err) {
					return err
				}
			}
		}
		return nil
	})
	run(func() error {
		for id := int64(1); id < 200; id += 5 {
			if _, err := s.Split(t.Context(), id, "steward"); err != nil && !isExpected(err) {
				return err
			}
			if err := s.DeleteSource(t.Context(), id+1, "admin"); err != nil && !isExpected(err) {
				return err
			}
		}
		return nil
	})
	run(func() error {
		_, err := s.Ingest(t.Context(), "customer", "test", in[:150])
		return err
	})
	wg.Wait()
	check(t, s)
}

func TestWritersWithoutSharedKeysDoNotWait(t *testing.T) {
	s := open(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	err := s.run(ctx, "customer", "test", false, func(w *work) error {
		if _, err := w.ingest(ctx, []Input{rec("crm", "1", "name", "Tran Binh", "phone", "0901234567")}, false); err != nil {
			return err
		}
		// This one commits while the first is still open.
		_, err := s.Ingest(ctx, "customer", "test", []Input{rec("crm", "2", "name", "Le Nam", "phone", "0987654321")})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestFeedMissesNothing(t *testing.T) {
	s := open(t)
	in := random(rand.New(rand.NewPCG(3, 3)), 300)
	done := make(chan struct{})
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Go(func() {
			for i := w; i < len(in); i += 4 {
				if _, err := s.Ingest(t.Context(), "customer", "test", in[i:i+1]); err != nil {
					t.Error(err)
				}
			}
		})
	}
	go func() { wg.Wait(); close(done) }()
	last, seen, final := int64(0), 0, false
	latest := map[string]Event{}
	for {
		events, err := s.Changes(t.Context(), "customer", last, 20)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range events {
			if e.Position <= last {
				t.Fatalf("position %d after %d", e.Position, last)
			}
			last = e.Position
			seen++
			latest[e.GoldenID] = e
		}
		if len(events) == 0 {
			if final {
				break
			}
			select {
			case <-done:
				final = true
			default:
			}
		}
	}
	var total, live int
	if err := s.pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM changes),
		(SELECT count(*) FROM golden_records WHERE merged_into IS NULL AND retired_at IS NULL)`).Scan(&total, &live); err != nil {
		t.Fatal(err)
	}
	if seen != total {
		t.Errorf("read %d of %d events", seen, total)
	}
	open := 0
	for _, e := range latest {
		if e.Kind == "created" || e.Kind == "updated" {
			open++
		}
	}
	if open != live {
		t.Errorf("the feed leads to %d records, the database has %d", open, live)
	}
}

func TestJobResumesWithoutRepeating(t *testing.T) {
	s, plain := open(t), open(t)
	in := random(rand.New(rand.NewPCG(5, 5)), 300)
	in = append(in, rec("crm", "bad", "email", "no-name@example.com"))
	i := 0
	id, err := s.StartLoad(t.Context(), "customer", "test", "tester", func() (Row, bool, error) {
		if i == len(in) {
			return Row{}, false, nil
		}
		i++
		return Row{Line: int64(i), Record: in[i-1]}, true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// A canceled chunk leaves no trace.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, _ = s.WorkOnce(ctx)
	drain(t, s)
	drain(t, s)
	j, err := s.GetJob(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if j.Status != "done" || j.Total != 301 || j.Done != 300 || j.Bad != 1 {
		t.Errorf("unexpected job: %+v", j)
	}
	bad, err := s.BadRows(t.Context(), id, 0, 10)
	if err != nil || len(bad) != 1 || bad[0].Line != 301 {
		t.Errorf("bad rows: %+v, %v", bad, err)
	}
	load(t, plain, in[:300], 300)
	if a, b := state(t, s), state(t, plain); a != b {
		t.Errorf("a job and a direct load differ:\n%s\n\n%s", diff(a, b), diff(b, a))
	}
	check(t, s)
}

func drain(t testing.TB, s *Store) {
	t.Helper()
	for {
		busy, err := s.WorkOnce(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if !busy {
			return
		}
	}
}

func TestRematchChangesNothingUnderTheSameModel(t *testing.T) {
	s := open(t)
	load(t, s, random(rand.New(rand.NewPCG(8, 8)), 300), 300)
	before := state(t, s)
	m, err := s.Model(t.Context(), "customer")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveModel(t.Context(), m, 1, "admin"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveModel(t.Context(), m, 1, "admin"); err == nil {
		t.Error("saving over a newer version should fail")
	}
	drain(t, s)
	check(t, s)
	// Groups may only grow: records loaded early now also see later ones.
	if strings.Count(state(t, s), "group ") > strings.Count(before, "group ") {
		t.Error("a rematch split a group")
	}
}

func TestEraseLeavesNoValues(t *testing.T) {
	s := open(t)
	ctx := t.Context()
	secret := rec("crm", "1", "name", "Secret Person", "email", "secret@example.com", "phone", "0901234567", "address", "Secret Street")
	r, err := s.Ingest(ctx, "customer", "test", []Input{
		rec("web", "2", "name", "Secret Person", "email", "secret@example.com", "phone", "0901234567"), secret})
	if err != nil {
		t.Fatal(err)
	}
	if r[0].GoldenID != r[1].GoldenID {
		t.Fatal("expected a merge")
	}
	// The other record leaves and becomes someone else's.
	if _, err := s.Split(ctx, r[1].SourceRecordID, "steward"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Ingest(ctx, "customer", "test", []Input{rec("web", "2", "name", "Other", "email", "other@example.com", "phone", "0988888888")}); err != nil {
		t.Fatal(err)
	}
	other, err := s.GetGolden(ctx, r[0].GoldenID)
	if err != nil {
		t.Fatal(err)
	}
	var golden string
	if err := s.pool.QueryRow(ctx, `SELECT golden_id::text FROM source_records WHERE id = $1`, r[1].SourceRecordID).Scan(&golden); err != nil {
		t.Fatal(err)
	}
	if err := s.Erase(ctx, golden, "admin"); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"source_records", "golden_records", "golden_history", "audit_log", "golden_overrides", "job_rows"} {
		var n int
		if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM `+table+` t WHERE t::text ILIKE '%Secret Street%'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("%s still holds an erased value", table)
		}
	}
	if g, err := s.GetGolden(ctx, other.ID); err != nil || g.Attributes["name"] != "Other" {
		t.Errorf("the other person was damaged: %+v, %v", g, err)
	}
	check(t, s)
}

func isExpected(err error) bool {
	return errors.Is(err, ErrConflict) || errors.Is(err, ErrNotFound)
}

func TestUpgradeTranslatesBuiltInLabels(t *testing.T) {
	ctx, url := t.Context(), testdb.URL(t)
	seed, err := model.Load(models.FS)
	if err != nil {
		t.Fatal(err)
	}
	st, err := Open(ctx, url, seed)
	if err != nil {
		t.Fatal(err)
	}
	want, err := st.Model(ctx, "customer")
	if err != nil {
		t.Fatal(err)
	}
	// Put the database back to the version before labels had translations, with
	// one label that somebody changed.
	if _, err := st.pool.Exec(ctx, `UPDATE models SET definition = replace(regexp_replace(definition::text,
		', "labels": \{[^}]*\}|"labels": \{[^}]*\}, ', '', 'g'), '"Address"', '"Home"')::jsonb`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.pool.Exec(ctx, `DELETE FROM schema_migrations WHERE name = 'migrations/0003_labels.sql'`); err != nil {
		t.Fatal(err)
	}
	st.Close()
	if st, err = Open(ctx, url, seed); err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	got, err := st.Model(ctx, "customer")
	if err != nil {
		t.Fatal(err)
	}
	if got.Labels["vi"] != "Khách hàng" || got.Links[0].Labels["vi"] != want.Links[0].Labels["vi"] {
		t.Errorf("labels are %v and %v", got.Labels, got.Links[0].Labels)
	}
	for i, a := range got.Attributes {
		expect := want.Attributes[i].Labels["vi"]
		if a.Name == "address" {
			expect = ""
		}
		if a.Name != want.Attributes[i].Name || a.Labels["vi"] != expect {
			t.Errorf("attribute %d is %s with %v, want %s with %q", i, a.Name, a.Labels, want.Attributes[i].Name, expect)
		}
	}
}
