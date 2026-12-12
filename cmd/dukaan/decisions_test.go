package main

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/dhananjay6561/kaya-dukaan/internal/agent"
	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
	"github.com/dhananjay6561/kaya-dukaan/internal/web"
)

func TestANumberNoShopWroteToLatelyOpensItsOwnShop(t *testing.T) {
	h := newHub(t)
	a := h.openShop(ownerA, "Shree Ganesh Kirana")
	h.savedOnly(a, "customer", "Ramesh Yadav", ramesh, 880)
	h.wrote(a, "customer", h.savedOnly(a, "customer", "Kamla", "919800000009", 300), "31 days")
	before := h.shops()
	for _, phone := range []string{ramesh, "919800000009"} {
		got := h.expect(phone, "namaste", "मैं काया हूँ")
		if strings.Contains(got, "Shree Ganesh") {
			t.Fatalf("the onboarding greeting named a shop: %q", got)
		}
	}
	if n := h.shops(); n != before+2 {
		t.Fatalf("both numbers should start their own shops: %d shops, want %d", n, before+2)
	}
	if len(h.wa.to(ownerA)) != 0 || len(h.fromContacts(a)) != 0 {
		t.Fatal("a shop that has not written in 30 days got the message")
	}
}

// restarted is a second agent on the same database, as after the app restarts.
func (h *hub) restarted() *hub {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ag := &agent.Agent{Store: h.st, Fallback: nlu.Rules{}, Log: log, RateLimit: 1000, Sender: h.wa}
	return &hub{t: h.t, pool: h.pool, st: h.st, ag: ag, srv: &web.Server{Store: h.st, Agent: ag, Log: log}, wa: h.wa}
}

func TestTheWhichShopQuestionAndDailyAnswerSurviveARestart(t *testing.T) {
	h := newHub(t)
	a := h.openShop(ownerA, "Shree Ganesh Kirana")
	b := h.openShop(ownerB, "Balaji Stores")
	h.wrote(a, "customer", h.saved(a, "customer", "Ramesh Yadav", ramesh, 880), "9 days")
	h.saved(b, "customer", "Ramesh", ramesh, 150)

	h.expect(ramesh, "mera hisaab bhejo", "kis dukaan ke liye")
	h = h.restarted()
	h.expect(ramesh, "2", "*Balaji Stores* ko bhej diya")
	if told := h.wa.to(ownerB); len(told) != 1 || !strings.Contains(told[0], "> mera hisaab bhejo") {
		t.Fatalf("the message held before the restart should reach shop B: %q", told)
	}
	var left bool
	if err := h.pool.QueryRow(context.Background(), `SELECT expires_at > now() + interval '23 hours' FROM contact_state WHERE phone = $1 AND key = 'pick'`, ramesh).Scan(&left); err != nil || !left {
		t.Fatalf("the pick should be kept for a day: %v (%v)", left, err)
	}
	h = h.restarted()
	if got := h.send(ramesh, "kal aaunga"); got != "" {
		t.Fatalf("after a restart the pick is remembered and the daily answer was already sent, got %q", got)
	}
	if told := h.wa.to(ownerB); len(told) != 2 || !strings.Contains(told[1], "kal aaunga") {
		t.Fatalf("the next message should go to the picked shop after a restart: %q", told)
	}
}

func TestTheOwnerIsToldWhichReplyWentBack(t *testing.T) {
	h := newHub(t)
	shop := h.openShop(ownerA, "Shree Ganesh Kirana")
	h.saved(shop, "customer", "Ramesh Yadav", ramesh, 880)
	reply := h.expect(ramesh, "kal tak de dunga", "Ye message *Shree Ganesh Kirana* ki taraf se tha")
	h.send(ramesh, "aur kuch?")
	told := h.wa.to(ownerA)
	if len(told) != 2 || !strings.Contains(told[0], "काया ने उन्हें ये जवाब भेजा:\n> "+reply) {
		t.Fatalf("the owner should see the reply that went back: %q", told)
	}
	if strings.Contains(told[1], "जवाब भेजा") {
		t.Fatalf("no reply went back the second time, so none is reported: %q", told[1])
	}
}

func TestAReplyUnlocksTheKhataLinesButStopAndWrongNumberDoNot(t *testing.T) {
	remind := func(h *hub) string {
		h.t.Helper()
		h.expect(ownerA, "Ramesh ko yaad dilao", "याद दिलाऊँ", "(…0002)")
		h.expect(ownerA, "haan", "याद दिला दिया")
		got := h.wa.to(ramesh)
		return got[len(got)-1]
	}

	h := newHub(t)
	shop := h.openShop(ownerA, "Shree Ganesh Kirana")
	h.saved(shop, "customer", "Ramesh Yadav", ramesh, 880)
	h.send(ramesh, "wrong number")
	if told := h.wa.to(ownerA); len(told) != 1 || !strings.Contains(told[0], "Ramesh Yadav कहते हैं ये गलत नंबर है") {
		t.Fatalf("the owner should hear it is the wrong number: %q", told)
	}
	if got := remind(h); strings.Contains(got, "Haal ka hisaab") || strings.Contains(got, "₹880\n") {
		t.Fatalf("a wrong-number reply must not unlock the khata lines:\n%s", got)
	}
	h.send(ramesh, "STOP")
	h.send(ramesh, "kal tak de dunga")
	h.send(ramesh, "START")
	if got := remind(h); !strings.Contains(got, "Haal ka hisaab") || !strings.Contains(got, "udhaar ₹880") {
		t.Fatalf("after a real reply the reminder should carry the khata lines:\n%s", got)
	}

}
