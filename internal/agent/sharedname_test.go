package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
)

func TestASharedNameIsAskedAboutEvenWhenTheModelPicksOne(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		text  string
		model modelReads
	}{
		{"Ramesh ne 650 diye", modelReads{Type: nlu.Payment, Customer: "Ramesh", Known: "Ramesh Yadav", Amount: 650}},
		{"Ramesh ka 340 udhaar likh do", modelReads{Type: nlu.AddCredit, Customer: "Ramesh", Known: "Ramesh Kumar", Amount: 340}},
		{"Ramesh ne 650 diye", modelReads{Type: nlu.Payment, Customer: "Ramesh Yadav", Amount: 650}},
		{"रमेश ने 650 दिए", modelReads{Type: nlu.Payment, Customer: "रमेश", Known: "Ramesh Yadav", Amount: 650}},
	} {
		r := newRig(t)
		r.a.Parser = c.model
		before, err := r.st.EntriesEver(ctx, r.shop)
		if err != nil {
			t.Fatal(err)
		}
		rep := r.say(c.text)
		if rep.Card == nil || rep.Card.Type != "choose" || !strings.Contains(rep.Text, "Ramesh Yadav") || !strings.Contains(rep.Text, "Ramesh Kumar") {
			t.Errorf("%q with the model's %+v: got %q, want Kaya to ask which Ramesh", c.text, c.model, rep.Text)
		}
		if after, err := r.st.EntriesEver(ctx, r.shop); err != nil || after != before {
			t.Errorf("%q: entries went from %d to %d (err %v)", c.text, before, after, err)
		}
	}
}

func TestTheModelsPickStandsWhenTheNameSaidIsOnlyOne(t *testing.T) {
	for _, c := range []struct {
		text  string
		model modelReads
		want  string
	}{
		{"Ramesh bhaiya ne 650 diye", modelReads{Type: nlu.Payment, Customer: "Ramesh bhaiya", Known: "Ramesh Yadav", Amount: 650}, "₹650"},
		{"Ramesh Kumar ka 340 likh do", modelReads{Type: nlu.AddCredit, Customer: "Ramesh Kumar", Known: "Ramesh Kumar", Amount: 340}, "₹340"},
		{"Sharma ji aur Fatima didi aaye the, Sharma ji ne 430 diye", modelReads{Type: nlu.Payment, Customer: "Sharma ji", Known: "Suresh Sharma", Amount: 430}, "₹430"},
	} {
		r := newRig(t)
		r.a.Parser = c.model
		if rep := r.say(c.text); !rep.Saved || !strings.Contains(rep.Text, c.want) {
			t.Errorf("%q: got %q (saved %v), want it written", c.text, rep.Text, rep.Saved)
		}
	}
}
