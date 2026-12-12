package agent

import (
	"context"
	"testing"

	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
)

func TestPendingKindsKeepTheirStoredNames(t *testing.T) {
	for k, want := range map[pendingKind][2]string{
		pendAskAmount:      {"ask_amount", "amount"},
		pendAskCustomer:    {"ask_customer", "customer name"},
		pendChooseCustomer: {"choose_customer", nlu.AskChoose},
		pendChooseKind:     {"choose_kind", "credit or payment"},
		pendCreateCustomer: {"create_customer", "confirm"},
		pendChooseHelper:   {"choose_helper", nlu.AskChoose},
		pendConfirmHelper:  {"confirm_helper", "confirm"},
		pendSendOrder:      {"send_order", "confirm"},
		pendSendReminders:  {"send_reminders", "confirm"},
		pendOnboard:        {"onboard", ""},
	} {
		if string(k) != want[0] {
			t.Errorf("%q is stored as %q", want[0], k)
		}
		if q, known := k.asking(); !known || q != want[1] {
			t.Errorf("%q asks the parser %q (known %v), want %q", k, q, known, want[1])
		}
	}
	if _, known := pendingKind("send_sms").asking(); known {
		t.Error("a kind Kaya never asks is known")
	}
}

func (r *rig) pending() string {
	r.t.Helper()
	p, err := r.st.GetPending(context.Background(), r.shop)
	if err != nil {
		r.t.Fatal(err)
	}
	if p == nil {
		return ""
	}
	return p.Kind
}

func TestAPendingQuestionKayaCannotAnswerIsDropped(t *testing.T) {
	for kind, payload := range map[string]any{
		"send_sms":          map[string]any{"said": "Ramesh ko SMS bhejo"},
		string(pendOnboard): map[string]any{"held": []map[string]any{{"said": "Ramesh ne 200 ka udhaar liya"}}},
	} {
		r := newRig(t)
		if err := r.st.SetPending(context.Background(), r.shop, kind, payload, nil); err != nil {
			t.Fatal(err)
		}
		r.say("haan")
		if k := r.pending(); k != "" {
			t.Errorf("%s: the question is still open after a reply: %q", kind, k)
		}
	}
}
