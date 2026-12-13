// Package push sends the shop owner's phone a notification through Firebase Cloud Messaging.
package push

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/store"
)

// Sender delivers one notification; FCM in the app, a fake in tests.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// Tokens is the part of the store push needs.
type Tokens interface {
	Shop(ctx context.Context, id int64) (*store.Shop, error)
	PushTokens(ctx context.Context, shopID int64, ownerOnly bool) ([]store.PushToken, error)
	DropPushToken(ctx context.Context, shopID, id int64) error
}

const (
	queueSize   = 1024
	workers     = 4
	sendTimeout = 10 * time.Second
	jobTimeout  = 30 * time.Second
	// entryGap keeps a helper writing ten entries in a row from buzzing the owner ten times.
	entryGap = time.Minute
)

type job struct {
	shopID int64
	kind   Kind
}

// Pusher queues notifications and sends them in the background, so a slow Firebase never holds up
// a reply. The queue is bounded: when it is full a notification is dropped, never waited for. A nil
// Pusher is push turned off, and every method does nothing.
type Pusher struct {
	sender Sender
	tokens Tokens
	log    *slog.Logger
	jobs   chan job
	now    func() time.Time

	mu        sync.Mutex
	lastEntry map[int64]time.Time
}

func New(sender Sender, tokens Tokens, log *slog.Logger) *Pusher {
	return &Pusher{sender: sender, tokens: tokens, log: log, jobs: make(chan job, queueSize), now: time.Now, lastEntry: map[int64]time.Time{}}
}

// Run sends queued notifications until ctx ends.
func (p *Pusher) Run(ctx context.Context) {
	if p == nil {
		return
	}
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for {
				select {
				case <-ctx.Done():
					return
				case j := <-p.jobs:
					p.deliver(ctx, j)
				}
			}
		})
	}
	wg.Wait()
}

// Notify queues kind for the shop owner's phones and reports whether it was queued.
func (p *Pusher) Notify(shopID int64, kind Kind) bool {
	if p == nil {
		return false
	}
	if kind == HelperEntry {
		p.mu.Lock()
		now := p.now()
		if last, ok := p.lastEntry[shopID]; ok && now.Sub(last) < entryGap {
			p.mu.Unlock()
			return false
		}
		p.lastEntry[shopID] = now
		p.mu.Unlock()
	}
	select {
	case p.jobs <- job{shopID, kind}:
		return true
	default:
		p.log.Warn("push queue full, notification dropped", "shop", shopID)
		return false
	}
}

// NotifyWait queues kind like Notify, but when the queue is full it waits for room until ctx ends
// instead of dropping it: the summary comes once a day, so it must not be lost to a burst.
func (p *Pusher) NotifyWait(ctx context.Context, shopID int64, kind Kind) bool {
	if p == nil {
		return false
	}
	select {
	case p.jobs <- job{shopID, kind}:
		return true
	case <-ctx.Done():
		p.log.Warn("push queue full, summary dropped", "shop", shopID)
		return false
	}
}

// Reaches reports whether the shop's owner is signed in on a phone that can get notifications.
func (p *Pusher) Reaches(ctx context.Context, shopID int64) bool {
	if p == nil {
		return false
	}
	list, err := p.tokens.PushTokens(ctx, shopID, true)
	if err != nil {
		p.log.Warn("push tokens", "shop", shopID, "err", err)
		return false
	}
	return len(list) > 0
}

func (p *Pusher) deliver(ctx context.Context, j job) {
	ctx, cancel := context.WithTimeout(ctx, jobTimeout)
	defer cancel()
	shop, err := p.tokens.Shop(ctx, j.shopID)
	if err != nil || shop == nil {
		p.log.Warn("push shop", "shop", j.shopID, "err", err)
		return
	}
	list, err := p.tokens.PushTokens(ctx, j.shopID, true)
	if err != nil {
		p.log.Warn("push tokens", "shop", j.shopID, "err", err)
		return
	}
	for _, t := range list {
		sctx, scancel := context.WithTimeout(ctx, sendTimeout)
		err := p.sender.Send(sctx, message(j.kind, j.shopID, shop.Lang, t.Token))
		scancel()
		switch {
		case errors.Is(err, ErrGone):
			if err := p.tokens.DropPushToken(ctx, j.shopID, t.ID); err != nil {
				p.log.Warn("drop push token", "shop", j.shopID, "err", err)
			}
		case err != nil:
			p.log.Warn("push send", "shop", j.shopID, "err", err)
		}
	}
}
