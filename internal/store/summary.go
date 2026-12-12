package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// SummaryDue lists the set-up shops that have not had day's summary and existed before it was due.
// day is the IST date, as 2006-01-02.
func (s *Store) SummaryDue(ctx context.Context, day string, due time.Time) ([]Shop, error) {
	return query(ctx, s.system(), `SELECT `+shopCols+` FROM shops
WHERE onboarded AND created_at < $2 AND (summary_on IS NULL OR summary_on < $1::date) ORDER BY id`, []any{day, due}, func(r pgx.CollectableRow) (Shop, error) {
		sh, err := s.scanShop(r)
		if err != nil {
			return Shop{}, err
		}
		return *sh, nil
	})
}

// ClaimSummary marks day's summary as sent for the shop, and reports false when it already was, so
// a restart or a second instance never sends it twice.
func (s *Store) ClaimSummary(ctx context.Context, shopID int64, day string) (bool, error) {
	tag, err := s.shop(shopID).exec(ctx, `UPDATE shops SET summary_on = $2::date
WHERE id = $1 AND (summary_on IS NULL OR summary_on < $2::date)`, shopID, day)
	return tag.RowsAffected() == 1, err
}

// ReleaseSummary undoes a claim whose summary could not be made, so the next try sends it.
func (s *Store) ReleaseSummary(ctx context.Context, shopID int64, day string) error {
	_, err := s.shop(shopID).exec(ctx, `UPDATE shops SET summary_on = NULL WHERE id = $1 AND summary_on = $2::date`, shopID, day)
	return err
}
