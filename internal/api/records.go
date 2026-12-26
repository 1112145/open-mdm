package api

import (
	"fmt"
	"net/http"

	"github.com/1112145/open-mdm/internal/store"
)

func (h *server) models(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.ListModels(r.Context())
	reply(w, r, map[string]any{"models": items}, err)
}

func (h *server) listGolden(w http.ResponseWriter, r *http.Request) {
	limit, ok := limitParam(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	after := q.Get("after")
	if after != "" && !uuidPattern.MatchString(after) {
		writeError(w, http.StatusBadRequest, "after must be a golden record id")
		return
	}
	if _, err := h.store.Model(r.Context(), r.PathValue("domain")); err != nil {
		fail(w, r, err)
		return
	}
	items, err := h.store.ListGolden(r.Context(), r.PathValue("domain"), q.Get("q"), after, limit)
	out := list(items)
	out["next"] = ""
	if len(items) == limit {
		out["next"] = items[limit-1].ID
	}
	reply(w, r, out, err)
}

func (h *server) lookup(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	bySource := q.Get("source") != "" && q.Get("source_id") != ""
	byValue := q.Get("attribute") != "" && q.Get("value") != ""
	if bySource == byValue {
		writeError(w, http.StatusBadRequest, "give either source and source_id, or attribute and value")
		return
	}
	items, err := h.store.Lookup(r.Context(), r.PathValue("domain"), q.Get("source"), q.Get("source_id"), q.Get("attribute"), q.Get("value"))
	reply(w, r, list(items), err)
}

func (h *server) getGolden(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathUUID(w, r); ok {
		g, err := h.store.GetGolden(r.Context(), id)
		reply(w, r, g, err)
	}
}

func (h *server) changes(w http.ResponseWriter, r *http.Request) {
	after, ok := number(w, r, "after", 0, 0, 1<<62)
	if !ok {
		return
	}
	limit, ok := number(w, r, "limit", 100, 1, 1000)
	if !ok {
		return
	}
	items, err := h.store.Changes(r.Context(), r.URL.Query().Get("domain"), after, int(limit))
	out := list(items)
	out["next"] = after
	if len(items) > 0 {
		out["next"] = items[len(items)-1].Position
	}
	reply(w, r, out, err)
}

// ownSource holds a source key to records of its source.
func ownSource(w http.ResponseWriter, r *http.Request, records []store.Input) bool {
	p := who(r)
	if !p.Key {
		return true
	}
	for i := range records {
		if records[i].Source != p.Source {
			writeError(w, http.StatusForbidden, fmt.Sprintf("record %d: this key may only load records of source %q", i, p.Source))
			return false
		}
	}
	return true
}

func (h *server) ingest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Records []store.Input `json:"records"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if len(body.Records) == 0 || len(body.Records) > maxBatch {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("send 1 to %d records, or use loads for more", maxBatch))
		return
	}
	if !ownSource(w, r, body.Records) {
		return
	}
	results, err := h.store.Ingest(r.Context(), r.PathValue("domain"), who(r).Name, body.Records)
	reply(w, r, map[string]any{"results": results}, err)
}

func (h *server) startLoad(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name    string        `json:"name"`
		Records []store.Input `json:"records"`
	}
	if !readJSONUpTo(w, r, &body, maxUpload) || !ownSource(w, r, body.Records) {
		return
	}
	i := 0
	id, err := h.store.StartLoad(r.Context(), r.PathValue("domain"), body.Name, who(r).Name, func() (store.Row, bool, error) {
		if i == len(body.Records) {
			return store.Row{}, false, nil
		}
		i++
		return store.Row{Line: int64(i), Record: body.Records[i-1]}, true, nil
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	accepted(w, id)
}

func accepted(w http.ResponseWriter, id int64) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Location", fmt.Sprintf("/api/v1/jobs/%d", id))
	w.WriteHeader(http.StatusAccepted)
	_, _ = fmt.Fprintf(w, "{\"job_id\":%d}\n", id)
}

func (h *server) getJob(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	j, err := h.store.GetJob(r.Context(), id)
	if p := who(r); err == nil && p.Key && j.Actor != p.Name {
		err = store.ErrNotFound
	}
	reply(w, r, j, err)
}

func (h *server) listJobs(w http.ResponseWriter, r *http.Request) {
	if limit, ok := limitParam(w, r); ok {
		items, err := h.store.ListJobs(r.Context(), limit)
		reply(w, r, list(items), err)
	}
}

func (h *server) listReviews(w http.ResponseWriter, r *http.Request) {
	if limit, ok := limitParam(w, r); ok {
		items, err := h.store.ListReviews(r.Context(), r.PathValue("domain"), limit)
		reply(w, r, list(items), err)
	}
}

func (h *server) decide(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var body struct {
		Decision string `json:"decision"`
	}
	if !ok || !readJSON(w, r, &body) {
		return
	}
	if body.Decision != "merge" && body.Decision != "reject" {
		writeError(w, http.StatusBadRequest, `decision must be "merge" or "reject"`)
		return
	}
	done(w, r, h.store.Decide(r.Context(), id, body.Decision == "merge", who(r).Name))
}

func (h *server) split(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		golden, err := h.store.Split(r.Context(), id, who(r).Name)
		reply(w, r, map[string]string{"golden_id": golden}, err)
	}
}

func (h *server) setValue(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r)
	var body struct {
		Value string `json:"value"`
	}
	if ok && readJSON(w, r, &body) {
		done(w, r, h.store.SetValue(r.Context(), id, r.PathValue("attribute"), &body.Value, who(r).Name))
	}
}

func (h *server) clearValue(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathUUID(w, r); ok {
		done(w, r, h.store.SetValue(r.Context(), id, r.PathValue("attribute"), nil, who(r).Name))
	}
}

func (h *server) deleteSource(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		done(w, r, h.store.DeleteSource(r.Context(), id, who(r).Name))
	}
}

func (h *server) erase(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathUUID(w, r); ok {
		done(w, r, h.store.Erase(r.Context(), id, who(r).Name))
	}
}

func (h *server) export(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathUUID(w, r); ok {
		e, err := h.store.Export(r.Context(), id, who(r).Name)
		if err == nil {
			w.Header().Set("Content-Disposition", `attachment; filename="record-`+e.ID+`.json"`)
		}
		reply(w, r, e, err)
	}
}
