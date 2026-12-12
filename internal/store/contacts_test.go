package store

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
)

func TestPhoneKeys(t *testing.T) {
	cases := map[string][]string{
		"919800000002":     {"919800000002", "9800000002"},
		"+91 98000-00002":  {"919800000002", "9800000002"},
		"09800000002":      {"9800000002"},
		"447700900123":     {"447700900123"},
		"12":               nil,
		"web-abc":          nil,
		"":                 nil,
		"91 98000 00002 x": {"919800000002", "9800000002"},
	}
	for in, want := range cases {
		if got := PhoneKeys(in); !slices.Equal(got, want) {
			t.Errorf("PhoneKeys(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestContactsByPhoneMatchesEverySavedFormAcrossShops(t *testing.T) {
	st, pool, a, b := twoShops(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE customers SET phone = '98000 00002' WHERE shop_id = $1`, a)
	exec(`UPDATE distributors SET phone = '+91-98000-00002' WHERE shop_id = $1`, b)
	exec(`INSERT INTO customers (shop_id, name, phone) VALUES ($1, 'Someone Else', '919800000003')`, b)

	refs, err := st.ContactsByPhone(ctx, "919800000002")
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 2 {
		t.Fatalf("want the customer of shop %d and the distributor of shop %d, got %+v", a, b, refs)
	}
	if refs[0].ShopID != a || refs[0].Kind != KindCustomer || refs[1].ShopID != b || refs[1].Kind != KindDistributor {
		t.Fatalf("with nothing sent, customers come first: %+v", refs)
	}
	if refs[0].Fresh || refs[1].Fresh {
		t.Fatalf("nothing was sent yet: %+v", refs)
	}

	exec(`UPDATE orders SET status = 'sent' WHERE shop_id = $1`, b)
	refs, err = st.ContactsByPhone(ctx, "919800000002")
	if err != nil {
		t.Fatal(err)
	}
	if refs[0].ShopID != b || !refs[0].Fresh || refs[1].Fresh {
		t.Fatalf("the shop that sent an order should come first: %+v", refs)
	}
	exec(`UPDATE reminders SET status = 'sent', created_at = now() + interval '1 minute' WHERE shop_id = $1`, a)
	refs, err = st.ContactsByPhone(ctx, "919800000002")
	if err != nil {
		t.Fatal(err)
	}
	if refs[0].ShopID != a || !refs[0].Fresh || !refs[1].Fresh {
		t.Fatalf("the newest send should come first: %+v", refs)
	}

	for _, phone := range []string{"919800000009", "12", ""} {
		if refs, err := st.ContactsByPhone(ctx, phone); err != nil || len(refs) != 0 {
			t.Fatalf("%q matched %+v (%v)", phone, refs, err)
		}
	}
}

func TestContactIsReadInsideItsShopOnly(t *testing.T) {
	st, pool, a, b := twoShops(t)
	ctx := context.Background()
	var cust, dist int64
	if err := pool.QueryRow(ctx, `UPDATE customers SET phone = '919800000002' WHERE shop_id = $1 RETURNING id`, a).Scan(&cust); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM distributors WHERE shop_id = $1`, a).Scan(&dist); err != nil {
		t.Fatal(err)
	}
	c, err := st.Contact(ctx, a, KindCustomer, cust)
	if err != nil || c.Name != "Ramesh" || c.Phone != "919800000002" || c.Kind != KindCustomer {
		t.Fatalf("own customer: %+v (%v)", c, err)
	}
	if d, err := st.Contact(ctx, a, KindDistributor, dist); err != nil || d.Name != "Gupta" {
		t.Fatalf("own distributor: %+v (%v)", d, err)
	}
	for _, kind := range []string{KindCustomer, KindDistributor} {
		id := cust
		if kind == KindDistributor {
			id = dist
		}
		if c, err := st.Contact(ctx, b, kind, id); !errors.Is(err, ErrNotFound) {
			t.Fatalf("shop %d read shop %d's %s: %+v (%v)", b, a, kind, c, err)
		}
	}
}

func TestRemindersOffStopsTheQueueForThatShopOnly(t *testing.T) {
	st, pool, a, b := twoShops(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `UPDATE customers SET phone = '919800000002'`); err != nil {
		t.Fatal(err)
	}
	queued := func() map[int64]int {
		t.Helper()
		q, err := st.QueuedReminders(ctx, 50, nil)
		if err != nil {
			t.Fatal(err)
		}
		n := map[int64]int{}
		for _, r := range q {
			n[r.ShopID]++
		}
		return n
	}
	if q := queued(); q[a] != 1 || q[b] != 1 {
		t.Fatalf("both shops should have a queued reminder: %v", q)
	}

	names, err := st.SetRemindersOff(ctx, a, "+91 98000 00002", true)
	if err != nil || !slices.Equal(names, []string{"Ramesh"}) {
		t.Fatalf("off: %v (%v)", names, err)
	}
	if names, err := st.SetRemindersOff(ctx, a, "919800000002", true); err != nil || len(names) != 0 {
		t.Fatalf("turning off twice changed %v (%v)", names, err)
	}
	if q := queued(); q[a] != 0 || q[b] != 1 {
		t.Fatalf("only shop %d's reminder should stop: %v", a, q)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO reminders (shop_id, customer_id, amount, message) SELECT shop_id, id, 100, 'late' FROM customers WHERE shop_id = $1`, a); err != nil {
		t.Fatal(err)
	}
	if q := queued(); q[a] != 0 {
		t.Fatalf("a reminder approved after the customer turned them off was queued: %v", q)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM reminders WHERE shop_id = $1`, a).Scan(&status); err != nil || status != "opted_out" {
		t.Fatalf("held reminder is %q (%v), want opted_out", status, err)
	}
	cs, err := st.Customers(ctx, a)
	if err != nil || !cs[0].RemindersOff {
		t.Fatalf("customer should show reminders off: %+v (%v)", cs, err)
	}
	if cs, err := st.Customers(ctx, b); err != nil || cs[0].RemindersOff {
		t.Fatalf("shop %d's customer was turned off too: %+v (%v)", b, cs, err)
	}

	if names, err := st.SetRemindersOff(ctx, a, "919800000002", false); err != nil || !slices.Equal(names, []string{"Ramesh"}) {
		t.Fatalf("on: %v (%v)", names, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE reminders SET status = 'sent' WHERE message = 'late'`); err != nil {
		t.Fatal(err)
	}
	if q := queued(); q[a] != 0 {
		t.Fatalf("turning reminders back on must not send the dropped one: %v", q)
	}
	if names, err := st.SetRemindersOff(ctx, a, "919800000009", true); err != nil || len(names) != 0 {
		t.Fatalf("another number changed %v (%v)", names, err)
	}
}

func TestIsMemberMatchesAnySavedForm(t *testing.T) {
	st, _, _, _ := twoShops(t)
	ctx := context.Background()
	if _, err := st.CreateShop(ctx, "919822220002"); err != nil {
		t.Fatal(err)
	}
	for phone, want := range map[string]bool{
		"919822220002":    true,
		"+91 98222 20002": true,
		"9822220002":      true,
		"098222 20002":    true,
		"919822220003":    false,
		"12":              false,
	} {
		if got, err := st.IsMember(ctx, phone); err != nil || got != want {
			t.Errorf("IsMember(%q) = %v (%v), want %v", phone, got, err, want)
		}
	}
}

func TestContactsLookupUsesThePhoneIndex(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	for _, table := range []string{"customers", "distributors"} {
		var def string
		if err := pool.QueryRow(ctx, `SELECT indexdef FROM pg_indexes WHERE tablename = $1 AND indexname = $2`, table, table+"_phone_key").Scan(&def); err != nil {
			t.Fatalf("%s has no phone index: %v", table, err)
		}
	}
}
