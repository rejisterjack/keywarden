package policy

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/open-policy-agent/opa/v1/ast"
	"github.com/open-policy-agent/opa/v1/rego"
	"github.com/rejisterjack/keywarden/internal/slug"
)

// regoTimeout bounds one policy evaluation. A slow module denies the call
// rather than stalling the data plane.
const regoTimeout = 2 * time.Second

// Compile once for the parsed document, including discovery over many names.
type regoPolicy struct {
	module   string
	decision rego.PreparedEvalQuery
	visible  *rego.PreparedEvalQuery
}

func preparePolicy(module string) (*regoPolicy, error) {
	ctx, cancel := context.WithTimeout(context.Background(), regoTimeout)
	defer cancel()
	q, err := prepareRego(ctx, "data.keywarden.decision", module)
	if err != nil {
		return nil, err
	}
	p := &regoPolicy{module: module, decision: q}
	for _, m := range q.Modules() {
		for _, rule := range m.Rules {
			if rule.Ref().String() == "data.keywarden.visible" {
				v, err := prepareRego(ctx, "data.keywarden.visible", module)
				if err != nil {
					return nil, err
				}
				p.visible = &v
				return p, nil
			}
		}
	}
	return p, nil
}

func (d Document) regoPolicy() (*regoPolicy, error) {
	if d.compiled != nil && d.compiled.module == d.Rego {
		return d.compiled, nil
	}
	return preparePolicy(d.Rego)
}

// prepareRego compiles a module with the supported OPA v1 API.
// Rego v1 is tried first. Modules written in the older syntax, including
// those that opt in with `import rego.v1`, still compile.
func prepareRego(ctx context.Context, query, module string) (rego.PreparedEvalQuery, error) {
	// Policy evaluation is local. A policy cannot perform network requests
	// or consult the proxy process environment.
	blocked := map[string]struct{}{"http.send": {}, "net.lookup_ip_addr": {}, "opa.runtime": {}}
	prepared, v1Err := rego.New(
		rego.Query(query),
		rego.UnsafeBuiltins(blocked),
		rego.StrictBuiltinErrors(true),
		rego.Module("policy.rego", module),
		rego.SetRegoVersion(ast.RegoV1),
	).PrepareForEval(ctx)
	if v1Err == nil {
		return prepared, nil
	}
	prepared, v0Err := rego.New(
		rego.Query(query),
		rego.UnsafeBuiltins(blocked),
		rego.StrictBuiltinErrors(true),
		rego.Module("policy.rego", module),
		rego.SetRegoVersion(ast.RegoV0),
	).PrepareForEval(ctx)
	if v0Err == nil {
		return prepared, nil
	}
	if strings.Contains(module, "import rego.v1") || strings.Contains(module, " if {") || strings.Contains(module, " if{") {
		return rego.PreparedEvalQuery{}, v1Err
	}
	return rego.PreparedEvalQuery{}, v0Err
}

func (d Document) regoVisible(in Input) bool {
	p, err := d.regoPolicy()
	if err != nil {
		return false
	}
	if p.visible == nil {
		decision := p.evaluate(in)
		return decision.Effect == Allow || decision.Effect == RequireApproval
	}
	ctx, cancel := context.WithTimeout(context.Background(), regoTimeout)
	defer cancel()
	rs, err := p.visible.Eval(ctx, rego.EvalInput(inputMap(in)))
	if err != nil || len(rs) != 1 || len(rs[0].Expressions) != 1 {
		return false
	}
	visible, _ := rs[0].Expressions[0].Value.(bool)
	return visible
}

func inputMap(in Input) map[string]any {
	return map[string]any{
		"agent_id":  in.AgentID,
		"tool_id":   in.ToolID,
		"name":      in.Name,
		"sql_class": in.SQLClass,
	}
}

// evaluateRego runs the compiled module with the call input.
//
//	{"effect": "allow"|"deny"|"require_approval", "rule_id": "...", "timeout_seconds": n}
//
// An undefined or malformed decision denies the call.
func (d Document) evaluateRego(in Input) Decision {
	p, err := d.regoPolicy()
	if err != nil {
		return Decision{Effect: Deny, Reason: "policy module failed to compile"}
	}
	return p.evaluate(in)
}

func (p *regoPolicy) evaluate(in Input) Decision {
	ctx, cancel := context.WithTimeout(context.Background(), regoTimeout)
	defer cancel()
	rs, err := p.decision.Eval(ctx, rego.EvalInput(inputMap(in)))
	if err != nil {
		return Decision{Effect: Deny, Reason: "policy evaluation failed"}
	}
	if len(rs) != 1 || len(rs[0].Expressions) != 1 {
		return Decision{Effect: Deny, Reason: "no rego decision"}
	}
	invalid := Decision{Effect: Deny, Reason: "malformed rego decision"}
	raw, ok := rs[0].Expressions[0].Value.(map[string]any)
	if !ok {
		return invalid
	}
	effect, _ := raw["effect"].(string)
	if effect != Allow && effect != Deny && effect != RequireApproval {
		return invalid
	}
	decision := Decision{Effect: effect, Reason: "rego decision"}
	if effect == RequireApproval {
		decision.Timeout = defaultTimeout
	}
	for key, val := range raw {
		switch key {
		case "effect":
		case "rule_id":
			ruleID, ok := val.(string)
			if !ok || !slug.OK(ruleID) {
				return invalid
			}
			decision.RuleID = ruleID
			decision.Reason = "matched rego rule " + ruleID
		case "timeout_seconds":
			seconds, ok := val.(json.Number)
			if !ok || effect != RequireApproval {
				return invalid
			}
			n, err := seconds.Int64()
			if err != nil || n < 1 || n > int64(maxTimeout/time.Second) {
				return invalid
			}
			decision.Timeout = time.Duration(n) * time.Second
		default:
			return invalid
		}
	}
	return decision
}
