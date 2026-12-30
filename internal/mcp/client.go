package mcp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rejisterjack/keywarden/internal/version"
)

const (
	protocolVersion = "2025-03-26"
	maxResponse     = 1 << 20
	maxSessions     = 1024
)

type sessionScope struct{}

// WithSessionScope partitions upstream sessions by task and tool registration.
func WithSessionScope(ctx context.Context, scope string) context.Context {
	parent, _ := ctx.Value(sessionScope{}).(string)
	return context.WithValue(ctx, sessionScope{}, parent+"\x00"+scope)
}

// Client speaks Streamable HTTP MCP to upstream servers.
type Client struct {
	HTTP     *http.Client
	nextID   atomic.Uint64
	mu       sync.Mutex
	sessions map[[32]byte]*session
}

type session struct {
	ready chan struct{}
	id    string
	err   error
}

var errExpired = errors.New("upstream MCP session expired")

func initializeParams() map[string]any {
	return map[string]any{
		"protocolVersion": protocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "keywarden", "version": version.Version},
	}
}

func checkVersion(raw json.RawMessage) error {
	var init struct {
		Version string `json:"protocolVersion"`
	}
	if json.Unmarshal(raw, &init) != nil || init.Version != protocolVersion {
		return errors.New("unsupported upstream MCP protocol version")
	}
	return nil
}

// List returns all upstream tool definitions, including subsequent pages.
func (c *Client) List(ctx context.Context, endpoint string, headers map[string]string) ([]Tool, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return listTools(func(params map[string]any) (json.RawMessage, error) {
		return c.call(ctx, endpoint, headers, "tools/list", params)
	})
}

func listTools(call func(map[string]any) (json.RawMessage, error)) ([]Tool, error) {
	tools := []Tool{}
	seen := map[string]bool{}
	params := map[string]any{}
	total := 0
	for len(seen) < 100 {
		raw, err := call(params)
		if err != nil {
			return nil, err
		}
		total += len(raw)
		var page struct {
			Tools []Tool `json:"tools"`
			Next  string `json:"nextCursor"`
		}
		if total > maxResponse || json.Unmarshal(raw, &page) != nil || page.Tools == nil {
			return nil, errors.New("invalid upstream tools/list result")
		}
		for _, tool := range page.Tools {
			if tool.Name == "" || len(tool.Name) > 128 {
				return nil, errors.New("invalid upstream tool name")
			}
		}
		tools = append(tools, page.Tools...)
		if page.Next == "" {
			return tools, nil
		}
		if seen[page.Next] {
			return nil, errors.New("repeated upstream tools/list cursor")
		}
		seen[page.Next] = true
		params["cursor"] = page.Next
	}
	return nil, errors.New("too many upstream tools/list pages")
}

// Call invokes one upstream tool and returns the raw result JSON.
func (c *Client) Call(ctx context.Context, endpoint string, headers map[string]string, name string, args json.RawMessage) (json.RawMessage, error) {
	if len(bytes.TrimSpace(args)) == 0 {
		args = []byte(`{}`)
	}
	return c.call(ctx, endpoint, headers, "tools/call", map[string]any{"name": name, "arguments": args})
}

func (c *Client) call(ctx context.Context, endpoint string, headers map[string]string, method string, params any) (json.RawMessage, error) {
	// Never store the sealed headers themselves in a long-lived cache.
	keyBytes, _ := json.Marshal([]any{ctx.Value(sessionScope{}), endpoint, headers})
	key := sha256.Sum256(keyBytes)
	s, err := c.session(ctx, key, endpoint, headers)
	if err != nil {
		return nil, err
	}
	raw, _, err := c.post(ctx, endpoint, headers, s.id, method, params, false)
	if errors.Is(err, errExpired) {
		// Never replay a tool call. Reinitialize on the next client request.
		c.mu.Lock()
		if c.sessions[key] == s {
			delete(c.sessions, key)
		}
		c.mu.Unlock()
	}
	return raw, err
}

func (c *Client) session(ctx context.Context, key [32]byte, endpoint string, headers map[string]string) (*session, error) {
	c.mu.Lock()
	if c.sessions == nil {
		c.sessions = make(map[[32]byte]*session)
	}
	if s := c.sessions[key]; s != nil {
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-s.ready:
			return s, s.err
		}
	}
	if len(c.sessions) >= maxSessions {
		for k := range c.sessions {
			delete(c.sessions, k)
			break
		}
	}
	s := &session{ready: make(chan struct{})}
	c.sessions[key] = s
	c.mu.Unlock()

	raw, id, err := c.post(ctx, endpoint, headers, "", "initialize", initializeParams(), false)
	if err == nil {
		err = checkVersion(raw)
	}
	if err == nil {
		_, _, err = c.post(ctx, endpoint, headers, id, "notifications/initialized", map[string]any{}, true)
	}
	s.id, s.err = id, err
	c.mu.Lock()
	if err != nil && c.sessions[key] == s {
		delete(c.sessions, key)
	}
	close(s.ready)
	c.mu.Unlock()
	return s, err
}

// HTTPClient returns an independent client configuration. Redirects may change
// the authorized path or destination, so only the original request is sent.
func HTTPClient(base *http.Client) *http.Client {
	var client http.Client
	if base != nil {
		client = *base
	}
	if client.Timeout == 0 {
		client.Timeout = 30 * time.Second
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &client
}

func (c *Client) post(ctx context.Context, endpoint string, headers map[string]string, session, method string, params any, note bool) (json.RawMessage, string, error) {
	payload := map[string]any{"jsonrpc": "2.0", "method": method, "params": params}
	var id uint64
	if !note {
		id = c.nextID.Add(1)
		payload["id"] = id
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, "", errors.New("invalid upstream request")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, "", errors.New("invalid upstream endpoint")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", protocolVersion)
	req.Header.Del("Mcp-Session-Id")
	if session != "" {
		req.Header.Set("Mcp-Session-Id", session)
	}
	resp, err := HTTPClient(c.HTTP).Do(req)
	if err != nil {
		return nil, "", errors.New("upstream unavailable")
	}
	defer resp.Body.Close()
	if session != "" && resp.StatusCode == http.StatusNotFound {
		return nil, "", errExpired
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("upstream status %d", resp.StatusCode)
	}
	if note {
		return nil, "", nil
	}
	reader := io.LimitReader(resp.Body, maxResponse+1)
	if strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
		raw, err := streamResult(reader, id)
		return raw, resp.Header.Get("Mcp-Session-Id"), err
	}
	msg, err := io.ReadAll(reader)
	if err != nil || len(msg) > maxResponse {
		return nil, "", errors.New("upstream read failed or response too large")
	}
	raw, err := decodeResult(msg, id)
	if err == nil && raw == nil {
		err = errors.New("missing upstream response")
	}
	return raw, resp.Header.Get("Mcp-Session-Id"), err
}

// decodeResult returns nil for notifications. Raw upstream error messages may
// contain sealed credentials. Only the numeric protocol code is safe to return.
func decodeResult(msg []byte, id uint64) (json.RawMessage, error) {
	var decoded struct {
		JSONRPC string          `json:"jsonrpc"`
		Method  string          `json:"method"`
		ID      json.RawMessage `json:"id"`
		Result  json.RawMessage `json:"result"`
		Error   *ErrorBody      `json:"error"`
	}
	if json.Unmarshal(msg, &decoded) != nil || decoded.JSONRPC != "2.0" {
		return nil, errors.New("invalid upstream response")
	}
	if len(decoded.ID) == 0 && decoded.Method != "" {
		return nil, nil
	}
	if string(decoded.ID) != strconv.FormatUint(id, 10) {
		return nil, errors.New("mismatched upstream response ID")
	}
	if decoded.Error != nil {
		return nil, fmt.Errorf("upstream RPC error %d", decoded.Error.Code)
	}
	if len(decoded.Result) == 0 || decoded.Result[0] != '{' {
		return nil, errors.New("invalid upstream result")
	}
	return decoded.Result, nil
}

// Read complete SSE events as they arrive. The server may leave the stream open
// after the response, and may send notifications before it.
func streamResult(r io.Reader, id uint64) (json.RawMessage, error) {
	scan := bufio.NewScanner(r)
	scan.Buffer(nil, maxResponse)
	var event []byte
	for scan.Scan() {
		line := scan.Bytes()
		if data, ok := bytes.CutPrefix(line, []byte("data:")); ok {
			event = append(event, bytes.TrimPrefix(data, []byte(" "))...)
			event = append(event, '\n')
		}
		if len(line) != 0 || len(event) == 0 {
			continue
		}
		raw, err := decodeResult(event, id)
		if err != nil || raw != nil {
			return raw, err
		}
		event = event[:0]
	}
	return nil, errors.New("upstream event stream ended without a result")
}
