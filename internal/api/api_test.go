package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/1112145/open-mdm/internal/auth"
	"github.com/1112145/open-mdm/internal/model"
	"github.com/1112145/open-mdm/internal/store"
	"github.com/1112145/open-mdm/internal/testdb"
	"github.com/1112145/open-mdm/models"
)

type client struct {
	t  *testing.T
	h  http.Handler
	st *store.Store
	m  *Metrics
}

func openStore(t *testing.T) *store.Store {
	t.Helper()
	loaded, err := model.Load(models.FS)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(t.Context(), testdb.URL(t), loaded)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	return st
}

// newClient acts as an administrator on a database of its own.
func newClient(t *testing.T) client {
	t.Helper()
	st := openStore(t)
	a, err := auth.New(t.Context(), auth.Config{Insecure: true}, st)
	if err != nil {
		t.Fatal(err)
	}
	m := NewMetrics(st)
	return client{t, New(st, fstest.MapFS{"index.html": {Data: []byte("app")}}, a, m), st, m}
}

func (c client) send(r *http.Request, want int) *httptest.ResponseRecorder {
	c.t.Helper()
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, r)
	if w.Code != want {
		c.t.Fatalf("%s %s: status %d, want %d: %s", r.Method, r.URL, w.Code, want, w.Body)
	}
	return w
}

func (c client) do(method, path string, body, out any, want int) {
	c.t.Helper()
	var in io.Reader = http.NoBody
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			c.t.Fatal(err)
		}
		in = bytes.NewReader(b)
	}
	w := c.send(httptest.NewRequest(method, path, in), want)
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			c.t.Fatal(err)
		}
	}
}

// work runs the queued jobs.
func (c client) work() {
	c.t.Helper()
	for {
		busy, err := c.st.WorkOnce(c.t.Context())
		if err != nil {
			c.t.Fatal(err)
		}
		if !busy {
			return
		}
	}
}

type attrs = map[string]string

func rec(source, id string, a attrs) map[string]any {
	return map[string]any{"source": source, "source_id": id, "attributes": a}
}

func (c client) ingest(records ...map[string]any) []store.Result {
	c.t.Helper()
	var out struct{ Results []store.Result }
	c.do("POST", "/api/v1/domains/customer/records", map[string]any{"records": records}, &out, 200)
	return out.Results
}

func (c client) golden(id string) store.GoldenDetail {
	c.t.Helper()
	var g store.GoldenDetail
	c.do("GET", "/api/v1/golden/"+id, nil, &g, 200)
	return g
}

func (c client) reviews() []store.ReviewItem {
	c.t.Helper()
	var out struct{ Items []store.ReviewItem }
	c.do("GET", "/api/v1/domains/customer/reviews", nil, &out, 200)
	return out.Items
}

func TestAutoMergeAndSurvivorship(t *testing.T) {
	c := newClient(t)
	web := rec("web", "w1", attrs{"name": "Nguyen Van An", "email": "an@example.com", "phone": "+84901234567", "address": "Hà Nội"})
	first := c.ingest(web)
	second := c.ingest(rec("crm", "c1", attrs{"name": "Nguyễn Văn An", "email": "AN@example.com", "phone": "090 123 4567"}))
	if first[0].GoldenID != second[0].GoldenID {
		t.Fatal("records of the same person were not merged")
	}
	g := c.golden(first[0].GoldenID)
	want := attrs{"name": "Nguyễn Văn An", "email": "AN@example.com", "phone": "090 123 4567", "address": "Hà Nội"}
	for k, v := range want {
		if g.Attributes[k] != v {
			t.Errorf("%s = %q, want %q", k, g.Attributes[k], v)
		}
	}
	if g.Provenance["address"] != first[0].SourceRecordID || g.Provenance["phone"] != second[0].SourceRecordID {
		t.Errorf("wrong provenance: %v", g.Provenance)
	}
	c.ingest(web)
	if after := c.golden(g.ID); after.Version != g.Version {
		t.Errorf("sending the same record again changed the version from %d to %d", g.Version, after.Version)
	}
}

func TestSearchFoldsAccents(t *testing.T) {
	c := newClient(t)
	c.ingest(rec("crm", "1", attrs{"name": "Đặng Thị Hoa"}), rec("crm", "2", attrs{"name": "Lê Minh"}))
	var out struct{ Items []store.Golden }
	c.do("GET", "/api/v1/domains/customer/golden?q=dang+hoa", nil, &out, 200)
	if len(out.Items) != 1 || out.Items[0].Attributes["name"] != "Đặng Thị Hoa" {
		t.Errorf("unexpected result: %+v", out.Items)
	}
}

func TestReviewMerge(t *testing.T) {
	c := newClient(t)
	r := c.ingest(
		rec("crm", "1", attrs{"name": "Nguyễn Văn An", "phone": "0901234567"}),
		rec("erp", "2", attrs{"name": "Nguyễn Văn Anh", "phone": "0901234567"}))
	pending := c.reviews()
	if len(pending) != 1 || r[0].GoldenID == r[1].GoldenID {
		t.Fatalf("want one pending pair and two golden records, got %+v", pending)
	}
	path := fmt.Sprintf("/api/v1/reviews/%d", pending[0].ID)
	c.do("POST", path, attrs{"decision": "merge"}, nil, 204)
	c.do("POST", path, attrs{"decision": "reject"}, nil, 409)
	// Both ids must lead to the surviving record.
	if c.golden(r[0].GoldenID).ID != c.golden(r[1].GoldenID).ID {
		t.Error("the absorbed id does not lead to the survivor")
	}
	if len(c.reviews()) != 0 {
		t.Error("the queue should be empty")
	}
}

func TestReviewsFollowTheRecords(t *testing.T) {
	c := newClient(t)
	c.ingest(rec("crm", "1", attrs{"name": "Nguyễn Văn An", "phone": "0901234567"}),
		rec("erp", "2", attrs{"name": "Nguyễn Văn Anh", "phone": "0901234567"}))
	if n := len(c.reviews()); n != 1 {
		t.Fatalf("want 1 pair, got %d", n)
	}
	c.ingest(rec("erp", "2", attrs{"name": "Nguyễn Văn Anh", "phone": "0987654321"}))
	if n := len(c.reviews()); n != 0 {
		t.Errorf("a pair that no longer shares a phone still waits: %d", n)
	}
}

func TestSplitIsRemembered(t *testing.T) {
	c := newClient(t)
	a := attrs{"name": "Trần Bình", "email": "binh@example.com", "phone": "0911111111"}
	r := c.ingest(rec("crm", "1", a), rec("erp", "2", a))
	if r[0].GoldenID != r[1].GoldenID {
		t.Fatal("expected an automatic merge")
	}
	split := fmt.Sprintf("/api/v1/source-records/%d/split", r[1].SourceRecordID)
	c.do("POST", split, nil, nil, 200)
	c.do("POST", split, nil, nil, 409)
	again := c.ingest(rec("erp", "2", attrs{"name": "Trần  Bình", "email": "binh@example.com", "phone": "0911111111"}))
	if again[0].GoldenID == r[0].GoldenID {
		t.Error("matching joined records that a person had split")
	}
	// A third copy may join one side, never bridge the two.
	c.ingest(rec("web", "3", a))
	if c.golden(r[0].GoldenID).ID == c.golden(again[0].GoldenID).ID {
		t.Error("a third record joined two records that a person had split")
	}
}

func TestLateUpdateIsIgnored(t *testing.T) {
	c := newClient(t)
	newer := rec("crm", "1", attrs{"name": "New"})
	newer["updated_at"] = "2026-02-01T00:00:00Z"
	older := rec("crm", "1", attrs{"name": "Old"})
	older["updated_at"] = "2026-01-01T00:00:00Z"
	r := c.ingest(newer)
	c.ingest(older)
	if got := c.golden(r[0].GoldenID).Attributes["name"]; got != "New" {
		t.Errorf("name = %q, want New", got)
	}
}

func TestConcurrentDuplicatesMerge(t *testing.T) {
	c := newClient(t)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			b, err := json.Marshal(map[string]any{"records": []any{rec("web", fmt.Sprint(i),
				attrs{"name": "Lê Cường", "email": "cuong@example.com", "phone": "0922222222"})}})
			if err != nil {
				t.Error(err)
				return
			}
			w := httptest.NewRecorder()
			c.h.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/domains/customer/records", bytes.NewReader(b)))
			if w.Code != 200 {
				t.Errorf("status %d: %s", w.Code, w.Body)
			}
		})
	}
	wg.Wait()
	var out struct{ Items []store.Golden }
	c.do("GET", "/api/v1/domains/customer/golden", nil, &out, 200)
	if len(out.Items) != 1 || out.Items[0].Sources != 8 {
		t.Errorf("want one golden record with 8 sources, got %+v", out.Items)
	}
}

func TestInputErrors(t *testing.T) {
	c := newClient(t)
	post := "/api/v1/domains/customer/records"
	one := func(r map[string]any) any { return map[string]any{"records": []any{r}} }
	c.do("POST", post, map[string]any{"records": []any{}}, nil, 400)
	c.do("POST", post, one(rec("crm", "1", attrs{"name": "A", "colour": "red"})), nil, 422)
	c.do("POST", post, one(rec("crm", "1", attrs{"email": "a@example.com"})), nil, 422)
	c.do("POST", post, one(rec("", "1", attrs{"name": "A"})), nil, 422)
	c.do("GET", "/api/v1/domains/planet/golden", nil, nil, 404)
	c.do("GET", "/api/v1/golden/not-an-id", nil, nil, 404)
	c.do("GET", "/api/v1/domains/customer/golden?after=x", nil, nil, 400)
	c.do("GET", "/api/v1/domains/customer/golden?limit=0", nil, nil, 400)
	c.do("GET", "/api/v1/domains/customer/lookup?source=crm", nil, nil, 400)
	c.do("GET", "/api/v1/domains/customer/lookup?attribute=address&value=x", nil, nil, 422)
	c.do("GET", "/api/v1/nothing", nil, nil, 404)
	c.do("GET", "/healthz", nil, nil, 200)
	c.do("GET", "/readyz", nil, nil, 200)
}
