package agent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/billing"
	"github.com/dhananjay6561/kaya-dukaan/internal/store"
)

// ErrSuspended is returned for work Kaya does on her own, like the daily summary, for a suspended shop.
var ErrSuspended = errors.New("shop is suspended")

// offLineEvery is how often a suspended shop's messages get the off line; in between Kaya is silent.
const offLineEvery = 5 * time.Minute

// SuspendedReply answers a suspended shop with no speech to text or model, and reports whether the
// shop was suspended. An owner message (in.Text, "🎙️" for a voice note, never the audio) is kept
// and rate limited, and gets the off line at most once every offLineEvery; otherwise the reply is
// nil. With no owner text, as for the summary button, the off line is always given.
func (a *Agent) SuspendedReply(ctx context.Context, shop *store.Shop, in Input) (*Reply, bool, error) {
	if shop.Billing.Status != billing.Suspended {
		return nil, false, nil
	}
	ctx, unlock, err := a.lockShop(ctx, shop.ID)
	if err != nil {
		return nil, true, err
	}
	defer unlock()
	m, err := a.member(ctx, shop.ID, in.Member)
	if err != nil {
		return nil, true, err
	}
	in.Member = m
	lang := inputLang(in.Lang, shop.Lang)
	if in.Text != "" {
		now := time.Now()
		if !a.allow(shop.ID, now) {
			return nil, true, nil
		}
		if _, err := a.Store.AddMessage(ctx, shop.ID, store.Message{Role: "owner", Text: kept(in.Text), Lang: lang, Source: in.Source, MemberID: memberID(in.Member)}); err != nil {
			return nil, true, err
		}
		if !a.offLineDue(shop.ID, in.Member, now) {
			a.changed(shop.ID)
			return nil, true, nil
		}
	}
	r := suspendedLine(lang)
	a.finish(ctx, r)
	meta, _ := json.Marshal(map[string]any{"card": r.Card})
	if _, err := a.Store.AddMessage(ctx, shop.ID, store.Message{Role: "kaya", Text: r.Text, Lang: r.Lang, Source: in.Source, Meta: meta, MemberID: memberID(in.Member)}); err != nil {
		return nil, true, err
	}
	a.changed(shop.ID)
	return r, true, nil
}

// offLineDue is per member, so a helper's messages never use up the off line the owner should see.
func (a *Agent) offLineDue(shopID int64, m *store.Member, now time.Time) bool {
	key := [2]int64{shopID}
	if m.IsHelper() {
		key[1] = m.ID
	}
	a.rmu.Lock()
	defer a.rmu.Unlock()
	if a.offAt == nil {
		a.offAt = map[[2]int64]time.Time{}
	}
	if last, ok := a.offAt[key]; ok && now.Sub(last) < offLineEvery {
		return false
	}
	a.offAt[key] = now
	return true
}

// OffLine is what a suspended shop is told, in its language.
func OffLine(lang string) string { return suspendedLine(lang).Text }

// suspendedLine is only ever Hindi or English, so it never costs a translation, and has nothing
// to speak, so it never costs a voice.
func suspendedLine(lang string) *Reply {
	if lang != "en" {
		lang = "hi"
	}
	r := say(lSuspended, lang).with("suspended", nil)
	r.Speak = ""
	return r
}

// VoiceRefused is the reply to a voice note Kaya will not hear: too long, or past the shop's voice
// notes for the day. Like the off line it is only Hindi or English.
func VoiceRefused(lang string, usedUp bool) string {
	l := lVoiceTooLong
	if usedUp {
		l = lVoiceUsedUp
	}
	if lang != "en" {
		lang = "hi"
	}
	text, _ := l.in(lang)
	return text
}

// warnDue adds the plan-ended line to the reply of an onboarded due shop, at most once a day, and
// never to a slow-down reply. The reply may
// already have written to the khata, so a failure is only logged.
func (a *Agent) warnDue(ctx context.Context, shop *store.Shop, r *Reply) {
	b := shop.Billing
	if b.Status != billing.Due || !shop.Onboarded || (r.Card != nil && r.Card.Type == "limited") {
		return
	}
	first, err := a.Store.WarnDue(ctx, shop.ID)
	if err != nil {
		a.Log.Warn("due warning", "shop", shop.ID, "err", err)
		return
	}
	if !first {
		return
	}
	text, speak := lPlanDue.fl(timeLeft(b.Left, b.DaysLeft)).in(r.Lang)
	r.Text = strings.TrimSpace(r.Text + "\n" + text)
	r.Speak = strings.TrimSpace(r.Speak + " " + speak)
}

func (a *Agent) suspendedShops(ctx context.Context) ([]int64, error) {
	shops, err := a.Store.Shops(ctx)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for _, sh := range shops {
		if sh.Billing.Status == billing.Suspended {
			ids = append(ids, sh.ID)
		}
	}
	return ids, nil
}
