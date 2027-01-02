package api

import (
	"fmt"
	"net/http"

	"github.com/1112145/open-mdm/internal/store"
)

// assistants returns the settings, or answers that nothing can be connected.
func (h *server) assistants(w http.ResponseWriter, r *http.Request) (*store.Assistants, bool) {
	a, err := h.store.Assistants(r.Context())
	if err != nil {
		fail(w, r, err)
		return nil, false
	}
	if h.site == "" || !a.On() {
		writeError(w, http.StatusNotFound, "AI assistants are turned off here")
		return nil, false
	}
	return a, true
}

// getAssistants has an empty address while sign-in is off, because assistants
// need to know for whom they work.
func (h *server) getAssistants(w http.ResponseWriter, r *http.Request) {
	a, err := h.store.Assistants(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	type app struct {
		store.App
		ClientID string `json:"client_id"`
	}
	apps := []app{}
	for _, x := range a.Apps {
		apps = append(apps, app{x, appClient(x.ID)})
	}
	writeJSON(w, map[string]any{"address": h.site, "allowed": a.Allowed, "write": a.Write, "setup": a.Setup, "apps": apps})
}

func (h *server) setAssistants(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Allowed []string `json:"allowed"`
		Write   bool     `json:"write"`
		Setup   bool     `json:"setup"`
	}
	if readJSON(w, r, &body) {
		done(w, r, h.store.SetAssistants(r.Context(), body.Allowed, body.Write, body.Setup, who(r).Name))
	}
}

// appClient is the client id of an app that an administrator has added.
func appClient(id int64) string { return fmt.Sprintf("app-%d", id) }

func (h *server) addApp(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name        string `json:"name"`
		RedirectURI string `json:"redirect_uri"`
	}
	if readJSON(w, r, &body) {
		id, secret, err := h.store.AddApp(r.Context(), body.Name, body.RedirectURI, who(r).Name)
		reply(w, r, map[string]string{"client_id": appClient(id), "secret": secret}, err)
	}
}

func (h *server) deleteApp(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		done(w, r, h.store.DeleteApp(r.Context(), id, who(r).Name))
	}
}

// myAssistants says what the person can connect, and what is connected.
func (h *server) myAssistants(w http.ResponseWriter, r *http.Request) {
	a, err := h.store.Assistants(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	address := ""
	if h.site != "" && a.On() {
		address = h.site + "/mcp"
	}
	mine, err := h.store.Connections(r.Context(), who(r).UserID)
	out := list(mine)
	out["address"], out["allowed"] = address, a.Allowed
	reply(w, r, out, err)
}

func (h *server) disconnect(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		done(w, r, h.store.Disconnect(r.Context(), id, who(r).UserID, who(r).Name))
	}
}
