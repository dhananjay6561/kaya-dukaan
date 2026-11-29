package agent

import (
	"testing"
	"time"
)

func TestRateLimitPerShop(t *testing.T) {
	a := &Agent{RateLimit: 3, RateWindow: time.Minute}
	now := time.Unix(1_700_000_000, 0)
	for i := 0; i < 3; i++ {
		if !a.allow(1, now) {
			t.Fatalf("message %d blocked under the limit", i+1)
		}
	}
	if a.allow(1, now) {
		t.Fatal("4th message in a minute was allowed")
	}
	if !a.allow(2, now) {
		t.Fatal("one shop's flood blocked another shop")
	}
	if !a.allow(1, now.Add(61*time.Second)) {
		t.Fatal("the limit did not reset after the window")
	}
}

func TestRateLimitDefaults(t *testing.T) {
	a := &Agent{}
	now := time.Now()
	for i := 0; i < 20; i++ {
		if !a.allow(9, now) {
			t.Fatalf("default limit blocked message %d", i+1)
		}
	}
	if a.allow(9, now) {
		t.Fatal("default limit of 20 a minute not enforced")
	}
}
