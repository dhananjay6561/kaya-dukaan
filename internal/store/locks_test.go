package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
)

func TestAHeldLeaseIsRenewedAndALostOneEndsTheTurn(t *testing.T) {
	pool := dbtest.New(t)
	st := New(pool)
	ctx := context.Background()
	shop, _ := newShop(t, st, "919800000001")
	old := lockRenew
	lockRenew = 50 * time.Millisecond
	t.Cleanup(func() { lockRenew = old })
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}

	held, unlock, err := st.LockShop(ctx, shop.ID, "one")
	if err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE shop_locks SET until = now() + interval '1 second' WHERE shop_id = $1`, shop.ID)
	time.Sleep(200 * time.Millisecond)
	var left float64
	if err := pool.QueryRow(ctx, `SELECT EXTRACT(EPOCH FROM until - now())::float8 FROM shop_locks WHERE shop_id = $1`, shop.ID).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left < 20 || held.Err() != nil {
		t.Fatalf("the lease was not renewed: %.1fs left, turn ended %v", left, held.Err())
	}
	exec(`UPDATE shop_locks SET holder = 'other' WHERE shop_id = $1`, shop.ID)
	select {
	case <-held.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("the turn kept going after another instance took the lease")
	}
	if !errors.Is(context.Cause(held), ErrLockLost) {
		t.Fatalf("the turn ended with %v", context.Cause(held))
	}
	unlock()

	exec(`DELETE FROM shop_locks`)
	held, unlock, err = st.LockShop(ctx, shop.ID, "one")
	if err != nil {
		t.Fatal(err)
	}
	exec(`CREATE FUNCTION zz_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'renewal down'; END $$;
CREATE TRIGGER zz_fail BEFORE UPDATE ON shop_locks FOR EACH ROW EXECUTE FUNCTION zz_fail()`)
	select {
	case <-held.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("the turn kept going after its lease could not be renewed")
	}
	unlock()
}

func TestDropLocksDeletesOnlyItsHoldersLeases(t *testing.T) {
	pool := dbtest.New(t)
	st := New(pool)
	ctx := context.Background()
	a, _ := newShop(t, st, "919800000001")
	b, _ := newShop(t, st, "919800000002")
	if _, err := pool.Exec(ctx, `INSERT INTO shop_locks (shop_id, holder, until) VALUES ($1, 'gone', now() + interval '1 minute'), ($2, 'other', now() + interval '1 minute')`, a.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.DropLocks(ctx, "gone"); err != nil {
		t.Fatal(err)
	}
	var holders []string
	rows, _ := pool.Query(ctx, `SELECT holder FROM shop_locks`)
	for rows.Next() {
		var h string
		_ = rows.Scan(&h)
		holders = append(holders, h)
	}
	if len(holders) != 1 || holders[0] != "other" {
		t.Fatalf("leases left: %v", holders)
	}
}

func TestAShopLockWaitsForItsHolderAndLapses(t *testing.T) {
	pool := dbtest.New(t)
	st := New(pool)
	ctx := context.Background()
	a, _ := newShop(t, st, "919800000001")
	b, _ := newShop(t, st, "919800000002")

	_, unlock, err := st.LockShop(ctx, a.ID, "one")
	if err != nil {
		t.Fatal(err)
	}
	_, other, err := st.LockShop(ctx, b.ID, "two")
	if err != nil {
		t.Fatalf("one shop's lock held up another shop: %v", err)
	}
	other()

	short, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	if _, _, err := st.LockShop(short, a.ID, "two"); err == nil {
		t.Fatal("a second holder got a lock that is still held")
	}
	got := make(chan time.Time)
	go func() {
		_, u, err := st.LockShop(ctx, a.ID, "two")
		if err != nil {
			t.Error(err)
		}
		got <- time.Now()
		u()
	}()
	time.Sleep(100 * time.Millisecond)
	released := time.Now()
	unlock()
	if at := <-got; at.Before(released) {
		t.Fatal("the waiting holder got the lock before it was released")
	}

	if _, err := pool.Exec(ctx, `INSERT INTO shop_locks (shop_id, holder, until) VALUES ($1, 'gone', now() - interval '1 second')
ON CONFLICT (shop_id) DO UPDATE SET holder = 'gone', until = now() - interval '1 second'`, a.ID); err != nil {
		t.Fatal(err)
	}
	quick, cancel2 := context.WithTimeout(ctx, time.Second)
	defer cancel2()
	_, u, err := st.LockShop(quick, a.ID, "one")
	if err != nil {
		t.Fatalf("a lapsed lease from a dead instance still blocks the shop: %v", err)
	}
	u()
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM shop_locks`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d leases left after every unlock (err %v)", n, err)
	}
}
