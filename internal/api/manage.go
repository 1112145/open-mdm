package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/1112145/open-mdm/internal/model"
	"github.com/1112145/open-mdm/internal/store"
)

func (h *server) quality(w http.ResponseWriter, r *http.Request) {
	q, err := h.store.Quality(r.Context(), r.PathValue("domain"), nil)
	reply(w, r, q, err)
}

func (h *server) drawSample(w http.ResponseWriter, r *http.Request) {
	n, err := h.store.DrawSample(r.Context(), r.PathValue("domain"), 50, who(r).Name)
	reply(w, r, map[string]int{"pairs": n}, err)
}

func (h *server) qualityPairs(w http.ResponseWriter, r *http.Request) {
	limit, ok := limitParam(w, r)
	if !ok {
		return
	}
	items, left, err := h.store.UnlabelledPairs(r.Context(), r.PathValue("domain"), limit)
	out := list(items)
	out["left"] = left
	reply(w, r, out, err)
}

func (h *server) labelPair(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var body struct {
		Same *bool `json:"same"`
	}
	if !ok || !readJSON(w, r, &body) {
		return
	}
	if body.Same == nil {
		writeError(w, http.StatusBadRequest, "same must be true or false")
		return
	}
	done(w, r, h.store.LabelPair(r.Context(), id, *body.Same, who(r).Name))
}

type modelBody struct {
	Model   model.Model `json:"model"`
	BasedOn int         `json:"based_on"`
}

func readModel(w http.ResponseWriter, r *http.Request) (*modelBody, bool) {
	var body modelBody
	if !readJSON(w, r, &body) {
		return nil, false
	}
	if body.Model.Name != r.PathValue("domain") {
		writeError(w, http.StatusUnprocessableEntity, "the model's name must be the domain in the address")
		return nil, false
	}
	if err := body.Model.Validate(); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return nil, false
	}
	return &body, true
}

func (h *server) compareRules(w http.ResponseWriter, r *http.Request) {
	if body, ok := readModel(w, r); ok {
		c, err := h.store.Quality(r.Context(), body.Model.Name, &body.Model)
		reply(w, r, c, err)
	}
}

func (h *server) suggest(w http.ResponseWriter, r *http.Request) {
	c, err := h.store.Suggest(r.Context(), r.PathValue("domain"))
	reply(w, r, c, err)
}

func (h *server) train(w http.ResponseWriter, r *http.Request) {
	c, err := h.store.TrainStatistical(r.Context(), r.PathValue("domain"))
	reply(w, r, c, err)
}

func (h *server) modelHistory(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.ModelHistory(r.Context(), r.PathValue("domain"))
	reply(w, r, list(items), err)
}

func (h *server) previewModel(w http.ResponseWriter, r *http.Request) {
	if body, ok := readModel(w, r); ok {
		e, err := h.store.Preview(r.Context(), &body.Model)
		reply(w, r, e, err)
	}
}

func (h *server) saveModel(w http.ResponseWriter, r *http.Request) {
	if body, ok := readModel(w, r); ok {
		version, err := h.store.SaveModel(r.Context(), &body.Model, body.BasedOn, who(r).Name)
		reply(w, r, map[string]int{"version": version}, err)
	}
}

func (h *server) codeLists(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.CodeLists(r.Context())
	reply(w, r, list(items), err)
}

func (h *server) saveCodeList(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Label    string          `json:"label"`
		Codes    []store.Code    `json:"codes"`
		Mappings []store.Mapping `json:"mappings"`
	}
	if readJSON(w, r, &body) {
		done(w, r, h.store.SaveCodeList(r.Context(), store.CodeList{Name: r.PathValue("name"), Label: body.Label,
			Codes: body.Codes, Mappings: body.Mappings}, who(r).Name))
	}
}

func (h *server) listAudit(w http.ResponseWriter, r *http.Request) {
	before, ok := number(w, r, "before", 0, 0, 1<<62)
	if !ok {
		return
	}
	if limit, ok := limitParam(w, r); ok {
		items, err := h.store.ListAudit(r.Context(), before, limit)
		reply(w, r, list(items), err)
	}
}

func (h *server) listUsers(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.ListUsers(r.Context())
	reply(w, r, list(items), err)
}

func (h *server) setRole(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var body struct {
		Role string `json:"role"`
	}
	if ok && readJSON(w, r, &body) {
		done(w, r, h.store.SetRole(r.Context(), id, body.Role, who(r).Name))
	}
}

func (h *server) listKeys(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.ListKeys(r.Context())
	reply(w, r, list(items), err)
}

func (h *server) createKey(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name   string `json:"name"`
		Source string `json:"source"`
	}
	if readJSON(w, r, &body) {
		key, err := h.store.CreateKey(r.Context(), body.Name, body.Source, who(r).Name)
		reply(w, r, map[string]string{"key": key}, err)
	}
}

func (h *server) revokeKey(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		done(w, r, h.store.RevokeKey(r.Context(), id, who(r).Name))
	}
}

func (h *server) listWebhooks(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.ListWebhooks(r.Context())
	reply(w, r, list(items), err)
}

// newWebhook returns the secret once. Administrators cannot see it again.
func (h *server) newWebhook(ctx context.Context, address, actor string) (id int64, secret string, err error) {
	if u, err := url.Parse(address); err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" || u.User != nil {
		return 0, "", fmt.Errorf("%w: url must be an http or https address without a password", store.ErrInvalid)
	}
	secret = store.NewSecret()
	id, err = h.store.AddWebhook(ctx, address, secret, actor)
	return id, secret, err
}

func (h *server) addWebhook(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL string `json:"url"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	id, secret, err := h.newWebhook(r.Context(), body.URL, who(r).Name)
	reply(w, r, map[string]any{"id": id, "secret": secret}, err)
}

func (h *server) setWebhook(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var body struct {
		Active bool `json:"active"`
	}
	if ok && readJSON(w, r, &body) {
		done(w, r, h.store.SetWebhookActive(r.Context(), id, body.Active, who(r).Name))
	}
}

func (h *server) deleteWebhook(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		done(w, r, h.store.DeleteWebhook(r.Context(), id, who(r).Name))
	}
}
