package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/rejisterjack/keywarden/internal/fail"
	"github.com/rejisterjack/keywarden/internal/store"
)

const heldOrder = `{"name":"orders__query","arguments":{"sql":"UPDATE demo_orders.shipments SET status = 'held' WHERE id = 1042"}}`

func TestTaskInputAndDiscoveryScope(t *testing.T) {
	h := newHarness(t, false, false)
	for _, field := range []string{`"tool_ids":[]`, `"tool_ids":null`, `"ttl_seconds":null`, `"ttl_seconds":0`, `"ttl_seconds":-1`, `"ttl_seconds":86401`, `"ttl_seconds":9223372036854775807`} {
		if status, _ := h.do(http.MethodPost, "/v1/tasks", []byte(`{"agent_id":"support",`+field+`}`)); status != 400 {
			t.Errorf("%s returned %d", field, status)
		}
	}
	out := h.adminJSON(http.MethodPost, "/v1/tasks", map[string]any{"agent_id": "support", "tool_ids": []string{"orders"}})
	token := out["token"].(string)
	task, err := h.store.Authenticate(t.Context(), token)
	if err != nil || task.Unrestricted || task.ExpiresAt.Sub(task.CreatedAt).Round(time.Second) != 15*time.Minute {
		t.Fatalf("task = %+v, %v", task, err)
	}
	list := h.mcp(token, "tools/list", "{}")
	if strings.Contains(list.raw, "catalog__") || !strings.Contains(list.raw, "orders__query") {
		t.Fatal(list)
	}
	got := h.mcp(token, "tools/call", `{"name":"catalog__lookup_order","arguments":{"password":"fictional"}}`)
	if !got.isError || !strings.Contains(got.raw, "task does not include") {
		t.Fatal(got)
	}
	h.adminRaw(http.MethodPost, "/v1/policies", []byte(`{"version":1,"rules":[]}`))
	if got := h.mcp(h.taskToken(), "tools/list", "{}"); !strings.Contains(got.raw, `"tools":[]`) {
		t.Fatal(got)
	}
	if h.mcpHit.Load() != 0 {
		t.Fatal("out-of-scope discovery or call reached the upstream")
	}
	events := h.adminRaw(http.MethodGet, "/v1/audit", nil)
	if bytes.Contains(events, []byte("fictional")) || !bytes.Contains(events, []byte("[redacted]")) {
		t.Fatal("denied call must contain only redacted arguments")
	}
}

func TestHeldCallsRecheckAuthorization(t *testing.T) {
	for _, condition := range []string{"revoked", "expired", "policy replaced", "tool replaced"} {
		t.Run(condition, func(t *testing.T) {
			h := newHarness(t, false, false)
			issued := h.adminJSON(http.MethodPost, "/v1/tasks", map[string]string{"agent_id": "support"})
			taskID := issued["task"].(map[string]any)["id"].(string)
			done := make(chan mcpResult, 1)
			go func() { done <- h.mcp(issued["token"].(string), "tools/call", heldOrder) }()
			id := h.waitPending()
			want := http.StatusConflict
			switch condition {
			case "revoked":
				h.adminJSON(http.MethodPost, "/v1/tasks/"+taskID+"/revoke", nil)
			case "expired":
				h.mustSQL(t.Context(), `UPDATE tasks SET expires_at = now() - interval '1 second'`)
			case "policy replaced":
				h.adminRaw(http.MethodPost, "/v1/policies", []byte(`{"version":1,"rules":[]}`))
				want = http.StatusOK
			case "tool replaced":
				h.adminJSON(http.MethodDelete, "/v1/tools/orders", nil)
				h.adminJSON(http.MethodPost, "/v1/tools", map[string]any{"id": "orders", "name": "New registration", "kind": "postgres", "secret": map[string]string{"dsn": h.dsn}})
				want = http.StatusOK
			}
			if status := h.adminStatus(http.MethodPost, "/v1/approvals/"+id, map[string]string{"decision": "approve"}); status != want {
				t.Errorf("decision status = %d, want %d", status, want)
			}
			select {
			case got := <-done:
				if !got.isError || h.dials.Load() != 0 {
					t.Fatalf("invalidated call forwarded: %+v", got)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("invalidated call did not terminate")
			}
			assertOutcome(t, h, id, "not_called")
		})
	}
}

func assertOutcome(t *testing.T, h *harness, id, want string) {
	t.Helper()
	var outcome string
	err := h.store.Pool().QueryRow(t.Context(), `SELECT upstream_status FROM tool_calls WHERE approval_id = $1`, id).Scan(&outcome)
	if err != nil || outcome != want {
		t.Fatalf("outcome = %q, want %q, err=%v", outcome, want, err)
	}
	if verify := h.adminJSON(http.MethodGet, "/v1/audit/verify", nil); verify["ok"] != true {
		t.Fatal(verify)
	}
}

func TestApprovalTenantAndAdminAttribution(t *testing.T) {
	h := newHarness(t, false, false)
	ctx := t.Context()
	other, foreignToken, err := h.store.CreateOrganizationWithToken(ctx, "north", "North", "operator")
	if err != nil {
		t.Fatal(err)
	}
	otherCtx := store.WithOrg(ctx, other.ID)
	reviewer, err := h.store.IssueOrgAdminToken(ctx, h.store.DefaultOrg(), "operator")
	if err != nil {
		t.Fatal(err)
	}
	token := h.taskToken()
	done := make(chan mcpResult, 1)
	go func() { done <- h.mcp(token, "tools/call", heldOrder) }()
	id := h.waitPending()
	approvalID := uuid.MustParse(id)
	a, err := h.store.GetApproval(ctx, approvalID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.ExpireApproval(otherCtx, approvalID, "cancel"); !fail.IsStatus(err, 404) {
		t.Fatalf("foreign expiry: %v", err)
	}
	if err := h.store.FinishCall(otherCtx, a.ToolCallID, "not_called", "tool_call.completed", nil); !fail.IsStatus(err, 409) {
		t.Fatalf("foreign completion: %v", err)
	}
	path := "/v1/approvals/" + id
	body := []byte(`{"decision":"deny","comment":"seen kwt_sample and kwa_sample"}`)
	if status, _ := h.doAs(http.MethodPost, path, body, "Bearer "+foreignToken); status != 404 {
		t.Fatalf("foreign decision status = %d", status)
	}
	status, raw := h.doAs(http.MethodPost, path, body, "Bearer "+reviewer)
	if status != 200 || !bytes.Contains(raw, []byte(`"decided_by":"org-admin:`)) || bytes.Contains(raw, []byte("sample")) {
		t.Errorf("unexpected decision response %d %s", status, raw)
	}
	if got := <-done; !got.isError || h.dials.Load() != 0 {
		t.Fatal(got)
	}
	assertOutcome(t, h, id, "not_called")
	events := h.adminRaw(http.MethodGet, "/v1/audit", nil)
	if !bytes.Contains(events, []byte(`"actor":"org-admin:`)) || bytes.Contains(events, []byte("sample")) || bytes.Contains(events, []byte(reviewer)) {
		t.Fatal("audit must identify the credential without retaining secrets")
	}
	foreign, err := h.store.ListAudit(otherCtx, 0, 100)
	if err != nil || len(foreign) != 2 {
		t.Fatalf("foreign events: %d, %v", len(foreign), err)
	}
}

func TestCancelledRequestExpiresWithoutForwarding(t *testing.T) {
	h := newHarness(t, false, false)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.srv.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":`+heldOrder+`}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+h.taskToken())
	done := make(chan struct{})
	go func() {
		defer close(done)
		res, err := http.DefaultClient.Do(req)
		if err == nil {
			res.Body.Close()
		}
	}()
	id := h.waitPending()
	cancel()
	<-done
	deadline := time.Now().Add(3 * time.Second)
	for {
		a, err := h.store.GetApproval(t.Context(), uuid.MustParse(id))
		if err != nil {
			t.Fatal(err)
		}
		if a.Status == "expired" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("approval status = %q", a.Status)
		}
		time.Sleep(15 * time.Millisecond)
	}
	if h.dials.Load() != 0 {
		t.Fatal("cancelled call reached the database")
	}
	assertOutcome(t, h, id, "not_called")
}

func TestNewestAuditPagesAndAdminValidation(t *testing.T) {
	h := newHarness(t, false, false)
	for _, entry := range []struct {
		path, body string
		status     int
	}{
		{"/v1/tasks", `{"agent_id":"support"} {}`, 400},
		{"/v1/policies", flowPolicy + " {}", 400},
		{"/v1/orgs/" + h.store.DefaultOrg().String() + "/tokens", `{} {}`, 400},
		{"/v1/tasks", `{"agent_id":"support"}` + strings.Repeat(" ", 1<<20), 413},
		{"/v1/orgs", `{"slug":"north","name":"North","label":"` + strings.Repeat("x", 201) + `"}`, 400},
	} {
		if status, _ := h.do(http.MethodPost, entry.path, []byte(entry.body)); status != entry.status {
			t.Errorf("%s = %d", entry.path, status)
		}
	}
	h.adminJSON(http.MethodPost, "/v1/orgs", map[string]string{"slug": "north", "name": "North"})
	read := func(q string) []store.AuditEvent {
		var page struct {
			Events []store.AuditEvent `json:"events"`
		}
		if err := json.Unmarshal(h.adminRaw(http.MethodGet, "/v1/audit?"+q, nil), &page); err != nil {
			t.Fatal(err)
		}
		return page.Events
	}
	if len(read("agent=unknown")) != 0 || len(read("agent_id=support&before=0")) != 1 {
		t.Fatal("audit agent filter returned unrelated events")
	}
	if verify := h.adminJSON(http.MethodGet, "/v1/audit/verify", nil); verify["org_id"] != h.store.DefaultOrg().String() {
		t.Fatalf("audit verify org: %v", verify)
	}
	all, newest := read("after=0"), read("before=0&limit=2")
	if len(all) < 4 || len(newest) != 2 || newest[0].Seq != all[len(all)-1].Seq || newest[1].Seq != all[len(all)-2].Seq {
		t.Fatal("invalid newest page")
	}
	older := read(fmt.Sprintf("before=%d", newest[1].Seq))
	if len(older) != len(all)-2 || older[0].Seq != all[len(all)-3].Seq {
		t.Fatal("invalid older page")
	}
	for _, query := range []string{"after=0&before=0", "before=-1", "before=bad", "limit=501"} {
		if status, _ := h.do(http.MethodGet, "/v1/audit?"+query, nil); status != 400 {
			t.Errorf("%s = %d", query, status)
		}
	}
}

func TestDemoLockRejectsBootstrapWrites(t *testing.T) {
	h := newHarness(t, true, true)
	for _, path := range []string{"/v1/orgs", "/v1/orgs/" + h.store.DefaultOrg().String() + "/tokens", "/v1/policies", "/v1/tools"} {
		if status, _ := h.do(http.MethodPost, path, []byte("{}")); status != 403 {
			t.Errorf("%s = %d", path, status)
		}
	}
}
