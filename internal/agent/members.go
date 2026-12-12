package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
	"github.com/dhananjay6561/kaya-dukaan/internal/store"
)

const (
	codeTTL       = 10 * time.Minute
	codeTries     = 5
	shopCodeTries = 20
	codeTriesIn   = time.Hour
	triedNumbers  = 10_000
)

// ownerOnly is what a helper may not do. Everything else (entries, balances, stock, undoing their
// own entry) a helper can.
var ownerOnly = map[string]bool{
	nlu.Remind: true, nlu.Reorder: true, nlu.Summary: true, nlu.Pause: true, nlu.Resume: true,
	nlu.AddHelper: true, nlu.ListHelpers: true, nlu.RemoveHelper: true,
}

func memberID(m *store.Member) *int64 {
	if m == nil {
		return nil
	}
	return &m.ID
}

func (t *turn) memberID() *int64 { return memberID(t.member) }

func (t *turn) setPending(ctx context.Context, kind pendingKind, payload any) error {
	return t.a.Store.SetPending(ctx, t.shop.ID, string(kind), payload, t.memberID())
}

func (t *turn) record(ctx context.Context, kind, summary, refTable string, refID int64) error {
	return t.a.Store.RecordAction(ctx, t.shop.ID, kind, summary, refTable, refID, t.memberID())
}

// ErrNotMember is a message from a member who is not, or no longer, in the shop.
var ErrNotMember = errors.New("not a member of this shop")

// member is who a message is from: m, read again under the shop's lock so a helper removed a
// moment ago cannot still write, or the owner for the dashboard.
func (a *Agent) member(ctx context.Context, shopID int64, m *store.Member) (*store.Member, error) {
	if m == nil {
		return a.Store.Owner(ctx, shopID)
	}
	if m.ShopID != shopID {
		return nil, fmt.Errorf("member %d in shop %d: %w", m.ID, shopID, ErrNotMember)
	}
	cur, err := a.Store.Member(ctx, shopID, m.ID)
	if err == nil && cur == nil {
		err = fmt.Errorf("member %d in shop %d: %w", m.ID, shopID, ErrNotMember)
	}
	return cur, err
}

// numbers fills each %s of l with masked numbers: shown as 98xxxx12, spoken by their last digits.
func numbers(l line, groups ...[]string) rich {
	show, voice := make([]line, len(groups)), make([]line, len(groups))
	for i, g := range groups {
		var s, v line
		for j, masked := range g {
			last := strings.Join(strings.Split(masked[max(0, len(masked)-2):], ""), " ")
			n := line{masked, masked, masked}
			sp := line{"aakhir mein " + last + " wala number", "आख़िर में " + last + " वाला नंबर", "the number ending in " + last}
			if j > 0 {
				n = line{", " + n.hi, ", " + n.hiSpeak, ", " + n.en}
				sp = line{", " + sp.hi, ", " + sp.hiSpeak, ", " + sp.en}
			}
			s = line{s.hi + n.hi, s.hiSpeak + n.hiSpeak, s.en + n.en}
			v = line{v.hi + sp.hi, v.hiSpeak + sp.hiSpeak, v.en + sp.en}
		}
		show[i], voice[i] = s, v
	}
	return rich{l.fl(show...), l.fl(voice...)}
}

func masked(hs []store.Member) []string {
	out := make([]string, len(hs))
	for i, h := range hs {
		out[i] = store.MaskPhone(h.Phone)
	}
	return out
}

func helperCards(hs []store.Member) []map[string]any {
	out := make([]map[string]any, len(hs))
	for i, h := range hs {
		out[i] = map[string]any{"member_id": h.ID, "phone": store.MaskPhone(h.Phone), "since": h.CreatedAt}
	}
	return out
}

// matches reports whether a helper's phone is the number the owner said: 98xxxx12, or its digits.
func matches(phone, ref string) bool {
	d := lastTen(phone)
	if pre, suf, ok := strings.Cut(ref, "xxxx"); ok {
		return strings.HasPrefix(d, pre) && strings.HasSuffix(d, suf)
	}
	return ref != "" && strings.HasSuffix(d, lastTen(ref))
}

func lastTen(phone string) string {
	var d []byte
	for i := 0; i < len(phone); i++ {
		if phone[i] >= '0' && phone[i] <= '9' {
			d = append(d, phone[i])
		}
	}
	if len(d) > 10 {
		d = d[len(d)-10:]
	}
	return string(d)
}

func (t *turn) helpers(ctx context.Context) ([]store.Member, error) {
	all, err := t.a.Store.Members(ctx, t.shop.ID)
	if err != nil {
		return nil, err
	}
	var hs []store.Member
	for _, m := range all {
		if m.Role == store.RoleHelper {
			hs = append(hs, m)
		}
	}
	return hs, nil
}

// addHelper gives the owner a code to send from the helper's phone, so a mistyped number never
// joins the khata.
func (t *turn) addHelper(ctx context.Context) (*Reply, error) {
	code, err := t.a.Store.NewJoinCode(ctx, t.shop.ID, t.memberID(), codeTTL)
	if err != nil {
		return nil, err
	}
	spaced := strings.Join(strings.Split(code, ""), " ")
	r := t.say(lHelperCode.f(spaced))
	r.Text = strings.Replace(r.Text, spaced, code, 1)
	r.secret = code
	return r.with("helper_code", map[string]any{"code": code, "minutes": int(codeTTL.Minutes())}), nil
}

func (t *turn) listHelpers(ctx context.Context) (*Reply, error) {
	hs, err := t.helpers(ctx)
	if err != nil {
		return nil, err
	}
	if len(hs) == 0 {
		return t.say(lNoHelpers).with("helpers", nil), nil
	}
	return sayRich(numbers(lHelpers, masked(hs)), t.lang).with("helpers", helperCards(hs)), nil
}

func (t *turn) removeHelper(ctx context.Context) (*Reply, error) {
	hs, err := t.helpers(ctx)
	if err != nil {
		return nil, err
	}
	if len(hs) == 0 {
		return t.say(lNoHelpers).with("helpers", nil), nil
	}
	pick := hs
	if ref := t.intent.Helper; ref != "" {
		pick = nil
		for _, h := range hs {
			if matches(h.Phone, ref) {
				pick = append(pick, h)
			}
		}
		if len(pick) == 0 {
			said := ref
			if !strings.Contains(ref, "xxxx") {
				said = store.MaskPhone(ref)
			}
			return sayRich(numbers(lNoSuchHelper, []string{said}, masked(hs)), t.lang).with("helpers", helperCards(hs)), nil
		}
	}
	if len(pick) == 1 && t.intent.Helper != "" {
		return t.dropHelper(ctx, pick[0])
	}
	pe := pendingEntry{Said: t.text}
	if len(pick) == 1 {
		pe.Options = []pendingOpt{{ID: pick[0].ID, Call: store.MaskPhone(pick[0].Phone)}}
		if err := t.setPending(ctx, pendConfirmHelper, pe); err != nil {
			return nil, err
		}
		return sayRich(numbers(lConfirmHelper, masked(pick)), t.lang).with("confirm", helperCards(pick), "Haan", "Nahi"), nil
	}
	for _, h := range pick {
		pe.Options = append(pe.Options, pendingOpt{ID: h.ID, Call: store.MaskPhone(h.Phone)})
	}
	if err := t.setPending(ctx, pendChooseHelper, pe); err != nil {
		return nil, err
	}
	return sayRich(numbers(lWhichHelper, masked(pick)), t.lang).with("choose", helperCards(pick), masked(pick)...), nil
}

// chooseHelper answers "Kise hataun?": a number, or first or second. nil means the owner moved on.
func (t *turn) chooseHelper(ctx context.Context, pe pendingEntry) (*Reply, error) {
	hs, err := t.helpers(ctx)
	if err != nil {
		return nil, err
	}
	asked := map[int64]store.Member{}
	for _, h := range hs {
		asked[h.ID] = h
	}
	var chosen []store.Member
	if c := t.intent.Choice; c >= 1 && c <= len(pe.Options) {
		if h, ok := asked[pe.Options[c-1].ID]; ok {
			chosen = append(chosen, h)
		}
	} else if ref := nlu.HelperRef(t.text); ref != "" {
		for _, o := range pe.Options {
			if h, ok := asked[o.ID]; ok && matches(h.Phone, ref) {
				chosen = append(chosen, h)
			}
		}
	}
	if len(chosen) == 1 {
		if err := t.a.Store.ClearPending(ctx, t.shop.ID); err != nil {
			return nil, err
		}
		return t.dropHelper(ctx, chosen[0])
	}
	if t.intent.Type == nlu.Yes || t.intent.Type == nlu.Unknown {
		var left []store.Member
		for _, o := range pe.Options {
			if h, ok := asked[o.ID]; ok {
				left = append(left, h)
			}
		}
		if len(left) > 0 {
			return sayRich(numbers(lWhichHelper, masked(left)), t.lang).with("choose", helperCards(left), masked(left)...), nil
		}
	}
	return nil, nil
}

// confirmHelper removes the one helper after the owner's "haan" to "98xxxx12 ko hata dun?".
func (t *turn) confirmHelper(ctx context.Context, pe pendingEntry) (*Reply, error) {
	if t.intent.Type != nlu.Yes || len(pe.Options) != 1 {
		return nil, nil
	}
	if err := t.a.Store.ClearPending(ctx, t.shop.ID); err != nil {
		return nil, err
	}
	hs, err := t.helpers(ctx)
	if err != nil {
		return nil, err
	}
	for _, h := range hs {
		if h.ID == pe.Options[0].ID {
			return t.dropHelper(ctx, h)
		}
	}
	return t.say(lNoHelpers).with("helpers", nil), nil
}

func (t *turn) dropHelper(ctx context.Context, h store.Member) (*Reply, error) {
	if err := t.a.Store.RemoveMember(ctx, t.shop.ID, h.ID); err != nil {
		return nil, err
	}
	m := store.MaskPhone(h.Phone)
	if err := t.record(ctx, "helper", "Helper hataya: "+m, "shop_members", h.ID); err != nil {
		return nil, err
	}
	r := sayRich(numbers(lHelperRemoved, []string{m}), t.lang)
	r.Saved = true
	return r.with("helper_removed", map[string]any{"member_id": h.ID, "phone": m}), nil
}

// Join answers a 6-digit helper code sent to Kaya from phone, which belongs to fromShop (0 for a
// number no shop knows). A number no shop knows joins the shop the code belongs to; a number that
// belongs to a shop is refused, and so is a code of a suspended shop. handled is false when the
// message is not a code to act on, so it goes on as a normal message: any message for a known
// number or a shop's customer or distributor whose code matches nothing ("100000" may be an
// amount), or once the number or its shop has made too many wrong tries.
func (a *Agent) Join(ctx context.Context, phone, text string, fromShop int64) (r *Reply, handled bool, err error) {
	known := fromShop != 0
	code := nlu.JoinCode(text)
	if code == "" {
		return nil, false, nil
	}
	quiet := known
	if !known {
		refs, err := a.Store.ContactsByPhone(ctx, phone)
		if err != nil {
			return nil, false, err
		}
		quiet = len(refs) > 0
	}
	lang := "hi"
	if nlu.DetectLang(text) == "en" {
		lang = "en"
	}
	if !a.codeTriesLeft(phone, fromShop, time.Now()) {
		if quiet {
			return nil, false, nil
		}
		return say(lCodeWait, lang).with("join", nil), true, nil
	}
	var started int64
	held := 0
	if known {
		if started, held, err = a.startedBeforeJoining(ctx, phone); err != nil {
			return nil, false, err
		}
	}
	shop, m, err := a.Store.Join(ctx, phone, code)
	if errors.Is(err, store.ErrHeldEntries) {
		if !a.askedToDrop(phone, time.Now()) {
			return say(lJoinAskHeld.f(max(held, 1)), lang).with("join", nil), true, nil
		}
		shop, m, err = a.Store.JoinDroppingHeld(ctx, phone, code)
	}
	switch {
	case errors.Is(err, store.ErrBadCode):
		a.codeTried(phone, fromShop, time.Now())
		if quiet {
			return nil, false, nil
		}
		return say(lBadCode, lang).with("join", nil), true, nil
	case errors.Is(err, store.ErrShopOff):
		return suspendedLine(lang), true, nil
	case errors.Is(err, store.ErrPhoneTaken):
		a.codeTried(phone, fromShop, time.Now())
		return say(lCodeTaken, lang).with("join", nil), true, nil
	case err != nil:
		return nil, false, err
	}
	if started != 0 {
		a.changed(started)
	}
	lang = shop.Lang
	if lang != "en" {
		lang = "hi"
	}
	a.helperJoined(ctx, shop, m, lang)
	name := line{shop.Name, shop.Name, shop.Name}
	if shop.Name == "" {
		name = line{"is dukaan", "इस दुकान", "this shop"}
	}
	l := lJoinWelcome.fl(name)
	if held > 0 {
		l = l.join(lJoinDropped.f(held))
	}
	r = say(l, lang).with("joined", map[string]any{"shop": shop.Name, "dropped": held})
	a.finish(ctx, r)
	return r, true, nil
}

// askedToDrop reports whether phone was told in the last joinAskFor that joining drops the entries
// it said during setup, so sending the code again means yes. Otherwise it notes that it asks now.
func (a *Agent) askedToDrop(phone string, now time.Time) bool {
	a.rmu.Lock()
	defer a.rmu.Unlock()
	if a.joinAsks == nil {
		a.joinAsks = map[string]time.Time{}
	}
	if at, ok := a.joinAsks[phone]; ok && now.Sub(at) < joinAskFor {
		delete(a.joinAsks, phone)
		return true
	}
	for p, at := range a.joinAsks {
		if now.Sub(at) >= joinAskFor {
			delete(a.joinAsks, p)
		}
	}
	if len(a.joinAsks) < triedNumbers {
		a.joinAsks[phone] = now
	}
	return false
}

const joinAskFor = 10 * time.Minute

// startedBeforeJoining is the shop a number was still setting up, which joining deletes, and the
// entries said during that setup, so the helper can be told to say them again and the dashboards
// can drop the shop.
func (a *Agent) startedBeforeJoining(ctx context.Context, phone string) (shopID int64, held int, err error) {
	shop, _, err := a.Store.MemberByPhone(ctx, phone)
	if err != nil || shop == nil || shop.Onboarded {
		return 0, 0, err
	}
	p, err := a.Store.GetPending(ctx, shop.ID)
	if err != nil || p == nil || pendingKind(p.Kind) != pendOnboard {
		return shop.ID, 0, err
	}
	var s setupState
	if err := json.Unmarshal(p.Payload, &s); err != nil {
		return shop.ID, 0, err
	}
	return shop.ID, len(s.Held), nil
}

// helperJoined tells the owner, on WhatsApp and in the shop's chat. The helper has joined already,
// so a failure here is only logged.
func (a *Agent) helperJoined(ctx context.Context, shop *store.Shop, m *store.Member, lang string) {
	masked := store.MaskPhone(m.Phone)
	if err := a.Store.RecordAction(ctx, shop.ID, "helper", "Helper juda: "+masked, "shop_members", m.ID, m.AddedBy); err != nil {
		a.Log.Warn("helper joined", "shop", shop.ID, "err", err)
	}
	owner, err := a.Store.Owner(ctx, shop.ID)
	if err != nil {
		a.Log.Warn("helper joined", "shop", shop.ID, "err", err)
	}
	r := sayRich(numbers(lHelperJoined, []string{masked}), lang).with("helper_joined", map[string]any{"member_id": m.ID, "phone": masked})
	a.finish(ctx, r)
	if _, err := a.Store.AddMessage(ctx, shop.ID, store.Message{Role: "kaya", Text: r.Text, Speak: r.Speak, Lang: r.Lang, Source: "whatsapp", MemberID: memberID(owner)}); err != nil {
		a.Log.Warn("helper joined", "shop", shop.ID, "err", err)
	}
	if owner != nil && !strings.HasPrefix(owner.Phone, "web-") && a.Sender != nil && a.Sender.Connected() {
		if err := a.Sender.SendText(ctx, owner.Phone, r.Text); err != nil {
			a.Log.Warn("helper joined", "shop", shop.ID, "err", err)
		}
	}
	a.changed(shop.ID)
}

// prune drops tries older than codeTriesIn under key k, and the key once none are left.
func prune[K comparable](m map[K][]time.Time, k K, now time.Time) int {
	kept := m[k][:0]
	for _, t := range m[k] {
		if now.Sub(t) < codeTriesIn {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(m, k)
	} else {
		m[k] = kept
	}
	return len(kept)
}

// codeTriesLeft allows codeTries wrong codes per number and shopCodeTries per shop each
// codeTriesIn. It tracks at most triedNumbers numbers; when that many are still in their hour, a
// number it does not track yet has to wait, so the map never grows without bound.
func (a *Agent) codeTriesLeft(phone string, shopID int64, now time.Time) bool {
	a.rmu.Lock()
	defer a.rmu.Unlock()
	if a.tries == nil {
		a.tries, a.shopTries = map[string][]time.Time{}, map[int64][]time.Time{}
	}
	n := prune(a.tries, phone, now)
	if n >= codeTries || shopID != 0 && prune(a.shopTries, shopID, now) >= shopCodeTries {
		return false
	}
	if n == 0 && len(a.tries) >= triedNumbers {
		for p := range a.tries {
			prune(a.tries, p, now)
		}
		return len(a.tries) < triedNumbers
	}
	return true
}

func (a *Agent) codeTried(phone string, shopID int64, now time.Time) {
	a.rmu.Lock()
	defer a.rmu.Unlock()
	if a.tries == nil {
		a.tries, a.shopTries = map[string][]time.Time{}, map[int64][]time.Time{}
	}
	a.tries[phone] = append(a.tries[phone], now)
	if shopID != 0 {
		a.shopTries[shopID] = append(a.shopTries[shopID], now)
	}
}
