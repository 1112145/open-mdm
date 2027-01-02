package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-mdm/internal/model"
)

// model returns the newest version of a domain. Definitions are parsed once.
func (s *Store) model(ctx context.Context, q querier, entityType string) (*model.Model, error) {
	var version int
	err := q.QueryRow(ctx, `SELECT coalesce(max(version), 0) FROM models WHERE entity_type = $1`, entityType).Scan(&version)
	if err != nil {
		return nil, err
	}
	if version == 0 {
		return nil, fmt.Errorf("domain %q: %w", entityType, ErrNotFound)
	}
	s.mu.Lock()
	m := s.models[entityType]
	s.mu.Unlock()
	if m != nil && m.Version == version {
		return m, nil
	}
	if m, err = readModel(ctx, q, entityType, version); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.models[entityType] = m
	s.mu.Unlock()
	return m, nil
}

func readModel(ctx context.Context, q querier, entityType string, version int) (*model.Model, error) {
	var raw []byte
	err := q.QueryRow(ctx, `SELECT definition FROM models WHERE entity_type = $1 AND version = $2`, entityType, version).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	m, err := model.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("model %s version %d: %w", entityType, version, err)
	}
	m.Version = version
	return m, nil
}

func (s *Store) Model(ctx context.Context, entityType string) (*model.Model, error) {
	return s.model(ctx, s.pool, entityType)
}

// ModelAt returns an old version of the definition of a domain.
func (s *Store) ModelAt(ctx context.Context, entityType string, version int) (*model.Model, error) {
	return readModel(ctx, s.pool, entityType, version)
}

type ModelVersion struct {
	*model.Model
	Version int `json:"version"`
}

// ListModels returns the newest version of every domain.
func (s *Store) ListModels(ctx context.Context) ([]ModelVersion, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT entity_type FROM models ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	out := make([]ModelVersion, 0, len(names))
	for _, n := range names {
		m, err := s.Model(ctx, n)
		if err != nil {
			return nil, err
		}
		out = append(out, ModelVersion{m, m.Version})
	}
	return out, nil
}

type ModelChange struct {
	Version   int             `json:"version"`
	Actor     string          `json:"actor"`
	CreatedAt time.Time       `json:"created_at"`
	Model     json.RawMessage `json:"model"`
}

func (s *Store) ModelHistory(ctx context.Context, entityType string) ([]ModelChange, error) {
	rows, err := s.pool.Query(ctx, `SELECT version, actor, created_at, definition FROM models
		WHERE entity_type = $1 ORDER BY version DESC LIMIT 100`, entityType)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ModelChange])
}

// SaveModel stores a new version and starts matching all records again. basedOn
// is the version the editor started from (0 for a new domain), so that two
// people cannot overwrite each other.
func (s *Store) SaveModel(ctx context.Context, m *model.Model, basedOn int, actor string) (int, error) {
	if err := m.Validate(); err != nil {
		return 0, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	version := basedOn + 1
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(727002, hashtext($1))`, m.Name); err != nil {
			return err
		}
		var current int
		if err := tx.QueryRow(ctx, `SELECT coalesce(max(version), 0) FROM models WHERE entity_type = $1`, m.Name).Scan(&current); err != nil {
			return err
		}
		if current != basedOn {
			return fmt.Errorf("%w: the model is at version %d now; reload it first", ErrConflict, current)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO models (entity_type, version, definition, actor) VALUES ($1, $2, $3, $4)`,
			m.Name, version, m, actor); err != nil {
			return err
		}
		if err := startRematch(ctx, tx, m.Name, fmt.Sprintf("Model version %d", version), actor); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "change model", m.Name, "", map[string]any{"version": version})
	})
	s.wake()
	return version, err
}

// startRematch queues a job that runs every record of a domain through the
// current model. A rematch that has not started yet already covers it.
func startRematch(ctx context.Context, tx pgx.Tx, entityType, name, actor string) error {
	_, err := tx.Exec(ctx, `INSERT INTO jobs (entity_type, kind, name, actor, total)
		SELECT $1, 'rematch', $2, $3, n FROM (SELECT count(*) n FROM source_records WHERE entity_type = $1) c
		WHERE n > 0 AND NOT EXISTS (SELECT 1 FROM jobs WHERE entity_type = $1 AND kind = 'rematch' AND status = 'queued')`,
		entityType, name, actor)
	return err
}
