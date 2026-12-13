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
	contactAskFor   = time.Hour
	contactPickFor  = 24 * time.Hour
	contactAckEvery = 24 * time.Hour
	contactMsgs     = 20 // a contact's messages handled per codeTriesIn; the rest are dropped
	heldMax         = 5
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
	// Voice is a voice note that came without its audio, as one too big to download.
	Voice bool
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

// heldMsg is a message kept while the contact picks a shop. A voice note is held without its audio.
type heldMsg struct {
	Text  string `json:"text"`
	Voice bool   `json:"voice"`
}

type contactAsk struct {
	Shops []int64   `json:"shops"`
	Names []string  `json:"names"`
	Held  []heldMsg `json:"held"`
}

type contactPick struct {
	Shop int64 `json:"shop"`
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
	if !a.contactAllow(in.Phone, time.Now()) {
		return "", true, nil
	}
	msg := contactMsg{text: strings.TrimSpace(in.Text), voice: len(in.Audio) > 0 || in.Voice, audio: in.Audio, mime: in.AudioMime}
	ref, msgs, picked, reply, err := a.routeContact(ctx, in.Phone, msg, refs)
	if err != nil || ref == nil {
		return reply, true, err
	}
	customer := slices.ContainsFunc(refs, func(r store.ContactRef) bool { return r.ShopID == ref.ShopID && r.Kind == store.KindCustomer })
	reply, err = a.contactSaid(ctx, *ref, in, msgs, picked, customer)
	return reply, true, err
}

// ReminderReply answers a STOP or START from a member of shop own that is meant for another shop
// that reminded their number in the last store.FreshWindow: it is their opt-out as that shop's
// customer, never a pause of their own shop. handled is false otherwise.
func (a *Agent) ReminderReply(ctx context.Context, phone, text string, own int64) (string, bool, error) {
	if nlu.ReminderWord(text) == "" {
		return "", false, nil
	}
	refs, err := a.Store.ContactsByPhone(ctx, phone)
	if err != nil || !slices.ContainsFunc(refs, func(r store.ContactRef) bool {
		return r.ShopID != own && r.Kind == store.KindCustomer && r.Fresh
	}) {
		return "", false, err
	}
	return a.Contact(ctx, ContactInput{Phone: phone, Text: text})
}

// routeContact picks the shop a contact's message is for, among the shops that wrote to the number
// within store.ContactWindow: the one the contact names in answer to an open which-shop question,
// else the only shop, else the only one that wrote within store.FreshWindow, else the one the
// contact picked in the last day. Messages held for an open question go to that shop first.
// Otherwise it asks the contact and holds their messages until they answer.
func (a *Agent) routeContact(ctx context.Context, phone string, msg contactMsg, refs []store.ContactRef) (*store.ContactRef, []contactMsg, bool, string, error) {
	var shops, fresh []int64
	first := map[int64]store.ContactRef{}
	for _, r := range refs {
		if _, ok := first[r.ShopID]; !ok {
			first[r.ShopID] = r
			shops = append(shops, r.ShopID)
		}
		if r.Fresh && !slices.Contains(fresh, r.ShopID) {
			fresh = append(fresh, r.ShopID)
		}
	}
	var ask contactAsk
	open, err := a.Store.ContactState(ctx, phone, "ask", &ask)
	if err != nil {
		return nil, nil, false, "", err
	}
	deliver := func(id int64, pick bool, withMsg bool) (*store.ContactRef, []contactMsg, bool, string, error) {
		var held contactAsk
		took := false
		if open && slices.Contains(ask.Shops, id) {
			putKey := ""
			if pick {
				putKey = "pick"
			}
			if took, err = a.Store.TakeContactState(ctx, phone, "ask", &held, putKey, contactPick{Shop: id}, contactPickFor); err != nil {
				return nil, nil, false, "", err
			}
		}
		var msgs []contactMsg
		for _, h := range held.Held {
			msgs = append(msgs, contactMsg{text: h.Text, voice: h.Voice})
		}
		if withMsg {
			msgs = append(msgs, msg)
		}
		r := first[id]
		return &r, msgs, pick && took && len(held.Held) > 0, "", nil
	}
	if open && !msg.voice {
		if i, more := pickShop(msg.text, ask.Names); i >= 0 && i < len(ask.Shops) {
			if _, known := first[ask.Shops[i]]; known {
				return deliver(ask.Shops[i], true, more)
			}
		}
	}
	switch {
	case len(shops) == 1:
		return deliver(shops[0], false, true)
	case len(fresh) == 1:
		return deliver(fresh[0], false, true)
	}
	var p contactPick
	if ok, err := a.Store.ContactState(ctx, phone, "pick", &p); err != nil {
		return nil, nil, false, "", err
	} else if _, known := first[p.Shop]; ok && known {
		return deliver(p.Shop, false, true)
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
	held := ask.Held
	if !open || !slices.ContainsFunc(ask.Shops, func(id int64) bool { return slices.Contains(shops, id) }) {
		held = nil
	}
	if len(held) < heldMax {
		held = append(slices.Clip(held), heldMsg{Text: msg.text, Voice: msg.voice})
	}
	if err := a.Store.SetContactState(ctx, phone, "ask", contactAsk{Shops: shops, Names: names, Held: held}, contactAskFor); err != nil {
		return nil, nil, false, "", err
	}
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

// contactSaid passes the messages on to the shop, each with any STOP or START it carries, and
// tells the owner which fixed reply went back. A suspended shop gets nothing but a customer's STOP
// or START; the contact is told once a day that the shop is not on Kaya.
func (a *Agent) contactSaid(ctx context.Context, ref store.ContactRef, in ContactInput, msgs []contactMsg, picked, customer bool) (string, error) {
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
	texts, wants, cut := make([]string, len(msgs)), make([]string, len(msgs)), make([]bool, len(msgs))
	for i, m := range msgs {
		text := m.text
		if m.voice && len(m.audio) > 0 && !suspended && in.Hear != nil {
			if text, err = in.Hear(ctx, shop); err != nil {
				a.Log.Warn("contact voice note", "shop", shop.ID, "err", err)
				text = ""
			}
		}
		var fits bool
		texts[i], fits = nlu.CleanInput(text)
		cut[i] = !fits
		if customer {
			wants[i] = a.contactWants(ctx, texts[i], !suspended)
		}
	}
	ctx, unlock, err := a.lockShop(ctx, shop.ID)
	if err != nil {
		return "", err
	}
	defer unlock()
	reply := ""
	var forwards [][]line
	for i, m := range msgs {
		if texts[i] == "" && !m.voice {
			continue
		}
		said := shown(texts[i], m.voice)
		if cut[i] {
			said += " …"
		}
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
		switch {
		case wants[i] == nlu.WantWrong:
			notes = append(notes, lContactWrong.fl(same(c.Name)))
		case wants[i] == "" && customer:
			if err := a.Store.MarkReplied(ctx, shop.ID, in.Phone); err != nil {
				return "", err
			}
		}
		var audioID *int64
		if m.voice && len(m.audio) > 0 {
			mime := m.mime
			if mime == "" {
				mime = "audio/ogg"
			}
			if id, err := a.Store.SaveAudio(ctx, shop.ID, mime, m.audio); err == nil {
				audioID = &id
			} else if !errors.Is(err, store.ErrAudioQuota) && !errors.Is(err, store.ErrNotAudio) {
				a.Log.Warn("contact voice note not kept", "shop", shop.ID, "err", err)
			}
		}
		if err := a.keepContact(ctx, shop, c, said, audioID, state); err != nil {
			return "", err
		}
		if cut[i] {
			notes = append([]line{lContactCut.f(nlu.MaxInputRunes)}, notes...)
		}
		forwards = append(forwards, append([]line{lContactSaid.fl(same(c.Name), contactKind(c.Kind), same(quoted(said)), same(showPhone(in.Phone)))}, notes...))
		a.changed(shop.ID)
	}
	if len(forwards) == 0 && !suspended && reply == "" {
		return "", nil
	}
	if reply, err = a.contactReply(ctx, in.Phone, shop, reply, picked, suspended); err != nil {
		return "", err
	}
	if n := len(forwards); n > 0 && reply != "" {
		forwards[n-1] = append(forwards[n-1], lContactReplied.fl(same(quoted(reply))))
	}
	for _, f := range forwards {
		a.tellOwner(ctx, shop, f...)
	}
	return reply, nil
}

// contactReply is the one fixed line that goes back to the contact, "" for none: the STOP or
// START confirmation, "sent to the shop you picked", or once a day per shop where their message
// went, or that the shop is not on Kaya.
func (a *Agent) contactReply(ctx context.Context, phone string, shop *store.Shop, optReply string, picked, suspended bool) (string, error) {
	if picked && !suspended {
		if _, err := a.Store.ClaimContactState(ctx, phone, fmt.Sprintf("ack:%d", shop.ID), contactAckEvery); err != nil {
			return "", err
		}
		return strings.TrimSpace(fmt.Sprintf(cPicked, shop.Name) + "\n" + optReply), nil
	}
	if optReply != "" {
		return optReply, nil
	}
	due, err := a.Store.ClaimContactState(ctx, phone, fmt.Sprintf("ack:%d", shop.ID), contactAckEvery)
	switch {
	case err != nil || !due:
		return "", err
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
