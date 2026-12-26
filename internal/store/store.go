// Package store runs the certification flow against PostgreSQL: save source
// records, match them, merge them and publish golden records.
package store

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/1112145/open-mdm/internal/model"
)

//go:embed migrations/*.sql
var migrations embed.FS

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
	ErrInvalid  = errors.New("invalid")
)

type Store struct {
	pool *pgxpool.Pool

	mu     sync.Mutex
	models map[string]*model.Model // newest version seen of each domain

	loaded atomic.Int64

	// Wake tells the background worker that a job was added.
	Wake chan struct{}
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Open connects, updates the schema and stores the seed models of domains that
// have none yet.
func Open(ctx context.Context, url string, seed map[string]*model.Model) (*Store, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	s := &Store{pool: pool, models: map[string]*model.Model{}, Wake: make(chan struct{}, 1)}
	if err := s.migrate(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	for _, m := range seed {
		if _, err := pool.Exec(ctx, `INSERT INTO models (entity_type, version, definition, actor)
			SELECT $1, 1, $2, 'system' WHERE NOT EXISTS (SELECT 1 FROM models WHERE entity_type = $1)
			ON CONFLICT DO NOTHING`, m.Name, m); err != nil {
			pool.Close()
			return nil, err
		}
	}
	return s, nil
}

func (s *Store) Close()                         { s.pool.Close() }
func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// Loaded counts the source records processed since the start.
func (s *Store) Loaded() int64 { return s.loaded.Load() }

func (s *Store) wake() {
	select {
	case s.Wake <- struct{}{}:
	default:
	}
}

func (s *Store) migrate(ctx context.Context) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Several instances may start at once; only one migrates.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(727001, 0)`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
			name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
			return err
		}
		files, err := fs.Glob(migrations, "migrations/*.sql")
		if err != nil {
			return err
		}
		for _, f := range files {
			tag, err := tx.Exec(ctx, `INSERT INTO schema_migrations (name) VALUES ($1) ON CONFLICT DO NOTHING`, f)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				continue
			}
			sql, err := migrations.ReadFile(f)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, string(sql)); err != nil {
				return fmt.Errorf("%s: %w", f, err)
			}
		}
		return nil
	})
}

var idCounter atomic.Uint32

// newID makes a version 7 UUID. Ids grow with time and, within a millisecond,
// with a counter. That keeps index writes close together during a bulk load.
func newID(now time.Time) string {
	var b [16]byte
	_, _ = rand.Read(b[10:])
	ms, n := now.UnixMilli(), idCounter.Add(1)
	for i := range 6 {
		b[i] = byte(ms >> (40 - 8*i))
	}
	b[6] = 0x70 | byte(n>>22)&0x0f
	b[7] = byte(n >> 14)
	b[8] = 0x80 | byte(n>>8)&0x3f
	b[9] = byte(n)
	h := hex.EncodeToString(b[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// audit records who did what. Details must not hold attribute values.
func audit(ctx context.Context, q querier, actor, action, entityType, goldenID string, details map[string]any) error {
	if details == nil {
		details = map[string]any{}
	}
	_, err := q.Exec(ctx, `INSERT INTO audit_log (actor, action, entity_type, golden_id, details)
		VALUES ($1, $2, nullif($3, ''), nullif($4, '')::uuid, $5)`, actor, action, entityType, goldenID, details)
	return err
}
