package token

import (
	"bytes"
	"strings"
	"testing"
)

func TestTaskTokenRoundTrip(t *testing.T) {
	raw, stored, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	got, err := Hash(raw)
	if err != nil || !bytes.Equal(got, stored) {
		t.Fatal("issued token did not round trip")
	}
	for _, invalid := range []string{"", raw[1:], "bad_" + raw[4:], "kwt_" + strings.Repeat("!", 43), "kwt_" + strings.Repeat("a", 42) + "B"} {
		if hash, err := Hash(invalid); err != ErrUnauthorized || hash != nil {
			t.Error("expected malformed token rejection")
		}
	}
}
