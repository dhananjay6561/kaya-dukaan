package store

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/billing"
	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
)

func TestAdminShopsListsEveryShopWithItsCounts(t *testing.T) {
	pool := dbtest.New(t)
	st := New(pool)
	ctx := context.Background()
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ok(st.SeedDemo(ctx))
	shop := func(phone, name string, onboarded bool) int64 {
		t.Helper()
		sh, err := st.CreateShop(ctx, phone)
		ok(err)
		if onboarded {
			ok(st.FinishOnboarding(ctx, sh.ID, name, "Sharma ji", "hi"))
			ok(st.StartTrial(ctx, sh.ID))
		}
		return sh.ID
	}
	trial := shop("+911111111111", "Trial Kirana", true)
	paid := shop("+912222222222", "Paid Kirana", true)
	due := shop("+913333333333", "Due Kirana", true)
	gone := shop("+914444444444", "Gone Kirana", true)
	paused := shop("+915555555555", "Paused Kirana", true)
	setup := shop("+916666666666", "", false)
	ok(st.MarkPaid(ctx, paid, 30*24*time.Hour))
	ok(st.MakeOverdue(ctx, due))
	ok(st.MakeSuspended(ctx, gone))
	ok(st.SetAdminPaused(ctx, paused, true))

	cust, err := st.CreateCustomer(ctx, trial, "Ramesh", []string{})
	ok(err)
	for range 3 {
		_, err = st.AddEntry(ctx, trial, cust, "credit", 100, "", "", nil, "web", nil)
		ok(err)
	}
	undone, err := st.AddEntry(ctx, trial, cust, "credit", 50, "", "", nil, "web", nil)
	ok(err)
	old, err := st.AddEntry(ctx, trial, cust, "credit", 70, "", "", nil, "web", nil)
	ok(err)
	_, err = pool.Exec(ctx, `UPDATE entries SET undone_at = now() WHERE id = $1`, undone)
	ok(err)
	_, err = pool.Exec(ctx, `UPDATE entries SET created_at = now() - interval '8 days' WHERE id = $1`, old)
	ok(err)

	_, err = st.AddMessage(ctx, trial, Message{Role: "owner", Text: "pehla", Source: "whatsapp"})
	ok(err)
	last, err := st.AddMessage(ctx, trial, Message{Role: "owner", Text: "doosra", Source: "whatsapp"})
	ok(err)
	_, err = st.AddMessage(ctx, trial, Message{Role: "kaya", Text: "ji", Source: "whatsapp"})
	ok(err)
	_, err = st.AddMessage(ctx, paid, Message{Role: "owner", Text: "kal", Source: "web"})
	ok(err)
	_, err = pool.Exec(ctx, `UPDATE messages SET created_at = now() - interval '2 days' WHERE shop_id = $1`, paid)
	ok(err)
	_, err = st.AddMessage(ctx, due, Message{Role: "kaya", Text: "only kaya spoke", Source: "scheduled"})
	ok(err)

	o, err := st.AdminShops(ctx)
	ok(err)
	if len(o.Shops) != 7 || !o.Shops[0].IsDemo {
		t.Fatalf("%d shops, the first demo %v; want 7 with the demo first", len(o.Shops), len(o.Shops) > 0 && o.Shops[0].IsDemo)
	}
	byID := map[int64]AdminShop{}
	for _, s := range o.Shops {
		byID[s.ID] = s
	}
	want := map[int64]billing.Status{trial: billing.Trial, paid: billing.Active, due: billing.Due, gone: billing.Suspended, paused: billing.Suspended, setup: billing.Trial}
	for id, status := range want {
		if got := byID[id].Billing.Status; got != status {
			t.Errorf("shop %d (%s) is %s, want %s", id, byID[id].Name, got, status)
		}
	}
	tr := byID[trial]
	if tr.EntriesWeek != 3 {
		t.Errorf("trial shop has %d entries this week, want 3 (undone and older ones left out)", tr.EntriesWeek)
	}
	if tr.LastActive == nil || !tr.LastActive.Equal(last.CreatedAt) {
		t.Errorf("trial shop last active %v, want the owner's last message at %v", tr.LastActive, last.CreatedAt)
	}
	if tr.Name != "Trial Kirana" || tr.OwnerName != "Sharma ji" || tr.Phone != "+911111111111" || !tr.Onboarded || tr.Billing.DaysLeft != 30 {
		t.Errorf("trial shop row %+v", tr)
	}
	if byID[due].LastActive != nil {
		t.Errorf("a shop whose owner never wrote is last active at %v", byID[due].LastActive)
	}
	if !byID[paused].Billing.AdminPaused || byID[setup].Onboarded || byID[paid].Billing.Plan != "paid" {
		t.Errorf("paused %+v, setup %+v, paid %+v", byID[paused].Billing, byID[setup], byID[paid].Billing)
	}
	if byID[due].Billing.SuspendsAt == nil {
		t.Error("a due shop has no suspends_at")
	}

	if want := (AdminCounts{Shops: 6, Trial: 2, Active: 1, Due: 1, Suspended: 2, InSetup: 1, ActiveToday: 1}); o.Counts != want {
		t.Errorf("counts %+v, want %+v", o.Counts, want)
	}

	one, err := st.AdminShop(ctx, trial)
	ok(err)
	if one == nil || one.EntriesWeek != 3 || one.Name != "Trial Kirana" {
		t.Errorf("AdminShop(%d) = %+v", trial, one)
	}
	if none, err := st.AdminShop(ctx, 999999); none != nil || err != nil {
		t.Errorf("AdminShop of a missing shop = %+v, %v", none, err)
	}
}

func TestAuditLogKeepsTheNewestFirst(t *testing.T) {
	pool := dbtest.New(t)
	st := New(pool)
	ctx := context.Background()
	sh, err := st.CreateShop(ctx, "+917777777777")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.FinishOnboarding(ctx, sh.ID, "Audit Kirana", "", "hi"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Audit(ctx, "login", nil, nil, "admin (127.0.0.1)"); err != nil {
		t.Fatal(err)
	}
	e, err := st.Audit(ctx, "mark_paid", &sh.ID, map[string]any{"days": 30}, "admin (127.0.0.1)")
	if err != nil {
		t.Fatal(err)
	}
	if e.ShopName != "Audit Kirana" || e.Action != "mark_paid" || e.ShopID == nil || *e.ShopID != sh.ID {
		t.Fatalf("audit entry %+v", e)
	}
	list, err := st.AuditLog(ctx, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Action != "mark_paid" || list[1].Action != "login" || list[1].ShopID != nil {
		t.Fatalf("audit log %+v", list)
	}
	var detail map[string]int
	if err := json.Unmarshal(list[0].Detail, &detail); err != nil || detail["days"] != 30 {
		t.Fatalf("detail %s (err %v)", list[0].Detail, err)
	}
	if list, err := st.AuditLog(ctx, 1); err != nil || len(list) != 1 {
		t.Fatalf("limit 1 gave %d lines (err %v)", len(list), err)
	}

	if err := st.ResetDemo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM shops WHERE id = $1`, sh.ID); err != nil {
		t.Fatal(err)
	}
	list, err = st.AuditLog(ctx, 50)
	if err != nil || len(list) != 2 || list[0].ShopID == nil || list[0].ShopName != "" {
		t.Fatalf("after the shop was deleted the log is %+v (err %v)", list, err)
	}
}

func TestAdminSessionsBeforeIsTheNewestLogout(t *testing.T) {
	st := New(dbtest.New(t))
	ctx := context.Background()
	if ms, err := st.AdminSessionsBefore(ctx); err != nil || ms != 0 {
		t.Fatalf("with no logout: %d (err %v)", ms, err)
	}
	for _, line := range []struct {
		action string
		detail any
	}{
		{"logout", map[string]int64{"sessions_before": 1700000000000}},
		{"logout", map[string]int64{"sessions_before": 1800000000000}},
		{"logout", nil},
		{"login", map[string]int64{"sessions_before": 1900000000000}},
		{"logout", map[string]int64{"sessions_before": 1750000000000}},
	} {
		if _, err := st.Audit(ctx, line.action, nil, line.detail, "admin@127.0.0.1"); err != nil {
			t.Fatal(err)
		}
	}
	if ms, err := st.AdminSessionsBefore(ctx); err != nil || ms != 1800000000000 {
		t.Fatalf("got %d (err %v), want the newest logout cutoff 1800000000000", ms, err)
	}
}
