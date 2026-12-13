package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/wa"
)

// linkedWA is a connected WhatsApp that keeps what the summary sends. With failVoice a voice note
// fails before its text goes, as an upload error does; with down it is not connected.
type linkedWA struct {
	mu        sync.Mutex
	failVoice bool
	down      bool
	texts     map[string][]string
	voices    int
}

func (f *linkedWA) Status() wa.Status                                { return wa.Status{State: "connected"} }
func (f *linkedWA) Fresh(context.Context) error                      { return nil }
func (f *linkedWA) PairCode(context.Context, string) (string, error) { return "", nil }
func (f *linkedWA) Connected() bool                                  { return !f.down }

func (f *linkedWA) SendVoice(_ context.Context, phone string, out *wa.Outgoing) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(out.Voice) > 0 {
		if f.failVoice {
			return errors.New("upload failed")
		}
		f.voices++
	}
	if f.texts == nil {
		f.texts = map[string][]string{}
	}
	f.texts[phone] = append(f.texts[phone], out.Text)
	return nil
}

func (f *linkedWA) sent(phone string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.texts[phone])
}

func (h *hub) summaries(at string, speak func(context.Context, string) ([]byte, uint32)) *summaries {
	if speak == nil {
		speak = func(context.Context, string) ([]byte, uint32) { return nil, 0 }
	}
	return &summaries{srv: h.srv, ag: h.ag, st: h.st, log: h.ag.Log, at: at, speak: speak}
}

// backdate makes every shop so far older than today's summary time.
func (h *hub) backdate() {
	h.t.Helper()
	if _, err := h.pool.Exec(context.Background(), `UPDATE shops SET created_at = now() - interval '2 days'`); err != nil {
		h.t.Fatal(err)
	}
}

func (h *hub) scheduled(shopID int64) int {
	h.t.Helper()
	var n int
	if err := h.pool.QueryRow(context.Background(), `SELECT count(*) FROM messages WHERE shop_id = $1 AND source = 'scheduled'`, shopID).Scan(&n); err != nil {
		h.t.Fatal(err)
	}
	return n
}

func TestTheSummaryCatchesUpLaterThatDayAndGoesOnce(t *testing.T) {
	h := newHub(t)
	link := &linkedWA{}
	h.srv.WA = link
	a := h.openShop(ownerA, "Shree Ganesh Kirana")
	b := h.openShop(ownerB, "Balaji Stores")
	h.backdate()
	const late = "919855550056"
	c := h.openShop(late, "Naya Kirana")
	ctx := context.Background()

	now := time.Now().In(ist)
	morning := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 30, 0, ist)
	h.summaries("23:59", nil).run(ctx, morning)
	if link.sent(ownerA)+link.sent(ownerB) != 0 {
		t.Fatal("a summary went out before its time")
	}

	h.summaries("00:00", nil).run(ctx, now)
	if link.sent(ownerA) != 1 || link.sent(ownerB) != 1 || h.scheduled(a) != 1 || h.scheduled(b) != 1 {
		t.Fatalf("well after the minute: WhatsApp %d and %d, dashboard %d and %d; want each shop caught up once",
			link.sent(ownerA), link.sent(ownerB), h.scheduled(a), h.scheduled(b))
	}
	if link.sent(late) != 0 || h.scheduled(c) != 0 {
		t.Fatal("a shop made after today's summary time got today's summary at once")
	}

	h.summaries("00:00", nil).run(ctx, now.Add(time.Minute))
	if link.sent(ownerA) != 1 || h.scheduled(a) != 1 {
		t.Fatalf("a restart sent the day's summary again: %d", link.sent(ownerA))
	}
}

func TestTheSummaryTextGoesWhenItsVoiceNoteFails(t *testing.T) {
	h := newHub(t)
	link := &linkedWA{failVoice: true}
	h.srv.WA = link
	h.openShop(ownerA, "Shree Ganesh Kirana")
	h.backdate()
	h.summaries("00:00", func(context.Context, string) ([]byte, uint32) { return []byte("OggS"), 2 }).run(context.Background(), time.Now())
	if link.sent(ownerA) != 1 {
		t.Fatalf("the voice note failed and the owner got %d summary texts, want 1", link.sent(ownerA))
	}
}

func TestASlowVoiceDoesNotHoldEveryShopsSummary(t *testing.T) {
	h := newHub(t)
	link := &linkedWA{}
	h.srv.WA = link
	ctx := context.Background()
	const shops = 32
	var phones []string
	for i := 0; i < shops; i++ {
		phone := fmt.Sprintf("9198000001%02d", i)
		shop, err := h.st.CreateShop(ctx, phone)
		if err != nil {
			t.Fatal(err)
		}
		if err := h.st.FinishOnboarding(ctx, shop.ID, fmt.Sprint("Kirana ", i), "", "hi"); err != nil {
			t.Fatal(err)
		}
		phones = append(phones, phone)
	}
	h.backdate()
	const speech = 300 * time.Millisecond
	var mu sync.Mutex
	speaking, most := 0, 0
	slow := func(context.Context, string) ([]byte, uint32) {
		mu.Lock()
		speaking++
		most = max(most, speaking)
		mu.Unlock()
		time.Sleep(speech)
		mu.Lock()
		speaking--
		mu.Unlock()
		return []byte("OggS"), 2
	}
	start := time.Now()
	h.summaries("00:00", slow).run(ctx, time.Now())
	took := time.Since(start)
	for _, p := range phones {
		if link.sent(p) != 1 {
			t.Fatalf("%s got %d summaries", p, link.sent(p))
		}
	}
	if took > shops*speech*2/3 {
		t.Fatalf("%d shops with %s of speech each took %s; one shop at a time takes %s", shops, speech, took, shops*speech)
	}
	if most > summaryVoices || most < 2 {
		t.Fatalf("%d voice notes were spoken at once, want between 2 and %d so ElevenLabs' limit on requests in flight is kept", most, summaryVoices)
	}
}

func TestASummaryWhatsAppCannotTakeIsLogged(t *testing.T) {
	h := newHub(t)
	var out bytes.Buffer
	h.ag.Log = slog.New(slog.NewTextHandler(&out, nil))
	h.srv.WA = &linkedWA{down: true}
	a := h.openShop(ownerA, "Shree Ganesh Kirana")
	h.backdate()
	h.summaries("00:00", nil).run(context.Background(), time.Now())
	if h.scheduled(a) != 1 {
		t.Fatalf("the dashboard got %d summaries", h.scheduled(a))
	}
	if !strings.Contains(out.String(), "whatsapp is not connected") {
		t.Fatalf("a summary that never reached WhatsApp was not logged:\n%s", out.String())
	}
}
