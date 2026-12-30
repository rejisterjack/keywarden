package requestid

import (
	"context"
	"testing"
)

func TestRequestIsolation(t *testing.T) {
	root := context.Background()
	a := With(root, "a")
	b := With(a, "b")
	if From(root) != "" || From(a) != "a" || From(b) != "b" {
		t.Fatal("request context leaked")
	}
}
