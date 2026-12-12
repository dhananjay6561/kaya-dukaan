package agent

import (
	"fmt"
	"testing"
	"time"
)

func TestWrongCodeTriesAreCapped(t *testing.T) {
	a := &Agent{}
	now := time.Now()
	for i := range triedNumbers {
		a.codeTried(fmt.Sprintf("91%010d", i), 0, now)
	}
	if a.codeTriesLeft("919999999999", 0, now) {
		t.Fatal("a new number got a try while the tracker was full")
	}
	if len(a.tries) != triedNumbers {
		t.Fatalf("tracking %d numbers, want at most %d", len(a.tries), triedNumbers)
	}
	if !a.codeTriesLeft("910000000001", 0, now) {
		t.Fatal("a tracked number with one wrong try was refused")
	}
	later := now.Add(codeTriesIn)
	if !a.codeTriesLeft("919999999999", 0, later) || len(a.tries) != 0 {
		t.Fatalf("after an hour a new number is refused or %d old numbers are kept", len(a.tries))
	}

	for i := range shopCodeTries {
		a.codeTried(fmt.Sprintf("92%010d", i), 7, later)
	}
	if a.codeTriesLeft("930000000001", 7, later) {
		t.Fatal("a shop past its wrong tries got another one from a fresh number")
	}
	if !a.codeTriesLeft("930000000001", 8, later) {
		t.Fatal("another shop was held back by shop 7's tries")
	}
	if !a.codeTriesLeft("930000000001", 7, later.Add(codeTriesIn)) {
		t.Fatal("shop 7 was still held back after an hour")
	}
}
