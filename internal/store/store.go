// Package store runs the certification flow against PostgreSQL: save source
// records, match them, merge them and publish golden records.
package store

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/1112145/open-mdm/internal/model"
)

//go:embed migrations/*.sql
var migrations embed.FS

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
)

type Store struct {
	pool   *pgxpool.Pool
	Models map[string]*model.Model
}

type SourceRecord struct {
	ID         int64             `json:"id"`
	Source     string            `json:"source"`
	SourceID   string            `json:"source_id"`
	Attributes map[string]string `json:"attributes"`
	UpdatedAt  time.Time         `json:"updated_at"`
}

type Golden struct {
	ID         string            `json:"id"`
	EntityType string            `json:"entity_type"`
	Attributes map[string]string `json:"attributes"`
	Provenance map[string]int64  `json:"provenance"`
	Version    int               `json:"version"`
	UpdatedAt  time.Time         `json:"updated_at"`
	Sources    int               `json:"source_count"`
}

type Change struct {
	Version    int               `json:"version"`
	Attributes map[string]string `json:"attributes"`
	Reason     string            `json:"reason"`
	ChangedAt  time.Time         `json:"changed_at"`
}

type GoldenDetail struct {
	Golden
	Records []SourceRecord `json:"records"`
	History []Change       `json:"history"`
}

type ReviewItem struct {
	ID    int64        `json:"id"`
	Score float64      `json:"score"`
	A     SourceRecord `json:"a"`
	B     SourceRecord `json:"b"`
}

func Open(ctx context.Context, url string, models map[string]*model.Model) (*Store, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	s := &Store{pool: pool, Models: models}
	if err := s.migrate(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

func (s *Store) Close()                         { s.pool.Close() }
func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

func (s *Store) migrate(ctx context.Context) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Several instances may start at once; only one migrates.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(727001)`); err != nil {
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
