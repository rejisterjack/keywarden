package slug

import (
	"strings"
	"testing"
)

func TestIdentifierBoundaries(t *testing.T) {
	for id, ok := range map[string]bool{"a": true, "tool_a-1": true, strings.Repeat("a", 63): true, strings.Repeat("a", 64): false, "": false, "a__b": false, "a___": false, "1b": false, "A": false, "a/b": false} {
		if OK(id) != ok {
			t.Errorf("unexpected validity of %q", id)
		}
	}
}
