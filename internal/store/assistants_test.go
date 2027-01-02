package store

import (
	"errors"
	"testing"
	"time"

	"github.com/1112145/open-mdm/internal/oauth"
)

func TestConnectionsEnd(t *testing.T) {
	s, ctx := open(t), t.Context()
	change := func(sql string) {
		t.Helper()
		if _, err := s.pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SetAssistants(ctx, oauth.Assistants, true, false, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SignIn(ctx, "test", "an", "an@example.com", "An", "steward", false, time.Hour); err != nil {
		t.Fatal(err)
	}
	users, err := s.ListUsers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	an := users[0].ID
	agree := func(*Grant) error { return nil }
	connect := func(assistant string) *Tokens {
		t.Helper()
		code, err := s.Connect(ctx, an, Permission{Name: assistant, Write: true, ClientID: assistant}, "test")
		if err != nil {
			t.Fatal(err)
		}
		tokens, err := s.Exchange(ctx, "code", code, agree)
		if err != nil || !tokens.Write {
			t.Fatalf("%+v %v", tokens, err)
		}
		if _, err := s.Exchange(ctx, "refresh", code, agree); !errors.Is(err, ErrNotFound) {
			t.Errorf("a code worked as a refresh token: %v", err)
		}
		return tokens
	}
	works := func(tokens *Tokens, want bool) {
		t.Helper()
		u, c, err := s.AssistantUser(ctx, tokens.Access)
		if want && (err != nil || u.ID != an || !c.Write) || !want && !errors.Is(err, ErrNotFound) {
			t.Errorf("want %v, got %+v %+v %v", want, u, c, err)
		}
	}
	renew := func(token string, want error) *Tokens {
		t.Helper()
		tokens, err := s.Exchange(ctx, "refresh", token, agree)
		if !errors.Is(err, want) {
			t.Errorf("got %v, want %v", err, want)
		}
		return tokens
	}

	// Each refresh token works once, and a little longer in case the answer was lost.
	claude := connect(oauth.Claude)
	works(claude, true)
	next := renew(claude.Refresh, nil)
	if next.Refresh == claude.Refresh || next.Access == claude.Access {
		t.Error("the tokens are the old ones")
	}
	renew(claude.Refresh, nil)
	change(`UPDATE connection_tokens SET used_at = used_at - interval '6 minutes'`)
	renew(claude.Refresh, ErrReused)
	works(next, false)
	renew(next.Refresh, ErrNotFound)

	// Gemini keeps its refresh token for good.
	gemini := connect(oauth.Gemini)
	if again := renew(gemini.Refresh, nil); again.Refresh != gemini.Refresh {
		t.Error("Gemini got another refresh token")
	}

	// A code works once, and a stolen one ends the connection.
	code, err := s.Connect(ctx, an, Permission{Name: oauth.ChatGPT, ClientID: oauth.ChatGPT}, "test")
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := s.Exchange(ctx, "code", code, agree)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Exchange(ctx, "code", code, agree); !errors.Is(err, ErrReused) {
		t.Errorf("the code worked twice: %v", err)
	}
	works(tokens, false)

	// Everything that stops a person or an assistant does so at once.
	claude = connect(oauth.Claude)
	for name, undo := range map[string][2]string{
		"no role":            {`UPDATE users SET role = ''`, `UPDATE users SET role = 'steward'`},
		"no sign-in":         {`UPDATE users SET last_login = now() - interval '31 days'`, `UPDATE users SET last_login = now() - interval '29 days'`},
		"assistant off":      {`UPDATE assistant_settings SET allowed = '{gemini}'`, `UPDATE assistant_settings SET allowed = '{claude,gemini}'`},
		"access token ended": {`UPDATE connection_tokens SET expires_at = now() - interval '1 second' WHERE kind = 'access'`, `UPDATE connection_tokens SET expires_at = now() + interval '1 day'`},
	} {
		t.Log(name)
		change(undo[0])
		works(claude, false)
		if name == "no role" || name == "no sign-in" {
			renew(claude.Refresh, ErrNotFound)
		}
		change(undo[1])
		works(claude, true)
	}

	// The clean-up removes what has expired, and only that.
	change(`UPDATE connection_tokens SET expires_at = now() - interval '1 second' WHERE connection_id = (SELECT id FROM connections WHERE assistant = 'gemini')`)
	if err := s.cleanConnections(ctx); err != nil {
		t.Fatal(err)
	}
	mine, err := s.Connections(ctx, an)
	if err != nil || len(mine) != 1 || mine[0].Assistant != oauth.Claude {
		t.Errorf("%+v %v", mine, err)
	}
	var left int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM connections`).Scan(&left); err != nil || left != 1 {
		t.Errorf("%d connections are left: %v", left, err)
	}
}
