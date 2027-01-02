package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// Event is one change of a golden record. Attributes are the current values,
// not those of the moment of the change, so an erased person stays erased.
type Event struct {
	Position   int64             `json:"position"`
	EntityType string            `json:"entity_type"`
	GoldenID   string            `json:"golden_id"`
	Version    int               `json:"version"`
	Kind       string            `json:"kind"`
	MergedInto string            `json:"merged_into,omitempty"`
	At         time.Time         `json:"at"`
	Attributes map[string]string `json:"attributes"`
}

// place gives waiting events their position. Only one process does this at a
// time, and only for committed events. A reader that has seen position n will
// therefore never find a new event below n.
func (s *Store) place(ctx context.Context) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(727003, 0)`); err != nil {
			return err
		}
		for {
			tag, err := tx.Exec(ctx, `UPDATE changes c SET position = o.position FROM (
				SELECT id, nextval('change_position') AS position FROM (
					SELECT id FROM changes WHERE position IS NULL ORDER BY id LIMIT 10000) w) o WHERE c.id = o.id`)
			if err != nil || tag.RowsAffected() < 10000 {
				return err
			}
		}
	})
}

// Changes returns events after a position, in order. An empty entityType means
// every domain.
func (s *Store) Changes(ctx context.Context, entityType string, after int64, limit int) ([]Event, error) {
	if err := s.place(ctx); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT c.position, c.entity_type, c.golden_id::text, c.version, c.kind,
			coalesce(c.merged_into::text, ''), c.at, coalesce(g.attributes, '{}')
		FROM changes c LEFT JOIN golden_records g ON g.id = c.golden_id
		WHERE c.position > $1 AND ($2 = '' OR c.entity_type = $2) ORDER BY c.position LIMIT $3`, after, entityType, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Event])
}

// LastPosition is the end of the feed, or 0 while nothing has changed.
func (s *Store) LastPosition(ctx context.Context) (int64, error) {
	var last int64
	err := s.pool.QueryRow(ctx, `SELECT coalesce(max(position), 0) FROM changes`).Scan(&last)
	return last, err
}

type Webhook struct {
	ID        int64     `json:"id"`
	URL       string    `json:"url"`
	Position  int64     `json:"position"`
	Active    bool      `json:"active"`
	Failures  int       `json:"failures"`
	LastError string    `json:"last_error"`
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Store) ListWebhooks(ctx context.Context) ([]Webhook, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, url, position, active, failures, last_error, created_by, created_at FROM webhooks ORDER BY id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Webhook])
}

// AddWebhook starts delivery at the current end of the feed.
func (s *Store) AddWebhook(ctx context.Context, url, secret, actor string) (int64, error) {
	if err := s.place(ctx); err != nil {
		return 0, err
	}
	var id int64
	if err := s.pool.QueryRow(ctx, `INSERT INTO webhooks (url, secret, created_by, position)
		SELECT $1, $2, $3, coalesce(max(position), 0) FROM changes RETURNING id`, url, secret, actor).Scan(&id); err != nil {
		return 0, err
	}
	return id, audit(ctx, s.pool, actor, "add webhook", "", "", map[string]any{"webhook": id})
}

// WebhookTarget returns what is needed to send something to a webhook.
func (s *Store) WebhookTarget(ctx context.Context, id int64) (url, secret string, err error) {
	err = s.pool.QueryRow(ctx, `SELECT url, secret FROM webhooks WHERE id = $1`, id).Scan(&url, &secret)
	return url, secret, missing(err)
}

func (s *Store) SetWebhookActive(ctx context.Context, id int64, active bool, actor string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE webhooks SET active = $2, failures = 0, next_attempt_at = now() WHERE id = $1`, id, active)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return audit(ctx, s.pool, actor, "change webhook", "", "", map[string]any{"webhook": id, "active": active})
}

func (s *Store) DeleteWebhook(ctx context.Context, id int64, actor string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM webhooks WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return audit(ctx, s.pool, actor, "delete webhook", "", "", map[string]any{"webhook": id})
}

// DeliverOnce sends one batch for one webhook that is due. send must return nil
// only when the receiver accepted the events. It reports false when no webhook
// had anything to send.
func (s *Store) DeliverOnce(ctx context.Context, send func(ctx context.Context, url, secret string, events []Event) error) (bool, error) {
	if err := s.place(ctx); err != nil {
		return false, err
	}
	sent := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var id, position int64
		var url, secret string
		var failures int
		err := tx.QueryRow(ctx, `SELECT id, url, secret, position, failures FROM webhooks w
			WHERE active AND next_attempt_at <= now() AND EXISTS (SELECT 1 FROM changes c WHERE c.position > w.position)
			ORDER BY next_attempt_at LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&id, &url, &secret, &position, &failures)
		if err != nil {
			if missing(err) == ErrNotFound {
				return nil
			}
			return err
		}
		events, err := s.Changes(ctx, "", position, 100)
		if err != nil || len(events) == 0 {
			return err
		}
		sent = true
		if err := send(ctx, url, secret, events); err != nil {
			// Wait 2, 4, 8 ... seconds, at most an hour.
			wait := time.Duration(1<<min(failures+1, 12)) * time.Second
			_, err = tx.Exec(ctx, `UPDATE webhooks SET failures = failures + 1, last_error = $2, next_attempt_at = now() + $3 WHERE id = $1`,
				id, err.Error(), min(wait, time.Hour))
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE webhooks SET position = $2, failures = 0, last_error = '', next_attempt_at = now() WHERE id = $1`,
			id, events[len(events)-1].Position)
		return err
	})
	return sent, err
}
