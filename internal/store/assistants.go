package store

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-mdm/internal/oauth"
)

// ErrReused means that somebody brought a code or refresh token a second time.
// It may be stolen, so the connection has ended.
var ErrReused = errors.New("the token was used before")

// Assistants says which AI assistants people may connect.
type Assistants struct {
	Allowed []string `json:"allowed"`
	// Write lets them change records for people who allow it, and Setup lets
	// them load records and connect other systems.
	Write bool  `json:"write"`
	Setup bool  `json:"setup"`
	Apps  []App `json:"apps"`
}

// On reports whether anything can be connected.
func (a *Assistants) On() bool { return len(a.Allowed)+len(a.Apps) > 0 }

// App is an app that an administrator has added.
type App struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	RedirectURI string    `json:"redirect_uri"`
	CreatedAt   time.Time `json:"created_at"`
}

func (s *Store) Assistants(ctx context.Context) (*Assistants, error) {
	a := &Assistants{}
	if err := s.pool.QueryRow(ctx, `SELECT allowed, write, setup FROM assistant_settings`).Scan(&a.Allowed, &a.Write, &a.Setup); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT id, name, redirect_uri, created_at FROM apps ORDER BY id`)
	if err != nil {
		return nil, err
	}
	a.Apps, err = pgx.AppendRows([]App{}, rows, pgx.RowToStructByPos[App])
	return a, err
}

func (s *Store) SetAssistants(ctx context.Context, allowed []string, write, setup bool, actor string) error {
	for _, a := range allowed {
		if !slices.Contains(oauth.Assistants, a) {
			return fmt.Errorf("%w: unknown assistant %q", ErrInvalid, a)
		}
	}
	chosen := slices.DeleteFunc(slices.Clone(oauth.Assistants), func(a string) bool { return !slices.Contains(allowed, a) })
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE assistant_settings SET allowed = $1, write = $2, setup = $3`, chosen, write, setup); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "change assistants", "", "", map[string]any{"assistants": chosen, "changes": write, "setup": setup})
	})
}

// AddApp returns the secret of the app once; only its hash is stored.
func (s *Store) AddApp(ctx context.Context, name, redirect, actor string) (id int64, secret string, err error) {
	if name == "" || len(name) > 200 {
		return 0, "", fmt.Errorf("%w: an app needs a name", ErrInvalid)
	}
	if !oauth.ValidRedirect(redirect) {
		return 0, "", fmt.Errorf("%w: the redirect URI must be an https address", ErrInvalid)
	}
	secret = NewSecret()
	return id, secret, pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO apps (name, redirect_uri, secret_hash) VALUES ($1, $2, $3) RETURNING id`,
			name, redirect, digest(secret)).Scan(&id); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "add app", "", "", map[string]any{"app": name})
	})
}

// DeleteApp also ends every connection of the app.
func (s *Store) DeleteApp(ctx context.Context, id int64, actor string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var name string
		if err := tx.QueryRow(ctx, `DELETE FROM apps WHERE id = $1 RETURNING name`, id).Scan(&name); err != nil {
			return missing(err)
		}
		return audit(ctx, tx, actor, "delete app", "", "", map[string]any{"app": name})
	})
}

// Connection is what a person has allowed an assistant.
type Connection struct {
	ID int64 `json:"id"`
	// Assistant is one of oauth.Assistants, or the name of an app.
	Assistant string    `json:"assistant"`
	Write     bool      `json:"write"`
	Setup     bool      `json:"setup"`
	CreatedAt time.Time `json:"created_at"`
	UsedAt    time.Time `json:"used_at"`
}

// Permission is what a person has just allowed.
type Permission struct {
	// Name is one of oauth.Assistants, or the name of the app with AppID.
	Name                             string
	AppID                            *int64
	Write, Setup                     bool
	ClientID, RedirectURI, Challenge string
}

// Connect returns the code for which the assistant gets its tokens.
func (s *Store) Connect(ctx context.Context, userID int64, p Permission, actor string) (string, error) {
	var assistant *string
	if p.AppID == nil {
		assistant = &p.Name
	}
	var code string
	return code, pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var id int64
		err := tx.QueryRow(ctx, `INSERT INTO connections (user_id, assistant, app_id, write, setup, client_id, redirect_uri, challenge)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`, userID, assistant, p.AppID, p.Write, p.Setup, p.ClientID, p.RedirectURI, p.Challenge).Scan(&id)
		if err != nil {
			return err
		}
		if code, err = addToken(ctx, tx, id, "code", oauth.CodeLife); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "connect assistant", "", "", map[string]any{"assistant": p.Name, "changes": p.Write, "setup": p.Setup})
	})
}

func addToken(ctx context.Context, tx pgx.Tx, connection int64, kind string, life time.Duration) (string, error) {
	token := NewSecret()
	_, err := tx.Exec(ctx, `INSERT INTO connection_tokens (token_hash, connection_id, kind, expires_at) VALUES ($1, $2, $3, now() + $4)`,
		digest(token), connection, kind, life)
	return token, err
}

// Connections leaves out those that the assistant has not finished.
func (s *Store) Connections(ctx context.Context, userID int64) ([]Connection, error) {
	rows, err := s.pool.Query(ctx, `SELECT c.id, coalesce(c.assistant, a.name), c.write, c.setup, c.created_at, c.used_at
		FROM connections c LEFT JOIN apps a ON a.id = c.app_id
		WHERE c.user_id = $1 AND EXISTS (SELECT FROM connection_tokens t
			WHERE t.connection_id = c.id AND t.kind = 'refresh' AND t.expires_at > now())
		ORDER BY c.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Connection])
}

func (s *Store) Disconnect(ctx context.Context, id, userID int64, actor string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var name string
		if err := tx.QueryRow(ctx, `DELETE FROM connections c WHERE id = $1 AND user_id = $2
			RETURNING coalesce(c.assistant, (SELECT name FROM apps WHERE id = c.app_id))`, id, userID).Scan(&name); err != nil {
			return missing(err)
		}
		return audit(ctx, tx, actor, "disconnect assistant", "", "", map[string]any{"assistant": name})
	})
}

// RevokeToken ends the connection to which any of its tokens belongs. A token
// that is unknown has nothing left to end.
func (s *Store) RevokeToken(ctx context.Context, token string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var u User
		var name string
		err := tx.QueryRow(ctx, `WITH ended AS (DELETE FROM connections
				WHERE id = (SELECT connection_id FROM connection_tokens WHERE token_hash = $1) RETURNING user_id, assistant, app_id)
			SELECT u.id, u.email, u.name, coalesce(e.assistant, a.name) FROM ended e JOIN users u ON u.id = e.user_id
			LEFT JOIN apps a ON a.id = e.app_id`, digest(token)).Scan(&u.ID, &u.Email, &u.Name, &name)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return audit(ctx, tx, u.Actor(), "disconnect assistant", "", "", map[string]any{"assistant": name})
	})
}

// known is true for people who have a role and have signed in recently enough.
// It takes the time that is still good enough as $2.
const known = `u.role <> '' AND u.last_login > now() - $2::interval`

// AssistantUser returns the person for whom an assistant works. Turning an
// assistant off stops it at once.
func (s *Store) AssistantUser(ctx context.Context, token string) (*User, *Connection, error) {
	u, c := &User{}, &Connection{}
	err := s.pool.QueryRow(ctx, `SELECT u.id, u.email, u.name, u.role, u.last_login,
			c.id, coalesce(c.assistant, a.name), c.write AND s.write, c.setup AND s.setup, c.created_at, c.used_at
		FROM connection_tokens t JOIN connections c ON c.id = t.connection_id JOIN users u ON u.id = c.user_id
		CROSS JOIN assistant_settings s LEFT JOIN apps a ON a.id = c.app_id
		WHERE t.token_hash = $1 AND t.kind = 'access' AND t.expires_at > now() AND `+known+`
			AND (c.app_id IS NOT NULL OR c.assistant = ANY(s.allowed))`, digest(token), oauth.RefreshLife).
		Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.LastLogin, &c.ID, &c.Assistant, &c.Write, &c.Setup, &c.CreatedAt, &c.UsedAt)
	return u, c, missing(err)
}

// Grant is what a person allowed when the code for it was given out.
type Grant struct {
	// Assistant is empty for an app, which has a secret instead.
	Assistant                        string
	ClientID, RedirectURI, Challenge string
	secretHash                       []byte
}

// Secret reports whether this is the secret of the app.
func (g *Grant) Secret(secret string) bool {
	return subtle.ConstantTimeCompare(g.secretHash, digest(secret)) == 1
}

type Tokens struct {
	Access, Refresh string
	Write, Setup    bool
}

// Exchange gives an assistant new tokens for a code or a refresh token, if
// check agrees. It returns ErrNotFound for a token that is unknown or expired,
// and ErrReused for one that was used before.
func (s *Store) Exchange(ctx context.Context, kind, token string, check func(*Grant) error) (*Tokens, error) {
	out := &Tokens{Refresh: token}
	reused := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var g Grant
		var id int64
		var late bool
		err := tx.QueryRow(ctx, `SELECT c.id, coalesce(c.assistant, ''), c.client_id, c.redirect_uri, c.challenge, c.write AND s.write, c.setup AND s.setup, a.secret_hash,
				t.used_at IS NOT NULL AND (t.kind = 'code' OR t.used_at < now() - $4::interval)
			FROM connection_tokens t JOIN connections c ON c.id = t.connection_id JOIN users u ON u.id = c.user_id
			CROSS JOIN assistant_settings s LEFT JOIN apps a ON a.id = c.app_id
			WHERE t.token_hash = $1 AND t.kind = $3 AND t.expires_at > now() AND `+known+` FOR UPDATE OF t`,
			digest(token), oauth.RefreshLife, kind, oauth.Grace).
			Scan(&id, &g.Assistant, &g.ClientID, &g.RedirectURI, &g.Challenge, &out.Write, &out.Setup, &g.secretHash, &late)
		if err != nil {
			return missing(err)
		}
		if err := check(&g); err != nil {
			return err
		}
		if late {
			reused = true
			_, err := tx.Exec(ctx, `DELETE FROM connections WHERE id = $1`, id)
			return err
		}
		if out.Access, err = addToken(ctx, tx, id, "access", oauth.AccessLife); err != nil {
			return err
		}
		if kind == "refresh" && !oauth.Rotates(g.Assistant) {
			_, err = tx.Exec(ctx, `UPDATE connection_tokens SET expires_at = now() + $2 WHERE token_hash = $1`, digest(token), oauth.RefreshLife)
		} else if out.Refresh, err = addToken(ctx, tx, id, "refresh", oauth.RefreshLife); err == nil {
			_, err = tx.Exec(ctx, `UPDATE connection_tokens SET used_at = coalesce(used_at, now()), expires_at = least(expires_at, now() + interval '7 days')
				WHERE token_hash = $1`, digest(token))
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE connections SET used_at = now() WHERE id = $1`, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	if reused {
		return nil, ErrReused
	}
	return out, nil
}

// cleanConnections deletes expired tokens, and connections without any. These
// were never finished, or not used for a long time.
func (s *Store) cleanConnections(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `WITH expired AS (DELETE FROM connection_tokens WHERE expires_at < now())
		DELETE FROM connections c WHERE NOT EXISTS (
			SELECT FROM connection_tokens t WHERE t.connection_id = c.id AND t.expires_at >= now())`)
	return err
}
