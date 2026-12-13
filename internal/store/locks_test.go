package store

import (
	"context"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
)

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
