package api

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/1112145/open-mdm/internal/oauth"
	"github.com/1112145/open-mdm/internal/store"
)

const (
	site            = "http://mdm.test"
	claudeCallback  = "https://claude.ai/api/mcp/auth_callback"
	chatGPTCallback = "https://chatgpt.com/connector_platform_oauth_redirect"
	geminiCallback  = "https://oauth-redirect.googleusercontent.com/r/user_bound_custom-mcp-0a1b"
	localCallback   = "http://localhost:51234/callback"
	verifier        = "a-verifier-that-is-long-enough-for-everyone-1234"
)

// person is somebody who is signed in with a browser.
type person struct {
	client
	cookie string
}

func (c client) person(role string) person { return person{c, c.session(role)} }

func (p person) ask(method, path, body string, want int) string {
	p.t.Helper()
	r := httptest.NewRequest(method, site+path, strings.NewReader(body))
	r.AddCookie(&http.Cookie{Name: "mdm_session", Value: p.cookie})
	return strings.TrimSpace(p.send(r, want).Body.String())
}

func parse[T any](t testing.TB, text string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		t.Fatalf("%v: %s", err, text)
	}
	return v
}

func quote(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func contains(t testing.TB, text string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(text, p) {
			t.Errorf("%s is not in %s", p, text)
		}
	}
}

// assistantClient has all assistants turned on.
func assistantClient(t *testing.T, write bool) (client, person) {
	t.Helper()
	c := accessClient(t)
	admin := c.person("admin")
	admin.allow(write, oauth.Assistants...)
	return c, admin
}

func (p person) allow(write bool, names ...string) {
	p.t.Helper()
	p.ask("PUT", "/api/v1/assistants", quote(map[string]any{"allowed": names, "write": write}), 204)
}

// allowSetup lets assistants also set up integrations.
func (p person) allowSetup(names ...string) {
	p.t.Helper()
	p.ask("PUT", "/api/v1/assistants", quote(map[string]any{"allowed": names, "write": true, "setup": true}), 204)
}

// assistant behaves like Claude, ChatGPT or Gemini on the other side of the
// internet.
type assistant struct {
	client
	id, callback string
	// secret and basic are for apps that an administrator has added.
	secret                 string
	basic                  bool
	access, refresh, scope string
}

func (as *assistant) request(change ...string) url.Values {
	h := sha256.Sum256([]byte(verifier))
	q := url.Values{"response_type": {"code"}, "client_id": {as.id}, "redirect_uri": {as.callback}, "state": {"s t&1"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(h[:])}, "code_challenge_method": {"S256"},
		"resource": {site + "/mcp"}, "scope": {"mdm.read mdm.write"}}
	for i := 0; i < len(change); i += 2 {
		q.Set(change[i], change[i+1])
	}
	return q
}

// decide lets a person answer the request. It returns what the assistant hears.
func (as *assistant) decide(p person, request url.Values, allow, write bool, setup ...bool) url.Values {
	as.t.Helper()
	to := parse[struct{ Redirect string }](as.t, p.ask("POST", "/api/v1/permission", quote(map[string]any{"query": request.Encode(), "allow": allow, "write": write, "setup": slices.Contains(setup, true)}), 200)).Redirect
	u, err := url.Parse(to)
	if err != nil || !strings.HasPrefix(to, as.callback+"?") {
		as.t.Fatalf("the answer goes to %s", to)
	}
	if q := u.Query(); q.Get("iss") != site || q.Get("state") != request.Get("state") {
		as.t.Errorf("unexpected answer: %s", to)
	}
	return u.Query()
}

type tokenAnswer struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	Scope, Error string
}

func (as *assistant) token(form url.Values) (int, string) {
	as.t.Helper()
	if !as.basic {
		form.Set("client_id", as.id)
		if as.secret != "" {
			form.Set("client_secret", as.secret)
		}
	}
	r := httptest.NewRequest("POST", site+"/oauth/token", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if as.basic {
		r.SetBasicAuth(url.QueryEscape(as.id), as.secret)
	}
	w := httptest.NewRecorder()
	as.h.ServeHTTP(w, r)
	out := parse[tokenAnswer](as.t, w.Body.String())
	if w.Code == 200 {
		as.access, as.refresh, as.scope = out.AccessToken, out.RefreshToken, out.Scope
		if out.TokenType != "Bearer" || out.ExpiresIn != 3600 || w.Header().Get("Cache-Control") != "no-store" {
			as.t.Errorf("unexpected tokens: %+v", out)
		}
	}
	return w.Code, out.Error
}

func (as *assistant) exchange(code string, change ...string) (int, string) {
	as.t.Helper()
	f := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {as.callback}, "code_verifier": {verifier}}
	for i := 0; i < len(change); i += 2 {
		f.Set(change[i], change[i+1])
	}
	return as.token(f)
}

func (as *assistant) renew(token string) (int, string) {
	as.t.Helper()
	return as.token(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {token}})
}

// connect goes through all the steps of a new connection.
func (p person) connect(name, callback string, write bool, setup ...bool) *assistant {
	p.t.Helper()
	as := &assistant{client: p.client, id: name, callback: callback}
	if status, why := as.exchange(as.decide(p, as.request("scope", "mdm.read mdm.write mdm.setup"), true, write, setup...).Get("code")); status != 200 {
		p.t.Fatalf("no tokens: %d %s", status, why)
	}
	return as
}

func (as *assistant) call(body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", site+"/mcp", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("MCP-Protocol-Version", "2025-06-18")
	if as.access != "" {
		r.Header.Set("Authorization", "Bearer "+as.access)
	}
	w := httptest.NewRecorder()
	as.h.ServeHTTP(w, r)
	return w
}

// status is what the address answers to a request with the current token.
func (as *assistant) status() int { return as.call(`{"jsonrpc":"2.0","id":1,"method":"ping"}`).Code }

// use calls a tool in the way of clients that know only the older protocol.
func (as *assistant) use(name string, args any) (text string, failed bool) {
	as.t.Helper()
	w := as.call(fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, name, quote(args)))
	out := parse[struct {
		Result struct {
			Content           []struct{ Type, Text string }
			StructuredContent any
			IsError           bool
		}
		Error *struct{ Message string }
	}](as.t, w.Body.String())
	if w.Code != 200 || out.Error != nil || len(out.Result.Content) != 1 || out.Result.Content[0].Type != "text" {
		as.t.Fatalf("%s: got %d %s", name, w.Code, w.Body)
	}
	text = out.Result.Content[0].Text
	if !out.Result.IsError && !reflect.DeepEqual(parse[any](as.t, text), out.Result.StructuredContent) {
		as.t.Errorf("%s: the text %s is not the structured content %v", name, text, out.Result.StructuredContent)
	}
	return text, out.Result.IsError
}

type args = map[string]any

// gets calls a tool that has to work.
func (as *assistant) gets(name string, in args) string {
	as.t.Helper()
	text, failed := as.use(name, in)
	if failed {
		as.t.Fatalf("%s %v: %s", name, in, text)
	}
	return text
}

// refuses calls a tool that has to answer with a problem that contains why.
func (as *assistant) refuses(why, name string, in args) {
	as.t.Helper()
	if text, failed := as.use(name, in); !failed || !strings.Contains(text, why) {
		as.t.Errorf("%s %v: got %q, want a problem with %q", name, in, text, why)
	}
}

func TestAssistantsAreOffAtFirst(t *testing.T) {
	c := accessClient(t)
	admin := c.person("admin")
	for _, path := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp", "/.well-known/oauth-authorization-server", "/mcp", "/api/v1/permission"} {
		admin.ask("GET", path, "", 404)
	}
	for _, path := range []string{"/mcp", "/oauth/register", "/oauth/token"} {
		contains(t, admin.ask("POST", path, "{}", 404), "AI assistants are turned off here")
	}
	if got, want := admin.ask("GET", "/api/v1/my/assistants", "", 200), `{"address":"","allowed":[],"items":[]}`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}

	contains(t, admin.ask("PUT", "/api/v1/assistants", `{"allowed":["claude","skynet"]}`, 422), `unknown assistant \"skynet\"`)
	admin.allow(true, "gemini", "claude", "claude")
	if got, want := admin.ask("GET", "/api/v1/assistants", "", 200), `{"address":"http://mdm.test","allowed":["claude","gemini"],"apps":[],"setup":false,"write":true}`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	contains(t, c.person("viewer").ask("GET", "/api/v1/my/assistants", "", 200), `"address":"http://mdm.test/mcp"`)
	contains(t, admin.ask("GET", "/api/v1/audit", "", 200), `"action":"change assistants"`, `"assistants":["claude","gemini"]`)

	// Without sign-in nobody knows for whom an assistant would work.
	open := newClient(t)
	open.do("PUT", "/api/v1/assistants", map[string]any{"allowed": []string{"claude"}}, nil, 204)
	open.do("GET", "/mcp", nil, nil, 404)
}

func TestAssistantsFindTheirWay(t *testing.T) {
	c, admin := assistantClient(t, true)
	as := &assistant{client: c}
	w := as.call("{}")
	if got, want := w.Header().Get("WWW-Authenticate"), `Bearer resource_metadata="http://mdm.test/.well-known/oauth-protected-resource/mcp", scope="mdm.read mdm.write"`; w.Code != 401 || got != want {
		t.Errorf("%d %s, want %s", w.Code, got, want)
	}
	// The key of a program is no permission of a person.
	key, err := c.st.CreateKey(t.Context(), "reader", "", "test")
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"made-up", key} {
		as.access = token
		if w = as.call("{}"); w.Code != 401 || !strings.HasSuffix(w.Header().Get("WWW-Authenticate"), `, error="invalid_token"`) {
			t.Errorf("%d %v", w.Code, w.Header())
		}
	}
	nobody := person{client: c}
	if got, want := nobody.ask("GET", "/.well-known/oauth-protected-resource/mcp", "", 200),
		`{"authorization_servers":["http://mdm.test"],"bearer_methods_supported":["header"],"resource":"http://mdm.test/mcp","resource_name":"Open MDM","scopes_supported":["mdm.read","mdm.write"]}`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	contains(t, nobody.ask("GET", "/.well-known/oauth-authorization-server", "", 200), `"issuer":"http://mdm.test"`, `"authorization_endpoint":"http://mdm.test/oauth/authorize"`,
		`"token_endpoint":"http://mdm.test/oauth/token"`, `"registration_endpoint":"http://mdm.test/oauth/register"`, `"code_challenge_methods_supported":["S256"]`)
	admin.allow(false, oauth.Claude)
	as.access = ""
	if h := as.call("{}").Header().Get("WWW-Authenticate"); !strings.HasSuffix(h, `scope="mdm.read"`) {
		t.Error(h)
	}

	// The web app asks the person.
	r := httptest.NewRequest("GET", site+"/oauth/authorize?client_id=claude&state=a%2Bb", http.NoBody)
	if to := c.send(r, 303).Header().Get("Location"); to != "/#/allow?client_id=claude&state=a%2Bb" {
		t.Errorf("the browser goes to %s", to)
	}
	// The servers of assistants are other sites. They have no cookies.
	r = httptest.NewRequest("POST", site+"/mcp", strings.NewReader("{}"))
	r.Header.Set("Origin", "https://claude.ai")
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	c.send(r, 401)
}

func TestAssistantsRegister(t *testing.T) {
	c, _ := assistantClient(t, false)
	nobody := person{client: c}
	for want, uris := range map[string][]string{
		"claude": {claudeCallback}, "chatgpt": {chatGPTCallback}, "gemini": {geminiCallback, strings.Replace(geminiCallback, "/r/", "/a/", 1)}, "computer": {localCallback},
	} {
		out := parse[map[string]any](t, nobody.ask("POST", "/oauth/register", quote(map[string]any{"client_name": "X", "redirect_uris": append(uris, "https://example.com/x")}), 201))
		if out["client_id"] != want || out["token_endpoint_auth_method"] != "none" || out["client_secret"] != nil || len(out["redirect_uris"].([]any)) != len(uris) {
			t.Errorf("%s got %v", want, out)
		}
	}
	for _, body := range []string{`{"redirect_uris":["https://example.com/callback"]}`, `{}`} {
		contains(t, nobody.ask("POST", "/oauth/register", body, 400), "invalid_redirect_uri")
	}
	contains(t, nobody.ask("POST", "/oauth/register", "[", 400), "invalid_client_metadata")
}

func TestConnectAnAssistant(t *testing.T) {
	c, admin := assistantClient(t, true)
	viewer := c.person("viewer")
	as := &assistant{client: c, id: "https://claude.ai/oauth/claude-client", callback: claudeCallback}
	question := "/api/v1/permission?" + as.request().Encode()
	person{client: c}.ask("GET", question, "", 401)
	c.person("").ask("GET", question, "", 403)
	if got, want := viewer.ask("GET", question, "", 200), `{"assistant":"claude","host":"claude.ai","write":false,"setup":false,"redirect":""}`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	contains(t, c.person("steward").ask("GET", question, "", 200), `"write":true`)
	if q := as.decide(viewer, as.request(), false, false); q.Get("error") != "access_denied" || q.Has("code") {
		t.Errorf("unexpected answer: %v", q)
	}

	code := as.decide(viewer, as.request(), true, true).Get("code")
	for _, test := range []struct {
		status int
		want   string
		change []string
	}{
		{400, "unsupported_grant_type", []string{"grant_type", "password"}},
		{400, "invalid_target", []string{"resource", "https://other.example.com/mcp"}},
		{400, "invalid_grant", []string{"code", "made-up"}},
		{400, "invalid_grant", []string{"code_verifier", "wrong"}},
		{400, "invalid_grant", []string{"code_verifier", ""}},
		{400, "invalid_grant", []string{"redirect_uri", chatGPTCallback}},
	} {
		if status, why := as.exchange(code, test.change...); status != test.status || why != test.want {
			t.Errorf("%v: got %d %s", test.change, status, why)
		}
	}
	other := &assistant{client: c, id: "chatgpt", callback: claudeCallback}
	if status, why := other.exchange(code); status != 401 || why != "invalid_client" {
		t.Errorf("another client: got %d %s", status, why)
	}
	if status, why := as.exchange(code, "resource", site+"/mcp/"); status != 200 || as.status() != 200 {
		t.Fatalf("no connection: %d %s", status, why)
	}
	// A viewer cannot change anything, whatever the request says.
	if as.scope != "mdm.read" {
		t.Errorf("the scope is %s", as.scope)
	}
	first := as.refresh
	if status, _ := as.renew(first); status != 200 || as.refresh == first {
		t.Error("no new tokens")
	}

	mine := func() []store.Connection {
		return parse[struct{ Items []store.Connection }](t, viewer.ask("GET", "/api/v1/my/assistants", "", 200)).Items
	}
	list := mine()
	if len(list) != 1 || list[0].Assistant != "claude" || list[0].Write {
		t.Fatalf("unexpected connections: %+v", list)
	}
	path := "/api/v1/my/assistants/" + strconv.FormatInt(list[0].ID, 10)
	admin.ask("DELETE", path, "", 404)
	viewer.ask("DELETE", path, "", 204)
	if status, why := as.renew(as.refresh); as.status() != 401 || status != 400 || why != "invalid_grant" || len(mine()) != 0 {
		t.Errorf("still connected: %d %s", status, why)
	}

	// The assistant can end the connection too.
	as = viewer.connect("computer", localCallback, false)
	r := httptest.NewRequest("POST", site+"/oauth/revoke", strings.NewReader(url.Values{"token": {as.refresh}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if c.send(r, 200); as.status() != 401 {
		t.Error("still connected")
	}
	log := admin.ask("GET", "/api/v1/audit", "", 200)
	if strings.Count(log, `"action":"connect assistant"`) != 2 || strings.Count(log, `"action":"disconnect assistant"`) != 2 || strings.Count(log, `"actor":"viewer@example.com"`) != 4 {
		t.Error(log)
	}
}

// Requests that are certainly from an assistant but wrong go back to it. All
// others go nowhere, because the answer could reach a stranger.
func TestWrongRequestsForPermission(t *testing.T) {
	c, admin := assistantClient(t, true)
	as := &assistant{client: c, id: "claude", callback: claudeCallback}
	for _, test := range []struct{ want, name, value string }{
		{"unsupported_response_type", "response_type", "token"},
		{"invalid_request", "code_challenge", ""},
		{"invalid_request", "code_challenge_method", "plain"},
		{"invalid_target", "resource", "https://example.com/mcp"},
	} {
		q := as.request(test.name, test.value)
		if got := as.decide(admin, q, true, true); got.Get("error") != test.want || got.Has("code") {
			t.Errorf("got %v, want %s", got, test.want)
		}
		contains(t, admin.ask("GET", "/api/v1/permission?"+q.Encode(), "", 200), "error="+test.want)
	}
	for _, change := range [][]string{{"redirect_uri", "https://example.com/callback"}, {"redirect_uri", ""}, {"client_id", "chatgpt"}, {"client_id", "app-1"}, {"client_id", ""}} {
		q := as.request(change...).Encode()
		admin.ask("GET", "/api/v1/permission?"+q, "", 400)
		admin.ask("POST", "/api/v1/permission", quote(map[string]any{"query": q, "allow": true}), 400)
	}
	admin.allow(true, oauth.Gemini)
	contains(t, admin.ask("GET", "/api/v1/permission?"+as.request().Encode(), "", 404), "this assistant is turned off here")
}

func TestAppsWithSecret(t *testing.T) {
	c, admin := assistantClient(t, true)
	admin.allow(true)
	const callback = "https://vertexaisearch.cloud.google.com/oauth-redirect"
	for _, bad := range []string{`{"name":"X","redirect_uri":"http://example.com/x"}`, `{"name":"","redirect_uri":"` + callback + `"}`} {
		admin.ask("POST", "/api/v1/assistants/apps", bad, 422)
	}
	made := parse[struct {
		ClientID string `json:"client_id"`
		Secret   string
	}](t, admin.ask("POST", "/api/v1/assistants/apps", `{"name":"Gemini Enterprise","redirect_uri":"`+callback+`"}`, 200))
	for _, basic := range []bool{false, true} {
		as := &assistant{client: c, id: made.ClientID, callback: callback, secret: "wrong", basic: basic}
		// An app with a secret does not need the proof.
		code := as.decide(admin, as.request("code_challenge", "", "code_challenge_method", ""), true, true).Get("code")
		if status, why := as.exchange(code, "code_verifier", ""); status != 401 || why != "invalid_client" {
			t.Errorf("a wrong secret: got %d %s", status, why)
		}
		as.secret = made.Secret
		if status, why := as.exchange(code, "code_verifier", ""); status != 200 || as.status() != 200 {
			t.Fatalf("no connection: %d %s", status, why)
		}
		refresh := as.refresh
		if status, _ := as.renew(refresh); status != 200 || as.refresh != refresh {
			t.Error("the refresh token of an app changed")
		}
	}
	settings := admin.ask("GET", "/api/v1/assistants", "", 200)
	contains(t, settings, `"client_id":"`+made.ClientID+`"`, `"name":"Gemini Enterprise"`)
	if strings.Contains(settings, made.Secret) {
		t.Error("the secret is shown again")
	}
	as := &assistant{client: c, id: made.ClientID, callback: callback, secret: made.Secret}
	if _, why := as.exchange(as.decide(admin, as.request(), true, true).Get("code")); why != "" {
		t.Fatal(why)
	}
	admin.ask("DELETE", "/api/v1/assistants/apps/"+strings.TrimPrefix(made.ClientID, "app-"), "", 204)
	if as.status() == 200 {
		t.Error("an app that was removed still works")
	}
}

// Each kind of person sees other tools, also with the official client.
func TestToolsOfEachPerson(t *testing.T) {
	c, admin := assistantClient(t, true)
	view := []string{"fetch", "get_domain", "get_integration_guide", "get_my_profile", "get_quality", "get_reference_data", "list_changes",
		"list_domains", "list_duplicates", "list_records", "list_sources", "lookup_record", "search"}
	reads := append([]string{"get_job", "list_jobs", "list_refused_rows"}, view...)
	writes := []string{"correct_value", "decide_duplicate", "map_codes", "remove_correction", "split_record"}
	review := []string{"list_audit_log", "list_domain_versions"}
	send := []string{"check_records", "load_records", "save_code_list"}
	connect := append([]string{"add_webhook", "create_api_key", "delete_source_record", "delete_webhook", "list_api_keys", "list_webhooks",
		"preview_domain", "revoke_api_key", "save_domain", "set_webhook", "test_webhook"}, send...)
	admin.allowSetup(oauth.Assistants...)
	viewer, steward := c.person("viewer"), c.person("steward")
	for _, test := range []struct {
		who          person
		write, setup bool
		want         []string
	}{
		{viewer, true, true, view},
		{steward, false, false, reads},
		{steward, true, false, slices.Concat(reads, writes)},
		{steward, false, true, slices.Concat(reads, send)},
		{admin, true, false, slices.Concat(reads, writes, review)},
		{admin, true, true, slices.Concat(reads, writes, connect, review)},
	} {
		as := test.who.connect("claude", claudeCallback, test.write, test.setup)
		slices.Sort(test.want)
		session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(context.Background(),
			&mcp.StreamableClientTransport{Endpoint: site + "/mcp", HTTPClient: &http.Client{Transport: as}, DisableStandaloneSSE: true}, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = session.Close() })
		modern, err := session.ListTools(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if modern.CacheScope != "private" {
			t.Errorf("the list may be cached as %q", modern.CacheScope)
		}
		old := parse[struct{ Result mcp.ListToolsResult }](t, as.call(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`).Body.String()).Result.Tools
		for _, tools := range [][]*mcp.Tool{old, modern.Tools} {
			var got []string
			for _, tool := range tools {
				got = append(got, tool.Name)
			}
			if slices.Sort(got); !slices.Equal(got, test.want) {
				t.Errorf("got  %v\nwant %v", got, test.want)
			}
		}
		res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: profileTool})
		if err != nil || res.IsError {
			t.Fatalf("%+v %v", res, err)
		}
		contains(t, res.Content[0].(*mcp.TextContent).Text, `@example.com"`)
	}

	// What is not in the list does not work either.
	as := viewer.connect("claude", claudeCallback, true, true)
	for _, name := range slices.Concat(writes, connect, review, []string{"list_jobs"}) {
		as.refuses("may not do that", name, args{})
	}
	as = steward.connect("claude", claudeCallback, true, true)
	as.refuses("may not do that", "create_api_key", args{"name": "x", "access": "read"})
	as = admin.connect("claude", claudeCallback, true)
	for _, name := range connect {
		as.refuses("may not set up integrations", name, args{})
	}
	as = steward.connect("claude", claudeCallback, false)
	as.refuses("may not make changes", "split_record", args{"source_record_id": 1})
	contains(t, as.call(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"drop_table"}}`).Body.String(), "unknown tool")

	// Turning changes off also stops the connections that had them.
	as = steward.connect("claude", claudeCallback, true)
	as.refuses("nothing with this ID", "split_record", args{"source_record_id": 1})
	admin.allow(false, oauth.Claude)
	as.refuses("may not make changes", "split_record", args{"source_record_id": 1})
	as = admin.connect("claude", claudeCallback, true, true)
	as.refuses("may not set up integrations", "list_api_keys", args{})
	admin.allow(true, oauth.Gemini)
	if as.status() != 401 {
		t.Error("an assistant that was turned off still works")
	}
}

func (as *assistant) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+as.access)
	r.RequestURI = ""
	if r.Body == nil {
		r.Body = http.NoBody
	}
	w := httptest.NewRecorder()
	as.h.ServeHTTP(w, r)
	return w.Result(), nil
}

// Gemini refuses tools whose descriptions have references or lists of types.
func TestToolDescriptions(t *testing.T) {
	_, admin := assistantClient(t, true)
	admin.allowSetup(oauth.Gemini)
	as := admin.connect("gemini", geminiCallback, true, true)
	hello := parse[struct {
		Result struct {
			ProtocolVersion, Instructions string
			ServerInfo                    struct{ Title string }
		}
	}](t, as.call(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"Google","version":"1"}}}`).Body.String()).Result
	if hello.ProtocolVersion != "2025-06-18" || hello.ServerInfo.Title != "Open MDM" || len(hello.Instructions) < 100 || len(hello.Instructions) > 512 {
		t.Errorf("unexpected greeting of %d characters: %+v", len(hello.Instructions), hello)
	}
	w := as.call(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("the answer is %s", ct)
	}
	for _, bad := range []string{`"$ref"`, `"$defs"`, `"type":[`, `"null"`} {
		if strings.Contains(w.Body.String(), bad) {
			t.Errorf("the descriptions have %s", bad)
		}
	}
	setup := []string{"add_webhook", "create_api_key", "delete_source_record", "delete_webhook", "load_records", "revoke_api_key", "save_code_list",
		"save_domain", "set_webhook", "test_webhook"}
	look := []string{"check_records", "list_api_keys", "list_webhooks", "preview_domain"}
	tools := parse[struct{ Result mcp.ListToolsResult }](t, w.Body.String()).Result.Tools
	if len(tools) != 37 {
		t.Errorf("%d tools", len(tools))
	}
	for _, tool := range tools {
		schema, _ := tool.InputSchema.(map[string]any)
		if _, ok := schema["properties"].(map[string]any); !ok || schema["type"] != "object" {
			t.Errorf("%s has the parameters %v", tool.Name, schema)
		}
		if tool.Title == "" || tool.Annotations == nil || tool.Annotations.DestructiveHint == nil || len(tool.Name) > 64 || len(tool.Description) > 1024 {
			t.Errorf("%s is not described", tool.Name)
		}
		simple(t, tool.Name, schema)
		scope := "mdm.read"
		write := slices.Contains([]string{"correct_value", "decide_duplicate", "map_codes", "remove_correction", "split_record"}, tool.Name)
		if write {
			scope = "mdm.write"
		}
		if slices.Contains(setup, tool.Name) || slices.Contains(look, tool.Name) {
			scope, write = "mdm.setup", !slices.Contains(look, tool.Name)
		}
		if tool.Annotations.ReadOnlyHint == write || *tool.Annotations.DestructiveHint != write {
			t.Errorf("%s has the wrong hints", tool.Name)
		}
		if got, want := fmt.Sprint(tool.Meta["securitySchemes"]), fmt.Sprintf("[map[scopes:[%s] type:oauth2]]", scope); got != want {
			t.Errorf("%s needs %s, want %s", tool.Name, got, want)
		}
	}
}

// simple checks that the names of all fields are known. Gemini does not
// understand objects with free names.
func simple(t *testing.T, name string, schema map[string]any) {
	t.Helper()
	if schema["type"] == "object" && schema["additionalProperties"] != false {
		t.Errorf("%s has an object with free names: %v", name, schema)
	}
	if items, ok := schema["items"].(map[string]any); ok {
		simple(t, name, items)
	}
	fields, _ := schema["properties"].(map[string]any)
	for field, s := range fields {
		s := s.(map[string]any)
		if s["description"] == nil {
			t.Errorf("%s: %s is not described", name, field)
		}
		simple(t, name+"."+field, s)
	}
}

func TestToolsForReading(t *testing.T) {
	c, _ := assistantClient(t, true)
	in := func(domain string, records ...store.Input) []store.Result {
		t.Helper()
		out, err := c.st.Ingest(t.Context(), domain, "test", records)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	an := in("customer", store.Input{Source: "crm", SourceID: "c1", Attributes: attrs{"name": "Nguyễn Văn An", "email": "an@example.com", "phone": "090 123 4567", "address": "1 Phố Huế\nHistory, newest first"}},
		store.Input{Source: "web", SourceID: "w1", Attributes: attrs{"name": "Nguyen Van An", "email": "AN@example.com", "phone": "12"}})[0].GoldenID
	in("supplier", store.Input{Source: "erp", SourceID: "s1", Attributes: attrs{"name": "Công ty An Phát"}})
	as := c.person("viewer").connect("chatgpt", chatGPTCallback, true)

	contains(t, as.gets("list_domains", args{}), `"name":"customer"`, `"vi":"Khách hàng"`, `"name":"supplier"`, `"lookup":true`, `"merges_from_score":0.92`, `"url":"http://mdm.test/#/d/customer"`)
	found := as.gets("search", args{"query": "AN nguyen"})
	if want := `{"results":[{"id":"` + an + `","title":"Customer: Nguy`; !strings.HasPrefix(found, want) {
		t.Errorf("found %s, want %s", found, want)
	}
	contains(t, as.gets("search", args{"query": "an"}), "Customer: ", "Supplier: Công ty An Phát")
	for _, query := range []string{"", "???", "nobody"} {
		if got := as.gets("search", args{"query": query}); got != `{"results":[]}` {
			t.Errorf("%q finds %s", query, got)
		}
	}

	record := parse[struct {
		ID, Title, Text, URL string
		Metadata             map[string]string
	}](t, as.gets("fetch", args{"id": an}))
	if record.ID != an || record.URL != "http://mdm.test/#/golden/"+an || record.Metadata["domain"] != "customer" || record.Metadata["source_count"] != "2" {
		t.Errorf("unexpected record: %+v", record)
	}
	contains(t, record.Text, "- phone: 090 123 4567 (from crm c1)", "- address: 1 Phố Huế History, newest first (from crm c1)", "- web w1, source_record_id ", "  - phone: 12 (not used: not a phone number)", "- version 1, ")
	// No value can pretend to be another part of the text.
	if strings.Count(record.Text, "\nHistory, newest first\n") != 1 {
		t.Error(record.Text)
	}
	for _, id := range []string{"", "1", "00000000-0000-0000-0000-000000000000"} {
		as.refuses("nothing with this ID", "fetch", args{"id": id})
	}

	contains(t, as.gets("lookup_record", args{"domain": "customer", "attribute": "phone", "value": "+84901234567"}), an, `"source_count":2`)
	contains(t, as.gets("lookup_record", args{"domain": "customer", "source": "web", "source_id": "w1"}), an)
	as.refuses("is not a lookup attribute", "lookup_record", args{"domain": "customer", "attribute": "address", "value": "x"})
	as.refuses("Give either", "lookup_record", args{"domain": "customer", "source": "web"})
	as.refuses(`The domains are: customer, supplier.`, "list_records", args{"domain": "product"})
	as.refuses("next has to be", "list_records", args{"domain": "customer", "next": "1"})

	many := make([]store.Input, 60)
	for i := range many {
		many[i] = store.Input{Source: "erp", SourceID: strconv.Itoa(i), Attributes: attrs{"name": "Supplier number " + strconv.Itoa(i)}}
	}
	in("supplier", many...)
	type list struct {
		Records []struct{ ID string }
		Next    string
	}
	one := parse[list](t, as.gets("list_records", args{"domain": "supplier", "query": "number"}))
	two := parse[list](t, as.gets("list_records", args{"domain": "supplier", "query": "number", "next": one.Next}))
	if len(one.Records) != 50 || len(two.Records) != 10 || two.Next != "" {
		t.Errorf("%d and %d records, then %q", len(one.Records), len(two.Records), two.Next)
	}

	contains(t, as.gets("get_quality", args{"domain": "customer"}), `"labelled":0`, `"url":"http://mdm.test/#/d/customer/quality"`)
	if got := as.gets("list_duplicates", args{"domain": "customer"}); got != `{"more":false,"pairs":[],"url":"http://mdm.test/#/d/customer/reviews"}` {
		t.Error(got)
	}
	as.refuses("no code lists yet", "get_reference_data", args{"list": "province"})
}

func TestToolsForStewards(t *testing.T) {
	c, admin := assistantClient(t, true)
	steward := c.person("steward")
	ingest := func(records ...store.Input) []store.Result {
		t.Helper()
		out, err := c.st.Ingest(t.Context(), "customer", "test", records)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	made := ingest(store.Input{Source: "crm", SourceID: "1", Attributes: attrs{"name": "Trần Thị Bình", "phone": "0901234567"}},
		store.Input{Source: "web", SourceID: "2", Attributes: attrs{"name": "Trần Văn Bình", "phone": "0901234567"}},
		store.Input{Source: "crm", SourceID: "3", Attributes: attrs{"name": "Lê Thị Hoa", "phone": "0907654321"}},
		store.Input{Source: "web", SourceID: "4", Attributes: attrs{"name": "Lê Văn Hoa", "phone": "0907654321"}})
	as := steward.connect("claude", claudeCallback, true)
	type pairs struct {
		Pairs []struct {
			ID int64 `json:"pair_id"`
			A  struct {
				ID int64 `json:"source_record_id"`
			}
		}
		More bool
	}
	first := parse[pairs](t, as.gets("list_duplicates", args{"domain": "customer", "limit": 1}))
	if len(first.Pairs) != 1 || !first.More {
		t.Fatalf("unexpected pairs: %+v", first)
	}
	all := parse[pairs](t, as.gets("list_duplicates", args{"domain": "customer"})).Pairs
	if len(all) != 2 {
		t.Fatalf("unexpected pairs: %+v", all)
	}
	if _, failed := as.use("decide_duplicate", args{"pair_id": all[0].ID, "decision": "guess"}); !failed {
		t.Error("an unknown decision was accepted")
	}
	as.gets("decide_duplicate", args{"pair_id": all[0].ID, "decision": "merge"})
	as.gets("decide_duplicate", args{"pair_id": all[1].ID, "decision": "keep_apart"})
	as.refuses("already decided (merged)", "decide_duplicate", args{"pair_id": all[0].ID, "decision": "keep_apart"})
	if left := parse[pairs](t, as.gets("list_duplicates", args{"domain": "customer"})); len(left.Pairs) != 0 {
		t.Errorf("%+v", left)
	}

	as.gets("split_record", args{"source_record_id": all[0].A.ID})
	as.refuses("has only this source", "split_record", args{"source_record_id": all[0].A.ID})

	id := made[0].GoldenID
	as.gets("correct_value", args{"id": id, "attribute": "address", "value": "1 Phố Huế"})
	contains(t, as.gets("fetch", args{"id": id}), "- address: 1 Phố Huế (corrected by steward@example.com (through Claude) on ")
	as.refuses("not a phone number", "correct_value", args{"id": id, "attribute": "phone", "value": "12"})
	as.refuses("unknown attribute", "correct_value", args{"id": id, "attribute": "../x", "value": "12"})
	as.gets("remove_correction", args{"id": id, "attribute": "address"})
	as.refuses("no correction", "remove_correction", args{"id": id, "attribute": "address"})

	// A load with a row that cannot be stored.
	sent := false
	job, err := c.st.StartLoad(t.Context(), "customer", "x.csv", "test", func() (store.Row, bool, error) {
		defer func() { sent = true }()
		return store.Row{Line: 2, Record: store.Input{Source: "crm", SourceID: "9", Attributes: attrs{"phone": "1"}}}, !sent, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	c.work()
	contains(t, as.gets("list_jobs", args{}), `"name":"x.csv"`, `"bad":1`)
	contains(t, as.gets("list_refused_rows", args{"job_id": job}), `"line":2`, `attribute \"name\" is required`, `"source_id":"9"`)
	as.refuses("nothing with this ID", "list_refused_rows", args{"job_id": job + 1})

	// Mapping codes keeps what is there.
	if err := c.st.SaveCodeList(t.Context(), store.CodeList{Name: "province", Label: "Province", Codes: []store.Code{{Code: "01", Label: "Hà Nội"}, {Code: "79", Label: "TP.HCM"}},
		Mappings: []store.Mapping{{Source: "crm", SourceCode: "HN", Code: "79"}, {Source: "web", SourceCode: "HN", Code: "01"}}}, "test"); err != nil {
		t.Fatal(err)
	}
	as.refuses("The lists are: province.", "map_codes", args{"list": "x", "mappings": []args{{"source": "crm", "source_code": "SG", "code": "79"}}})
	as.refuses("unknown code", "map_codes", args{"list": "province", "mappings": []args{{"source": "crm", "source_code": "SG", "code": "99"}}})
	as.refuses("no mappings", "map_codes", args{"list": "province", "mappings": []args{}})
	as.gets("map_codes", args{"list": "province", "mappings": []args{{"source": "crm", "source_code": "SG", "code": "79"}, {"source": "crm", "source_code": "HN", "code": "01"}}})
	contains(t, as.gets("get_reference_data", args{}), `{"name":"province","label":"Province","codes":2,"mappings":3,"unmapped":0}`)
	contains(t, as.gets("get_reference_data", args{"list": "province"}), `{"source":"crm","source_code":"HN","code":"01"},{"source":"crm","source_code":"SG","code":"79"},{"source":"web","source_code":"HN","code":"01"}`)

	// The log names the assistant, and administrators can ask for it.
	log := admin.connect("gemini", geminiCallback, false).gets("list_audit_log", args{})
	if n := strings.Count(log, `"actor":"steward@example.com (through Claude)"`); n != 6 {
		t.Errorf("%d entries of the assistant in %s", n, log)
	}
}

func TestAssistantsAreNotEndless(t *testing.T) {
	var l limiter
	for range callsPerMinute {
		if !l.allow(1) {
			t.Fatal("refused too early")
		}
	}
	if l.allow(1) || !l.allow(2) {
		t.Error("the limit is not for each person")
	}
	l.since = l.since.Add(-2 * callsPerMinute * 1e9)
	if !l.allow(1) {
		t.Error("the limit does not end")
	}
}
