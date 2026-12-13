package store

import (
	"context"
	"errors"
	"testing"

	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
)

func TestAtomicKeepsAllOrNothing(t *testing.T) {
	st := New(dbtest.New(t))
	ctx := context.Background()
	a, _ := newShop(t, st, "919800000001")
	b, _ := newShop(t, st, "919800000002")
	cust := mustCustomer(t, st, a.ID)
	boom := errors.New("boom")
	err := st.Atomic(ctx, a.ID, func(ctx context.Context) error {
		id, err := st.AddEntry(ctx, a.ID, cust, "credit", 100, "", "", nil, "test", nil)
		if err != nil {
			return err
		}
		if err := st.RecordAction(ctx, a.ID, "entry", "100", "entries", id, nil); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("got %v", err)
	}
	if got, err := st.Entries(ctx, a.ID, 5); err != nil || len(got) != 0 {
		t.Fatalf("a failed Atomic kept %+v (err %v)", got, err)
	}
	if got, err := st.Actions(ctx, a.ID, 5); err != nil || len(got) != 0 {
		t.Fatalf("a failed Atomic kept %+v (err %v)", got, err)
	}
	err = st.Atomic(ctx, a.ID, func(ctx context.Context) error {
		_, err := st.Customers(ctx, b.ID)
		return err
	})
	if err == nil {
		t.Fatal("another shop was read inside one shop's transaction")
	}
	if err := st.Atomic(ctx, a.ID, func(ctx context.Context) error {
		_, err := st.AddEntry(ctx, a.ID, cust, "credit", 100, "", "", nil, "test", nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got, err := st.Entries(ctx, a.ID, 5); err != nil || len(got) != 1 {
		t.Fatalf("a finished Atomic kept %+v (err %v)", got, err)
	}
}
