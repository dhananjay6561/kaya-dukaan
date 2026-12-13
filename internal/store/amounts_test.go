package store

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/db"
	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
	"github.com/dhananjay6561/kaya-dukaan/internal/limits"
)

func TestNoAmountOrCountOutsideTheCapsIsWritten(t *testing.T) {
	ctx := context.Background()
	st := New(dbtest.New(t))
	shop, _ := newShop(t, st, "919800000111")
	cust := mustCustomer(t, st, shop.ID)
	for _, amount := range []int64{0, -500, limits.Amount + 1, math.MaxInt64, math.MinInt64} {
		if _, err := st.AddEntry(ctx, shop.ID, cust, "credit", amount, "", "", nil, "test", nil); !errors.Is(err, ErrOutOfRange) {
			t.Errorf("an entry of %d: %v, want ErrOutOfRange", amount, err)
		}
		if amount < 1 {
			if _, err := st.CreateReminder(ctx, shop.ID, cust, amount, "yaad", ReminderApproved); !errors.Is(err, ErrOutOfRange) {
				t.Errorf("a reminder of %d: %v, want ErrOutOfRange", amount, err)
			}
		}
	}
	if _, err := st.AddEntry(ctx, shop.ID, cust, "credit", limits.Amount, "", "", nil, "test", nil); err != nil {
		t.Fatalf("an entry at the cap: %v", err)
	}
	if _, err := st.shop(shop.ID).exec(ctx, `INSERT INTO entries (shop_id, customer_id, kind, amount) VALUES ($1, $2, 'credit', $3)`, shop.ID, cust, limits.Amount+1); !checkFailed(err) {
		t.Fatalf("the database took an entry above the cap: %v", err)
	}

	var dist, prod int64
	if err := st.shop(shop.ID).row(ctx, `INSERT INTO distributors (shop_id, name) VALUES ($1, 'Gupta Traders') RETURNING id`, shop.ID).Scan(&dist); err != nil {
		t.Fatal(err)
	}
	if err := st.shop(shop.ID).row(ctx, `INSERT INTO products (shop_id, name, unit, stock) VALUES ($1, 'Aata', 'bori', $2) RETURNING id`, shop.ID, limits.Stock-5).Scan(&prod); err != nil {
		t.Fatal(err)
	}
	for _, qty := range []int{0, -1, limits.Qty + 1, math.MaxInt32 + 1} {
		if _, err := st.CreateOrder(ctx, shop.ID, dist, &prod, qty, "bori", "aata"); !errors.Is(err, ErrOutOfRange) {
			t.Errorf("an order of %d: %v, want ErrOutOfRange", qty, err)
		}
		if qty != -1 {
			if _, _, err := st.MoveStock(ctx, shop.ID, prod, qty, ""); !errors.Is(err, ErrOutOfRange) {
				t.Errorf("a stock move of %d: %v, want ErrOutOfRange", qty, err)
			}
		}
	}
	if _, now, err := st.MoveStock(ctx, shop.ID, prod, limits.Qty, ""); err != nil || now != limits.Stock {
		t.Fatalf("stock moved past its cap: %d (err %v), want %d", now, err, limits.Stock)
	}
	if _, now, err := st.MoveStock(ctx, shop.ID, prod, -limits.Qty, ""); err != nil || now != limits.Stock-limits.Qty {
		t.Fatalf("a sale at the cap left %d (err %v)", now, err)
	}
}

// An entry saved by an older version above the cap used to make every load of its shop fail
// with "bigint out of range". Sums must survive it, and the next start must undo it.
func TestHugeOldEntriesCannotStopAShopLoading(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	st := New(pool)
	shop, _ := newShop(t, st, "919800000112")
	ramesh := mustCustomer(t, st, shop.ID)
	suresh, err := st.CreateCustomer(ctx, shop.ID, "Suresh", []string{"suresh"})
	if err != nil {
		t.Fatal(err)
	}
	kept, err := st.AddEntry(ctx, shop.ID, suresh, "credit", limits.Amount, "", "", nil, "test", nil)
	if err != nil {
		t.Fatal(err)
	}
	var huge []int64
	if _, err := pool.Exec(ctx, `ALTER TABLE entries DROP CONSTRAINT entries_amount_cap`); err != nil {
		t.Fatal(err)
	}
	for _, c := range []int64{ramesh, ramesh, suresh} {
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO entries (shop_id, customer_id, kind, amount) VALUES ($1, $2, 'credit', 5000000000000000000) RETURNING id`, shop.ID, c).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if err := st.RecordAction(ctx, shop.ID, "entry", "huge", "entries", id, nil); err != nil {
			t.Fatal(err)
		}
		huge = append(huge, id)
	}

	loads := func(when string) []Customer {
		t.Helper()
		list, err := st.Customers(ctx, shop.ID)
		if err != nil {
			t.Fatalf("%s: the khata did not load: %v", when, err)
		}
		if _, err := st.Summary(ctx, shop.ID, time.Now().Add(-time.Hour)); err != nil {
			t.Fatalf("%s: the summary failed: %v", when, err)
		}
		return list
	}
	for _, c := range loads("before the next start") {
		if c.Balance != limits.Total {
			t.Errorf("%s owes %d, want the sum held at %d", c.Name, c.Balance, limits.Total)
		}
	}
	if d, err := st.Summary(ctx, shop.ID, time.Now().Add(-time.Hour)); err != nil || d.Outstanding != limits.Total || d.CreditGiven != limits.Total {
		t.Fatalf("summary of two customers at the bound: %+v (err %v), want totals held at %d", d, err, limits.Total)
	}

	for range 2 {
		if err := db.Migrate(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range loads("after the next start") {
		want := int64(0)
		if c.ID == suresh {
			want = limits.Amount
		}
		if c.Balance != want {
			t.Errorf("%s owes %d after the start, want %d", c.Name, c.Balance, want)
		}
	}
	var undone, actions int
	var valid bool
	if err := pool.QueryRow(ctx, `
SELECT (SELECT count(*) FROM entries WHERE id = ANY($1) AND undone_at IS NOT NULL),
       (SELECT count(*) FROM actions WHERE ref_id = ANY($1) AND undone_at IS NOT NULL),
       (SELECT convalidated FROM pg_constraint WHERE conname = 'entries_amount_cap')`, huge).Scan(&undone, &actions, &valid); err != nil {
		t.Fatal(err)
	}
	if undone != 3 || actions != 3 || !valid {
		t.Fatalf("after two starts: %d of 3 huge entries undone, %d of 3 actions, cap validated %v", undone, actions, valid)
	}
	var keptUndone bool
	if err := pool.QueryRow(ctx, `SELECT undone_at IS NOT NULL FROM entries WHERE id = $1`, kept).Scan(&keptUndone); err != nil || keptUndone {
		t.Fatalf("an entry at the cap was undone (err %v)", err)
	}
}
