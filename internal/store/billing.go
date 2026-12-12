package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

var ErrDemoShop = errors.New("the demo shop is never billed")

// updateShop runs a billing update on a shop other than the demo shop.
func (s *Store) updateShop(ctx context.Context, shopID int64, sql string, args ...any) error {
	return s.inShop(ctx, shopID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, sql+` AND NOT is_demo`, append([]any{shopID}, args...)...)
		if err != nil || tag.RowsAffected() > 0 {
			return err
		}
		var demo bool
		err = tx.QueryRow(ctx, `SELECT is_demo FROM shops WHERE id = $1`, shopID).Scan(&demo)
		switch {
		case err == nil && demo:
			return ErrDemoShop
		case err == nil || errors.Is(err, pgx.ErrNoRows):
			return ErrNotFound
		}
		return err
	})
}

// MarkPaid extends the shop's paid time by d. A trial is free access, so paying during one starts
// from now. A paid shop paying early and a due shop in its grace count on from paid_until, so the
// grace days are not free; once suspended (or with no paid_until) it counts from now.
// Reminders held by the suspension are expired, so no old balance goes out weeks later.
func (s *Store) MarkPaid(ctx context.Context, shopID int64, d time.Duration) error {
	if d <= 0 {
		return fmt.Errorf("paid period must be positive, got %s", d)
	}
	grace := s.Periods.Grace.Seconds()
	return s.inShop(ctx, shopID, func(tx pgx.Tx) error {
		var demo bool
		if err := tx.QueryRow(ctx, `SELECT is_demo FROM shops WHERE id = $1`, shopID).Scan(&demo); err != nil {
			return found(err)
		}
		if demo {
			return ErrDemoShop
		}
		if _, err := tx.Exec(ctx, `
UPDATE reminders SET status = 'expired' WHERE shop_id = $1 AND status = 'approved'
  AND EXISTS (SELECT 1 FROM shops WHERE id = $1 AND paid_until + make_interval(secs => $2) <= now())`, shopID, grace); err != nil {
			return err
		}
		return changed(tx.Exec(ctx, `
UPDATE shops SET plan = 'paid', paid_until = make_interval(secs => $2) +
  CASE WHEN paid_until + make_interval(secs => $3) > now() AND (plan = 'paid' OR paid_until <= now()) THEN paid_until ELSE now() END
WHERE id = $1`, shopID, d.Seconds(), grace))
	})
}

// SetAdminPaused is the super admin's switch. No owner message can change it. Lifting it expires the
// reminders the pause held, so no old balance goes out late.
func (s *Store) SetAdminPaused(ctx context.Context, shopID int64, paused bool) error {
	return s.updateShop(ctx, shopID, `
WITH held AS (
  UPDATE reminders SET status = 'expired' WHERE shop_id = $1 AND status = 'approved' AND NOT $2
    AND EXISTS (SELECT 1 FROM shops WHERE id = $1 AND admin_paused AND NOT is_demo))
UPDATE shops SET admin_paused = $2 WHERE id = $1`, paused)
}

// MakeOverdue ends the paid time now, so the shop is due at once and suspended after the grace.
func (s *Store) MakeOverdue(ctx context.Context, shopID int64) error {
	return s.updateShop(ctx, shopID, `UPDATE shops SET paid_until = now() WHERE id = $1`)
}

// MakeSuspended ends the paid time and the grace, so the shop is suspended at once.
func (s *Store) MakeSuspended(ctx context.Context, shopID int64) error {
	return s.updateShop(ctx, shopID, `UPDATE shops SET paid_until = now() - make_interval(secs => $2) WHERE id = $1`,
		(s.Periods.Grace + time.Second).Seconds())
}

// WarnDue records a plan-ended warning and reports whether one was due: once per due period
// (paid_until moved past the last warning) and then once per calendar day in IST.
func (s *Store) WarnDue(ctx context.Context, shopID int64) (bool, error) {
	tag, err := s.shop(shopID).exec(ctx, `
UPDATE shops SET due_warned_at = now()
WHERE id = $1 AND (due_warned_at IS NULL OR due_warned_at < paid_until
  OR (due_warned_at AT TIME ZONE 'Asia/Kolkata')::date < (now() AT TIME ZONE 'Asia/Kolkata')::date)`, shopID)
	return tag.RowsAffected() == 1, err
}
