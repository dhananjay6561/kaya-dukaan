package main

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/agent"
	"github.com/dhananjay6561/kaya-dukaan/internal/push"
	"github.com/dhananjay6561/kaya-dukaan/internal/store"
	"github.com/dhananjay6561/kaya-dukaan/internal/voice"
	"github.com/dhananjay6561/kaya-dukaan/internal/wa"
	"github.com/dhananjay6561/kaya-dukaan/internal/web"
)

// summaryWorkers make summaries at once; only summaryVoices of them speak at once, since ElevenLabs
// limits requests in flight per key (5 on Creator) and live replies need room too.
const (
	summaryWorkers = 16
	summaryVoices  = 3
)

var ist = time.FixedZone("IST", 19800)

// summaries speaks each shop's day at SUMMARY_TIME (IST): on the dashboard, on WhatsApp to the
// owner's phone, one message for all the shops a number owns, and as a notification on the
// owner's app for each shop. Helpers never get it.
type summaries struct {
	srv    *web.Server
	ag     *agent.Agent
	st     *store.Store
	log    *slog.Logger
	at     string
	pusher *push.Pusher
	// speak makes the WhatsApp voice note; nil audio sends the text alone.
	speak func(ctx context.Context, text string) ([]byte, uint32)
}

func dailySummaries(ctx context.Context, srv *web.Server, ag *agent.Agent, st *store.Store, pusher *push.Pusher, log *slog.Logger, at string) {
	s := &summaries{srv: srv, ag: ag, st: st, log: log, at: at, pusher: pusher, speak: func(ctx context.Context, text string) ([]byte, uint32) {
		return voiceNote(ctx, srv.TTS, text)
	}}
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		s.run(ctx, time.Now())
	}
}

// run sends the day's summary to every shop still waiting for it once the time has passed, so a
// minute missed to an outage or a restart is caught up later the same day. The day sent is kept in
// the database, so it never goes twice.
func (s *summaries) run(ctx context.Context, now time.Time) {
	now = now.In(ist)
	hm, err := time.Parse("15:04", s.at)
	if err != nil {
		hm = time.Date(0, 1, 1, 21, 0, 0, 0, time.UTC)
	}
	due := time.Date(now.Year(), now.Month(), now.Day(), hm.Hour(), hm.Minute(), 0, 0, ist)
	if now.Before(due) {
		return
	}
	day := now.Format("2006-01-02")
	shops, err := s.st.SummaryDue(ctx, day, due)
	if err != nil {
		s.log.Warn("daily summary: listing shops failed, trying again", "err", err)
		return
	}
	voices := make(chan struct{}, summaryVoices)
	groups := byOwner(shops)
	jobs := make(chan []store.Shop)
	var wg sync.WaitGroup
	for range min(summaryWorkers, len(groups)) {
		wg.Go(func() {
			for group := range jobs {
				s.sendSummary(ctx, group, day, voices)
			}
		})
	}
	for _, group := range groups {
		if ctx.Err() != nil {
			break
		}
		jobs <- group
	}
	close(jobs)
	wg.Wait()
}

// byOwner groups shops by the owner's number, in the order they come, so an owner with several
// shops gets one message. A shop with no WhatsApp number is a group of its own.
func byOwner(shops []store.Shop) [][]store.Shop {
	var groups [][]store.Shop
	at := map[string]int{}
	for _, shop := range shops {
		if shop.Phone == "" || strings.HasPrefix(shop.Phone, "web-") {
			groups = append(groups, []store.Shop{shop})
			continue
		}
		if i, ok := at[shop.Phone]; ok {
			groups[i] = append(groups[i], shop)
			continue
		}
		at[shop.Phone] = len(groups)
		groups = append(groups, []store.Shop{shop})
	}
	return groups
}

// summaryPart is one shop's summary within an owner's message.
type summaryPart struct {
	shop  store.Shop
	reply *agent.Reply
}

// sendSummary makes the summary of each shop in group, which share an owner's number, and sends
// them as one message: with a part for each, under its name, when there is more than one.
func (s *summaries) sendSummary(ctx context.Context, group []store.Shop, day string, voices chan struct{}) {
	var parts []summaryPart
	for _, shop := range group {
		if r := s.summary(ctx, shop, day); r != nil {
			parts = append(parts, summaryPart{shop, r})
		}
	}
	if len(parts) == 0 {
		return
	}
	// Each shop's app is told after WhatsApp, so a full push queue never holds up WhatsApp.
	for _, p := range parts {
		defer summaryByPush(ctx, s.pusher, p.shop.ID, p.reply)
	}
	phone := parts[0].shop.Phone
	if s.srv.WA == nil || phone == "" || strings.HasPrefix(phone, "web-") {
		return
	}
	if !s.srv.WA.Connected() {
		s.log.Warn("daily summary kept on the dashboard only: whatsapp is not connected", "shop", parts[0].shop.ID)
		return
	}
	text, speak := joinSummaries(parts)
	out := &wa.Outgoing{Text: text}
	voices <- struct{}{}
	out.Voice, out.Seconds = s.speak(ctx, speak)
	<-voices
	err := s.srv.WA.SendVoice(ctx, phone, out)
	if err != nil && len(out.Voice) > 0 {
		err = s.srv.WA.SendVoice(ctx, phone, &wa.Outgoing{Text: out.Text})
	}
	if err != nil {
		s.log.Warn("daily summary send", "shop", parts[0].shop.ID, "err", err)
	}
}

// summary makes one shop's summary for day, once: nil when another run has it, the shop is
// suspended, or it failed (and is released to be tried again).
func (s *summaries) summary(ctx context.Context, shop store.Shop, day string) *agent.Reply {
	claimed, err := s.st.ClaimSummary(ctx, shop.ID, day)
	if err != nil {
		s.log.Warn("daily summary", "shop", shop.ID, "err", err)
		return nil
	}
	if !claimed {
		return nil
	}
	reply, err := s.ag.DailySummary(ctx, shop.ID, "scheduled")
	if errors.Is(err, agent.ErrSuspended) {
		return nil
	}
	if err != nil {
		s.log.Warn("daily summary", "shop", shop.ID, "err", err)
		if err := s.st.ReleaseSummary(context.WithoutCancel(ctx), shop.ID, day); err != nil {
			s.log.Warn("daily summary release", "shop", shop.ID, "err", err)
		}
		return nil
	}
	return reply
}

// joinSummaries is the text and the spoken words of an owner's message: one shop's summary as it
// is, or each shop's under its name.
func joinSummaries(parts []summaryPart) (text, speak string) {
	if len(parts) == 1 {
		return parts[0].reply.Text, parts[0].reply.Speak
	}
	for i, p := range parts {
		if i > 0 {
			text, speak = text+"\n\n", speak+" "
		}
		text += agent.Label(&p.shop, p.reply.Lang) + "\n" + p.reply.Text
		speak += p.shop.Name + ". " + p.reply.Speak
	}
	return text, speak
}

// voiceNote speaks text as a WhatsApp voice note, or returns nothing when voice is off or fails.
func voiceNote(ctx context.Context, tts *voice.TTS, text string) ([]byte, uint32) {
	if tts == nil || !voice.FFmpegAvailable() {
		return nil, 0
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	mp3, err := tts.Speak(ctx, text)
	if err != nil {
		return nil, 0
	}
	ogg, secs, err := voice.ToVoiceNote(ctx, mp3)
	if err != nil {
		return nil, 0
	}
	return ogg, secs
}
