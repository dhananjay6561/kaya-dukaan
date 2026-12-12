package agent

import (
	"context"
	"regexp"
	"strings"
	"testing"
)

func TestTheLastFourDigitsAreNeverSpokenInATranslatedReply(t *testing.T) {
	for _, text := range []string{"ರಮೇಶ್ ಅವರಿಗೆ ₹880 ನೆನಪಿಸಲೇ? (…0002)", "ಪಿಂಟು (₹640, …0007), ಜೋಸೆಫ್ (₹1,000)"} {
		a := &Agent{Translate: fakeTranslator{text}}
		r := &Reply{Text: "x", Speak: "x", Lang: "kn"}
		a.finish(context.Background(), r)
		if r.Text != text || strings.Contains(r.Speak, "0002") || strings.Contains(r.Speak, "0007") || strings.Contains(r.Speak, "…") {
			t.Fatalf("shown %q, spoken %q: the digits should be shown, never spoken", r.Text, r.Speak)
		}
	}
}

func (r *rig) exec(sql string, args ...any) {
	r.t.Helper()
	if _, err := r.pool.Exec(context.Background(), sql, args...); err != nil {
		r.t.Fatal(err)
	}
}

// ownedBy gives the demo shop an owner with a name and a WhatsApp number.
func (r *rig) ownedBy(name, phone string) {
	r.t.Helper()
	ctx := context.Background()
	if err := r.st.FinishOnboarding(ctx, r.shop, "Apna Kirana Store", name, "hi"); err != nil {
		r.t.Fatal(err)
	}
	if phone != "" {
		if err := r.st.AttachPhone(ctx, r.shop, phone); err != nil {
			r.t.Fatal(err)
		}
	}
}

func (r *rig) sentTo(phone string) []string {
	var out []string
	for _, m := range r.sender.messages() {
		if p, text, _ := strings.Cut(m, "|"); p == phone {
			out = append(out, text)
		}
	}
	return out
}

func contains(t *testing.T, what, got string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Fatalf("%s is missing %q:\n%s", what, w, got)
		}
	}
}

func TestAFirstReminderCarriesOnlyTheShopAndTheTotal(t *testing.T) {
	r := newRig(t)
	r.ownedBy("Sharma ji", "919811110001")
	r.exec(`UPDATE customers SET phone = '919800000002' WHERE name = 'Ramesh Yadav'`)
	r.sender.setConnected(true)
	r.expect("Ramesh bhaiya ko yaad dilao", "(…0002)")
	r.expect("haan", "याद दिला दिया")
	got := r.sentTo("919800000002")
	if len(got) != 1 {
		t.Fatalf("want one reminder, got %v", r.sender.messages())
	}
	contains(t, "the first reminder", got[0],
		"Namaste Ramesh Yadav,",
		"*Apna Kirana Store* se ek chhoti si yaad: aapka *₹880* baaki hai",
		"Kaya ne Apna Kirana Store ki taraf se apne aap bheja hai",
		"Yahin jawab denge to dukaan tak pahunch jayega")
	for _, never := range []string{"Sharma ji", "98111", "11110001", "₹540", "Haal ka hisaab", "Kul baaki"} {
		if strings.Contains(got[0], never) {
			t.Fatalf("a first reminder must carry only the shop and the total, found %q:\n%s", never, got[0])
		}
	}
	if reminders := r.reminders(); reminders[0].Message != got[0] {
		t.Fatalf("the saved reminder differs from the one sent:\n%s\n---\n%s", reminders[0].Message, got[0])
	}
}

func TestAReminderAfterTheCustomerRepliedCarriesTheRecentKhata(t *testing.T) {
	r := newRig(t)
	r.ownedBy("Sharma ji", "919811110001")
	r.exec(`UPDATE customers SET phone = '919800000002' WHERE name = 'Ramesh Yadav'`)
	if err := r.st.MarkReplied(context.Background(), r.shop, "919800000002"); err != nil {
		t.Fatal(err)
	}
	r.sender.setConnected(true)
	r.expect("Ramesh bhaiya ko yaad dilao", "याद दिलाऊँ")
	r.expect("haan", "याद दिला दिया")
	got := r.sentTo("919800000002")
	if len(got) != 1 {
		t.Fatalf("want one reminder, got %v", r.sender.messages())
	}
	contains(t, "the reminder", got[0],
		"*Apna Kirana Store* se ek chhoti si yaad: aapka *₹880* baaki hai",
		"udhaar ₹540", "jama ₹400", "udhaar ₹460", "udhaar ₹280",
		"Kul baaki: *₹880*",
		"Yahin jawab denge")
	if strings.Index(got[0], "₹540") > strings.Index(got[0], "₹280") || strings.Contains(got[0], "…") {
		t.Fatalf("all four lines, oldest first:\n%s", got[0])
	}
	if strings.Contains(got[0], "98111") || strings.Contains(got[0], "Sharma ji") {
		t.Fatalf("the owner's name or number went out:\n%s", got[0])
	}

	r.expect("Ramesh bhaiya ne 120 udhaar liya", "₹1,000")
	r.expect("Ramesh bhaiya ko yaad dilao", "याद दिलाऊँ")
	r.expect("haan", "याद दिला दिया")
	got = r.sentTo("919800000002")
	contains(t, "the second reminder", got[1], "aapka *₹1,000* baaki hai", "…", "udhaar ₹120", "Kul baaki: *₹1,000*")
	if strings.Contains(got[1], "₹540") || strings.Count(got[1], "• ") != recentLines {
		t.Fatalf("only the last %d lines should show:\n%s", recentLines, got[1])
	}
}

func TestAQueuedReminderKeepsItsText(t *testing.T) {
	r := newRig(t)
	r.ownedBy("Sharma ji", "919811110001")
	r.exec(`UPDATE customers SET phone = '919800000002' WHERE name = 'Ramesh Yadav'`)
	r.expect("Ramesh bhaiya ko yaad dilao", "याद दिलाऊँ")
	r.expect("haan", "व्हाट्सऐप जुड़ते ही")
	r.sender.setConnected(true)
	if n, err := r.a.FlushReminders(context.Background()); err != nil || n != 1 {
		t.Fatalf("flush sent %d (%v)", n, err)
	}
	got := r.sentTo("919800000002")
	if len(got) != 1 {
		t.Fatalf("want one reminder, got %v", r.sender.messages())
	}
	contains(t, "the queued reminder", got[0], "*Apna Kirana Store* se ek chhoti si yaad: aapka *₹880* baaki hai", "apne aap bheja hai")
	if strings.Contains(got[0], "98111") {
		t.Fatalf("the owner's number went out:\n%s", got[0])
	}
}

func TestTheDemoNumberGetsTheFullReminder(t *testing.T) {
	r := newRig(t)
	if err := r.st.SetCustomersPhone(context.Background(), r.shop, "919800000002"); err != nil {
		t.Fatal(err)
	}
	r.sender.setConnected(true)
	r.expect("Ramesh bhaiya ko yaad dilao", "याद दिलाऊँ")
	r.expect("haan", "याद दिला दिया")
	got := r.sentTo("919800000002")
	if len(got) != 1 {
		t.Fatalf("want one reminder, got %v", r.sender.messages())
	}
	contains(t, "the demo reminder", got[0], "udhaar ₹540", "Kul baaki: *₹880*")
}

func TestTheSummaryShowsWhereEachReminderGoes(t *testing.T) {
	r := newRig(t)
	r.exec(`UPDATE customers SET phone = '9198000000' || lpad(id::text, 2, '0') WHERE name = 'Pintu Singh'`)
	rep := r.expect("aaj ka hisaab sunao", "याद दिलाऊँ")
	if !regexp.MustCompile(`Pintu Singh \(₹640, …00\d\d\)`).MatchString(rep.Text) || !strings.Contains(rep.Text, "Joseph DSouza (₹1,000)") {
		t.Fatalf("the overdue list should show the last four digits of each saved number: %q", rep.Text)
	}
	if strings.Contains(rep.Speak, "…") {
		t.Fatalf("the digits are shown, not spoken: %q", rep.Speak)
	}
}

func TestOrdersAndCancelsSayWhoTheyAreFrom(t *testing.T) {
	r := newRig(t)
	r.ownedBy("Sharma ji", "919811110001")
	if err := r.st.SetDistributorPhone(context.Background(), r.shop, "Gupta Traders", "919800000001"); err != nil {
		t.Fatal(err)
	}
	r.sender.setConnected(true)
	r.expect("aata ka order bhej do", "ऑर्डर भेजूँ")
	r.expect("haan, bhej do", "व्हाट्सऐप पर मिल गया")
	r.expect("galat hai, hata do", "कैंसल का मैसेज भेज दिया")
	got := r.sentTo("919800000001")
	if len(got) != 2 {
		t.Fatalf("want an order and a cancel, got %v", r.sender.messages())
	}
	contains(t, "the order", got[0],
		"Namaste Gupta Traders ji,",
		"*Apna Kirana Store* (Sharma ji) se naya order:",
		"• Aata: 10 bori",
		"Kaya ne Apna Kirana Store ki taraf se apne aap bheja hai")
	contains(t, "the cancel", got[1],
		"*Apna Kirana Store* (Sharma ji) ka pichla order cancel hai: Aata, 10 bori",
		"Yahin jawab denge")
	for _, m := range got {
		if strings.Contains(m, "98111") || strings.Contains(m, "Dukaan ka number") {
			t.Fatalf("the owner's number went out:\n%s", m)
		}
	}
}

func TestAShopWithNoOwnerNameLeavesItOut(t *testing.T) {
	r := newRig(t)
	r.ownedBy("", "")
	if err := r.st.SetDistributorPhone(context.Background(), r.shop, "Gupta Traders", "919800000001"); err != nil {
		t.Fatal(err)
	}
	r.sender.setConnected(true)
	r.expect("aata ka order bhej do", "ऑर्डर भेजूँ")
	r.expect("haan, bhej do", "व्हाट्सऐप पर मिल गया")
	got := r.sentTo("919800000001")
	if len(got) != 1 {
		t.Fatalf("want one order, got %v", r.sender.messages())
	}
	contains(t, "the order", got[0], "*Apna Kirana Store* se naya order", "apne aap bheja hai")
	if strings.Contains(got[0], "()") {
		t.Fatalf("an empty owner name was written:\n%s", got[0])
	}
}

func TestShowPhone(t *testing.T) {
	for in, want := range map[string]string{"919811110001": "+91 98111 10001", "9811110001": "+91 98111 10001", "447700900123": "+447700900123"} {
		if got := showPhone(in); got != want {
			t.Errorf("showPhone(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestACustomerWhoTurnedRemindersOffGetsNone(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	r.exec(`UPDATE customers SET phone = '9198000000' || lpad(id::text, 2, '0')`)
	var pintu string
	if err := r.pool.QueryRow(ctx, `SELECT phone FROM customers WHERE name = 'Pintu Singh'`).Scan(&pintu); err != nil {
		t.Fatal(err)
	}
	if _, err := r.st.SetRemindersOff(ctx, r.shop, pintu, true); err != nil {
		t.Fatal(err)
	}
	r.sender.setConnected(true)
	r.expect("Pintu ko yaad dilao", "Pintu Singh ने रिमाइंडर बंद कर दिए हैं")
	r.expect("haan", "किस बात के लिए")
	r.expect("aaj ka hisaab sunao", "Pintu Singh")
	rep := r.expect("haan", "Pintu Singh ने रिमाइंडर बंद कर दिए हैं")
	if !strings.Contains(rep.Text, "याद दिला दिया") {
		t.Fatalf("the other overdue customer should still be reminded: %q", rep.Text)
	}
	if got := r.sentTo(pintu); len(got) != 0 {
		t.Fatalf("a reminder went to a customer who turned them off: %v", got)
	}
	for _, m := range r.reminders() {
		if m.CustomerName == "Pintu Singh" {
			t.Fatalf("a reminder was saved for a customer who turned them off: %+v", m)
		}
	}
	if len(r.sender.messages()) != 1 {
		t.Fatalf("want one reminder to the other overdue customer, got %v", r.sender.messages())
	}
}

func TestAShopWithNoNameIsCalledDukaan(t *testing.T) {
	r := newRig(t)
	r.exec(`UPDATE shops SET name = '' WHERE id = $1`, r.shop)
	if err := r.st.SetDistributorPhone(context.Background(), r.shop, "Gupta Traders", "919800000001"); err != nil {
		t.Fatal(err)
	}
	r.sender.setConnected(true)
	r.expect("aata ka order bhej do", "ऑर्डर भेजूँ")
	r.expect("haan, bhej do", "व्हाट्सऐप पर मिल गया")
	got := r.sentTo("919800000001")
	if len(got) != 1 || !strings.Contains(got[0], "*Dukaan* se naya order") || strings.Contains(got[0], "Aapki") {
		t.Fatalf("a nameless shop should be called Dukaan: %q", got)
	}
}

func TestARecipientWhoRunsAShopOnKayaIsToldToWriteToTheShop(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	r.ownedBy("Sharma ji", "919811110001")
	if err := r.st.SetDistributorPhone(ctx, r.shop, "Gupta Traders", "919800000001"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.st.CreateShop(ctx, "919800000001"); err != nil {
		t.Fatal(err)
	}
	r.sender.setConnected(true)
	r.expect("aata ka order bhej do", "ऑर्डर भेजूँ")
	r.expect("haan, bhej do", "व्हाट्सऐप पर मिल गया")
	got := r.sentTo("919800000001")
	if len(got) != 1 {
		t.Fatalf("want one order, got %v", r.sender.messages())
	}
	contains(t, "the order to a shopkeeper on Kaya", got[0], "apne aap bheja hai", "Jawab dena ho to seedha dukaan se baat kijiye")
	if strings.Contains(got[0], "Yahin jawab") {
		t.Fatalf("a member's reply goes to their own shop, so it must not be invited here:\n%s", got[0])
	}

	r.exec(`UPDATE customers SET phone = '+91 98000 00001' WHERE shop_id = $1 AND name = 'Ramesh Yadav'`, r.shop)
	r.expect("Ramesh bhaiya ko yaad dilao", "याद दिलाऊँ")
	r.expect("haan", "याद दिला दिया")
	got = r.sentTo("+91 98000 00001")
	if len(got) != 1 || strings.Contains(got[0], "Yahin jawab") {
		t.Fatalf("a member saved as +91 98000 00001 must not be asked to reply here either: %q", got)
	}
}
