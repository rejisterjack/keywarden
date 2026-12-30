package redact

import (
	"encoding/json"
	"regexp"
	"strings"
)

var sensitiveKeyPattern = regexp.MustCompile(`(?i)(authorization|password|passwd|secret|token|api[_-]?key|dsn|credential|private[_-]?key|nonce|ciphertext|session|access[_-]?key|cookie|external[_-]?id|signature)`)

var (
	userinfo   = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)([^/\s:@]+):([^@\s]+)@`)
	bearer     = regexp.MustCompile(`(?i)\b(bearer|basic)\s+[^\s,;"']+`)
	assignment = regexp.MustCompile(`(?i)(\b(?:password|passwd|secret|(?:access[_-]?|refresh[_-]?)?token|api[_-]?key|signature)\s*[:=]\s*)(?:"[^"]*"|'[^']*'|[^\s&;,]+)`)
	taskTok    = regexp.MustCompile(`\b(kw[at]_)[A-Za-z0-9_-]+`)
	skKey      = regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{8,}`)
)

// SensitiveKey reports whether a map or log key should be removed entirely.
func SensitiveKey(key string) bool {
	return sensitiveKeyPattern.MatchString(key)
}

// String masks secret-shaped substrings. It is safe to call more than once.
func String(s string) string {
	s = userinfo.ReplaceAllString(s, "${1}${2}:[redacted]@")
	s = bearer.ReplaceAllString(s, "${1} [redacted]")
	s = assignment.ReplaceAllString(s, "${1}[redacted]")
	s = taskTok.ReplaceAllString(s, "${1}[redacted]")
	s = skKey.ReplaceAllString(s, "sk-[redacted]")
	return s
}

// Value returns a deep copy with secret-shaped keys and strings removed.
func Value(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			if SensitiveKey(k) {
				out[k] = "[redacted]"
				continue
			}
			out[k] = Value(val)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, val := range t {
			out[i] = Value(val)
		}
		return out
	case string:
		// HTTP tool bodies carry JSON as a string. Apply the same key masks
		// to nested objects without rounding large numeric identifiers.
		raw := strings.TrimSpace(t)
		if (strings.HasPrefix(raw, "{") || strings.HasPrefix(raw, "[")) && json.Valid([]byte(raw)) {
			dec := json.NewDecoder(strings.NewReader(raw))
			dec.UseNumber()
			var embedded any
			if dec.Decode(&embedded) == nil {
				if masked, err := json.Marshal(Value(embedded)); err == nil {
					return string(masked)
				}
			}
		}
		return String(t)
	default:
		return v
	}
}
