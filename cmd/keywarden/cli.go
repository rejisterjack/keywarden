package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rejisterjack/keywarden/internal/slug"
)

func task(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: keywarden task create|revoke")
	}
	switch args[0] {
	case "create":
		return taskCreate(args[1:])
	case "revoke":
		if len(args) != 2 || uuid.Validate(args[1]) != nil {
			return fmt.Errorf("usage: keywarden task revoke <task-id>")
		}
		return api(http.MethodPost, "/v1/tasks/"+args[1]+"/revoke", nil, nil)
	default:
		return fmt.Errorf("unknown task command %q", args[0])
	}
}

func taskCreate(args []string) error {
	agent := ""
	ttl := ""
	var tools []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--agent":
			i++
			if i >= len(args) {
				return fmt.Errorf("--agent requires a value")
			}
			agent = args[i]
		case "--ttl":
			i++
			if i >= len(args) {
				return fmt.Errorf("--ttl requires a value")
			}
			ttl = args[i]
			if ttl == "" {
				return fmt.Errorf("--ttl requires a duration")
			}
		case "--tool":
			i++
			if i >= len(args) {
				return fmt.Errorf("--tool requires a value")
			}
			if !slug.OK(args[i]) {
				return fmt.Errorf("--tool requires a valid tool id")
			}
			tools = append(tools, args[i])
		default:
			return fmt.Errorf("unknown argument %q", args[i])
		}
	}
	if !slug.OK(agent) {
		return fmt.Errorf("--agent requires a valid agent id")
	}
	body := map[string]any{"agent_id": agent}
	if ttl != "" {
		d, err := time.ParseDuration(ttl)
		if err != nil {
			return fmt.Errorf("--ttl: %w", err)
		}
		if d < time.Second || d > 24*time.Hour || d%time.Second != 0 {
			return fmt.Errorf("--ttl must be whole seconds from 1s to 24h")
		}
		body["ttl_seconds"] = int(d / time.Second)
	}
	if len(tools) > 0 {
		body["tool_ids"] = tools
	}
	var out map[string]any
	if err := api(http.MethodPost, "/v1/tasks", body, &out); err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

func orgCmd(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: keywarden org create|token")
	}
	switch args[0] {
	case "create":
		return orgCreate(args[1:])
	case "token":
		return orgToken(args[1:])
	default:
		return fmt.Errorf("unknown org command %q", args[0])
	}
}

func orgCreate(args []string) error {
	slugID, name, label := "", "", ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--slug":
			i++
			if i >= len(args) {
				return fmt.Errorf("--slug requires a value")
			}
			slugID = args[i]
		case "--name":
			i++
			if i >= len(args) {
				return fmt.Errorf("--name requires a value")
			}
			name = args[i]
		case "--label":
			i++
			if i >= len(args) {
				return fmt.Errorf("--label requires a value")
			}
			label = args[i]
		default:
			return fmt.Errorf("unknown argument %q", args[i])
		}
	}
	if slugID == "" || name == "" {
		return fmt.Errorf("--slug and --name are required")
	}
	body := map[string]any{"slug": slugID, "name": name}
	if label != "" {
		body["label"] = label
	}
	var out map[string]any
	if err := api(http.MethodPost, "/v1/orgs", body, &out); err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

func orgToken(args []string) error {
	orgID, label := "", ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--org":
			i++
			if i >= len(args) {
				return fmt.Errorf("--org requires a value")
			}
			orgID = args[i]
		case "--label":
			i++
			if i >= len(args) {
				return fmt.Errorf("--label requires a value")
			}
			label = args[i]
		default:
			return fmt.Errorf("unknown argument %q", args[i])
		}
	}
	if uuid.Validate(orgID) != nil {
		return fmt.Errorf("--org requires a valid organization id")
	}
	body := map[string]any{}
	if label != "" {
		body["label"] = label
	}
	var out map[string]any
	if err := api(http.MethodPost, "/v1/orgs/"+orgID+"/tokens", body, &out); err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

func policyCmd(args []string) error {
	if len(args) != 2 || args[0] != "apply" {
		return fmt.Errorf("usage: keywarden policy apply <file>")
	}
	var raw []byte
	var err error
	if args[1] == "-" {
		raw, err = io.ReadAll(io.LimitReader(os.Stdin, 1<<20+1))
		if len(raw) > 1<<20 {
			return fmt.Errorf("policy exceeds 1 MiB")
		}
	} else {
		raw, err = os.ReadFile(args[1])
	}
	if err != nil {
		return err
	}
	var out map[string]any
	if err := apiRaw(http.MethodPost, "/v1/policies", raw, &out); err != nil {
		return err
	}
	fmt.Printf("applied policy version %v\n", out["version"])
	return nil
}

func auditCmd(args []string) error {
	if len(args) != 1 || args[0] != "verify" {
		return fmt.Errorf("usage: keywarden audit verify")
	}
	var out struct {
		OK     bool   `json:"ok"`
		Events int    `json:"events"`
		Reason string `json:"reason"`
	}
	if err := api(http.MethodGet, "/v1/audit/verify", nil, &out); err != nil {
		return err
	}
	if !out.OK {
		return fmt.Errorf("audit chain broken after %d events: %s", out.Events, out.Reason)
	}
	fmt.Printf("audit chain ok (%d events)\n", out.Events)
	return nil
}

func api(method, path string, body any, dst any) error {
	var raw []byte
	var err error
	if body != nil {
		raw, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	return apiRaw(method, path, raw, dst)
}

func apiRaw(method, path string, raw []byte, dst any) error {
	base := strings.TrimRight(os.Getenv("KEYWARDEN_URL"), "/")
	if base == "" {
		base = "http://127.0.0.1:8080"
	}
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("KEYWARDEN_URL must be an HTTP(S) base URL without credentials, query or fragment")
	}
	token := strings.TrimSpace(os.Getenv("KEYWARDEN_ADMIN_TOKEN"))
	if token == "" {
		return fmt.Errorf("KEYWARDEN_ADMIN_TOKEN is required")
	}
	var r io.Reader
	if raw != nil {
		r = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, base+path, r)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if raw != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: noRedirect}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	resp, err := io.ReadAll(io.LimitReader(res.Body, 1<<20+1))
	if err != nil {
		return err
	}
	if res.StatusCode >= 300 {
		var problem struct{ Error string }
		if json.Unmarshal(resp, &problem) == nil && problem.Error != "" && res.StatusCode < 500 {
			return fmt.Errorf("%s %s: HTTP %d: %s", method, path, res.StatusCode, problem.Error)
		}
		return fmt.Errorf("%s %s: HTTP %d", method, path, res.StatusCode)
	}
	if len(resp) > 1<<20 {
		return fmt.Errorf("admin response too large")
	}
	if dst == nil {
		return nil
	}
	return json.Unmarshal(resp, dst)
}

func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
