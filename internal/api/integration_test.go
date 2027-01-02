package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/1112145/open-mdm/internal/oauth"
	"github.com/1112145/open-mdm/internal/store"
	"github.com/1112145/open-mdm/internal/webhook"
)

// setupAssistant works for an administrator who allows it everything.
func setupAssistant(t *testing.T) (client, person, *assistant) {
	t.Helper()
	c, admin := assistantClient(t, true)
	admin.allowSetup(oauth.Claude)
	return c, admin, admin.connect("claude", claudeCallback, true, true)
}

// sends is a record in the form in which assistants send it.
func sends(source, id string, values ...string) args {
	list := []args{}
	for i := 0; i < len(values); i += 2 {
		list = append(list, args{"attribute": values[i], "value": values[i+1]})
	}
	return args{"source": source, "source_id": id, "values": list}
}

func TestPermissionToSetUp(t *testing.T) {
	c, admin := assistantClient(t, true)
	question := func(p person, scope string) string {
		as := &assistant{client: c, id: "claude", callback: claudeCallback}
		return p.ask("GET", "/api/v1/permission?"+as.request("scope", scope).Encode(), "", 200)
	}
	const all = "mdm.read mdm.write mdm.setup"
	contains(t, question(admin, all), `"write":true,"setup":false`)
	// It is not in the request of the person while the administrators have it off.
	if as := admin.connect("claude", claudeCallback, true, true); as.scope != "mdm.read mdm.write" {
		t.Errorf("the scope is %s", as.scope)
	}
	admin.allowSetup(oauth.Claude)
	contains(t, question(admin, all), `"write":true,"setup":true`)
	contains(t, question(c.person("steward"), "mdm.read mdm.write"), `"write":true,"setup":false`)
	contains(t, question(c.person("viewer"), all), `"write":false,"setup":false`)
	nobody := person{client: c}
	contains(t, nobody.ask("GET", "/.well-known/oauth-authorization-server", "", 200), `"scopes_supported":["mdm.read","mdm.write","mdm.setup"]`)

	as := admin.connect("claude", claudeCallback, false, true)
	if as.scope != "mdm.read mdm.setup" {
		t.Errorf("the scope is %s", as.scope)
	}
	as.refuses("may not make changes", "split_record", args{"source_record_id": 1})
	contains(t, admin.ask("GET", "/api/v1/my/assistants", "", 200), `"write":false,"setup":true`)
	contains(t, admin.ask("GET", "/api/v1/audit", "", 200), `"setup":true`)
}

func TestToolsToExplore(t *testing.T) {
	c, _ := assistantClient(t, true)
	as := c.person("viewer").connect("chatgpt", chatGPTCallback, false)
	contains(t, as.gets("get_integration_guide", args{}), `"address":"http://mdm.test"`, "Authorization: Bearer", "Mdm-Signature")
	contains(t, as.gets("get_integration_guide", args{"domain": "customer"}), `"POST http://mdm.test/api/v1/domains/customer/records"`,
		`"name":"Name (required)"`, `"email":"Email, a valid email"`, `"attributes":{`)
	as.refuses("The domains are: customer, supplier.", "get_integration_guide", args{"domain": "x"})

	contains(t, as.gets("get_domain", args{"domain": "supplier"}), `"version":1`, `"ignore_words":["công ty"`, `"blocking":["name","tax_code"`, `"url":"http://mdm.test/#/d/supplier/model"`)
	as.refuses("The domains are: customer, supplier.", "get_domain", args{"domain": "x"})

	if got := as.gets("list_sources", args{}); got != `{"sources":[]}` {
		t.Error(got)
	}
	if got := as.gets("list_changes", args{}); got != `{"changes":[],"last":0}` {
		t.Error(got)
	}
	many := make([]store.Input, 60)
	for i := range many {
		many[i] = store.Input{Source: "erp", SourceID: strings.Repeat("x", i+1), Attributes: attrs{"name": "Supplier " + strings.Repeat("y", i+1), "email": "wrong"}}
	}
	if _, err := c.st.Ingest(t.Context(), "supplier", "test", many); err != nil {
		t.Fatal(err)
	}
	if got, want := as.gets("list_sources", args{}), `{"sources":[{"domain":"supplier","source":"erp","records":60,"records_with_unused_values":60}]}`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	type feed struct {
		Changes []store.Event
		Next    int64
		Last    int64
	}
	one := parse[feed](t, as.gets("list_changes", args{"domain": "supplier"}))
	two := parse[feed](t, as.gets("list_changes", args{"domain": "supplier", "after": one.Next}))
	if len(one.Changes) != 50 || len(two.Changes) != 10 || two.Next != 0 || one.Last != two.Changes[9].Position {
		t.Errorf("%d and %d changes, next %d, last %d", len(one.Changes), len(two.Changes), two.Next, one.Last)
	}
	if got := parse[feed](t, as.gets("list_changes", args{"domain": "customer"})); len(got.Changes) != 0 || got.Last != one.Last {
		t.Errorf("%+v", got)
	}
}

func TestToolsToLoad(t *testing.T) {
	c, _, as := setupAssistant(t)
	type checked struct {
		Records []struct {
			Refused, Outcome string
			GoldenID         string `json:"golden_id"`
			NewRecord        int    `json:"new_record"`
			NotUsed          attrs  `json:"values_not_used"`
			Duplicates       []struct {
				Source   string
				SourceID string `json:"source_id"`
				GoldenID string `json:"golden_id"`
				Score    float64
			} `json:"possible_duplicates"`
		}
	}
	an := []string{"name", "Nguyễn Văn An", "email", "an@example.com", "phone", "0901234567"}
	batch := args{"domain": "customer", "records": []args{
		sends("crm", "1", an...), sends("web", "1", an...), sends("web", "2", "email", "x@example.com"), sends("web", "3", "name", "Lê Hoa", "phone", "12"),
	}}
	got := parse[checked](t, as.gets("check_records", batch)).Records
	if len(got) != 4 || got[0].Outcome != "new" || got[0].NewRecord != 1 || got[1].NewRecord != 1 || got[0].GoldenID != "" ||
		!strings.Contains(got[2].Refused, `"name" is required`) || got[2].Outcome != "" || got[3].NewRecord != 2 || got[3].NotUsed["phone"] != "not a phone number" {
		t.Errorf("%+v", got)
	}
	if left := as.gets("list_records", args{"domain": "customer"}); left != `{"records":[]}` {
		t.Errorf("a check stored %s", left)
	}
	// All or none.
	as.refuses(`record 2: invalid: attribute "name" is required`, "load_records", batch)
	if left := as.gets("list_sources", args{}); left != `{"sources":[]}` {
		t.Errorf("a refused load stored %s", left)
	}

	loaded := parse[struct {
		Loaded []struct {
			SourceRecordID int64  `json:"source_record_id"`
			GoldenID       string `json:"golden_id"`
		}
	}](t, as.gets("load_records", args{"domain": "customer", "records": []args{sends("crm", "1", an...)}})).Loaded
	later := sends("crm", "1", an...)
	later["updated_at"] = "2999-01-01T00:00:00Z"
	got = parse[checked](t, as.gets("check_records", args{"domain": "customer", "records": []args{
		sends("crm", "1", an...), sends("web", "1", an...), later, sends("shop", "9", "name", "Nguyễn Thị An", "phone", "0901234567"),
	}})).Records
	if got[0].Outcome != "updates" || got[1].Outcome != "joins" || got[1].GoldenID != loaded[0].GoldenID || got[1].NewRecord != 0 {
		t.Errorf("%+v", got)
	}
	if d := got[3].Duplicates; got[3].Outcome != "new" || len(d) == 0 || d[0].GoldenID != loaded[0].GoldenID || d[0].Score <= 0 {
		t.Errorf("%+v", got[3])
	}
	got = parse[checked](t, as.gets("check_records", args{"domain": "customer", "records": []args{sends("crm", "1", an...)}})).Records
	if got[0].Outcome != "unchanged" || got[0].GoldenID != loaded[0].GoldenID {
		t.Errorf("%+v", got)
	}

	for why, in := range map[string]args{
		`Record 0 has two values for "name".`:  {"domain": "customer", "records": []args{sends("crm", "1", "name", "A", "name", "B")}},
		"updated_at of record 0":               {"domain": "customer", "records": []args{{"source": "crm", "source_id": "1", "values": []args{}, "updated_at": "yesterday"}}},
		"The domains are: customer, supplier.": {"domain": "x", "records": []args{sends("crm", "1", an...)}},
		"1 to ":                                {"domain": "customer", "records": []args{}},
	} {
		as.refuses(why, "check_records", in)
		as.refuses(why, "load_records", in)
	}
	too := make([]args, mostRecords+1)
	for i := range too {
		too[i] = sends("crm", "1", an...)
	}
	as.refuses("Send 1 to 200 records.", "load_records", args{"domain": "customer", "records": too})
	as.refuses("check 1 to 20 records", "check_records", args{"domain": "customer", "records": too[:21]})

	as.gets("delete_source_record", args{"source_record_id": loaded[0].SourceRecordID})
	as.refuses("nothing with this ID", "delete_source_record", args{"source_record_id": loaded[0].SourceRecordID})
	if left := as.gets("list_records", args{"domain": "customer"}); left != `{"records":[]}` {
		t.Error(left)
	}
	contains(t, as.gets("list_changes", args{}), `"kind":"deleted"`)

	job, err := c.st.StartLoad(t.Context(), "customer", "x.csv", "test", once(store.Input{Source: "crm", SourceID: "9", Attributes: attrs{"name": "A"}}))
	if err != nil {
		t.Fatal(err)
	}
	contains(t, as.gets("get_job", args{"job_id": job}), `"status":"queued"`)
	c.work()
	contains(t, as.gets("get_job", args{"job_id": job}), `"status":"done"`, `"name":"x.csv"`)
	as.refuses("nothing with this ID", "get_job", args{"job_id": job + 1})
}

// once is a load of one record.
func once(in store.Input) func() (store.Row, bool, error) {
	sent := false
	return func() (store.Row, bool, error) {
		defer func() { sent = true }()
		return store.Row{Line: 1, Record: in}, !sent, nil
	}
}

func TestToolsForDomains(t *testing.T) {
	c, _, as := setupAssistant(t)
	as.gets("save_code_list", args{"list": "unit", "label": "Unit", "codes": []args{{"code": "pc", "label": "Piece"}, {"code": "kg", "label": "Kilo"}}})
	as.gets("map_codes", args{"list": "unit", "mappings": []args{{"source": "erp", "source_code": "PCS", "code": "pc"}}})
	as.gets("save_code_list", args{"list": "unit", "codes": []args{{"code": "kg", "label": "Kilogram"}, {"code": "m", "label": "Metre"}}})
	contains(t, as.gets("get_reference_data", args{"list": "unit"}), `"label":"Unit"`, `{"code":"kg","label":"Kilogram"},{"code":"m","label":"Metre"},{"code":"pc","label":"Piece"}`,
		`{"source":"erp","source_code":"PCS","code":"pc"}`)
	as.refuses("needs a name and a label", "save_code_list", args{"list": "colour", "codes": []args{}})
	as.refuses("is there twice", "save_code_list", args{"list": "unit", "codes": []args{{"code": "x", "label": "X"}, {"code": "x", "label": "Y"}}})

	product := args{"domain": "product", "based_on": 0, "label": "Product", "label_vi": "Sản phẩm", "source_priority": []string{"erp"},
		"attributes": []args{{"name": "name", "label": "Name", "normalizer": "name", "required": true, "label_vi": "Tên"}, {"name": "sku", "label": "SKU", "normalizer": "code"},
			{"name": "unit", "label": "Unit", "code_list": "unit"}},
		"blocking": []string{"sku", "name"}, "rules": []args{{"attribute": "sku", "comparator": "exact", "weight": 0.8}, {"attribute": "name", "comparator": "jaro_winkler", "weight": 0.2}},
		"links": []args{{"name": "made_by", "label": "Made by", "to": "supplier"}}}
	contains(t, as.gets("preview_domain", product), `"auto_threshold":0.95`, `"auto_min_weight":0.8`, `"normalizer":"text","survivorship":"most_recent","code_list":"unit"`, `"sampled":0`)
	if got := as.gets("list_domains", args{}); strings.Contains(got, "product") {
		t.Error("a preview stored the domain")
	}
	contains(t, as.gets("save_domain", product), `"version":1`, `"url":"http://mdm.test/#/d/product/model"`)
	as.refuses("there already, at version 1", "save_domain", product)
	as.gets("load_records", args{"domain": "product", "records": []args{
		{"source": "erp", "source_id": "1", "values": []args{{"attribute": "name", "value": "Bolt"}, {"attribute": "sku", "value": "B-1"}, {"attribute": "unit", "value": "pcs"}},
			"links": []args{{"type": "made_by", "source": "erp", "source_id": "s1"}}}}})
	contains(t, as.gets("list_records", args{"domain": "product"}), `"unit":"pc"`)

	// A change keeps everything that it does not mention.
	before := parse[struct {
		Definition map[string]any
	}](t, as.gets("get_domain", args{"domain": "customer"})).Definition
	as.gets("save_domain", args{"domain": "customer", "based_on": 1, "attributes": []args{{"name": "loyalty", "label": "Loyalty number", "normalizer": "code"}}})
	after := parse[struct {
		Version    int
		Definition map[string]any
	}](t, as.gets("get_domain", args{"domain": "customer"}))
	list := after.Definition["attributes"].([]any)
	if n := len(before["attributes"].([]any)); after.Version != 2 || len(list) != n+1 || list[n].(map[string]any)["name"] != "loyalty" {
		t.Errorf("%+v", after)
	}
	after.Definition["attributes"] = list[:len(list)-1]
	if quote(before) != quote(after.Definition) {
		t.Errorf("the rest changed\nfrom %s\nto   %s", quote(before), quote(after.Definition))
	}

	// Removing an attribute takes its rules with it.
	as.refuses("auto_min_weight is more than all rules together", "preview_domain", args{"domain": "customer", "based_on": 2, "remove_attributes": []string{"name", "email"}})
	contains(t, as.gets("preview_domain", args{"domain": "customer", "based_on": 2, "remove_attributes": []string{"phone", "loyalty"}}),
		`"rules":[{"attribute":"name","comparator"`, `"blocking":["`)
	if got := as.gets("preview_domain", args{"domain": "customer", "based_on": 2, "remove_attributes": []string{"phone", "loyalty"}}); strings.Contains(got, "phone") || strings.Contains(got, "loyalty") {
		t.Error(got)
	}

	for why, in := range map[string]args{
		"at version 2":                         {"domain": "customer", "based_on": 1},
		"The domains are: customer, product":   {"domain": "x", "based_on": 3},
		"add up to 2.00":                       {"domain": "customer", "based_on": 2, "rules": []args{{"attribute": "name", "comparator": "exact", "weight": 2}}},
		`no attribute "x"`:                     {"domain": "customer", "based_on": 2, "remove_attributes": []string{"x"}},
		"The lists are: unit.":                 {"domain": "customer", "based_on": 2, "attributes": []args{{"name": "a", "label": "A", "code_list": "x"}}},
		"needs a name (lowercase letters":      {"domain": "New One", "based_on": 0, "label": "New"},
		"unknown attribute":                    {"domain": "customer", "based_on": 2, "blocking": []string{"x"}},
		"The domains are: customer, product, ": {"domain": "customer", "based_on": 2, "links": []args{{"name": "a", "label": "A", "to": "x"}}},
	} {
		as.refuses(why, "preview_domain", in)
		as.refuses(why, "save_domain", in)
	}
	if text, failed := as.use("save_domain", args{"domain": "customer", "based_on": 2, "attributes": []args{{"name": "a", "label": "A", "format": "colour"}}}); !failed {
		t.Errorf("an unknown format was accepted: %s", text)
	}

	// The learned numbers of the statistical method survive a change, and are
	// not shown.
	m, err := c.st.Model(t.Context(), "supplier")
	if err != nil {
		t.Fatal(err)
	}
	learned := quote(m)
	learned = strings.Replace(learned, `"matching":{`, `"matching":{"method":"statistical","statistical":{"prior":0.1,"auto":0.9,"review":0.5,"attributes":{"phone":{"m":[0.8,0.1,0.1],"u":[0.1,0.1,0.8]},"name":{"m":[0.8,0.1,0.1],"u":[0.1,0.1,0.8]}}},`, 1)
	c.person("admin").ask("PUT", "/api/v1/domains/supplier/model", `{"based_on":1,"model":`+learned+`}`, 200)
	as.refuses("statistical method", "save_domain", args{"domain": "supplier", "based_on": 2, "auto_threshold": 0.9})
	if got := as.gets("save_domain", args{"domain": "supplier", "based_on": 2, "label": "Vendor", "remove_attributes": []string{"phone"}}); !strings.Contains(got, `"version":3`) {
		t.Error(got)
	}
	if got := as.gets("get_domain", args{"domain": "supplier"}); strings.Contains(got, `"prior"`) || !strings.Contains(got, `"label":"Vendor","labels":{"vi":"Nhà cung cấp"}`) {
		t.Error(got)
	}
	if m, err = c.st.Model(t.Context(), "supplier"); err != nil || m.Matching.Statistical == nil || len(m.Matching.Statistical.Attributes) != 1 {
		t.Errorf("%+v %v", m, err)
	}
}

// Links and the search for typos can be taken out again, and old versions
// brought back.
func TestToolsToUndoADomain(t *testing.T) {
	c, _, as := setupAssistant(t)
	type typo struct {
		Name string
		With []string
	}
	type preview struct {
		Definition struct {
			Label    string
			Links    []struct{ Name string }
			Matching struct {
				AutoThreshold float64 `json:"auto_threshold"`
				Typo          *typo   `json:"typo_blocking"`
			}
		}
	}
	change := func(tool string, in args) string {
		t.Helper()
		in["domain"] = "customer"
		return as.gets(tool, in)
	}
	look := func(in args) preview {
		t.Helper()
		return parse[preview](t, change("preview_domain", in))
	}

	for _, test := range []struct {
		in   args
		want *typo
	}{
		{args{}, &typo{"name", []string{"email", "phone"}}},
		{args{"typo_blocking_with": []string{"phone"}}, &typo{"name", []string{"phone"}}},
		{args{"typo_blocking_name": "address"}, &typo{"address", []string{"email", "phone"}}},
		{args{"typo_blocking_with": []string{}}, nil},
	} {
		test.in["based_on"] = 1
		if got := look(test.in).Definition.Matching.Typo; quote(got) != quote(test.want) {
			t.Errorf("%v: got %s, want %s", test.in, quote(got), quote(test.want))
		}
	}
	change("save_domain", args{"based_on": 1, "label": "Client", "auto_threshold": 0.97, "typo_blocking_with": []string{},
		"links": []args{{"name": "buys_from", "label": "Buys from", "to": "supplier"}, {"name": "part_of", "label": "Part of", "to": "customer"}}})
	for _, in := range []args{{"typo_blocking_with": []string{"phone"}}, {"typo_blocking_name": "name"}} {
		in["domain"], in["based_on"] = "customer", 2
		as.refuses("give both", "save_domain", in)
	}
	as.refuses("unknown attribute", "save_domain", args{"domain": "customer", "based_on": 2, "typo_blocking_name": "name", "typo_blocking_with": []string{"x"}})
	if got := look(args{"based_on": 2, "typo_blocking_name": "name", "typo_blocking_with": []string{"phone"}}); quote(got.Definition.Matching.Typo) != quote(typo{"name", []string{"phone"}}) {
		t.Errorf("%+v", got)
	}

	as.refuses(`no link "x"`, "save_domain", args{"domain": "customer", "based_on": 2, "remove_links": []string{"x"}})
	sent := sends("web", "1", "name", "Bình")
	sent["links"] = []args{{"type": "buys_from", "source": "erp", "source_id": "s1"}}
	as.gets("load_records", args{"domain": "customer", "records": []args{sent}})
	change("save_domain", args{"based_on": 2, "remove_links": []string{"buys_from"}})
	if got := look(args{"based_on": 3}).Definition.Links; len(got) != 2 || got[0].Name != "contact_of" || got[1].Name != "part_of" {
		t.Errorf("%+v", got)
	}
	as.refuses("buys_from", "load_records", args{"domain": "customer", "records": []args{sent}})

	list := as.gets("list_domain_versions", args{"domain": "customer"})
	contains(t, list, `{"versions":[{"version":3,"actor":"admin@example.com (through Claude)","created_at":"`, `{"version":1,"actor":"`)
	if strings.Contains(list, "matching") {
		t.Errorf("the list has the definitions: %s", list)
	}
	as.refuses("The domains are: customer", "list_domain_versions", args{"domain": "x"})
	as.refuses("has no version 9", "save_domain", args{"domain": "customer", "based_on": 3, "restore_version": 9})
	as.refuses("has no version 1", "save_domain", args{"domain": "x", "based_on": 0, "restore_version": 1})
	as.refuses("at version 3", "save_domain", args{"domain": "customer", "based_on": 1, "restore_version": 1})

	// The old version comes back as it was, and further changes apply to it.
	first, err := c.st.ModelAt(t.Context(), "customer", 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := look(args{"based_on": 3, "restore_version": 2, "label": "Buyer"}).Definition; got.Label != "Buyer" || got.Matching.AutoThreshold != 0.97 || len(got.Links) != 3 {
		t.Errorf("%+v", got)
	}
	contains(t, change("save_domain", args{"based_on": 3, "restore_version": 1}), `"version":4`)
	if now, err := c.st.Model(t.Context(), "customer"); err != nil || now.Version != 4 || quote(now) != quote(first) {
		t.Errorf("%v\ngot  %s\nwant %s", err, quote(now), quote(first))
	}
}

func TestToolsForAccess(t *testing.T) {
	c, admin, as := setupAssistant(t)
	as.refuses("needs a source", "create_api_key", args{"name": "CRM", "access": "load"})
	as.refuses("needs a source", "create_api_key", args{"name": "BI", "access": "read", "source": "crm"})
	as.refuses("a key needs a name", "create_api_key", args{"name": "", "access": "read"})
	type made struct{ Key, Use string }
	loader := parse[made](t, as.gets("create_api_key", args{"name": "CRM", "access": "load", "source": "crm"}))
	reader := parse[made](t, as.gets("create_api_key", args{"name": "BI", "access": "read"}))
	post := func(key string, want int) {
		t.Helper()
		r := httptest.NewRequest("POST", site+"/api/v1/domains/customer/records", strings.NewReader(`{"records":[{"source":"crm","source_id":"1","attributes":{"name":"A"}}]}`))
		r.Header.Set("Authorization", strings.TrimPrefix(key, "Authorization: "))
		c.send(r, want)
	}
	post(loader.Use, 200)
	post(reader.Use, 403)
	list := as.gets("list_api_keys", args{})
	contains(t, list, `"key_id":1,"name":"CRM","access":"load","source":"crm","created_by":"admin@example.com (through Claude)"`, `"access":"read"`, `"last_used_at"`)
	if strings.Contains(list, loader.Key) {
		t.Error("the key is shown again")
	}
	as.gets("revoke_api_key", args{"key_id": 1})
	as.refuses("nothing with this ID", "revoke_api_key", args{"key_id": 1})
	post(loader.Use, 401)

	var mu sync.Mutex
	status, signature, body := 204, "", ""
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		b, _ := io.ReadAll(r.Body)
		signature, body = r.Header.Get("Mdm-Signature"), string(b)
		w.WriteHeader(status)
	}))
	t.Cleanup(receiver.Close)
	as.refuses("http or https address", "add_webhook", args{"url": "ftp://example.com"})
	hook := parse[struct {
		ID     int64 `json:"webhook_id"`
		Secret string
	}](t, as.gets("add_webhook", args{"url": receiver.URL}))
	if got := as.gets("test_webhook", args{"webhook_id": hook.ID}); got != `{"accepted":true}` || body != `{"items":[]}` || signature == "" || hook.Secret == "" {
		t.Errorf("%s, received %s with %s", got, body, signature)
	}
	status = 500
	contains(t, as.gets("test_webhook", args{"webhook_id": hook.ID}), `"accepted":false`, "500")
	as.refuses("nothing with this ID", "test_webhook", args{"webhook_id": hook.ID + 1})

	as.gets("load_records", args{"domain": "customer", "records": []args{sends("web", "1", "name", "Bình")}})
	if _, err := c.st.DeliverOnce(t.Context(), webhook.Send); err != nil {
		t.Fatal(err)
	}
	contains(t, as.gets("list_webhooks", args{}), `"positions_behind":1,"failures":1,"last_error":"the receiver answered 500`)
	as.gets("set_webhook", args{"webhook_id": hook.ID, "active": false})
	contains(t, as.gets("list_webhooks", args{}), `"active":false`, `"failures":0`)
	status = 200
	as.gets("set_webhook", args{"webhook_id": hook.ID, "active": true})
	if sent, err := c.st.DeliverOnce(t.Context(), webhook.Send); err != nil || !sent || !strings.Contains(body, "Bình") {
		t.Errorf("%v %v %s", sent, err, body)
	}
	listed := as.gets("list_webhooks", args{})
	contains(t, listed, `"positions_behind":0`)
	if strings.Contains(listed, hook.Secret) {
		t.Error("the secret is shown again")
	}
	as.gets("delete_webhook", args{"webhook_id": hook.ID})
	as.refuses("nothing with this ID", "delete_webhook", args{"webhook_id": hook.ID})

	log := admin.ask("GET", "/api/v1/audit", "", 200)
	for _, action := range []string{"create key", "revoke key", "add webhook", "change webhook", "delete webhook", "load"} {
		contains(t, log, `"actor":"admin@example.com (through Claude)","action":"`+action+`"`)
	}
	if strings.Contains(log, hook.Secret) || strings.Contains(log, reader.Key) {
		t.Error("the log has a secret")
	}
}
