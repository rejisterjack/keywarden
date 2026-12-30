package upstream

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rejisterjack/keywarden/internal/fixture"
	"github.com/rejisterjack/keywarden/internal/store"
)

func TestDispatcherMCPFixture(t *testing.T) {
	srv := httptest.NewServer(fixture.Handler())
	defer srv.Close()
	cfg, _ := json.Marshal(map[string]string{"url": srv.URL})
	tool := store.Tool{Kind: "mcp_http", ID: "catalog", Config: cfg}
	d := Dispatcher{}
	sec := []byte(`{}`)
	tools, err := d.List(t.Context(), tool, sec)
	if err != nil || len(tools) != 3 {
		t.Fatalf("tools=%v err=%v", tools, err)
	}
	raw, err := d.Call(t.Context(), tool, sec, "lookup_order", []byte(`{"order_id":"1204"}`))
	if err != nil || !strings.Contains(raw, "1204") || !strings.Contains(raw, "shipped") {
		t.Fatalf("result=%s err=%v", raw, err)
	}
	if _, err := d.Call(t.Context(), tool, sec, "unknown", nil); err == nil {
		t.Fatal("reported failed tool as a success")
	}
	if _, err := d.List(t.Context(), store.Tool{Kind: "mcp_stdio"}, sec); err == nil {
		t.Fatal("stdio must default off")
	}
}
