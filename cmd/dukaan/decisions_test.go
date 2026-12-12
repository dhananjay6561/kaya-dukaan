package main

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/dhananjay6561/kaya-dukaan/internal/agent"
	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
	"github.com/dhananjay6561/kaya-dukaan/internal/wa"
	"github.com/dhananjay6561/kaya-dukaan/internal/web"
)

func TestAContactStillReachesItsShopWhenSignUpIsClosed(t *testing.T) {
	h := newCodeHub(t)
	shop := h.openShopByCode(ownerA, "Shree Ganesh Kirana")
	h.saved(shop, "customer", "Ramesh Yadav", ramesh, 880)
	h.savedOnly(shop, "customer", "Kamla", "919800000009", 300)
	h.expect(ramesh, "kal tak de dunga", "Ye message *Shree Ganesh Kirana* ki taraf se tha")
	if told := h.wa.to(ownerA); len(told) != 1 || !strings.Contains(told[0], "> kal tak de dunga") {
		t.Fatalf("a contact's reply should reach the owner even with sign-up closed: %q", told)
	}
	h.expect("919800000009", "namaste", "सिर्फ़ रजिस्टर्ड दुकानों के लिए")
	if s, _ := h.whoIs(ramesh); s != nil {
		t.Fatal("the contact became a member")
	}
}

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
	h.send(ramesh, "STOP")
	h.send(ramesh, "START")
	if got := remind(h); strings.Contains(got, "Haal ka hisaab") {
		t.Fatalf("a STOP and a START alone must keep the khata lines locked:\n%s", got)
	}
	h.send(ramesh, "wrong number")
	if told := h.wa.to(ownerA); len(told) != 3 || !strings.Contains(told[2], "Ramesh Yadav कहते हैं ये गलत नंबर है") {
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

// openQuestion makes ramesh a contact of both shops, with the which-shop question open and
// "mera hisaab bhejo" held.
func (h *hub) openQuestion() (a, aCustomer int64) {
	h.t.Helper()
	a = h.openShop(ownerA, "Shree Ganesh Kirana")
	b := h.openShop(ownerB, "Balaji Stores")
	aCustomer = h.saved(a, "customer", "Ramesh Yadav", ramesh, 880)
	h.wrote(a, "customer", aCustomer, "9 days")
	h.saved(b, "customer", "Ramesh", ramesh, 150)
	h.expect(ramesh, "mera hisaab bhejo", "1. Shree Ganesh Kirana\n2. Balaji Stores")
	return a, aCustomer
}

func TestHeldMessagesReachTheShopThatBecameTheOnlyRecentOne(t *testing.T) {
	h := newHub(t)
	a, cust := h.openQuestion()
	h.wrote(a, "customer", cust, "1 hour")
	h.expect(ramesh, "1", "*Shree Ganesh Kirana* ko bhej diya")
	if told := h.wa.to(ownerA); len(told) != 1 || !strings.Contains(told[0], "> mera hisaab bhejo") {
		t.Fatalf("shop A's owner should get the held text: %q", told)
	}

	h2 := newHub(t)
	a2, cust2 := h2.openQuestion()
	h2.wrote(a2, "customer", cust2, "1 hour")
	got := h2.expect(ramesh, "kal shaam ko aaunga", "Ye message *Shree Ganesh Kirana* ki taraf se tha")
	if strings.Contains(got, "kis dukaan") {
		t.Fatalf("with one recent shop the message goes there: %q", got)
	}
	told := h2.wa.to(ownerA)
	if len(told) != 2 || !strings.Contains(told[0], "> mera hisaab bhejo") || !strings.Contains(told[1], "> kal shaam ko aaunga") {
		t.Fatalf("the held text then the new message should reach shop A: %q", told)
	}
	var left int
	if err := h2.pool.QueryRow(context.Background(), `SELECT count(*) FROM contact_state WHERE key = 'ask'`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("the question should be closed once its messages are delivered: %d (%v)", left, err)
	}
}

func TestHeldMessagesSurviveAChangedShopList(t *testing.T) {
	h := newHub(t)
	h.openQuestion()
	c := h.openShop("919866660078", "Third Kirana")
	h.saved(c, "customer", "Ramesh C", ramesh, 50)
	h.expect(ramesh, "aur doodh bhi", "Third Kirana")
	h.expect(ramesh, "Shree Ganesh Kirana", "*Shree Ganesh Kirana* ko bhej diya")
	told := h.wa.to(ownerA)
	if len(told) != 2 || !strings.Contains(told[0], "> mera hisaab bhejo") || !strings.Contains(told[1], "> aur doodh bhi") {
		t.Fatalf("messages held before the list changed should still arrive: %q", told)
	}
}

func TestAPickWithNothingHeldClaimsNoForward(t *testing.T) {
	h := newHub(t)
	h.openQuestion()
	if _, err := h.pool.Exec(context.Background(), `UPDATE contact_state SET value = jsonb_set(value, '{held}', '[]') WHERE key = 'ask'`); err != nil {
		t.Fatal(err)
	}
	if got := h.send(ramesh, "1"); strings.Contains(got, "bhej diya") {
		t.Fatalf("nothing was passed on, so nothing may be claimed: %q", got)
	}
	if len(h.wa.to(ownerA)) != 0 {
		t.Fatal("a bare pick reached the owner")
	}
}

func TestConcurrentPicksDeliverHeldMessagesOnce(t *testing.T) {
	h := newHub(t)
	h.openQuestion()
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := handleWhatsApp(context.Background(), h.srv, h.ag, h.st, "", wa.Incoming{Phone: ramesh, Text: "1"}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	held := 0
	for _, m := range h.wa.to(ownerA) {
		if strings.Contains(m, "> mera hisaab bhejo") {
			held++
		}
	}
	if held != 1 {
		t.Fatalf("the held message reached the owner %d times, want once", held)
	}
}

func TestALongContactMessageIsMarkedAsCut(t *testing.T) {
	h := newHub(t)
	shop := h.openShop(ownerA, "Shree Ganesh Kirana")
	h.saved(shop, "customer", "Ramesh Yadav", ramesh, 880)
	h.send(ramesh, strings.Repeat("kal dunga ", 70)+"AAKHRI")
	told := h.wa.to(ownerA)
	if len(told) != 1 || !strings.Contains(told[0], "(मैसेज लंबा था, ऊपर सिर्फ़ पहले 600 अक्षर हैं।)") || !strings.Contains(told[0], " …\n") || strings.Contains(told[0], "AAKHRI") {
		t.Fatalf("a cut message should say so in the owner's copy: %q", told)
	}
	if kept := h.fromContacts(shop); len(kept) != 1 || !strings.HasSuffix(kept[0].Text, " …") {
		t.Fatalf("the chat should show the cut too: %+v", kept)
	}
}
