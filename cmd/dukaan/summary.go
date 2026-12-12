package main

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/agent"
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

// summaries speaks each shop's day at SUMMARY_TIME (IST): on the dashboard, and on WhatsApp to the
// owner's phone. Helpers never get it.
type summaries struct {
	srv *web.Server
	ag  *agent.Agent
	st  *store.Store
	log *slog.Logger
	at  string
	// speak makes the WhatsApp voice note; nil audio sends the text alone.
	speak func(ctx context.Context, text string) ([]byte, uint32)
}

func dailySummaries(ctx context.Context, srv *web.Server, ag *agent.Agent, st *store.Store, log *slog.Logger, at string) {
	s := &summaries{srv: srv, ag: ag, st: st, log: log, at: at, speak: func(ctx context.Context, text string) ([]byte, uint32) {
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
	jobs := make(chan store.Shop)
	var wg sync.WaitGroup
	for range min(summaryWorkers, len(shops)) {
		wg.Go(func() {
			for shop := range jobs {
				s.sendSummary(ctx, shop, day, voices)
			}
		})
	}
	for _, shop := range shops {
		if ctx.Err() != nil {
			break
		}
		jobs <- shop
	}
	close(jobs)
	wg.Wait()
}

func (s *summaries) sendSummary(ctx context.Context, shop store.Shop, day string, voices chan struct{}) {
	claimed, err := s.st.ClaimSummary(ctx, shop.ID, day)
	if err != nil {
		s.log.Warn("daily summary", "shop", shop.ID, "err", err)
		return
	}
	if !claimed {
		return
	}
	reply, err := s.ag.DailySummary(ctx, shop.ID, "scheduled")
	if errors.Is(err, agent.ErrSuspended) {
		return
	}
	if err != nil {
		s.log.Warn("daily summary", "shop", shop.ID, "err", err)
		if err := s.st.ReleaseSummary(context.WithoutCancel(ctx), shop.ID, day); err != nil {
			s.log.Warn("daily summary release", "shop", shop.ID, "err", err)
		}
		return
	}
	if s.srv.WA == nil || shop.Phone == "" || strings.HasPrefix(shop.Phone, "web-") {
		return
	}
	if !s.srv.WA.Connected() {
		s.log.Warn("daily summary kept on the dashboard only: whatsapp is not connected", "shop", shop.ID)
		return
	}
	out := &wa.Outgoing{Text: reply.Text}
	voices <- struct{}{}
	out.Voice, out.Seconds = s.speak(ctx, reply.Speak)
	<-voices
	err = s.srv.WA.SendVoice(ctx, shop.Phone, out)
	if err != nil && len(out.Voice) > 0 {
		err = s.srv.WA.SendVoice(ctx, shop.Phone, &wa.Outgoing{Text: out.Text})
	}
	if err != nil {
		s.log.Warn("daily summary send", "shop", shop.ID, "err", err)
	}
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
