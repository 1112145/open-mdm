package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/1112145/open-mdm/internal/auth"
)

// accessClient has real sign-in, so requests need a session or a key.
func accessClient(t *testing.T) client {
	t.Helper()
	st := openStore(t)
	a, err := auth.New(t.Context(), auth.Config{PublicURL: "http://mdm.test", ClientID: "mdm",
		AuthURL: "http://idp.test/a", TokenURL: "http://idp.test/t", UserInfoURL: "http://idp.test/u"}, st)
	if err != nil {
		t.Fatal(err)
	}
	m := NewMetrics(st)
	return client{t, New(st, fstest.MapFS{"index.html": {Data: []byte("app")}}, a, m), st, m}
}

func (c client) session(role string) string {
	c.t.Helper()
	token, err := c.st.SignIn(c.t.Context(), "test", role+"-id", role+"@example.com", "", role, false, time.Hour)
	if err != nil {
		c.t.Fatal(err)
	}
	return token
}

// status sends a request without a body and returns only the status.
func (c client) status(pattern string, prepare func(*http.Request)) int {
	method, path, _ := strings.Cut(pattern, " ")
	path = strings.NewReplacer("{domain}", "customer", "{id}", "0", "{attribute}", "name", "{name}", "x").Replace(path)
	r := httptest.NewRequest(method, path, http.NoBody)
	prepare(r)
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, r)
	return w.Code
}

func TestEveryRouteChecksAccess(t *testing.T) {
	c := accessClient(t)
	level := map[string]int{"": 0, "viewer": 1, "steward": 2, "admin": 3}
	cookies := map[string]string{}
	for role := range level {
		cookies[role] = c.session(role)
	}
	readKey, err := c.st.CreateKey(t.Context(), "reader", "", "test")
	if err != nil {
		t.Fatal(err)
	}
	sourceKey, err := c.st.CreateKey(t.Context(), "loader", "crm", "test")
	if err != nil {
		t.Fatal(err)
	}

	// Written out, so that opening a route takes a change here too.
	need := map[string]int{
		"GET /api/v1/models": 1, "GET /api/v1/domains/{domain}/golden": 1, "GET /api/v1/domains/{domain}/lookup": 1,
		"GET /api/v1/golden/{id}": 1, "GET /api/v1/changes": 1, "GET /api/v1/domains/{domain}/reviews": 1,
		"GET /api/v1/domains/{domain}/quality": 1, "GET /api/v1/code-lists": 1,
		"GET /api/v1/permission": 1, "POST /api/v1/permission": 1, "GET /api/v1/my/assistants": 1, "DELETE /api/v1/my/assistants/{id}": 1,
		"POST /api/v1/domains/{domain}/records": 2, "POST /api/v1/domains/{domain}/loads": 2, "GET /api/v1/jobs/{id}": 2,
		"GET /api/v1/jobs": 2, "GET /api/v1/jobs/{id}/bad-rows": 2, "POST /api/v1/domains/{domain}/csv/preview": 2,
		"POST /api/v1/domains/{domain}/csv": 2, "POST /api/v1/reviews/{id}": 2, "POST /api/v1/source-records/{id}/split": 2,
		"PUT /api/v1/golden/{id}/values/{attribute}": 2, "DELETE /api/v1/golden/{id}/values/{attribute}": 2,
		"GET /api/v1/domains/{domain}/quality/pairs": 2, "POST /api/v1/quality/pairs/{id}": 2, "PUT /api/v1/code-lists/{name}": 2,
	}
	keyReads := map[string]bool{"GET /api/v1/models": true, "GET /api/v1/domains/{domain}/golden": true,
		"GET /api/v1/domains/{domain}/lookup": true, "GET /api/v1/golden/{id}": true, "GET /api/v1/changes": true}
	keyLoads := map[string]bool{"POST /api/v1/domains/{domain}/records": true, "POST /api/v1/domains/{domain}/loads": true, "GET /api/v1/jobs/{id}": true}

	check := func(who, pattern string, open bool, status int) {
		t.Helper()
		if refused := status == 403 || status == 401; refused == open {
			t.Errorf("%s %s: status %d, want open = %v", who, pattern, status, open)
		}
	}
	for _, r := range routes {
		min, ok := need[r.pattern]
		if !ok {
			min = 3 // everything else is for administrators
		}
		if got := c.status(r.pattern, func(*http.Request) {}); got != 401 {
			t.Errorf("nobody %s: status %d, want 401", r.pattern, got)
		}
		for role, l := range level {
			check("role "+role, r.pattern, l >= min, c.status(r.pattern, func(q *http.Request) {
				q.AddCookie(&http.Cookie{Name: "mdm_session", Value: cookies[role]})
			}))
		}
		bearer := func(k string) func(*http.Request) {
			return func(q *http.Request) { q.Header.Set("Authorization", "Bearer "+k) }
		}
		check("read key", r.pattern, keyReads[r.pattern], c.status(r.pattern, bearer(readKey)))
		check("source key", r.pattern, keyLoads[r.pattern], c.status(r.pattern, bearer(sourceKey)))
		if got := c.status(r.pattern, bearer("mdm_wrong")); got != 401 {
			t.Errorf("wrong key %s: status %d, want 401", r.pattern, got)
		}
	}
}

func TestSourceKeyIsHeldToItsSource(t *testing.T) {
	c := accessClient(t)
	key, err := c.st.CreateKey(t.Context(), "crm loader", "crm", "test")
	if err != nil {
		t.Fatal(err)
	}
	post := func(path, body string, want int) string {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+key)
		return c.send(r, want).Body.String()
	}
	const records, loads = "/api/v1/domains/customer/records", "/api/v1/domains/customer/loads"
	mine := `{"source":"crm","source_id":"1","attributes":{"name":"A"}}`
	theirs := `{"source":"erp","source_id":"1","attributes":{"name":"A"}}`
	post(records, `{"records":[`+mine+`]}`, 200)
	post(records, `{"records":[`+mine+`,`+theirs+`]}`, 403)
	post(loads, `{"records":[`+mine+`]}`, 202)
	post(loads, `{"records":[`+theirs+`]}`, 403)

	// Every change says who made it.
	audit, err := c.st.ListAudit(t.Context(), 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(audit) == 0 || audit[0].Actor != "key:crm loader" {
		t.Errorf("the load is not in the audit log under the key: %+v", audit)
	}

	keys, err := c.st.ListKeys(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := c.st.RevokeKey(t.Context(), keys[0].ID, "test"); err != nil {
		t.Fatal(err)
	}
	post(records, `{"records":[`+mine+`]}`, 401)
}

func TestOtherSitesCannotSendChanges(t *testing.T) {
	c := accessClient(t)
	token := c.session("admin")
	r := httptest.NewRequest("POST", "http://mdm.test/api/v1/domains/customer/records",
		strings.NewReader(`{"records":[{"source":"crm","source_id":"1","attributes":{"name":"A"}}]}`))
	r.AddCookie(&http.Cookie{Name: "mdm_session", Value: token})
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	c.send(r, 403)
}

func TestRoleChangeAppliesAtOnce(t *testing.T) {
	c := accessClient(t)
	token := c.session("steward")
	users, err := c.st.ListUsers(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	jobs := func(want int) {
		t.Helper()
		r := httptest.NewRequest("GET", "/api/v1/jobs", http.NoBody)
		r.AddCookie(&http.Cookie{Name: "mdm_session", Value: token})
		c.send(r, want)
	}
	jobs(200)
	if err := c.st.SetRole(t.Context(), users[0].ID, "", "test"); err != nil {
		t.Fatal(err)
	}
	jobs(403)
}
