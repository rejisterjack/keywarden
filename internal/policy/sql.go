package policy

import (
	"regexp"
	"strings"
)

// Classify labels one SQL statement.
// destructive: DDL, admin commands, and multi-statement batches.
// mutating: INSERT, UPDATE, DELETE, MERGE.
// read: SELECT, WITH, SHOW, EXPLAIN, VALUES, TABLE.
// Anything unrecognized is destructive so an allow-read rule does not catch it.
func Classify(sql string) string {
	masked := maskLiterals(sql)
	if strings.TrimSpace(masked) == "" {
		return "destructive"
	}
	if statementCount(masked) != 1 {
		return "destructive"
	}
	upper := strings.ToUpper(masked)
	if containsWord(upper, destructiveWords) {
		return "destructive"
	}
	if selectInto.MatchString(upper) && !hasWord(upper, "INSERT") {
		return "destructive"
	}
	switch firstWord(upper) {
	case "SET", "RESET", "DO":
		// These are destructive as statements. SET also appears inside UPDATE,
		// and DO appears inside ON CONFLICT, so they are not matched anywhere.
		return "destructive"
	}
	if containsWord(upper, mutatingWords) {
		return "mutating"
	}
	first := firstWord(upper)
	switch first {
	case "SELECT", "WITH", "SHOW", "EXPLAIN", "VALUES", "TABLE":
		return "read"
	default:
		return "destructive"
	}
}

var destructiveWords = []string{
	"DROP", "TRUNCATE", "ALTER", "GRANT", "REVOKE", "CREATE", "COMMENT",
	"VACUUM", "COPY", "CALL", "EXECUTE", "PREPARE", "DEALLOCATE",
	"DISCARD", "LOCK", "REASSIGN", "IMPORT", "LISTEN",
	"UNLISTEN", "NOTIFY", "CHECKPOINT", "CLUSTER", "REINDEX", "REFRESH",
}

var mutatingWords = []string{"INSERT", "UPDATE", "DELETE", "MERGE"}

var selectInto = regexp.MustCompile(`\bSELECT\b[\s\S]*\bINTO\b`)

func containsWord(sql string, words []string) bool {
	for _, w := range words {
		if hasWord(sql, w) {
			return true
		}
	}
	return false
}

func hasWord(sql, w string) bool {
	rest := sql
	for {
		i := strings.Index(rest, w)
		if i < 0 {
			return false
		}
		before := i == 0 || !isWordByte(rest[i-1])
		end := i + len(w)
		after := end == len(rest) || !isWordByte(rest[end])
		if before && after {
			return true
		}
		rest = rest[i+1:]
	}
}

func isWordByte(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '_'
}

func firstWord(sql string) string {
	sql = strings.TrimSpace(sql)
	i := 0
	for i < len(sql) && isWordByte(sql[i]) {
		i++
	}
	return sql[:i]
}

// Statements counts SQL statements after comments and literals are masked.
// A trailing semicolon does not count as a second statement.
func Statements(sql string) int {
	return statementCount(maskLiterals(sql))
}

func statementCount(masked string) int {
	n := 0
	for _, part := range strings.Split(masked, ";") {
		if strings.TrimSpace(part) != "" {
			n++
		}
	}
	return n
}

// Only the unquoted tokens matter. Return no executable text for an
// unterminated comment or literal so even an approved call fails before dial.
func maskLiterals(sql string) string {
	var b strings.Builder
	b.Grow(len(sql))
	for i := 0; i < len(sql); {
		switch {
		case strings.HasPrefix(sql[i:], "--"):
			b.WriteByte(' ')
			n := strings.IndexAny(sql[i:], "\r\n")
			if n < 0 {
				return b.String()
			}
			i += n
		case strings.HasPrefix(sql[i:], "/*"):
			b.WriteByte(' ')
			i += 2
			depth := 1
			for depth > 0 && i < len(sql) {
				switch {
				case strings.HasPrefix(sql[i:], "/*"):
					depth++
					i += 2
				case strings.HasPrefix(sql[i:], "*/"):
					depth--
					i += 2
				default:
					i++
				}
			}
			if depth != 0 {
				return ""
			}
		case sql[i] == '\'' || sql[i] == '"':
			quote := sql[i]
			escape := quote == '\'' && i > 0 && (sql[i-1] == 'E' || sql[i-1] == 'e') && (i == 1 || !isWordByte(sql[i-2]))
			i++
			for {
				if i >= len(sql) {
					return ""
				}
				if escape && sql[i] == '\\' {
					i += 2
					continue
				}
				if sql[i] == quote {
					i++
					if i >= len(sql) || sql[i] != quote {
						break
					}
				}
				i++
			}
			b.WriteByte(' ')
		case sql[i] == '$' && (i == 0 || !isWordByte(sql[i-1])):
			tag, ok := dollarTag(sql[i:])
			if !ok {
				b.WriteByte(sql[i])
				i++
				continue
			}
			closer := "$" + tag + "$"
			i += len(closer)
			n := strings.Index(sql[i:], closer)
			if n < 0 {
				return ""
			}
			i += n + len(closer)
			b.WriteByte(' ')
		default:
			b.WriteByte(sql[i])
			i++
		}
	}
	return b.String()
}

func dollarTag(s string) (string, bool) {
	if len(s) < 2 || s[0] != '$' || (s[1] >= '0' && s[1] <= '9') {
		return "", false
	}
	j := 1
	for j < len(s) && isWordByte(s[j]) {
		j++
	}
	if j < len(s) && s[j] == '$' {
		return s[1:j], true
	}
	return "", false
}
