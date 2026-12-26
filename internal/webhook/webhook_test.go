package webhook

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/1112145/open-mdm/internal/model"
	"github.com/1112145/open-mdm/internal/store"
	"github.com/1112145/open-mdm/internal/testdb"
	"github.com/1112145/open-mdm/models"
)

func TestDelivery(t *testing.T) {
	loaded, err := model.Load(models.FS)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(t.Context(), testdb.URL(t), loaded)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	broken := true
	var got []store.Event
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		at, _, _ := strings.Cut(strings.TrimPrefix(r.Header.Get("Mdm-Signature"), "t="), ",")
		sec, err := strconv.ParseInt(at, 10, 64)
		if err != nil || time.Since(time.Unix(sec, 0)) > time.Minute || r.Header.Get("Mdm-Signature") != Sign("hush", time.Unix(sec, 0), body) {
			t.Errorf("bad signature %q", r.Header.Get("Mdm-Signature"))
		}
		if broken {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		var page struct{ Items []store.Event }
		if err := json.Unmarshal(body, &page); err != nil {
			t.Error(err)
		}
		got = append(got, page.Items...)
	}))
	defer receiver.Close()

	load := func(id string) {
		t.Helper()
		if _, err := st.Ingest(t.Context(), "customer", "test", []store.Input{{Source: "crm", SourceID: id, Attributes: map[string]string{"name": "Customer " + id}}}); err != nil {
			t.Fatal(err)
		}
	}
	load("before")
	if _, err := st.AddWebhook(t.Context(), receiver.URL, "hush", "test"); err != nil {
		t.Fatal(err)
	}
	load("1")
	load("2")
	if sent, err := st.DeliverOnce(t.Context(), Send); !sent || err != nil {
		t.Fatalf("sent = %v, error = %v", sent, err)
	}
	hooks, err := st.ListWebhooks(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if hooks[0].Failures != 1 || !strings.Contains(hooks[0].LastError, "503") {
		t.Errorf("the failure was not noted: %+v", hooks[0])
	}
	if sent, _ := st.DeliverOnce(t.Context(), Send); sent {
		t.Error("tried again without waiting")
	}

	broken = false
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	for len(got) < 2 && ctx.Err() == nil {
		if _, err := st.DeliverOnce(ctx, Send); err != nil {
			t.Fatal(err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if len(got) != 2 || got[0].Attributes["name"] != "Customer 1" || got[1].Attributes["name"] != "Customer 2" || got[0].Position >= got[1].Position {
		t.Errorf("want both events in order after the outage, got %+v", got)
	}
}

func TestRedirectIsAFailure(t *testing.T) {
	s := httptest.NewServer(http.RedirectHandler("http://127.0.0.1:1/", http.StatusTemporaryRedirect))
	defer s.Close()
	if err := Send(t.Context(), s.URL, "x", nil); err == nil || !strings.Contains(err.Error(), "307") {
		t.Errorf("error = %v, want the redirect refused", err)
	}
}
