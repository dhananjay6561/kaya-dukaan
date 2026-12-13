package main

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/wa"
)

const stranger = "919855550056"

// newCodeHub runs with WHATSAPP_SIGNUP=code: a number with no shop needs a sign-up code.
func newCodeHub(t *testing.T) *hub {
	h := newHub(t)
	h.ag.SignupOnly = true
	return h
}

// signUp sends the code the app gives for phone from that number, as the wa.me link does.
func (h *hub) signUp(phone string, want ...string) {
	h.t.Helper()
	st, err := h.ag.StartSignup(phone, time.Now())
	if err != nil {
		h.t.Fatal(err)
	}
	h.expect(phone, "KAYA "+st.Code, want...)
}

// openShopByCode signs up and sets up a shop on WhatsApp, and returns it.
func (h *hub) openShopByCode(phone, name string) int64 {
	h.t.Helper()
	h.signUp(phone, "नंबर वेरिफ़ाई हो गया")
	h.send(phone, name)
	h.expect(phone, "Sharma ji", "Sharma ji")
	shop, m, err := h.st.MemberByPhone(context.Background(), phone)
	if err != nil || shop == nil || !shop.Onboarded || !m.IsOwner() {
		h.t.Fatalf("%s after setup: %+v as %+v (err %v)", phone, shop, m, err)
	}
	return shop.ID
}

func (h *hub) count(table string) int {
	h.t.Helper()
	var n int
	if err := h.pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		h.t.Fatal(err)
	}
	return n
}

func TestASignUpCodeMakesTheShopAndStartsSetup(t *testing.T) {
	h := newCodeHub(t)
	st, err := h.ag.StartSignup("98111 10001", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if st.Phone != ownerA {
		t.Fatalf("the code is for %s, want %s", st.Phone, ownerA)
	}
	if n := h.shops(); n != 0 {
		t.Fatalf("%d shops before the code was sent", n)
	}
	h.expect(ownerA, "KAYA "+st.Code, "नंबर वेरिफ़ाई हो गया", "मैं काया हूँ")
	shop, m := h.whoIs(ownerA)
	if shop == nil || !m.IsOwner() || shop.Onboarded {
		t.Fatalf("after the code: %+v as %+v, want a new shop being set up", shop, m)
	}
	if got := h.ag.SignupStatus(st.Token, time.Now()); got.Status != "verified" || got.ShopID != shop.ID || !got.New || got.MemberID != m.ID || got.Role != "owner" {
		t.Fatalf("status: %+v, want the owner %d", got, m.ID)
	}
	h.expect(ownerA, "Shree Ganesh Kirana", "Shree Ganesh Kirana")
	h.expect(ownerA, "Sharma ji", "Sharma ji")
	if shop, _ := h.whoIs(ownerA); !shop.Onboarded || shop.Name != "Shree Ganesh Kirana" {
		t.Fatalf("setup after signing up: %+v", shop)
	}
	h.send(ownerA, "KAYA "+st.Code)
	if n := h.shops(); n != 1 {
		t.Fatalf("the used code made another shop: %d shops", n)
	}
}

func TestASignUpCodeOnlyWorksFromItsOwnNumber(t *testing.T) {
	h := newCodeHub(t)
	st, err := h.ag.StartSignup(ownerA, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	h.expect(stranger, "KAYA "+st.Code, "ये कोड नहीं चला")
	if n := h.shops(); n != 0 {
		t.Fatalf("a code sent from another number made %d shops", n)
	}
	if got := h.ag.SignupStatus(st.Token, time.Now()); got.Status != "waiting" {
		t.Fatalf("status after the wrong number: %+v", got)
	}
	h.expect(ownerA, "KAYA "+st.Code, "नंबर वेरिफ़ाई हो गया")
}

func TestAWrongSignUpCodeIsRefusedUntilTriesRunOut(t *testing.T) {
	h := newCodeHub(t)
	st, err := h.ag.StartSignup(ownerA, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	wrong := "000000"
	if st.Code == wrong {
		wrong = "111111"
	}
	for range 5 {
		h.expect(ownerA, "KAYA "+wrong, "नहीं चला ❌\n", "ऐप में नया कोड लेकर फिर भेजिए")
	}
	h.expect(ownerA, "KAYA "+st.Code, "थोड़ी देर बाद")
	if n := h.shops(); n != 0 {
		t.Fatalf("%d shops after only wrong codes", n)
	}
}

func TestAnOwnerSignsInWithTheirShop(t *testing.T) {
	h := newCodeHub(t)
	shopA := h.openShopByCode(ownerA, "Shree Ganesh Kirana")
	st, err := h.ag.StartSignup(ownerA, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	h.expect(ownerA, "KAYA "+st.Code, "हो गया ✅\n", "लॉगिन हो गए", "किसी और के कहने पर भेजा है")
	if got := h.ag.SignupStatus(st.Token, time.Now()); got.Status != "verified" || got.ShopID != shopA || got.New {
		t.Fatalf("status: %+v", got)
	}
	if n := h.count("shops"); n != 1 {
		t.Fatalf("signing in made %d shops", n)
	}
	h.expect(ownerA, "Ramesh ne 200 udhaar liya", "₹200")
}

func TestAStrangerIsToldWhereToSignUpAndNothingIsSaved(t *testing.T) {
	h := newCodeHub(t)
	h.ag.SignupURL = "https://kaya.example/app"
	h.expect(stranger, "Ramesh ne 200 udhaar liya", "काया ऐप से साइन अप कीजिए", "https://kaya.example/app")
	if got := h.send(stranger, "hello?"); got != "" {
		t.Fatalf("the second message the same day got %q", got)
	}
	out, err := handleWhatsApp(context.Background(), h.srv, h.ag, h.st, "", wa.Incoming{Phone: "919866660078", Audio: []byte("OggS"), AudioMime: "audio/ogg"})
	if err != nil || out == nil || out.Text == "" {
		t.Fatalf("a stranger's voice note: %+v, %v", out, err)
	}
	for _, table := range []string{"shops", "shop_members", "messages", "audio", "entries", "pending"} {
		if n := h.count(table); n != 0 {
			t.Fatalf("%d rows in %s after strangers wrote", n, table)
		}
	}
}

func TestTheOwnerPhoneStillOpensTheDemoShop(t *testing.T) {
	h := newCodeHub(t)
	if err := h.st.SeedDemo(context.Background()); err != nil {
		t.Fatal(err)
	}
	demo, err := h.st.DemoShop(context.Background())
	if err != nil || demo == nil {
		t.Fatal(err)
	}
	out, err := handleWhatsApp(context.Background(), h.srv, h.ag, h.st, ownerB, wa.Incoming{Phone: ownerB, Text: "Ramesh ka kitna baaki hai?"})
	if err != nil || out == nil {
		t.Fatalf("the owner phone: %+v, %v", out, err)
	}
	if shop, _ := h.whoIs(ownerB); shop == nil || shop.ID != demo.ID {
		t.Fatalf("the owner phone finds %+v, want the demo shop", shop)
	}
}

func TestAHelperCodeStillWorksWhileASignUpWaits(t *testing.T) {
	h := newCodeHub(t)
	shopA := h.openShopByCode(ownerA, "Shree Ganesh Kirana")
	if _, err := h.ag.StartSignup(helperA, time.Now()); err != nil {
		t.Fatal(err)
	}
	h.expect(helperA, h.code(ownerA), "Shree Ganesh Kirana में हेल्पर हैं")
	if shop, m := h.whoIs(helperA); shop == nil || shop.ID != shopA || !m.IsHelper() {
		t.Fatalf("the helper finds %+v as %+v", shop, m)
	}
}

func TestAnOwnersOwnMessageIsNotTakenForASignUpCode(t *testing.T) {
	h := newCodeHub(t)
	h.openShopByCode(ownerA, "Shree Ganesh Kirana")
	if _, err := h.ag.StartSignup(ownerA, time.Now()); err != nil {
		t.Fatal(err)
	}
	for range 6 {
		if got := h.send(ownerA, "code 100000"); strings.Contains(got, "ऐप में नया कोड") || strings.Contains(got, "थोड़ी देर बाद") {
			t.Fatalf("an owner's 6-digit message was taken for a sign-up code: %q", got)
		}
	}
	h.expect(ownerA, "Ramesh ne 200 udhaar liya", "₹200")
}

func TestAnExpiredSignUpCodeIsToldToGetANewOne(t *testing.T) {
	h := newCodeHub(t)
	h.expect(stranger, "hi", "काया ऐप से साइन अप कीजिए")
	st, err := h.ag.StartSignup(stranger, time.Now().Add(-11*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	h.expect(stranger, "KAYA "+st.Code, "ऐप में नया कोड लेकर फिर भेजिए")
	shopA := h.openShopByCode(ownerA, "Shree Ganesh Kirana")
	h.expect(ownerA, "KAYA 123456", "ऐप में नया कोड लेकर फिर भेजिए")
	msgs, err := h.st.Messages(context.Background(), shopA, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range msgs {
		if strings.Contains(m.Text, "123456") {
			t.Fatalf("a stale code was kept in the chat: %q", m.Text)
		}
	}
	if n := h.shops(); n != 1 {
		t.Fatalf("%d shops after an expired code", n)
	}
}

func TestAnEnglishShopSignsInInEnglish(t *testing.T) {
	h := newCodeHub(t)
	shopA := h.openShopByCode(ownerA, "Shree Ganesh Kirana")
	if err := h.st.SetLang(context.Background(), shopA, "en"); err != nil {
		t.Fatal(err)
	}
	st, err := h.ag.StartSignup(ownerA, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	h.expect(ownerA, "KAYA "+st.Code, "signed in on the app or the website")
}

func TestAHelperSignsInAsAHelper(t *testing.T) {
	h := newCodeHub(t)
	shopA := h.openShopByCode(ownerA, "Shree Ganesh Kirana")
	h.addHelper(ownerA, helperA)
	_, m := h.whoIs(helperA)
	st, err := h.ag.StartSignup(helperA, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	h.expect(helperA, "KAYA "+st.Code, "लॉगिन हो गए")
	if got := h.ag.SignupStatus(st.Token, time.Now()); got.Status != "verified" || got.ShopID != shopA || got.MemberID != m.ID || got.Role != "helper" || got.New {
		t.Fatalf("status: %+v, want helper %d of shop %d", got, m.ID, shopA)
	}
}

func TestWithCodesAHelperWhoSaidHelloFirstCanStillJoin(t *testing.T) {
	h := newCodeHub(t)
	shopA := h.openShopByCode(ownerA, "Shree Ganesh Kirana")
	h.expect(helperA, "namaste", "काया ऐप से साइन अप कीजिए")
	if n := h.shops(); n != 1 {
		t.Fatalf("%d shops after a stranger's hello", n)
	}
	h.expect(helperA, h.code(ownerA), "Shree Ganesh Kirana में हेल्पर हैं")
	if shop, m := h.whoIs(helperA); shop == nil || shop.ID != shopA || !m.IsHelper() {
		t.Fatalf("the helper finds %+v as %+v", shop, m)
	}
}

func TestOpenWhatsAppStillStartsAShopAndCodesStillWork(t *testing.T) {
	h := newHub(t)
	h.expect(stranger, "namaste", "मैं काया हूँ")
	if shop, m := h.whoIs(stranger); shop == nil || !m.IsOwner() {
		t.Fatalf("open: a new number finds %+v as %+v", shop, m)
	}
	st, err := h.ag.StartSignup(ownerA, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	h.expect(ownerA, "KAYA "+st.Code, "नंबर वेरिफ़ाई हो गया")
	if got := h.ag.SignupStatus(st.Token, time.Now()); got.Status != "verified" || !got.New || got.Role != "owner" {
		t.Fatalf("open: status %+v", got)
	}
	if n := h.shops(); n != 2 {
		t.Fatalf("open: %d shops", n)
	}
}

func TestANewShopStartsInTheAppsLanguage(t *testing.T) {
	h := newCodeHub(t)
	st, err := h.ag.StartSignupIn(ownerA, "en", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	h.expect(ownerA, "KAYA "+st.Code, "Your number is verified", "I'm Kaya")
	if shop, _ := h.whoIs(ownerA); shop == nil || shop.Lang != "en" {
		t.Fatalf("the new shop: %+v, want English", shop)
	}
	st, err = h.ag.StartSignupIn(ownerB, "fr", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	h.expect(ownerB, "KAYA "+st.Code, "नंबर वेरिफ़ाई हो गया")
}

func TestANewShopCanStartInKannadaOrTamil(t *testing.T) {
	h := newCodeHub(t)
	for phone, lang := range map[string]string{ownerA: "kn", ownerB: "ta"} {
		st, err := h.ag.StartSignupIn(phone, lang, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		// No translator in tests, so the welcome falls back to Hindi, as every other reply does.
		h.expect(phone, "KAYA "+st.Code, "नंबर वेरिफ़ाई हो गया")
		if shop, _ := h.whoIs(phone); shop == nil || shop.Lang != lang {
			t.Fatalf("the new shop: %+v, want %s", shop, lang)
		}
	}
}

func TestAHelperWhoCallsKayaByNameStillJoins(t *testing.T) {
	for _, h := range []*hub{newHub(t), newCodeHub(t)} {
		shopA := h.openShopByCode(ownerA, "Shree Ganesh Kirana")
		h.expect(helperA, "Kaya, code "+h.code(ownerA), "Shree Ganesh Kirana में हेल्पर हैं")
		if shop, m := h.whoIs(helperA); shop == nil || shop.ID != shopA || !m.IsHelper() {
			t.Fatalf("SignupOnly %v: the helper finds %+v as %+v", h.ag.SignupOnly, shop, m)
		}
		h.expect(stranger, "Kaya, code 111111", "ऐप में नया कोड")
	}
}

func TestASignedInNumbersOtherCodesStopWorking(t *testing.T) {
	h := newCodeHub(t)
	first, err := h.ag.StartSignup(ownerA, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	second, err := h.ag.StartSignup(ownerA, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	h.expect(ownerA, "KAYA "+second.Code, "नंबर वेरिफ़ाई हो गया")
	if got := h.ag.SignupStatus(first.Token, time.Now()); got.Status != "expired" {
		t.Fatalf("the other code's status: %+v", got)
	}
	h.expect(ownerA, "KAYA "+first.Code, "ऐप में नया कोड")
}

type cannedTranslator struct{ text string }

func (c cannedTranslator) ChatJSON(context.Context, string, string) (string, error) {
	return `{"text":` + strconv.Quote(c.text) + `}`, nil
}

func TestAKannadaShopIsToldItSignedInInKannada(t *testing.T) {
	h := newCodeHub(t)
	shopA := h.openShopByCode(ownerA, "Shree Ganesh Kirana")
	if err := h.st.SetLang(context.Background(), shopA, "kn"); err != nil {
		t.Fatal(err)
	}
	h.ag.Translate = cannedTranslator{"ಸಂಖ್ಯೆ ಪರಿಶೀಲಿಸಲಾಗಿದೆ ✅\nನೀವು ಲಾಗಿನ್ ಆಗಿದ್ದೀರಿ 📱"}
	st, err := h.ag.StartSignup(ownerA, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	h.expect(ownerA, "KAYA "+st.Code, "ಪರಿಶೀಲಿಸಲಾಗಿದೆ ✅\nನೀವು")
	wrong := "000000"
	if st.Code == wrong {
		wrong = "111111"
	}
	h.ag.Translate = cannedTranslator{"ಈ ಕೋಡ್ ಕೆಲಸ ಮಾಡಲಿಲ್ಲ ❌"}
	h.expect(ownerA, "KAYA "+wrong, "ಕೋಡ್ ಕೆಲಸ ಮಾಡಲಿಲ್ಲ ❌")
}
