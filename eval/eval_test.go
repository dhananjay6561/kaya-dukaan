//go:build accuracy

// Package eval scores the built-in parser, and with a database the agent's decisions, against
// dataset.csv. It only runs with the accuracy build tag; see README.md.
package eval

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/dhananjay6561/kaya-dukaan/internal/agent"
	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
	"github.com/dhananjay6561/kaya-dukaan/internal/store"
)

type line struct {
	id, lang, text, intent string
	accept                 []string
	customer, kind         string
	amount                 int64
	hasAmount              bool
	product                string
	qty                    float64
	hasQty                 bool
	decision               string
}

func load(t *testing.T) []line {
	t.Helper()
	f, err := os.Open("dataset.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var out []line
	for _, r := range rows[1:] {
		l := line{id: r[0], lang: r[1], text: r[3], intent: r[4], customer: r[6], kind: r[8], product: r[9], decision: r[11]}
		if r[5] != "" {
			l.accept = strings.Split(r[5], "|")
		}
		if r[7] != "" {
			l.amount, err = strconv.ParseInt(r[7], 10, 64)
			l.hasAmount = err == nil
		}
		if r[10] != "" {
			l.qty, err = strconv.ParseFloat(r[10], 64)
			l.hasQty = err == nil
		}
		out = append(out, l)
	}
	return out
}

func demoContext() nlu.Context {
	customers, products, distributors := store.DemoNames()
	c := nlu.Context{Distributors: distributors}
	for i, n := range customers {
		c.Customers = append(c.Customers, nlu.Candidate{ID: int64(i + 1), Name: n.Name, Aliases: n.Aliases})
	}
	for i, n := range products {
		c.Products = append(c.Products, nlu.Candidate{ID: int64(i + 1), Name: n.Name, Aliases: n.Aliases})
	}
	return c
}

var entryIntents = map[string]bool{nlu.AddCredit: true, nlu.Payment: true}
var namedIntents = map[string]bool{nlu.AddCredit: true, nlu.Payment: true, nlu.Balance: true, nlu.Undo: true}

// customerOK checks the name the parser read against the expected one: a customer's full name,
// AMBIG:<name> for a name two khatas share, or NEW:<name> for someone not in the khata.
func customerOK(said, want string, cands []nlu.Candidate) bool {
	one, ties := nlu.Resolve(nlu.FindNames(nlu.Tokens(said), cands))
	switch {
	case strings.HasPrefix(want, "AMBIG:"):
		return len(ties) > 1
	case strings.HasPrefix(want, "NEW:"):
		return strings.TrimSpace(said) != "" && one == nil && len(ties) == 0
	}
	return one != nil && one.Name == want
}

type score struct {
	lines, pass, intent, amountLines, amount, wrongAmount int
	// sure counts lines read plainly enough that the model is skipped (nlu.Sure); sureWrong, those
	// of them the parser got wrong.
	sure, sureWrong int
}

func (s *score) add(o score) {
	s.lines += o.lines
	s.pass += o.pass
	s.intent += o.intent
	s.amountLines += o.amountLines
	s.amount += o.amount
	s.wrongAmount += o.wrongAmount
	s.sure += o.sure
	s.sureWrong += o.sureWrong
}

func asked(model bool) string {
	if model {
		return "yes"
	}
	return "no"
}

func mark(ok bool) string {
	if ok {
		return "✓"
	}
	return "✗"
}

func short(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// TestAccuracyRules runs the built-in parser over every line and prints a table and a summary by
// language. A line passes when its intent, and every amount, customer, product and quantity the
// line expects, are read right. A wrong amount read is an amount that is not the one said, or any
// amount for an entry that said none.
func TestAccuracyRules(t *testing.T) {
	lines := load(t)
	c := demoContext()
	ctx := context.Background()
	byLang := map[string]*score{}
	var langs []string
	fmt.Printf("\n%-4s %-14s %-2s %-5s %-26s %-16s %-16s %-18s %s\n", "id", "lang", "", "model", "intent (want)", "amount (want)", "customer", "product/qty", "text")
	for _, l := range lines {
		got, err := nlu.Rules{}.Parse(ctx, l.text, "", c)
		if err != nil {
			t.Fatal(err)
		}
		var s score
		s.lines = 1
		sure := nlu.Sure(got, l.text, c)
		if sure {
			s.sure = 1
		}
		intentOK := got.Type == l.intent || slices.Contains(l.accept, got.Type)
		if intentOK {
			s.intent = 1
		}
		ok := intentOK
		amountCol := ""
		if l.hasAmount || entryIntents[l.intent] {
			s.amountLines = 1
			amountOK := got.Amount == l.amount
			if amountOK {
				s.amount = 1
			} else if got.Amount != 0 {
				s.wrongAmount = 1
			}
			ok = ok && amountOK
			amountCol = fmt.Sprintf("%s %d (%d)", mark(amountOK), got.Amount, l.amount)
		}
		custCol := ""
		if l.customer != "" && namedIntents[l.intent] {
			custOK := customerOK(got.Customer, l.customer, c.Customers)
			ok = ok && custOK
			custCol = mark(custOK) + " " + got.Customer
		}
		prodCol := ""
		if l.product != "" {
			prodOK := got.Product == l.product && (!l.hasQty || got.Qty == l.qty)
			ok = ok && prodOK
			prodCol = fmt.Sprintf("%s %s %g", mark(prodOK), got.Product, got.Qty)
		}
		if ok {
			s.pass = 1
		} else if sure {
			s.sureWrong = 1
		}
		if byLang[l.lang] == nil {
			byLang[l.lang] = &score{}
			langs = append(langs, l.lang)
		}
		byLang[l.lang].add(s)
		fmt.Printf("%-4s %-14s %-2s %-5s %-26s %-16s %-16s %-18s %s\n", l.id, l.lang, mark(ok), asked(!sure),
			fmt.Sprintf("%s %s (%s)", mark(intentOK), got.Type, l.intent), amountCol, short(custCol, 16), short(prodCol, 18), short(l.text, 60))
	}
	var all score
	fmt.Printf("\n%-14s %6s %10s %10s %12s %14s %12s %12s\n", "language", "lines", "all right", "intent", "amount", "wrong amounts", "skip model", "skip, wrong")
	for _, lang := range langs {
		s := byLang[lang]
		all.add(*s)
		printScore(lang, s)
	}
	printScore("total", &all)
}

func printScore(name string, s *score) {
	fmt.Printf("%-14s %6d %10d %10d %12s %14d %12d %12d\n", name, s.lines, s.pass, s.intent, fmt.Sprintf("%d/%d", s.amount, s.amountLines), s.wrongAmount, s.sure, s.sureWrong)
}

type quiet struct{}

func (quiet) Connected() bool                                { return false }
func (quiet) SendText(context.Context, string, string) error { return nil }

// model stands in for the model without calling it: it reads with the built-in parser, so every
// decision is the built-in parser's, and counts the lines it is asked about.
type model struct{ calls *int }

func (m model) Parse(ctx context.Context, text, lang string, c nlu.Context) (nlu.Intent, error) {
	*m.calls++
	return nlu.Rules{}.Parse(ctx, text, lang, c)
}

func (model) Name() string { return nlu.EngineLLM }

// TestAccuracyAgent sends every line to the agent, with the built-in parser, on a fresh demo shop,
// and scores what it did: saved an entry, moved stock, asked a question (anything left waiting
// for an answer), or only replied. A line that expects an answer or nothing is right when nothing
// was written. It needs KD_TEST_DB. A wrong amount written is an entry saved with an amount that
// is not the one said; a wrong write is any entry saved where the line expects a question or no
// write at all, or saved to the wrong customer or as the wrong kind. The agent reads rules first,
// as it does with a model key, and the model column says whether the line would still have gone
// to the model.
func TestAccuracyAgent(t *testing.T) {
	lines := load(t)
	ctx := context.Background()
	st := store.New(dbtest.New(t))
	calls := 0
	a := &agent.Agent{Store: st, Parser: model{&calls}, Fallback: nlu.Rules{}, RulesFirst: true, Sender: quiet{}, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), RateLimit: 100000}
	if err := st.SeedDemo(ctx); err != nil {
		t.Fatal(err)
	}
	type tally struct{ lines, right, wrongAmount, wrongWrite, skip, skipWrong int }
	byLang := map[string]*tally{}
	var langs []string
	fmt.Printf("\n%-4s %-14s %-2s %-5s %-18s %-30s %s\n", "id", "lang", "", "model", "did (want)", "written", "text")
	for _, l := range lines {
		if err := st.ResetDemo(ctx); err != nil {
			t.Fatal(err)
		}
		shop, err := st.DemoShop(ctx)
		if err != nil {
			t.Fatal(err)
		}
		before, err := st.EntriesEver(ctx, shop.ID)
		if err != nil {
			t.Fatal(err)
		}
		stockBefore := stocks(t, st, shop.ID)
		callsBefore := calls
		if _, err := a.Handle(ctx, shop.ID, agent.Input{Text: l.text, STTConfidence: -1, Source: "eval"}); err != nil {
			t.Fatalf("%s: %v", l.id, err)
		}
		after, err := st.EntriesEver(ctx, shop.ID)
		if err != nil {
			t.Fatal(err)
		}
		did, written := "reply", ""
		var e *store.Entry
		switch {
		case after > before:
			did = "save"
			es, err := st.Entries(ctx, shop.ID, 1)
			if err != nil || len(es) == 0 {
				t.Fatalf("%s: the new entry is missing (%v)", l.id, err)
			}
			e = &es[0]
			written = fmt.Sprintf("%s %s %d", e.CustomerName, e.Kind, e.Amount)
		case !maps.Equal(stockBefore, stocks(t, st, shop.ID)):
			did = "stock"
		default:
			p, err := st.GetPending(ctx, shop.ID)
			if err != nil {
				t.Fatal(err)
			}
			if p != nil {
				did = "ask"
				if p.Kind == "send_order" {
					did = "order_ask"
				}
			}
		}
		want := l.decision
		right := did == want
		if want == "answer" || want == "none" {
			right = e == nil && did != "stock"
		}
		wrongAmount, wrongWrite := false, false
		if e != nil {
			wrongAmount = !l.hasAmount || e.Amount != l.amount
			wrongWrite = want != "save" || e.CustomerName != l.customer || e.Kind != l.kind
			right = right && !wrongAmount && !wrongWrite
		}
		if byLang[l.lang] == nil {
			byLang[l.lang] = &tally{}
			langs = append(langs, l.lang)
		}
		tl := byLang[l.lang]
		tl.lines++
		if right {
			tl.right++
		}
		if wrongAmount {
			tl.wrongAmount++
		}
		if wrongWrite {
			tl.wrongWrite++
		}
		skipped := calls == callsBefore
		if skipped {
			tl.skip++
			if !right {
				tl.skipWrong++
			}
		}
		fmt.Printf("%-4s %-14s %-2s %-5s %-18s %-30s %s\n", l.id, l.lang, mark(right), asked(!skipped), fmt.Sprintf("%s (%s)", did, want), short(written, 30), short(l.text, 60))
	}
	var all tally
	fmt.Printf("\n%-14s %6s %8s %20s %12s %12s %12s\n", "language", "lines", "right", "wrong amounts written", "wrong writes", "skip model", "skip, wrong")
	for _, lang := range append(langs, "total") {
		tl := &all
		if lang != "total" {
			tl = byLang[lang]
			all.lines += tl.lines
			all.right += tl.right
			all.wrongAmount += tl.wrongAmount
			all.wrongWrite += tl.wrongWrite
			all.skip += tl.skip
			all.skipWrong += tl.skipWrong
		}
		fmt.Printf("%-14s %6d %8d %20d %12d %12d %12d\n", lang, tl.lines, tl.right, tl.wrongAmount, tl.wrongWrite, tl.skip, tl.skipWrong)
	}
}

func stocks(t *testing.T, st *store.Store, shopID int64) map[string]float64 {
	t.Helper()
	ps, err := st.Products(context.Background(), shopID)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]float64{}
	for _, p := range ps {
		out[p.Name] = p.Stock
	}
	return out
}
