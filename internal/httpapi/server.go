package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rejisterjack/keywarden/internal/config"
	"github.com/rejisterjack/keywarden/internal/fail"
	"github.com/rejisterjack/keywarden/internal/limit"
	"github.com/rejisterjack/keywarden/internal/proxy"
	"github.com/rejisterjack/keywarden/internal/redact"
	"github.com/rejisterjack/keywarden/internal/requestid"
	"github.com/rejisterjack/keywarden/internal/store"
	"github.com/rejisterjack/keywarden/internal/version"
)

// Server is the control plane and the MCP endpoint.
type Server struct {
	Store   *store.Store
	Proxy   *proxy.Proxy
	Cfg     config.Config
	Log     *slog.Logger
	Limit   *limit.Limiter
	Fixture http.Handler
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /readyz", s.ready)
	mux.HandleFunc("GET /v1/meta", s.meta)
	mux.HandleFunc("/mcp", s.mcp)
	if s.Cfg.Demo && s.Fixture != nil {
		mux.Handle("/demo/mcp", s.Fixture)
	}
	mux.HandleFunc("GET /v1/orgs", s.listOrgs)
	mux.HandleFunc("POST /v1/orgs", s.createOrg)
	mux.HandleFunc("POST /v1/orgs/{id}/tokens", s.issueOrgToken)
	mux.HandleFunc("GET /v1/agents", s.listAgents)
	mux.HandleFunc("POST /v1/agents", s.createAgent)
	mux.HandleFunc("DELETE /v1/agents/{id}", s.deleteAgent)
	mux.HandleFunc("GET /v1/tools", s.listTools)
	mux.HandleFunc("POST /v1/tools", s.createTool)
	mux.HandleFunc("DELETE /v1/tools/{id}", s.deleteTool)
	mux.HandleFunc("GET /v1/policies", s.listPolicies)
	mux.HandleFunc("GET /v1/policies/active", s.activePolicy)
	mux.HandleFunc("POST /v1/policies", s.applyPolicy)
	mux.HandleFunc("GET /v1/tasks", s.listTasks)
	mux.HandleFunc("POST /v1/tasks", s.createTask)
	mux.HandleFunc("POST /v1/tasks/{id}/revoke", s.revokeTask)
	mux.HandleFunc("GET /v1/approvals", s.listApprovals)
	mux.HandleFunc("POST /v1/approvals/{id}", s.decideApproval)
	mux.HandleFunc("GET /v1/audit", s.listAudit)
	mux.HandleFunc("GET /v1/audit/verify", s.verifyAudit)
	return s.wrap(mux)
}

func (s *Server) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-Id")
		if id == "" || len(id) > 128 || strings.ContainsAny(id, " \t\r\n") || redact.String(id) != id {
			id = uuid.NewString()
		}
		w.Header().Set("X-Request-Id", id)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		r = r.WithContext(requestid.With(r.Context(), id))
		sw := &statusWriter{ResponseWriter: w, code: 200}
		if strings.HasPrefix(r.URL.Path, "/mcp") || strings.HasPrefix(r.URL.Path, "/demo/mcp") {
			if s.Limit != nil && !s.Limit.Allow(clientIP(r, s.Cfg.TrustProxy)) {
				sw.Header().Set("Retry-After", "1")
				writeError(sw, http.StatusTooManyRequests, "rate limit exceeded")
				return
			}
		}
		if needsAdmin(r.URL.Path) {
			tok := bearer(r)
			if isOrgRoute(r.URL.Path) && store.AuthenticateBootstrap(tok, s.Cfg.AdminToken) {
				r = r.WithContext(withBootstrap(store.WithAdmin(r.Context(), "process-admin")))
			} else {
				orgID, actor, err := s.Store.AuthenticateAdminIdentity(r.Context(), tok, s.Cfg.AdminToken)
				if err != nil {
					s.fail(sw, err)
					return
				}
				r = r.WithContext(store.WithAdmin(store.WithOrg(r.Context(), orgID), actor))
			}
		}
		if s.locked(r) {
			writeError(sw, http.StatusForbidden, "the hosted demo does not accept this change")
			return
		}
		next.ServeHTTP(sw, r)
		if s.Log != nil && r.URL.Path != "/healthz" && r.URL.Path != "/readyz" {
			s.Log.Info("request", "method", r.Method, "path", redact.String(r.URL.Path), "status", sw.code, "request_id", id)
		}
	})
}

func (s *Server) locked(r *http.Request) bool {
	if !s.Cfg.DemoLock || r.Method == http.MethodGet || r.Method == http.MethodHead {
		return false
	}
	switch {
	case isOrgRoute(r.URL.Path),
		strings.HasPrefix(r.URL.Path, "/v1/agents"),
		strings.HasPrefix(r.URL.Path, "/v1/tools"),
		strings.HasPrefix(r.URL.Path, "/v1/policies"):
		return true
	default:
		return false
	}
}

func needsAdmin(path string) bool {
	switch path {
	case "/healthz", "/readyz", "/v1/meta", "/mcp", "/demo/mcp":
		return false
	default:
		return true
	}
}

func isOrgRoute(path string) bool {
	return path == "/v1/orgs" || strings.HasPrefix(path, "/v1/orgs/")
}

type bootstrapKey struct{}

func withBootstrap(ctx context.Context) context.Context {
	return context.WithValue(ctx, bootstrapKey{}, true)
}

func isBootstrap(ctx context.Context) bool {
	v, _ := ctx.Value(bootstrapKey{}).(bool)
	return v
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.Ping(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) meta(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"name":          "keywarden",
		"version":       version.Version,
		"demo":          s.Cfg.Demo,
		"demo_lock":     s.Cfg.DemoLock,
		"single_tenant": s.Cfg.SingleTenant,
		"default_org":   s.Store.DefaultOrg().String(),
	})
}

func (s *Server) mcp(w http.ResponseWriter, r *http.Request) {
	task, err := s.Store.Authenticate(r.Context(), bearer(r))
	if err != nil {
		s.fail(w, err)
		return
	}
	ctx := store.WithOrg(r.Context(), task.OrgID)
	s.Proxy.ServeMCP(w, r.WithContext(proxy.WithTask(ctx, task)))
}

func (s *Server) listOrgs(w http.ResponseWriter, r *http.Request) {
	if isBootstrap(r.Context()) {
		items, err := s.Store.ListOrganizations(r.Context())
		if err != nil {
			s.fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"organizations": items})
		return
	}
	orgID, ok := store.OrgFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	item, err := s.Store.GetOrganization(r.Context(), orgID)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"organizations": []store.Organization{item}})
}

func (s *Server) createOrg(w http.ResponseWriter, r *http.Request) {
	if !isBootstrap(r.Context()) {
		writeError(w, http.StatusForbidden, "creating an organization requires the process admin token")
		return
	}
	var body struct {
		Slug  string `json:"slug"`
		Name  string `json:"name"`
		Label string `json:"label"`
	}
	if !decode(w, r, &body) {
		return
	}
	org, token, err := s.Store.CreateOrganizationWithToken(r.Context(), body.Slug, body.Name, body.Label)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"organization": org, "token": token})
}

func (s *Server) issueOrgToken(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid organization id")
		return
	}
	if !isBootstrap(r.Context()) {
		orgID, ok := store.OrgFrom(r.Context())
		if !ok || orgID != id {
			writeError(w, http.StatusForbidden, "token can only be issued for the authenticated organization")
			return
		}
	}
	var body struct {
		Label string `json:"label"`
	}
	if !decodeBody(w, r, &body, true) {
		return
	}
	token, err := s.Store.IssueOrgAdminToken(r.Context(), id, body.Label)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"token": token})
}

func (s *Server) listAgents(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListAgents(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"agents": items})
}

func (s *Server) createAgent(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if !decode(w, r, &body) {
		return
	}
	item, err := s.Store.CreateAgent(r.Context(), body.ID, body.Name)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) deleteAgent(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteAgent(r.Context(), r.PathValue("id")); err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listTools(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListTools(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tools": items})
}

func (s *Server) createTool(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID     string          `json:"id"`
		Name   string          `json:"name"`
		Kind   string          `json:"kind"`
		Config json.RawMessage `json:"config"`
		Secret json.RawMessage `json:"secret"`
	}
	if !decode(w, r, &body) {
		return
	}
	item, err := s.Store.CreateTool(r.Context(), store.CreateToolInput{
		ID: body.ID, Name: body.Name, Kind: body.Kind, Config: body.Config, Secret: body.Secret,
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) deleteTool(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteTool(r.Context(), r.PathValue("id")); err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listPolicies(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListPolicies(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"policies": items})
}

func (s *Server) activePolicy(w http.ResponseWriter, r *http.Request) {
	item, err := s.Store.ActivePolicy(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) applyPolicy(w http.ResponseWriter, r *http.Request) {
	var body json.RawMessage
	if !decode(w, r, &body) {
		return
	}
	item, err := s.Store.ApplyPolicy(r.Context(), body)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) listTasks(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListTasks(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tasks": items})
}

func (s *Server) createTask(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AgentID    string          `json:"agent_id"`
		TTLSeconds json.RawMessage `json:"ttl_seconds"`
		ToolIDs    json.RawMessage `json:"tool_ids"`
	}
	if !decode(w, r, &body) {
		return
	}
	// Only omission selects the defaults. Validate before converting to duration.
	var seconds int
	if body.TTLSeconds != nil && (json.Unmarshal(body.TTLSeconds, &seconds) != nil || seconds < 1 || seconds > 86400) {
		writeError(w, http.StatusBadRequest, "ttl_seconds must be between 1 and 86400")
		return
	}
	var tools []string
	if body.ToolIDs != nil && (json.Unmarshal(body.ToolIDs, &tools) != nil || len(tools) == 0) {
		writeError(w, http.StatusBadRequest, "tool_ids must be a nonempty list or omitted")
		return
	}
	task, raw, err := s.Store.IssueTask(r.Context(), body.AgentID, tools, time.Duration(seconds)*time.Second)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"task": task, "token": raw})
}

func (s *Server) revokeTask(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid task id")
		return
	}
	if err := s.Store.RevokeTask(r.Context(), id); err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listApprovals(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "pending"
	}
	if status == "all" {
		status = ""
	}
	items, err := s.Store.ListApprovals(r.Context(), status)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"approvals": items})
}

func (s *Server) decideApproval(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid approval id")
		return
	}
	var body struct {
		Decision string `json:"decision"`
		Comment  string `json:"comment"`
	}
	if !decode(w, r, &body) {
		return
	}
	approve, ok := approvalDecision(body.Decision)
	if !ok {
		writeError(w, http.StatusBadRequest, "decision must be approve or deny")
		return
	}
	item, err := s.Store.Decide(r.Context(), id, approve, body.Comment, store.AdminFrom(r.Context()))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) listAudit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	key := "after"
	if q.Has("before") {
		if q.Has("after") {
			writeError(w, http.StatusBadRequest, "specify either before or after")
			return
		}
		key = "before"
	}
	var cursor int64
	var err error
	if q.Has(key) {
		cursor, err = strconv.ParseInt(q.Get(key), 10, 64)
		if err != nil || cursor < 0 {
			writeError(w, http.StatusBadRequest, "invalid audit cursor")
			return
		}
	}
	limit := 100
	if q.Has("limit") {
		limit, err = strconv.Atoi(q.Get("limit"))
		if err != nil || limit < 1 || limit > 500 {
			writeError(w, http.StatusBadRequest, "limit must be between 1 and 500")
			return
		}
	}
	agent := q.Get("agent_id")
	if agent == "" {
		agent = q.Get("agent")
	}
	items, err := s.Store.QueryAudit(r.Context(), store.AuditQuery{
		Cursor: cursor, Limit: limit, NewestFirst: key == "before", AgentID: agent,
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": items})
}

func (s *Server) verifyAudit(w http.ResponseWriter, r *http.Request) {
	res, err := s.Store.VerifyAudit(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	var fe *fail.Error
	if errors.As(err, &fe) {
		writeError(w, fe.Status, redact.String(fe.Error()))
		return
	}
	if s.Log != nil {
		s.Log.Error("request failed", "err", redact.String(err.Error()))
	}
	writeError(w, http.StatusInternalServerError, "internal error")
}

func approvalDecision(v string) (approve bool, ok bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "approve", "approved":
		return true, true
	case "deny", "rejected":
		return false, true
	default:
		return false, false
	}
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	return decodeBody(w, r, dst, false)
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any, optional bool) bool {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body is too large")
		} else {
			writeError(w, http.StatusBadRequest, "invalid JSON")
		}
		return false
	}
	raw = bytes.TrimSpace(raw)
	if optional && len(raw) == 0 {
		return true
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if len(raw) == 0 || raw[0] != '{' || dec.Decode(dst) != nil || dec.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func bearer(r *http.Request) string {
	scheme, rest, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(rest)
}

func clientIP(r *http.Request, trust bool) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if trust {
		if fwd := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); fwd != "" {
			first, _, _ := strings.Cut(fwd, ",")
			first = strings.TrimSpace(first)
			if first != "" {
				return first
			}
		}
	}
	return host
}

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (s *statusWriter) WriteHeader(code int) {
	s.code = code
	s.ResponseWriter.WriteHeader(code)
}
