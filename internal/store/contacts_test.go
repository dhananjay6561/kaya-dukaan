package store

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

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

func TestContactsByPhoneMatchesShopsThatWroteWithin30Days(t *testing.T) {
	st, pool, a, b := twoShops(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	lookup := func() []ContactRef {
		t.Helper()
		refs, err := st.ContactsByPhone(ctx, "919800000002")
		if err != nil {
			t.Fatal(err)
		}
		return refs
	}
	exec(`UPDATE customers SET phone = '98000 00002' WHERE shop_id = $1`, a)
	exec(`UPDATE distributors SET phone = '+91-98000-00002' WHERE shop_id = $1`, b)
	exec(`INSERT INTO customers (shop_id, name, phone) VALUES ($1, 'Someone Else', '919800000003')`, b)

	if refs := lookup(); len(refs) != 0 {
		t.Fatalf("a number no shop wrote to is nobody's contact: %+v", refs)
	}
	exec(`UPDATE orders SET status = 'sent', sent_at = now() - interval '31 days' WHERE shop_id = $1`, b)
	if refs := lookup(); len(refs) != 0 {
		t.Fatalf("an order 31 days ago no longer makes it a contact: %+v", refs)
	}

	exec(`UPDATE orders SET sent_at = now() - interval '10 days' WHERE shop_id = $1`, b)
	refs := lookup()
	if len(refs) != 1 || refs[0].ShopID != b || refs[0].Kind != KindDistributor || refs[0].Fresh {
		t.Fatalf("an order 10 days ago: want shop %d's distributor, not fresh, got %+v", b, refs)
	}

	exec(`UPDATE reminders SET status = 'sent', sent_at = now() - interval '1 day' WHERE shop_id = $1`, a)
	refs = lookup()
	if len(refs) != 2 || refs[0].ShopID != a || !refs[0].Fresh || refs[1].ShopID != b || refs[1].Fresh {
		t.Fatalf("the reminder a day ago comes first and is fresh: %+v", refs)
	}
	exec(`UPDATE orders SET sent_at = now() WHERE shop_id = $1`, b)
	if refs = lookup(); refs[0].ShopID != b || !refs[0].Fresh || !refs[1].Fresh {
		t.Fatalf("the newest send comes first: %+v", refs)
	}

	for _, phone := range []string{"919800000003", "919800000009", "12", ""} {
		if refs, err := st.ContactsByPhone(ctx, phone); err != nil || len(refs) != 0 {
			t.Fatalf("%q matched %+v (%v)", phone, refs, err)
		}
	}
}

func TestContactStateExpiresAndIsClaimedOnce(t *testing.T) {
	pool := dbtest.New(t)
	st := New(pool)
	ctx := context.Background()
	type pick struct {
		Shop int64 `json:"shop"`
	}
	var p pick
	if ok, err := st.ContactState(ctx, "919800000002", "pick", &p); ok || err != nil {
		t.Fatalf("empty state: %v %v", ok, err)
	}
	if err := st.SetContactState(ctx, "919800000002", "pick", pick{7}, time.Hour); err != nil {
		t.Fatal(err)
	}
	if ok, err := st.ContactState(ctx, "919800000002", "pick", &p); !ok || err != nil || p.Shop != 7 {
		t.Fatalf("kept pick: %v %+v %v", ok, p, err)
	}
	if ok, _ := st.ContactState(ctx, "919800000003", "pick", &p); ok {
		t.Fatal("another number read this number's state")
	}
	if err := st.DropContactState(ctx, "919800000002", "pick"); err != nil {
		t.Fatal(err)
	}
	if ok, _ := st.ContactState(ctx, "919800000002", "pick", &p); ok {
		t.Fatal("a dropped state is still there")
	}

	for i, want := range []bool{true, false, false} {
		if got, err := st.ClaimContactState(ctx, "919800000002", "ack:1", time.Hour); err != nil || got != want {
			t.Fatalf("claim %d: %v (%v), want %v", i, got, err, want)
		}
	}
	if got, _ := st.ClaimContactState(ctx, "919800000002", "ack:2", time.Hour); !got {
		t.Fatal("another shop's claim is separate")
	}
	if _, err := pool.Exec(ctx, `UPDATE contact_state SET expires_at = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.ClaimContactState(ctx, "919800000002", "ack:1", time.Hour); !got {
		t.Fatal("an expired claim can be taken again")
	}
	if ok, _ := st.ContactState(ctx, "919800000002", "ack:2", &p); ok {
		t.Fatal("an expired state is still read")
	}
	if err := st.SetContactState(ctx, "919800000002", "pick", pick{8}, time.Hour); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM contact_state WHERE phone = '919800000002' AND expires_at <= now()`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("expired rows left after a write: %d (%v)", n, err)
	}
}

func TestExpiredContactStateIsClearedForEveryNumber(t *testing.T) {
	pool := dbtest.New(t)
	st := New(pool)
	ctx := context.Background()
	for _, phone := range []string{"919800000002", "919800000003"} {
		if err := st.SetContactState(ctx, phone, "ask", map[string]string{"held": "kal dunga"}, time.Hour); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE contact_state SET expires_at = now() - interval '30 days' WHERE phone = '919800000003'`); err != nil {
		t.Fatal(err)
	}
	if n, err := st.DropExpiredContactState(ctx); err != nil || n != 1 {
		t.Fatalf("dropped %d (%v), want the one backdated row", n, err)
	}
	var phones []string
	rows, _ := pool.Query(ctx, `SELECT phone FROM contact_state`)
	for rows.Next() {
		var p string
		_ = rows.Scan(&p)
		phones = append(phones, p)
	}
	if !slices.Equal(phones, []string{"919800000002"}) {
		t.Fatalf("left %v, want only the live row", phones)
	}
	var indexed bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE tablename = 'contact_state' AND indexname = 'contact_state_expires')`).Scan(&indexed); err != nil || !indexed {
		t.Fatalf("contact_state has no expires_at index (%v)", err)
	}
}

func TestTakeContactStateHandsHeldMessagesOutOnce(t *testing.T) {
	pool := dbtest.New(t)
	st := New(pool)
	ctx := context.Background()
	if err := st.SetContactState(ctx, "919800000002", "ask", map[string]string{"held": "kal dunga"}, time.Hour); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	took := 0
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var v map[string]string
			ok, err := st.TakeContactState(ctx, "919800000002", "ask", &v, "pick", map[string]int{"shop": 1}, time.Hour)
			if err != nil {
				t.Error(err)
			}
			if ok {
				mu.Lock()
				took++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if took != 1 {
		t.Fatalf("held messages were taken %d times, want once", took)
	}
	var pick map[string]int
	if ok, _ := st.ContactState(ctx, "919800000002", "pick", &pick); !ok || pick["shop"] != 1 {
		t.Fatalf("the pick was not kept with the take: %v %v", ok, pick)
	}
}

func TestARecentlySentQueuedReminderCountsFromItsSend(t *testing.T) {
	st, pool, a, _ := twoShops(t)
	ctx := context.Background()
	var rem int64
	if err := pool.QueryRow(ctx, `UPDATE customers SET phone = '919800000002' WHERE shop_id = $1 RETURNING id`, a).Scan(new(int64)); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `UPDATE reminders SET created_at = now() - interval '40 days' WHERE shop_id = $1 RETURNING id`, a).Scan(&rem); err != nil {
		t.Fatal(err)
	}
	if refs, _ := st.ContactsByPhone(ctx, "919800000002"); len(refs) != 0 {
		t.Fatalf("an approved but unsent reminder is no send: %+v", refs)
	}
	if err := st.SetReminderStatus(ctx, a, rem, "sent"); err != nil {
		t.Fatal(err)
	}
	if refs, _ := st.ContactsByPhone(ctx, "919800000002"); len(refs) != 1 || !refs[0].Fresh {
		t.Fatalf("a reminder approved 40 days ago and sent now is a fresh send: %+v", refs)
	}
}

func TestOnlyTheSystemRoleReachesContactState(t *testing.T) {
	st, pool, a, _ := twoShops(t)
	ctx := context.Background()
	if err := st.SetContactState(ctx, "919800000002", "pick", map[string]int64{"shop": a}, time.Hour); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		`SELECT count(*) FROM contact_state`,
		`INSERT INTO contact_state (phone, key, expires_at) VALUES ('1', 'x', now())`,
		`DELETE FROM contact_state`,
	} {
		err := st.inShop(ctx, a, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, sql)
			return err
		})
		if err == nil {
			t.Errorf("the shop role ran %q", sql)
		}
	}
	var enabled, forced bool
	if err := pool.QueryRow(ctx, `SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE oid = 'contact_state'::regclass`).Scan(&enabled, &forced); err != nil || !enabled || !forced {
		t.Fatalf("contact_state rls enabled %v, forced %v (%v)", enabled, forced, err)
	}
}

func TestMarkRepliedTouchesOnlyThatShopsCustomers(t *testing.T) {
	st, pool, a, b := twoShops(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `UPDATE customers SET phone = '919800000002'`); err != nil {
		t.Fatal(err)
	}
	if err := st.MarkReplied(ctx, a, "+91 98000 00002"); err != nil {
		t.Fatal(err)
	}
	ca, _ := st.Customers(ctx, a)
	cb, _ := st.Customers(ctx, b)
	if !ca[0].Replied || cb[0].Replied {
		t.Fatalf("replied: shop %d %v, shop %d %v", a, ca[0].Replied, b, cb[0].Replied)
	}
	if err := st.SetCustomersPhone(ctx, b, "919800000005"); err != nil {
		t.Fatal(err)
	}
	if cb, _ = st.Customers(ctx, b); !cb[0].Replied {
		t.Fatal("a demo number set from the settings should count as replied")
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
