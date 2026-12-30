package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"time"
)

// Stdio runs one MCP server per operation. The only inherited variable is PATH.
type Stdio struct{}

type requestFunc func(method string, params map[string]any) (json.RawMessage, error)

// List follows cursors in the same process that initialized the session.
func (Stdio) List(ctx context.Context, command string, args []string, env map[string]string) ([]Tool, error) {
	var tools []Tool
	err := run(ctx, command, args, env, func(call requestFunc) error {
		var err error
		tools, err = listTools(func(params map[string]any) (json.RawMessage, error) { return call("tools/list", params) })
		return err
	})
	return tools, err
}

// Call starts the command, calls one tool, and stops it.
func (Stdio) Call(ctx context.Context, command string, args []string, env map[string]string, name string, arguments json.RawMessage) (json.RawMessage, error) {
	if len(bytes.TrimSpace(arguments)) == 0 {
		arguments = []byte(`{}`)
	}
	var raw json.RawMessage
	err := run(ctx, command, args, env, func(call requestFunc) error {
		var err error
		raw, err = call("tools/call", map[string]any{"name": name, "arguments": arguments})
		return err
	})
	return raw, err
}

func run(ctx context.Context, command string, args []string, env map[string]string, invoke func(requestFunc) error) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, command, args...)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	// Leave stderr disconnected. The child receives the null device.
	if err := cmd.Start(); err != nil {
		return errors.New("stdio command failed to start")
	}
	stop := context.AfterFunc(ctx, func() { _ = stdout.Close() })
	defer func() {
		stop()
		_ = stdin.Close()
		// Allow EOF-driven cleanup, then reap the child and all its pipes.
		timer := time.AfterFunc(250*time.Millisecond, func() { _ = cmd.Process.Kill() })
		_ = cmd.Wait()
		timer.Stop()
	}()
	scan := bufio.NewScanner(io.LimitReader(stdout, maxResponse*2))
	scan.Buffer(nil, maxResponse)
	var id uint64
	call := func(method string, params map[string]any) (json.RawMessage, error) {
		id++
		if err := writeMsg(stdin, method, params, id); err != nil {
			return nil, err
		}
		for scan.Scan() {
			line := bytes.TrimSpace(scan.Bytes())
			if len(line) == 0 {
				continue
			}
			raw, err := decodeResult(line, id)
			if err != nil || raw != nil {
				return raw, err
			}
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("stdio closed or response too large")
	}
	init, err := call("initialize", initializeParams())
	if err != nil {
		return err
	}
	if err := checkVersion(init); err != nil {
		return err
	}
	if err := writeMsg(stdin, "notifications/initialized", map[string]any{}, 0); err != nil {
		return err
	}
	return invoke(call)
}

func writeMsg(w io.Writer, method string, params any, id uint64) error {
	payload := map[string]any{"jsonrpc": "2.0", "method": method, "params": params}
	if id > 0 {
		payload["id"] = id
	}
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		return errors.New("stdio request failed")
	}
	return nil
}
