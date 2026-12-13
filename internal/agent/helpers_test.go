package agent

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/store"
)

// helper joins the rig's shop as a helper and returns the member.
func (r *rig) helper(phone string) *store.Member {
	r.t.Helper()
	ctx := context.Background()
	if err := r.st.AttachPhone(ctx, r.shop, "919800000001"); err != nil {
		r.t.Fatal(err)
	}
	owner, err := r.st.Owner(ctx, r.shop)
	if err != nil {
		r.t.Fatal(err)
	}
	code, err := r.st.NewJoinCode(ctx, r.shop, &owner.ID, time.Minute)
	if err != nil {
		r.t.Fatal(err)
	}
	_, m, err := r.st.Join(ctx, phone, code)
	if err != nil {
		r.t.Fatal(err)
	}
	return m
}

func (r *rig) as(m *store.Member, text string) *Reply {
	r.t.Helper()
	rep, err := r.a.Handle(context.Background(), r.shop, Input{Text: text, STTConfidence: -1, Source: "test", Member: m})
	if err != nil {
		r.t.Fatalf("%q: %v", text, err)
	}
	return rep
}

func TestAHelperIsNeverOfferedAnOrder(t *testing.T) {
	r := newRig(t)
	h := r.helper("919800000012")
	for _, text := range []string{"aata kitna bacha hai?", "2 bori cheeni bik gayi"} {
		rep := r.as(h, text)
		if strings.Contains(rep.Text, "ऑर्डर भेजूँ") || len(rep.Options) > 0 && rep.Options[0] == "हाँ, भेज दो" {
			t.Fatalf("%q offered a helper an order: %q %v", text, rep.Text, rep.Options)
		}
		if p, err := r.st.GetPending(context.Background(), r.shop); err != nil || p != nil && p.Kind == "send_order" {
			t.Fatalf("%q left an order waiting for a helper: %+v (err %v)", text, p, err)
		}
	}
	if rep := r.as(h, "aata kitna bacha hai?"); !strings.Contains(rep.Text, "Aata का स्टॉक कम है, सिर्फ़ 2 bori") {
		t.Fatalf("the helper was not told the stock: %q", rep.Text)
	}
	if rep := r.say("aata kitna bacha hai?"); !strings.Contains(rep.Text, "ऑर्डर भेजूँ") {
		t.Fatalf("the owner on the dashboard is still offered the order: %q", rep.Text)
	}
}

func TestOwnerAndHelperFollowUpsStayApart(t *testing.T) {
	r := newRig(t)
	h := r.helper("919800000012")
	r.as(h, "aata kitna bacha hai?")
	r.expect("Ramesh bhaiya ka kitna baaki hai?", "₹880")
	if rep := r.as(h, "aur cheeni?"); !strings.Contains(rep.Text, "Cheeni") {
		t.Fatalf("the helper's follow-up carried on the owner's question: %q", rep.Text)
	}
}

type fakeTranslate struct{ sent []string }

func (f *fakeTranslate) ChatJSON(_ context.Context, _, user string) (string, error) {
	f.sent = append(f.sent, user)
	return `{"text": "kannada: ` + strings.TrimPrefix(user, "Hinglish reply: ") + `"}`, nil
}

func TestAHelperCodeNeverGoesToTranslation(t *testing.T) {
	r := newRig(t)
	r.helper("919800000012")
	tr := &fakeTranslate{}
	r.a.Translate = tr
	owner, err := r.st.Owner(context.Background(), r.shop)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := r.a.Handle(context.Background(), r.shop, Input{Text: "helper jodo", Lang: "kn", STTConfidence: -1, Source: "test", Member: owner})
	if err != nil {
		t.Fatal(err)
	}
	code := rep.Card.Data.(map[string]any)["code"].(string)
	if len(tr.sent) != 1 || strings.Contains(tr.sent[0], code) {
		t.Fatalf("the code went to translation: %q", tr.sent)
	}
	if !strings.HasPrefix(rep.Text, "kannada: ") || !strings.Contains(rep.Text, code) {
		t.Fatalf("the translated reply lost the code: %q", rep.Text)
	}
	msgs, err := r.st.Messages(context.Background(), r.shop, 1)
	if err != nil || strings.Contains(msgs[0].Text, code) {
		t.Fatalf("the code was saved: %q (err %v)", msgs[0].Text, err)
	}
}

func TestOnlyAHelpersEntryTellsTheOwner(t *testing.T) {
	r := newRig(t)
	var told []int64
	r.a.OnHelperEntry = func(shopID int64) { told = append(told, shopID) }
	h := r.helper("919800000012")
	r.as(h, "Sharma ji ka kitna baaki hai?")
	if rep := r.say("Sharma ji ne 200 udhaar liya"); !rep.Saved {
		t.Fatalf("the owner's entry was not saved: %q", rep.Text)
	}
	if len(told) != 0 {
		t.Fatalf("told the owner of a question or their own entry: %v", told)
	}
	if rep := r.as(h, "Sharma ji ne 200 udhaar liya"); !rep.Saved {
		t.Fatalf("the helper's entry was not saved: %q", rep.Text)
	}
	if len(told) != 1 || told[0] != r.shop {
		t.Fatalf("told %v, want the shop once", told)
	}
}
