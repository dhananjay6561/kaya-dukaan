package main

import (
	"context"
	"io"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dhananjay6561/kaya-dukaan/internal/agent"
	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
	"github.com/dhananjay6561/kaya-dukaan/internal/store"
	"github.com/dhananjay6561/kaya-dukaan/internal/wa"
	"github.com/dhananjay6561/kaya-dukaan/internal/web"
)

const (
	ownerA  = "919811110001"
	ownerB  = "919822220002"
	helperA = "919833330012"
	helper2 = "919844440034"
)

type sentTexts struct {
	mu   sync.Mutex
	sent []string
}

func (s *sentTexts) Connected() bool { return true }

func (s *sentTexts) SendText(_ context.Context, phone, text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent = append(s.sent, phone+"|"+text)
	return nil
}

func (s *sentTexts) to(phone string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, m := range s.sent {
		if p, text, _ := strings.Cut(m, "|"); p == phone {
			out = append(out, text)
		}
	}
	return out
}

type hub struct {
	t    *testing.T
	pool *pgxpool.Pool
	st   *store.Store
	ag   *agent.Agent
	srv  *web.Server
	wa   *sentTexts
}

func newHub(t *testing.T) *hub {
	t.Helper()
	pool := dbtest.New(t)
	st := store.New(pool)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	sender := &sentTexts{}
	ag := &agent.Agent{Store: st, Fallback: nlu.Rules{}, Log: log, RateLimit: 1000, Sender: sender}
	return &hub{t: t, pool: pool, st: st, ag: ag, srv: &web.Server{Store: st, Agent: ag, Log: log}, wa: sender}
}

// send is one WhatsApp message to the Kaya number, and her reply ("" for silence).
func (h *hub) send(phone, text string) string {
	h.t.Helper()
	out, err := handleWhatsApp(context.Background(), h.srv, h.ag, h.st, "", wa.Incoming{Phone: phone, Text: text})
	if err != nil {
		h.t.Fatalf("%s: %q: %v", phone, text, err)
	}
	if out == nil {
		return ""
	}
	return out.Text
}

func (h *hub) expect(phone, text string, want ...string) string {
	h.t.Helper()
	got := h.send(phone, text)
	for _, w := range want {
		if !strings.Contains(got, w) {
			h.t.Fatalf("%s: %q\n  got  %q\n  want it to contain %q", phone, text, got, w)
		}
	}
	return got
}

// openShop sets up a shop on WhatsApp the way an owner does, and returns it.
func (h *hub) openShop(phone, name string) int64 {
	h.t.Helper()
	h.send(phone, "namaste")
	h.send(phone, name)
	h.expect(phone, "Sharma ji", "Sharma ji")
	shop, m, err := h.st.MemberByPhone(context.Background(), phone)
	if err != nil || shop == nil || !shop.Onboarded || !m.IsOwner() {
		h.t.Fatalf("%s after setup: %+v as %+v (err %v)", phone, shop, m, err)
	}
	return shop.ID
}

var codeRe = regexp.MustCompile(`\b\d{6}\b`)

func (h *hub) code(owner string) string {
	h.t.Helper()
	reply := h.expect(owner, "Helper add karo", "हेल्पर के फ़ोन से")
	code := codeRe.FindString(reply)
	if code == "" {
		h.t.Fatalf("no 6-digit code in %q", reply)
	}
	return code
}

func (h *hub) addHelper(owner, phone string) {
	h.t.Helper()
	h.expect(phone, h.code(owner), "अब आप", "में हेल्पर हैं")
}

func (h *hub) whoIs(phone string) (*store.Shop, *store.Member) {
	h.t.Helper()
	shop, m, err := h.st.MemberByPhone(context.Background(), phone)
	if err != nil {
		h.t.Fatal(err)
	}
	return shop, m
}

func (h *hub) shops() int {
	h.t.Helper()
	list, err := h.st.Shops(context.Background())
	if err != nil {
		h.t.Fatal(err)
	}
	return len(list)
}

func TestOwnerAddsAHelperWithACode(t *testing.T) {
	h := newHub(t)
	shopA := h.openShop(ownerA, "Shree Ganesh Kirana")
	code := h.code(ownerA)
	if n := h.shops(); n != 1 {
		t.Fatalf("%d shops before the helper joined", n)
	}
	h.expect(helperA, code, "अब आप Shree Ganesh Kirana में हेल्पर हैं")
	if n := h.shops(); n != 1 {
		t.Fatalf("the helper's code made a shop of its own: %d shops", n)
	}
	shop, m := h.whoIs(helperA)
	if shop.ID != shopA || !m.IsHelper() || shop.Phone != ownerA {
		t.Fatalf("the helper's number finds shop %+v as %+v", shop, m)
	}
	if got := h.wa.to(ownerA); len(got) != 1 || got[0] != "98xxxx12 अब आपकी दुकान में हेल्पर है।" {
		t.Fatalf("the owner was told %q", got)
	}
	h.expect(ownerA, "Helpers dikhao", "आपके हेल्पर: 98xxxx12")
	h.expect("919855550056", code, "कोड सही नहीं है")
	h.expect(helperA, h.code(ownerA), "पहले से एक दुकान से जुड़ा है")
}

func TestWrongExpiredAndUsedCodesMakeNoShop(t *testing.T) {
	h := newHub(t)
	h.openShop(ownerA, "Shree Ganesh Kirana")
	code := h.code(ownerA)
	wrong := "100000"
	if code == wrong {
		wrong = "100001"
	}
	h.expect(helperA, wrong, "कोड सही नहीं है या पुराना हो गया")
	if _, err := h.pool.Exec(context.Background(), `UPDATE join_codes SET expires_at = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	h.expect(helperA, code, "कोड सही नहीं है या पुराना हो गया")
	if shop, _ := h.whoIs(helperA); shop != nil || h.shops() != 1 {
		t.Fatalf("a wrong or expired code made a shop: %+v, %d shops", shop, h.shops())
	}

	code = h.code(ownerA)
	h.addHelper2(code, helper2)
	h.expect(helperA, code, "कोड सही नहीं है")

	for range 2 {
		h.expect(helperA, wrong, "कोड सही नहीं है")
	}
	h.expect(helperA, wrong, "थोड़ी देर बाद")
	h.expect(helperA, h.code(ownerA), "थोड़ी देर बाद")
	if shop, _ := h.whoIs(helperA); shop != nil {
		t.Fatalf("a number past its tries joined shop %d", shop.ID)
	}
	h.expect(helperA, "namaste", "मैं काया हूँ")
}

func (h *hub) addHelper2(code, phone string) {
	h.t.Helper()
	h.expect(phone, "Code: "+code[:3]+" "+code[3:], "में हेल्पर हैं")
}

func TestACodeFromAnotherShopsNumberIsRefused(t *testing.T) {
	h := newHub(t)
	shopA := h.openShop(ownerA, "Shree Ganesh Kirana")
	shopB := h.openShop(ownerB, "Balaji Stores")
	code := h.code(ownerA)
	h.expect(ownerB, code, "ये नंबर पहले से एक दुकान से जुड़ा है")
	if shop, m := h.whoIs(ownerB); shop.ID != shopB || !m.IsOwner() {
		t.Fatalf("shop B's owner moved to %d as %+v", shop.ID, m)
	}
	h.expect(helperA, code, "Shree Ganesh Kirana में हेल्पर हैं")
	if shop, _ := h.whoIs(helperA); shop.ID != shopA {
		t.Fatalf("the refused try used up the code: the helper is in %d", shop.ID)
	}
}

func TestAHelpersEntryLandsInTheOwnersKhata(t *testing.T) {
	h := newHub(t)
	shopA := h.openShop(ownerA, "Shree Ganesh Kirana")
	shopB := h.openShop(ownerB, "Balaji Stores")
	h.expect(ownerB, "Ramesh ne 300 udhaar liya", "₹300")
	h.addHelper(ownerA, helperA)

	h.expect(helperA, "Ramesh ne 200 udhaar liya", "₹200")
	h.expect(helperA, "Ramesh ka kitna baaki hai?", "₹200")
	if got := h.send(helperA, "Ramesh ka kitna baaki hai?"); strings.Contains(got, "₹300") || strings.Contains(got, "₹500") {
		t.Fatalf("the helper saw another shop's khata: %q", got)
	}
	h.expect(ownerA, "Ramesh ka kitna baaki hai?", "₹200")
	h.expect(ownerB, "Ramesh ka kitna baaki hai?", "₹300")

	ctx := context.Background()
	_, helper := h.whoIs(helperA)
	entries, err := h.st.Entries(ctx, shopA, 10)
	if err != nil || len(entries) != 1 {
		t.Fatalf("shop A's entries: %+v (err %v)", entries, err)
	}
	if w := entries[0].WrittenBy; w == nil || w.MemberID != helper.ID || w.Role != store.RoleHelper || w.Phone != "98xxxx12" {
		t.Fatalf("the helper's entry was written by %+v", entries[0].WrittenBy)
	}
	if b, err := h.st.Entries(ctx, shopB, 10); err != nil || len(b) != 1 || b[0].Amount != 300 || b[0].WrittenBy == nil || b[0].WrittenBy.Name != "Sharma ji" {
		t.Fatalf("shop B's entries: %+v (err %v)", b, err)
	}
	msgs, err := h.st.Messages(ctx, shopA, 100)
	if err != nil {
		t.Fatal(err)
	}
	var fromHelper int
	for _, m := range msgs {
		if m.Member != nil && m.Member.MemberID == helper.ID {
			fromHelper++
		}
	}
	if fromHelper != 6 {
		t.Fatalf("%d of shop A's messages are the helper's or Kaya's answers to them, want 6", fromHelper)
	}
	acts, err := h.st.Actions(ctx, shopA, 10)
	if err != nil {
		t.Fatal(err)
	}
	if got := h.expect(ownerA, "status batao", "₹200 udhaar · Ramesh (98xxxx12)", "Helper juda: 98xxxx12"); strings.Contains(got, "juda: 98xxxx12 (") {
		t.Fatalf("the join is credited to the helper, not the owner who made the code: %q", got)
	}
	if len(acts) == 0 || acts[0].WrittenBy == nil || acts[0].WrittenBy.MemberID != helper.ID {
		t.Fatalf("shop A's last action: %+v", acts)
	}

	if _, err := h.ag.Handle(ctx, shopB, agent.Input{Text: "Ramesh ka kitna baaki hai?", STTConfidence: -1, Source: "whatsapp", Member: helper}); err == nil {
		t.Fatal("shop B answered a message from shop A's helper")
	}
}

func TestAHelperCannotDoWhatOnlyTheOwnerCan(t *testing.T) {
	h := newHub(t)
	h.openShop(ownerA, "Shree Ganesh Kirana")
	h.addHelper(ownerA, helperA)
	h.expect(ownerA, "Ramesh ne 500 udhaar liya", "₹500")

	for _, text := range []string{"aaj ka hisaab sunao", "ruk jao", "chalu karo", "Helper add karo", "Helpers dikhao", "helper hatao", "Ramesh ko yaad dilao", "aata ka order bhej do"} {
		h.expect(helperA, text, "ये सिर्फ़ मालिक कर सकते हैं।")
	}
	h.expect(helperA, "galat hai, hata do", "पिछली एंट्री किसी और ने लिखी थी")
	h.expect(ownerA, "Ramesh ka kitna baaki hai?", "₹500")

	h.expect(helperA, "Ramesh ne 100 diye", "₹400")
	h.expect(ownerA, "Ramesh ne 50 udhaar liya", "₹450")
	h.expect(helperA, "galat hai, hata do", "हटा दिया")
	h.expect(ownerA, "Ramesh ka kitna baaki hai?", "₹550")
	h.expect(helperA, "galat hai, hata do", "पिछली एंट्री किसी और ने लिखी थी")
	h.expect(ownerA, "galat hai, hata do", "हटा दिया")
	h.expect(ownerA, "Ramesh ka kitna baaki hai?", "₹500")

	h.expect(ownerA, "Ramesh ko yaad dilao", "याद दिलाऊँ")
	h.expect(helperA, "haan", "किस बात के लिए")
	h.expect(ownerA, "haan", "नंबर खाते में नहीं है")
	h.expect(ownerA, "Helpers dikhao", "98xxxx12")
}

func TestOnlyWhoWasAskedAnswersKayasQuestion(t *testing.T) {
	h := newHub(t)
	h.openShop(ownerA, "Shree Ganesh Kirana")
	h.addHelper(ownerA, helperA)
	h.expect(ownerA, "Ramesh ne 500 udhaar liya", "₹500")
	h.expect(ownerA, "Ramesh 300", "उधार लिखूँ या जमा?")
	h.expect(helperA, "jama", "पक्का समझ नहीं आया")
	h.expect(ownerA, "udhaar", "₹800")
	h.expect(helperA, "Ramesh 100", "उधार लिखूँ या जमा?")
	h.expect(ownerA, "jama", "पक्का समझ नहीं आया")
	h.expect(helperA, "jama", "₹700")
}

func TestARemovedHelpersNextMessageStartsTheirOwnShop(t *testing.T) {
	h := newHub(t)
	shopA := h.openShop(ownerA, "Shree Ganesh Kirana")
	h.addHelper(ownerA, helperA)
	h.expect(helperA, "Ramesh ne 200 udhaar liya", "₹200")
	h.expect(ownerA, "98xxxx12 ko hatao", "98xxxx12 को हटा दिया")
	if shop, _ := h.whoIs(helperA); shop != nil {
		t.Fatalf("a removed helper still finds shop %d", shop.ID)
	}
	h.expect(helperA, "Ramesh ne 50 udhaar liya", "मैं काया हूँ")
	shop, m := h.whoIs(helperA)
	if shop == nil || shop.ID == shopA || !m.IsOwner() || shop.Onboarded {
		t.Fatalf("the removed helper's number finds %+v as %+v, want a new shop being set up", shop, m)
	}
	h.expect(ownerA, "Ramesh ka kitna baaki hai?", "₹200")
	h.expect(ownerA, "Helpers dikhao", "अभी कोई हेल्पर नहीं है")
	entries, err := h.st.Entries(context.Background(), shopA, 5)
	if err != nil || len(entries) != 1 || entries[0].WrittenBy == nil || entries[0].WrittenBy.Phone != "98xxxx12" {
		t.Fatalf("the removed helper's entry: %+v (err %v)", entries, err)
	}
}

func TestOwnerPicksWhichHelperToRemove(t *testing.T) {
	h := newHub(t)
	h.openShop(ownerA, "Shree Ganesh Kirana")
	h.addHelper(ownerA, helperA)
	h.addHelper(ownerA, helper2)
	h.expect(ownerA, "helper hatao", "किसे हटाऊँ? 98xxxx12, 98xxxx34")
	h.expect(ownerA, "98xxxx34", "98xxxx34 को हटा दिया")
	if shop, _ := h.whoIs(helper2); shop != nil {
		t.Fatal("the chosen helper is still in the shop")
	}
	if shop, _ := h.whoIs(helperA); shop == nil {
		t.Fatal("the other helper was removed too")
	}
	h.expect(ownerA, "97xxxx99 ko hatao", "97xxxx99 वाला कोई हेल्पर नहीं मिला। आपके हेल्पर: 98xxxx12")
	h.expect(ownerA, "helper hatao", "98xxxx12 को हटा दूँ?")
	h.expect(ownerA, "haan", "98xxxx12 को हटा दिया")
}

func TestASuspendedShopsHelperGetsTheOffLine(t *testing.T) {
	h := newHub(t)
	shopA := h.openShop(ownerA, "Shree Ganesh Kirana")
	h.addHelper(ownerA, helperA)
	if err := h.st.MakeSuspended(context.Background(), shopA); err != nil {
		t.Fatal(err)
	}
	h.expect(helperA, "Ramesh ne 200 udhaar liya", "सर्विस अभी बंद है")
	if got := h.send(helperA, "Ramesh ne 200 udhaar liya"); got != "" {
		t.Fatalf("the off line went out again at once: %q", got)
	}
	h.expect(ownerA, "Ramesh ne 200 udhaar liya", "सर्विस अभी बंद है")
	if got := h.send(ownerA, "Ramesh ne 200 udhaar liya"); got != "" {
		t.Fatalf("the owner's off line went out again at once: %q", got)
	}
	if entries, err := h.st.Entries(context.Background(), shopA, 5); err != nil || len(entries) != 0 {
		t.Fatalf("a suspended shop's helper wrote %+v (err %v)", entries, err)
	}
}
