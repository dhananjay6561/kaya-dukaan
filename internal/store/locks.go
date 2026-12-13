package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// A shop lock is a lease in shop_locks, so it holds across every instance on the database without
// keeping a connection busy while a turn waits on the model. It lapses after LockLease unless the
// holder renews it, so an instance that dies never blocks a shop for longer than that.
const (
	LockLease = 30 * time.Second
	lockWait  = 250 * time.Millisecond
)

// lockRenew is how often a held lease is renewed; a variable so tests need not wait.
var lockRenew = 10 * time.Second

// ErrLockLost means a held lease could not be renewed, so another instance may answer the shop.
var ErrLockLost = errors.New("the shop's lock was lost")

// LockShop waits until holder has the shop's lock, then keeps it until unlock is called. A holder
// takes back a lease it still has, as one left by a release that failed. The returned context
// ends with ErrLockLost when a renewal fails or finds the lease taken, so the turn stops writing.
func (s *Store) LockShop(ctx context.Context, shopID int64, holder string) (held context.Context, unlock func(), err error) {
	wait := 5 * time.Millisecond
	for {
		var ok bool
		err := s.shop(shopID).row(ctx, `
INSERT INTO shop_locks (shop_id, holder, until) VALUES ($1, $2, now() + make_interval(secs => $3))
ON CONFLICT (shop_id) DO UPDATE SET holder = EXCLUDED.holder, until = EXCLUDED.until
WHERE shop_locks.until < now() OR shop_locks.holder = EXCLUDED.holder
RETURNING true`, shopID, holder, LockLease.Seconds()).Scan(&ok)
		if err == nil {
			break
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, err
		}
		select {
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		case <-time.After(wait):
		}
		wait = min(wait*2, lockWait)
	}
	held, lose := context.WithCancelCause(ctx)
	bg := context.WithoutCancel(ctx)
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(lockRenew)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
			}
			rctx, cancel := context.WithTimeout(bg, lockRenew/2)
			tag, err := s.shop(shopID).exec(rctx, `UPDATE shop_locks SET until = now() + make_interval(secs => $3) WHERE shop_id = $1 AND holder = $2`,
				shopID, holder, LockLease.Seconds())
			cancel()
			if err != nil || tag.RowsAffected() == 0 {
				lose(errors.Join(ErrLockLost, err))
				return
			}
		}
	}()
	return held, func() {
		close(stop)
		<-done
		lose(nil)
		ctx, cancel := context.WithTimeout(bg, 5*time.Second)
		defer cancel()
		_, _ = s.shop(shopID).exec(ctx, `DELETE FROM shop_locks WHERE shop_id = $1 AND holder = $2`, shopID, holder)
	}, nil
}

// DropLocks deletes every lease holder has, as an instance does when it stops, so its shops are
// not kept waiting for the leases to lapse.
func (s *Store) DropLocks(ctx context.Context, holder string) error {
	_, err := s.system().exec(ctx, `DELETE FROM shop_locks WHERE holder = $1`, holder)
	return err
}
