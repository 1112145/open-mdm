package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/1112145/open-mdm/internal/store"
	"github.com/1112145/open-mdm/internal/testdb"
)

// provider imitates a sign-in service: OpenID Connect when key is used, plain
// OAuth 2.0 otherwise. Tests change its fields to misbehave.
type provider struct {
	*httptest.Server
	t   *testing.T
	key *rsa.PrivateKey

	signWith *rsa.PrivateKey
	claims   map[string]any // added to, or replacing, those of the id token
	user     map[string]any // user information answer

	challenge, nonce, redirect, prompt string
}

func newProvider(t *testing.T) *provider {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &provider{t: t, key: key, signWith: key, claims: map[string]any{}}
	mux := http.NewServeMux()
	p.Server = httptest.NewServer(mux)
	t.Cleanup(p.Close)
	answer := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(v); err != nil {
			t.Error(err)
		}
	}
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, map[string]any{"issuer": p.URL, "authorization_endpoint": p.URL + "/authorize", "token_endpoint": p.URL + "/token",
			"jwks_uri": p.URL + "/keys", "userinfo_endpoint": p.URL + "/user", "id_token_signing_alg_values_supported": []string{"RS256"}})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: key.Public(), KeyID: "k", Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("/authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		p.challenge, p.nonce, p.redirect, p.prompt = q.Get("code_challenge"), q.Get("nonce"), q.Get("redirect_uri"), q.Get("prompt")
		if q.Get("client_id") != "mdm" || q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" {
			t.Errorf("wrong request: %s", r.URL)
		}
		http.Redirect(w, r, p.redirect+"?"+url.Values{"code": {"the-code"}, "state": {q.Get("state")}}.Encode(), http.StatusFound)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		id, secret, ok := r.BasicAuth()
		if !ok {
			id, secret = r.FormValue("client_id"), r.FormValue("client_secret")
		}
		sum := sha256.Sum256([]byte(r.FormValue("code_verifier")))
		if id != "mdm" || secret != "hush" || r.FormValue("code") != "the-code" || base64.RawURLEncoding.EncodeToString(sum[:]) != p.challenge {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: p.signWith}, (&jose.SignerOptions{}).WithHeader("kid", "k"))
		if err != nil {
			t.Error(err)
			return
		}
		claims := map[string]any{"iss": p.URL, "aud": "mdm", "sub": "u1", "nonce": p.nonce,
			"iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix()}
		for k, v := range p.claims {
			claims[k] = v
		}
		token, err := jwt.Signed(signer).Claims(claims).Serialize()
		if err != nil {
			t.Error(err)
			return
		}
		answer(w, map[string]any{"access_token": "access", "token_type": "Bearer", "expires_in": 3600, "id_token": token})
	})
	mux.HandleFunc("/user", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer access" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		answer(w, p.user)
	})
	return p
}

type app struct {
	*httptest.Server
	t       *testing.T
	browser *http.Client
	store   *store.Store
}

// newApp runs the sign-in pages plus /who, which names the signed-in person.
func newApp(t *testing.T, st *store.Store, cfg Config) *app {
	mux := http.NewServeMux()
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	cfg.PublicURL, cfg.ClientID, cfg.ClientSecret, cfg.SessionLife = s.URL, "mdm", "hush", time.Hour
	a, err := New(t.Context(), cfg, st)
	if err != nil {
		t.Fatal(err)
	}
	a.Routes(mux)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		p, err := a.Identify(r)
		if err != nil {
			t.Error(err)
		}
		if p == nil {
			_, _ = io.WriteString(w, "nobody")
			return
		}
		_, _ = io.WriteString(w, p.Name+" "+p.Role.String())
	})
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &app{s, t, &http.Client{Jar: jar}, st}
}

func (a *app) get(path string) (int, string) {
	a.t.Helper()
	res, err := a.browser.Get(a.URL + path)
	if err != nil {
		a.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		a.t.Fatal(err)
	}
	return res.StatusCode, strings.TrimSpace(string(b))
}

func (a *app) want(path string, status int, body string) {
	a.t.Helper()
	if s, b := a.get(path); s != status || body != "" && b != body {
		a.t.Errorf("%s: %d %q, want %d %q", path, s, b, status, body)
	}
}

func openStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(t.Context(), testdb.URL(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	return st
}

func TestOpenIDConnect(t *testing.T) {
	st, p := openStore(t), newProvider(t)
	a := newApp(t, st, Config{Issuer: p.URL, AdminEmails: []string{"Lan@Example.com"}, DefaultRole: "viewer"})

	a.want("/", 200, "nobody")
	p.claims = map[string]any{"email": "an@example.com", "email_verified": true}
	a.want("/auth/login", 200, "an@example.com viewer")

	res, err := a.browser.Post(a.URL+"/auth/logout", "", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	a.want("/", 200, "nobody")

	// An unverified address must not make someone an administrator.
	p.claims = map[string]any{"sub": "u2", "email": "lan@example.com", "email_verified": false}
	a.want("/auth/login", 200, "lan@example.com viewer")
	p.claims["email_verified"] = true
	a.want("/auth/login", 200, "lan@example.com admin")

	// The email may come only from the user information.
	p.claims = map[string]any{"sub": "u3"}
	p.user = map[string]any{"sub": "u3", "email": "hoa@example.com"}
	a.want("/auth/login", 200, "hoa@example.com viewer")
}

func TestAnotherAccount(t *testing.T) {
	st, p := openStore(t), newProvider(t)
	a := newApp(t, st, Config{Issuer: p.URL, DefaultRole: "viewer"})
	p.claims = map[string]any{"email": "an@example.com"}
	for query, want := range map[string]string{"": "", "?prompt=login": "login", "?prompt=none": ""} {
		a.want("/auth/login"+query, 200, "an@example.com viewer")
		if p.prompt != want {
			t.Errorf("%q asks the provider for prompt %q, want %q", query, p.prompt, want)
		}
	}
}

// Microsoft Entra ID sends no email for accounts without a mailbox.
func TestOpenIDConnectOtherEmailField(t *testing.T) {
	st, p := openStore(t), newProvider(t)
	a := newApp(t, st, Config{Issuer: p.URL, EmailField: "preferred_username", AdminEmails: []string{"lan@example.com"}})
	p.claims = map[string]any{"preferred_username": "lan@example.com"}
	p.user = map[string]any{"sub": "u1"}
	a.want("/auth/login", 200, "lan@example.com admin")
}

func TestBadIdentityIsRefused(t *testing.T) {
	st := openStore(t)
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*provider){
		"wrong key":      func(p *provider) { p.signWith = other },
		"other app":      func(p *provider) { p.claims["aud"] = "someone-else" },
		"other issuer":   func(p *provider) { p.claims["iss"] = "https://evil.example.com" },
		"expired":        func(p *provider) { p.claims["exp"] = time.Now().Add(-time.Hour).Unix() },
		"replayed token": func(p *provider) { p.claims["nonce"] = "old" },
		"other user info": func(p *provider) {
			delete(p.claims, "email")
			p.user = map[string]any{"sub": "u9", "email": "boss@example.com"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := newProvider(t)
			p.claims["email"] = "an@example.com"
			change(p)
			a := newApp(t, st, Config{Issuer: p.URL, DefaultRole: "viewer"})
			a.want("/auth/login", 403, "")
			a.want("/", 200, "nobody")
		})
	}
}

func TestCallbackNeedsItsOwnLogin(t *testing.T) {
	st, p := openStore(t), newProvider(t)
	a := newApp(t, st, Config{Issuer: p.URL, DefaultRole: "viewer"})
	// Someone sends a victim a link that finishes the sender's sign-in.
	a.want("/auth/callback?code=the-code&state=x", 400,
		"This sign-in has expired. Go back and try again.\nLượt đăng nhập này đã hết hạn. Hãy quay lại và thử lần nữa.")
	a.browser.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	a.want("/auth/login", 303, "")
	a.want("/auth/callback?code=the-code&state=wrong", 400, "")
	a.want("/auth/callback?code=the-code&state=", 400, "")
}

func TestPlainOAuth2(t *testing.T) {
	st, p := openStore(t), newProvider(t)
	cfg := Config{AuthURL: p.URL + "/authorize", TokenURL: p.URL + "/token", UserInfoURL: p.URL + "/user",
		Scopes: []string{"read:user"}, EmailField: "mail", AdminEmails: []string{"an@example.com"}}
	a := newApp(t, st, cfg)
	// Numeric ids beyond 2^53 must not collide.
	p.user = map[string]any{"id": json.Number("9007199254740993"), "login": "an", "mail": "an@example.com"}
	a.want("/auth/login", 200, "an@example.com admin")
	p.user = map[string]any{"id": json.Number("9007199254740992"), "login": "binh"}
	a.want("/auth/login", 200, "binh")
	users, err := st.ListUsers(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 2 {
		t.Errorf("want 2 users, got %+v", users)
	}
	p.user = map[string]any{"login": "no id"}
	a.want("/auth/login", 403, "")
}

func TestConfigErrors(t *testing.T) {
	for name, cfg := range map[string]Config{
		"nothing":        {},
		"half":           {AuthURL: "http://a", TokenURL: "http://b"},
		"both":           {Issuer: "http://a", AuthURL: "http://a", TokenURL: "http://b", UserInfoURL: "http://c"},
		"insecure+oidc":  {Insecure: true, Issuer: "http://a"},
		"no client":      {AuthURL: "http://a", TokenURL: "http://b", UserInfoURL: "http://c", PublicURL: "http://d"},
		"admin for all":  {AuthURL: "http://a", TokenURL: "http://b", UserInfoURL: "http://c", PublicURL: "http://d", ClientID: "x", DefaultRole: "admin"},
		"unknown role":   {AuthURL: "http://a", TokenURL: "http://b", UserInfoURL: "http://c", PublicURL: "http://d", ClientID: "x", DefaultRole: "boss"},
		"no public name": {AuthURL: "http://a", TokenURL: "http://b", UserInfoURL: "http://c", ClientID: "x"},
	} {
		if _, err := New(t.Context(), cfg, nil); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}
