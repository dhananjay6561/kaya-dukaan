package agent

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/dhananjay6561/kaya-dukaan/internal/billing"
	"github.com/dhananjay6561/kaya-dukaan/internal/limits"
	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
	"github.com/dhananjay6561/kaya-dukaan/internal/store"
	"github.com/dhananjay6561/kaya-dukaan/internal/units"
)

const (
	minHeard   = 0.35 // speech-to-text clarity below this is treated as noise
	minSure    = 0.7  // intent confidence below this never writes to the khata
	undoWindow = 10 * time.Minute
	setupPause = 15 * time.Minute
	heldFor    = 24 * time.Hour
	heldUpTo   = 20 // entries kept until setup is done; past these the owner is asked to finish it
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

	rmu       sync.Mutex
	hits      map[int64][]time.Time
	offAt     map[[2]int64]time.Time
	tries     map[string][]time.Time
	shopTries map[int64][]time.Time
	su        signups
	links     links

	contactHits map[string][]time.Time
	slowAt      map[int64]time.Time
	joinAsks    map[string]time.Time

	lmu     sync.Mutex
	locks   map[int64]*shopLock
	holder  string
	running atomic.Int64

	Store     *store.Store
	Parser    nlu.Parser
	Fallback  nlu.Parser
	Translate nlu.ChatJSON
	Sender    Sender
	SummaryAt string // when the daily summary goes out, HH:MM IST; "" is 21:00
	SignupURL string // where a number that belongs to no shop is sent to sign up; "" leaves the link out
	// SignupOnly answers a number with no shop with where to sign up, unless it sends a helper
	// code: shops sign up on the website or the app. Off, any number that messages Kaya starts a
	// shop, as in a demo.
	SignupOnly bool
	OnChange   func(shopID int64)
	// OnHelperEntry is told when a helper writes an entry, so the owner can hear of it. It must not block.
	OnHelperEntry func(shopID int64)
	// OnNewKhata is told of a khata opened without a number, so the owner's app can look it up in
	// the phone's contacts. It must not block.
	OnNewKhata func(shopID, customerID int64)
	Log        *slog.Logger

	// RulesFirst reads each message with Fallback first and asks Parser only when that reading is
	// not plainly right (nlu.Sure), so a clear line costs no model call.
	RulesFirst bool
}

type Input struct {
	Text          string
	Lang          string
	STTConfidence float64 // -1 when unknown
	AudioID       *int64
	Source        string
	// Member is who is talking. nil on the dashboard, which acts as the owner.
	Member *store.Member
	// Phone is the WhatsApp number it came from: the member's own, or the owner's linked one.
	Phone string
	// Shops is every shop the sender's number belongs to, active first. nil on the dashboard.
	Shops []store.Membership
	// Admitted is set when the caller already counted the message with Admit.
	Admitted bool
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
	Ledger  string      `json:"-"` // a small khata card for chat apps, kept out of the dashboard text
	secret  string      // shown once, never kept in the chat: a helper's join code
	cardAt  int         // the line of Text the card goes under
}

// WhatsAppText is the reply as sent on WhatsApp, with the khata card in a monospace block under the
// line it belongs to.
func (r *Reply) WhatsAppText() string {
	if r.Ledger == "" {
		return r.Text
	}
	lines := strings.Split(r.Text, "\n")
	at := min(r.cardAt, len(lines))
	return strings.TrimSpace(strings.Join(lines[:at], "\n") + "\n```" + r.Ledger + "```\n" + strings.Join(lines[at:], "\n"))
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

// turnTimeout bounds a turn that no longer stops with its caller; a variable so tests need not wait.
var turnTimeout = 3 * time.Minute

// ErrNotHandled wraps an error from before Handle kept anything, so the message can be sent to
// Handle again without writing twice.
var ErrNotHandled = errors.New("message not handled")

func notHandled(err error) error { return fmt.Errorf("%w: %w", ErrNotHandled, err) }

// FailedLine is the reply to a message that failed: saying it again is safe when nothing was saved,
// and otherwise the owner is asked to check what was written first. It needs no database, so it
// is Hindi.
func FailedLine(nothingSaved bool) string {
	l := lFailedMaybe
	if nothingSaved {
		l = lFailedNothing
	}
	text, _ := l.in("hi")
	return text
}

// shopLock is one shop's lock on this instance and how many turns hold it or wait for it.
type shopLock struct {
	sync.Mutex
	users int
}

// lockShop serialises a shop's messages, on this instance and across every instance on the
// database: a quick "haan" must not race the message it answers. The returned context ends when
// the lock is lost, so the turn stops writing. A failure to get the lock wrote nothing. The
// in-process lock is dropped once nobody holds or waits for it, so ids that are no shop leave
// nothing behind.
func (a *Agent) lockShop(ctx context.Context, shopID int64) (context.Context, func(), error) {
	a.running.Add(1)
	a.lmu.Lock()
	if a.locks == nil {
		a.locks = map[int64]*shopLock{}
		a.holder = rand.Text()
	}
	l := a.locks[shopID]
	if l == nil {
		l = &shopLock{}
		a.locks[shopID] = l
	}
	l.users++
	holder := a.holder
	a.lmu.Unlock()
	l.Lock()
	release := func() {
		l.Unlock()
		a.lmu.Lock()
		if l.users--; l.users == 0 {
			delete(a.locks, shopID)
		}
		a.lmu.Unlock()
		a.running.Add(-1)
	}
	held, unlock, err := a.Store.LockShop(ctx, shopID, holder)
	if err != nil {
		release()
		return nil, nil, notHandled(err)
	}
	return held, func() {
		unlock()
		release()
	}, nil
}

// kept is what is saved of a message: cleaned and at most nlu.MaxInputRunes characters, then "…",
// so one flood never fills the chat or every later page load.
func kept(text string) string {
	text, fits := nlu.CleanInput(text)
	if !fits {
		text = strings.TrimRightFunc(text, unicode.IsSpace) + "…"
	}
	return text
}

// Shutdown waits, until ctx ends, for the turns still running, then drops this instance's shop
// leases, so another instance never waits for them to lapse.
func (a *Agent) Shutdown(ctx context.Context) error {
	t := time.NewTicker(10 * time.Millisecond)
	defer t.Stop()
	var waited error
	for waited == nil && a.running.Load() > 0 {
		select {
		case <-ctx.Done():
			waited = fmt.Errorf("%d turns still running: %w", a.running.Load(), ctx.Err())
		case <-t.C:
		}
	}
	a.lmu.Lock()
	holder := a.holder
	a.lmu.Unlock()
	if holder == "" || a.Store == nil {
		return waited
	}
	drop, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return errors.Join(waited, a.Store.DropLocks(drop, holder))
}

// Handle takes one thing the owner said and returns Kaya's reply. Both sides are kept as messages.
// A turn runs to its end even when the caller goes away, so a closed tab never cuts it between writes.
func (a *Agent) Handle(ctx context.Context, shopID int64, in Input) (*Reply, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), turnTimeout)
	defer cancel()
	ctx, unlock, err := a.lockShop(ctx, shopID)
	if err != nil {
		return nil, err
	}
	defer unlock()
	shop, err := a.Store.Shop(ctx, shopID)
	if err != nil {
		return nil, notHandled(err)
	}
	if shop == nil {
		return nil, errors.New("shop not found")
	}
	if in.Member, err = a.member(ctx, shopID, in.Member); err != nil {
		return nil, notHandled(err)
	}
	who := memberID(in.Member)
	var slow *Reply
	if !in.Admitted {
		ok, r := a.Admit(shop, in)
		if !ok && r == nil {
			return a.slowDown(shop, in), nil
		}
		slow = r
	}
	if strings.TrimSpace(in.Text) != "" || in.AudioID != nil {
		text := kept(in.Text)
		if text == "" {
			text = "…"
		}
		if _, err := a.Store.AddMessage(ctx, shopID, store.Message{Role: "owner", Text: text, Lang: in.Lang, AudioID: in.AudioID, Source: in.Source, MemberID: who}); err != nil {
			return nil, notHandled(err)
		}
	}
	r := slow
	if r == nil {
		r, err = a.respond(ctx, shop, in)
	}
	if errors.Is(err, store.ErrNotFound) {
		r, err = say(lNotSure, replyLang(shop.Lang, in.Text)).with("unsure", nil), nil
	}
	if err != nil {
		return nil, err
	}
	if !in.Member.IsHelper() {
		a.warnDue(ctx, shop, r)
	}
	const hidden = "••••••"
	if r.secret != "" {
		r.Text = strings.ReplaceAll(r.Text, r.secret, hidden)
	}
	a.finish(ctx, r)
	keep := store.Message{Role: "kaya", Text: r.Text, Speak: r.Speak, Lang: r.Lang, Source: in.Source, MemberID: who}
	card, options := r.Card, r.Options
	if r.secret != "" {
		keep.Speak, card = "", &Card{Type: r.Card.Type}
		if !strings.Contains(r.Text, hidden) {
			r.Text += " " + hidden
		}
		r.Text = strings.ReplaceAll(r.Text, hidden, r.secret)
		r.Speak = strings.ReplaceAll(r.Speak, hidden, strings.Join(strings.Split(r.secret, ""), " "))
	}
	if in.Member.IsHelper() {
		options = nil
	}
	keep.Meta, _ = json.Marshal(map[string]any{"card": card, "options": options, "intent": r.Intent, "saved": r.Saved})
	if _, err := a.Store.AddMessage(ctx, shopID, keep); err != nil {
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

// Admit counts one message against the shop's rate limit, before anything is kept or heard. Past
// the limit only the first message of a window gets the slow-down line; slow is nil for the rest,
// which get no answer at all, so a flood never gets a flood of replies from Kaya's number.
func (a *Agent) Admit(shop *store.Shop, in Input) (ok bool, slow *Reply) {
	now := time.Now()
	if a.allow(shop.ID, now) {
		return true, nil
	}
	window := a.RateWindow
	if window <= 0 {
		window = time.Minute
	}
	a.rmu.Lock()
	defer a.rmu.Unlock()
	if a.slowAt == nil {
		a.slowAt = map[int64]time.Time{}
	}
	if last, ok := a.slowAt[shop.ID]; ok && now.Sub(last) < window {
		return false, nil
	}
	a.slowAt[shop.ID] = now
	return false, a.slowDown(shop, in)
}

// slowDown is only ever Hindi or English, so a flood never costs a translation.
func (a *Agent) slowDown(shop *store.Shop, in Input) *Reply {
	lang := replyLang(inputLang(in.Lang, shop.Lang), in.Text)
	if lang != "en" {
		lang = "hi"
	}
	return say(lSlowDown, lang).with("limited", nil)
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

// and puts next below r as one message. The khata card stays under its own line, and next's card
// and buttons, if it has them, are the ones shown, so "hata do" undoes what was written last.
func (r *Reply) and(next *Reply) *Reply {
	if r.Ledger == "" && next.Ledger != "" {
		r.Ledger, r.cardAt = next.Ledger, next.cardAt+strings.Count(r.Text, "\n")+1
	}
	if next.Card != nil {
		r.Card = next.Card
	}
	if len(next.Options) > 0 {
		r.Options = next.Options
	}
	r.Text += "\n" + next.Text
	r.Speak += " " + next.Speak
	r.Saved = r.Saved || next.Saved
	return r
}

// stack joins replies into one message: entries in the order they were written, then any question,
// so the message ends with what the owner has to answer.
func stack(rs []*Reply) *Reply {
	var saved, asks []*Reply
	for _, r := range rs {
		if r.Saved {
			saved = append(saved, r)
		} else {
			asks = append(asks, r)
		}
	}
	order := append(saved, asks...)
	out := order[0]
	for _, r := range order[1:] {
		out = out.and(r)
	}
	return out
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
	if a.Parser != nil && a.RulesFirst {
		if in, err := a.Fallback.Parse(ctx, text, lang, pc); err == nil && nlu.Sure(in, text, pc) {
			return in
		}
	}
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

// pendingKind is the question a shop is waiting on, as kept in its pending row, so a value never
// changes once used. pendOnboard holds a setupState; every other kind holds a pendingEntry.
type pendingKind string

const (
	pendAskAmount      pendingKind = "ask_amount"
	pendAskCustomer    pendingKind = "ask_customer"
	pendChooseCustomer pendingKind = "choose_customer"
	pendChooseKind     pendingKind = "choose_kind"
	pendCreateCustomer pendingKind = "create_customer"
	pendChooseHelper   pendingKind = "choose_helper"
	pendConfirmHelper  pendingKind = "confirm_helper"
	pendSendOrder      pendingKind = "send_order"
	pendSendReminders  pendingKind = "send_reminders"
	pendAskPhone       pendingKind = "ask_phone"
	pendAskPack        pendingKind = "ask_pack"
	pendOnboard        pendingKind = "onboard"
)

// asking is the question as the parser is told it. known is false for a kind this version does not
// handle, as one left by an older version.
func (k pendingKind) asking() (q string, known bool) {
	switch k {
	case pendChooseCustomer, pendChooseHelper:
		return nlu.AskChoose, true
	case pendAskAmount:
		return "amount", true
	case pendAskCustomer:
		return "customer name", true
	case pendChooseKind:
		return "credit or payment", true
	case pendSendOrder:
		return nlu.AskOrder, true
	case pendAskPhone:
		return "phone number", true
	case pendCreateCustomer, pendConfirmHelper, pendSendReminders:
		return "confirm", true
	case pendAskPack:
		return "pack size (a number)", true
	case pendAskSupplier:
		return "who supplies the item (a distributor's name)", true
	case pendSupplierPhone:
		return "the distributor's mobile number", true
	case pendGoods:
		return "add the ordered goods to stock now, or keep them pending until they arrive", true
	case pendOnboard:
		return "", true
	}
	return "", false
}

// agrees reports a yes, or an "ok" or "theek hai". It is only for questions that change the khata:
// a question that sends something to another person waits for a clear "haan", since a bare "ok"
// may only mean the owner heard it.
func agrees(in *nlu.Intent) bool {
	return in.Type == nlu.Yes || in.Type == nlu.Ack
}

func askingFor(p *store.Pending) string {
	if p == nil {
		return ""
	}
	q, _ := pendingKind(p.Kind).asking()
	return q
}

// stalePending is a question the shop can no longer be asked: a kind Kaya does not handle, which
// would otherwise be read as a yes or no question until it expires, or setup's held entries once
// setup is done.
func stalePending(p *store.Pending, shop *store.Shop) bool {
	k := pendingKind(p.Kind)
	_, known := k.asking()
	return !known || k == pendOnboard && shop.Onboarded
}

func (a *Agent) respond(ctx context.Context, shop *store.Shop, in Input) (*Reply, error) {
	text := strings.TrimSpace(in.Text)
	lang := inputLang(in.Lang, shop.Lang)
	// A suspended shop gets one fixed line and nothing else; unlike the owner's pause, no word lifts it.
	if shop.Billing.Status == billing.Suspended {
		return suspendedLine(replyLang(lang, text)), nil
	}
	if text == "" || (in.STTConfidence >= 0 && in.STTConfidence < minHeard) {
		if r, err := a.unclearAnswer(ctx, shop.ID, in.Member, text, lang); r != nil || err != nil {
			return r, err
		}
		return say(lUnclear, replyLang(lang, text)).with("unclear", map[string]any{"heard": text}), nil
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
	if pending != nil && stalePending(pending, shop) {
		if err := a.Store.ClearPending(ctx, shop.ID); err != nil {
			return nil, err
		}
		pending = nil
	}
	if pending != nil && !pending.For(in.Member) {
		pending = nil
	}

	var setup setupState
	if !shop.Onboarded {
		if setup, err = a.readSetup(ctx, shop.ID, pending); err != nil {
			return nil, err
		}
	}

	data, err := a.load(ctx, shop.ID)
	if err != nil {
		return nil, err
	}
	pc := nlu.Context{Customers: data.customerCands(), Asking: askingFor(pending)}
	if !shop.Onboarded {
		pc.Onboarding = setup.question(shop)
	}
	for _, p := range data.products {
		pc.Products = append(pc.Products, nlu.Candidate{ID: p.ID, Name: p.Name, Aliases: p.Aliases, Detail: productDetail(p)})
	}
	for _, d := range data.distributors {
		pc.Distributors = append(pc.Distributors, d.Name)
	}
	if len(in.Shops) > 1 {
		pc.Shops, pc.ShopID = shopCands(in.Shops), shop.ID
	}
	if last, err := a.Store.LastTurn(ctx, shop.ID, 10*time.Minute, memberID(in.Member)); err == nil && last != nil {
		pc.PrevIntent, pc.PrevProduct, pc.PrevCustomer, pc.PrevReply = last.Intent, last.Product, last.Customer, last.Reply
	}
	hint := inputLang(in.Lang, shop.Lang)
	intent := a.parse(ctx, text, hint, pc)
	if detected := nlu.DetectLang(text); detected != "" && (intent.Engine != nlu.EngineLLM || intent.Lang == "" || nlu.OwnScript(detected)) {
		intent.Lang = detected
	}
	if intent.Lang == "" {
		intent.Lang = hint
	}
	lang = intent.Lang
	if in.Source == "whatsapp" {
		lang, _ = whatsappLang(lang, text, shop.Lang)
	}
	t := turn{a: a, shop: shop, data: data, in: in, intent: &intent, lang: lang, text: text, member: in.Member}
	r, err := t.respond(ctx, pending, setup)
	if err == nil {
		err = a.tellSoon(ctx, &t, r)
	}
	return r, err
}

func (t *turn) respond(ctx context.Context, pending *store.Pending, setup setupState) (*Reply, error) {
	shop, intent, lang := t.shop, t.intent, t.lang
	if !shop.Onboarded {
		r, err := t.onboard(ctx, setup)
		return t.tag(r), err
	}
	// A paused Kaya does nothing, not even finish a question she asked before the pause.
	if shop.Paused && intent.Type != nlu.Resume && intent.Type != nlu.Status {
		return t.tag(say(lIsPaused, lang).with("paused", nil)), nil
	}
	if other := t.otherShop(); other != "" {
		return t.tag(t.say(lOtherShop.f(other, other)).with("other_shop", map[string]any{"shop": other})), nil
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

// inputLang is the language a message came in, as the app or speech to text named it, else the
// shop's. "" and "auto" name none.
func inputLang(named, shop string) string {
	if named == "" || named == "auto" {
		return shop
	}
	return named
}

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
	member *store.Member
	// target is the order whose goods a stock line is for, when one was picked.
	target *int64
	// soonSaid is set once the reply already says which languages are coming.
	soonSaid bool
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
	if t.member.IsHelper() && ownerOnly[in.Type] {
		return t.say(lOwnerOnly).with("owner_only", nil), nil
	}
	switch in.Type {
	case nlu.AddHelper:
		return t.addHelper(ctx)
	case nlu.ListHelpers:
		return t.listHelpers(ctx)
	case nlu.RemoveHelper:
		return t.removeHelper(ctx)
	case nlu.NewShop, nlu.SwitchShop, nlu.ListShops:
		return t.shopIntent(ctx)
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
	case nlu.Receive:
		return t.receive(ctx)
	case nlu.SetPack:
		return t.setPack(ctx)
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
	case nlu.Yes, nlu.Ack, nlu.No:
		return sayRich(rOkay, t.lang), nil
	}
	if in.Customer != "" && in.Amount > 0 {
		cust, call, _, _ := t.findCustomer(in.Customer)
		if cust != nil {
			if err := t.setPending(ctx, pendChooseKind, pendingEntry{CustomerID: cust.ID, Call: call, Amount: in.Amount, Said: t.text, AudioID: t.in.AudioID}); err != nil {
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
	OrderIDs   []int64        `json:"order_ids,omitempty"`
	// A stock move waiting for a pack size: Qty of Unit of the product, and the question asked,
	// how many PackOf are in one Pack.
	ProductID int64   `json:"product_id,omitempty"`
	Qty       float64 `json:"qty,omitempty"`
	Unit      string  `json:"unit,omitempty"`
	QtyPlus   float64 `json:"qty_plus,omitempty"`
	UnitPlus  string  `json:"unit_plus,omitempty"`
	Pack      string  `json:"pack,omitempty"`
	PackOf    string  `json:"pack_of,omitempty"`
}

type pendingOpt struct {
	ID   int64  `json:"id"`
	Call string `json:"call"`
}

type pendingOrder struct {
	DistributorID int64   `json:"distributor_id"`
	Distributor   string  `json:"distributor"`
	ProductID     int64   `json:"product_id"`
	Product       string  `json:"product"`
	Qty           float64 `json:"qty"`
	Unit          string  `json:"unit"`
}

var honorificRe = regexp.MustCompile(`(?i)\b(ji|bhaiya|bhai|didi|aunty|uncle|akka|anna|sahab|seth|bhabhi|chacha)\b`)

// findCustomer matches what was said against the khata. call is how the owner refers to them. A
// name two khatas share in the owner's words ("Ramesh" for Ramesh Yadav and Ramesh Kumar) is
// always asked about, even when the model picked one of them.
func (t *turn) findCustomer(said string) (cust *store.Customer, call string, ties []nlu.Match, newName string) {
	cust, call, ties, newName = t.matchCustomer(said)
	if cust != nil {
		if shared := t.sharedName(cust.ID); len(shared) > 1 {
			return nil, "", shared, ""
		}
	}
	return cust, call, ties, newName
}

// sharedName is every customer the owner's message names as well as it names id, in the same
// words. It is empty when the message names id best, or does not name id at all.
func (t *turn) sharedName(id int64) []nlu.Match {
	matches := nlu.FindNames(nlu.Tokens(t.text), t.data.customerCands())
	i := slices.IndexFunc(matches, func(m nlu.Match) bool { return m.ID == id })
	if i < 0 {
		return nil
	}
	mine := matches[i]
	var ties []nlu.Match
	for _, m := range matches {
		if m.Start < mine.End && mine.Start < m.End && m.Score >= mine.Score {
			ties = append(ties, m)
		}
	}
	return ties
}

func (t *turn) matchCustomer(said string) (cust *store.Customer, call string, ties []nlu.Match, newName string) {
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
			if err := t.setPending(ctx, pendAskCustomer, pendingEntry{Kind: kind, Amount: amount, Items: items, Said: t.text, AudioID: t.in.AudioID}); err != nil {
				return nil, err
			}
			return t.say(lAskCustomer.f(rupees(amount))).with("ask", nil), nil
		}
		if in.AmountTooBig {
			return t.say(amountTooBig()).with("unsure", nil), nil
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
	case cust == nil && amount <= 0 && in.AmountTooBig:
		return t.say(amountTooBig()).with("unsure", nil), nil
	case cust == nil && (amount <= 0 || !plausibleName(newName)):
		return t.say(lNotSure).with("unsure", nil), nil
	case cust == nil:
		pe.Name = newName
		return t.newCustomer(ctx, pe, t.text, t.in.AudioID)
	case amount <= 0:
		pe.CustomerID, pe.Call = cust.ID, call
		if err := t.setPending(ctx, pendAskAmount, pe); err != nil {
			return nil, err
		}
		if in.AmountTooBig {
			return t.say(amountTooBig().join(lAskAmount.f(call))).with("ask", nil), nil
		}
		return t.say(lAskAmount.f(call)).with("ask", nil), nil
	}
	return t.saveEntry(ctx, cust.ID, call, kind, amount, items, t.text, t.in.AudioID)
}

// newCustomer handles an entry for a name the khata does not have. The shop's first customer gets a
// khata straight away, since there is nobody to mix them up with; any later one is asked about first.
func (t *turn) newCustomer(ctx context.Context, pe pendingEntry, said string, audio *int64) (*Reply, error) {
	if len(t.data.customers) > 0 {
		if err := t.setPending(ctx, pendCreateCustomer, pe); err != nil {
			return nil, err
		}
		return t.say(lNewCustomer.f(pe.Name)).with("confirm", map[string]any{"name": pe.Name}, "Haan", "Nahi"), nil
	}
	id, err := t.openKhata(ctx, pe.Name)
	if err != nil {
		return nil, err
	}
	return t.saveEntry(ctx, id, pe.Name, pe.Kind, pe.Amount, pe.Items, said, audio)
}

func (t *turn) openKhata(ctx context.Context, name string) (int64, error) {
	aliases := []string{strings.ToLower(name)}
	var id int64
	err := t.a.Store.Atomic(ctx, t.shop.ID, func(ctx context.Context) error {
		var err error
		if id, err = t.a.Store.CreateCustomer(ctx, t.shop.ID, name, aliases); err != nil {
			return err
		}
		return t.record(ctx, "customer", "Naya khata: "+name, "customers", id)
	})
	if err != nil {
		return 0, err
	}
	t.data.customers = append(t.data.customers, store.Customer{ID: id, Name: name, Aliases: aliases})
	if t.a.OnNewKhata != nil {
		t.a.OnNewKhata(t.shop.ID, id)
	}
	return id, nil
}

func (t *turn) askChoose(ctx context.Context, pe pendingEntry, ties []nlu.Match) (*Reply, error) {
	if len(ties) > 2 {
		ties = ties[:2]
	}
	for _, m := range ties {
		pe.Options = append(pe.Options, pendingOpt{ID: m.ID, Call: m.Name})
	}
	if err := t.setPending(ctx, pendChooseCustomer, pe); err != nil {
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
	var id int64
	var cust *store.Customer
	err := t.a.Store.Atomic(ctx, t.shop.ID, func(ctx context.Context) error {
		var err error
		if id, err = t.a.Store.AddEntry(ctx, t.shop.ID, customerID, kind, amount, items, said, audioID, t.in.Source, t.memberID()); err != nil {
			return err
		}
		if cust, err = t.a.Store.Customer(ctx, t.shop.ID, customerID); err != nil {
			return err
		}
		return t.record(ctx, "entry", fmt.Sprintf("%s %s · %s", rupees(amount), kindWord(kind).hi, cust.Name), "entries", id)
	})
	if err != nil {
		return nil, err
	}
	if t.member.IsHelper() && t.a.OnHelperEntry != nil {
		t.a.OnHelperEntry(t.shop.ID)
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
	n, err := t.a.Store.EntriesEver(ctx, t.shop.ID)
	if err != nil {
		return nil, err
	}
	if n == 1 {
		r = t.firstKhata(r, cust, kind, amount, call)
	}
	r.Saved = true
	return r.with("entry", map[string]any{
		"entry_id": id, "customer": cust.Name, "call": call, "kind": kind, "amount": amount,
		"balance": cust.Balance, "items": items, "said": said,
	}, "Galat hai, hata do"), nil
}

// firstKhata marks the shop's first entry: the entry as a small khata card, then what else Kaya can do.
func (t *turn) firstKhata(entry *Reply, cust *store.Customer, kind string, amount int64, call string) *Reply {
	tips := rFirstKhata.shows(call)
	if len(t.data.products) > 0 {
		tips = tips.then(rTipStock.shows(t.data.products[0].Name))
	}
	tips = tips.then(rTipEnd.fl(summaryClock(t.a.SummaryAt)))
	r := sayRich(rSaved.then(tips), t.lang)
	r.Speak = entry.Speak + " " + r.Speak
	r.Ledger, r.cardAt = ledgerCard(cust, kind, amount, t.lang), 1
	return r
}

func ledgerCard(cust *store.Customer, kind string, amount int64, lang string) string {
	entry := lCardCredit
	if kind == "payment" {
		entry = lCardPaid
	}
	due := lCardDue.f(rupees(cust.Balance))
	if cust.Balance < 0 {
		due = lCardAdvance.f(rupees(-cust.Balance))
	}
	e, _ := entry.f(rupees(amount)).in(lang)
	d, _ := due.in(lang)
	return "📒 " + cust.Name + "\n" + e + "\n" + d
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
	if in.QtyTooBig {
		return t.say(qtyTooBig()).with("unsure", nil), nil
	}
	if in.Product != "" {
		return t.orderItem(ctx, in.Product, in.Distributor, in.Qty, in.Unit)
	}
	var valid []pendingOrder
	var orphans []string
	for i := range t.data.products {
		p := &t.data.products[i]
		if p.Stock > p.ReorderLevel {
			continue
		}
		switch o := t.orderFor(p, 0, ""); {
		case o.DistributorID == 0:
			orphans = append(orphans, p.Name)
		case o.Qty > 0:
			valid = append(valid, o)
		}
	}
	switch {
	case len(valid) > 0:
		return t.askOrder(ctx, nil, valid, false)
	case len(orphans) > 0:
		return sayRich(rLowNoSupplier.f(strings.Join(orphans, ", ")).then(rOrderHow), t.lang).with("stock", nil), nil
	case in.Type == nlu.Reorder:
		return sayRich(plain(lStockFine).then(plain(lWhichProduct)).then(rOrderHow), t.lang).with("ask", nil), nil
	}
	return t.say(lStockFine).with("stock", nil), nil
}

// stock answers "aate ki kitni bori bachi hai?" and offers to reorder when it is low.
func (t *turn) stock(ctx context.Context) (*Reply, error) {
	if t.intent.Product == "" {
		return t.reorder(ctx)
	}
	prod := t.findProduct(t.intent.Product)
	if prod == nil {
		return t.notStocked(t.intent.Product), nil
	}
	data := stockCard(prod, prod.Stock, 0)
	name, left := same(prod.Name), amt(prod.Stock, prod.Unit, prod.Packs)
	if prod.Stock > prod.ReorderLevel {
		return t.say(lStockLeft.fl(name, left)).with("stock", data), nil
	}
	o := t.orderFor(prod, 0, "")
	if o.DistributorID == 0 || t.member.IsHelper() {
		if prod.Stock == 0 {
			return t.say(lStockOut.f(prod.Name)).with("stock", data), nil
		}
		return t.say(lStockStatusLo.fl(name, left)).with("stock", data), nil
	}
	if err := t.setPending(ctx, pendSendOrder, pendingEntry{Orders: []pendingOrder{o}, Said: t.text}); err != nil {
		return nil, err
	}
	order := amt(o.Qty, o.Unit, nil)
	if prod.Stock == 0 {
		return t.say(lStockOutAsk.fl(name, same(o.Distributor), order)).with("order_confirm", []pendingOrder{o}, "Haan, bhej do", "Nahi"), nil
	}
	return t.say(lStockLowAsk.fl(name, left, same(o.Distributor), order)).with("order_confirm", []pendingOrder{o}, "Haan, bhej do", "Nahi"), nil
}

// notStocked answers a stock line about goods the shop does not keep, or asks which goods when
// none were named.
func (t *turn) notStocked(said string) *Reply {
	if name := cleanName(said); name != "" {
		return t.say(lNotStocked.f(name)).with("unknown", nil)
	}
	return sayRich(rNameItem, t.lang).with("ask", nil)
}

// stockCard is the dashboard card for a product's stock, with the amounts already said.
func stockCard(p *store.Product, now, delta float64) map[string]any {
	data := map[string]any{"product": p.Name, "stock": now, "unit": p.Unit, "reorder_level": p.ReorderLevel,
		"stock_text": amt(now, p.Unit, p.Packs).hi, "reorder_text": amt(p.ReorderLevel, p.Unit, p.Packs).hi}
	if delta != 0 {
		data["delta"], data["delta_text"] = delta, amt(math.Abs(delta), p.Unit, nil).hi
	}
	return data
}

// productDetail tells the model how a product is counted: "kilo; 1 bori = 50 kilo".
func productDetail(p store.Product) string {
	parts := []string{p.Unit}
	keys := make([]string, 0, len(p.Packs))
	for k := range p.Packs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("1 %s = %s %s", k, units.Num(p.Packs[k]), p.Unit))
	}
	return strings.Join(parts, "; ")
}

// cat is two amounts said one after the other: "1 bori" and "48 kilo".
func (l line) cat(o line) line {
	return line{l.hi + " " + o.hi, l.hiSpeak + " " + o.hiSpeak, l.en + " " + o.en}
}

// amt is a quantity said in each language of a reply line, with the product's packs if given.
func amt(qty float64, unit string, packs units.Packs) line {
	t := units.Format(qty, unit, packs)
	return line{t.Hi, t.HiSpeak, t.En}
}

// moveStock handles "aate ki 10 bori aa gayi" and "2 bori cheeni bik gayi". It reads the new count
// back and offers a reorder when a sale takes the product to its reorder level.
func (t *turn) moveStock(ctx context.Context) (*Reply, error) {
	in := t.intent
	var n notes
	prod := t.findProduct(in.Product)
	if prod == nil {
		name := newItemName(in.Product)
		switch {
		case name == "":
			return t.notStocked(in.Product), nil
		case in.Type == nlu.StockOut:
			return sayRich(rNotKept.f(name, name), t.lang).with("unknown", nil), nil
		case in.Qty <= 0 || in.QtyTooBig || in.Confidence > 0 && in.Confidence < minSure:
			return t.notStocked(in.Product), nil
		}
		var created bool
		var err error
		if prod, created, err = t.addItem(ctx, name, in.Unit, in.Qty); err != nil {
			return nil, err
		}
		if created {
			n = append(n, rNewItem.f(prod.Name))
		}
	}
	var awaited *store.Awaited
	if in.Type == nlu.StockIn {
		var err error
		if awaited, err = t.awaitedFor(ctx, prod, in.Distributor); err != nil {
			return nil, err
		}
		if awaited != nil && in.Qty <= 0 && !in.QtyTooBig {
			in.Qty, in.Unit, in.QtyPlus, in.UnitPlus = awaited.Qty, awaited.Unit, 0, ""
		}
	}
	r, err := t.move(ctx, prod, awaited)
	if err != nil || r == nil {
		return r, err
	}
	return n.before(t, r), nil
}

// move adds or takes off stock of prod as the intent says, filling the awaited order if one is given.
func (t *turn) move(ctx context.Context, prod *store.Product, awaited *store.Awaited) (*Reply, error) {
	in := t.intent
	if in.Qty <= 0 && in.QtyTooBig {
		return t.say(qtyTooBig().join(lAskQty.f(prod.Name, prod.Unit))).with("ask", nil), nil
	}
	if in.Qty <= 0 {
		return t.say(lAskQty.f(prod.Name, prod.Unit)).with("ask", nil), nil
	}
	if in.Confidence > 0 && in.Confidence < minSure {
		return t.say(lNotSure).with("unsure", nil), nil
	}
	qty, ok := units.Convert(in.Qty, in.Unit, prod.Unit, prod.Packs)
	if !ok {
		return t.askPack(ctx, prod, in.Unit)
	}
	said := amt(in.Qty, orUnit(in.Unit, prod.Unit), nil)
	if in.QtyPlus > 0 {
		plus, ok := units.Convert(in.QtyPlus, in.UnitPlus, prod.Unit, prod.Packs)
		if !ok {
			return t.askPack(ctx, prod, in.UnitPlus)
		}
		qty = units.Round(qty + plus)
		said = said.cat(amt(in.QtyPlus, orUnit(in.UnitPlus, prod.Unit), nil))
	}
	name := same(prod.Name)
	if qty <= 0 {
		return t.say(lTooLittle.fl(said, name, same(prod.Unit))).with("unsure", nil), nil
	}
	if qty > limits.Qty {
		return t.say(qtyTooBig()).with("unsure", nil), nil
	}
	if in.Type == nlu.StockIn && prod.Stock+qty > limits.Stock {
		return t.say(lNotSure).with("unsure", nil), nil
	}
	if in.Type == nlu.StockOut && prod.Stock == 0 {
		return t.say(lStockWasOut.f(prod.Name)).with("stock", stockCard(prod, 0, 0)), nil
	}
	delta := qty
	if in.Type == nlu.StockOut {
		delta = -qty
	}
	verb := "aaya"
	if delta < 0 {
		verb = "gaya"
	}
	var now, moved float64
	err := t.a.Store.Atomic(ctx, t.shop.ID, func(ctx context.Context) error {
		moveID, stock, change, err := t.a.Store.MoveStock(ctx, t.shop.ID, prod.ID, delta, t.text)
		if err != nil {
			return err
		}
		now, moved = stock, change
		sign := "+"
		if moved < 0 {
			sign = "-"
		}
		if err := t.record(ctx, "stock", fmt.Sprintf("Stock: %s%s %s %s (%s)", sign, units.Num(math.Abs(moved)), prod.Unit, prod.Name, verb), "stock_moves", moveID); err != nil {
			return err
		}
		if awaited != nil {
			return t.a.Store.GoodsCame(ctx, t.shop.ID, awaited.ID, moveID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	data := stockCard(prod, now, moved)
	left := amt(now, prod.Unit, prod.Packs)
	var l line
	switch {
	case delta > 0:
		l = lStockAdded.fl(name, said, left)
	case moved > delta:
		l = lStockShort.fl(name, said, amt(-moved, prod.Unit, prod.Packs), name)
	case now == 0:
		l = lStockNowOut.fl(name, said, name)
	default:
		l = lStockRemoved.fl(name, said, left)
	}
	opts := []string{"Galat hai, hata do"}
	if delta < 0 && now <= prod.ReorderLevel && !t.member.IsHelper() {
		if o := t.orderFor(prod, 0, ""); o.DistributorID != 0 {
			if err := t.setPending(ctx, pendSendOrder, pendingEntry{Orders: []pendingOrder{o}, Said: t.text}); err != nil {
				return nil, err
			}
			if now == 0 {
				l = l.join(lOrderAskShort.fl(same(o.Distributor), amt(o.Qty, o.Unit, nil)))
			} else {
				l = l.join(lStockNowLow.fl(same(o.Distributor), amt(o.Qty, o.Unit, nil)))
			}
			opts = []string{"Haan, bhej do", "Nahi"}
		}
	}
	r := t.say(l)
	r.Saved = true
	r.with("stock", data, opts...)
	if awaited != nil {
		got := rGoodsOf.f(awaited.Distributor)
		if ordered, ok := units.Convert(awaited.Qty, awaited.Unit, prod.Unit, prod.Packs); ok && units.Round(ordered) != units.Round(qty) {
			got = got.then(rGoodsDiff.fl(amt(awaited.Qty, units.Say(awaited.Unit), nil)))
		}
		r = r.and(sayRich(got, t.lang))
	}
	return r, nil
}

// orUnit is the unit said, in the word a reply uses for it ("boree" is "bori"), or the product's own
// when none was.
func orUnit(said, unit string) string {
	if said == "" {
		return unit
	}
	return units.Say(said)
}

// askPack asks how a unit said and the product's unit relate ("Cheeni: 1 bori mein kitne kilo hote
// hain?"), bigger first, and keeps the stock move for the answer.
func (t *turn) askPack(ctx context.Context, prod *store.Product, unit string) (*Reply, error) {
	in := t.intent
	big, small := units.Say(unit), prod.Unit
	if !units.Bigger(big, small) {
		big, small = small, big
	}
	pe := pendingEntry{Kind: in.Type, ProductID: prod.ID, Qty: in.Qty, Unit: in.Unit, QtyPlus: in.QtyPlus, UnitPlus: in.UnitPlus,
		Pack: big, PackOf: small, Said: t.text, AudioID: t.in.AudioID}
	if err := t.setPending(ctx, pendAskPack, pe); err != nil {
		return nil, err
	}
	return t.say(lAskPack.f(prod.Name, big, small)).with("ask", nil), nil
}

// waitingMove is the stock move an ask_pack question is holding, said back: "Toor dal ki 2 bori".
func (t *turn) waitingMove(pe pendingEntry) (line, line) {
	name := "?"
	if prod := t.product(pe.ProductID); prod != nil {
		name = prod.Name
	}
	said := amt(pe.Qty, units.Say(pe.Unit), nil)
	if pe.QtyPlus > 0 {
		said = said.cat(amt(pe.QtyPlus, units.Say(pe.UnitPlus), nil))
	}
	return same(name), said
}

// packAnswered saves the pack size the owner gave (n of unit in one Pack, PackOf when no unit was
// said) and makes the stock move that was waiting for it. An answer that does not fit the product
// asks again.
func (t *turn) packAnswered(ctx context.Context, pe pendingEntry, n float64, unit, per, said string) (*Reply, error) {
	prod := t.product(pe.ProductID)
	if prod == nil {
		return t.say(lWhichProduct).with("ask", nil), nil
	}
	big, small := pe.Pack, orUnit(unit, pe.PackOf)
	if per != "" {
		big = units.Say(per)
	}
	saved, ok, err := t.savePack(ctx, prod, big, small, n)
	if err != nil {
		return nil, err
	}
	if !ok {
		if err := t.setPending(ctx, pendAskPack, pe); err != nil {
			return nil, err
		}
		if _, fixedPair := units.Ratio(big, small, nil); fixedPair {
			saved = saved.and(t.say(lAskPack.f(prod.Name, pe.Pack, pe.PackOf)).with("ask", nil))
		}
		return saved, nil
	}
	t.intent = &nlu.Intent{Type: pe.Kind, Product: prod.Name, Qty: pe.Qty, Unit: pe.Unit, QtyPlus: pe.QtyPlus, UnitPlus: pe.UnitPlus, Lang: t.intent.Lang}
	t.text = said
	r, err := t.moveStock(ctx)
	if err != nil || r == nil {
		return r, err
	}
	return saved.and(r), nil
}

// savePack keeps "1 big holds n small" for prod, as an action undo can take back. ok is false, and
// nothing is saved, when the size is fixed anyway (1 darjan = 12 packet, said back as always so) or
// when the two units do not fit the product (the reply then says how to tell it).
func (t *turn) savePack(ctx context.Context, prod *store.Product, big, small string, n float64) (r *Reply, ok bool, err error) {
	if r, ok := units.Ratio(big, small, nil); ok {
		return t.say(lPackAlways.fl(same(big), amt(r, small, nil))), false, nil
	}
	packs, ok := units.Learn(big, small, n, prod.Unit, prod.Packs)
	if !ok {
		return t.say(lPackNoLink.f(prod.Name, prod.Unit, big, prod.Unit)).with("ask", nil), false, nil
	}
	id, err := t.a.Store.SetPacks(ctx, t.shop.ID, prod.ID, packs)
	if err != nil {
		return nil, false, err
	}
	summary := fmt.Sprintf("Pack: 1 %s = %s %s %s", big, units.Num(n), small, prod.Name)
	if err := t.record(ctx, "stock", summary, "pack_changes", id); err != nil {
		return nil, false, err
	}
	prod.Packs = packs
	r = t.say(lPackSaved.fl(same(big), amt(n, small, nil)))
	r.Saved = true
	return r, true, nil
}

// setPack is the owner or a helper telling a pack size: "cheeni ki 1 bori 50 kilo ki hoti hai".
func (t *turn) setPack(ctx context.Context) (*Reply, error) {
	in := t.intent
	prod := t.findProduct(in.Product)
	if prod == nil {
		return t.say(lWhichProduct).with("ask", nil), nil
	}
	if in.Pack == "" || in.Unit == "" || in.Qty <= 0 {
		return t.say(lPackHow.f(prod.Name)).with("ask", nil), nil
	}
	r, saved, err := t.savePack(ctx, prod, units.Say(in.Pack), units.Say(in.Unit), in.Qty)
	if err != nil || !saved {
		return r, err
	}
	return r.with("stock", stockCard(prod, prod.Stock, 0), "Galat hai, hata do"), nil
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
		return lStockStatusLo.fl(same(p.Name), amt(p.Stock, p.Unit, p.Packs))
	}
	return lStockStatusOK.fl(same(p.Name), amt(p.Stock, p.Unit, p.Packs))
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

// orderFor drafts an order for p: what was said, or else its reorder quantity in the biggest pack
// it fills, so 500 kilo goes out as 10 bori.
func (t *turn) orderFor(p *store.Product, qty float64, unit string) pendingOrder {
	if qty <= 0 {
		qty, unit = units.Bulk(p.ReorderQty, p.Unit, p.Packs)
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
		if t.data.distributor(&o.DistributorID) == nil || t.product(o.ProductID) == nil {
			return nil, store.ErrNotFound
		}
		if _, ok := byDist[o.DistributorID]; !ok {
			distOrder = append(distOrder, o.DistributorID)
		}
		byDist[o.DistributorID] = append(byDist[o.DistributorID], o)
	}
	from := newSentFor(t.shop)
	msgs := map[int64]string{}
	for _, did := range distOrder {
		dist := t.data.distributor(&did)
		var lines []string
		for _, o := range byDist[did] {
			lines = append(lines, fmt.Sprintf("• %s: %s %s", o.Product, units.Num(o.Qty), o.Unit))
		}
		msgs[did] = orderText(from, dist.Name, lines, dist.Phone == "" || t.a.repliesReach(ctx, dist.Phone))
	}
	ids := map[int64][]int64{}
	err := t.a.Store.Atomic(ctx, t.shop.ID, func(ctx context.Context) error {
		for _, did := range distOrder {
			dist := t.data.distributor(&did)
			for _, o := range byDist[did] {
				pid := o.ProductID
				id, err := t.a.Store.CreateOrder(ctx, t.shop.ID, did, &pid, o.Qty, o.Unit, msgs[did])
				if err != nil {
					return err
				}
				if err := t.record(ctx, "order", fmt.Sprintf("Order: %s %s %s → %s", units.Num(o.Qty), o.Unit, o.Product, dist.Name), "orders", id); err != nil {
					return err
				}
				ids[did] = append(ids[did], id)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	var sentTo, savedFor []string
	var placed []map[string]any
	for _, did := range distOrder {
		dist := t.data.distributor(&did)
		sent := false
		if t.a.Sender != nil && t.a.Sender.Connected() && dist.Phone != "" {
			if err := t.a.Sender.SendText(ctx, dist.Phone, msgs[did]); err != nil {
				t.a.Log.Warn("order send failed", "err", err)
			} else {
				sent = true
			}
		}
		for i, o := range byDist[did] {
			id := ids[did][i]
			if sent {
				if err := t.a.Store.SetOrderStatus(ctx, t.shop.ID, id, store.OrderSent); err != nil {
					t.a.Log.Warn("order sent but not marked", "order", id, "err", err)
				}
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
	var all []int64
	for _, did := range distOrder {
		all = append(all, ids[did]...)
	}
	return t.askGoods(ctx, rep.with("order_placed", placed, "Galat hai, hata do"), all)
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
	shown := l
	var opts []string
	if len(s.Overdue) > 0 {
		var names, withDigits []string
		var ids []int64
		for _, c := range s.Overdue {
			names = append(names, fmt.Sprintf("%s (%s)", c.Name, rupees(c.Balance)))
			withDigits = append(withDigits, fmt.Sprintf("%s (%s%s)", c.Name, rupees(c.Balance), shownNumber(c)))
			ids = append(ids, c.ID)
		}
		shown = l.join(lOverdue.f(len(s.Overdue), strings.Join(withDigits, ", ")))
		l = l.join(lOverdue.f(len(s.Overdue), strings.Join(names, ", ")))
		if err := t.setPending(ctx, pendSendReminders, pendingEntry{Customers: ids, Said: t.text}); err != nil {
			return nil, err
		}
		opts = []string{"Haan, yaad dilao", "Nahi"}
	}
	if s.GoodsAwaited > 0 {
		w := rGoodsWaiting.f(s.GoodsAwaited)
		shown, l = shown.join(w.show), l.join(w.voice)
	}
	r := t.say(l)
	r.Text, _ = shown.in(t.lang)
	return r.with("summary", s, opts...), nil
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
	if cust == nil {
		return nil, store.ErrNotFound
	}
	if cust.Balance <= 0 {
		return t.say(lBalanceClear.f(call)).with("balance", nil), nil
	}
	if cust.RemindersOff {
		return t.say(lRemindOff.f(call)).with("reminders", nil), nil
	}
	if cust.Phone == "" {
		return t.askPhone(ctx, cust, call, line{})
	}
	if err := t.setPending(ctx, pendSendReminders, pendingEntry{Customers: []int64{cust.ID}, Said: t.text}); err != nil {
		return nil, err
	}
	if cust.PhoneCheck {
		return sayRich(rRemindNewNumber.f(call, rupees(cust.Balance), store.MaskPhone(cust.Phone)), t.lang).with("confirm", nil, "Haan", "Nahi"), nil
	}
	r := t.say(lRemindAsk.f(call, rupees(cust.Balance)))
	r.Text += endsIn(cust.Phone)
	return r.with("confirm", nil, "Haan", "Nahi"), nil
}

func (t *turn) sendReminders(ctx context.Context, ids []int64) (*Reply, error) {
	sent, queued := 0, 0
	var noPhone, off []string
	var seen []int64
	var ask *store.Customer
	var out []map[string]any
	from := newSentFor(t.shop)
	for _, id := range ids {
		c := t.data.customer(id)
		if c == nil || c.Balance <= 0 {
			continue
		}
		if c.RemindersOff {
			off = append(off, c.Name)
			continue
		}
		recent, err := t.a.Store.CustomerEntries(ctx, t.shop.ID, c.ID, recentLines+1)
		if err != nil {
			return nil, err
		}
		msg := reminderText(from, c, recent, c.Phone == "" || t.a.repliesReach(ctx, c.Phone))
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
		_ = t.record(ctx, "reminder", fmt.Sprintf("Reminder: %s (%s)", c.Name, rupees(c.Balance)), "reminders", 0)
		switch status {
		case "sent":
			sent++
		case "no_phone":
			noPhone = append(noPhone, c.Name)
			if ask == nil {
				ask = c
			}
		default:
			queued++
		}
		if c.PhoneCheck && status != "no_phone" {
			seen = append(seen, c.ID)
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
	if len(off) > 0 {
		l = l.join(lRemindOff.f(strings.Join(off, ", ")))
	}
	if len(seen) > 0 {
		if err := t.a.Store.PhoneSeen(ctx, t.shop.ID, seen); err != nil {
			return nil, err
		}
	}
	if ask != nil {
		r, err := t.askPhone(ctx, ask, ask.Name, l)
		if err != nil {
			return nil, err
		}
		r.Saved = true
		return r.with("reminders", out), nil
	}
	r := t.say(l)
	r.Saved = true
	return r.with("reminders", out), nil
}

// undo takes back the speaker's own last change. Only the owner reaches someone else's, by naming
// the customer or the helper.
func (t *turn) undo(ctx context.Context) (*Reply, error) {
	var customer *int64
	if t.intent.Customer != "" {
		cust, _, ties, newName := t.findCustomer(t.intent.Customer)
		switch {
		case len(ties) > 1:
			return t.say(lNotSure).with("unsure", nil), nil
		case cust == nil:
			return t.say(lNoCustomer.f(newName)).with("unknown", nil), nil
		}
		customer = &cust.ID
	}
	scope := store.UndoScope{By: t.memberID(), Customer: customer}
	if !t.member.IsHelper() && customer != nil {
		scope.By = nil
	}
	if !t.member.IsHelper() && nlu.MentionsHelper(t.text) {
		scope.By, scope.Helpers = nil, true
	}
	act, err := t.a.Store.UndoLast(ctx, t.shop.ID, undoWindow, scope)
	if errors.Is(err, store.ErrNothingToUndo) {
		return t.say(lNothingUndo).with("undo", nil), nil
	}
	if errors.Is(err, store.ErrNotYours) {
		if t.member.IsHelper() {
			return t.say(lUndoNotYours).with("owner_only", nil), nil
		}
		return t.say(lUndoOthers.f(act.Summary)).with("undo", nil), nil
	}
	if later := (*store.ChangedSinceError)(nil); errors.As(err, &later) {
		return t.say(lPackLater.f(later.Product)).with("undo", nil), nil
	}
	if err != nil {
		return nil, err
	}
	l := lUndone.f(act.Summary)
	// An order that already reached the distributor needs a cancel message, not just a khata change.
	if act.RefTable == "orders" {
		if o, err := t.a.Store.OrderInfo(ctx, t.shop.ID, act.RefID); err == nil && o.Status == "sent" {
			msg := cancelText(newSentFor(t.shop), o, o.Phone == "" || t.a.repliesReach(ctx, o.Phone))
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
	skip, err := a.suspendedShops(ctx)
	if err != nil {
		return 0, err
	}
	queued, err := a.Store.QueuedReminders(ctx, 50, skip)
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
		err := a.Store.SetReminderStatus(ctx, q.ShopID, q.ID, "sent")
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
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
		if w := a.WrittenBy; w != nil && w.Role == store.RoleHelper {
			s += " (" + w.Phone + ")"
		}
		if a.UndoneAt != nil {
			s += " (hataya)"
		}
		parts = append(parts, s)
	}
	return t.say(lStatus.f(strings.Join(parts, "; "))).with("status", acts), nil
}

// setupState is where a new shop is in setup. The step comes from the shop row: no name yet, or a
// name and no owner answer. Entries said before setup is done wait in the pending question.
type setupState struct {
	Held []heldEntry `json:"held,omitempty"`
	// LangAsked is set while the WhatsApp welcome's language question waits for an answer.
	LangAsked bool `json:"lang_asked,omitempty"`
	expired   []heldEntry
	greeted   bool
	away      bool
}

// heldEntry is an entry said before setup was done. Kaya reads it back ("phir Ramesh ke ₹200 likh
// dungi") and writes it once setup is done.
type heldEntry struct {
	Intent  nlu.Intent `json:"intent"`
	Said    string     `json:"said"`
	AudioID *int64     `json:"audio_id,omitempty"`
	At      time.Time  `json:"at"`
}

func (a *Agent) readSetup(ctx context.Context, shopID int64, p *store.Pending) (setupState, error) {
	var s setupState
	if p != nil && pendingKind(p.Kind) == pendOnboard {
		if err := json.Unmarshal(p.Payload, &s); err != nil {
			return s, err
		}
	}
	var fresh []heldEntry
	for _, h := range s.Held {
		if time.Since(h.At) > heldFor {
			s.expired = append(s.expired, h)
		} else {
			fresh = append(fresh, h)
		}
	}
	s.Held = fresh
	last, err := a.Store.LastKayaAt(ctx, shopID)
	if err != nil {
		return s, err
	}
	s.greeted = last != nil
	s.away = last != nil && time.Since(*last) > setupPause
	return s, nil
}

func (s setupState) question(shop *store.Shop) string {
	switch {
	case shop.Name != "":
		return nlu.SetupOwner
	case s.greeted:
		return nlu.SetupShop
	}
	return nlu.SetupStart
}

func isEntry(in *nlu.Intent) bool {
	return (in.Type == nlu.AddCredit || in.Type == nlu.Payment) && in.Amount > 0 && in.Customer != "" && plausibleName(cleanName(in.Customer))
}

func (t *turn) heldNow() heldEntry {
	return heldEntry{Intent: *t.intent, Said: t.text, AudioID: t.in.AudioID, At: time.Now()}
}

// same is the same entry said again, as a repeat or a WhatsApp retry.
func (h heldEntry) same(o heldEntry) bool {
	return h.Intent.Type == o.Intent.Type && h.Intent.Amount == o.Intent.Amount && strings.EqualFold(cleanName(h.Intent.Customer), cleanName(o.Intent.Customer))
}

func (s setupState) holds(h heldEntry) bool {
	for _, o := range s.Held {
		if o.same(h) {
			return true
		}
	}
	return false
}

// heldList names the entries waiting for setup: "Ramesh ke ₹200, Suresh ke ₹100 jama".
func heldList(held []heldEntry) line {
	var out line
	for i, h := range held {
		item := lHeldCredit
		if h.Intent.Type == nlu.Payment {
			item = lHeldPaid
		}
		l := item.f(cleanName(h.Intent.Customer), rupees(h.Intent.Amount))
		if i > 0 {
			l = line{", " + l.hi, ", " + l.hiSpeak, ", " + l.en}
		}
		out = line{out.hi + l.hi, out.hiSpeak + l.hiSpeak, out.en + l.en}
	}
	return out
}

// onboard sets up a new shop one question at a time: the shop's name, then what to call the owner.
// Entries held for more than a day are dropped, with a note, rather than written as if said today.
func (t *turn) onboard(ctx context.Context, s setupState) (*Reply, error) {
	if len(s.expired) == 0 {
		return t.setupStep(ctx, s)
	}
	var err error
	if len(s.Held) > 0 {
		err = t.setPending(ctx, pendOnboard, s)
	} else {
		err = t.a.Store.ClearPending(ctx, t.shop.ID)
	}
	if err != nil {
		return nil, err
	}
	r, err := t.setupStep(ctx, s)
	if err != nil {
		return nil, err
	}
	return sayRich(plain(lHeldExpired.fl(heldList(s.expired))), t.lang).and(r), nil
}

func (t *turn) setupStep(ctx context.Context, s setupState) (*Reply, error) {
	q := s.question(t.shop)
	if s.LangAsked && q != nlu.SetupOwner {
		if r, done, err := t.langAnswer(ctx, &s); done {
			return r, err
		}
	}
	switched, err := t.setupLang(ctx, q == nlu.SetupStart)
	if err != nil {
		return nil, err
	}
	switch {
	case isEntry(t.intent) && q == nlu.SetupOwner:
		return t.entryAtOwner(ctx, s)
	case isEntry(t.intent):
		return t.hold(ctx, s, q)
	case q == nlu.SetupOwner:
		return t.askedOwner(ctx, s, switched)
	}
	return t.askedShop(ctx, s, q, switched)
}

func (t *turn) hold(ctx context.Context, s setupState, q string) (*Reply, error) {
	in := t.intent
	if h := t.heldNow(); !s.holds(h) {
		if len(s.Held) >= heldUpTo {
			return sayRich(rHeldFull.f(heldUpTo).then(rAskShop), t.lang).with("ask", nil), nil
		}
		s.Held = append(s.Held, h)
		if err := t.setPending(ctx, pendOnboard, s); err != nil {
			return nil, err
		}
	}
	hold := rHoldCredit
	if in.Type == nlu.Payment {
		hold = rHoldPaid
	}
	r := hold.f(cleanName(in.Customer), rupees(in.Amount)).then(rAskShop)
	if q == nlu.SetupStart {
		r = rIntro.then(r)
	}
	return sayRich(r, t.lang).with("ask", nil), nil
}

func (t *turn) askedShop(ctx context.Context, s setupState, q string, switched bool) (*Reply, error) {
	in := t.intent
	name := strings.TrimSpace(in.ShopName)
	switch {
	case in.Type == nlu.No && len(s.Held) > 0:
		if err := t.a.Store.ClearPending(ctx, t.shop.ID); err != nil {
			return nil, err
		}
		return sayRich(rDropHeld.then(rAskShop), t.lang).with("cancelled", nil), nil
	case in.Type == nlu.Onboard && name != "":
	case q == nlu.SetupStart && t.whatsapp():
		return t.askLang(ctx, s)
	case q == nlu.SetupStart:
		return sayRich(rIntro.then(rPitch).then(rAskShop), t.lang).with("welcome", nil), nil
	default:
		return t.askAgain(rShopHint, rAskShop, switched, s, true), nil
	}
	for _, m := range t.in.Shops {
		if m.Shop.ID != t.shop.ID && strings.EqualFold(strings.Join(strings.Fields(m.Shop.Name), " "), strings.Join(strings.Fields(name), " ")) {
			return t.say(lShopNameTaken.fl(same(m.Shop.Name))).with("ask", nil), nil
		}
	}
	if err := t.a.Store.SetShopName(ctx, t.shop.ID, name); err != nil {
		return nil, err
	}
	t.shop.Name = name
	r := rNiceName.f(name)
	if q == nlu.SetupStart {
		r = rIntro.then(rPitch).then(r)
	}
	if owner := titleCase(strings.TrimSpace(in.OwnerName)); plausibleName(owner) {
		return t.finishWith(ctx, s, owner, r)
	}
	if t.shop.OwnerName != "" {
		return t.finishWith(ctx, s, t.shop.OwnerName, r)
	}
	if len(s.Held) > 0 {
		r = r.then(rHeldWaiting.fl(heldList(s.Held)))
	}
	return sayRich(r.then(rAskOwner), t.lang).with("ask", nil), nil
}

func (t *turn) askedOwner(ctx context.Context, s setupState, switched bool) (*Reply, error) {
	in := t.intent
	owner := titleCase(strings.TrimSpace(in.OwnerName))
	switch {
	case in.Type == nlu.Undo:
		if err := t.a.Store.SetShopName(ctx, t.shop.ID, ""); err != nil {
			return nil, err
		}
		return sayRich(rShopAgain.then(rAskShop), t.lang).with("ask", nil), nil
	case in.Type == nlu.No:
		owner = ""
	case in.Type != nlu.Onboard || !plausibleName(owner):
		return t.askAgain(rOwnerHint, rAskOwner, switched, s, false), nil
	}
	return t.finishWith(ctx, s, owner, rich{})
}

// entryAtOwner takes an entry said instead of the owner's name: setup ends without one, the held
// entries are written, then this one, through the usual checks, unless it repeats a held one.
func (t *turn) entryAtOwner(ctx context.Context, s setupState) (*Reply, error) {
	now := t.heldNow()
	if err := t.finishSetup(ctx, ""); err != nil {
		return nil, err
	}
	if s.holds(now) {
		return t.writeHeld(ctx, s.Held)
	}
	var out []*Reply
	if len(s.Held) > 0 {
		r, err := t.writeHeld(ctx, s.Held)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	t.intent, t.text, t.in.AudioID = &now.Intent, now.Said, now.AudioID
	r, err := t.write(ctx, now.Intent.Type, now.Intent.Amount, now.Intent.Items)
	if err != nil {
		return nil, err
	}
	return stack(append(out, r)), nil
}

// finishWith ends setup with the owner's name (or none), then writes the entries held during setup
// or asks for a first one.
func (t *turn) finishWith(ctx context.Context, s setupState, owner string, lead rich) (*Reply, error) {
	if err := t.finishSetup(ctx, owner); err != nil {
		return nil, err
	}
	head := rOwnerSkip
	if owner != "" {
		head = rOwnerOK.f(owner)
	}
	head = lead.then(head)
	if len(s.Held) > 0 {
		r, err := t.writeHeld(ctx, s.Held)
		if err != nil {
			return nil, err
		}
		return sayRich(head, t.lang).and(r), nil
	}
	data := map[string]any{"name": t.shop.Name, "owner": owner, "lang": t.lang}
	return sayRich(head.then(rTryEntry), t.lang).with("onboarded", data), nil
}

// writeHeld writes the entries held during setup, in the order they were said. Kaya read each name
// back when she held it, so a name gets its own khata without asking, and only the same name, not a
// similar one ("Rakesh" is not "Ramesh"), goes to a khata opened earlier in the batch.
func (t *turn) writeHeld(ctx context.Context, held []heldEntry) (*Reply, error) {
	var out []*Reply
	for _, h := range held {
		t.intent, t.text, t.in.AudioID = &h.Intent, h.Said, h.AudioID
		in := h.Intent
		name := cleanName(in.Customer)
		id, err := t.khataNamed(ctx, name)
		if err != nil {
			return nil, err
		}
		r, err := t.saveEntry(ctx, id, name, in.Type, in.Amount, in.Items, h.Said, h.AudioID)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return stack(out), nil
}

// khataNamed is the khata with exactly this name, opened if there is none.
func (t *turn) khataNamed(ctx context.Context, name string) (int64, error) {
	for _, c := range t.data.customers {
		if strings.EqualFold(c.Name, name) {
			return c.ID, nil
		}
	}
	return t.openKhata(ctx, name)
}

// setupLang picks the reply language during setup: the first message's, then the shop's, unless the
// owner names another language or writes in another script. It saves a change and reports it.
func (t *turn) setupLang(ctx context.Context, first bool) (bool, error) {
	lang := t.shop.Lang
	switch {
	case nlu.AskedLang(t.text) != "":
		lang = nlu.AskedLang(t.text)
	case first:
		lang = t.lang
	case nlu.ScriptLang(t.text) != "":
		lang = nlu.ScriptLang(t.text)
	case nlu.EnglishSentence(t.text):
		lang = "en"
	}
	// On WhatsApp a language not spoken yet changes nothing: the reply stays Hindi or English and the
	// shop keeps the language picked in the app, unless the owner picks Hindi or English.
	if t.whatsapp() && (!spoken(lang) || !spoken(t.shop.Lang) && nlu.AskedLang(t.text) == "") {
		return false, nil
	}
	t.lang = lang
	if lang == t.shop.Lang {
		return false, nil
	}
	if err := t.a.Store.SetLang(ctx, t.shop.ID, lang); err != nil {
		return false, err
	}
	t.shop.Lang = lang
	return true, nil
}

// askAgain repeats a setup question after an answer that was not one: with a hint, or plainly after
// a language switch, or after a long pause with what is still waiting to be written.
func (t *turn) askAgain(hint, question rich, switched bool, s setupState, restart bool) *Reply {
	r := hint
	switch {
	case switched:
		r = rSwitched.then(question)
	case s.away && len(s.Held) > 0:
		r = rHeldWaiting.fl(heldList(s.Held)).then(question)
	case s.away && restart:
		r = rAway.then(question)
	}
	return sayRich(r, t.lang).with("ask", nil)
}

func (t *turn) finishSetup(ctx context.Context, owner string) error {
	lang := t.lang
	if t.whatsapp() && !spoken(t.shop.Lang) {
		// Kannada or Tamil, picked in the app, stays the shop's language while WhatsApp speaks Hindi.
		lang = t.shop.Lang
	}
	if err := t.a.Store.FinishOnboarding(ctx, t.shop.ID, t.shop.Name, owner, lang); err != nil {
		return err
	}
	if err := t.a.Store.StartTrial(ctx, t.shop.ID); err != nil {
		return err
	}
	t.shop.OwnerName, t.shop.Onboarded = owner, true
	return t.a.Store.ClearPending(ctx, t.shop.ID)
}

// cancelled answers a "nahi". Before the shop's first entry it asks for one again, as setup's last step.
func (t *turn) cancelled(ctx context.Context) (*Reply, error) {
	n, err := t.a.Store.EntriesEver(ctx, t.shop.ID)
	if err != nil {
		return nil, err
	}
	r := plain(lCancelled)
	if n == 0 {
		r = r.then(rTryEntry)
	}
	return sayRich(r, t.lang).with("cancelled", nil), nil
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

	if in.Type == nlu.No && pendingKind(p.Kind) == pendGoods {
		return t.goodsCame(ctx, pe)
	}
	if in.Type == nlu.No {
		if err := clear(); err != nil {
			return nil, err
		}
		return t.cancelled(ctx)
	}
	said := pe.Said
	if said != t.text {
		said = pe.Said + " → " + t.text
	}
	audio := pe.AudioID
	if audio == nil {
		audio = t.in.AudioID
	}

	switch pendingKind(p.Kind) {
	case pendAskPhone:
		if t.member.IsHelper() || len(pe.Customers) != 1 {
			break
		}
		if phone, ok := phoneIn(t.text); ok {
			return t.savePhone(ctx, pe.Customers[0], phone, clear)
		}
	case pendAskAmount:
		amount, tooBig, unclear := in.Amount, in.AmountTooBig, false
		if amount == 0 {
			amount, unclear = nlu.AmountAnswer(t.text)
		}
		if amount > limits.Amount {
			amount, tooBig = 0, true
		}
		answer := in.Type == nlu.Unknown || agrees(in) || in.Customer == "" && (in.Type == nlu.AddCredit || in.Type == nlu.Payment)
		if answer && (tooBig || unclear) {
			l := lAskAmount.f(pe.Call)
			if tooBig {
				l = amountTooBig().join(l)
			}
			return t.say(l).with("ask", nil), nil
		}
		if amount > 0 && answer {
			if err := clear(); err != nil {
				return nil, err
			}
			return t.saveEntry(ctx, pe.CustomerID, pe.Call, pe.Kind, amount, pe.Items, said, audio)
		}
	case pendAskCustomer:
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
				return t.newCustomer(ctx, pe, said, audio)
			}
			return t.saveEntry(ctx, cust.ID, call, pe.Kind, pe.Amount, pe.Items, said, audio)
		}
	case pendChooseCustomer:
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
			if agrees(in) || in.Type == nlu.Unknown {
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
			if err := t.setPending(ctx, pendAskAmount, pe); err != nil {
				return nil, err
			}
			return t.say(lAskAmount.f(chosen.Call)).with("ask", nil), nil
		}
		return t.saveEntry(ctx, chosen.ID, chosen.Call, pe.Kind, pe.Amount, pe.Items, said, audio)
	case pendCreateCustomer:
		if agrees(in) {
			if err := clear(); err != nil {
				return nil, err
			}
			id, err := t.openKhata(ctx, pe.Name)
			if err != nil {
				return nil, err
			}
			if pe.Amount <= 0 {
				pe.CustomerID, pe.Call, pe.Said = id, pe.Name, said
				if err := t.setPending(ctx, pendAskAmount, pe); err != nil {
					return nil, err
				}
				return t.say(lAskAmount.f(pe.Name)).with("ask", nil), nil
			}
			return t.saveEntry(ctx, id, pe.Name, pe.Kind, pe.Amount, pe.Items, said, audio)
		}
	case pendChooseKind:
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
	case pendChooseHelper:
		if r, err := t.chooseHelper(ctx, pe); r != nil || err != nil {
			return r, err
		}
	case pendConfirmHelper:
		if r, err := t.confirmHelper(ctx, pe); r != nil || err != nil {
			return r, err
		}
	case pendAskPack:
		// Only a plain answer counts ("30", "50 kilo ki hoti hai"). Anything else goes on as a new
		// message, and Kaya says the stock move that was waiting was not written.
		var cand nlu.Candidate
		if prod := t.product(pe.ProductID); prod != nil {
			cand = nlu.Candidate{Name: prod.Name, Aliases: prod.Aliases}
		}
		if err := clear(); err != nil {
			return nil, err
		}
		if n, unit, per, ok := nlu.PackAnswer(t.text, pe.Pack, cand); ok {
			return t.packAnswered(ctx, pe, n, unit, per, said)
		}
		r, err := t.dispatch(ctx)
		if err != nil || r == nil {
			return r, err
		}
		name, amount := t.waitingMove(pe)
		return t.say(lPackDropped.fl(name, amount, same(pe.Pack))).and(r), nil
	case pendSendOrder:
		if t.member.IsHelper() {
			break
		}
		if in.Type == nlu.Yes && len(pe.Orders) == 1 && pe.Orders[0].Qty <= 0 {
			o := pe.Orders[0]
			return sayRich(rAskOrderQty.f(o.Distributor, o.Product), t.lang).with("ask", nil), nil
		}
		if in.Type == nlu.Yes {
			if err := clear(); err != nil {
				return nil, err
			}
			return t.sendOrders(ctx, nil, pe.Orders)
		}
		if in.Type == nlu.Ack {
			return sayRich(rOrderAgain, t.lang).with("order_confirm", pe.Orders, "Haan, bhej do", "Nahi"), nil
		}
		// "sirf 2 bori" changes the order's quantity, and Kaya asks again before sending it.
		if in.Type == nlu.Reorder && (in.Qty > 0 || in.QtyTooBig) && len(pe.Orders) == 1 && (in.Product == "" || in.Product == pe.Orders[0].Product) {
			if err := clear(); err != nil {
				return nil, err
			}
			t.intent.Product = pe.Orders[0].Product
			if t.intent.Distributor == "" {
				t.intent.Distributor = pe.Orders[0].Distributor
			}
			if t.intent.Unit == "" {
				t.intent.Unit = pe.Orders[0].Unit
			}
			return t.reorder(ctx)
		}
	case pendAskSupplier:
		if r, err := t.supplierGiven(ctx, pe); r != nil || err != nil {
			return r, err
		}
	case pendSupplierPhone:
		if r, err := t.phoneGiven(ctx, pe); r != nil || err != nil {
			return r, err
		}
	case pendGoods:
		if r, err := t.goodsCame(ctx, pe); r != nil || err != nil {
			return r, err
		}
	case pendSendReminders:
		if t.member.IsHelper() {
			break
		}
		if in.Type == nlu.Yes {
			if err := clear(); err != nil {
				return nil, err
			}
			return t.sendReminders(ctx, pe.Customers)
		}
		if in.Type == nlu.Ack {
			return sayRich(rRemindAgain, t.lang).with("confirm", nil, "Haan, yaad dilao", "Nahi"), nil
		}
	}
	if agrees(in) {
		return nil, nil
	}
	if err := clear(); err != nil {
		return nil, err
	}
	return nil, nil
}

var rupeeRe = regexp.MustCompile(`₹\s?([\d,]+)`)

// lastFourRe finds the shown "(…0002)" or ", …0002" of a number, which is never spoken.
var lastFourRe = regexp.MustCompile(`,?\s*\(?…\p{Nd}{4}\)?`)

// linkRe finds links, which a translated reply shows but its voice note does not read out.
var linkRe = regexp.MustCompile(`https?://\S+`)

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
				r.Text, r.Speak = text, speakable(linkRe.ReplaceAllString(lastFourRe.ReplaceAllString(text, ""), ""))
				return
			}
		}
		r.Lang = "hi"
		r.Speak = spellNumbersHindi(strings.ReplaceAll(r.Speak, "₹", ""))
	}
}

func (a *Agent) translate(ctx context.Context, text, lang string) (string, error) {
	name := nlu.LangName(lang)
	if name == "" {
		return "", errors.New("unsupported language")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	raw, err := a.Translate.ChatJSON(ctx,
		"You translate short replies of a friendly shop assistant named Kaya into "+name+" in native script. Keep person names, ₹ amounts and dates unchanged. Keep every emoji, line break, link and the symbols ⋯ and → where they are. Return JSON {\"text\": \"...\"}.",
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
	if shop.Billing.Status == billing.Suspended {
		return nil, ErrSuspended
	}
	data, err := a.load(ctx, shopID)
	if err != nil {
		return nil, err
	}
	owner, err := a.Store.Owner(ctx, shopID)
	if err != nil {
		return nil, err
	}
	t := turn{a: a, shop: shop, data: data, in: Input{Source: source, Member: owner}, intent: &nlu.Intent{Type: nlu.Summary}, lang: shop.Lang, member: owner}
	r, err := t.summary(ctx)
	if err != nil {
		return nil, err
	}
	if shop.OwnerName != "" {
		r = t.say(lHello.f(shop.OwnerName)).and(r)
	}
	a.warnDue(ctx, shop, r)
	a.finish(ctx, r)
	meta, _ := json.Marshal(map[string]any{"card": r.Card, "options": r.Options, "scheduled": true})
	if _, err := a.Store.AddMessage(ctx, shopID, store.Message{Role: "kaya", Text: r.Text, Speak: r.Speak, Lang: r.Lang, Source: source, Meta: meta, MemberID: memberID(owner)}); err != nil {
		return nil, err
	}
	a.changed(shopID)
	return r, nil
}

// shortAnswers are the yes and no words a short voice note is often heard as. Speech-to-text is
// least sure of a single word, so these come back unclear more than anything else.
var shortAnswers = map[string]bool{
	"haa": true, "haan": true, "han": true, "ha": true, "hanji": true, "haanji": true, "ji": true,
	"nahi": true, "nahin": true, "na": true, "naa": true, "yes": true, "no": true, "ok": true, "okay": true,
	"हाँ": true, "हां": true, "हा": true, "हाँजी": true, "जी": true, "नहीं": true, "नही": true, "ना": true,
}

// unclearAnswer answers a voice note heard unclearly as a short yes or no while Kaya waits for one:
// the question stays, and the reply asks for the button or a typed answer, since a yes may send an
// order or a reminder to someone. nil when it is not such a note.
func (a *Agent) unclearAnswer(ctx context.Context, shopID int64, m *store.Member, text, lang string) (*Reply, error) {
	word := strings.ToLower(strings.Trim(strings.TrimSpace(text), " .,!?।"))
	if !shortAnswers[word] {
		return nil, nil
	}
	p, err := a.Store.GetPending(ctx, shopID)
	if err != nil || p == nil || !p.For(m) {
		return nil, err
	}
	yes := "Haan"
	switch pendingKind(p.Kind) {
	case pendSendOrder, pendSendReminders:
		yes = "Haan, bhej do"
	case pendCreateCustomer, pendConfirmHelper:
	default:
		return nil, nil
	}
	if word != "yes" && word != "no" && word != "ok" && word != "okay" {
		lang = "hi"
	}
	return say(lUnclearAnswer.f(text), replyLang(lang, "")).with("unclear", map[string]any{"heard": text}, yes, "Nahi"), nil
}
