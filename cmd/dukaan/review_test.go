package main

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/dhananjay6561/kaya-dukaan/internal/agent"
)

func TestAHelperWhoSaidHelloFirstCanStillJoin(t *testing.T) {
	h := newHub(t)
	shopA := h.openShop(ownerA, "Shree Ganesh Kirana")
	h.expect(helperA, "namaste", "मैं काया हूँ")
	if n := h.shops(); n != 2 {
		t.Fatalf("%d shops after the helper's hello", n)
	}
	h.expect(helperA, h.code(ownerA), "Shree Ganesh Kirana में हेल्पर हैं")
	if shop, m := h.whoIs(helperA); shop.ID != shopA || !m.IsHelper() {
		t.Fatalf("the helper finds %+v as %+v", shop, m)
	}
	if n := h.shops(); n != 1 {
		t.Fatalf("the shop the helper only started was kept: %d shops", n)
	}

	code := h.code(ownerA)
	h.expect(helper2, "हेल्पर के फ़ोन से मुझे ये कोड भेजिए: "+code+"। ये दस मिनट चलेगा।", "में हेल्पर हैं")
}

func TestARemovedHelperCanBeAddedBack(t *testing.T) {
	h := newHub(t)
	shopA := h.openShop(ownerA, "Shree Ganesh Kirana")
	h.addHelper(ownerA, helperA)
	h.expect(ownerA, "98xxxx12 ko hatao", "को हटा दिया")
	h.expect(helperA, "Ramesh ne 200 udhaar liya", "मैं काया हूँ")
	code := h.code(ownerA)
	h.expect(helperA, code, "कोड एक बार और भेजिए")
	h.expect(helperA, code, "Shree Ganesh Kirana में हेल्पर हैं")
	if shop, m := h.whoIs(helperA); shop.ID != shopA || !m.IsHelper() {
		t.Fatalf("the re-added helper finds %+v as %+v", shop, m)
	}

	h.expect(ownerA, "98xxxx12 ko hatao", "को हटा दिया")
	h.openShop(helperA, "Verma General Store")
	h.expect(helperA, "Suresh ne 100 udhaar liya", "₹100")
	h.expect(helperA, h.code(ownerA), "पहले से एक दुकान से जुड़ा है")
}

func TestAHelperCodeIsNotKeptInTheChat(t *testing.T) {
	h := newHub(t)
	shopA := h.openShop(ownerA, "Shree Ganesh Kirana")
	code := h.code(ownerA)
	msgs, err := h.st.Messages(context.Background(), shopA, 100)
	if err != nil {
		t.Fatal(err)
	}
	last := msgs[len(msgs)-1]
	if strings.Contains(last.Text+last.Speak+string(last.Meta), code) || !strings.Contains(last.Text, "••••••") {
		t.Fatalf("the code was kept in the chat: %q %q %s", last.Text, last.Speak, last.Meta)
	}
	_, owner := h.whoIs(ownerA)
	if lt, err := h.st.LastTurn(context.Background(), shopA, 0x7fffffff, &owner.ID); err != nil || lt != nil && strings.Contains(lt.Reply, "कोड") {
		t.Fatalf("the code reply would be the model's previous turn: %+v (err %v)", lt, err)
	}
	h.expect(helperA, code, "में हेल्पर हैं")
}

func TestAHelperLeavesTheOwnersPlanWarning(t *testing.T) {
	h := newHub(t)
	shopA := h.openShop(ownerA, "Shree Ganesh Kirana")
	h.addHelper(ownerA, helperA)
	if err := h.st.MakeOverdue(context.Background(), shopA); err != nil {
		t.Fatal(err)
	}
	if got := h.expect(helperA, "Ramesh ne 200 udhaar liya", "₹200"); strings.Contains(got, "प्लान") {
		t.Fatalf("the helper got the plan warning: %q", got)
	}
	h.expect(ownerA, "Ramesh ka kitna baaki hai?", "आपका प्लान खत्म हो गया है")
}

func TestAHelpersQuestionHasNoDashboardButtons(t *testing.T) {
	h := newHub(t)
	shopA := h.openShop(ownerA, "Shree Ganesh Kirana")
	h.addHelper(ownerA, helperA)
	h.expect(helperA, "Ramesh ne 500 udhaar liya", "₹500")
	h.expect(helperA, "Ramesh 300", "उधार लिखूँ या जमा?")
	msgs, err := h.st.Messages(context.Background(), shopA, 100)
	if err != nil {
		t.Fatal(err)
	}
	if opts := options(t, msgs[len(msgs)-1].Meta); len(opts) != 0 {
		t.Fatalf("the helper's question kept buttons the owner would tap: %v", opts)
	}
	h.expect(ownerA, "Ramesh 300", "उधार लिखूँ या जमा?")
	if msgs, err = h.st.Messages(context.Background(), shopA, 100); err != nil {
		t.Fatal(err)
	}
	if opts := options(t, msgs[len(msgs)-1].Meta); len(opts) != 2 || opts[0] != "उधार" {
		t.Fatalf("the owner's question lost its buttons: %v", opts)
	}
}

func options(t *testing.T, meta []byte) []string {
	t.Helper()
	var m struct {
		Options []string `json:"options"`
	}
	if err := json.Unmarshal(meta, &m); err != nil {
		t.Fatal(err)
	}
	return m.Options
}

func TestARemovedHelperCannotWriteWithAStaleLookup(t *testing.T) {
	h := newHub(t)
	shopA := h.openShop(ownerA, "Shree Ganesh Kirana")
	h.addHelper(ownerA, helperA)
	_, helper := h.whoIs(helperA)
	h.expect(ownerA, "98xxxx12 ko hatao", "को हटा दिया")
	_, err := h.ag.Handle(context.Background(), shopA, agent.Input{Text: "Ramesh ne 200 udhaar liya", STTConfidence: -1, Source: "whatsapp", Member: helper})
	if !errors.Is(err, agent.ErrNotMember) {
		t.Fatalf("a removed helper's message in flight: %v", err)
	}
	if entries, err := h.st.Entries(context.Background(), shopA, 5); err != nil || len(entries) != 0 {
		t.Fatalf("a removed helper wrote %+v (err %v)", entries, err)
	}
}

func TestLastHelperHataoRemovesTheHelperNotTheEntry(t *testing.T) {
	h := newHub(t)
	h.openShop(ownerA, "Shree Ganesh Kirana")
	h.addHelper(ownerA, helperA)
	h.expect(helperA, "Ramesh ne 200 udhaar liya", "₹200")
	h.expect(ownerA, "last helper hatao", "98xxxx12 को हटा दूँ?")
	h.expect(ownerA, "haan", "98xxxx12 को हटा दिया")
	h.expect(ownerA, "Ramesh ka kitna baaki hai?", "₹200")
}

func TestRemovingTheOnlyHelperAsksFirst(t *testing.T) {
	h := newHub(t)
	h.openShop(ownerA, "Shree Ganesh Kirana")
	h.addHelper(ownerA, helperA)
	h.expect(ownerA, "helper hatao", "98xxxx12 को हटा दूँ?")
	h.expect(helperA, "haan", "किस बात के लिए")
	h.expect(ownerA, "nahi", "कैंसल कर दिया")
	if shop, _ := h.whoIs(helperA); shop == nil {
		t.Fatal("the helper was removed without a haan")
	}
	h.expect(ownerA, "helper hatao", "98xxxx12 को हटा दूँ?")
	h.expect(ownerA, "haan", "98xxxx12 को हटा दिया")
	if shop, _ := h.whoIs(helperA); shop != nil {
		t.Fatal("the helper is still in the shop after the haan")
	}
}

func TestEntriesSaidBeforeJoiningAreAskedForAgain(t *testing.T) {
	h := newHub(t)
	h.openShop(ownerA, "Shree Ganesh Kirana")
	h.expect(helperA, "Ramesh ne 200 udhaar liya", "मैं काया हूँ")
	code := h.code(ownerA)
	h.expect(helperA, code, "1 एंट्री", "हट जाएँगी", "कोड एक बार और भेजिए")
	if shop, m := h.whoIs(helperA); shop == nil || !m.IsOwner() || h.shops() != 2 {
		t.Fatalf("the started shop and its held entry went before the helper said yes: %+v as %+v", shop, m)
	}
	h.expect(helperA, code, "में हेल्पर हैं", "जुड़ने से पहले बोली 1 एंट्री नहीं लिखी गई, उन्हें फिर से बोलिए।")
	h.expect(helperA, "Ramesh ne 200 udhaar liya", "₹200")
}

func TestTheDashboardsOffLineIsTheOwners(t *testing.T) {
	h := newHub(t)
	shopA := h.openShop(ownerA, "Shree Ganesh Kirana")
	ctx := context.Background()
	if err := h.st.MakeSuspended(ctx, shopA); err != nil {
		t.Fatal(err)
	}
	shop, owner := h.whoIs(ownerA)
	if _, _, err := h.ag.SuspendedReply(ctx, shop, agent.Input{Text: "Ramesh ne 200 udhaar liya", Source: "web"}); err != nil {
		t.Fatal(err)
	}
	msgs, err := h.st.Messages(ctx, shopA, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range msgs[len(msgs)-2:] {
		if m.Member == nil || m.Member.MemberID != owner.ID {
			t.Fatalf("the dashboard's message %q is from %+v, want the owner", m.Text, m.Member)
		}
	}
}

func TestJoiningTellsTheDashboardsTheStartedShopIsGone(t *testing.T) {
	h := newHub(t)
	h.openShop(ownerA, "Shree Ganesh Kirana")
	h.send(helperA, "namaste")
	started, _ := h.whoIs(helperA)
	var mu sync.Mutex
	var changed []int64
	h.ag.OnChange = func(id int64) {
		mu.Lock()
		changed = append(changed, id)
		mu.Unlock()
	}
	h.expect(helperA, h.code(ownerA), "में हेल्पर हैं")
	mu.Lock()
	defer mu.Unlock()
	if !slices.Contains(changed, started.ID) {
		t.Fatalf("the deleted shop %d was never announced, only %v", started.ID, changed)
	}
}
