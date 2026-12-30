package proxy

import (
	"github.com/rejisterjack/keywarden/internal/store"
	"github.com/rejisterjack/keywarden/internal/version"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTransportContract(t *testing.T) {
	for _, tc := range []struct {
		method, body string
		task         bool
		status       int
		contains     string
	}{
		{"GET", "", false, 405, "sse is not offered"},
		{"DELETE", "", false, 204, ""},
		{"PUT", "", false, 405, "method not allowed"},
		{"POST", "", false, 200, "unauthorized"},
		{"POST", "{", true, 200, "invalid request"},
		{"POST", `{"jsonrpc":"2.0","method":"ping","id":1}`, true, 200, `"result":{}`},
		{"POST", `{"jsonrpc":"2.0","method":"initialize","id":2}`, true, 200, version.Version},
		{"POST", `{"jsonrpc":"2.0","method":"notifications/initialized"}`, true, 202, ""},
		{"POST", `{"jsonrpc":"2.0","method":"other","id":3}`, true, 200, "method not found"},
	} {
		req := httptest.NewRequest(tc.method, "/mcp", strings.NewReader(tc.body))
		if tc.task {
			req = req.WithContext(WithTask(req.Context(), store.Task{}))
		}
		w := httptest.NewRecorder()
		new(Proxy).ServeMCP(w, req)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.contains) {
			t.Errorf("%s %s returned %d %q", tc.method, tc.body, w.Code, w.Body.String())
		}
	}
}
