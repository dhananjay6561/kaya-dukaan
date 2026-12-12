package agent

import (
	"context"
	"testing"

	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
)

type fixedParser struct{ in nlu.Intent }

func (f fixedParser) Parse(context.Context, string, string, nlu.Context) (nlu.Intent, error) {
	return f.in, nil
}

func (fixedParser) Name() string { return "fixed" }

func TestEveryIntentIsHandled(t *testing.T) {
	r := newRig(t)
	for _, it := range nlu.Intents() {
		if it == nlu.Unknown || it == nlu.Onboard {
			continue
		}
		r.a.Parser = fixedParser{nlu.Intent{Type: it, Confidence: 0.9}}
		rep := r.say("kuch bhi")
		if rep.Card != nil && rep.Card.Type == "unknown" {
			t.Errorf("%s is answered as an unknown message: %q", it, rep.Text)
		}
		if err := r.st.ClearPending(context.Background(), r.shop); err != nil {
			t.Fatal(err)
		}
		if err := r.st.SetPaused(context.Background(), r.shop, false); err != nil {
			t.Fatal(err)
		}
	}
}
