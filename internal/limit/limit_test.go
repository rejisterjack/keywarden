package limit

import (
	"strconv"
	"testing"
	"time"
)

func TestBurstThenDeny(t *testing.T) {
	l := New(0.01, 2)
	if !l.Allow("a") {
		t.Fatal("first call should be allowed")
	}
	if !l.Allow("a") {
		t.Fatal("second call should be allowed")
	}
	if l.Allow("a") {
		t.Fatal("third call should be limited")
	}
	if !l.Allow("b") {
		t.Fatal("keys are independent")
	}
}

func TestFullLimiterPreservesExistingBudgets(t *testing.T) {
	l := New(0.01, 1)
	for i := range 10000 {
		if !l.Allow(strconv.Itoa(i)) {
			t.Fatal(i)
		}
	}
	if l.Allow("new") || l.Allow("0") {
		t.Fatal("full map replenished a quota")
	}
	l.buckets["1"].at = time.Now().Add(-time.Hour)
	l.nextSweep = time.Time{}
	if !l.Allow("new") || l.Allow("0") || len(l.buckets) != 10000 {
		t.Fatal("expected only the idle bucket to be reclaimed")
	}
}
