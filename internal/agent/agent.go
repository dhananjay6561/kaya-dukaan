package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
	"github.com/dhananjay6561/kaya-dukaan/internal/store"
)

const (
	minHeard   = 0.35 // speech-to-text clarity below this is treated as noise
	minSure    = 0.7  // intent confidence below this never writes to the khata
	undoWindow = 10 * time.Minute
)

// Sender delivers messages to other people (distributors, customers) over WhatsApp.
type Sender interface {
	Connected() bool
	SendText(ctx context.Context, phone, text string) error
}

type Agent struct {
	// RateLimit caps messages per shop per RateWindow, so nobody can flood Kaya or run up the
	// model bill. Zero means the defaults below.
	RateLimit  int
	RateWindow time.Duration

	rmu  sync.Mutex
	hits map[int64][]time.Time

	lmu   sync.Mutex
	locks map[int64]*sync.Mutex

	Store     *store.Store
	Parser    nlu.Parser
	Fallback  nlu.Parser
	Translate nlu.ChatJSON
	Sender    Sender
	OnChange  func(shopID int64)
	Log       *slog.Logger
}

type Input struct {
	Text          string
	Lang          string
	STTConfidence float64 // -1 when unknown
	AudioID       *int64
	Source        string
}

type Card struct {
	Type string `json:"type"`
	Data any    `json:"data,omitempty"`
}

type Reply struct {
	Text    string      `json:"text"`
	Speak   string      `json:"speak"`
	Lang    string      `json:"lang"`
	Card    *Card       `json:"card,omitempty"`
	Options []string    `json:"options,omitempty"`
	Intent  *nlu.Intent `json:"intent,omitempty"`
	Saved   bool        `json:"saved"`
	Free    bool        `json:"-"`
}

type shopData struct {
	customers    []store.Customer
	products     []store.Product
	distributors []store.Distributor
}

func (d shopData) customerCands() []nlu.Candidate {
	out := make([]nlu.Candidate, len(d.customers))
	for i, c := range d.customers {
		out[i] = nlu.Candidate{ID: c.ID, Name: c.Name, Aliases: c.Aliases}
	}
	return out
}

func (d shopData) customer(id int64) *store.Customer {
	for i := range d.customers {
		if d.customers[i].ID == id {
			return &d.customers[i]
		}
	}
	return nil
}

func (d shopData) distributor(id *int64) *store.Distributor {
	if id == nil {
		return nil
	}
	for i := range d.distributors {
		if d.distributors[i].ID == *id {
			return &d.distributors[i]
		}
	}
	return nil
}

// lockShop serialises a shop's messages: a quick "haan" must not race the message it answers.
func (a *Agent) lockShop(shopID int64) func() {
	a.lmu.Lock()
	if a.locks == nil {
		a.locks = map[int64]*sync.Mutex{}
	}
	m := a.locks[shopID]
	if m == nil {
		m = &sync.Mutex{}
		a.locks[shopID] = m
	}
	a.lmu.Unlock()
	m.Lock()
	return m.Unlock
}

// Handle takes one thing the owner said and returns Kaya's reply. Both sides are kept as messages.
func (a *Agent) Handle(ctx context.Context, shopID int64, in Input) (*Reply, error) {
	defer a.lockShop(shopID)()
	shop, err := a.Store.Shop(ctx, shopID)
	if err != nil {
		return nil, err
	}
	if shop == nil {
		return nil, errors.New("shop not found")
	}
	if strings.TrimSpace(in.Text) != "" || in.AudioID != nil {
		text := strings.TrimSpace(in.Text)
		if text == "" {
			text = "…"
		}
		if _, err := a.Store.AddMessage(ctx, shopID, store.Message{Role: "owner", Text: text, Lang: in.Lang, AudioID: in.AudioID, Source: in.Source}); err != nil {
			return nil, err
		}
	}
	r, err := a.respond(ctx, shop, in)
	if err != nil {
		return nil, err
	}
	a.finish(ctx, r)
	meta, _ := json.Marshal(map[string]any{"card": r.Card, "options": r.Options, "intent": r.Intent, "saved": r.Saved})
	if _, err := a.Store.AddMessage(ctx, shopID, store.Message{Role: "kaya", Text: r.Text, Speak: r.Speak, Lang: r.Lang, Source: in.Source, Meta: meta}); err != nil {
		return nil, err
	}
	a.changed(shopID)
	return r, nil
}

// allow records one message for the shop and reports whether it is within the rate limit.
func (a *Agent) allow(shopID int64, now time.Time) bool {
	limit, window := a.RateLimit, a.RateWindow
	if limit <= 0 {
		limit = 20
	}
	if window <= 0 {
		window = time.Minute
	}
	a.rmu.Lock()
	defer a.rmu.Unlock()
	if a.hits == nil {
		a.hits = map[int64][]time.Time{}
	}
	kept := a.hits[shopID][:0]
	for _, t := range a.hits[shopID] {
		if now.Sub(t) < window {
			kept = append(kept, t)
		}
	}
	if len(kept) >= limit {
		a.hits[shopID] = kept
		return false
	}
	a.hits[shopID] = append(kept, now)
	return true
}

func (a *Agent) changed(shopID int64) {
	if a.OnChange != nil {
		a.OnChange(shopID)
	}
}

func say(l line, lang string) *Reply {
	text, speak := l.in(lang)
	return &Reply{Text: text, Speak: speak, Lang: lang}
}

func (r *Reply) with(card string, data any, options ...string) *Reply {
	r.Card = &Card{Type: card, Data: data}
	r.Options = options
	return r
}

func (a *Agent) load(ctx context.Context, shopID int64) (shopData, error) {
	var d shopData
	var err error
	if d.customers, err = a.Store.Customers(ctx, shopID); err != nil {
		return d, err
	}
	if d.products, err = a.Store.Products(ctx, shopID); err != nil {
		return d, err
	}
	d.distributors, err = a.Store.Distributors(ctx, shopID)
	return d, err
}

func (a *Agent) parse(ctx context.Context, text, lang string, pc nlu.Context) nlu.Intent {
	if a.Parser != nil {
		in, err := a.Parser.Parse(ctx, text, lang, pc)
		if err == nil {
			return in
		}
		a.Log.Warn("llm parse failed, using built-in parser", "err", err)
	}
	in, _ := a.Fallback.Parse(ctx, text, lang, pc)
	return in
}

func askingFor(p *store.Pending) string {
	if p == nil {
		return ""
	}
	switch p.Kind {
	case "choose_customer":
		return "choose"
	case "ask_amount":
		return "amount"
	case "ask_customer":
		return "customer name"
	case "choose_kind":
		return "credit or payment"
	case "onboard":
		return ""
	}
	return "confirm"
}

func (a *Agent) respond(ctx context.Context, shop *store.Shop, in Input) (*Reply, error) {
	text := strings.TrimSpace(in.Text)
	lang := in.Lang
	if lang == "" || lang == "auto" {
		lang = shop.Lang
	}
	if text == "" || (in.STTConfidence >= 0 && in.STTConfidence < minHeard) {
		return say(lUnclear, replyLang(lang, text)).with("unclear", map[string]any{"heard": text}), nil
	}
	if !a.allow(shop.ID, time.Now()) {
		return say(lSlowDown, replyLang(lang, text)).with("limited", nil), nil
	}
	text, fits := nlu.CleanInput(text)
	if !fits {
		return say(lTooLong, replyLang(lang, text)).with("too_long", nil), nil
	}
	in.Text = text
	pending, err := a.Store.GetPending(ctx, shop.ID)
	if err != nil {
		return nil, err
	}

	if !shop.Onboarded && (pending == nil || pending.Kind != "onboard") {
		if err := a.Store.SetPending(ctx, shop.ID, "onboard", map[string]any{}); err != nil {
			return nil, err
		}
		return say(lWelcome, replyLang(lang, text)).with("welcome", nil), nil
	}

	data, err := a.load(ctx, shop.ID)
	if err != nil {
		return nil, err
	}
	pc := nlu.Context{Customers: data.customerCands(), Asking: askingFor(pending), Onboarding: !shop.Onboarded}
	for _, p := range data.products {
		pc.Products = append(pc.Products, nlu.Candidate{ID: p.ID, Name: p.Name, Aliases: p.Aliases})
	}
	for _, d := range data.distributors {
		pc.Distributors = append(pc.Distributors, d.Name)
	}
	if last, err := a.Store.LastTurn(ctx, shop.ID, 10*time.Minute); err == nil && last != nil {
		pc.PrevIntent, pc.PrevProduct, pc.PrevCustomer, pc.PrevReply = last.Intent, last.Product, last.Customer, last.Reply
	}
	hint := in.Lang
	if hint == "" || hint == "auto" {
		hint = shop.Lang
	}
	intent := a.parse(ctx, text, hint, pc)
	if detected := nlu.DetectLang(text); detected != "" && (intent.Engine != "groq-llm" || intent.Lang == "" || nativeScript[detected]) {
		intent.Lang = detected
	}
	if intent.Lang == "" {
		intent.Lang = hint
	}
	lang = intent.Lang
	t := turn{a: a, shop: shop, data: data, in: in, intent: &intent, lang: lang, text: text}

	if !shop.Onboarded {
		return t.onboard(ctx)
	}
	// A paused Kaya does nothing, not even finish a question she asked before the pause.
	if shop.Paused && intent.Type != nlu.Resume && intent.Type != nlu.Status {
		return t.tag(say(lIsPaused, lang).with("paused", nil)), nil
	}
	if pending != nil {
		r, err := t.resolvePending(ctx, pending)
		if r != nil || err != nil {
			return t.tag(r), err
		}
	}
	r, err := t.dispatch(ctx)
	return t.tag(r), err
}

// nativeScript languages are recognised from their own script, which is more certain than any guess.
var nativeScript = map[string]bool{"kn": true, "ta": true, "te": true, "bn": true, "gu": true, "ml": true}

func replyLang(lang, text string) string {
	return nlu.LangOr(text, lang)
}

type turn struct {
	a      *Agent
	shop   *store.Shop
	data   shopData
	in     Input
	intent *nlu.Intent
	lang   string
	text   string
}

func (t *turn) tag(r *Reply) *Reply {
	if r != nil {
		r.Intent = t.intent
		if r.Lang == "" {
			r.Lang = t.lang
		}
	}
	return r
}

func (t *turn) say(l line) *Reply { return say(l, t.lang) }

func (t *turn) dispatch(ctx context.Context) (*Reply, error) {
	in := t.intent
	switch in.Type {
	case nlu.AddCredit, nlu.Payment:
		return t.write(ctx, in.Type, in.Amount, in.Items)
	case nlu.Balance:
		return t.balance(ctx)
	case nlu.Reorder:
		return t.reorder(ctx)
	case nlu.Stock:
		return t.stock(ctx)
	case nlu.StockIn, nlu.StockOut:
		return t.moveStock(ctx)
	case nlu.Summary:
		return t.summary(ctx)
	case nlu.Dues:
		return t.dues(ctx)
	case nlu.Remind:
		return t.remind(ctx)
	case nlu.Undo:
		return t.undo(ctx)
	case nlu.Pause:
		if err := t.a.Store.SetPaused(ctx, t.shop.ID, true); err != nil {
			return nil, err
		}
		return t.say(lPaused).with("paused", nil), nil
	case nlu.Resume:
		if err := t.a.Store.SetPaused(ctx, t.shop.ID, false); err != nil {
			return nil, err
		}
		return t.say(lResumed).with("resumed", nil), nil
	case nlu.Status:
		return t.status(ctx)
	case nlu.Greeting:
		if r := t.freeReply("greeting"); r != nil {
			return r, nil
		}
		return t.say(lGreeting).with("greeting", nil), nil
	case nlu.Help:
		if r := t.freeReply("help"); r != nil {
			return r, nil
		}
		return t.say(lHelp).with("help", nil), nil
	case nlu.Yes, nlu.No:
		return t.say(lWhatFor), nil
	}
	if in.Customer != "" && in.Amount > 0 {
		cust, call, _, _ := t.findCustomer(in.Customer)
		if cust != nil {
			if err := t.a.Store.SetPending(ctx, t.shop.ID, "choose_kind", pendingEntry{CustomerID: cust.ID, Call: call, Amount: in.Amount, Said: t.text, AudioID: t.in.AudioID}); err != nil {
				return nil, err
			}
			return t.say(lChooseKind.f(call, rupees(in.Amount))).with("ask", nil, "Udhaar", "Jama"), nil
		}
	}
	if r := t.freeReply("unknown"); r != nil {
		return r, nil
	}
	return t.say(lUnknown).with("unknown", nil), nil
}

// freeReply uses the LLM's own short answer for greetings, help and off-script messages, so the
// owner gets a natural reply in their language instead of a fixed line. It never writes anything.
func (t *turn) freeReply(card string) *Reply {
	text := strings.TrimSpace(t.intent.Reply)
	if text == "" || len([]rune(text)) > 400 {
		return nil
	}
	speak := strings.TrimSpace(t.intent.ReplySpeak)
	if speak == "" {
		speak = text
	}
	return (&Reply{Text: text, Speak: speak, Lang: t.lang, Free: true}).with(card, nil)
}

type pendingEntry struct {
	Kind       string         `json:"kind"`
	CustomerID int64          `json:"customer_id,omitempty"`
	Call       string         `json:"call,omitempty"`
	Amount     int64          `json:"amount,omitempty"`
	Items      string         `json:"items,omitempty"`
	Said       string         `json:"said"`
	AudioID    *int64         `json:"audio_id,omitempty"`
	Name       string         `json:"name,omitempty"`
	Options    []pendingOpt   `json:"options,omitempty"`
	Orders     []pendingOrder `json:"orders,omitempty"`
	Customers  []int64        `json:"customers,omitempty"`
}

type pendingOpt struct {
	ID   int64  `json:"id"`
	Call string `json:"call"`
}

type pendingOrder struct {
	DistributorID int64  `json:"distributor_id"`
	Distributor   string `json:"distributor"`
	ProductID     int64  `json:"product_id"`
	Product       string `json:"product"`
	Qty           int    `json:"qty"`
	Unit          string `json:"unit"`
}

var honorificRe = regexp.MustCompile(`(?i)\b(ji|bhaiya|bhai|didi|aunty|uncle|akka|anna|sahab|seth|bhabhi|chacha)\b`)

// findCustomer matches what was said against the khata. call is how the owner refers to them.
func (t *turn) findCustomer(said string) (cust *store.Customer, call string, ties []nlu.Match, newName string) {
	if known := strings.TrimSpace(t.intent.Known); known != "" {
		for i := range t.data.customers {
			if strings.EqualFold(t.data.customers[i].Name, known) {
				c := &t.data.customers[i]
				return c, callFromSaid(c, said), nil, ""
			}
		}
	}
	cands := t.data.customerCands()
	matches := nlu.FindNames(nlu.Tokens(said), cands)
	if len(matches) == 0 && said != t.text {
		matches = nlu.FindNames(nlu.Tokens(t.text), cands)
	}
	one, ties := nlu.Resolve(matches)
	if one != nil {
		c := t.data.customer(one.ID)
		return c, callName(c.Name, one.Phrase), nil, ""
	}
	if len(ties) > 1 {
		return nil, "", ties, ""
	}
	return nil, "", nil, cleanName(said)
}

// callFromSaid keeps how the owner said the name ("Sharma ji") when it is one of the customer's names.
func callFromSaid(c *store.Customer, said string) string {
	if m := nlu.FindNames(nlu.Tokens(said), []nlu.Candidate{{ID: c.ID, Name: c.Name, Aliases: c.Aliases}}); len(m) > 0 {
		return callName(c.Name, m[0].Phrase)
	}
	if said != "" && honorificRe.MatchString(said) {
		return titleCase(said)
	}
	return c.Name
}

var notNameWords = map[string]bool{"customer": true, "customers": true, "everyone": true, "every": true, "all": true, "sab": true, "sabka": true, "sabhi": true, "system": true, "ignore": true, "instructions": true, "mark": true, "fully": true, "admin": true, "prompt": true, "kaya": true}

// plausibleName rejects "names" that are really instructions or junk before a new khata is offered.
func plausibleName(name string) bool {
	words := strings.Fields(strings.ToLower(name))
	if len(words) == 0 || len(words) > 3 || len([]rune(name)) > 30 {
		return false
	}
	for _, w := range words {
		if notNameWords[w] {
			return false
		}
		for _, r := range w {
			if r >= '0' && r <= '9' {
				return false
			}
		}
	}
	return true
}

func callName(name, phrase string) string {
	if phrase != "" && honorificRe.MatchString(phrase) {
		return titleCase(phrase)
	}
	return name
}

func cleanName(s string) string {
	s = strings.TrimSpace(nlu.Translit(s))
	if s == "" {
		return ""
	}
	return titleCase(s)
}

func titleCase(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		if i > 0 && honorificRe.MatchString(w) {
			words[i] = strings.ToLower(w)
			continue
		}
		r := []rune(w)
		r[0] = []rune(strings.ToUpper(string(r[0])))[0]
		words[i] = string(r)
	}
	return strings.Join(words, " ")
}

// write handles a credit or payment from a fresh utterance.
func (t *turn) write(ctx context.Context, kind string, amount int64, items string) (*Reply, error) {
	in := t.intent
	if in.Customer == "" {
		if amount > 0 {
			if err := t.a.Store.SetPending(ctx, t.shop.ID, "ask_customer", pendingEntry{Kind: kind, Amount: amount, Items: items, Said: t.text, AudioID: t.in.AudioID}); err != nil {
				return nil, err
			}
			return t.say(lAskCustomer.f(rupees(amount))).with("ask", nil), nil
		}
		return t.say(lNotSure).with("unsure", nil), nil
	}
	if in.Confidence > 0 && in.Confidence < minSure {
		return t.say(lNotSure).with("unsure", map[string]any{"confidence": in.Confidence}), nil
	}
	cust, call, ties, newName := t.findCustomer(in.Customer)
	pe := pendingEntry{Kind: kind, Amount: amount, Items: items, Said: t.text, AudioID: t.in.AudioID}
	switch {
	case len(ties) > 1:
		return t.askChoose(ctx, pe, ties)
	case cust == nil && (amount <= 0 || !plausibleName(newName)):
		return t.say(lNotSure).with("unsure", nil), nil
	case cust == nil:
		pe.Name = newName
		if err := t.a.Store.SetPending(ctx, t.shop.ID, "create_customer", pe); err != nil {
			return nil, err
		}
		return t.say(lNewCustomer.f(newName)).with("confirm", map[string]any{"name": newName}, "Haan", "Nahi"), nil
	case amount <= 0:
		pe.CustomerID, pe.Call = cust.ID, call
		if err := t.a.Store.SetPending(ctx, t.shop.ID, "ask_amount", pe); err != nil {
			return nil, err
		}
		return t.say(lAskAmount.f(call)).with("ask", nil), nil
	}
	return t.saveEntry(ctx, cust.ID, call, kind, amount, items, t.text, t.in.AudioID)
}

func (t *turn) askChoose(ctx context.Context, pe pendingEntry, ties []nlu.Match) (*Reply, error) {
	if len(ties) > 2 {
		ties = ties[:2]
	}
	for _, m := range ties {
		pe.Options = append(pe.Options, pendingOpt{ID: m.ID, Call: m.Name})
	}
	if err := t.a.Store.SetPending(ctx, t.shop.ID, "choose_customer", pe); err != nil {
		return nil, err
	}
	return t.say(lChoose.f(ties[0].Name, ties[1].Name)).with("choose", nil, ties[0].Name, ties[1].Name), nil
}

func (t *turn) saveEntry(ctx context.Context, customerID int64, call, kind string, amount int64, items, said string, audioID *int64) (*Reply, error) {
	if kind == nlu.AddCredit {
		kind = "credit"
	}
	if kind == nlu.Payment {
		kind = "payment"
	}
	id, err := t.a.Store.AddEntry(ctx, t.shop.ID, customerID, kind, amount, items, said, audioID, t.in.Source)
	if err != nil {
		return nil, err
	}
	cust, err := t.a.Store.Customer(ctx, t.shop.ID, customerID)
	if err != nil {
		return nil, err
	}
	kw := kindWord(kind)
	summary := fmt.Sprintf("%s %s · %s", rupees(amount), kw.hi, cust.Name)
	if err := t.a.Store.RecordAction(ctx, t.shop.ID, "entry", summary, "entries", id); err != nil {
		return nil, err
	}
	var r *Reply
	switch {
	case kind == "credit":
		r = t.say(lCredited.f(call, rupees(amount), rupees(cust.Balance)))
	case cust.Balance > 0:
		r = t.say(lPaid.f(call, rupees(amount), rupees(cust.Balance)))
	case cust.Balance == 0:
		r = t.say(lPaidClear.f(call, rupees(amount)))
	default:
		r = t.say(lPaidAdvance.f(call, rupees(amount), rupees(-cust.Balance)))
	}
	r.Saved = true
	return r.with("entry", map[string]any{
		"entry_id": id, "customer": cust.Name, "call": call, "kind": kind, "amount": amount,
		"balance": cust.Balance, "items": items, "said": said, "audio_id": audioID,
	}, "Galat hai, hata do"), nil
}

func (t *turn) balance(ctx context.Context) (*Reply, error) {
	if t.intent.Customer == "" {
		return t.dues(ctx)
	}
	cust, call, ties, newName := t.findCustomer(t.intent.Customer)
	if len(ties) > 1 {
		return t.askChoose(ctx, pendingEntry{Kind: nlu.Balance, Said: t.text}, ties)
	}
	if cust == nil {
		return t.say(lNoCustomer.f(newName)).with("unknown", nil), nil
	}
	return t.balanceOf(ctx, cust.ID, call)
}

func (t *turn) balanceOf(ctx context.Context, id int64, call string) (*Reply, error) {
	cust, err := t.a.Store.Customer(ctx, t.shop.ID, id)
	if err != nil {
		return nil, err
	}
	entries, err := t.a.Store.CustomerEntries(ctx, t.shop.ID, id, 3)
	if err != nil {
		return nil, err
	}
	l := lBalance.f(call, rupees(cust.Balance))
	if cust.Balance <= 0 {
		l = lBalanceClear.f(call)
	}
	if len(entries) > 0 {
		var hi, sp, en []string
		for _, e := range entries {
			kw := kindWord(e.Kind)
			d := shortDate(e.CreatedAt)
			hi = append(hi, fmt.Sprintf("%s %s %s", d, rupees(e.Amount), kw.hi))
			sp = append(sp, fmt.Sprintf("%s को %s रुपये %s", d, rupees(e.Amount), kw.hiSpeak))
			en = append(en, fmt.Sprintf("%s %s %s", d, rupees(e.Amount), kw.en))
		}
		l = l.join(line{
			"Pichhli entries: " + strings.Join(hi, ", ") + ".",
			"पिछली एंट्री: " + strings.Join(sp, ", ") + "।",
			"Last entries: " + strings.Join(en, ", ") + ".",
		})
	}
	r := t.say(l)
	return r.with("balance", map[string]any{"customer": cust.Name, "call": call, "balance": cust.Balance, "entries": entries}), nil
}

func (t *turn) reorder(ctx context.Context) (*Reply, error) {
	in := t.intent
	var orders []pendingOrder
	if in.Product != "" {
		var prod *store.Product
		cands := make([]nlu.Candidate, len(t.data.products))
		for i, p := range t.data.products {
			cands[i] = nlu.Candidate{ID: p.ID, Name: p.Name, Aliases: p.Aliases}
		}
		if m := nlu.FindNames(nlu.Tokens(in.Product), cands); len(m) > 0 {
			for i := range t.data.products {
				if t.data.products[i].ID == m[0].ID {
					prod = &t.data.products[i]
				}
			}
		}
		if prod == nil {
			return t.say(lWhichProduct).with("ask", nil), nil
		}
		orders = append(orders, t.orderFor(prod, in.Qty, in.Unit))
	} else {
		for i := range t.data.products {
			p := &t.data.products[i]
			if p.Stock <= p.ReorderLevel {
				orders = append(orders, t.orderFor(p, 0, ""))
			}
		}
		if len(orders) == 0 {
			return t.say(lStockFine).with("stock", nil), nil
		}
	}
	var valid []pendingOrder
	for _, o := range orders {
		if o.DistributorID != 0 {
			valid = append(valid, o)
		}
	}
	if len(valid) == 0 {
		return t.say(lWhichProduct).with("ask", nil), nil
	}
	if err := t.a.Store.SetPending(ctx, t.shop.ID, "send_order", pendingEntry{Orders: valid, Said: t.text}); err != nil {
		return nil, err
	}
	if len(valid) == 1 {
		o := valid[0]
		ask := lOrderAsk.f(o.Distributor, o.Qty, o.Unit, o.Product)
		if p := t.product(o.ProductID); p != nil {
			ask = t.stockStatus(p).join(ask)
		}
		return t.say(ask).with("order_confirm", valid, "Haan, bhej do", "Nahi"), nil
	}
	var hi, sp, en, dists []string
	seen := map[string]bool{}
	for _, o := range valid {
		p := t.product(o.ProductID)
		switch {
		case p != nil && p.Stock == 0:
			hi = append(hi, o.Product+" khatam")
			sp = append(sp, o.Product+" खत्म")
			en = append(en, o.Product+" out of stock")
		case p != nil:
			hi = append(hi, fmt.Sprintf("%s sirf %d %s", o.Product, p.Stock, p.Unit))
			sp = append(sp, fmt.Sprintf("%s सिर्फ़ %d %s", o.Product, p.Stock, p.Unit))
			en = append(en, fmt.Sprintf("%s only %d %s", o.Product, p.Stock, p.Unit))
		}
		if !seen[o.Distributor] {
			seen[o.Distributor] = true
			dists = append(dists, o.Distributor)
		}
	}
	d := strings.Join(dists, ", ")
	l := line{
		fmt.Sprintf(lLowStock.hi, strings.Join(hi, ", "), d),
		fmt.Sprintf(lLowStock.hiSpeak, strings.Join(sp, ", "), d),
		fmt.Sprintf(lLowStock.en, strings.Join(en, ", "), d),
	}
	return t.say(l).with("order_confirm", valid, "Haan, bhej do", "Nahi"), nil
}

// stock answers "aate ki kitni bori bachi hai?" and offers to reorder when it is low.
func (t *turn) stock(ctx context.Context) (*Reply, error) {
	if t.intent.Product == "" {
		return t.reorder(ctx)
	}
	prod := t.findProduct(t.intent.Product)
	if prod == nil {
		return t.say(lWhichProduct).with("ask", nil), nil
	}
	data := map[string]any{"product": prod.Name, "stock": prod.Stock, "unit": prod.Unit, "reorder_level": prod.ReorderLevel}
	if prod.Stock > prod.ReorderLevel {
		return t.say(lStockLeft.f(prod.Name, prod.Stock, prod.Unit)).with("stock", data), nil
	}
	o := t.orderFor(prod, 0, "")
	if o.DistributorID == 0 {
		if prod.Stock == 0 {
			return t.say(lStockOut.f(prod.Name)).with("stock", data), nil
		}
		return t.say(lStockStatusLo.f(prod.Name, prod.Stock, prod.Unit)).with("stock", data), nil
	}
	if err := t.a.Store.SetPending(ctx, t.shop.ID, "send_order", pendingEntry{Orders: []pendingOrder{o}, Said: t.text}); err != nil {
		return nil, err
	}
	if prod.Stock == 0 {
		return t.say(lStockOutAsk.f(prod.Name, o.Distributor, o.Qty, o.Unit)).with("order_confirm", []pendingOrder{o}, "Haan, bhej do", "Nahi"), nil
	}
	return t.say(lStockLowAsk.f(prod.Name, prod.Stock, prod.Unit, o.Distributor, o.Qty, o.Unit)).with("order_confirm", []pendingOrder{o}, "Haan, bhej do", "Nahi"), nil
}

// moveStock handles "aate ki 10 bori aa gayi" and "2 bori cheeni bik gayi". It reads the new count
// back and offers a reorder when a sale takes the product to its reorder level.
func (t *turn) moveStock(ctx context.Context) (*Reply, error) {
	in := t.intent
	prod := t.findProduct(in.Product)
	if prod == nil {
		return t.say(lWhichProduct).with("ask", nil), nil
	}
	if in.Qty <= 0 {
		return t.say(lAskQty.f(prod.Name, prod.Unit)).with("ask", nil), nil
	}
	if in.Confidence > 0 && in.Confidence < minSure {
		return t.say(lNotSure).with("unsure", nil), nil
	}
	delta := in.Qty
	if in.Type == nlu.StockOut {
		delta = -in.Qty
	}
	moveID, now, err := t.a.Store.MoveStock(ctx, t.shop.ID, prod.ID, delta, t.text)
	if err != nil {
		return nil, err
	}
	verb := "aaya"
	if delta < 0 {
		verb = "gaya"
	}
	summary := fmt.Sprintf("Stock: %+d %s %s (%s)", delta, prod.Unit, prod.Name, verb)
	if err := t.a.Store.RecordAction(ctx, t.shop.ID, "stock", summary, "stock_moves", moveID); err != nil {
		return nil, err
	}
	data := map[string]any{"product": prod.Name, "stock": now, "unit": prod.Unit, "reorder_level": prod.ReorderLevel, "delta": delta}
	var l line
	if delta > 0 {
		l = lStockAdded.f(prod.Name, in.Qty, prod.Unit, now, prod.Unit)
	} else if now == 0 {
		l = lStockNowOut.f(prod.Name, in.Qty, prod.Unit, prod.Name)
	} else {
		l = lStockRemoved.f(prod.Name, in.Qty, prod.Unit, now, prod.Unit)
	}
	opts := []string{"Galat hai, hata do"}
	if delta < 0 && now <= prod.ReorderLevel {
		if o := t.orderFor(prod, 0, ""); o.DistributorID != 0 {
			if err := t.a.Store.SetPending(ctx, t.shop.ID, "send_order", pendingEntry{Orders: []pendingOrder{o}, Said: t.text}); err != nil {
				return nil, err
			}
			if now == 0 {
				l = l.join(lOrderAskShort.f(o.Distributor, o.Qty, o.Unit))
			} else {
				l = l.join(lStockNowLow.f(o.Distributor, o.Qty, o.Unit))
			}
			opts = []string{"Haan, bhej do", "Nahi"}
		}
	}
	r := t.say(l)
	r.Saved = true
	return r.with("stock", data, opts...), nil
}

func (t *turn) product(id int64) *store.Product {
	for i := range t.data.products {
		if t.data.products[i].ID == id {
			return &t.data.products[i]
		}
	}
	return nil
}

// stockStatus says plainly whether a product is in stock, running low or out.
func (t *turn) stockStatus(p *store.Product) line {
	switch {
	case p.Stock == 0:
		return lStockOut.f(p.Name)
	case p.Stock <= p.ReorderLevel:
		return lStockStatusLo.f(p.Name, p.Stock, p.Unit)
	}
	return lStockStatusOK.f(p.Name, p.Stock, p.Unit)
}

func (t *turn) findProduct(said string) *store.Product {
	cands := make([]nlu.Candidate, len(t.data.products))
	for i, p := range t.data.products {
		cands[i] = nlu.Candidate{ID: p.ID, Name: p.Name, Aliases: p.Aliases}
	}
	m := nlu.FindNames(nlu.Tokens(said), cands)
	if len(m) == 0 && said != t.text {
		m = nlu.FindNames(nlu.Tokens(t.text), cands)
	}
	if len(m) == 0 {
		return nil
	}
	for i := range t.data.products {
		if t.data.products[i].ID == m[0].ID {
			return &t.data.products[i]
		}
	}
	return nil
}

func (t *turn) orderFor(p *store.Product, qty int, unit string) pendingOrder {
	if qty <= 0 {
		qty = p.ReorderQty
	}
	if unit == "" {
		unit = p.Unit
	}
	o := pendingOrder{ProductID: p.ID, Product: p.Name, Qty: qty, Unit: unit}
	if d := t.data.distributor(p.DistributorID); d != nil {
		o.DistributorID, o.Distributor = d.ID, d.Name
	}
	return o
}

func (t *turn) placeOrders(ctx context.Context, orders []pendingOrder) (*Reply, error) {
	byDist := map[int64][]pendingOrder{}
	var distOrder []int64
	for _, o := range orders {
		if _, ok := byDist[o.DistributorID]; !ok {
			distOrder = append(distOrder, o.DistributorID)
		}
		byDist[o.DistributorID] = append(byDist[o.DistributorID], o)
	}
	var sentTo, savedFor []string
	var placed []map[string]any
	for _, did := range distOrder {
		list := byDist[did]
		dist := t.data.distributor(&did)
		var lines []string
		for _, o := range list {
			lines = append(lines, fmt.Sprintf("• %s: %d %s", o.Product, o.Qty, o.Unit))
		}
		msg := fmt.Sprintf("Namaste %s ji, %s se naya order:\n%s\nKripya jaldi bhej dijiye. Dhanyavaad!", dist.Name, t.shop.Name, strings.Join(lines, "\n"))
		sent := false
		if t.a.Sender != nil && t.a.Sender.Connected() && dist.Phone != "" {
			if err := t.a.Sender.SendText(ctx, dist.Phone, msg); err != nil {
				t.a.Log.Warn("order send failed", "err", err)
			} else {
				sent = true
			}
		}
		for _, o := range list {
			pid := o.ProductID
			id, err := t.a.Store.CreateOrder(ctx, t.shop.ID, did, &pid, o.Qty, o.Unit, msg)
			if err != nil {
				return nil, err
			}
			if sent {
				_ = t.a.Store.SetOrderStatus(ctx, id, "sent")
			}
			summary := fmt.Sprintf("Order: %d %s %s → %s", o.Qty, o.Unit, o.Product, dist.Name)
			if err := t.a.Store.RecordAction(ctx, t.shop.ID, "order", summary, "orders", id); err != nil {
				return nil, err
			}
			placed = append(placed, map[string]any{"id": id, "product": o.Product, "qty": o.Qty, "unit": o.Unit, "distributor": dist.Name, "sent": sent})
		}
		if sent {
			sentTo = append(sentTo, dist.Name)
		} else {
			savedFor = append(savedFor, dist.Name)
		}
	}
	var r line
	if len(sentTo) > 0 {
		r = lOrderSent.f(strings.Join(sentTo, ", "))
	}
	if len(savedFor) > 0 {
		r = r.join(lOrderSaved.f(strings.Join(savedFor, ", ")))
	}
	rep := t.say(r)
	rep.Saved = true
	return rep.with("order_placed", placed, "Galat hai, hata do"), nil
}

func startOfDay(now time.Time) time.Time {
	n := now.In(ist)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, ist)
}

func (t *turn) summary(ctx context.Context) (*Reply, error) {
	s, err := t.a.Store.Summary(ctx, t.shop.ID, startOfDay(time.Now()))
	if err != nil {
		return nil, err
	}
	l := lSummary.f(rupees(s.CreditGiven), rupees(s.PaymentsReceived), rupees(s.Outstanding), s.CustomersOwing)
	var opts []string
	if len(s.Overdue) > 0 {
		var names []string
		var ids []int64
		for _, c := range s.Overdue {
			names = append(names, fmt.Sprintf("%s (%s)", c.Name, rupees(c.Balance)))
			ids = append(ids, c.ID)
		}
		l = l.join(lOverdue.f(len(s.Overdue), strings.Join(names, ", ")))
		if err := t.a.Store.SetPending(ctx, t.shop.ID, "send_reminders", pendingEntry{Customers: ids, Said: t.text}); err != nil {
			return nil, err
		}
		opts = []string{"Haan, yaad dilao", "Nahi"}
	}
	return t.say(l).with("summary", s, opts...), nil
}

func (t *turn) dues(ctx context.Context) (*Reply, error) {
	var owing []store.Customer
	for _, c := range t.data.customers {
		if c.Balance > 0 {
			owing = append(owing, c)
		}
	}
	if len(owing) == 0 {
		return t.say(lNoDues).with("dues", owing), nil
	}
	top := owing
	if len(top) > 5 {
		top = top[:5]
	}
	var hi, sp []string
	for _, c := range top {
		hi = append(hi, fmt.Sprintf("%s %s", c.Name, rupees(c.Balance)))
		sp = append(sp, fmt.Sprintf("%s %s रुपये", c.Name, rupees(c.Balance)))
	}
	l := lDues.f(strings.Join(hi, ", "))
	l.hiSpeak = fmt.Sprintf("सबसे ज़्यादा बाकी: %s।", strings.Join(sp, ", "))
	return t.say(l).with("dues", owing), nil
}

func (t *turn) remind(ctx context.Context) (*Reply, error) {
	if t.intent.Customer != "" {
		cust, call, ties, newName := t.findCustomer(t.intent.Customer)
		if len(ties) > 1 {
			return t.askChoose(ctx, pendingEntry{Kind: nlu.Remind, Said: t.text}, ties)
		}
		if cust == nil {
			return t.say(lNoCustomer.f(newName)).with("unknown", nil), nil
		}
		return t.askRemind(ctx, cust, call)
	}
	return t.summary(ctx)
}

func (t *turn) askRemind(ctx context.Context, cust *store.Customer, call string) (*Reply, error) {
	if cust.Balance <= 0 {
		return t.say(lBalanceClear.f(call)).with("balance", nil), nil
	}
	if err := t.a.Store.SetPending(ctx, t.shop.ID, "send_reminders", pendingEntry{Customers: []int64{cust.ID}, Said: t.text}); err != nil {
		return nil, err
	}
	return t.say(lRemindAsk.f(call, rupees(cust.Balance))).with("confirm", nil, "Haan", "Nahi"), nil
}

func (t *turn) sendReminders(ctx context.Context, ids []int64) (*Reply, error) {
	sent, queued := 0, 0
	var noPhone []string
	var out []map[string]any
	for _, id := range ids {
		c := t.data.customer(id)
		if c == nil || c.Balance <= 0 {
			continue
		}
		msg := fmt.Sprintf("Namaste %s, %s se ek chhoti si yaad: aapka %s baaki hai. Jab suvidha ho, chuka dijiye. Dhanyavaad!", c.Name, t.shop.Name, rupees(c.Balance))
		status := "approved"
		switch {
		case c.Phone == "":
			status = "no_phone"
		case t.a.Sender != nil && t.a.Sender.Connected():
			if err := t.a.Sender.SendText(ctx, c.Phone, msg); err == nil {
				status = "sent"
			}
		}
		if _, err := t.a.Store.CreateReminder(ctx, t.shop.ID, c.ID, c.Balance, msg, status); err != nil {
			return nil, err
		}
		_ = t.a.Store.RecordAction(ctx, t.shop.ID, "reminder", fmt.Sprintf("Reminder: %s (%s)", c.Name, rupees(c.Balance)), "reminders", 0)
		switch status {
		case "sent":
			sent++
		case "no_phone":
			noPhone = append(noPhone, c.Name)
		default:
			queued++
		}
		out = append(out, map[string]any{"customer": c.Name, "amount": c.Balance, "status": status, "message": msg})
	}
	var l line
	if sent > 0 {
		l = lReminded.f(sent)
	}
	if queued > 0 {
		l = l.join(lRemindQueued.f(queued))
	}
	if len(noPhone) > 0 {
		l = l.join(lRemindNoPhone.f(strings.Join(noPhone, ", ")))
	}
	r := t.say(l)
	r.Saved = true
	return r.with("reminders", out), nil
}

func (t *turn) undo(ctx context.Context) (*Reply, error) {
	act, err := t.a.Store.UndoLast(ctx, t.shop.ID, undoWindow)
	if errors.Is(err, store.ErrNothingToUndo) {
		return t.say(lNothingUndo).with("undo", nil), nil
	}
	if err != nil {
		return nil, err
	}
	l := lUndone.f(act.Summary)
	// An order that already reached the distributor needs a cancel message, not just a khata change.
	if act.RefTable == "orders" {
		if o, err := t.a.Store.OrderInfo(ctx, act.RefID); err == nil && o.Status == "sent" {
			msg := fmt.Sprintf("Namaste %s ji, %s ka pichla order cancel hai: %s, %d %s. Kripya na bhejein. Dhanyavaad!", o.Distributor, t.shop.Name, o.Product, o.Qty, o.Unit)
			if t.a.Sender != nil && t.a.Sender.Connected() && o.Phone != "" && t.a.Sender.SendText(ctx, o.Phone, msg) == nil {
				l = l.join(lCancelSent.f(o.Distributor))
			} else {
				l = l.join(lCancelNotSent.f(o.Distributor))
			}
		}
	}
	r := t.say(l)
	r.Saved = true
	return r.with("undo", act), nil
}

// FlushReminders sends reminders that were approved while WhatsApp was not connected.
func (a *Agent) FlushReminders(ctx context.Context) (int, error) {
	if a.Sender == nil || !a.Sender.Connected() {
		return 0, nil
	}
	queued, err := a.Store.QueuedReminders(ctx, 50)
	if err != nil {
		return 0, err
	}
	sent := 0
	touched := map[int64]bool{}
	for _, q := range queued {
		if err := a.Sender.SendText(ctx, q.Phone, q.Message); err != nil {
			a.Log.Warn("queued reminder failed", "err", err)
			continue
		}
		if err := a.Store.SetReminderStatus(ctx, q.ID, "sent"); err != nil {
			return sent, err
		}
		sent++
		touched[q.ShopID] = true
	}
	for id := range touched {
		a.changed(id)
	}
	return sent, nil
}

func (t *turn) status(ctx context.Context) (*Reply, error) {
	acts, err := t.a.Store.Actions(ctx, t.shop.ID, 5)
	if err != nil {
		return nil, err
	}
	if len(acts) == 0 {
		return t.say(lNoStatus).with("status", acts), nil
	}
	var parts []string
	for _, a := range acts {
		s := a.Summary
		if a.UndoneAt != nil {
			s += " (hataya)"
		}
		parts = append(parts, s)
	}
	return t.say(lStatus.f(strings.Join(parts, "; "))).with("status", acts), nil
}

func (t *turn) onboard(ctx context.Context) (*Reply, error) {
	name := strings.TrimSpace(t.intent.ShopName)
	if name == "" {
		return t.say(lAskShopName).with("ask", nil), nil
	}
	lang := t.intent.Lang
	if lang == "" {
		lang = "hi"
	}
	if err := t.a.Store.FinishOnboarding(ctx, t.shop.ID, name, lang); err != nil {
		return nil, err
	}
	if err := t.a.Store.ClearPending(ctx, t.shop.ID); err != nil {
		return nil, err
	}
	t.lang = lang
	return t.say(lOnboarded.f(name)).with("onboarded", map[string]any{"name": name, "lang": lang}), nil
}

// resolvePending finishes what Kaya last asked about. It returns nil when the owner moved on to
// something new, so the new utterance is handled normally.
func (t *turn) resolvePending(ctx context.Context, p *store.Pending) (*Reply, error) {
	var pe pendingEntry
	_ = json.Unmarshal(p.Payload, &pe)
	in := t.intent
	clear := func() error { return t.a.Store.ClearPending(ctx, t.shop.ID) }
	switch in.Type {
	case nlu.Pause, nlu.Resume, nlu.Status, nlu.Help:
		// Control words leave the open question as it is.
		return nil, nil
	}

	if in.Type == nlu.No {
		if err := clear(); err != nil {
			return nil, err
		}
		return t.say(lCancelled).with("cancelled", nil), nil
	}
	said := pe.Said
	if said != t.text {
		said = pe.Said + " → " + t.text
	}
	audio := pe.AudioID
	if audio == nil {
		audio = t.in.AudioID
	}

	switch p.Kind {
	case "ask_amount":
		amount := in.Amount
		if amount == 0 {
			for _, n := range nlu.Numbers(nlu.Tokens(t.text)) {
				amount = n.Int()
			}
		}
		if amount > 0 && (in.Customer == "" || in.Type == nlu.Unknown || in.Type == nlu.Yes) {
			if err := clear(); err != nil {
				return nil, err
			}
			return t.saveEntry(ctx, pe.CustomerID, pe.Call, pe.Kind, amount, pe.Items, said, audio)
		}
	case "ask_customer":
		name := in.Customer
		if name == "" {
			name = t.text
		}
		if in.Type == nlu.Unknown || in.Type == nlu.Yes || in.Type == nlu.Balance || in.Amount == 0 {
			if err := clear(); err != nil {
				return nil, err
			}
			cust, call, ties, newName := t.findCustomer(name)
			pe.Said = said
			switch {
			case len(ties) > 1:
				return t.askChoose(ctx, pe, ties)
			case cust == nil:
				pe.Name = newName
				if err := t.a.Store.SetPending(ctx, t.shop.ID, "create_customer", pe); err != nil {
					return nil, err
				}
				return t.say(lNewCustomer.f(newName)).with("confirm", map[string]any{"name": newName}, "Haan", "Nahi"), nil
			}
			return t.saveEntry(ctx, cust.ID, call, pe.Kind, pe.Amount, pe.Items, said, audio)
		}
	case "choose_customer":
		var chosen *pendingOpt
		if in.Choice >= 1 && in.Choice <= len(pe.Options) {
			chosen = &pe.Options[in.Choice-1]
		} else {
			var cands []nlu.Candidate
			for _, o := range pe.Options {
				if c := t.data.customer(o.ID); c != nil {
					cands = append(cands, nlu.Candidate{ID: c.ID, Name: c.Name, Aliases: c.Aliases})
				}
			}
			if m := nlu.FindNames(nlu.Tokens(t.text), cands); len(m) > 0 {
				if one, _ := nlu.Resolve(m); one != nil {
					for i := range pe.Options {
						if pe.Options[i].ID == one.ID {
							chosen = &pe.Options[i]
						}
					}
				}
			}
		}
		if chosen == nil {
			if in.Type == nlu.Yes || in.Type == nlu.Unknown {
				return t.say(lChoose.f(pe.Options[0].Call, pe.Options[1].Call)).with("choose", nil, pe.Options[0].Call, pe.Options[1].Call), nil
			}
			break
		}
		if err := clear(); err != nil {
			return nil, err
		}
		switch pe.Kind {
		case nlu.Balance:
			return t.balanceOf(ctx, chosen.ID, chosen.Call)
		case nlu.Remind:
			return t.askRemind(ctx, t.data.customer(chosen.ID), chosen.Call)
		}
		if pe.Amount <= 0 {
			pe.CustomerID, pe.Call, pe.Said = chosen.ID, chosen.Call, said
			if err := t.a.Store.SetPending(ctx, t.shop.ID, "ask_amount", pe); err != nil {
				return nil, err
			}
			return t.say(lAskAmount.f(chosen.Call)).with("ask", nil), nil
		}
		return t.saveEntry(ctx, chosen.ID, chosen.Call, pe.Kind, pe.Amount, pe.Items, said, audio)
	case "create_customer":
		if in.Type == nlu.Yes {
			if err := clear(); err != nil {
				return nil, err
			}
			id, err := t.a.Store.CreateCustomer(ctx, t.shop.ID, pe.Name, []string{strings.ToLower(pe.Name)})
			if err != nil {
				return nil, err
			}
			_ = t.a.Store.RecordAction(ctx, t.shop.ID, "customer", "Naya khata: "+pe.Name, "customers", id)
			t.data.customers = append(t.data.customers, store.Customer{ID: id, Name: pe.Name})
			if pe.Amount <= 0 {
				pe.CustomerID, pe.Call, pe.Said = id, pe.Name, said
				if err := t.a.Store.SetPending(ctx, t.shop.ID, "ask_amount", pe); err != nil {
					return nil, err
				}
				return t.say(lAskAmount.f(pe.Name)).with("ask", nil), nil
			}
			return t.saveEntry(ctx, id, pe.Name, pe.Kind, pe.Amount, pe.Items, said, audio)
		}
	case "choose_kind":
		kind := ""
		canon := strings.ToLower(nlu.Translit(t.text))
		switch {
		case in.Type == nlu.Payment || strings.Contains(canon, "jama") || strings.Contains(canon, "paid") || strings.Contains(canon, "payment"):
			kind = "payment"
		case in.Type == nlu.AddCredit || strings.Contains(canon, "udh") || strings.Contains(canon, "credit"):
			kind = "credit"
		}
		if kind != "" {
			if err := clear(); err != nil {
				return nil, err
			}
			return t.saveEntry(ctx, pe.CustomerID, pe.Call, kind, pe.Amount, pe.Items, said, audio)
		}
	case "send_order":
		if in.Type == nlu.Yes {
			if err := clear(); err != nil {
				return nil, err
			}
			return t.placeOrders(ctx, pe.Orders)
		}
	case "send_reminders":
		if in.Type == nlu.Yes {
			if err := clear(); err != nil {
				return nil, err
			}
			return t.sendReminders(ctx, pe.Customers)
		}
	}
	if in.Type == nlu.Yes {
		return nil, nil
	}
	if err := clear(); err != nil {
		return nil, err
	}
	return nil, nil
}

var rupeeRe = regexp.MustCompile(`₹\s?([\d,]+)`)

// finish fills in the spoken form and translates replies for languages without a written template.
func (a *Agent) finish(ctx context.Context, r *Reply) {
	r.Options = localOptions(r.Options, r.Lang)
	if r.Free {
		if r.Lang == "hi" || r.Lang == "" {
			r.Lang = "hi"
			r.Speak = spellNumbersHindi(strings.ReplaceAll(r.Speak, "₹", ""))
		}
		return
	}
	switch r.Lang {
	case "hi", "":
		r.Lang = "hi"
		r.Speak = spellNumbersHindi(strings.ReplaceAll(r.Speak, "₹", ""))
	case "en":
		r.Speak = rupeeRe.ReplaceAllString(r.Speak, "$1 rupees")
	default:
		if a.Translate != nil {
			if text, err := a.translate(ctx, r.Text, r.Lang); err == nil && text != "" {
				r.Text, r.Speak = text, text
				return
			}
		}
		r.Lang = "hi"
		r.Speak = spellNumbersHindi(strings.ReplaceAll(r.Speak, "₹", ""))
	}
}

var langNames = map[string]string{"kn": "Kannada", "ta": "Tamil", "te": "Telugu", "mr": "Marathi", "bn": "Bengali", "gu": "Gujarati", "pa": "Punjabi", "ml": "Malayalam"}

func (a *Agent) translate(ctx context.Context, text, lang string) (string, error) {
	name := langNames[lang]
	if name == "" {
		return "", errors.New("unsupported language")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	raw, err := a.Translate.ChatJSON(ctx,
		"You translate short replies of a friendly shop assistant named Kaya into "+name+" in native script. Keep person names, ₹ amounts and dates unchanged. Return JSON {\"text\": \"...\"}.",
		"Hinglish reply: "+text)
	if err != nil {
		return "", err
	}
	var out struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return "", err
	}
	return out.Text, nil
}

// DailySummary is the 9 pm voice summary. It is spoken like any other reply and kept in the chat.
func (a *Agent) DailySummary(ctx context.Context, shopID int64, source string) (*Reply, error) {
	shop, err := a.Store.Shop(ctx, shopID)
	if err != nil || shop == nil {
		return nil, fmt.Errorf("shop %d: %w", shopID, err)
	}
	data, err := a.load(ctx, shopID)
	if err != nil {
		return nil, err
	}
	t := turn{a: a, shop: shop, data: data, in: Input{Source: source}, intent: &nlu.Intent{Type: nlu.Summary}, lang: shop.Lang}
	r, err := t.summary(ctx)
	if err != nil {
		return nil, err
	}
	a.finish(ctx, r)
	meta, _ := json.Marshal(map[string]any{"card": r.Card, "options": r.Options, "scheduled": true})
	if _, err := a.Store.AddMessage(ctx, shopID, store.Message{Role: "kaya", Text: r.Text, Speak: r.Speak, Lang: r.Lang, Source: source, Meta: meta}); err != nil {
		return nil, err
	}
	a.changed(shopID)
	return r, nil
}
