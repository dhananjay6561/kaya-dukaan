package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
)

func TestJoinKeepsAStartedShopsHeldEntriesUntilAskedToDrop(t *testing.T) {
	st := New(dbtest.New(t))
	ctx := context.Background()
	shop, owner := newShop(t, st, "919800000001")
	started, _ := newShop(t, st, "919800000099")
	if err := st.SetPending(ctx, started.ID, PendingOnboard, map[string]any{"held": []map[string]any{{"said": "Ramesh ne 200 udhaar liya"}}}, nil); err != nil {
		t.Fatal(err)
	}
	code, err := st.NewJoinCode(ctx, shop.ID, &owner.ID, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.Join(ctx, "919800000099", code); !errors.Is(err, ErrHeldEntries) {
		t.Fatalf("joining over held entries: %v", err)
	}
	if sh, err := st.Shop(ctx, started.ID); err != nil || sh == nil {
		t.Fatalf("the started shop with held entries was deleted: %v", err)
	}
	_, m, err := st.JoinDroppingHeld(ctx, "919800000099", code)
	if err != nil || m.ShopID != shop.ID {
		t.Fatalf("joining after agreeing to drop them: %+v (err %v)", m, err)
	}
	if sh, err := st.Shop(ctx, started.ID); err != nil || sh != nil {
		t.Fatalf("the started shop is still there: %+v (err %v)", sh, err)
	}
}
