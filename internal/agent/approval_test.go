package agent

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The only lines Kaya sends a contact without the owner's haan are these fixed replies to the
// contact's own message. Each may carry the shop's name and nothing else from the khata.
var contactReplies = map[string]string{
	"ack": cAck, "picked": cPicked, "shop off": cShopOff, "stopped": cStopped, "started": cStarted,
}

func TestContactRepliesCarryOnlyTheShopName(t *testing.T) {
	leak := regexp.MustCompile(`[0-9₹]|\+91|baaki|udhaar|jama|hisaab`)
	for name, tmpl := range contactReplies {
		if strings.Count(tmpl, "%") != 1 || !strings.Contains(tmpl, "%s") {
			t.Errorf("%s reply %q must have exactly one slot, the shop's name", name, tmpl)
		}
		if rest := strings.Replace(tmpl, "%s", "", 1); leak.MatchString(rest) {
			t.Errorf("%s reply %q carries more than the shop's name", name, tmpl)
		}
	}
	if strings.Count(cWhichShop, "%") != 1 || regexp.MustCompile(`₹|\+91|baaki|udhaar|jama`).MatchString(cWhichShop) {
		t.Errorf("the which-shop question %q may carry only the list of shop names", cWhichShop)
	}
	if got := fmt.Sprintf(cAck, "Apna Kirana Store"); got != "Ye message *Apna Kirana Store* ki taraf se tha. Aapka jawab unhe bhej diya hai." {
		t.Errorf("ack reads %q", got)
	}
}

// TestEverySendToAContactWaitsForTheOwner keeps the list of places in the agent and the WhatsApp
// wiring (cmd/dukaan) that send a WhatsApp message short and known: reminders and orders after
// the owner's haan, the cancel of an order the owner asked to undo, the queue of reminders the
// owner already approved, notes to the owner and the owner's 9 pm summary. Replies to the sender
// of a message go back as the handler's return value, not through these. Anything new that sends
// has to be added here on purpose.
func TestEverySendToAContactWaitsForTheOwner(t *testing.T) {
	allowed := map[string]string{
		"placeOrders":    "after the owner's haan to the order",
		"sendReminders":  "after the owner's haan to the reminders",
		"undo":           "the owner's own undo of a sent order",
		"FlushReminders": "reminders the owner already approved",
		"tellOwner":      "to the shop's owner",
		"helperJoined":   "to the shop's owner",
		"EmailAdded":     "to the shop's owner",
		"sendSummary":    "the owner's 9 pm summary",
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	wiring, err := filepath.Glob("../../cmd/dukaan/*.go")
	if err != nil || len(wiring) == 0 {
		t.Fatalf("cmd/dukaan not found: %v", err)
	}
	files = append(files, wiring...)
	fset := token.NewFileSet()
	var senders []string
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok && (sel.Sel.Name == "SendText" || sel.Sel.Name == "SendVoice") {
					if allowed[fn.Name.Name] == "" {
						t.Errorf("%s: %s sends a WhatsApp message; only approved paths may", fset.Position(sel.Pos()), fn.Name.Name)
					}
					senders = append(senders, fn.Name.Name)
				}
				return true
			})
		}
	}
	slices.Sort(senders)
	if want := []string{"EmailAdded", "FlushReminders", "helperJoined", "placeOrders", "sendReminders", "sendSummary", "tellOwner", "undo"}; !slices.Equal(slices.Compact(senders), want) {
		t.Fatalf("senders %v, want %v", slices.Compact(senders), want)
	}
}
