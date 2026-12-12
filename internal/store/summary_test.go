package store

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
)

func TestADaysSummaryIsClaimedOnce(t *testing.T) {
	ctx := context.Background()
	st := New(dbtest.New(t))
	shop, _ := newShop(t, st, "919800000111")
	if err := st.FinishOnboarding(ctx, shop.ID, "Naya Kirana", "", "hi"); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	due, err := st.SummaryDue(ctx, "2026-12-13", later)
	if err != nil || len(due) != 1 || due[0].ID != shop.ID {
		t.Fatalf("due %+v (%v), want the shop", due, err)
	}
	if due, _ := st.SummaryDue(ctx, "2026-12-13", time.Now().Add(-time.Hour)); len(due) != 0 {
		t.Fatal("a shop made after the summary time was due the same day")
	}

	var won atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Go(func() {
			if ok, err := st.ClaimSummary(ctx, shop.ID, "2026-12-13"); err != nil {
				t.Error(err)
			} else if ok {
				won.Add(1)
			}
		})
	}
	wg.Wait()
	if won.Load() != 1 {
		t.Fatalf("%d of 8 instances claimed the day's summary, want 1", won.Load())
	}
	if due, _ := st.SummaryDue(ctx, "2026-12-13", later); len(due) != 0 {
		t.Fatal("a sent summary was due again the same day")
	}
	if due, _ := st.SummaryDue(ctx, "2026-12-14", later); len(due) != 1 {
		t.Fatal("yesterday's summary kept today's from being due")
	}

	if err := st.ReleaseSummary(ctx, shop.ID, "2026-12-13"); err != nil {
		t.Fatal(err)
	}
	if ok, err := st.ClaimSummary(ctx, shop.ID, "2026-12-13"); err != nil || !ok {
		t.Fatalf("a released summary could not be claimed again: %v %v", ok, err)
	}
}
