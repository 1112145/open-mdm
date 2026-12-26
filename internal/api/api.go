// Package api exposes the store over HTTP and serves the web app.
package api

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/1112145/open-mdm/internal/model"
	"github.com/1112145/open-mdm/internal/store"
)

const (
	maxBatch = 1000
	maxBody  = 10 << 20
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

type server struct{ store *store.Store }

// New returns the HTTP handler. An empty token turns authentication off.
func New(s *store.Store, web fs.FS, token string) http.Handler {
	h := &server{s}
	api := http.NewServeMux()
	api.HandleFunc("GET /api/v1/models", h.models)
	api.HandleFunc("POST /api/v1/domains/{domain}/records", h.ingest)
	api.HandleFunc("GET /api/v1/domains/{domain}/golden", h.listGolden)
	api.HandleFunc("GET /api/v1/domains/{domain}/reviews", h.listReviews)
	api.HandleFunc("GET /api/v1/golden/{id}", h.getGolden)
	api.HandleFunc("POST /api/v1/reviews/{id}", h.decide)
	api.HandleFunc("POST /api/v1/source-records/{id}/split", h.split)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := s.Ping(r.Context()); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok"))
	})
	mux.Handle("/api/", requireToken(token, api))
	mux.Handle("/", http.FileServerFS(web))
	return mux
}

func requireToken(token string, next http.Handler) http.Handler {
	if token == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			writeError(w, http.StatusUnauthorized, "missing or wrong API token")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *server) models(w http.ResponseWriter, _ *http.Request) {
	out := make([]*model.Model, 0, len(h.store.Models))
	for _, m := range h.store.Models {
		out = append(out, m)
	}
	slices.SortFunc(out, func(a, b *model.Model) int { return strings.Compare(a.Name, b.Name) })
	writeJSON(w, map[string]any{"models": out})
}

func (h *server) domain(w http.ResponseWriter, r *http.Request) (*model.Model, bool) {
	m, ok := h.store.Models[r.PathValue("domain")]
	if !ok {
		writeError(w, http.StatusNotFound, "unknown domain")
	}
	return m, ok
}

func (h *server) ingest(w http.ResponseWriter, r *http.Request) {
	m, ok := h.domain(w, r)
	if !ok {
		return
	}
	var body struct {
		Records []store.Input `json:"records"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if len(body.Records) == 0 || len(body.Records) > maxBatch {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("send 1 to %d records", maxBatch))
		return
	}
	for i, rec := range body.Records {
		err := m.Check(rec.Attributes)
		if rec.Source == "" || rec.SourceID == "" {
			err = errors.New("source and source_id are required")
		}
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, fmt.Sprintf("record %d: %v", i, err))
			return
		}
	}
	results, err := h.store.Ingest(r.Context(), m, body.Records)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, map[string]any{"results": results})
}

func (h *server) listGolden(w http.ResponseWriter, r *http.Request) {
	m, ok := h.domain(w, r)
	if !ok {
		return
	}
	limit, ok := limitParam(w, r)
	if !ok {
		return
	}
	after := r.URL.Query().Get("after")
	if after != "" && !uuidPattern.MatchString(after) {
		writeError(w, http.StatusBadRequest, "after must be a golden record id")
		return
	}
	items, err := h.store.ListGolden(r.Context(), m.Name, r.URL.Query().Get("q"), after, limit)
	if err != nil {
		fail(w, r, err)
		return
	}
	next := ""
	if len(items) == limit {
		next = items[limit-1].ID
	}
	writeJSON(w, map[string]any{"items": items, "next": next})
}

func (h *server) getGolden(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	g, err := h.store.GetGolden(r.Context(), id)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, g)
}

func (h *server) listReviews(w http.ResponseWriter, r *http.Request) {
	m, ok := h.domain(w, r)
	if !ok {
		return
	}
	limit, ok := limitParam(w, r)
	if !ok {
		return
	}
	items, err := h.store.ListReviews(r.Context(), m.Name, limit)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, map[string]any{"items": items})
}

func (h *server) decide(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var body struct {
		Decision string `json:"decision"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Decision != "merge" && body.Decision != "reject" {
		writeError(w, http.StatusBadRequest, `decision must be "merge" or "reject"`)
		return
	}
	if err := h.store.Decide(r.Context(), id, body.Decision == "merge"); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *server) split(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	golden, err := h.store.Split(r.Context(), id)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, map[string]string{"golden_id": golden})
}

func idParam(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "not found")
	}
	return id, err == nil
}

func limitParam(w http.ResponseWriter, r *http.Request) (int, bool) {
	raw := r.URL.Query().Get("limit")
	if raw == "" {
		return 50, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 200 {
		writeError(w, http.StatusBadRequest, "limit must be 1 to 200")
		return 0, false
	}
	return n, true
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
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
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not found")
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, err.Error())
	default:
		slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}
