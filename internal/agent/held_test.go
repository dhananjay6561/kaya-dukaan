package agent

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func (r *rig) finishSetup(name, owner string) *Reply {
	r.t.Helper()
	r.say(name)
	return r.say(owner)
}

func TestRepeatedEntryBeforeSetupIsWrittenOnce(t *testing.T) {
	r := newShopRig(t)
	r.say("Ramesh ne 200 ka udhaar liya")
	r.say("Ramesh ne 200 ka udhaar liya")
	r.finishSetup("Balaji Stores", "skip")
	if b, _ := r.balanceOf("Ramesh"); b != 200 {
		t.Fatalf("Ramesh %d, want 200", b)
	}
}

func TestEntryRepeatedAtTheOwnerQuestionIsWrittenOnce(t *testing.T) {
	r := newShopRig(t)
	r.say("Ramesh ne 200 ka udhaar liya")
	r.expect("Balaji Stores", "Balaji Stores ✨ बहुत प्यारा नाम है!\n📝 Ramesh के ₹200 अभी लिखने बाकी हैं।\n② आपको क्या बुलाऊँ?")
	r.expect("Ramesh ne 200 ka udhaar liya", "✅ लिख दिया!")
	if b, _ := r.balanceOf("Ramesh"); b != 200 {
		t.Fatalf("Ramesh %d, want 200", b)
	}
	if !r.shopNow().Onboarded {
		t.Fatal("setup did not finish")
	}
}

func TestHeldNamesOnlyMatchTheSameName(t *testing.T) {
	r := newShopRig(t)
	r.say("Ramesh ne 200 ka udhaar liya")
	r.say("Rakesh ne 100 ka udhaar liya")
	r.say("Ramesh Kumar ne 50 ka udhaar liya")
	r.say("Ramesh ne 30 ka udhaar liya")
	r.finishSetup("Balaji Stores", "skip")
	for name, want := range map[string]int64{"Ramesh": 230, "Rakesh": 100, "Ramesh Kumar": 50} {
		if b, ok := r.balanceOf(name); !ok || b != want {
			t.Errorf("%s: %d %v, want %d", name, b, ok, want)
		}
	}
}

func TestStackedEntriesKeepTheOrderSaid(t *testing.T) {
	r := newShopRig(t)
	r.say("Ramesh ne 200 ka udhaar liya")
	r.say("Ramesh ne 100 ka udhaar liya")
	rep := r.finishSetup("Balaji Stores", "skip")
	first, second := strings.Index(rep.Text, "✅ लिख दिया!"), strings.Index(rep.Text, "₹300")
	if first < 0 || second < 0 || first > second {
		t.Fatalf("entries out of order: %q", rep.Text)
	}
	data, _ := rep.Card.Data.(map[string]any)
	if rep.Card.Type != "entry" || data["amount"] != int64(100) || len(rep.Options) != 1 {
		t.Fatalf("the undo button should belong to the last entry written: %+v %v", rep.Card, rep.Options)
	}
}

func TestSetupHoldsAtMostTwentyEntries(t *testing.T) {
	r := newShopRig(t)
	want := int64(0)
	for i := range heldUpTo {
		r.say(fmt.Sprintf("Ramesh ne %d ka udhaar liya", 101+i))
		want += int64(101 + i)
	}
	rep := r.expect("Suresh ne 500 ka udhaar liya", "20")
	if strings.Contains(rep.Text, "Suresh") {
		t.Fatalf("an entry past the limit was promised: %q", rep.Text)
	}
	checkSpeakable(t, rep)
	r.finishSetup("Balaji Stores", "skip")
	if b, _ := r.balanceOf("Ramesh"); b != want {
		t.Fatalf("Ramesh %d, want %d", b, want)
	}
	if _, ok := r.balanceOf("Suresh"); ok {
		t.Fatal("an entry past the limit was written")
	}
}

func (r *rig) ageHeld(by string) {
	r.t.Helper()
	if _, err := r.pool.Exec(context.Background(),
		`UPDATE pending SET payload = jsonb_set(payload, '{held,0,at}', to_jsonb(now() - $2::interval)) WHERE shop_id = $1`, r.shop, by); err != nil {
		r.t.Fatal(err)
	}
}

func TestHeldEntryIsRemindedAfterAPause(t *testing.T) {
	r := newShopRig(t)
	r.say("Ramesh ne 200 ka udhaar liya")
	r.pause()
	rep := r.expect("hello", "📝 Ramesh के ₹200 अभी लिखने बाकी हैं।\n① आपकी दुकान का नाम क्या है?")
	if strings.Contains(rep.Text, "शुरू") {
		t.Fatalf("setup is not starting over: %q", rep.Text)
	}
	checkSpeakable(t, rep)
}

func TestHeldEntryExpiresAfterADay(t *testing.T) {
	r := newShopRig(t)
	r.say("Ramesh ne 200 ka udhaar liya")
	r.say("Suresh ne 100 ka udhaar liya")
	r.ageHeld("25 hours")
	rep := r.expect("Balaji Stores", "Ramesh के ₹200 एक दिन से ज़्यादा पुराने थे, इसलिए नहीं लिखे।")
	if !strings.Contains(rep.Text, "📝 Suresh के ₹100") {
		t.Fatalf("the fresh entry should still be waiting: %q", rep.Text)
	}
	r.say("skip")
	if _, ok := r.balanceOf("Ramesh"); ok {
		t.Fatal("an entry older than a day was written")
	}
	if b, _ := r.balanceOf("Suresh"); b != 100 {
		t.Fatalf("Suresh %d", b)
	}
}
