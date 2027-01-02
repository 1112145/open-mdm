package store

import (
	"math/rand/v2"
	"testing"
)

// A check has to say what loading the same records then does, and must not
// leave anything behind.
func TestCheckEqualsLoading(t *testing.T) {
	s, ctx := open(t), t.Context()
	r := rand.New(rand.NewPCG(7, 7))
	all := random(r, 400)
	// Everything that loading writes besides the records themselves.
	count := func() (n int) {
		t.Helper()
		if err := s.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM changes) + (SELECT count(*) FROM audit_log) + (SELECT count(*) FROM golden_history)`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	load(t, s, all[:200], 50)
	for rest := all[200:]; len(rest) > 0; rest = rest[MaxCheck:] {
		batch := rest[:MaxCheck]
		before, rows := state(t, s), count()
		checks, err := s.Check(ctx, "customer", batch)
		if err != nil {
			t.Fatal(err)
		}
		if after := state(t, s); after != before || count() != rows {
			t.Fatalf("a check changed something:\n%s\n\n%s", diff(before, after), diff(after, before))
		}
		known := map[string]bool{}
		for _, c := range checks {
			known[c.GoldenID] = !c.New
		}
		done, err := s.Ingest(ctx, "customer", "test", batch)
		if err != nil {
			t.Fatal(err)
		}
		// Records share a golden record exactly if the check said so.
		real := map[string]string{}
		for i, c := range checks {
			if got := real[c.GoldenID]; got != "" && got != done[i].GoldenID {
				t.Errorf("record %d: the check put it together with others", i)
			}
			real[c.GoldenID] = done[i].GoldenID
			if known[c.GoldenID] && c.GoldenID != done[i].GoldenID {
				t.Errorf("record %d: the check found %s, loading %s", i, c.GoldenID, done[i].GoldenID)
			}
			if c.Problem != "" || (c.Outcome == "new") != c.New && c.Outcome != "updates" && c.Outcome != "unchanged" {
				t.Errorf("record %d: %+v", i, c)
			}
		}
		if len(real) != len(distinct(done)) {
			t.Errorf("the check has %d golden records, loading %d", len(real), len(distinct(done)))
		}
		again, err := s.Check(ctx, "customer", batch[MaxCheck-1:])
		if err != nil || again[0].Outcome != "unchanged" || again[0].New {
			t.Errorf("sent again: %+v %v", again, err)
		}
	}
	check(t, s)
}

func distinct(results []Result) map[string]bool {
	out := map[string]bool{}
	for _, r := range results {
		out[r.GoldenID] = true
	}
	return out
}
