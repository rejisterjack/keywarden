package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSessionScopeAndStreamPagination(t *testing.T) {
	var inits, notes atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req Request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		token := r.Header.Get("Authorization")
		if token == "" || r.Header.Get("MCP-Protocol-Version") != protocolVersion || r.Method != "POST" {
			t.Error("missing headers or method")
		}
		if req.Method == "initialize" {
			inits.Add(1)
			w.Header().Set("Mcp-Session-Id", token+"-session")
			_ = json.NewEncoder(w).Encode(Result{JSONRPC: "2.0", ID: req.ID, Result: initializeParams()})
			return
		}
		if r.Header.Get("Mcp-Session-Id") != token+"-session" {
			t.Error("wrong MCP session")
		}
		switch req.Method {
		case "notifications/initialized":
			if !req.IsNotification() {
				t.Error("notification has id")
			}
			notes.Add(1)
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			var params map[string]string
			if err := json.Unmarshal(req.Params, &params); err != nil {
				t.Error(err)
			}
			page := `{"tools":[{"name":"first"}],"nextCursor":"cursor-A"}`
			if params["cursor"] == "cursor-A" {
				page = `{"tools":[{"name":"second"}]}`
			}
			w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
			_, _ = fmt.Fprintf(w, ": ping\r\n\r\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\"}\n\nevent: message\ndata: {\"jsonrpc\":\"2.0\",\ndata: \"id\":%s,\"result\":%s}\n\n", req.ID, page)
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
				t.Error("stream waited for disconnect")
			}
		case "tools/call":
			_ = json.NewEncoder(w).Encode(Result{JSONRPC: "2.0", ID: req.ID, Result: TextResult("done", false)})
		default:
			t.Error(req.Method)
		}
	}))
	defer srv.Close()
	c := &Client{}
	scope := WithSessionScope(t.Context(), "one")
	auth := map[string]string{"Authorization": "fixture"}
	listed, err := c.List(scope, srv.URL, auth)
	if err != nil || len(listed) != 2 || listed[1].Name != "second" {
		t.Fatalf("pages: %+v %v", listed, err)
	}
	other := WithSessionScope(t.Context(), "two")
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			ctx := scope
			if i%2 == 0 {
				ctx = other
			}
			raw, err := c.Call(ctx, srv.URL, auth, "second", nil)
			if err != nil || !strings.Contains(string(raw), "done") {
				t.Errorf("call: %s %v", raw, err)
			}
		})
	}
	wg.Wait()
	_, err = c.Call(scope, srv.URL, map[string]string{"Authorization": "rotated"}, "second", nil)
	if err != nil || inits.Load() != 3 || notes.Load() != 3 {
		t.Fatalf("sessions %d/%d, %v", inits.Load(), notes.Load(), err)
	}
}

func TestExpiredSessionDoesNotReplayTool(t *testing.T) {
	var inits, calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req Request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		switch req.Method {
		case "initialize":
			inits.Add(1)
			w.Header().Set("Mcp-Session-Id", "demo")
			_ = json.NewEncoder(w).Encode(Result{JSONRPC: "2.0", ID: req.ID, Result: initializeParams()})
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/call":
			if calls.Add(1) == 1 {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(Failure{JSONRPC: "2.0", ID: req.ID, Error: ErrorBody{Code: -32000, Message: "fixture-private"}})
		}
	}))
	defer srv.Close()
	c := &Client{}
	if _, err := c.Call(t.Context(), srv.URL, nil, "demo", nil); !errors.Is(err, errExpired) || calls.Load() != 1 {
		t.Fatalf("expired: %v", err)
	}
	if _, err := c.Call(t.Context(), srv.URL, nil, "demo", nil); err == nil || strings.Contains(err.Error(), "fixture-private") || inits.Load() != 2 || calls.Load() != 2 {
		t.Fatalf("retry: %v", err)
	}
}

func TestMCPRejectsMismatchedResultsAndRepeatedCursors(t *testing.T) {
	if _, err := decodeResult([]byte(`{"jsonrpc":"2.0","id":2,"result":{}}`), 1); err == nil {
		t.Fatal("accepted mismatched response")
	}
	_, err := listTools(func(map[string]any) (json.RawMessage, error) {
		return json.RawMessage(`{"tools":[],"nextCursor":"a"}`), nil
	})
	if err == nil {
		t.Fatal("accepted repeated cursor")
	}
}

func TestMCPStdioCancellation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	_, err := (Stdio{}).Call(ctx, os.Args[0], []string{"stdio-fixture"}, nil, "wait", nil)
	if err == nil || ctx.Err() == nil {
		t.Fatalf("wait: %v", err)
	}
}
