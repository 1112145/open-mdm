// Package auth signs people in through an OpenID Connect or OAuth 2.0 provider
// and decides who is behind a request.
package auth

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/1112145/open-mdm/internal/store"
)

type Role int

// Each role may do everything the one before it may.
const (
	None Role = iota
	Viewer
	Steward
	Admin
)

// RoleOf returns the role with this name, or -1.
func RoleOf(name string) Role {
	return Role(slices.Index([]string{"", "viewer", "steward", "admin"}, name))
}

func (r Role) String() string { return [...]string{"", "viewer", "steward", "admin"}[r] }

// Principal is the person or program behind a request.
type Principal struct {
	Name string
	Role Role
	// Key is set for API keys. With a Source the key may only load records of
	// that source; without one it may only read.
	Key    bool
	Source string
	// UserID is set for people who have signed in.
	UserID int64
}

type Config struct {
	PublicURL string // address people use, such as https://mdm.example.com

	// OpenID Connect: Issuer is enough, the rest is discovered.
	Issuer string
	// Plain OAuth 2.0: the three endpoints of a provider without discovery.
	AuthURL, TokenURL, UserInfoURL string

	ClientID, ClientSecret string
	Scopes                 []string
	// Fields of the user information that hold the identity.
	SubjectField, EmailField, NameField string

	AdminEmails []string
	DefaultRole string
	SessionLife time.Duration

	// Insecure lets everyone in as administrator. For local use only.
	Insecure bool
}

type Auth struct {
	cfg      Config
	store    *store.Store
	oauth    oauth2.Config
	provider string // identifies the provider in the users table
	verifier *oidc.IDTokenVerifier
	oidc     *oidc.Provider
}

func New(ctx context.Context, cfg Config, s *store.Store) (*Auth, error) {
	a := &Auth{cfg: cfg, store: s}
	if cfg.Insecure {
		if cfg.Issuer != "" || cfg.AuthURL != "" {
			return nil, errors.New("MDM_INSECURE_NO_AUTH cannot be combined with a sign-in provider")
		}
		return a, nil
	}
	if cfg.Issuer == "" && (cfg.AuthURL == "" || cfg.TokenURL == "" || cfg.UserInfoURL == "") {
		return nil, errors.New("no sign-in provider: set MDM_OIDC_ISSUER, or MDM_OAUTH_AUTH_URL, MDM_OAUTH_TOKEN_URL and MDM_OAUTH_USERINFO_URL; for local use only, set MDM_INSECURE_NO_AUTH=true")
	}
	if cfg.Issuer != "" && cfg.AuthURL != "" {
		return nil, errors.New("set either MDM_OIDC_ISSUER or the MDM_OAUTH_ addresses, not both")
	}
	u, err := url.Parse(cfg.PublicURL)
	if err != nil || u.Host == "" || cfg.ClientID == "" {
		return nil, errors.New("MDM_PUBLIC_URL and MDM_OAUTH_CLIENT_ID are required for sign-in")
	}
	if RoleOf(cfg.DefaultRole) < 0 || cfg.DefaultRole == "admin" {
		return nil, errors.New("MDM_DEFAULT_ROLE must be empty, viewer or steward")
	}
	a.oauth = oauth2.Config{
		ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret, Scopes: cfg.Scopes,
		RedirectURL: strings.TrimRight(cfg.PublicURL, "/") + "/auth/callback",
	}
	if cfg.Issuer != "" {
		if a.oidc, err = oidc.NewProvider(ctx, cfg.Issuer); err != nil {
			return nil, fmt.Errorf("read the sign-in provider's settings: %w", err)
		}
		a.provider = cfg.Issuer
		a.oauth.Endpoint = a.oidc.Endpoint()
		a.verifier = a.oidc.Verifier(&oidc.Config{ClientID: cfg.ClientID})
		if len(a.oauth.Scopes) == 0 {
			a.oauth.Scopes = []string{oidc.ScopeOpenID, "email", "profile"}
		}
		if !slices.Contains(a.oauth.Scopes, oidc.ScopeOpenID) {
			return nil, errors.New(`MDM_OAUTH_SCOPES must include "openid" with MDM_OIDC_ISSUER`)
		}
	} else {
		a.provider = cfg.UserInfoURL
		a.oauth.Endpoint = oauth2.Endpoint{AuthURL: cfg.AuthURL, TokenURL: cfg.TokenURL}
	}
	return a, nil
}

// PublicURL is the address people use, or empty while sign-in is off.
func (a *Auth) PublicURL() string {
	if a.cfg.Insecure {
		return ""
	}
	return strings.TrimRight(a.cfg.PublicURL, "/")
}

func (a *Auth) secure() bool { return strings.HasPrefix(a.cfg.PublicURL, "https://") }

// The __Host- prefix makes browsers refuse a cookie planted by a sibling domain.
func (a *Auth) cookieName(name string) string {
	if a.secure() {
		return "__Host-" + name
	}
	return name
}

func (a *Auth) setCookie(w http.ResponseWriter, name, value string, life time.Duration) {
	http.SetCookie(w, &http.Cookie{Name: a.cookieName(name), Value: value, Path: "/", MaxAge: int(life.Seconds()),
		HttpOnly: true, Secure: a.secure(), SameSite: http.SameSiteLaxMode})
}

// Routes adds the sign-in pages.
func (a *Auth) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /auth/login", a.login)
	mux.HandleFunc("GET /auth/callback", a.callback)
	mux.HandleFunc("POST /auth/logout", a.logout)
}

const signInTime = 10 * time.Minute

func (a *Auth) login(w http.ResponseWriter, r *http.Request) {
	if a.cfg.Insecure {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	state, nonce, verifier := store.NewSecret(), store.NewSecret(), oauth2.GenerateVerifier()
	a.setCookie(w, "mdm_signin", state+"."+nonce+"."+verifier, signInTime)
	options := []oauth2.AuthCodeOption{oauth2.S256ChallengeOption(verifier)}
	if a.verifier != nil {
		options = append(options, oidc.Nonce(nonce))
	}
	// For another account than the one the browser is signed in with at the provider.
	if r.FormValue("prompt") == "login" {
		options = append(options, oauth2.SetAuthURLParam("prompt", "login"))
	}
	http.Redirect(w, r, a.oauth.AuthCodeURL(state, options...), http.StatusSeeOther)
}

func (a *Auth) callback(w http.ResponseWriter, r *http.Request) {
	if a.cfg.Insecure {
		http.NotFound(w, r)
		return
	}
	cookie, err := r.Cookie(a.cookieName("mdm_signin"))
	a.setCookie(w, "mdm_signin", "", -time.Second)
	var part []string
	if err == nil {
		part = strings.Split(cookie.Value, ".")
	}
	if len(part) != 3 || subtle.ConstantTimeCompare([]byte(part[0]), []byte(r.FormValue("state"))) != 1 {
		refuse(w, "This sign-in has expired. Go back and try again.", "Lượt đăng nhập này đã hết hạn. Hãy quay lại và thử lần nữa.", http.StatusBadRequest)
		return
	}
	if e := r.FormValue("error"); e != "" {
		slog.Warn("sign-in refused by the provider", "error", e, "description", r.FormValue("error_description"))
		refuse(w, "The sign-in provider refused the request.", "Dịch vụ đăng nhập đã từ chối yêu cầu.", http.StatusForbidden)
		return
	}
	id, err := a.identify(r.Context(), r.FormValue("code"), part[1], part[2])
	if err != nil {
		slog.Warn("sign-in failed", "error", err)
		refuse(w, "Sign-in failed. Ask an administrator to check the log.", "Đăng nhập không thành công. Hãy nhờ quản trị viên xem nhật ký.", http.StatusForbidden)
		return
	}
	admin := id.email != "" && !id.emailUnverified && slices.ContainsFunc(a.cfg.AdminEmails, func(e string) bool { return strings.EqualFold(e, id.email) })
	token, err := a.store.SignIn(r.Context(), a.provider, id.subject, id.email, id.name, a.cfg.DefaultRole, admin, a.cfg.SessionLife)
	if err != nil {
		slog.Error("open session", "error", err)
		refuse(w, "Sign-in failed.", "Đăng nhập không thành công.", http.StatusInternalServerError)
		return
	}
	a.setCookie(w, "mdm_session", token, a.cfg.SessionLife)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

type identity struct {
	subject, email, name string
	emailUnverified      bool
}

func (a *Auth) identify(ctx context.Context, code, nonce, verifier string) (*identity, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	token, err := a.oauth.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return nil, fmt.Errorf("exchange code: %w", err)
	}
	claims := map[string]any{}
	if a.verifier != nil {
		raw, _ := token.Extra("id_token").(string)
		idToken, err := a.verifier.Verify(ctx, raw)
		if err != nil {
			return nil, fmt.Errorf("check id token: %w", err)
		}
		if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(nonce)) != 1 {
			return nil, errors.New("the id token has the wrong nonce")
		}
		if err := idToken.Claims(&claims); err != nil {
			return nil, err
		}
		if _, ok := claims["email"]; !ok && a.oidc.UserInfoEndpoint() != "" {
			// Some providers give the email only here.
			info, err := a.oidc.UserInfo(ctx, oauth2.StaticTokenSource(token))
			if err != nil {
				return nil, fmt.Errorf("read user information: %w", err)
			}
			if info.Subject != idToken.Subject {
				return nil, errors.New("the user information belongs to someone else")
			}
			if err := info.Claims(&claims); err != nil {
				return nil, err
			}
		}
		claims["sub"] = idToken.Subject
	} else if err := a.userInfo(ctx, token, &claims); err != nil {
		return nil, err
	}
	id := &identity{subject: field(claims, a.cfg.SubjectField, "sub", "id"),
		email: field(claims, a.cfg.EmailField, "email"), name: field(claims, a.cfg.NameField, "name", "login")}
	if a.verifier != nil {
		id.subject = field(claims, "sub")
	}
	if id.subject == "" {
		return nil, errors.New("the provider sent no user id; set MDM_OAUTH_SUBJECT_FIELD")
	}
	switch v := claims["email_verified"].(type) {
	case bool:
		id.emailUnverified = !v
	case string:
		id.emailUnverified = v != "true"
	}
	return id, nil
}

func (a *Auth) userInfo(ctx context.Context, token *oauth2.Token, claims *map[string]any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.cfg.UserInfoURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	res, err := a.oauth.Client(ctx, token).Do(req)
	if err != nil {
		return fmt.Errorf("read user information: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("read user information: %s", res.Status)
	}
	d := json.NewDecoder(io.LimitReader(res.Body, 1<<20))
	d.UseNumber() // numeric ids must keep every digit
	if err := d.Decode(claims); err != nil {
		return fmt.Errorf("read user information: %w", err)
	}
	return nil
}

func field(claims map[string]any, names ...string) string {
	for _, n := range names {
		if n == "" {
			continue
		}
		switch v := claims[n].(type) {
		case string:
			if v != "" {
				return v
			}
		case json.Number:
			return v.String()
		}
	}
	return ""
}

// refuse answers in both languages: the browser is on a page of its own here,
// outside the web app and its choice of language.
func refuse(w http.ResponseWriter, english, vietnamese string, status int) {
	http.Error(w, english+"\n"+vietnamese, status)
}

func (a *Auth) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(a.cookieName("mdm_session")); err == nil {
		if err := a.store.SignOut(r.Context(), c.Value); err != nil {
			slog.Error("sign out", "error", err)
			http.Error(w, "Sign-out failed.", http.StatusInternalServerError)
			return
		}
	}
	a.setCookie(w, "mdm_session", "", -time.Second)
	w.WriteHeader(http.StatusNoContent)
}

// Identify returns who sent the request, or nil for nobody.
func (a *Auth) Identify(r *http.Request) (*Principal, error) {
	if a.cfg.Insecure {
		return &Principal{Name: "local", Role: Admin}, nil
	}
	if key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		k, err := a.store.UseKey(r.Context(), key)
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return &Principal{Name: "key:" + k.Name, Key: true, Source: k.Source}, nil
	}
	c, err := r.Cookie(a.cookieName("mdm_session"))
	if err != nil {
		return nil, nil //nolint:nilerr // no cookie means nobody
	}
	u, err := a.store.SessionUser(r.Context(), c.Value)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &Principal{Name: u.Actor(), Role: RoleOf(u.Role), UserID: u.ID}, nil
}
