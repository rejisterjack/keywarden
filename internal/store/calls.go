package store

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/rejisterjack/keywarden/internal/fail"
	"github.com/rejisterjack/keywarden/internal/redact"
)

// CallInput is a governed invocation to persist before any upstream side effect.
type CallInput struct {
	TaskID         uuid.UUID
	AgentID        string
	ToolID         string
	MCPToolName    string
	ArgsRedacted   json.RawMessage
	ArgsHash       []byte
	Decision       string
	RuleID         string
	Reason         string
	RequestID      string
	UpstreamStatus string
	AuditType      string
	Audit          map[string]any
}

// RecordCall inserts the call and its audit event in one transaction.
func (s *Store) RecordCall(ctx context.Context, in CallInput) (Call, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Call{}, err
	}
	defer tx.Rollback(ctx)
	call, err := s.insertCall(ctx, tx, in, nil)
	if err != nil {
		return Call{}, err
	}
	if in.Audit == nil {
		in.Audit = map[string]any{}
	}
	in.Audit["tool_call_id"] = call.ID.String()
	if err := s.appendAuditTx(ctx, tx, in.AuditType, in.Audit); err != nil {
		return Call{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Call{}, err
	}
	return call, nil
}

// RecordPending inserts a call, its approval, and the audit event together.
func (s *Store) RecordPending(ctx context.Context, in CallInput, timeout time.Duration) (Call, Approval, error) {
	if timeout < time.Second {
		timeout = time.Second
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Call{}, Approval{}, err
	}
	defer tx.Rollback(ctx)
	in.Decision = "pending"
	in.UpstreamStatus = ""
	approvalID := uuid.New()
	call, err := s.insertCall(ctx, tx, in, &approvalID)
	if err != nil {
		return Call{}, Approval{}, err
	}
	orgID, err := s.org(ctx)
	if err != nil {
		return Call{}, Approval{}, err
	}
	var approval Approval
	err = tx.QueryRow(ctx, `
		INSERT INTO approvals (id, org_id, tool_call_id, args_hash, status, expires_at)
		SELECT $1, $2, $3, $4, 'pending', least(expires_at, clock_timestamp() + $5 * interval '1 microsecond')
		FROM tasks WHERE id = $6 AND org_id = $2
		RETURNING id, tool_call_id, args_hash, status, decided_by, comment, decided_at, expires_at, created_at`,
		approvalID, orgID, call.ID, in.ArgsHash, timeout.Microseconds(), in.TaskID,
	).Scan(&approval.ID, &approval.ToolCallID, &approval.ArgsHash, &approval.Status, &approval.DecidedBy, &approval.Comment, &approval.DecidedAt, &approval.ExpiresAt, &approval.CreatedAt)
	if err != nil {
		return Call{}, Approval{}, err
	}
	if in.Audit == nil {
		in.Audit = map[string]any{}
	}
	in.Audit["tool_call_id"] = call.ID.String()
	in.Audit["approval_id"] = approval.ID.String()
	in.Audit["expires_at"] = approval.ExpiresAt.UTC().Format(time.RFC3339Nano)
	if err := s.appendAuditTx(ctx, tx, "tool_call.pending", in.Audit); err != nil {
		return Call{}, Approval{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Call{}, Approval{}, err
	}
	call.ApprovalID = &approval.ID
	return call, approval, nil
}

func (s *Store) insertCall(ctx context.Context, tx pgx.Tx, in CallInput, approvalID *uuid.UUID) (Call, error) {
	orgID, err := s.org(ctx)
	if err != nil {
		return Call{}, err
	}
	var call Call
	err = tx.QueryRow(ctx, `
		INSERT INTO tool_calls (
			id, org_id, task_id, agent_id, tool_id, mcp_tool_name, args_redacted, args_hash,
			decision, policy_rule_id, reason, approval_id, request_id, upstream_status
		) SELECT $1, $2, $3, $4, $5, $6, $7::jsonb, $8,
			$9, $10, $11, $12, $13, $14
		FROM tasks WHERE org_id = $2 AND id = $3 AND agent_id = $4
		RETURNING id, task_id, agent_id, tool_id, mcp_tool_name, args_redacted, args_hash,
			decision, policy_rule_id, reason, approval_id, request_id, upstream_status, created_at`,
		uuid.New(), orgID, in.TaskID, in.AgentID, in.ToolID, in.MCPToolName, string(in.ArgsRedacted), in.ArgsHash,
		in.Decision, in.RuleID, in.Reason, approvalID, in.RequestID, in.UpstreamStatus,
	).Scan(
		&call.ID, &call.TaskID, &call.AgentID, &call.ToolID, &call.MCPToolName, &call.ArgsRedacted, &call.ArgsHash,
		&call.Decision, &call.PolicyRuleID, &call.Reason, &call.ApprovalID, &call.RequestID, &call.UpstreamStatus, &call.CreatedAt,
	)
	return call, mapRead(err, "task not found")
}

// MarkRunning claims the call exactly once. A held call must still be authorized
// for its original task, arguments, policy version and tool registration.
func (s *Store) MarkRunning(ctx context.Context, id uuid.UUID, tool Tool, policyID uuid.UUID, argsHash []byte) error {
	orgID, err := s.org(ctx)
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE tool_calls c SET upstream_status = 'running', updated_at = now()
		WHERE c.org_id = $1 AND c.id = $2 AND c.tool_id = $3 AND c.args_hash = $4
		  AND c.upstream_status = '' AND (
			c.decision = 'allow' OR (c.decision = 'approved' AND EXISTS (
				SELECT 1 FROM approvals a WHERE a.org_id = c.org_id AND a.id = c.approval_id
				  AND a.tool_call_id = c.id AND a.status = 'approved' AND a.args_hash = c.args_hash
			)))
		  AND EXISTS (
			SELECT 1 FROM tasks t WHERE t.id = c.task_id AND t.org_id = c.org_id
			  AND t.agent_id = c.agent_id AND t.revoked_at IS NULL AND t.expires_at > clock_timestamp()
			  AND (t.tool_ids IS NULL OR t.tool_ids ? c.tool_id) FOR SHARE
		  )
		  AND EXISTS (
			SELECT 1 FROM tools WHERE org_id = c.org_id AND id = c.tool_id AND secret_nonce = $5 FOR SHARE
		  )
		  AND EXISTS (
			SELECT 1 FROM policies WHERE org_id = c.org_id AND id = $6 AND active FOR SHARE
		  )`, orgID, id, tool.ID, argsHash, tool.Nonce, policyID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return fail.New(409, "call is no longer runnable")
	}
	return nil
}

// FinishCall records the upstream outcome and an audit event.
func (s *Store) FinishCall(ctx context.Context, id uuid.UUID, upstream, auditType string, payload map[string]any) error {
	orgID, err := s.org(ctx)
	if err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `
		UPDATE tool_calls SET upstream_status = $2, updated_at = now()
		WHERE id = $1 AND org_id = $3 AND
		  ((upstream_status = 'running' AND $2 IN ('ok', 'error')) OR
		   (upstream_status = '' AND $2 = 'not_called'))`, id, upstream, orgID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return fail.New(409, "call is no longer active")
	}
	if err := s.appendAuditTx(ctx, tx, auditType, payload); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// GetApproval loads one approval.
func (s *Store) GetApproval(ctx context.Context, id uuid.UUID) (Approval, error) {
	orgID, err := s.org(ctx)
	if err != nil {
		return Approval{}, err
	}
	var a Approval
	var inactive, overdue bool
	err = s.pool.QueryRow(ctx, `
		SELECT a.id, a.tool_call_id, a.args_hash, a.status, a.decided_by, a.comment, a.decided_at, a.expires_at, a.created_at,
		       t.revoked_at IS NOT NULL OR t.expires_at <= clock_timestamp(), a.expires_at <= clock_timestamp()
		FROM approvals a
		JOIN tool_calls c ON c.org_id = a.org_id AND c.id = a.tool_call_id
		JOIN tasks t ON t.org_id = c.org_id AND t.id = c.task_id
		WHERE a.org_id = $1 AND a.id = $2`, orgID, id).Scan(
		&a.ID, &a.ToolCallID, &a.ArgsHash, &a.Status, &a.DecidedBy, &a.Comment, &a.DecidedAt, &a.ExpiresAt, &a.CreatedAt, &inactive, &overdue)
	if err != nil {
		return Approval{}, mapRead(err, "approval not found")
	}
	if a.Status == "pending" && (inactive || overdue) {
		reason := "deadline passed"
		if inactive {
			reason = "task expired or revoked"
		}
		if _, err := s.ExpireApproval(ctx, id, reason); err != nil {
			return Approval{}, err
		}
		return s.GetApproval(ctx, id)
	}
	return a, nil
}

// ListApprovals returns reviewer rows. An empty status returns every state.
func (s *Store) ListApprovals(ctx context.Context, status string) ([]ApprovalView, error) {
	orgID, err := s.org(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT a.id, a.tool_call_id, a.status, a.comment, a.decided_by, a.expires_at, a.decided_at, a.created_at,
			c.agent_id, c.tool_id, coalesce(t.name, c.tool_id), c.args_redacted, encode(c.args_hash, 'hex'),
			c.policy_rule_id, c.reason, c.request_id, c.decision
		FROM approvals a
		JOIN tool_calls c ON c.org_id = a.org_id AND c.id = a.tool_call_id
		LEFT JOIN tools t ON t.org_id = a.org_id AND t.id = c.tool_id
		WHERE a.org_id = $1 AND ($2 = '' OR a.status = $2)
		ORDER BY a.created_at DESC
		LIMIT 200`, orgID, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ApprovalView{}
	for rows.Next() {
		var v ApprovalView
		var args []byte
		if err := rows.Scan(
			&v.ID, &v.ToolCallID, &v.Status, &v.Comment, &v.DecidedBy, &v.ExpiresAt, &v.DecidedAt, &v.CreatedAt,
			&v.AgentID, &v.ToolID, &v.ToolName, &args, &v.ArgsHash,
			&v.RuleID, &v.Reason, &v.RequestID, &v.Decision,
		); err != nil {
			return nil, err
		}
		v.ArgsRedacted = args
		out = append(out, v)
	}
	return out, rows.Err()
}

// Decide resolves a pending approval. The same decision is idempotent.
// A different decision, or a decision after expiry, is rejected.
func (s *Store) Decide(ctx context.Context, id uuid.UUID, approve bool, comment, by string) (Approval, error) {
	if len(comment) > 2000 {
		return Approval{}, fail.New(400, "comment is too long")
	}
	comment = redact.String(comment)
	want := "rejected"
	if approve {
		want = "approved"
	}
	orgID, err := s.org(ctx)
	if err != nil {
		return Approval{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Approval{}, err
	}
	defer tx.Rollback(ctx)
	var current Approval
	var callHash []byte
	var inactive bool
	err = tx.QueryRow(ctx, `
		SELECT a.id, a.tool_call_id, a.args_hash, a.status, a.decided_by, a.comment, a.decided_at, a.expires_at, a.created_at,
		       c.args_hash, t.revoked_at IS NOT NULL OR t.expires_at <= clock_timestamp()
		FROM approvals a
		JOIN tool_calls c ON c.org_id = a.org_id AND c.id = a.tool_call_id AND c.approval_id = a.id
		JOIN tasks t ON t.org_id = c.org_id AND t.id = c.task_id
		WHERE a.org_id = $1 AND a.id = $2 FOR UPDATE OF a, c FOR SHARE OF t`, orgID, id).Scan(
		&current.ID, &current.ToolCallID, &current.ArgsHash, &current.Status, &current.DecidedBy, &current.Comment, &current.DecidedAt, &current.ExpiresAt, &current.CreatedAt,
		&callHash, &inactive)
	if err != nil {
		return Approval{}, mapRead(err, "approval not found")
	}
	if current.Status == want {
		return current, nil
	}
	if current.Status != "pending" {
		return Approval{}, fail.New(409, "approval is already "+current.Status)
	}
	if !bytesEqual(callHash, current.ArgsHash) {
		return Approval{}, fail.New(409, "approval does not match the call")
	}
	err = tx.QueryRow(ctx, `
		UPDATE approvals
		SET status = $2, comment = $3, decided_by = $4, decided_at = clock_timestamp()
		WHERE id = $1 AND org_id = $5 AND expires_at > clock_timestamp() AND NOT $6::boolean
		RETURNING id, tool_call_id, args_hash, status, decided_by, comment, decided_at, expires_at, created_at`,
		id, want, comment, by, orgID, inactive,
	).Scan(&current.ID, &current.ToolCallID, &current.ArgsHash, &current.Status, &current.DecidedBy, &current.Comment, &current.DecidedAt, &current.ExpiresAt, &current.CreatedAt)
	if err == pgx.ErrNoRows {
		reason := "deadline passed"
		if inactive {
			reason = "task expired or revoked"
		}
		if err := expireTx(ctx, tx, orgID, current, reason); err != nil {
			return Approval{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return Approval{}, err
		}
		return Approval{}, fail.New(409, "approval expired")
	}
	if err != nil {
		return Approval{}, err
	}
	var agentID string
	err = tx.QueryRow(ctx, `
		UPDATE tool_calls SET decision = $2, updated_at = now(),
			upstream_status = CASE WHEN $2 = 'rejected' THEN 'not_called' ELSE '' END
		WHERE id = $1 AND org_id = $3 AND decision = 'pending'
		RETURNING agent_id`, current.ToolCallID, want, orgID).Scan(&agentID)
	if err == pgx.ErrNoRows {
		return Approval{}, fail.New(409, "call is no longer pending")
	}
	if err != nil {
		return Approval{}, err
	}
	if err := s.appendAuditTx(ctx, tx, "approval.decided", map[string]any{
		"agent_id":     agentID,
		"approval_id":  current.ID.String(),
		"tool_call_id": current.ToolCallID.String(),
		"status":       current.Status,
		"comment":      comment,
		"decided_by":   by,
		"args_hash":    hex.EncodeToString(current.ArgsHash),
	}); err != nil {
		return Approval{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Approval{}, err
	}
	return current, nil
}

// ExpireApproval marks a pending approval expired and returns the resulting status.
// If the approval was already decided, that status is returned and nothing is forwarded.
func (s *Store) ExpireApproval(ctx context.Context, id uuid.UUID, reason string) (string, error) {
	orgID, err := s.org(ctx)
	if err != nil {
		return "", err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	var current Approval
	err = tx.QueryRow(ctx, `
		SELECT a.id, a.tool_call_id, a.args_hash, a.status, a.decided_by, a.comment, a.decided_at, a.expires_at, a.created_at
		FROM approvals a
		JOIN tool_calls c ON c.org_id = a.org_id AND c.id = a.tool_call_id
		WHERE a.id = $1 AND a.org_id = $2 FOR UPDATE OF a`, id, orgID).Scan(
		&current.ID, &current.ToolCallID, &current.ArgsHash, &current.Status, &current.DecidedBy, &current.Comment, &current.DecidedAt, &current.ExpiresAt, &current.CreatedAt)
	if err != nil {
		return "", mapRead(err, "approval not found")
	}
	if current.Status != "pending" {
		return current.Status, nil
	}
	if err := expireTx(ctx, tx, orgID, current, reason); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return "expired", nil
}

func expireTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, current Approval, reason string) error {
	if _, err := tx.Exec(ctx, `
		UPDATE approvals SET status = 'expired', decided_at = now() WHERE id = $1 AND org_id = $2 AND status = 'pending'`, current.ID, orgID); err != nil {
		return err
	}
	var agentID string
	if err := tx.QueryRow(ctx, `
		UPDATE tool_calls SET decision = 'expired', upstream_status = 'not_called', updated_at = now()
		WHERE id = $1 AND org_id = $2 AND decision = 'pending'
		RETURNING agent_id`, current.ToolCallID, orgID).Scan(&agentID); err != nil {
		return err
	}
	return appendAuditInOrg(ctx, tx, orgID, "approval.expired", map[string]any{
		"agent_id":        agentID,
		"upstream_status": "not_called",
		"approval_id":     current.ID.String(),
		"tool_call_id":    current.ToolCallID.String(),
		"reason":          reason,
		"args_hash":       hex.EncodeToString(current.ArgsHash),
	})
}

// InterruptInFlight expires work a previous process can no longer finish.
// It never forwards those calls. Runs across all orgs at process start.
func (s *Store) InterruptInFlight(ctx context.Context) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `
		SELECT c.id, c.org_id, c.decision, a.id, c.agent_id
		FROM tool_calls c
		LEFT JOIN approvals a ON a.org_id = c.org_id AND a.tool_call_id = c.id
		WHERE c.decision = 'pending'
		   OR (c.decision IN ('allow', 'approved') AND c.upstream_status IN ('', 'running'))
		FOR UPDATE OF c`)
	if err != nil {
		return 0, err
	}
	type item struct {
		callID     uuid.UUID
		orgID      uuid.UUID
		decision   string
		approvalID *uuid.UUID
		agentID    string
	}
	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.callID, &it.orgID, &it.decision, &it.approvalID, &it.agentID); err != nil {
			rows.Close()
			return 0, err
		}
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, it := range items {
		if it.approvalID != nil {
			if _, err := tx.Exec(ctx, `
				UPDATE approvals SET status = 'expired', decided_at = now()
				WHERE id = $1 AND org_id = $2 AND status = 'pending'`, *it.approvalID, it.orgID); err != nil {
				return 0, err
			}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE tool_calls
			SET decision = 'expired', upstream_status = 'interrupted', updated_at = now()
			WHERE id = $1 AND org_id = $2`, it.callID, it.orgID); err != nil {
			return 0, err
		}
		if err := appendAuditInOrg(ctx, tx, it.orgID, "tool_call.interrupted", map[string]any{
			"agent_id":     it.agentID,
			"tool_call_id": it.callID.String(),
			"was":          it.decision,
			"reason":       "process restart",
		}); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return len(items), nil
}
