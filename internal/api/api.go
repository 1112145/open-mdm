// Package api exposes the store over HTTP and serves the web app.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/1112145/open-mdm/internal/auth"
	"github.com/1112145/open-mdm/internal/store"
)

const (
	maxBatch  = 1000
	maxBody   = 10 << 20
	maxUpload = 200 << 20
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

type server struct {
	store *store.Store
	auth  *auth.Auth
	// site is the address people use, or empty while sign-in is off.
	site string
}

// access says who may use a route. API keys never reach routes meant for
// people only.
type access struct {
	role      auth.Role
	readKey   bool // open to read-only keys
	sourceKey bool // open to source keys, which the handler must hold to their source
}

var (
	read    = access{role: auth.Viewer, readKey: true}
	view    = access{role: auth.Viewer}
	steward = access{role: auth.Steward}
	loading = access{role: auth.Steward, sourceKey: true}
	admin   = access{role: auth.Admin}
)

type route struct {
	pattern string
	access  access
	handler func(*server, http.ResponseWriter, *http.Request)
}

// routes is the whole API. Tests walk it to check every role.
var routes = []route{
	{"GET /api/v1/models", read, (*server).models},
	{"GET /api/v1/domains/{domain}/golden", read, (*server).listGolden},
	{"GET /api/v1/domains/{domain}/lookup", read, (*server).lookup},
	{"GET /api/v1/golden/{id}", read, (*server).getGolden},
	{"GET /api/v1/changes", read, (*server).changes},

	{"GET /api/v1/domains/{domain}/reviews", view, (*server).listReviews},
	{"GET /api/v1/domains/{domain}/quality", view, (*server).quality},
	{"GET /api/v1/code-lists", view, (*server).codeLists},
	{"GET /api/v1/permission", view, (*server).askPermission},
	{"POST /api/v1/permission", view, (*server).givePermission},
	{"GET /api/v1/my/assistants", view, (*server).myAssistants},
	{"DELETE /api/v1/my/assistants/{id}", view, (*server).disconnect},

	{"POST /api/v1/domains/{domain}/records", loading, (*server).ingest},
	{"POST /api/v1/domains/{domain}/loads", loading, (*server).startLoad},
	{"GET /api/v1/jobs/{id}", loading, (*server).getJob},

	{"GET /api/v1/jobs", steward, (*server).listJobs},
	{"GET /api/v1/jobs/{id}/bad-rows", steward, (*server).badRows},
	{"POST /api/v1/domains/{domain}/csv/preview", steward, (*server).previewCSV},
	{"POST /api/v1/domains/{domain}/csv", steward, (*server).importCSV},
	{"POST /api/v1/reviews/{id}", steward, (*server).decide},
	{"POST /api/v1/source-records/{id}/split", steward, (*server).split},
	{"PUT /api/v1/golden/{id}/values/{attribute}", steward, (*server).setValue},
	{"DELETE /api/v1/golden/{id}/values/{attribute}", steward, (*server).clearValue},
	{"GET /api/v1/domains/{domain}/quality/pairs", steward, (*server).qualityPairs},
	{"POST /api/v1/quality/pairs/{id}", steward, (*server).labelPair},
	{"PUT /api/v1/code-lists/{name}", steward, (*server).saveCodeList},

	{"DELETE /api/v1/source-records/{id}", admin, (*server).deleteSource},
	{"GET /api/v1/golden/{id}/export", admin, (*server).export},
	{"POST /api/v1/golden/{id}/erase", admin, (*server).erase},
	{"GET /api/v1/audit", admin, (*server).listAudit},
	{"POST /api/v1/domains/{domain}/quality/sample", admin, (*server).drawSample},
	{"POST /api/v1/domains/{domain}/quality/compare", admin, (*server).compareRules},
	{"POST /api/v1/domains/{domain}/quality/suggest", admin, (*server).suggest},
	{"POST /api/v1/domains/{domain}/quality/train", admin, (*server).train},
	{"GET /api/v1/domains/{domain}/model/history", admin, (*server).modelHistory},
	{"POST /api/v1/domains/{domain}/model/preview", admin, (*server).previewModel},
	{"PUT /api/v1/domains/{domain}/model", admin, (*server).saveModel},
	{"GET /api/v1/users", admin, (*server).listUsers},
	{"PUT /api/v1/users/{id}/role", admin, (*server).setRole},
	{"GET /api/v1/keys", admin, (*server).listKeys},
	{"POST /api/v1/keys", admin, (*server).createKey},
	{"DELETE /api/v1/keys/{id}", admin, (*server).revokeKey},
	{"GET /api/v1/webhooks", admin, (*server).listWebhooks},
	{"POST /api/v1/webhooks", admin, (*server).addWebhook},
	{"PUT /api/v1/webhooks/{id}", admin, (*server).setWebhook},
	{"DELETE /api/v1/webhooks/{id}", admin, (*server).deleteWebhook},
	{"GET /api/v1/assistants", admin, (*server).getAssistants},
	{"PUT /api/v1/assistants", admin, (*server).setAssistants},
	{"POST /api/v1/assistants/apps", admin, (*server).addApp},
	{"DELETE /api/v1/assistants/apps/{id}", admin, (*server).deleteApp},
}

// New returns the HTTP handler.
func New(s *store.Store, web fs.FS, a *auth.Auth, m *Metrics) http.Handler {
	h := &server{store: s, auth: a, site: a.PublicURL()}
	mux := http.NewServeMux()
	for _, r := range routes {
		mux.Handle(r.pattern, h.guard(r))
	}
	mux.HandleFunc("GET /api/v1/me", h.me)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) { writeError(w, http.StatusNotFound, "not found") })
	a.Routes(mux)
	h.oauthRoutes(mux)
	mux.Handle("/mcp", h.assistantServer())
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := s.Ping(r.Context()); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok"))
	})
	mux.Handle("/", http.FileServerFS(web))

	// Refuses requests that change data when another site makes the browser
	// send them.
	protection := http.NewCrossOriginProtection()
	for _, path := range fromElsewhere {
		protection.AddInsecureBypassPattern(path)
	}
	return m.measure(secureHeaders(protection.Handler(mux)))
}

func secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		if p := r.URL.Path; p == "/mcp" || strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/oauth/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

type principalKey struct{}

func who(r *http.Request) *auth.Principal {
	return r.Context().Value(principalKey{}).(*auth.Principal)
}

func (a access) allows(p *auth.Principal) bool {
	if !p.Key {
		return p.Role >= a.role
	}
	if p.Source != "" {
		return a.sourceKey
	}
	return a.readKey
}

func (h *server) guard(rt route) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, err := h.auth.Identify(r)
		switch {
		case err != nil:
			fail(w, r, err)
		case p == nil:
			writeError(w, http.StatusUnauthorized, "sign in first")
		case !rt.access.allows(p):
			writeError(w, http.StatusForbidden, "you do not have access to this")
		default:
			rt.handler(h, w, r.WithContext(context.WithValue(r.Context(), principalKey{}, p)))
		}
	})
}

func (h *server) me(w http.ResponseWriter, r *http.Request) {
	p, err := h.auth.Identify(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	if p == nil {
		writeError(w, http.StatusUnauthorized, "sign in first")
		return
	}
	writeJSON(w, map[string]any{"name": p.Name, "role": p.Role.String()})
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "not found")
	}
	return id, err == nil
}

func pathUUID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := r.PathValue("id")
	ok := uuidPattern.MatchString(id)
	if !ok {
		writeError(w, http.StatusNotFound, "not found")
	}
	return id, ok
}

// number reads a whole number from the query string.
func number(w http.ResponseWriter, r *http.Request, name string, fallback, low, high int64) (int64, bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return fallback, true
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < low || n > high {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("%s must be %d to %d", name, low, high))
		return 0, false
	}
	return n, true
}

func limitParam(w http.ResponseWriter, r *http.Request) (int, bool) {
	n, ok := number(w, r, "limit", 50, 1, 200)
	return int(n), ok
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	return readJSONUpTo(w, r, v, maxBody)
}

func readJSONUpTo(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("the request is larger than %d MB", limit>>20))
			return false
		}
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("write response", "error", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

func fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrInvalid):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not found")
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, err.Error())
	case r.Context().Err() != nil:
		// The client left; nobody reads the answer.
	default:
		slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

// reply writes v, or the error.
func reply(w http.ResponseWriter, r *http.Request, v any, err error) {
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, v)
}

func done(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// list wraps a slice so that JSON never holds null.
func list[T any](items []T) map[string]any {
	if items == nil {
		items = []T{}
	}
	return map[string]any{"items": items}
}
