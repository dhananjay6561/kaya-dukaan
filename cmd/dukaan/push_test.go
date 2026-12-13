package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/agent"
	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
	"github.com/dhananjay6561/kaya-dukaan/internal/push"
	"github.com/dhananjay6561/kaya-dukaan/internal/store"
	"github.com/dhananjay6561/kaya-dukaan/internal/wa"
	"github.com/dhananjay6561/kaya-dukaan/internal/web"
)

type phones struct {
	mu   sync.Mutex
	got  []push.Message
	sent chan struct{}
}

func (p *phones) Send(_ context.Context, m push.Message) error {
	p.mu.Lock()
	p.got = append(p.got, m)
	p.mu.Unlock()
	p.sent <- struct{}{}
	return nil
}

func TestPushIsOffWithoutFirebaseSettings(t *testing.T) {
	t.Setenv("FCM_CREDENTIALS_FILE", "")
	t.Setenv("FCM_PROJECT_ID", "")
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	p := newPusher(context.Background(), nil, log)
	if p != nil {
		t.Fatal("push is on with no settings")
	}
	if summaryByPush(context.Background(), p, 1, &agent.Reply{}) {
		t.Fatal("a notification was queued with push off")
	}
	t.Setenv("FCM_CREDENTIALS_FILE", t.TempDir()+"/missing.json")
	if newPusher(context.Background(), nil, log) != nil {
		t.Fatal("push is on with a key file that is not there")
	}
}

// summaryWA is Kaya's WhatsApp as the daily summary uses it, keeping what it sent.
type summaryWA struct {
	mu   sync.Mutex
	sent []string
}

func (w *summaryWA) Status() wa.Status                                { return wa.Status{State: "connected"} }
func (w *summaryWA) Fresh(context.Context) error                      { return nil }
func (w *summaryWA) PairCode(context.Context, string) (string, error) { return "", nil }
func (w *summaryWA) Connected() bool                                  { return true }
func (w *summaryWA) SendVoice(_ context.Context, phone string, out *wa.Outgoing) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.sent = append(w.sent, phone+": "+out.Text)
	return nil
}

func (w *summaryWA) count() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.sent)
}

func TestTheSummaryGoesToWhatsAppAndAlsoToTheOwnersApp(t *testing.T) {
	ctx := context.Background()
	st := store.New(dbtest.New(t))
	if err := st.SeedDemo(ctx); err != nil {
		t.Fatal(err)
	}
	demo, err := st.DemoShop(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AttachPhone(ctx, demo.ID, "919800000001"); err != nil {
		t.Fatal(err)
	}
	shop, err := st.Shop(ctx, demo.ID)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ag := &agent.Agent{Store: st, Fallback: nlu.Rules{}, Log: log}
	reply, err := ag.DailySummary(ctx, demo.ID, "scheduled")
	if err != nil {
		t.Fatal(err)
	}
	whatsapp := &summaryWA{}
	srv := &web.Server{Store: st, WA: whatsapp, Log: log}
	ph := &phones{sent: make(chan struct{}, 4)}
	p := push.New(ph, st, log)
	run, stop := context.WithCancel(ctx)
	defer stop()
	go p.Run(run)

	sendOnce(ctx, srv, ag, st, nil, log, *shop, 1)
	if whatsapp.count() != 1 {
		t.Fatalf("with push off WhatsApp got %d summaries, want 1", whatsapp.count())
	}
	sendOnce(ctx, srv, ag, st, p, log, *shop, 2)
	if whatsapp.count() != 2 {
		t.Fatalf("with no phone signed in WhatsApp got %d summaries, want 2", whatsapp.count())
	}

	owner, err := st.Owner(ctx, demo.ID)
	if err != nil {
		t.Fatal(err)
	}
	sid, err := st.CreateSession(ctx, demo.ID, owner.ID, "h1", "app", "", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SavePushToken(ctx, demo.ID, sid, "owner-phone", "android"); err != nil {
		t.Fatal(err)
	}
	sendOnce(ctx, srv, ag, st, p, log, *shop, 3)
	if whatsapp.count() != 3 {
		t.Fatalf("the owner has the app and WhatsApp got %d summaries, want 3", whatsapp.count())
	}
	select {
	case <-ph.sent:
	case <-time.After(5 * time.Second):
		t.Fatal("no notification to the owner's app")
	}
	got := ph.got[0]
	want := "आज का हिसाब तैयार है। ⏰ कुछ ग्राहकों का उधार 14 दिन से बाकी है।"
	if s := reply.Card.Data.(*store.DaySummary); len(s.Overdue) == 0 {
		want = "आज का हिसाब तैयार है। देखने के लिए खोलिए।"
	}
	if got.Token != "owner-phone" || got.Body != want || got.Title != "📒 आज का हिसाब" || got.Data["screen"] != "home" {
		t.Fatalf("sent %+v, want body %q", got, want)
	}

	if err := st.EndSession(ctx, demo.ID, owner.ID, sid); err != nil {
		t.Fatal(err)
	}
	if summaryByPush(ctx, p, demo.ID, reply) {
		t.Fatal("a signed-out phone is still notified")
	}
	select {
	case <-ph.sent:
		t.Fatal("a notification went out with push off or no phone")
	case <-time.After(200 * time.Millisecond):
	}
}

func TestAFullPushQueueNeverHoldsUpTheSummaries(t *testing.T) {
	ctx := context.Background()
	st := store.New(dbtest.New(t))
	if err := st.SeedDemo(ctx); err != nil {
		t.Fatal(err)
	}
	demo, err := st.DemoShop(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AttachPhone(ctx, demo.ID, "919800000001"); err != nil {
		t.Fatal(err)
	}
	shop, err := st.Shop(ctx, demo.ID)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := st.Owner(ctx, demo.ID)
	if err != nil {
		t.Fatal(err)
	}
	sid, err := st.CreateSession(ctx, demo.ID, owner.ID, "h1", "app", "", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SavePushToken(ctx, demo.ID, sid, "owner-phone", "android"); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ag := &agent.Agent{Store: st, Fallback: nlu.Rules{}, Log: log}
	whatsapp := &summaryWA{}
	srv := &web.Server{Store: st, WA: whatsapp, Log: log}
	ph := &phones{sent: make(chan struct{}, 8)}
	p := push.New(ph, st, log)
	for i := int64(1); p.Notify(-i, push.HelperEntry); i++ {
	}

	start := time.Now()
	for day := range 3 {
		sendOnce(ctx, srv, ag, st, p, log, *shop, 4+day)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("a full push queue held up the summary loop for %v", took)
	}
	if whatsapp.count() != 3 {
		t.Fatalf("WhatsApp got %d summaries, want 3", whatsapp.count())
	}

	run, stop := context.WithCancel(ctx)
	defer stop()
	go p.Run(run)
	select {
	case <-ph.sent:
	case <-time.After(10 * time.Second):
		t.Fatal("the summary that waited for room never reached the owner's app")
	}
}

// sendOnce sends the shop's summary for its own made-up day, since a day's summary goes only once.
func sendOnce(ctx context.Context, srv *web.Server, ag *agent.Agent, st *store.Store, p *push.Pusher, log *slog.Logger, shop store.Shop, day int) {
	s := &summaries{srv: srv, ag: ag, st: st, log: log, pusher: p, speak: func(context.Context, string) ([]byte, uint32) { return nil, 0 }}
	s.sendSummary(ctx, []store.Shop{shop}, fmt.Sprintf("2026-01-%02d", day), make(chan struct{}, 1))
}
