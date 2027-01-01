package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
)

// jobChunk is how many records a job handles per transaction. A restart loses
// at most one chunk of work, and repeats it.
const jobChunk = 5000

type Job struct {
	ID         int64      `json:"id"`
	EntityType string     `json:"entity_type"`
	Kind       string     `json:"kind"`
	Status     string     `json:"status"`
	Name       string     `json:"name"`
	Actor      string     `json:"actor"`
	Total      int64      `json:"total"`
	Done       int64      `json:"done"`
	Bad        int64      `json:"bad"`
	Error      string     `json:"error"`
	CreatedAt  time.Time  `json:"created_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

const jobColumns = `id, entity_type, kind, status, name, actor, total, done, bad, error, created_at, finished_at`

func (s *Store) ListJobs(ctx context.Context, limit int) ([]Job, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+jobColumns+` FROM jobs ORDER BY id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Job])
}

func (s *Store) GetJob(ctx context.Context, id int64) (*Job, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+jobColumns+` FROM jobs WHERE id = $1`, id)
	if err != nil {
		return nil, err
	}
	j, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Job])
	return &j, missing(err)
}

// Row is one line of a load. A row with an error is kept for download but
// never loaded.
type Row struct {
	Line   int64
	Record Input
	Error  string
}

// StartLoad stores the rows and queues a job that loads them. next returns
// false at the end.
func (s *Store) StartLoad(ctx context.Context, entityType, name, actor string, next func() (Row, bool, error)) (int64, error) {
	m, err := s.Model(ctx, entityType)
	if err != nil {
		return 0, err
	}
	var id int64
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO jobs (entity_type, kind, name, actor) VALUES ($1, 'load', $2, $3) RETURNING id`,
			entityType, name, actor).Scan(&id); err != nil {
			return err
		}
		var bad int64
		total, err := tx.CopyFrom(ctx, pgx.Identifier{"job_rows"}, []string{"job_id", "line", "record", "error"},
			pgx.CopyFromFunc(func() ([]any, error) {
				r, ok, err := next()
				if err != nil || !ok {
					return nil, err
				}
				if r.Error == "" {
					if err := CheckInput(m, &r.Record); err != nil {
						r.Error = err.Error()
					}
				}
				if r.Error != "" {
					bad++
				}
				return []any{id, r.Line, r.Record, r.Error}, nil
			}))
		if err != nil {
			return err
		}
		if total == 0 {
			return fmt.Errorf("%w: there are no records to load", ErrInvalid)
		}
		if _, err := tx.Exec(ctx, `UPDATE jobs SET total = $2, bad = $3 WHERE id = $1`, id, total, bad); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "start load", entityType, "", map[string]any{"job": id, "records": total})
	})
	if err != nil {
		return 0, err
	}
	s.wake()
	return id, nil
}

// BadRows returns the refused rows of a load, in order.
func (s *Store) BadRows(ctx context.Context, jobID, after int64, limit int) ([]Row, error) {
	rows, err := s.pool.Query(ctx, `SELECT line, record, error FROM job_rows
		WHERE job_id = $1 AND line > $2 AND error <> '' ORDER BY line LIMIT $3`, jobID, after, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Row])
}

// Work runs queued jobs until ctx ends. Any number of processes may do this at
// once; each job chunk is claimed by one of them.
func (s *Store) Work(ctx context.Context) {
	cleaned := time.Time{}
	for ctx.Err() == nil {
		busy, err := s.WorkOnce(ctx)
		if err != nil && ctx.Err() == nil {
			slog.Error("job failed", "error", err)
		}
		if time.Since(cleaned) > time.Hour {
			cleaned = time.Now()
			// Refused rows hold personal data; keep them only as long as useful.
			if _, err := s.pool.Exec(ctx, `DELETE FROM job_rows USING jobs WHERE jobs.id = job_id
				AND finished_at < now() - interval '7 days'`); err != nil && ctx.Err() == nil {
				slog.Error("clean up jobs", "error", err)
			}
			if _, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at < now()`); err != nil && ctx.Err() == nil {
				slog.Error("clean up sessions", "error", err)
			}
			if err := s.cleanConnections(ctx); err != nil && ctx.Err() == nil {
				slog.Error("clean up connections", "error", err)
			}
		}
		if busy && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
		case <-s.Wake:
		case <-time.After(2 * time.Second):
		}
	}
}

// WorkOnce handles one chunk of the oldest open job. It reports false when
// there is nothing to do.
func (s *Store) WorkOnce(ctx context.Context) (bool, error) {
	var id int64
	var entityType, actor string
	err := s.pool.QueryRow(ctx, `SELECT id, entity_type, actor FROM jobs WHERE status IN ('queued', 'running') ORDER BY id LIMIT 1`).
		Scan(&id, &entityType, &actor)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	n := 0
	err = s.run(ctx, entityType, actor, true, func(w *work) (err error) {
		n, err = w.chunk(ctx, id)
		return err
	})
	if err == nil || ctx.Err() != nil {
		if err == nil {
			s.loaded.Add(int64(n))
		}
		return true, ctx.Err()
	}
	// Try a chunk three times, in case the cause passes, then give up.
	_, uerr := s.pool.Exec(context.WithoutCancel(ctx), `UPDATE jobs SET attempts = attempts + 1, error = $2,
		status = CASE WHEN attempts >= 2 THEN 'failed' ELSE status END,
		finished_at = CASE WHEN attempts >= 2 THEN now() END WHERE id = $1`, id, err.Error())
	return true, errors.Join(fmt.Errorf("job %d: %w", id, err), uerr)
}

func (w *work) chunk(ctx context.Context, id int64) (int, error) {
	var kind string
	var cursor int64
	err := w.tx.QueryRow(ctx, `SELECT kind, cursor FROM jobs WHERE id = $1 AND status IN ('queued', 'running') FOR UPDATE`, id).
		Scan(&kind, &cursor)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil // another process finished it
	}
	if err != nil {
		return 0, err
	}
	var n int
	var last int64
	if kind == "load" {
		n, last, err = w.loadChunk(ctx, id, cursor)
	} else {
		n, last, err = w.rematchChunk(ctx, cursor)
	}
	if err != nil {
		return 0, err
	}
	if n > 0 {
		_, err = w.tx.Exec(ctx, `UPDATE jobs SET status = 'running', done = done + $2, cursor = $3, attempts = 0, error = '' WHERE id = $1`, id, n, last)
		return n, err
	}
	if _, err := w.tx.Exec(ctx, `DELETE FROM job_rows WHERE job_id = $1 AND error = ''`, id); err != nil {
		return 0, err
	}
	_, err = w.tx.Exec(ctx, `UPDATE jobs SET status = 'done', error = '', finished_at = now() WHERE id = $1`, id)
	return 0, err
}

func (w *work) loadChunk(ctx context.Context, jobID, cursor int64) (int, int64, error) {
	rows, err := w.tx.Query(ctx, `SELECT line, record FROM job_rows WHERE job_id = $1 AND line > $2 AND error = ''
		ORDER BY line LIMIT $3`, jobID, cursor, jobChunk)
	if err != nil {
		return 0, 0, err
	}
	var in []Input
	var last int64
	var raw json.RawMessage
	if _, err := pgx.ForEachRow(rows, []any{&last, &raw}, func() error {
		var r Input
		if err := json.Unmarshal(raw, &r); err != nil {
			return err
		}
		in = append(in, r)
		return nil
	}); err != nil {
		return 0, 0, err
	}
	// The model may have changed since the rows were checked.
	for i := range in {
		if err := CheckInput(w.m, &in[i]); err != nil {
			return 0, 0, fmt.Errorf("the model changed during the load: %s/%s: %w", in[i].Source, in[i].SourceID, err)
		}
	}
	_, err = w.ingest(ctx, in, true)
	return len(in), last, err
}

// rematchChunk runs stored records through the current model.
func (w *work) rematchChunk(ctx context.Context, cursor int64) (int, int64, error) {
	rows, err := w.tx.Query(ctx, `SELECT id, source, source_id, attributes, clean, keys, source_updated_at
		FROM source_records WHERE entity_type = $1 AND id > $2 ORDER BY id LIMIT $3`, w.m.Name, cursor, jobChunk)
	if err != nil {
		return 0, 0, err
	}
	recs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (incoming, error) {
		r := incoming{Input: &Input{}, known: true}
		err := row.Scan(&r.id, &r.Source, &r.SourceID, &r.Attributes, &r.oldClean, &r.oldKeys, &r.UpdatedAt)
		return r, err
	})
	if err != nil || len(recs) == 0 {
		return 0, 0, err
	}
	return len(recs), recs[len(recs)-1].id, w.process(ctx, recs, true, true)
}
