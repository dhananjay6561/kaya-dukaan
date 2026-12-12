package agent

import (
	"context"
	"testing"
)

func TestPendingKindsKeepTheirStoredNames(t *testing.T) {
	for k, want := range map[pendingKind]string{
		pendAskAmount: "ask_amount", pendAskCustomer: "ask_customer", pendChooseCustomer: "choose_customer",
		pendChooseKind: "choose_kind", pendCreateCustomer: "create_customer", pendChooseHelper: "choose_helper",
		pendConfirmHelper: "confirm_helper", pendSendOrder: "send_order", pendSendReminders: "send_reminders",
		pendOnboard: "onboard",
	} {
		if string(k) != want {
			t.Errorf("%q is stored as %q", want, k)
		}
		if _, known := k.asking(); !known {
			t.Errorf("%q has no question for the parser", k)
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
