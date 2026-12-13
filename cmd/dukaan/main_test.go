package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/dhananjay6561/kaya-dukaan/internal/agent"
	"github.com/dhananjay6561/kaya-dukaan/internal/billing"
	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
	"github.com/dhananjay6561/kaya-dukaan/internal/groq"
	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
	"github.com/dhananjay6561/kaya-dukaan/internal/store"
	"github.com/dhananjay6561/kaya-dukaan/internal/wa"
	"github.com/dhananjay6561/kaya-dukaan/internal/web"
)

func TestASuspendedShopsVoiceNoteCostsNothing(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	var groqCalls atomic.Int32
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		groqCalls.Add(1)
		http.Error(w, "should not be called", http.StatusInternalServerError)
	}))
	defer fake.Close()
	old := groq.BaseURL
	groq.BaseURL = fake.URL
	defer func() { groq.BaseURL = old }()

	st := store.New(pool)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ag := &agent.Agent{Store: st, Fallback: nlu.Rules{}, Log: log}
	srv := &web.Server{Store: st, Agent: ag, Log: log, Groq: groq.New("test-key", "whisper-large-v3-turbo", "test-model")}
	ag.Parser = nlu.LLM{Client: srv.Groq}

	shop, err := st.CreateShop(ctx, "919800000055")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.FinishOnboarding(ctx, shop.ID, "Naya Kirana", "", "hi"); err != nil {
		t.Fatal(err)
	}
	if err := st.MakeSuspended(ctx, shop.ID); err != nil {
		t.Fatal(err)
	}

	burst := []wa.Incoming{{Phone: "919800000055", Audio: []byte("OggS fake voice note"), AudioMime: "audio/ogg"}}
	for i := 0; i < 49; i++ {
		burst = append(burst, wa.Incoming{Phone: "919800000055", Text: "Kamla didi ne 300 ka udhaar liya"})
	}
	replies := 0
	for _, in := range burst {
		out, err := handleWhatsApp(ctx, srv, ag, st, "", in)
		if err != nil {
			t.Fatal(err)
		}
		if out == nil {
			continue
		}
		replies++
		if out.Text != "सर्विस अभी बंद है। दोबारा चालू करने के लिए एडमिन से संपर्क करें।" {
			t.Fatalf("reply %q, want only the off line", out.Text)
		}
		if out.Voice != nil {
			t.Fatal("the off line was spoken")
		}
	}
	if replies != 1 {
		t.Fatalf("50 messages got %d off lines, want 1 and silence after", replies)
	}
	var owner, kaya int
	var first string
	if err := pool.QueryRow(ctx, `
SELECT count(*) FILTER (WHERE role = 'owner'), count(*) FILTER (WHERE role = 'kaya'),
       COALESCE((SELECT text FROM messages WHERE shop_id = $1 AND role = 'owner' ORDER BY id LIMIT 1), '')
FROM messages WHERE shop_id = $1`, shop.ID).Scan(&owner, &kaya, &first); err != nil {
		t.Fatal(err)
	}
	if owner != 20 || kaya != 1 || first != "🎙️" {
		t.Fatalf("chat kept %d owner messages (first %q) and %d replies, want 20 within the rate limit starting with the voice note, and 1 reply", owner, first, kaya)
	}
	if n := groqCalls.Load(); n != 0 {
		t.Fatalf("groq was called %d times for a suspended shop", n)
	}
	var audio int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audio`).Scan(&audio); err != nil {
		t.Fatal(err)
	}
	if audio != 0 {
		t.Fatalf("%d voice notes were saved for a suspended shop", audio)
	}
}

func TestClockHHMM(t *testing.T) {
	for in, want := range map[string]struct {
		at string
		ok bool
	}{
		"21:00": {"21:00", true},
		"9:00":  {"09:00", true},
		" 8:30": {"08:30", true},
		"9pm":   {"21:00", false},
		"":      {"21:00", false},
	} {
		if at, ok := clockHHMM(in); at != want.at || ok != want.ok {
			t.Errorf("%q: got %q %v, want %q %v", in, at, ok, want.at, want.ok)
		}
	}
}

func TestAnExampleFilePlaceholderCountsAsUnset(t *testing.T) {
	t.Setenv("KD_TEST_SETTING", "your_groq_api_key")
	if got := env("KD_TEST_SETTING", ""); got != "" {
		t.Fatalf("placeholder read as %q; a copied .env.example would turn Groq on with a fake key", got)
	}
	t.Setenv("KD_TEST_SETTING", "  gsk_test  ")
	if got := env("KD_TEST_SETTING", ""); got != "gsk_test" {
		t.Fatalf("a real value read as %q", got)
	}
	t.Setenv("KD_TEST_SETTING", " ")
	if got := env("KD_TEST_SETTING", "21:00"); got != "21:00" {
		t.Fatalf("a blank value read as %q, want the default", got)
	}
}

func TestAnUnknownSecuritySwitchStopsTheStart(t *testing.T) {
	for _, c := range []struct {
		value string
		on    bool
		ok    bool
	}{
		{"", false, true},
		{"open", false, true},
		{"required", true, true},
		{"Required", true, true},
		{" REQUIRED ", true, true},
		{"yes", false, false},
		{"closed", false, false},
		{"requird", false, false},
	} {
		t.Setenv("WEB_LOGIN", c.value)
		on, err := switchSetting("WEB_LOGIN", "open", "required")
		if on != c.on || (err == nil) != c.ok {
			t.Errorf("WEB_LOGIN=%q: on %v, err %v; want on %v, ok %v", c.value, on, err, c.on, c.ok)
		}
	}
	t.Setenv("WHATSAPP_SIGNUP", "closed")
	if on, err := switchSetting("WHATSAPP_SIGNUP", "open", "code"); err == nil || on {
		t.Fatalf("WHATSAPP_SIGNUP=closed ran with code %v (err %v); it must stop the start", on, err)
	}
}

func TestABadBillingPeriodIsLogged(t *testing.T) {
	for value, bad := range map[string]bool{"forever": true, "-5d": true, "0": true, "30d": false, "10m": false, "": false} {
		var out bytes.Buffer
		log := slog.New(slog.NewTextHandler(&out, nil))
		t.Setenv("GRACE_PERIOD", value)
		got := period(log, "GRACE_PERIOD", billing.DefaultGrace)
		warned := strings.Contains(out.String(), "level=WARN") && strings.Contains(out.String(), "GRACE_PERIOD")
		if warned != bad {
			t.Errorf("GRACE_PERIOD=%q: warned %v, want %v:\n%s", value, warned, bad, out.String())
		}
		if bad && got != billing.DefaultGrace {
			t.Errorf("GRACE_PERIOD=%q gave %s, want the default", value, got)
		}
	}
}
