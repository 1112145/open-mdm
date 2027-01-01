package store

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

type User struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	Role      string    `json:"role"`
	LastLogin time.Time `json:"last_login"`
}

// Actor is how the user appears in the audit log and the history.
func (u *User) Actor() string {
	return cmp.Or(u.Email, u.Name, fmt.Sprintf("user:%d", u.ID))
}

type Key struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Source     string     `json:"source"`
	CreatedBy  string     `json:"created_by"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
}

// NewSecret returns 256 random bits as text.
func NewSecret() string {
	var b [32]byte
	_, _ = rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func digest(secret string) []byte {
	h := sha256.Sum256([]byte(secret))
	return h[:]
}

// SignIn stores a user after the identity provider vouched for them and opens a
// session. firstRole applies only to someone new; admin lifts a listed
// administrator who signed in before being listed.
func (s *Store) SignIn(ctx context.Context, provider, subject, email, name, firstRole string, admin bool, life time.Duration) (string, error) {
	token := NewSecret()
	return token, pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if admin {
			firstRole = "admin"
		}
		var id int64
		if err := tx.QueryRow(ctx, `INSERT INTO users AS u (provider, subject, email, name, role) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (provider, subject) DO UPDATE SET email = excluded.email, name = excluded.name, last_login = now(),
				role = CASE WHEN $6 THEN 'admin' ELSE u.role END
			RETURNING id`, provider, subject, email, name, firstRole, admin).Scan(&id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, now() + $3)`, digest(token), id, life)
		return err
	})
}

func (s *Store) SessionUser(ctx context.Context, token string) (*User, error) {
	rows, err := s.pool.Query(ctx, `SELECT u.id, u.email, u.name, u.role, u.last_login FROM sessions s
		JOIN users u ON u.id = s.user_id WHERE s.token_hash = $1 AND s.expires_at > now()`, digest(token))
	if err != nil {
		return nil, err
	}
	u, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[User])
	return &u, missing(err)
}

func (s *Store) SignOut(ctx context.Context, token string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, digest(token))
	return err
}

func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, email, name, role, last_login FROM users ORDER BY email, id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[User])
}

// SetRole changes what a user may do. An empty role closes their access.
func (s *Store) SetRole(ctx context.Context, id int64, role, actor string) error {
	switch role {
	case "", "viewer", "steward", "admin":
	default:
		return fmt.Errorf("%w: unknown role %q", ErrInvalid, role)
	}
	tag, err := s.pool.Exec(ctx, `UPDATE users SET role = $2 WHERE id = $1`, id, role)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return audit(ctx, s.pool, actor, "change role", "", "", map[string]any{"user": id, "role": role})
}

// CreateKey returns the key itself once; only its hash is stored.
func (s *Store) CreateKey(ctx context.Context, name, source, actor string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("%w: a key needs a name", ErrInvalid)
	}
	key := "mdm_" + NewSecret()
	var id int64
	if err := s.pool.QueryRow(ctx, `INSERT INTO api_keys (name, source, hash, created_by) VALUES ($1, $2, $3, $4) RETURNING id`,
		name, source, digest(key), actor).Scan(&id); err != nil {
		return "", err
	}
	return key, audit(ctx, s.pool, actor, "create key", "", "", map[string]any{"key": id, "source": source})
}

func (s *Store) ListKeys(ctx context.Context) ([]Key, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, name, source, created_by, created_at, last_used_at, revoked_at FROM api_keys ORDER BY id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Key])
}

func (s *Store) RevokeKey(ctx context.Context, id int64, actor string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE api_keys SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return audit(ctx, s.pool, actor, "revoke key", "", "", map[string]any{"key": id})
}

// UseKey checks a key and notes the time, at most once a minute.
func (s *Store) UseKey(ctx context.Context, key string) (*Key, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, name, source, created_by, created_at, last_used_at, revoked_at
		FROM api_keys WHERE hash = $1 AND revoked_at IS NULL`, digest(key))
	if err != nil {
		return nil, err
	}
	k, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Key])
	if err != nil {
		return nil, missing(err)
	}
	if k.LastUsedAt == nil || time.Since(*k.LastUsedAt) > time.Minute {
		_, err = s.pool.Exec(ctx, `UPDATE api_keys SET last_used_at = now() WHERE id = $1`, k.ID)
	}
	return &k, err
}

// Gauges are the numbers worth watching in a running system.
type Gauges struct {
	OpenJobs, FailedJobs, PendingReviews, WebhookBacklog int64
}

func (s *Store) Gauges(ctx context.Context) (Gauges, error) {
	var g Gauges
	err := s.pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM jobs WHERE status IN ('queued', 'running')),
		(SELECT count(*) FROM jobs WHERE status = 'failed' AND finished_at > now() - interval '1 day'),
		(SELECT count(*) FROM match_reviews WHERE status = 'pending'),
		coalesce((SELECT max(p.last - w.position) FROM webhooks w, (SELECT coalesce(max(position), 0) AS last FROM changes) p WHERE w.active), 0)`).
		Scan(&g.OpenJobs, &g.FailedJobs, &g.PendingReviews, &g.WebhookBacklog)
	return g, err
}
