package agent

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/billing"
	"github.com/dhananjay6561/kaya-dukaan/internal/store"
)

const suspendedText = "सर्विस अभी बंद है। दोबारा चालू करने के लिए एडमिन से संपर्क करें।"

// newBillingRig is a rig on a fresh, onboarded, non-demo shop that starts on a trial.
func newBillingRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	ctx := context.Background()
	shop, err := r.st.CreateShop(ctx, "919800000077")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.st.FinishOnboarding(ctx, shop.ID, "Naya Kirana", "", "hi"); err != nil {
		t.Fatal(err)
	}
	if err := r.st.StartTrial(ctx, shop.ID); err != nil {
		t.Fatal(err)
	}
	r.shop = shop.ID
	return r
}

func (r *rig) billing() billing.State {
	r.t.Helper()
	shop, err := r.st.Shop(context.Background(), r.shop)
	if err != nil || shop == nil {
		r.t.Fatalf("shop %d: %v", r.shop, err)
	}
	return shop.Billing
}

func (r *rig) must(err error) {
	r.t.Helper()
	if err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) expectExactly(text, want string) {
	r.t.Helper()
	if got := r.say(text).Text; got != want {
		r.t.Fatalf("%q\n  got  %q\n  want %q", text, got, want)
	}
}

func TestANewShopStartsOnATrialAndWorks(t *testing.T) {
	r := newBillingRig(t)
	if b := r.billing(); b.Status != billing.Trial || b.Plan != "trial" || b.DaysLeft != 30 {
		t.Fatalf("new shop billing %+v, want a 30 day trial", b)
	}
	rep := r.expect("Kamla didi ne 300 ka udhaar liya", "लिख दिया")
	if strings.Contains(rep.Text, "प्लान") {
		t.Fatalf("a trial shop was warned: %q", rep.Text)
	}
}

func TestTheTrialStartsWhenOnboardingFinishes(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	shop, err := r.st.CreateShop(ctx, "919800000088")
	r.must(err)
	r.shop = shop.ID
	if b := r.billing(); b.Status != billing.Trial || b.PaidUntil != nil {
		t.Fatalf("a shop that has not onboarded has billing %+v, want a trial not started yet", b)
	}
	r.expect("namaste", "दुकान का नाम")
	n, err := r.st.StartTrials(ctx)
	r.must(err)
	if b := r.billing(); n != 0 || b.PaidUntil != nil {
		t.Fatalf("a restart started %d trials, billing %+v: a shop still onboarding must wait", n, b)
	}
	r.expect("Naya Kirana Store, Hindi", "आपको क्या बुलाऊँ")
	if b := r.billing(); b.PaidUntil != nil {
		t.Fatalf("billing %+v after the shop's name, want the trial to wait for the end of setup", b)
	}
	r.expect("Sharma ji", "ट्राई कीजिए")
	if b := r.billing(); b.Status != billing.Trial || b.PaidUntil == nil || b.DaysLeft != 30 {
		t.Fatalf("after onboarding: %+v, want a 30 day trial", b)
	}
}

func TestNoDueWarningWhileOnboarding(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	shop, err := r.st.CreateShop(ctx, "919800000089")
	r.must(err)
	r.shop = shop.ID
	_, err = r.pool.Exec(ctx, `UPDATE shops SET paid_until = now() - interval '1 day' WHERE id = $1`, r.shop)
	r.must(err)
	if rep := r.expect("namaste", "दुकान का नाम"); strings.Contains(rep.Text, "प्लान") {
		t.Fatalf("warned under the welcome question: %q", rep.Text)
	}
}

func TestADueShopIsWarnedOnceAndKeepsWorking(t *testing.T) {
	r := newBillingRig(t)
	ctx := context.Background()
	r.must(r.st.MakeOverdue(ctx, r.shop))
	if b := r.billing(); b.Status != billing.Due || b.DaysLeft != 7 {
		t.Fatalf("billing %+v, want due with 7 days left", b)
	}
	rep := r.expect("Kamla didi ne 300 ka udhaar liya", "लिख दिया")
	if !strings.HasSuffix(rep.Text, "आ जाएगा।\nआपका प्लान खत्म हो गया है, 7 दिन में सर्विस रुक जाएगी।") {
		t.Fatalf("no warning on its own line after the first reply after the plan ended: %q", rep.Text)
	}
	if !strings.Contains(rep.Speak, "सात दिन में सर्विस रुक जाएगी") {
		t.Fatalf("the warning is not spoken: %q", rep.Speak)
	}
	rep = r.expect("Kamla didi ne 50 diye", "Kamla didi के ₹50 जमा कर लिए")
	if strings.Contains(rep.Text, "प्लान") {
		t.Fatalf("warned twice: %q", rep.Text)
	}
	if rep = r.say("status batao"); strings.Contains(rep.Text, "प्लान") {
		t.Fatalf("warned a third time: %q", rep.Text)
	}

	r.must(r.st.MarkPaid(ctx, r.shop, 30*24*time.Hour))
	if rep = r.say("status batao"); strings.Contains(rep.Text, "प्लान") {
		t.Fatalf("a paid shop was warned: %q", rep.Text)
	}
	r.must(r.st.MakeOverdue(ctx, r.shop))
	r.expect("status batao", "प्लान खत्म")
}

func TestADueShopIsWarnedAgainOnTheNextISTDay(t *testing.T) {
	r := newBillingRig(t)
	ctx := context.Background()
	r.must(r.st.MakeOverdue(ctx, r.shop))
	r.expect("status batao", "प्लान खत्म")
	// Fell due and was warned at 23:58 and 23:59 IST yesterday, a few hours ago at most.
	_, err := r.pool.Exec(ctx, `
UPDATE shops SET paid_until = date_trunc('day', now() AT TIME ZONE 'Asia/Kolkata') AT TIME ZONE 'Asia/Kolkata' - interval '2 minutes',
                 due_warned_at = date_trunc('day', now() AT TIME ZONE 'Asia/Kolkata') AT TIME ZONE 'Asia/Kolkata' - interval '1 minute'
WHERE id = $1`, r.shop)
	r.must(err)
	r.expect("status batao", "प्लान खत्म")
	if rep := r.say("status batao"); strings.Contains(rep.Text, "प्लान") {
		t.Fatalf("warned twice on the same day: %q", rep.Text)
	}
}

func TestTheDailySummaryCarriesTheDueWarning(t *testing.T) {
	r := newBillingRig(t)
	ctx := context.Background()
	r.must(r.st.MakeOverdue(ctx, r.shop))
	rep, err := r.a.DailySummary(ctx, r.shop, "scheduled")
	r.must(err)
	if !strings.Contains(rep.Text, "\nआपका प्लान खत्म हो गया है, 7 दिन में सर्विस रुक जाएगी।") {
		t.Fatalf("the 9 pm summary of a due shop has no warning: %q", rep.Text)
	}
	if !strings.Contains(rep.Speak, "सात दिन में सर्विस रुक जाएगी") {
		t.Fatalf("the warning is not spoken: %q", rep.Speak)
	}
	msgs, err := r.st.Messages(ctx, r.shop, 10)
	r.must(err)
	if len(msgs) != 1 || msgs[0].Text != rep.Text {
		t.Fatalf("chat kept %+v, want the summary with the warning", msgs)
	}
	if rep = r.say("status batao"); strings.Contains(rep.Text, "प्लान") {
		t.Fatalf("warned again after the summary: %q", rep.Text)
	}
	rep, err = r.a.DailySummary(ctx, r.shop, "scheduled")
	r.must(err)
	if strings.Contains(rep.Text, "प्लान") {
		t.Fatalf("a second summary warned again: %q", rep.Text)
	}
}

func TestASlowDownReplyDoesNotUseUpTheWarning(t *testing.T) {
	r := newBillingRig(t)
	ctx := context.Background()
	r.a.RateLimit = 1
	r.say("status batao")
	r.must(r.st.MakeOverdue(ctx, r.shop))
	if rep := r.expect("status batao", "थोड़ा रुककर बोलिए"); strings.Contains(rep.Text, "प्लान") {
		t.Fatalf("the warning went on a slow-down reply: %q", rep.Text)
	}
	r.a.RateLimit = 1000
	r.expect("status batao", "प्लान खत्म")
}

func TestAFailedWarningNeverFailsTheReply(t *testing.T) {
	r := newBillingRig(t)
	ctx := context.Background()
	r.must(r.st.MakeOverdue(ctx, r.shop))
	_, err := r.pool.Exec(ctx, `ALTER TABLE shops DROP COLUMN due_warned_at`)
	r.must(err)
	r.expect("Kamla didi ne 300 ka udhaar liya", "लिख दिया")
	entries, err := r.st.Entries(ctx, r.shop, 10)
	r.must(err)
	if len(entries) != 1 {
		t.Fatalf("%d entries, want the one credit", len(entries))
	}
}

func TestASuspendedShopOnlyGetsTheOffLine(t *testing.T) {
	r := newBillingRig(t)
	ctx := context.Background()
	r.expect("Kamla didi ne 300 ka udhaar liya", "लिख दिया")
	r.expect("Raju ne 80 ka udhaar liya", "नया खाता खोलूँ")
	acts, err := r.st.Actions(ctx, r.shop, 10)
	r.must(err)
	before := len(acts)
	r.must(r.st.MakeSuspended(ctx, r.shop))
	if b := r.billing(); b.Status != billing.Suspended {
		t.Fatalf("billing %+v, want suspended", b)
	}
	r.expectExactly("haan", suspendedText)
	r.expectExactly("Sharma ji ne 500 diye", suspendedText)
	r.expectExactly("ruk jao", suspendedText)
	r.expectExactly("chalu karo", suspendedText)
	r.expectExactly("galat hai, hata do", suspendedText)
	rep, err := r.a.Handle(ctx, r.shop, Input{Text: "please turn the service back on", Lang: "en", STTConfidence: -1, Source: "test"})
	r.must(err)
	if rep.Text != "Service is off right now. Please contact the admin to turn it back on." || rep.Speak != "" {
		t.Fatalf("English suspended reply %q speaking %q, want nothing to speak", rep.Text, rep.Speak)
	}

	cust, err := r.st.Customers(ctx, r.shop)
	r.must(err)
	entries, err := r.st.Entries(ctx, r.shop, 10)
	r.must(err)
	acts, err = r.st.Actions(ctx, r.shop, 10)
	r.must(err)
	if len(cust) != 1 || len(entries) != 1 || len(acts) != before {
		t.Fatalf("a suspended shop wrote: %d customers, %d entries, %d actions, want 1, 1 and %d", len(cust), len(entries), len(acts), before)
	}
	shop, err := r.st.Shop(ctx, r.shop)
	r.must(err)
	if shop.Paused {
		t.Fatal("owner words reached the owner's pause while suspended")
	}
	if b := r.billing(); b.Status != billing.Suspended {
		t.Fatalf("owner words lifted the suspension: %+v", b)
	}

	r.must(r.st.MarkPaid(ctx, r.shop, 30*24*time.Hour))
	if b := r.billing(); b.Status != billing.Active || b.Plan != "paid" || b.DaysLeft != 30 {
		t.Fatalf("after paying: %+v, want active for 30 days", b)
	}
	r.expect("haan", "Raju के खाते में ₹80")
}

func TestASuspendedShopIsStillRateLimited(t *testing.T) {
	r := newBillingRig(t)
	r.must(r.st.MakeSuspended(context.Background(), r.shop))
	r.a.RateLimit = 2
	r.expectExactly("haan", suspendedText)
	r.expectExactly("haan", suspendedText)
	r.expect("haan", "थोड़ा रुककर बोलिए")
}

type countingTranslator struct{ calls int }

func (c *countingTranslator) ChatJSON(context.Context, string, string) (string, error) {
	c.calls++
	return `{"text": "translated"}`, nil
}

func TestASuspendedShopsOffLineIsNeverTranslated(t *testing.T) {
	r := newBillingRig(t)
	tr := &countingTranslator{}
	r.a.Translate = tr
	r.must(r.st.MakeSuspended(context.Background(), r.shop))
	rep, err := r.a.Handle(context.Background(), r.shop, Input{Text: "ರಮೇಶ್ 200 ಸಾಲ", Lang: "kn", STTConfidence: -1, Source: "test"})
	r.must(err)
	if rep.Text != suspendedText || tr.calls != 0 {
		t.Fatalf("got %q after %d translations, want the Hindi off line and none", rep.Text, tr.calls)
	}
}

func TestAdminPauseSuspendsAPaidShop(t *testing.T) {
	r := newBillingRig(t)
	ctx := context.Background()
	r.must(r.st.MarkPaid(ctx, r.shop, 30*24*time.Hour))
	r.must(r.st.SetAdminPaused(ctx, r.shop, true))
	if b := r.billing(); b.Status != billing.Suspended || !b.AdminPaused {
		t.Fatalf("billing %+v, want suspended by the admin", b)
	}
	r.expectExactly("chalu karo", suspendedText)
	r.must(r.st.SetAdminPaused(ctx, r.shop, false))
	r.expect("Kamla didi ne 300 ka udhaar liya", "लिख दिया")
}

func TestLiftingAnAdminPauseExpiresTheRemindersItHeld(t *testing.T) {
	r := newBillingRig(t)
	ctx := context.Background()
	cust, err := r.st.CreateCustomer(ctx, r.shop, "Kamla Devi", []string{})
	r.must(err)
	r.must(r.st.SetCustomersPhone(ctx, r.shop, "919800000003"))
	_, err = r.st.CreateReminder(ctx, r.shop, cust, 300, "Kamla ji, 300 baaki hai", "approved")
	r.must(err)
	r.sender.setConnected(true)
	r.must(r.st.SetAdminPaused(ctx, r.shop, true))
	if n, err := r.a.FlushReminders(ctx); err != nil || n != 0 {
		t.Fatalf("flush while admin paused sent %d (%v)", n, err)
	}
	r.must(r.st.SetAdminPaused(ctx, r.shop, false))
	if got := r.reminders(); len(got) != 1 || got[0].Status != "expired" {
		t.Fatalf("reminders %+v, want the held one expired", got)
	}
	_, err = r.st.CreateReminder(ctx, r.shop, cust, 300, "Kamla ji, 300 baaki hai", "approved")
	r.must(err)
	r.must(r.st.SetAdminPaused(ctx, r.shop, false))
	if n, err := r.a.FlushReminders(ctx); err != nil || n != 1 {
		t.Fatalf("a shop that was not paused sent %d (%v), want its new reminder", n, err)
	}
}

// paidUntil reads the shop's paid_until and plan, and the database clock before and after.
func (r *rig) paidUntil() (time.Time, string) {
	r.t.Helper()
	var at time.Time
	var plan string
	r.must(r.pool.QueryRow(context.Background(), `SELECT paid_until, plan FROM shops WHERE id = $1`, r.shop).Scan(&at, &plan))
	return at, plan
}

func (r *rig) dbNow() time.Time {
	r.t.Helper()
	var now time.Time
	r.must(r.pool.QueryRow(context.Background(), `SELECT now()`).Scan(&now))
	return now
}

func TestMarkPaidDuringATrialStartsFromNow(t *testing.T) {
	r := newBillingRig(t)
	ctx := context.Background()
	if b := r.billing(); b.Status != billing.Trial || b.DaysLeft != 30 {
		t.Fatalf("billing %+v, want a trial with 30 days left", b)
	}
	from := r.dbNow()
	r.must(r.st.MarkPaid(ctx, r.shop, 30*24*time.Hour))
	to := r.dbNow()
	at, plan := r.paidUntil()
	if at.Before(from.Add(30*24*time.Hour)) || at.After(to.Add(30*24*time.Hour)) || plan != "paid" {
		t.Fatalf("paying during a trial set paid_until %s on plan %s, want 30 days from now (%s to %s) on paid", at, plan, from, to)
	}
	if b := r.billing(); b.Status != billing.Active || b.DaysLeft != 30 {
		t.Fatalf("billing %+v, want active with 30 days: the rest of the trial is not added", b)
	}
}

func TestMarkPaidEarlyOnAPaidShopExtendsFromPaidUntil(t *testing.T) {
	r := newBillingRig(t)
	ctx := context.Background()
	r.must(r.st.MarkPaid(ctx, r.shop, 30*24*time.Hour))
	before, _ := r.paidUntil()
	r.must(r.st.MarkPaid(ctx, r.shop, 30*24*time.Hour))
	after, plan := r.paidUntil()
	if got := after.Sub(before); got != 30*24*time.Hour || plan != "paid" {
		t.Fatalf("paying early moved paid_until by %s on plan %s, want exactly 30 days on paid", got, plan)
	}
	if b := r.billing(); b.Status != billing.Active || b.DaysLeft != 60 {
		t.Fatalf("billing %+v, want active with 60 days", b)
	}
}

func TestMarkPaidOnADueTrialExtendsFromPaidUntil(t *testing.T) {
	r := newBillingRig(t)
	ctx := context.Background()
	r.must(r.st.MakeOverdue(ctx, r.shop))
	_, err := r.pool.Exec(ctx, `UPDATE shops SET paid_until = now() - interval '3 days' WHERE id = $1`, r.shop)
	r.must(err)
	if b := r.billing(); b.Status != billing.Due || b.Plan != "trial" {
		t.Fatalf("billing %+v, want a due trial", b)
	}
	before, _ := r.paidUntil()
	r.must(r.st.MarkPaid(ctx, r.shop, 30*24*time.Hour))
	after, plan := r.paidUntil()
	if got := after.Sub(before); got != 30*24*time.Hour || plan != "paid" {
		t.Fatalf("paying a due trial moved paid_until by %s on plan %s, want exactly 30 days on paid", got, plan)
	}
	if b := r.billing(); b.Status != billing.Active || b.DaysLeft != 27 {
		t.Fatalf("billing %+v, want 27 days: the grace is not free", b)
	}
}

func TestMarkPaidExtendsFromTheEndOfPaidTime(t *testing.T) {
	r := newBillingRig(t)
	ctx := context.Background()
	r.must(r.st.MarkPaid(ctx, r.shop, 30*24*time.Hour))
	if b := r.billing(); b.DaysLeft != 30 {
		t.Fatalf("paying during a 30 day trial gave %d days, want 30 from now", b.DaysLeft)
	}
	_, err := r.pool.Exec(ctx, `UPDATE shops SET paid_until = now() - interval '3 days' WHERE id = $1`, r.shop)
	r.must(err)
	if b := r.billing(); b.Status != billing.Due {
		t.Fatalf("billing %+v, want due", b)
	}
	var before, after time.Time
	r.must(r.pool.QueryRow(ctx, `SELECT paid_until FROM shops WHERE id = $1`, r.shop).Scan(&before))
	r.must(r.st.MarkPaid(ctx, r.shop, 30*24*time.Hour))
	if b := r.billing(); b.Status != billing.Active || b.DaysLeft != 27 {
		t.Fatalf("paying 3 days into the grace gave %+v, want 27 days: the grace is not free", b)
	}
	r.must(r.pool.QueryRow(ctx, `SELECT paid_until FROM shops WHERE id = $1`, r.shop).Scan(&after))
	if got := after.Sub(before); got != 30*24*time.Hour {
		t.Fatalf("paying in the grace moved paid_until by %s, want exactly 30 days", got)
	}
	r.must(r.st.MakeSuspended(ctx, r.shop))
	from := r.dbNow()
	r.must(r.st.MarkPaid(ctx, r.shop, 10*24*time.Hour))
	to := r.dbNow()
	if at, _ := r.paidUntil(); at.Before(from.Add(10*24*time.Hour)) || at.After(to.Add(10*24*time.Hour)) {
		t.Fatalf("paying when suspended set paid_until %s, want 10 days from now (%s to %s)", at, from, to)
	}
	if b := r.billing(); b.Status != billing.Active || b.DaysLeft != 10 {
		t.Fatalf("paying when suspended gave %+v, want 10 days from now", b)
	}
	_, err = r.pool.Exec(ctx, `UPDATE shops SET paid_until = now() - interval '60 days' WHERE id = $1`, r.shop)
	r.must(err)
	r.must(r.st.MarkPaid(ctx, r.shop, 10*24*time.Hour))
	if b := r.billing(); b.Status != billing.Active || b.DaysLeft != 10 {
		t.Fatalf("paying long after the grace gave %+v, want 10 days from now", b)
	}
	if err := r.st.MarkPaid(ctx, r.shop, 0); err == nil {
		t.Fatal("a zero payment period was accepted")
	}
	if err := r.st.MarkPaid(ctx, 999999, time.Hour); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("marking an unknown shop paid: %v, want ErrNotFound", err)
	}
}

func TestTheDemoShopIsNeverBilled(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	for name, err := range map[string]error{
		"MakeSuspended":  r.st.MakeSuspended(ctx, r.shop),
		"MakeOverdue":    r.st.MakeOverdue(ctx, r.shop),
		"SetAdminPaused": r.st.SetAdminPaused(ctx, r.shop, true),
		"MarkPaid":       r.st.MarkPaid(ctx, r.shop, 30*24*time.Hour),
	} {
		if !errors.Is(err, store.ErrDemoShop) {
			t.Errorf("%s on the demo shop: %v, want ErrDemoShop", name, err)
		}
	}
	if err := r.st.SetAdminPaused(ctx, 999999, true); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("pausing an unknown shop: %v, want ErrNotFound", err)
	}
	_, err := r.pool.Exec(ctx, `UPDATE shops SET paid_until = now() - interval '60 days', admin_paused = TRUE WHERE is_demo`)
	r.must(err)
	if b := r.billing(); b.Status != billing.Active || b.Plan != "paid" || b.AdminPaused {
		t.Fatalf("demo billing %+v, want active on a paid plan", b)
	}
	rep := r.expect("Sharma ji ka kitna baaki hai?", "₹1,750")
	if strings.Contains(rep.Text, "प्लान") {
		t.Fatalf("the demo shop was warned: %q", rep.Text)
	}
	if _, err := r.a.DailySummary(ctx, r.shop, "scheduled"); err != nil {
		t.Fatalf("demo daily summary: %v", err)
	}
}

func TestExistingShopsGetATrialOnStart(t *testing.T) {
	r := newBillingRig(t)
	ctx := context.Background()
	r.must(r.st.MakeSuspended(ctx, r.shop))
	_, err := r.pool.Exec(ctx, `UPDATE shops SET paid_until = NULL`)
	r.must(err)
	r.st.Periods.Trial = 2 * time.Minute
	n, err := r.st.StartTrials(ctx)
	r.must(err)
	if n != 1 {
		t.Fatalf("started %d trials, want 1 (the demo shop is left alone)", n)
	}
	if b := r.billing(); b.Status != billing.Trial || b.DaysLeft != 30 {
		t.Fatalf("after a first start with demo periods: %+v, want the full 30 day trial", b)
	}
	if n, _ := r.st.StartTrials(ctx); n != 0 {
		t.Fatalf("a second start reset %d trials", n)
	}
}

func TestASuspendedShopGetsNoDailySummary(t *testing.T) {
	r := newBillingRig(t)
	ctx := context.Background()
	r.must(r.st.MakeSuspended(ctx, r.shop))
	before, err := r.st.Messages(ctx, r.shop, 100)
	r.must(err)
	if _, err := r.a.DailySummary(ctx, r.shop, "scheduled"); !errors.Is(err, ErrSuspended) {
		t.Fatalf("daily summary for a suspended shop: %v, want ErrSuspended", err)
	}
	after, err := r.st.Messages(ctx, r.shop, 100)
	r.must(err)
	if len(after) != len(before) {
		t.Fatal("a summary was written for a suspended shop")
	}
	r.must(r.st.MarkPaid(ctx, r.shop, time.Hour))
	if _, err := r.a.DailySummary(ctx, r.shop, "scheduled"); err != nil {
		t.Fatalf("daily summary after paying: %v", err)
	}
}

func TestASuspendedShopsQueuedRemindersWaitAndExpireOnPaying(t *testing.T) {
	r := newBillingRig(t)
	ctx := context.Background()
	cust, err := r.st.CreateCustomer(ctx, r.shop, "Kamla Devi", []string{})
	r.must(err)
	r.must(r.st.SetCustomersPhone(ctx, r.shop, "919800000003"))
	_, err = r.st.CreateReminder(ctx, r.shop, cust, 300, "Kamla ji, 300 baaki hai", "approved")
	r.must(err)
	r.must(r.st.MakeSuspended(ctx, r.shop))
	r.sender.setConnected(true)
	if n, err := r.a.FlushReminders(ctx); err != nil || n != 0 {
		t.Fatalf("flush for a suspended shop sent %d (%v)", n, err)
	}
	if len(r.sender.messages()) != 0 {
		t.Fatal("a suspended shop's reminder went out")
	}
	r.must(r.st.MarkPaid(ctx, r.shop, time.Hour))
	if n, err := r.a.FlushReminders(ctx); err != nil || n != 0 {
		t.Fatalf("flush after paying sent %d stale reminders (%v)", n, err)
	}
	if len(r.sender.messages()) != 0 {
		t.Fatal("a reminder from before the suspension went out with an old balance")
	}
	if got := r.reminders(); len(got) != 1 || got[0].Status != "expired" {
		t.Fatalf("reminders %+v, want the one expired", got)
	}

	_, err = r.st.CreateReminder(ctx, r.shop, cust, 300, "Kamla ji, 300 baaki hai", "approved")
	r.must(err)
	r.must(r.st.MarkPaid(ctx, r.shop, time.Hour))
	if n, err := r.a.FlushReminders(ctx); err != nil || n != 1 {
		t.Fatalf("a paying shop that was never suspended sent %d (%v), want its reminder", n, err)
	}
}
