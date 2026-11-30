package agent

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dhananjay6561/kaya-dukaan/internal/db"
	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
	"github.com/dhananjay6561/kaya-dukaan/internal/store"
)

// These tests run the agent against a real Postgres. Point KD_TEST_DB at a server you can create
// databases on, e.g. postgres://t:t@localhost:55432/postgres?sslmode=disable. Each test gets its
// own database, so they never share state.

type fakeSender struct {
	mu        sync.Mutex
	connected bool
	sent      []string // "phone|text"
}

func (f *fakeSender) Connected() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.connected
}

func (f *fakeSender) SendText(_ context.Context, phone, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, phone+"|"+text)
	return nil
}

func (f *fakeSender) setConnected(v bool) {
	f.mu.Lock()
	f.connected = v
	f.mu.Unlock()
}

func (f *fakeSender) messages() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.sent...)
}

type rig struct {
	t      *testing.T
	a      *Agent
	st     *store.Store
	shop   int64
	sender *fakeSender
}

func newRig(t *testing.T) *rig {
	t.Helper()
	admin := os.Getenv("KD_TEST_DB")
	if admin == "" {
		t.Skip("set KD_TEST_DB to run agent integration tests against Postgres")
	}
	ctx := context.Background()
	adminPool, err := pgxpool.New(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("kd_test_%d", rand.Int63())
	if _, err := adminPool.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	url := strings.Replace(admin, "/postgres?", "/"+name+"?", 1)
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = adminPool.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
		adminPool.Close()
	})
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	st := store.New(pool)
	if err := st.SeedDemo(ctx); err != nil {
		t.Fatal(err)
	}
	demo, err := st.DemoShop(ctx)
	if err != nil {
		t.Fatal(err)
	}
	sender := &fakeSender{}
	a := &Agent{Store: st, Fallback: nlu.Rules{}, Sender: sender, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), RateLimit: 1000}
	return &rig{t: t, a: a, st: st, shop: demo.ID, sender: sender}
}

func (r *rig) say(text string) *Reply {
	r.t.Helper()
	rep, err := r.a.Handle(context.Background(), r.shop, Input{Text: text, STTConfidence: -1, Source: "test"})
	if err != nil {
		r.t.Fatalf("%q: %v", text, err)
	}
	return rep
}

func (r *rig) expect(text, want string) *Reply {
	r.t.Helper()
	rep := r.say(text)
	if !strings.Contains(rep.Text, want) {
		r.t.Fatalf("%q\n  got  %q\n  want it to contain %q", text, rep.Text, want)
	}
	return rep
}

func (r *rig) orders() []store.Order {
	r.t.Helper()
	o, err := r.st.Orders(context.Background(), r.shop, 20)
	if err != nil {
		r.t.Fatal(err)
	}
	return o
}

func (r *rig) reminders() []store.Reminder {
	r.t.Helper()
	m, err := r.st.Reminders(context.Background(), r.shop, 20)
	if err != nil {
		r.t.Fatal(err)
	}
	return m
}

// Bug 1: "haan" after "ruk jao" used to finish the order Kaya asked about before the pause.
func TestPausedKayaDoesNotFinishAPendingOrder(t *testing.T) {
	r := newRig(t)
	r.expect("aata ka order bhej do", "ऑर्डर भेजूँ")
	r.expect("ruk jao", "रुक गई")
	r.expect("haan, bhej do", "रुकी हुई")
	if n := len(r.orders()); n != 0 {
		t.Fatalf("a paused Kaya placed %d orders", n)
	}
	r.expect("Sharma ji ne 500 diye", "रुकी हुई")
	r.expect("chalu karo", "वापस")
	r.expect("haan, bhej do", "ऑर्डर पक्का")
	if n := len(r.orders()); n != 1 {
		t.Fatalf("after resuming, the confirmed order should be placed once, got %d", n)
	}
}

// Bug 2: reminders for customers with no number were promised to go "once WhatsApp connects".
func TestRemindersWithoutANumberSaySo(t *testing.T) {
	r := newRig(t)
	r.sender.setConnected(true)
	r.expect("aaj ka hisaab sunao", "याद दिलाऊँ")
	r.expect("haan", "नंबर खाते में नहीं")
	for _, m := range r.reminders() {
		if m.Status != "no_phone" {
			t.Fatalf("reminder for %s has status %s, want no_phone", m.CustomerName, m.Status)
		}
	}
	if len(r.sender.messages()) != 0 {
		t.Fatal("a reminder was sent without a number")
	}
}

// Bug 2: reminders queued while WhatsApp was off were never sent.
func TestQueuedRemindersGoOutOnceWhatsAppConnects(t *testing.T) {
	r := newRig(t)
	if err := r.st.SetCustomersPhone(context.Background(), r.shop, "919800000002"); err != nil {
		t.Fatal(err)
	}
	r.expect("aaj ka hisaab sunao", "याद दिलाऊँ")
	r.expect("haan", "व्हाट्सऐप जुड़ते ही")
	queued := r.reminders()
	if len(queued) == 0 {
		t.Fatal("no reminders queued")
	}
	for _, m := range queued {
		if m.Status != "approved" {
			t.Fatalf("want queued, got %s", m.Status)
		}
	}
	if n, _ := r.a.FlushReminders(context.Background()); n != 0 {
		t.Fatal("reminders went out while WhatsApp was off")
	}
	r.sender.setConnected(true)
	n, err := r.a.FlushReminders(context.Background())
	if err != nil || n != len(queued) {
		t.Fatalf("flush sent %d of %d (%v)", n, len(queued), err)
	}
	for _, m := range r.reminders() {
		if m.Status != "sent" {
			t.Fatalf("reminder for %s still %s after flush", m.CustomerName, m.Status)
		}
	}
	if again, _ := r.a.FlushReminders(context.Background()); again != 0 {
		t.Fatalf("a second flush re-sent %d reminders", again)
	}
}

// Bug 4: undoing an order the distributor already received left them with the order.
func TestUndoingASentOrderTellsTheDistributor(t *testing.T) {
	r := newRig(t)
	if err := r.st.SetDistributorPhone(context.Background(), r.shop, "Gupta Traders", "919800000001"); err != nil {
		t.Fatal(err)
	}
	r.sender.setConnected(true)
	r.expect("aata ka order bhej do", "ऑर्डर भेजूँ")
	r.expect("haan, bhej do", "व्हाट्सऐप पर मिल गया")
	if got := r.sender.messages(); len(got) != 1 || !strings.HasPrefix(got[0], "919800000001|") {
		t.Fatalf("order not delivered: %v", got)
	}
	r.expect("galat hai, hata do", "कैंसल का मैसेज भेज दिया")
	got := r.sender.messages()
	if len(got) != 2 || !strings.Contains(got[1], "cancel") {
		t.Fatalf("distributor was not told: %v", got)
	}
	if o := r.orders(); o[0].Status != "cancelled" {
		t.Fatalf("order status %s, want cancelled", o[0].Status)
	}
}

func TestUndoingASentOrderWhileOfflineAsksTheOwnerToTell(t *testing.T) {
	r := newRig(t)
	if err := r.st.SetDistributorPhone(context.Background(), r.shop, "Gupta Traders", "919800000001"); err != nil {
		t.Fatal(err)
	}
	r.sender.setConnected(true)
	r.expect("aata ka order bhej do", "ऑर्डर भेजूँ")
	r.expect("haan, bhej do", "व्हाट्सऐप पर मिल गया")
	r.sender.setConnected(false)
	r.expect("galat hai, hata do", "उन्हें बता दीजिए")
}

func TestUndoingAnUnsentOrderSendsNothing(t *testing.T) {
	r := newRig(t)
	r.expect("aata ka order bhej do", "ऑर्डर भेजूँ")
	r.expect("haan, bhej do", "ऑर्डर पक्का")
	r.sender.setConnected(true)
	r.expect("galat hai, hata do", "हटा दिया")
	if len(r.sender.messages()) != 0 {
		t.Fatal("a cancel went out for an order nobody received")
	}
}

// Bug 3: messages for one shop must be handled one at a time, each reply right after its message.
func TestOneShopsMessagesNeverInterleave(t *testing.T) {
	r := newRig(t)
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.say("Ramesh bhaiya ne 100 udhaar liya")
		}()
	}
	wg.Wait()
	cust, _ := r.st.Customers(context.Background(), r.shop)
	for _, c := range cust {
		if c.Name == "Ramesh Yadav" && c.Balance != 880+1200 {
			t.Fatalf("balance %d after 12 concurrent entries, want %d", c.Balance, 880+1200)
		}
	}
	msgs, _ := r.st.Messages(context.Background(), r.shop, 100)
	for i := 0; i+1 < len(msgs); i += 2 {
		if msgs[i].Role != "owner" || msgs[i+1].Role != "kaya" {
			t.Fatalf("messages interleaved at %d: %s then %s", i, msgs[i].Role, msgs[i+1].Role)
		}
	}
}

func TestStockStatusAndFollowUp(t *testing.T) {
	r := newRig(t)
	r.expect("2 bori cheeni bik gayi", "स्टॉक खत्म हो गया")
	r.expect("nahi", "कैंसल")
	r.expect("aate ki kitni bori bachi hai?", "Aata का स्टॉक कम है")
	r.expect("nahi", "कैंसल")
	r.expect("aur cheeni?", "Cheeni का स्टॉक खत्म हो गया है")
	r.expect("galat hai, hata do", "हटा दिया")
	r.expect("cheeni kitni bachi hai", "Cheeni का स्टॉक कम है, सिर्फ़ 2")
}

func TestCreditUndoAndBalance(t *testing.T) {
	r := newRig(t)
	r.expect("Ramesh bhaiya ne do kilo chawal aur ek tel liya, 260 udhaar likh do", "₹1,140")
	r.expect("galat hai, hata do", "हटा दिया")
	r.expect("Ramesh bhaiya ka kitna baaki hai?", "₹880")
	r.expect("galat hai, hata do", "हटाने को कुछ नहीं")
}

func TestControlWordsKeepTheOpenQuestion(t *testing.T) {
	r := newRig(t)
	r.expect("Kamla didi ne 300 ka udhaar liya", "नया खाता खोलूँ")
	r.expect("status batao", "काम")
	r.expect("haan", "Kamla didi के खाते में ₹300")
}

func TestABareYesWithNothingToConfirm(t *testing.T) {
	r := newRig(t)
	r.expect("haan", "किस बात के लिए")
	r.expect("ok", "किस बात के लिए")
}

func TestFollowUpLooksPastYesAndNo(t *testing.T) {
	r := newRig(t)
	r.expect("Sharma ji ka kitna baaki hai?", "₹1,750")
	r.expect("haan", "किस बात के लिए")
	r.expect("aur Fatima didi ka?", "Fatima didi का ₹180 बाकी है")
}
