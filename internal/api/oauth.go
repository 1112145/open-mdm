package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/1112145/open-mdm/internal/auth"
	"github.com/1112145/open-mdm/internal/oauth"
	"github.com/1112145/open-mdm/internal/store"
)

const resourceDocument = "/.well-known/oauth-protected-resource"

// fromElsewhere are the addresses that assistants call from their own sites.
// None of them uses the cookie of a browser.
var fromElsewhere = []string{"/mcp", "/oauth/register", "/oauth/token", "/oauth/revoke"}

func (h *server) oauthRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+resourceDocument, h.describeResource)
	mux.HandleFunc("GET "+resourceDocument+"/mcp", h.describeResource)
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", h.describeServer)
	// People decide in the web app.
	mux.HandleFunc("GET /oauth/authorize", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/#/allow?"+r.URL.RawQuery, http.StatusSeeOther)
	})
	mux.HandleFunc("POST /oauth/register", h.registerClient)
	mux.HandleFunc("POST /oauth/token", h.issueTokens)
	mux.HandleFunc("POST /oauth/revoke", h.revokeToken)
}

func (h *server) resource() string { return h.site + "/mcp" }

// describeResource tells an assistant where to ask for permission (RFC 9728).
func (h *server) describeResource(w http.ResponseWriter, r *http.Request) {
	a, ok := h.assistants(w, r)
	if !ok {
		return
	}
	writeJSON(w, map[string]any{
		"resource":                 h.resource(),
		"resource_name":            "Open MDM",
		"authorization_servers":    []string{h.site},
		"bearer_methods_supported": []string{"header"},
		"scopes_supported":         strings.Fields(oauth.Scope(a.Write, a.Setup)),
	})
}

// describeServer tells an assistant how to ask for permission (RFC 8414).
func (h *server) describeServer(w http.ResponseWriter, r *http.Request) {
	a, ok := h.assistants(w, r)
	if !ok {
		return
	}
	writeJSON(w, map[string]any{
		"issuer":                   h.site,
		"authorization_endpoint":   h.site + "/oauth/authorize",
		"token_endpoint":           h.site + "/oauth/token",
		"registration_endpoint":    h.site + "/oauth/register",
		"revocation_endpoint":      h.site + "/oauth/revoke",
		"response_types_supported": []string{"code"},
		"grant_types_supported":    []string{"authorization_code", "refresh_token"},
		"scopes_supported":         strings.Fields(oauth.Scope(a.Write, a.Setup)),
		// Assistants have no secret. The other two are for apps that an
		// administrator has added.
		"token_endpoint_auth_methods_supported":          []string{"none", "client_secret_post", "client_secret_basic"},
		"code_challenge_methods_supported":               []string{"S256"},
		"client_id_metadata_document_supported":          true,
		"authorization_response_iss_parameter_supported": true,
	})
}

// refuse explains a problem in the format of OAuth. Only developers read it
// there, so it is also in the log.
func refuse(w http.ResponseWriter, r *http.Request, status int, code, why string) {
	slog.Info("assistant refused", "path", r.URL.Path, "error", code, "reason", why)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code, "error_description": why})
}

const maxForm = 64 << 10

// registerClient answers assistants that introduce themselves before they ask
// for permission (RFC 7591). Every copy of an assistant gets the same id, so
// there is nothing to store.
func (h *server) registerClient(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.assistants(w, r); !ok {
		return
	}
	var in struct {
		Name         string   `json:"client_name"`
		RedirectURIs []string `json:"redirect_uris"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxForm)).Decode(&in); err != nil {
		refuse(w, r, http.StatusBadRequest, "invalid_client_metadata", "The body is not valid JSON.")
		return
	}
	assistant, known := "", []string{}
	for _, uri := range in.RedirectURIs {
		if a := oauth.Assistant(uri); a != "" && (assistant == "" || a == assistant) {
			assistant, known = a, append(known, uri)
		}
	}
	if assistant == "" {
		refuse(w, r, http.StatusBadRequest, "invalid_redirect_uri", "This app is unknown here. An administrator can add it with the redirect URI "+
			short(strings.Join(in.RedirectURIs, " or "))+".")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"client_id":                  assistant,
		"client_id_issued_at":        time.Now().Unix(),
		"client_name":                in.Name,
		"redirect_uris":              known,
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
}

func short(s string) string { return s[:min(len(s), 500)] }

// request is what an assistant asks a person for.
type request struct {
	store.Permission
	state string
	// problem is a mistake in the request that the assistant has to hear about.
	problem string
}

// answer is the address to which the browser takes the answer.
func (h *server) answer(q *request, values url.Values) string {
	if q.state != "" {
		values.Set("state", q.state)
	}
	// Lets the assistant notice an answer that comes from another site (RFC 9207).
	values.Set("iss", h.site)
	return oauth.Answer(q.RedirectURI, values)
}

// readRequest refuses a request if it is not certain who is asking. The answer
// to it must not go anywhere.
func (h *server) readRequest(w http.ResponseWriter, r *http.Request, query string) (*request, bool) {
	a, ok := h.assistants(w, r)
	if !ok {
		return nil, false
	}
	in, err := url.ParseQuery(query)
	if err != nil {
		writeError(w, http.StatusBadRequest, "the request of the app is not complete")
		return nil, false
	}
	q := &request{state: in.Get("state"), Permission: store.Permission{ClientID: in.Get("client_id"), RedirectURI: in.Get("redirect_uri"), Challenge: in.Get("code_challenge")}}
	if number, ok := strings.CutPrefix(q.ClientID, "app-"); ok {
		id, _ := strconv.ParseInt(number, 10, 64)
		if i := slices.IndexFunc(a.Apps, func(x store.App) bool { return x.ID == id && x.RedirectURI == q.RedirectURI }); i >= 0 {
			q.Name, q.AppID = a.Apps[i].Name, &a.Apps[i].ID
		}
	} else if name := oauth.Assistant(q.RedirectURI); name != "" && oauth.ValidClient(name, q.ClientID) {
		q.Name = name
	}
	if q.Name == "" {
		// The page does not show the address, because administrators are the ones
		// who need it.
		slog.Info("assistant refused", "path", r.URL.Path, "error", "unknown app", "client", short(q.ClientID), "redirect", short(q.RedirectURI))
		writeError(w, http.StatusBadRequest, "we do not know the app that opened this page, so it gets no access")
		return nil, false
	}
	if q.AppID == nil && !slices.Contains(a.Allowed, q.Name) {
		writeError(w, http.StatusNotFound, "this assistant is turned off here")
		return nil, false
	}
	if scope := in.Get("scope"); who(r).Role >= auth.Steward {
		q.Write, q.Setup = a.Write && oauth.Asks(scope, oauth.Write), a.Setup && oauth.Asks(scope, oauth.Setup)
	}
	method, resource := in.Get("code_challenge_method"), in.Get("resource")
	switch {
	case in.Get("response_type") != "code":
		q.problem = "unsupported_response_type"
	case q.Challenge == "" && q.AppID == nil, q.Challenge != "" && (method != "S256" || !oauth.ValidChallenge(q.Challenge)):
		q.problem = "invalid_request"
	case resource != "" && !oauth.Same(resource, h.resource()):
		q.problem = "invalid_target"
	}
	return q, true
}

// askPermission tells the page who asks for what. If redirect is not empty, the
// request is wrong and the browser should go there right away.
func (h *server) askPermission(w http.ResponseWriter, r *http.Request) {
	q, ok := h.readRequest(w, r, r.URL.RawQuery)
	if !ok {
		return
	}
	out := struct {
		Assistant string `json:"assistant"`
		Host      string `json:"host"` // receives the answer
		Write     bool   `json:"write"`
		Setup     bool   `json:"setup"`
		Redirect  string `json:"redirect"`
	}{Assistant: q.Name, Write: q.Write, Setup: q.Setup}
	if to, err := url.Parse(q.RedirectURI); err == nil {
		out.Host = to.Host
	}
	if q.problem != "" {
		out.Redirect = h.answer(q, url.Values{"error": {q.problem}})
	}
	writeJSON(w, out)
}

// givePermission saves what the person decided. The browser then goes to the
// address in the answer.
func (h *server) givePermission(w http.ResponseWriter, r *http.Request) {
	var body struct {
		// Query is the one with which the assistant opened the page.
		Query string `json:"query"`
		Allow bool   `json:"allow"`
		Write bool   `json:"write"`
		Setup bool   `json:"setup"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	q, ok := h.readRequest(w, r, body.Query)
	if !ok {
		return
	}
	if q.problem == "" && !body.Allow {
		q.problem = "access_denied"
	}
	if q.problem != "" {
		writeJSON(w, map[string]string{"redirect": h.answer(q, url.Values{"error": {q.problem}})})
		return
	}
	q.Write, q.Setup = q.Write && body.Write, q.Setup && body.Setup
	code, err := h.store.Connect(r.Context(), who(r).UserID, q.Permission, who(r).Name)
	reply(w, r, map[string]string{"redirect": h.answer(q, url.Values{"code": {code}})}, err)
}

// credentials returns the id and the secret of a client. Gemini sends them in
// the header even though it has no secret.
func credentials(r *http.Request) (id, secret string) {
	id, secret, ok := r.BasicAuth()
	if !ok {
		return r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	// They are encoded twice, see section 2.3.1 of RFC 6749.
	if plain, err := url.QueryUnescape(id); err == nil {
		id = plain
	}
	return id, secret
}

// refusal says why an assistant cannot have tokens.
type refusal struct{ code, why string }

func (r refusal) Error() string { return r.code + ": " + r.why }

// issueTokens gives an assistant new tokens, at first for a code and later for
// a refresh token.
func (h *server) issueTokens(w http.ResponseWriter, r *http.Request) {
	a, ok := h.assistants(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxForm)
	if err := r.ParseForm(); err != nil {
		refuse(w, r, http.StatusBadRequest, "invalid_request", "The body is not a form.")
		return
	}
	form := r.PostForm
	kind, token := "code", form.Get("code")
	switch form.Get("grant_type") {
	case "authorization_code":
	case "refresh_token":
		kind, token = "refresh", form.Get("refresh_token")
	default:
		refuse(w, r, http.StatusBadRequest, "unsupported_grant_type", "The grant type is neither authorization_code nor refresh_token.")
		return
	}
	if resource := form.Get("resource"); resource != "" && !oauth.Same(resource, h.resource()) {
		refuse(w, r, http.StatusBadRequest, "invalid_target", "The only resource here is "+h.resource()+".")
		return
	}
	t, err := h.store.Exchange(r.Context(), kind, token, func(g *store.Grant) error { return checkGrant(r, a, kind, g) })
	var no refusal
	switch {
	case errors.As(err, &no) && no.code == "invalid_client":
		w.Header().Set("WWW-Authenticate", `Basic realm="Open MDM"`)
		refuse(w, r, http.StatusUnauthorized, no.code, no.why)
	case errors.As(err, &no):
		refuse(w, r, http.StatusBadRequest, no.code, no.why)
	case errors.Is(err, store.ErrNotFound):
		refuse(w, r, http.StatusBadRequest, "invalid_grant", "The "+kind+" is unknown or has expired, or the person has disconnected the assistant, has no role or has not signed in for 30 days.")
	case errors.Is(err, store.ErrReused):
		refuse(w, r, http.StatusBadRequest, "invalid_grant", "The "+kind+" was used before. The connection has ended, in case somebody has stolen it.")
	case err != nil:
		fail(w, r, err)
	default:
		writeJSON(w, map[string]any{"access_token": t.Access, "token_type": "Bearer", "expires_in": int(oauth.AccessLife.Seconds()),
			"refresh_token": t.Refresh, "scope": oauth.Scope(t.Write, t.Setup)})
	}
}

func checkGrant(r *http.Request, a *store.Assistants, kind string, g *store.Grant) error {
	id, secret := credentials(r)
	verifier, redirect := r.PostForm.Get("code_verifier"), r.PostForm.Get("redirect_uri")
	switch {
	case id != g.ClientID, g.Assistant == "" && !g.Secret(secret):
		return refusal{"invalid_client", "The client ID or the secret is wrong."}
	case g.Assistant != "" && !slices.Contains(a.Allowed, g.Assistant):
		return refusal{"invalid_grant", "The administrators have turned off this assistant."}
	case kind == "refresh":
	case g.Challenge != "" && !oauth.Proves(verifier, g.Challenge), g.Challenge == "" && verifier != "":
		return refusal{"invalid_grant", "The code verifier does not belong to this code."}
	case redirect != g.RedirectURI && (redirect != "" || g.Challenge == ""):
		return refusal{"invalid_grant", "The redirect URI is not the one from the request for permission."}
	}
	return nil
}

// revokeToken ends a connection when the person removes open-mdm from the
// assistant (RFC 7009).
func (h *server) revokeToken(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxForm)
	if err := r.ParseForm(); err != nil {
		refuse(w, r, http.StatusBadRequest, "invalid_request", "The body is not a form.")
		return
	}
	if err := h.store.RevokeToken(r.Context(), r.PostForm.Get("token")); err != nil {
		fail(w, r, err)
	}
}
