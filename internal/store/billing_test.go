package store

import (
	"context"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/billing"
	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
)

// The exact boundaries can't be hit on the live clock, so MarkPaid's own rules are run at a fixed
// moment and compared with what Derive says at that moment.
func TestMarkPaidAgreesWithDeriveOnEveryBoundary(t *testing.T) {
	ctx := context.Background()
	st := New(dbtest.New(t))
	grace := billing.DefaultGrace
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for _, plan := range []string{billing.PlanTrial, billing.PlanPaid} {
		for _, paidUntil := range []time.Time{
			now.Add(time.Hour), now, now.Add(-time.Microsecond), now.Add(-grace + time.Microsecond), now.Add(-grace), now.Add(-grace - time.Microsecond),
		} {
			var fromPaidUntil, suspended bool
			if err := st.system().row(ctx, `SELECT `+fromPaidUntilSQL("$3::timestamptz", "$2")+`, `+suspendedSQL("$3::timestamptz", "$2")+`
FROM (SELECT $1::timestamptz AS paid_until, $4::text AS plan) s`, paidUntil, grace.Seconds(), now, plan).Scan(&fromPaidUntil, &suspended); err != nil {
				t.Fatal(err)
			}
			st := billing.Derive(now, &paidUntil, plan, false, false, grace)
			wantFrom := st.Status == billing.Due || st.Status == billing.Active
			if fromPaidUntil != wantFrom || suspended != (st.Status == billing.Suspended) {
				t.Errorf("%s, paid_until now%+v: Derive says %s, MarkPaid counts from paid_until %v and expires reminders %v",
					plan, paidUntil.Sub(now), st.Status, fromPaidUntil, suspended)
			}
		}
	}
}
