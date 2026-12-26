package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/text/encoding/unicode"

	"github.com/1112145/open-mdm/internal/model"
	"github.com/1112145/open-mdm/internal/store"
)

func (c client) upload(path string, settings any, file []byte, want int) []byte {
	c.t.Helper()
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	if settings != nil {
		raw, err := json.Marshal(settings)
		if err != nil {
			c.t.Fatal(err)
		}
		if err := form.WriteField("settings", string(raw)); err != nil {
			c.t.Fatal(err)
		}
	}
	w, err := form.CreateFormFile("file", "customers.csv")
	if err != nil {
		c.t.Fatal(err)
	}
	if _, err := w.Write(file); err != nil {
		c.t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		c.t.Fatal(err)
	}
	r := httptest.NewRequest("POST", path, &buf)
	r.Header.Set("Content-Type", form.FormDataContentType())
	return c.send(r, want).Body.Bytes()
}

var columns = mapping{Source: "crm", IDColumn: "Mã", Columns: map[string]string{"name": "Họ tên", "email": "Email", "phone": "SĐT"}}

func (c client) importCSV(file []byte) store.Job {
	c.t.Helper()
	var started struct {
		JobID int64 `json:"job_id"`
	}
	if err := json.Unmarshal(c.upload("/api/v1/domains/customer/csv", columns, file, 202), &started); err != nil {
		c.t.Fatal(err)
	}
	c.work()
	var j store.Job
	c.do("GET", fmt.Sprintf("/api/v1/jobs/%d", started.JobID), nil, &j, 200)
	return j
}

func (c client) list() []store.Golden {
	c.t.Helper()
	var out struct{ Items []store.Golden }
	c.do("GET", "/api/v1/domains/customer/golden", nil, &out, 200)
	return out.Items
}

func TestCSVImport(t *testing.T) {
	const text = "Mã;Họ tên;Email;SĐT\r\n1;Nguyễn Văn An;an@example.com;0901234567\r\n2;Trần Bình;binh@example.com;+84911111111\r\n"
	utf16, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewEncoder().Bytes([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	for name, file := range map[string][]byte{
		"utf-8": []byte(text), "bom": []byte("\ufeff" + text), "utf-16": utf16,
		"commas": []byte(strings.ReplaceAll(text, ";", ",")), "tabs": []byte(strings.ReplaceAll(text, ";", "\t")),
	} {
		t.Run(name, func(t *testing.T) {
			c := newClient(t)
			var p struct {
				Columns []string
				Rows    [][]string
			}
			if err := json.Unmarshal(c.upload("/api/v1/domains/customer/csv/preview", nil, file, 200), &p); err != nil {
				t.Fatal(err)
			}
			if len(p.Columns) != 4 || p.Columns[1] != "Họ tên" || len(p.Rows) != 2 || p.Rows[1][1] != "Trần Bình" {
				t.Fatalf("wrong preview: %+v", p)
			}
			if j := c.importCSV(file); j.Status != "done" || j.Total != 2 || j.Done != 2 || j.Bad != 0 {
				t.Fatalf("wrong job: %+v", j)
			}
			before := c.list()
			if len(before) != 2 {
				t.Fatalf("want 2 records, got %+v", before)
			}
			c.importCSV(file)
			for i, g := range c.list() {
				if g.Version != before[i].Version {
					t.Errorf("loading the same file again changed %s", g.ID)
				}
			}
		})
	}
}

func TestCSVRefusedRows(t *testing.T) {
	c := newClient(t)
	j := c.importCSV([]byte("Mã,Họ tên,Email,SĐT\n1,An,an@example.com,0901234567\n,Nobody,,\n3,,x@example.com,\n4,=1+1,,,extra\n"))
	if j.Status != "done" || j.Bad != 3 || j.Done != 1 {
		t.Fatalf("wrong job: %+v", j)
	}
	w := c.send(httptest.NewRequest("GET", fmt.Sprintf("/api/v1/jobs/%d/bad-rows", j.ID), http.NoBody), 200)
	got := w.Body.String()
	lines := strings.Split(strings.TrimSpace(got), "\n")
	if len(lines) != 4 || !strings.HasPrefix(lines[1], "3,") || !strings.HasPrefix(lines[2], "4,") || !strings.Contains(lines[2], "required") {
		t.Errorf("wrong refused rows:\n%s", got)
	}
	if !strings.Contains(lines[3], "'=1+1") {
		t.Errorf("a formula was not made harmless:\n%s", got)
	}
	c.upload("/api/v1/domains/customer/csv", mapping{Source: "crm", IDColumn: "None", Columns: columns.Columns}, []byte("a,b\n1,2\n"), 422)
	c.upload("/api/v1/domains/customer/csv/preview", nil, nil, 422)
}

func TestInvalidValuesAreKeptButNotUsed(t *testing.T) {
	c := newClient(t)
	r := c.ingest(rec("crm", "1", attrs{"name": "An", "email": "not an email", "phone": "0901234567"}))
	g := c.golden(r[0].GoldenID)
	if g.Attributes["email"] != "" || g.Records[0].Attributes["email"] != "not an email" || g.Records[0].Issues["email"] == "" {
		t.Errorf("want the bad email only on the source record, with a reason: %+v", g)
	}
	// A good value from a weaker source wins over a bad one from a stronger source.
	c.ingest(rec("web", "2", attrs{"name": "An", "email": "an@example.com", "phone": "0901234567"}))
	for _, i := range c.reviews() {
		c.do("POST", fmt.Sprintf("/api/v1/reviews/%d", i.ID), attrs{"decision": "merge"}, nil, 204)
	}
	if got := c.golden(r[0].GoldenID).Attributes["email"]; got != "an@example.com" {
		t.Errorf("email = %q", got)
	}
}

func TestCorrections(t *testing.T) {
	c := newClient(t)
	r := c.ingest(rec("crm", "1", attrs{"name": "An", "phone": "0901234567"}))
	path := "/api/v1/golden/" + r[0].GoldenID + "/values/"
	c.do("PUT", path+"address", attrs{"value": "Hà Nội"}, nil, 204)
	c.do("PUT", path+"phone", attrs{"value": "12"}, nil, 422)
	c.do("PUT", path+"colour", attrs{"value": "red"}, nil, 422)
	c.ingest(rec("crm", "1", attrs{"name": "An", "phone": "0901234567", "address": "Huế"}))
	g := c.golden(r[0].GoldenID)
	if g.Attributes["address"] != "Hà Nội" || g.Provenance["address"] != 0 || len(g.Corrections) != 1 || g.Corrections[0].Actor != "local" {
		t.Errorf("a new load overwrote a correction: %+v", g)
	}
	c.do("DELETE", path+"address", nil, nil, 204)
	if got := c.golden(g.ID).Attributes["address"]; got != "Huế" {
		t.Errorf("address = %q after removing the correction, want the source's value", got)
	}
}

func TestDeleteExportErase(t *testing.T) {
	c := newClient(t)
	a := attrs{"name": "Trần Bình", "email": "binh@example.com", "phone": "0911111111"}
	r := c.ingest(rec("crm", "1", a), rec("erp", "2", a), rec("crm", "9", attrs{"name": "Lê Hoa", "email": "hoa@example.com"}))
	id := r[0].GoldenID
	c.do("DELETE", fmt.Sprintf("/api/v1/source-records/%d", r[1].SourceRecordID), nil, nil, 204)
	if g := c.golden(id); len(g.Records) != 1 || g.Provenance["name"] != r[0].SourceRecordID {
		t.Errorf("want one source left behind every value: %+v", g)
	}
	var e store.Export
	c.do("GET", "/api/v1/golden/"+id+"/export", nil, &e, 200)
	if len(e.Records) != 1 || len(e.History) != 1 || len(e.Audit) != 1 || e.Audit[0].Action != "delete source record" {
		t.Errorf("the export is incomplete: %+v", e)
	}
	c.do("POST", "/api/v1/golden/"+id+"/erase", nil, nil, 204)
	c.do("GET", "/api/v1/golden/"+id, nil, nil, 404)
	if left := c.list(); len(left) != 1 {
		t.Errorf("want the other person to stay, got %+v", left)
	}
	c.do("DELETE", fmt.Sprintf("/api/v1/source-records/%d", r[2].SourceRecordID), nil, nil, 204)
	c.do("GET", "/api/v1/golden/"+r[2].GoldenID, nil, nil, 404)
}

func supplier(source, id string, a attrs) map[string]any {
	return map[string]any{"records": []any{rec(source, id, a)}}
}

func TestReferenceData(t *testing.T) {
	c := newClient(t)
	var out struct{ Results []store.Result }
	c.do("POST", "/api/v1/domains/supplier/records", supplier("erp", "s1", attrs{"name": "Công ty TNHH Sao Mai", "country": "VNM"}), &out, 200)
	id := out.Results[0].GoldenID
	if g := c.golden(id); g.Attributes["country"] != "" || g.Records[0].Issues["country"] == "" {
		t.Errorf("an unknown code was used: %+v", g)
	}
	save := map[string]any{"label": "Country", "codes": []store.Code{{Code: "VN", Label: "Vietnam"}},
		"mappings": []store.Mapping{{Source: "erp", SourceCode: "VNM", Code: "XX"}}}
	c.do("PUT", "/api/v1/code-lists/country", save, nil, 422)
	save["mappings"] = []store.Mapping{}
	c.do("PUT", "/api/v1/code-lists/country", save, nil, 204)
	c.work()
	var lists struct{ Items []store.CodeList }
	c.do("GET", "/api/v1/code-lists", nil, &lists, 200)
	if len(lists.Items) != 1 || len(lists.Items[0].Unmapped) != 1 || lists.Items[0].Unmapped[0].SourceCode != "VNM" {
		t.Fatalf("the unmapped code is not listed: %+v", lists.Items)
	}
	save["mappings"] = []store.Mapping{{Source: "erp", SourceCode: "VNM", Code: "VN"}}
	c.do("PUT", "/api/v1/code-lists/country", save, nil, 204)
	c.work()
	if got := c.golden(id).Attributes["country"]; got != "VN" {
		t.Errorf("country = %q after mapping, want VN", got)
	}
}

func TestLinksSurviveMerges(t *testing.T) {
	c := newClient(t)
	contact := func(source, id, supplierID string) map[string]any {
		r := rec(source, id, attrs{"name": "Trần Bình", "email": "binh@example.com", "phone": "0911111111"})
		r["links"] = []any{map[string]string{"type": "contact_of", "source": "erp", "source_id": supplierID}}
		return r
	}
	person := c.ingest(contact("crm", "1", "s1"))[0].GoldenID
	if l := c.golden(person).Links; len(l) != 1 || l[0].GoldenID != "" {
		t.Fatalf("want one link that waits for its target, got %+v", l)
	}
	sao := attrs{"name": "Công ty TNHH Sao Mai", "tax_code": "0101234567"}
	var first, second struct{ Results []store.Result }
	c.do("POST", "/api/v1/domains/supplier/records", supplier("erp", "s1", sao), &first, 200)
	c.do("POST", "/api/v1/domains/supplier/records", supplier("erp", "s2", sao), &second, 200)
	if first.Results[0].GoldenID != second.Results[0].GoldenID {
		t.Fatal("the suppliers were not merged")
	}
	c.ingest(contact("web", "2", "s2"))
	if l := c.golden(person).Links; len(l) != 1 || l[0].Name != sao["name"] || l[0].GoldenID != first.Results[0].GoldenID {
		t.Errorf("want one link to the merged supplier, got %+v", l)
	}
	if l := c.golden(first.Results[0].GoldenID).Links; len(l) != 1 || !l[0].Incoming || l[0].GoldenID != person {
		t.Errorf("want the contact on the supplier's side, got %+v", l)
	}
	bad := contact("crm", "5", "s1")
	bad["links"] = []any{map[string]string{"type": "owner_of", "source": "erp", "source_id": "s1"}}
	c.do("POST", "/api/v1/domains/customer/records", map[string]any{"records": []any{bad}}, nil, 422)
}

func TestModelEditing(t *testing.T) {
	c := newClient(t)
	r := c.ingest(rec("crm", "1", attrs{"name": "An", "phone": "0901234567", "address": "Hà Nội"}))
	current := func() (model.Model, int) {
		var out struct{ Models []json.RawMessage }
		c.do("GET", "/api/v1/models", nil, &out, 200)
		for _, raw := range out.Models {
			var m model.Model
			var v struct{ Version int }
			if json.Unmarshal(raw, &m) != nil || json.Unmarshal(raw, &v) != nil {
				t.Fatal("cannot read the model")
			}
			if m.Name == "customer" {
				return m, v.Version
			}
		}
		t.Fatal("no customer model")
		return model.Model{}, 0
	}
	m, version := current()
	m.Attributes[3].MaxLength = 3
	m.Attributes = append(m.Attributes, model.Attribute{Name: "tier", Label: "Tier", Normalizer: "code", Survivorship: "most_recent", Allowed: []string{"gold", "silver"}})
	body := modelBody{Model: m, BasedOn: version}
	var e store.Effect
	c.do("POST", "/api/v1/domains/customer/model/preview", body, &e, 200)
	if e.Sampled != 1 || e.NewIssues != 1 {
		t.Errorf("wrong preview: %+v", e)
	}
	if v := c.golden(r[0].GoldenID); v.Attributes["address"] == "" {
		t.Error("the preview changed a record")
	}
	c.do("PUT", "/api/v1/domains/customer/model", body, nil, 200)
	c.do("PUT", "/api/v1/domains/customer/model", body, nil, 409)
	c.do("PUT", "/api/v1/domains/planet/model", body, nil, 422)
	c.work()
	if v := c.golden(r[0].GoldenID); v.Attributes["address"] != "" || v.Records[0].Attributes["address"] != "Hà Nội" {
		t.Errorf("the new check was not applied to stored records: %+v", v)
	}
	c.ingest(rec("crm", "1", attrs{"name": "An", "phone": "0901234567", "tier": "gold"}))
	var h struct{ Items []store.ModelChange }
	c.do("GET", "/api/v1/domains/customer/model/history", nil, &h, 200)
	if len(h.Items) != 2 || h.Items[0].Actor != "local" {
		t.Errorf("wrong history: %+v", h.Items)
	}

	// A new domain needs no code.
	planet := model.Model{Name: "planet", Label: "Planet",
		Attributes: []model.Attribute{{Name: "title", Label: "Title", Normalizer: "text", Required: true, Survivorship: "most_recent"}},
		Matching: model.Matching{Blocking: []string{"title"}, Rules: []model.Rule{{Attribute: "title", Comparator: "exact", Weight: 1}},
			AutoThreshold: 0.9, AutoMinWeight: 1, ReviewThreshold: 0.8, ReviewMinWeight: 1}}
	c.do("PUT", "/api/v1/domains/planet/model", modelBody{Model: planet}, nil, 200)
	c.do("POST", "/api/v1/domains/planet/records", supplier("nasa", "1", attrs{"title": "Mars"}), nil, 200)
}

func TestQualityWorkflow(t *testing.T) {
	c := newClient(t)
	var records []map[string]any
	for i := range 300 {
		name := fmt.Sprintf("%c%c Nguyễn %c", 'a'+i%26, 'a'+i/26, 'a'+i%7)
		records = append(records, rec("crm", fmt.Sprint(i), attrs{"name": name, "email": fmt.Sprintf("p%d@example.com", i), "phone": fmt.Sprintf("09%08d", i*7919)}))
		if i%2 == 0 { // the same person
			same := attrs{"name": name, "email": fmt.Sprintf("p%d@example.com", i)}
			if i%4 == 0 {
				same["phone"] = fmt.Sprintf("09%08d", i*7919)
			}
			records = append(records, rec("erp", fmt.Sprint(i), same))
		} else { // a relative who shares the phone
			records = append(records, rec("web", fmt.Sprint(i), attrs{"name": "Trần Hòa " + name[:2], "phone": fmt.Sprintf("09%08d", i*7919)}))
		}
	}
	c.ingest(records...)
	c.do("POST", "/api/v1/domains/customer/quality/suggest", nil, nil, 409)
	var drawn struct{ Pairs int }
	c.do("POST", "/api/v1/domains/customer/quality/sample", nil, &drawn, 200)
	var page struct {
		Items []store.ReviewItem
		Left  int
	}
	c.do("GET", "/api/v1/domains/customer/quality/pairs?limit=200", nil, &page, 200)
	if drawn.Pairs < 60 || page.Left != drawn.Pairs {
		t.Fatalf("drew %d pairs, %d are waiting", drawn.Pairs, page.Left)
	}
	for _, p := range page.Items {
		same := p.A.SourceID == p.B.SourceID && p.A.Source != "web" && p.B.Source != "web"
		c.do("POST", fmt.Sprintf("/api/v1/quality/pairs/%d", p.ID), map[string]bool{"same": same}, nil, 204)
	}
	var q store.Compare
	c.do("GET", "/api/v1/domains/customer/quality", nil, &q, 200)
	if q.Current.Labelled != len(page.Items) || q.Current.AutoPrecision != 1 || q.Current.Same == 0 {
		t.Errorf("wrong report: %+v", q.Current)
	}
	c.do("POST", "/api/v1/domains/customer/quality/suggest", nil, &q, 200)
	var trained store.Compare
	c.do("POST", "/api/v1/domains/customer/quality/train", nil, &trained, 200)
	if trained.Proposed == nil || trained.Proposed.AutoPrecision < 0.99 || trained.Proposed.Found < 0.95 {
		t.Errorf("the trained method is no good: %+v", trained.Proposed)
	}
	var m model.Model
	if err := json.Unmarshal(trained.Model, &m); err != nil {
		t.Fatal(err)
	}
	// Nothing changes until an administrator saves the proposal.
	c.do("PUT", "/api/v1/domains/customer/model", modelBody{Model: m, BasedOn: trained.BasedOn}, nil, 200)
	c.work()
	if j, err := c.st.ListJobs(t.Context(), 1); err != nil || j[0].Status != "done" || j[0].Kind != "rematch" {
		t.Errorf("the records were not matched again: %+v %v", j, err)
	}
}

func TestReviewExplainsTheScore(t *testing.T) {
	c := newClient(t)
	c.ingest(rec("crm", "1", attrs{"name": "Nguyễn Văn An", "phone": "0901234567"}),
		rec("erp", "2", attrs{"name": "Nguyễn Văn Anh", "phone": "0901234567"}))
	r := c.reviews()
	if len(r) != 1 || len(r[0].Parts) != 2 {
		t.Fatalf("want one pair with a line for each value both have, got %+v", r)
	}
}

func TestMetricsHoldNoPersonalData(t *testing.T) {
	c := newClient(t)
	c.ingest(rec("crm", "1", attrs{"name": "An"}))
	c.do("GET", "/api/v1/domains/customer/lookup?attribute=email&value=secret@example.com", nil, nil, 200)
	w := httptest.NewRecorder()
	c.m.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/metrics", http.NoBody))
	b, err := io.ReadAll(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"mdm_records_loaded_total 1", "mdm_jobs_open 0", "mdm_reviews_pending 0", "mdm_webhook_backlog 0", `route="GET /api/v1/domains/{domain}/lookup",status="200"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("metrics lack %q", want)
		}
	}
	if strings.Contains(string(b), "secret") {
		t.Error("a looked-up value reached the metrics")
	}
}
