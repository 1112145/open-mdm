// Command mdm-bench fills a database with generated customers and measures
// loading, lookups and match quality. Use an empty database made for it.
package main

import (
	"context"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-mdm/internal/match"
	"github.com/1112145/open-mdm/internal/model"
	"github.com/1112145/open-mdm/internal/store"
	"github.com/1112145/open-mdm/models"
)

var (
	surnames = strings.Fields("Nguyễn Nguyễn Nguyễn Nguyễn Trần Trần Lê Lê Phạm Hoàng Huỳnh Phan Vũ Võ Đặng Bùi Đỗ Hồ Ngô Dương Lý")
	middles  = strings.Fields("Văn Thị Minh Ngọc Đức Thanh Hữu Quang Thu Hồng Kim Xuân Gia Bảo Anh Công Quốc Phương Mỹ Tuấn")
	givens   = strings.Fields("An Anh Bình Châu Chi Cường Dũng Dung Duy Giang Hà Hải Hạnh Hiền Hiếu Hoa Hòa Hùng Hương Huy Khánh Khoa Lan Linh Loan Long Mai Nam Nga Ngân Nhung Phát Phong Phúc Quân Quỳnh Sơn Tâm Tân Thảo Thắng Thủy Tiến Trang Trí Trung Tú Tùng Uyên Vân Việt Vinh Yến")
)

// person returns the true values of customer n; copies return variants of it.
func person(seed uint64, n int) (name, email, phone string) {
	r := rand.New(rand.NewPCG(seed, uint64(n))) //nolint:gosec // test data
	pick := func(l []string) string { return l[r.IntN(len(l))] }
	name = pick(surnames) + " " + pick(middles) + " " + pick(givens)
	if r.IntN(3) == 0 {
		name += " " + pick(givens)
	}
	words := strings.Fields(match.Fold(name))
	email = fmt.Sprintf("%s.%s%d@example.com", words[len(words)-1], words[0], r.IntN(1e7))
	return name, email, fmt.Sprintf("09%08d", r.IntN(1e8))
}

func typo(r *rand.Rand, s string) string {
	b := []rune(s)
	i := 1 + r.IntN(max(len(b)-2, 1))
	if i+1 >= len(b) {
		return s
	}
	switch r.IntN(3) {
	case 0:
		b[i], b[i+1] = b[i+1], b[i]
	case 1:
		b = slices.Delete(b, i, i+1)
	default:
		b[i] = rune("0123456789"[r.IntN(10)])
	}
	return string(b)
}

func record(seed uint64, i, people int) store.Input {
	r := rand.New(rand.NewPCG(seed+1, uint64(i))) //nolint:gosec // test data
	n, source := i, "crm"
	if i >= people {
		n, source = r.IntN(people), []string{"web", "erp"}[r.IntN(2)]
	}
	name, email, phone := person(seed, n)
	if i >= people {
		if r.IntN(2) == 0 {
			name = match.Fold(name)
		}
		if r.IntN(100) < 8 {
			w := strings.Fields(name)
			w[len(w)-1] = typo(r, w[len(w)-1])
			name = strings.Join(w, " ")
		}
		if r.IntN(100) < 6 {
			local, domain, _ := strings.Cut(email, "@")
			email = typo(r, local) + "@" + domain
		}
		if r.IntN(100) < 6 {
			phone = "09" + typo(r, phone[2:])
		}
		switch r.IntN(10) {
		case 0, 1:
			email = ""
		case 2, 3:
			phone = ""
		case 4:
			phone = "+84" + phone[1:]
		}
	}
	return store.Input{Source: source, SourceID: fmt.Sprintf("%d-%d", n, i),
		Attributes: map[string]string{"name": name, "email": email, "phone": phone}}
}

func main() {
	records := flag.Int("records", 100_000, "records to load")
	duplicates := flag.Float64("duplicates", 0.3, "share of records that repeat a customer")
	batch := flag.Int("batch", 5000, "records per transaction")
	lookups := flag.Int("lookups", 2000, "lookups of each kind")
	seed := flag.Uint64("seed", 1, "seed of the generated data")
	typos := flag.Bool("typo-blocking", true, "also compare records that only share parts of values")
	flag.Parse()
	if err := run(context.Background(), *records, *batch, *lookups, *duplicates, *seed, *typos); err != nil {
		fmt.Fprintln(os.Stderr, "mdm-bench:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, records, batch, lookups int, duplicates float64, seed uint64, typos bool) error {
	url := os.Getenv("DATABASE_URL")
	loaded, err := model.Load(models.FS)
	if err != nil {
		return err
	}
	if !typos {
		for _, m := range loaded {
			m.Matching.TypoBlocking = nil
		}
	}
	s, err := store.Open(ctx, url, loaded)
	if err != nil {
		return err
	}
	defer s.Close()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(ctx) }()
	var used bool
	if err := conn.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM source_records)`).Scan(&used); err != nil {
		return err
	}
	if used {
		return fmt.Errorf("the database already holds records; use an empty one")
	}

	people := max(int(float64(records)*(1-duplicates)), 1)
	var spent time.Duration
	mark, markTime := 0, time.Duration(0)
	for from := 0; from < records; from += batch {
		in := make([]store.Input, 0, batch)
		for i := from; i < min(from+batch, records); i++ {
			in = append(in, record(seed, i, people))
		}
		start := time.Now()
		if _, err := s.Ingest(ctx, "customer", "bench", in); err != nil {
			return err
		}
		spent += time.Since(start)
		if done := from + len(in); done-mark >= records/10 || done == records {
			fmt.Printf("loaded %9d   last part %6.0f records/s\n", done, float64(done-mark)/(spent-markTime).Seconds())
			mark, markTime = done, spent
		}
	}
	fmt.Printf("load        %.0f records/s overall (%d records in %s)\n", float64(records)/spent.Seconds(), records, spent.Round(time.Millisecond))
	if _, err := conn.Exec(ctx, `VACUUM ANALYZE`); err != nil {
		return err
	}
	if err := quality(ctx, conn); err != nil {
		return err
	}
	return measure(ctx, s, conn, lookups, people, seed)
}

// quality compares the groups with the truth, which is in the source ids.
func quality(ctx context.Context, conn *pgx.Conn) error {
	var right, merged, truth, review float64
	err := conn.QueryRow(ctx, `WITH s AS (SELECT id, golden_id, split_part(source_id, '-', 1) AS person FROM source_records),
		p AS (SELECT count(*) * (count(*) - 1) / 2 AS n FROM s GROUP BY golden_id),
		t AS (SELECT count(*) * (count(*) - 1) / 2 AS n FROM s GROUP BY person),
		b AS (SELECT count(*) * (count(*) - 1) / 2 AS n FROM s GROUP BY golden_id, person)
		SELECT (SELECT sum(n) FROM b)::float8, (SELECT sum(n) FROM p)::float8, (SELECT sum(n) FROM t)::float8,
			(SELECT count(*) FROM match_reviews WHERE status = 'pending')::float8`).Scan(&right, &merged, &truth, &review)
	if err != nil {
		return err
	}
	fmt.Printf("match       precision %.5f, recall %.4f of true pairs merged; %.0f pairs wait for review\n",
		right/max(merged, 1), right/max(truth, 1), review)
	return nil
}

func measure(ctx context.Context, s *store.Store, conn *pgx.Conn, n, people int, seed uint64) error {
	rows, err := conn.Query(ctx, `SELECT g.id::text FROM source_records s JOIN golden_records g ON g.id = s.golden_id
		WHERE s.id = ANY(SELECT (random() * $1)::bigint + 1 FROM generate_series(1, $2))`, people-1, n)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	r := rand.New(rand.NewPCG(seed, 99)) //nolint:gosec // test data
	kinds := []struct {
		name string
		fn   func(i int) error
	}{
		{"by golden id", func(i int) error { _, err := s.GetGolden(ctx, ids[i%len(ids)]); return err }},
		{"by source id", func(int) error {
			k := r.IntN(people)
			g, err := s.Lookup(ctx, "customer", "crm", fmt.Sprintf("%d-%d", k, k), "", "")
			if err == nil && len(g) != 1 {
				err = fmt.Errorf("source id %d not found", k)
			}
			return err
		}},
		{"by email", func(int) error {
			_, email, _ := person(seed, r.IntN(people))
			g, err := s.Lookup(ctx, "customer", "", "", "email", email)
			if err == nil && len(g) == 0 {
				err = fmt.Errorf("%s not found", email)
			}
			return err
		}},
		{"text search", func(int) error {
			name, email, _ := person(seed, r.IntN(people))
			_, err := s.ListGolden(ctx, "customer", name+" "+email, "", 50)
			return err
		}},
		{"common name", func(int) error {
			name, _, _ := person(seed, r.IntN(people))
			_, err := s.ListGolden(ctx, "customer", name, "", 50)
			return err
		}},
	}
	for _, k := range kinds {
		times := make([]time.Duration, 0, n)
		deadline := time.Now().Add(20 * time.Second)
		for i := 0; i < n && time.Now().Before(deadline); i++ {
			start := time.Now()
			if err := k.fn(i); err != nil {
				return err
			}
			times = append(times, time.Since(start))
		}
		slices.Sort(times)
		at := func(p float64) time.Duration { return times[int(float64(len(times)-1)*p)].Round(10 * time.Microsecond) }
		fmt.Printf("%-13s p50 %-9s p99 %-9s (%d calls)\n", k.name, at(0.5), at(0.99), len(times))
	}
	return nil
}
