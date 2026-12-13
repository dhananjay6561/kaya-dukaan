package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
)

const (
	remindAgain = "याद दिलाऊँ? भेजना हो तो 'हाँ' बोलिए।"
	orderAgain  = "ऑर्डर भेजूँ? भेजना हो तो 'हाँ' बोलिए।"
)

func (r *rig) overdueWithPhones() {
	r.t.Helper()
	r.exec(`UPDATE customers SET phone = '9198000000' || lpad(id::text, 2, '0')`)
	r.sender.setConnected(true)
}

func (r *rig) nothingSent(after string) {
	r.t.Helper()
	if got := r.sender.messages(); len(got) != 0 {
		r.t.Fatalf("after %q something went out: %q", after, got)
	}
	if got := r.reminders(); len(got) != 0 {
		r.t.Fatalf("after %q reminders were made: %+v", after, got)
	}
	if got := r.orders(); len(got) != 0 {
		r.t.Fatalf("after %q orders were made: %+v", after, got)
	}
}

func TestAnOkAfterTheNightlySummarySendsNothing(t *testing.T) {
	r := newRig(t)
	r.overdueWithPhones()
	rep, err := r.a.DailySummary(context.Background(), r.shop, "scheduled")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rep.Text, "इनको याद दिलाऊँ?") {
		t.Fatalf("the summary should ask about the overdue customers: %q", rep.Text)
	}
	for _, text := range []string{"Ok", "👍", "theek hai", "ठीक है", "noted"} {
		rep := r.expect(text, remindAgain)
		if rep.Speak != "याद दिलाऊँ? भेजना हो तो हाँ बोलिए।" {
			t.Fatalf("%q: spoken %q", text, rep.Speak)
		}
		r.nothingSent(text)
	}
	r.expect("haan", "याद दिला दिया")
	if len(r.sender.messages()) == 0 {
		t.Fatal("the haan sent no reminders")
	}
}

func TestAnOkToAnOrderSendsNothing(t *testing.T) {
	r := newRig(t)
	if err := r.st.SetDistributorPhone(context.Background(), r.shop, "Gupta Traders", "919800000001"); err != nil {
		t.Fatal(err)
	}
	r.sender.setConnected(true)
	r.expect("aata ka order bhej do", "ऑर्डर भेजूँ")
	for _, text := range []string{"theek hai", "ok", "👍", "sahi"} {
		rep := r.expect(text, orderAgain)
		if rep.Card == nil || rep.Card.Type != "order_confirm" || len(rep.Options) == 0 || rep.Options[0] != "हाँ, भेज दो" {
			t.Fatalf("%q: the order should be shown again with its buttons: %+v %q", text, rep.Card, rep.Options)
		}
		r.nothingSent(text)
	}
	r.expect("haan bhej do", "व्हाट्सऐप पर मिल गया")
	if got := r.sentTo("919800000001"); len(got) != 1 {
		t.Fatalf("want one order sent, got %q", got)
	}
}

func TestAnOkInEnglishAsksAgainInEnglish(t *testing.T) {
	r := newRig(t)
	if err := r.st.SetLang(context.Background(), r.shop, "en"); err != nil {
		t.Fatal(err)
	}
	r.overdueWithPhones()
	r.expect("today's summary", "Shall I remind them?")
	rep := r.expect("ok", "Send reminders? Say 'yes' to send them.")
	if rep.Speak != "Send reminders? Say yes to send them." {
		t.Fatalf("spoken %q", rep.Speak)
	}
	r.nothingSent("ok")
	r.expect("yes", "Reminded")
}

func TestAnOkWithNothingOpenGetsAShortOkay(t *testing.T) {
	r := newRig(t)
	for _, text := range []string{"ok", "Ok", "👍", "theek hai", "ठीक है", "achha", "haan", "हाँ", "nahi"} {
		rep := r.say(text)
		if rep.Text != "👍 ठीक है!" || rep.Speak != "ठीक है!" {
			t.Fatalf("%q: got %q, spoken %q", text, rep.Text, rep.Speak)
		}
	}
	if err := r.st.SetLang(context.Background(), r.shop, "en"); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"okay", "yes", "done", "👍"} {
		rep := r.say(text)
		if rep.Text != "👍 Okay!" || rep.Speak != "Okay!" {
			t.Fatalf("%q: got %q, spoken %q", text, rep.Text, rep.Speak)
		}
	}
}

func TestAnOkStillOpensANewKhata(t *testing.T) {
	for _, text := range []string{"ok", "theek hai", "👍", "ठीक है"} {
		r := newRig(t)
		r.expect("Kamla didi ne 300 ka udhaar liya", "नया खाता खोलूँ")
		r.expect(text, "Kamla didi के खाते में ₹300")
	}
}

func TestEveryYesButtonStillConfirms(t *testing.T) {
	r := newRig(t)
	if err := r.st.SetDistributorPhone(context.Background(), r.shop, "Gupta Traders", "919800000001"); err != nil {
		t.Fatal(err)
	}
	r.overdueWithPhones()
	for i, button := range []string{"Haan", "Haan, bhej do", "हाँ", "हाँ, भेज दो", "Yes, send it"} {
		r.expect("aata ka order bhej do", "ऑर्डर भेजूँ")
		r.say(button)
		if got := r.sentTo("919800000001"); len(got) != i+1 {
			t.Fatalf("%q: want %d orders sent, got %d", button, i+1, len(got))
		}
	}
	for _, button := range []string{"Haan, yaad dilao", "हाँ, याद दिलाओ", "Yes, remind them"} {
		before := len(r.reminders())
		r.expect("aaj ka hisaab sunao", "याद दिलाऊँ")
		r.say(button)
		if len(r.reminders()) == before {
			t.Fatalf("%q sent no reminders", button)
		}
	}
}

type modelSays string

func (m modelSays) ChatJSON(context.Context, string, string) (string, error) { return string(m), nil }

func TestTheModelsAckOrYesToAnOkSendsNothing(t *testing.T) {
	for _, out := range []string{`{"intent":"ack","confidence":0.95}`, `{"intent":"yes","confidence":0.95}`} {
		r := newRig(t)
		r.overdueWithPhones()
		r.expect("aaj ka hisaab sunao", "याद दिलाऊँ")
		r.a.Parser = nlu.LLM{Client: modelSays(out)}
		r.expect("ok ji", remindAgain)
		r.nothingSent(out)
		r.a.Parser = nlu.LLM{Client: modelSays(`{"intent":"yes","confidence":0.95}`)}
		r.expect("haan ji", "याद दिला दिया")
	}
}

func TestAFollowUpLooksPastAnOk(t *testing.T) {
	r := newRig(t)
	r.expect("aate ki kitni bori bachi hai?", "Aata का स्टॉक कम है")
	r.expect("ok", orderAgain)
	r.expect("nahi", "कैंसल")
	r.expect("aur cheeni?", "Cheeni")
}
