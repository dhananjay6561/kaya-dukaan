package agent

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestShopLocksAreFreedOnceNobodyHoldsThem(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	for id := int64(900000); id < 900200; id++ {
		if _, err := r.a.Handle(ctx, id, Input{Text: "Ramesh ka hisaab", STTConfidence: -1, Source: "test"}); err == nil {
			t.Fatalf("shop %d does not exist but was answered", id)
		}
	}
	r.say("Ramesh ka hisaab")
	if n := len(r.a.locks); n != 0 {
		t.Fatalf("%d shop locks kept after every message was answered", n)
	}

	// A lock still serialises a shop's messages while it is held, and is freed after the last one.
	_, unlock, err := r.a.lockShop(ctx, r.shop)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	got := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		if _, done, err := r.a.lockShop(ctx, r.shop); err == nil {
			done()
		}
		close(got)
	}()
	select {
	case <-got:
		t.Fatal("a second message ran while the shop was locked")
	case <-time.After(50 * time.Millisecond):
	}
	unlock()
	wg.Wait()
	if n := len(r.a.locks); n != 0 {
		t.Fatalf("%d shop locks kept after the last holder left", n)
	}
}
