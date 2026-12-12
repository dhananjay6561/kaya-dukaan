package store

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/dhananjay6561/kaya-dukaan/internal/db"
	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
)

func checkFailed(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23514"
}

func TestOnlyKnownStatusesAreStored(t *testing.T) {
	ctx := context.Background()
	st := New(dbtest.New(t))
	shop, _ := newShop(t, st, "919800000101")
	cust := mustCustomer(t, st, shop.ID)
	for _, status := range []string{ReminderApproved, ReminderSent, ReminderNoPhone, ReminderExpired, ReminderOptedOut} {
		if _, err := st.CreateReminder(ctx, shop.ID, cust, 100, "yaad", status); err != nil {
			t.Fatalf("reminder status %q: %v", status, err)
		}
	}
	if _, err := st.CreateReminder(ctx, shop.ID, cust, 100, "yaad", "pending"); !checkFailed(err) {
		t.Fatalf("an unknown reminder status was stored: %v", err)
	}
	rem, err := st.CreateReminder(ctx, shop.ID, cust, 100, "yaad", ReminderApproved)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetReminderStatus(ctx, shop.ID, rem, "Sent"); !checkFailed(err) {
		t.Fatalf("a reminder was moved to an unknown status: %v", err)
	}

	var dist int64
	if err := st.shop(shop.ID).row(ctx, `INSERT INTO distributors (shop_id, name) VALUES ($1, 'Gupta Traders') RETURNING id`, shop.ID).Scan(&dist); err != nil {
		t.Fatal(err)
	}
	order, err := st.CreateOrder(ctx, shop.ID, dist, nil, 1, "bori", "1 bori aata")
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{OrderSent, OrderConfirmed} {
		if err := st.SetOrderStatus(ctx, shop.ID, order, status); err != nil {
			t.Fatalf("order status %q: %v", status, err)
		}
	}
	for _, status := range []string{OrderCancelled, "shipped"} {
		if err := st.SetOrderStatus(ctx, shop.ID, order, status); !checkFailed(err) {
			t.Fatalf("order status %q was stored: %v", status, err)
		}
	}
}

func TestAnActionPointsAtAKnownTable(t *testing.T) {
	ctx := context.Background()
	st := New(dbtest.New(t))
	shop, _ := newShop(t, st, "919800000102")
	for _, table := range []string{"", "customers", "entries", "orders", "reminders", "stock_moves", "shop_members"} {
		if err := st.RecordAction(ctx, shop.ID, "entry", "x", table, 1, nil); err != nil {
			t.Fatalf("ref table %q: %v", table, err)
		}
	}
	if err := st.RecordAction(ctx, shop.ID, "entry", "x", "entry", 1, nil); !checkFailed(err) {
		t.Fatalf("an action pointing at a table that does not exist was stored: %v", err)
	}
}

func TestOnlyValidBillingIsStored(t *testing.T) {
	ctx := context.Background()
	st := New(dbtest.New(t))
	shop, _ := newShop(t, st, "919800000103")
	if err := st.SeedDemo(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.MarkPaid(ctx, shop.ID, time.Hour); err != nil {
		t.Fatal(err)
	}
	for _, set := range []string{
		`UPDATE shops SET plan = 'gold' WHERE id = $1`,
		`UPDATE shops SET paid_until = NULL WHERE id = $1`,
		`UPDATE shops SET plan = 'paid' WHERE is_demo AND $1 > 0`,
	} {
		if _, err := st.system().exec(ctx, set, shop.ID); !checkFailed(err) {
			t.Errorf("%s: %v", set, err)
		}
	}
}

func TestAnOldShopWithAnUnknownPlanDoesNotStopTrials(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	st := New(pool)
	if _, err := pool.Exec(ctx, `
ALTER TABLE shops DROP CONSTRAINT shops_plan_check;
INSERT INTO shops (name, onboarded, plan) VALUES ('Gold', TRUE, 'gold'), ('Old', TRUE, 'trial')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	n, err := st.StartTrials(ctx)
	if err != nil || n != 1 {
		t.Fatalf("started %d trials (err %v), want the one shop with a known plan", n, err)
	}
}

func TestTwoDemoResetsAtOnceLeaveOneDemoShop(t *testing.T) {
	ctx := context.Background()
	st := New(dbtest.New(t))
	if err := st.SeedDemo(ctx); err != nil {
		t.Fatal(err)
	}
	for range 5 {
		var wg sync.WaitGroup
		errs := make(chan error, 6)
		for range 6 {
			wg.Go(func() { errs <- st.ResetDemo(ctx) })
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatalf("reset: %v", err)
			}
		}
		var n int
		if err := st.system().row(ctx, `SELECT count(*) FROM shops WHERE is_demo`).Scan(&n); err != nil || n != 1 {
			t.Fatalf("%d demo shops after resets at once (err %v)", n, err)
		}
	}
}

func TestAPendingQuestionIsForgottenExceptSetup(t *testing.T) {
	ctx := context.Background()
	st := New(dbtest.New(t))
	shop, _ := newShop(t, st, "919800000105")
	asked := func(kind string, ago time.Duration) bool {
		t.Helper()
		if err := st.SetPending(ctx, shop.ID, kind, map[string]any{}, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := st.shop(shop.ID).exec(ctx, `UPDATE pending SET created_at = now() - make_interval(secs => $2) WHERE shop_id = $1`, shop.ID, ago.Seconds()); err != nil {
			t.Fatal(err)
		}
		p, err := st.GetPending(ctx, shop.ID)
		if err != nil {
			t.Fatal(err)
		}
		return p != nil
	}
	if !asked("ask_amount", PendingFor-time.Minute) {
		t.Fatal("a question was forgotten before PendingFor")
	}
	if asked("ask_amount", PendingFor+time.Minute) {
		t.Fatal("a question was kept after PendingFor")
	}
	if !asked(PendingOnboard, 48*time.Hour) {
		t.Fatal("setup was forgotten")
	}
}

func TestIsWebPhone(t *testing.T) {
	for in, want := range map[string]bool{"web-1a2b3c": true, WebPhonePrefix: true, "919800000106": false, "": false, "Web-1": false} {
		if got := IsWebPhone(in); got != want {
			t.Errorf("IsWebPhone(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestLookupsThatFindNothingReturnNil(t *testing.T) {
	ctx := context.Background()
	st := New(dbtest.New(t))
	shop, _ := newShop(t, st, "919800000107")
	nothing := func(name string, found bool, err error) {
		t.Helper()
		if found || err != nil {
			t.Errorf("%s found something or failed: %v", name, err)
		}
	}
	sh, err := st.Shop(ctx, shop.ID+1000)
	nothing("Shop", sh != nil, err)
	demo, err := st.DemoShop(ctx)
	nothing("DemoShop", demo != nil, err)
	m, err := st.Member(ctx, shop.ID, 999999)
	nothing("Member", m != nil, err)
	o, err := st.Owner(ctx, shop.ID+1000)
	nothing("Owner", o != nil, err)
	bySh, byM, err := st.MemberByPhone(ctx, "919800000999")
	nothing("MemberByPhone", bySh != nil || byM != nil, err)
	a, err := st.AdminShop(ctx, shop.ID+1000)
	nothing("AdminShop", a != nil, err)
	p, err := st.GetPending(ctx, shop.ID)
	nothing("GetPending", p != nil, err)
	lt, err := st.LastTurn(ctx, shop.ID, time.Hour, nil)
	nothing("LastTurn", lt != nil, err)
}

func TestAMissingOrderHasNoInfo(t *testing.T) {
	st := New(dbtest.New(t))
	shop, _ := newShop(t, st, "919800000104")
	o, err := st.OrderInfo(context.Background(), shop.ID, 999999)
	if o != nil || !errors.Is(err, ErrNotFound) {
		t.Fatalf("a missing order gave %+v (err %v), want nil and ErrNotFound", o, err)
	}
}
