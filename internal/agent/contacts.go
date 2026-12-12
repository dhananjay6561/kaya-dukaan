package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/billing"
	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
	"github.com/dhananjay6561/kaya-dukaan/internal/store"
)

const (
	contactAckEvery = 24 * time.Hour
	contactPickFor  = time.Hour
	contactMsgs     = 20 // a contact's messages handled per codeTriesIn; the rest are dropped
)

// Replies to customers and distributors, in Hinglish like the messages they got from Kaya's number.
const (
	cAck       = "Ye message *%s* ki taraf se tha. Aapka jawab unhe bhej diya hai."
	cPicked    = "Theek hai, aapka message *%s* ko bhej diya hai."
	cWhichShop = "Namaste! Ye Kaya ka number hai, jo dukaanon ka hisaab rakhti hai. Aapka number in dukaanon mein hai:\n%s\nAapka message kis dukaan ke liye hai? Bas number bhejiye, jaise 1."
	cShopOff   = "*%s* abhi Kaya par nahi hai, isliye aapka message unhe nahi gaya. Kripya dukaan se seedha baat kijiye."
	cStopped   = "Theek hai, ab *%s* ki taraf se aapko reminder nahi aayenge. Dobara chahiye to START likhiye."
	cStarted   = "Theek hai, *%s* ki taraf se reminder phir se chalu ho gaye."
	cVoiceNote = "🎙️ voice note"
)

// ContactInput is a message to Kaya's number from a phone that a shop saved as a customer or
// distributor.
type ContactInput struct {
	Phone     string
	Text      string
	Audio     []byte
	AudioMime string
	// Hear turns the voice note into text for the shop it goes to, "" when it cannot. It is only
	// called once a shop that is not suspended will get the message.
	Hear func(ctx context.Context, shop *store.Shop) (string, error)
}

type contactMsg struct {
	text  string
	voice bool
	audio []byte
	mime  string
}

type contactAsk struct {
	shops []int64
	held  []contactMsg
	until time.Time
}

const heldMax = 5

type contactPick struct {
	shop  int64
	until time.Time
}

type ackKey struct {
	phone string
	shop  int64
}

// Contact answers a message from a shop's customer or distributor. What they say is passed on to
// the owner and kept in the shop's chat as their words; it is never read as an instruction and
// never touches the khata. The one thing it can change is a customer's own reminders, with STOP
// or START. handled is false when no shop saved the phone; reply is "" when nothing goes back.
func (a *Agent) Contact(ctx context.Context, in ContactInput) (reply string, handled bool, err error) {
	refs, err := a.Store.ContactsByPhone(ctx, in.Phone)
	if err != nil || len(refs) == 0 {
		return "", false, err
	}
	now := time.Now()
	if !a.contactAllow(in.Phone, now) {
		return "", true, nil
	}
	msg := contactMsg{text: strings.TrimSpace(in.Text), voice: len(in.Audio) > 0, audio: in.Audio, mime: in.AudioMime}
	ref, msgs, picked, reply, err := a.routeContact(ctx, in.Phone, msg, refs, now)
	if err != nil || ref == nil {
		return reply, true, err
	}
	customer := slices.ContainsFunc(refs, func(r store.ContactRef) bool { return r.ShopID == ref.ShopID && r.Kind == store.KindCustomer })
	reply, err = a.contactSaid(ctx, *ref, in, msgs, picked, customer, now)
	return reply, true, err
}

// routeContact picks the shop a contact's message is for: the only shop that saved the phone, else
// the one that last sent it a reminder or an order, else the one the contact picked. With none it
// asks the contact and holds their messages until they answer.
func (a *Agent) routeContact(ctx context.Context, phone string, msg contactMsg, refs []store.ContactRef, now time.Time) (*store.ContactRef, []contactMsg, bool, string, error) {
	var shops []int64
	first := map[int64]store.ContactRef{}
	for _, r := range refs {
		if _, ok := first[r.ShopID]; !ok {
			first[r.ShopID] = r
			shops = append(shops, r.ShopID)
		}
	}
	if len(shops) == 1 || refs[0].Fresh {
		return &refs[0], []contactMsg{msg}, false, "", nil
	}
	if id, ok := a.pickedShop(phone, now); ok {
		if r, ok := first[id]; ok {
			return &r, []contactMsg{msg}, false, "", nil
		}
	}
	names := make([]string, len(shops))
	for i, id := range shops {
		sh, err := a.Store.Shop(ctx, id)
		if err != nil {
			return nil, nil, false, "", err
		}
		if names[i] = fmt.Sprintf("Dukaan %d", i+1); sh != nil && sh.Name != "" {
			names[i] = sh.Name
		}
	}
	ask, open := a.openAsk(phone, now)
	if open && slices.Equal(ask.shops, shops) {
		if i, more := pickShop(msg.text, names); i >= 0 && !msg.voice {
			a.pick(phone, shops[i], now)
			r := first[shops[i]]
			if more {
				return &r, append(slices.Clip(ask.held), msg), true, "", nil
			}
			return &r, ask.held, true, "", nil
		}
	} else {
		ask = contactAsk{shops: shops}
	}
	held := msg
	held.audio = nil
	if len(ask.held) < heldMax {
		ask.held = append(slices.Clip(ask.held), held)
	}
	ask.until = now.Add(contactPickFor)
	a.ask(phone, ask, now)
	var list []string
	for i, n := range names {
		list = append(list, fmt.Sprintf("%d. %s", i+1, n))
	}
	return nil, nil, false, fmt.Sprintf(cWhichShop, strings.Join(list, "\n")), nil
}

var pickWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields("number no dukaan dukan shop wale wali wala ke ki ka liye hai ji bhaiya bhai option") {
		pickWords[nlu.Canon(w)] = true
	}
}

// pickShop reads the contact's answer to "kis dukaan ke liye hai?": the number of a shop in the
// list on its own ("2", "number 2"), or a shop's name. -1 when it is neither, or could be more
// than one. more is true when the answer also says something else, which is then passed on too.
func pickShop(text string, names []string) (int, bool) {
	toks := nlu.Tokens(text)
	if len(toks) == 0 {
		return -1, false
	}
	if nums := nlu.Numbers(toks); len(nums) == 1 && onlyNumber(toks, nums[0]) {
		if v := int(nums[0].Int()); v >= 1 && v <= len(names) {
			return v - 1, false
		}
		return -1, false
	}
	said := " " + canonJoin(toks) + " "
	found, words := -1, 0
	for i, name := range names {
		nt := nlu.Tokens(name)
		if len(nt) == 0 || !strings.Contains(said, " "+canonJoin(nt)+" ") {
			continue
		}
		if found >= 0 {
			return -1, false
		}
		found, words = i, len(nt)
	}
	if found < 0 {
		return -1, false
	}
	other := 0
	for _, t := range toks {
		if !pickWords[nlu.Canon(t)] {
			other++
		}
	}
	return found, other > words
}

func onlyNumber(toks []string, n nlu.Number) bool {
	for i, t := range toks {
		if (i < n.Start || i >= n.End) && !pickWords[nlu.Canon(t)] {
			return false
		}
	}
	return true
}

func canonJoin(toks []string) string {
	out := make([]string, len(toks))
	for i, t := range toks {
		out[i] = nlu.Canon(t)
	}
	return strings.Join(out, " ")
}

// contactSaid passes the messages on to the shop, each with any STOP or START it carries. A
// suspended shop gets nothing but a customer's STOP or START; the contact is told once a day that
// the shop is not on Kaya.
func (a *Agent) contactSaid(ctx context.Context, ref store.ContactRef, in ContactInput, msgs []contactMsg, picked, customer bool, now time.Time) (string, error) {
	shop, err := a.Store.Shop(ctx, ref.ShopID)
	if err != nil || shop == nil {
		return "", err
	}
	c, err := a.Store.Contact(ctx, shop.ID, ref.Kind, ref.ID)
	if errors.Is(err, store.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	suspended := shop.Billing.Status == billing.Suspended
	texts, wants := make([]string, len(msgs)), make([]string, len(msgs))
	for i, m := range msgs {
		text := m.text
		if m.voice && len(m.audio) > 0 && !suspended && in.Hear != nil {
			if text, err = in.Hear(ctx, shop); err != nil {
				a.Log.Warn("contact voice note", "shop", shop.ID, "err", err)
				text = ""
			}
		}
		texts[i], _ = nlu.CleanInput(text)
		if customer {
			wants[i] = a.contactWants(ctx, texts[i], !suspended)
		}
	}
	defer a.lockShop(shop.ID)()
	reply := ""
	for i, m := range msgs {
		if texts[i] == "" && !m.voice {
			continue
		}
		said := shown(texts[i], m.voice)
		state, notes, err := a.contactOpts(ctx, shop, in.Phone, wants[i])
		if err != nil {
			return "", err
		}
		switch wants[i] {
		case nlu.WantStop:
			reply = fmt.Sprintf(cStopped, shop.Name)
		case nlu.WantStart:
			reply = fmt.Sprintf(cStarted, shop.Name)
		}
		if suspended {
			if state != "" {
				if err := a.keepContact(ctx, shop, c, said, nil, state); err != nil {
					return "", err
				}
				a.changed(shop.ID)
			}
			continue
		}
		var audioID *int64
		if m.voice && len(m.audio) > 0 {
			mime := m.mime
			if mime == "" {
				mime = "audio/ogg"
			}
			id, err := a.Store.SaveAudio(ctx, shop.ID, mime, m.audio)
			if err != nil {
				return "", err
			}
			audioID = &id
		}
		if err := a.keepContact(ctx, shop, c, said, audioID, state); err != nil {
			return "", err
		}
		a.tellOwner(ctx, shop, append([]line{lContactSaid.fl(same(c.Name), contactKind(c.Kind), same(quoted(said)), same(showPhone(in.Phone)))}, notes...)...)
		a.changed(shop.ID)
	}
	switch {
	case picked && !suspended:
		a.ackDue(in.Phone, shop.ID, now)
		return strings.TrimSpace(fmt.Sprintf(cPicked, shop.Name) + "\n" + reply), nil
	case reply != "":
		return reply, nil
	case !a.ackDue(in.Phone, shop.ID, now):
		return "", nil
	case suspended:
		return fmt.Sprintf(cShopOff, shop.Name), nil
	}
	return fmt.Sprintf(cAck, shop.Name), nil
}

// quoted marks every line of a contact's message as a WhatsApp quote, so nothing they write can
// pass for Kaya's own words.
func quoted(s string) string {
	return "> " + strings.ReplaceAll(s, "\n", "\n> ")
}

// contactWants reads a customer's STOP or START: the built-in parser first, then the model when
// model is set and the parser found neither.
func (a *Agent) contactWants(ctx context.Context, text string, model bool) string {
	if text == "" {
		return ""
	}
	if r, ok := a.Fallback.(nlu.ContactReader); ok {
		if w, _ := r.ContactWants(ctx, text); w != "" {
			return w
		}
	}
	r, ok := a.Parser.(nlu.ContactReader)
	if !model || !ok {
		return ""
	}
	w, err := r.ContactWants(ctx, text)
	if err != nil {
		a.Log.Warn("contact stop or start", "err", err)
	}
	return w
}

// contactOpts turns the shop's reminders to this phone off or on for want, and returns the new
// state and the note for the owner when that changed anything. A suspended shop's owner is not
// sent the note; the chat shows it.
func (a *Agent) contactOpts(ctx context.Context, shop *store.Shop, phone, want string) (string, []line, error) {
	if want == "" {
		return "", nil, nil
	}
	off := want == nlu.WantStop
	names, err := a.Store.SetRemindersOff(ctx, shop.ID, phone, off)
	if err != nil || len(names) == 0 {
		return "", nil, err
	}
	if off {
		return "off", []line{lContactOff.fl(same(strings.Join(names, ", ")))}, nil
	}
	return "on", []line{lContactOn.fl(same(strings.Join(names, ", ")))}, nil
}

func shown(text string, voice bool) string {
	switch {
	case voice && text != "":
		return cVoiceNote + ": " + text
	case voice:
		return cVoiceNote
	}
	return text
}

func same(s string) line { return line{s, s, s} }

func contactKind(kind string) line {
	if kind == store.KindDistributor {
		return line{"distributor", "डिस्ट्रीब्यूटर", "distributor"}
	}
	return line{"customer", "ग्राहक", "customer"}
}

// keepContact saves what a contact said in the shop's chat, marked as theirs.
func (a *Agent) keepContact(ctx context.Context, shop *store.Shop, c *store.Contact, said string, audioID *int64, reminders string) error {
	meta := map[string]any{"contact": map[string]any{"kind": c.Kind, "id": c.ID, "name": c.Name}}
	if reminders != "" {
		meta["reminders"] = reminders
	}
	raw, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	_, err = a.Store.AddMessage(ctx, shop.ID, store.Message{Role: "contact", Text: said, Lang: shop.Lang, AudioID: audioID, Source: "whatsapp", Meta: raw})
	return err
}

// tellOwner sends the owner one WhatsApp message of these lines in Hindi or English, never
// translated by the model, since it carries the contact's own words.
func (a *Agent) tellOwner(ctx context.Context, shop *store.Shop, ls ...line) {
	if a.Sender == nil || !a.Sender.Connected() {
		return
	}
	owner, err := a.Store.Owner(ctx, shop.ID)
	if err != nil || owner == nil || strings.HasPrefix(owner.Phone, "web-") {
		if err != nil {
			a.Log.Warn("owner for a contact's message", "shop", shop.ID, "err", err)
		}
		return
	}
	lang := "hi"
	if shop.Lang == "en" {
		lang = "en"
	}
	var parts []string
	for _, l := range ls {
		text, _ := l.in(lang)
		parts = append(parts, text)
	}
	if err := a.Sender.SendText(ctx, owner.Phone, strings.Join(parts, "\n")); err != nil {
		a.Log.Warn("contact's message to the owner", "shop", shop.ID, "err", err)
	}
}

// contactAllow caps one contact's messages, so nobody can flood a shop's owner or run up speech
// to text. Like codeTriesLeft it tracks at most triedNumbers numbers.
func (a *Agent) contactAllow(phone string, now time.Time) bool {
	a.rmu.Lock()
	defer a.rmu.Unlock()
	if a.contactHits == nil {
		a.contactHits = map[string][]time.Time{}
	}
	n := prune(a.contactHits, phone, now)
	if n >= contactMsgs {
		return false
	}
	if n == 0 && len(a.contactHits) >= triedNumbers {
		for p := range a.contactHits {
			prune(a.contactHits, p, now)
		}
		if len(a.contactHits) >= triedNumbers {
			return false
		}
	}
	a.contactHits[phone] = append(a.contactHits[phone], now)
	return true
}

// ackDue reports whether the contact should be told where their message went: once a day per shop.
func (a *Agent) ackDue(phone string, shopID int64, now time.Time) bool {
	a.rmu.Lock()
	defer a.rmu.Unlock()
	if a.acked == nil {
		a.acked = map[ackKey]time.Time{}
	}
	k := ackKey{phone, shopID}
	if last, ok := a.acked[k]; ok && now.Sub(last) < contactAckEvery {
		return false
	}
	if _, ok := a.acked[k]; !ok && len(a.acked) >= triedNumbers {
		for key, at := range a.acked {
			if now.Sub(at) >= contactAckEvery {
				delete(a.acked, key)
			}
		}
		if len(a.acked) >= triedNumbers {
			return false
		}
	}
	a.acked[k] = now
	return true
}

func (a *Agent) openAsk(phone string, now time.Time) (contactAsk, bool) {
	a.rmu.Lock()
	defer a.rmu.Unlock()
	q, ok := a.asks[phone]
	return q, ok && now.Before(q.until)
}

func (a *Agent) ask(phone string, q contactAsk, now time.Time) {
	a.rmu.Lock()
	defer a.rmu.Unlock()
	if a.asks == nil {
		a.asks = map[string]contactAsk{}
	}
	if _, ok := a.asks[phone]; !ok && len(a.asks) >= triedNumbers {
		for p, old := range a.asks {
			if !now.Before(old.until) {
				delete(a.asks, p)
			}
		}
		if len(a.asks) >= triedNumbers {
			return
		}
	}
	a.asks[phone] = q
}

func (a *Agent) pickedShop(phone string, now time.Time) (int64, bool) {
	a.rmu.Lock()
	defer a.rmu.Unlock()
	p, ok := a.picks[phone]
	return p.shop, ok && now.Before(p.until)
}

func (a *Agent) pick(phone string, shopID int64, now time.Time) {
	a.rmu.Lock()
	defer a.rmu.Unlock()
	delete(a.asks, phone)
	if a.picks == nil {
		a.picks = map[string]contactPick{}
	}
	if _, ok := a.picks[phone]; !ok && len(a.picks) >= triedNumbers {
		for p, old := range a.picks {
			if !now.Before(old.until) {
				delete(a.picks, p)
			}
		}
		if len(a.picks) >= triedNumbers {
			return
		}
	}
	a.picks[phone] = contactPick{shop: shopID, until: now.Add(contactPickFor)}
}
