package agent

import (
	"context"
	"testing"

	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
)

// countedModel stands in for the model: it reads every line as in, and counts the lines it is asked.
type countedModel struct {
	in    nlu.Intent
	calls int
}

func (m *countedModel) Parse(context.Context, string, string, nlu.Context) (nlu.Intent, error) {
	m.calls++
	in := m.in
	in.Engine, in.Confidence = nlu.EngineLLM, 0.95
	return in, nil
}

func (*countedModel) Name() string { return nlu.EngineLLM }

func (r *rig) rulesFirst(in nlu.Intent) *countedModel {
	m := &countedModel{in: in}
	r.a.Parser, r.a.RulesFirst = m, true
	return m
}

func TestAClearLineIsWrittenWithoutTheModel(t *testing.T) {
	r := newRig(t)
	m := r.rulesFirst(nlu.Intent{Type: nlu.Unknown})
	rep := r.expect("Sharma ji ne 500 de diye", "₹500")
	if !rep.Saved || m.calls != 0 {
		t.Fatalf("saved %v after %d model calls, want it saved with none", rep.Saved, m.calls)
	}
	if rep.Intent == nil || rep.Intent.Engine != nlu.EngineRules {
		t.Fatalf("the reply does not say the built-in parser read it: %+v", rep.Intent)
	}
}

func TestAnUnclearLineStillGoesToTheModel(t *testing.T) {
	r := newRig(t)
	m := r.rulesFirst(nlu.Intent{Type: nlu.Payment, Customer: "Ramesh", Known: "Ramesh Yadav", Amount: 650})
	rep := r.say("Ramesh ne 650 diye")
	if m.calls != 1 || rep.Intent == nil || rep.Intent.Engine != nlu.EngineLLM {
		t.Fatalf("a shared name was read without the model: %d calls, %+v", m.calls, rep.Intent)
	}
	if rep.Saved || rep.Card == nil || rep.Card.Type != "choose" {
		t.Fatalf("the model's pick of a shared name was written: %q", rep.Text)
	}
}

func TestWithoutRulesFirstTheModelReadsEveryLine(t *testing.T) {
	r := newRig(t)
	m := &countedModel{in: nlu.Intent{Type: nlu.Payment, Customer: "Sharma ji", Known: "Suresh Sharma", Amount: 500}}
	r.a.Parser = m
	if rep := r.expect("Sharma ji ne 500 de diye", "₹500"); m.calls != 1 || rep.Intent.Engine != nlu.EngineLLM {
		t.Fatalf("%d model calls, engine %s", m.calls, rep.Intent.Engine)
	}
}

func TestAnOkReadByRulesStillSendsNothing(t *testing.T) {
	r := newRig(t)
	r.overdueWithPhones()
	m := r.rulesFirst(nlu.Intent{Type: nlu.Yes})
	r.expect("aaj ka hisaab sunao", "याद दिलाऊँ")
	r.expect("ok ji", remindAgain)
	r.nothingSent("ok ji")
	r.expect("haan ji", "याद दिला दिया")
	if m.calls != 0 {
		t.Fatalf("the model was asked %d times about a summary, an ok and a haan", m.calls)
	}
}
