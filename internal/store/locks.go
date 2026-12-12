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
	lockRenew = 10 * time.Second
	lockWait  = 250 * time.Millisecond
)

// LockShop waits until holder has the shop's lock, then keeps it until unlock is called. A holder
// takes back a lease it still has, as one left by a release that failed.
func (s *Store) LockShop(ctx context.Context, shopID int64, holder string) (unlock func(), err error) {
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
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
		wait = min(wait*2, lockWait)
	}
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
				_, _ = s.shop(shopID).exec(bg, `UPDATE shop_locks SET until = now() + make_interval(secs => $3) WHERE shop_id = $1 AND holder = $2`,
					shopID, holder, LockLease.Seconds())
			}
		}
	}()
	return func() {
		close(stop)
		<-done
		ctx, cancel := context.WithTimeout(bg, 5*time.Second)
		defer cancel()
		_, _ = s.shop(shopID).exec(ctx, `DELETE FROM shop_locks WHERE shop_id = $1 AND holder = $2`, shopID, holder)
	}, nil
}
