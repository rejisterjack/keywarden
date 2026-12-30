package fail

import (
	"errors"
	"fmt"
	"testing"
)

func TestStatus(t *testing.T) {
	e := Newf(409, "already %s", "decided")
	if e.Error() != "already decided" || !IsStatus(fmt.Errorf("wrapped: %w", e), 409) {
		t.Fatal("lost public error")
	}
	var empty *Error
	if empty.Error() != "" {
		t.Fatal("unexpected message")
	}
	for _, err := range []error{nil, empty, New(401, "denied"), errors.New("internal")} {
		if IsStatus(err, 409) {
			t.Errorf("false match for %v", err)
		}
	}
}
