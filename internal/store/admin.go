package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/dhananjay6561/kaya-dukaan/internal/billing"
)

// AdminShop is one row of the super admin's table of shops.
type AdminShop struct {
	ID          int64         `json:"id"`
	Name        string        `json:"name"`
	OwnerName   string        `json:"owner_name"`
	Phone       string        `json:"phone"`
	CreatedAt   time.Time     `json:"created_at"`
	LastActive  *time.Time    `json:"last_active"`
	EntriesWeek int           `json:"entries_week"`
	Onboarded   bool          `json:"onboarded"`
	Paused      bool          `json:"paused"`
	IsDemo      bool          `json:"is_demo"`
	Billing     billing.State `json:"billing"`
}

// AdminCounts sums up the shops other than the demo shop.
type AdminCounts struct {
	Shops       int `json:"shops"`
	Trial       int `json:"trial"`
	Active      int `json:"active"`
	Due         int `json:"due"`
	Suspended   int `json:"suspended"`
	InSetup     int `json:"in_setup"`
	ActiveToday int `json:"active_today"`
}

type AdminOverview struct {
	Shops  []AdminShop `json:"shops"`
	Counts AdminCounts `json:"counts"`
	Now    time.Time   `json:"now"`
}

const adminShopQuery = `
SELECT s.id, s.name, s.owner_name, COALESCE(s.phone, ''), s.created_at, s.onboarded, s.paused, s.is_demo,
       s.paid_until, s.plan, s.admin_paused, now(), m.at, e.n
FROM shops s
LEFT JOIN LATERAL (SELECT created_at AS at FROM messages WHERE shop_id = s.id AND role = 'owner' ORDER BY id DESC LIMIT 1) m ON true
CROSS JOIN LATERAL (SELECT count(*)::int AS n FROM entries
                    WHERE shop_id = s.id AND undone_at IS NULL AND created_at > now() - interval '7 days') e
%s
ORDER BY s.is_demo DESC, s.id`

type adminRow struct {
	AdminShop
	now time.Time
}

func (s *Store) scanAdminShop(r pgx.CollectableRow) (adminRow, error) {
	var a adminRow
	var paidUntil *time.Time
	var plan string
	var adminPaused bool
	err := r.Scan(&a.ID, &a.Name, &a.OwnerName, &a.Phone, &a.CreatedAt, &a.Onboarded, &a.Paused, &a.IsDemo,
		&paidUntil, &plan, &adminPaused, &a.now, &a.LastActive, &a.EntriesWeek)
	a.Billing = billing.Derive(a.now, paidUntil, plan, adminPaused, a.IsDemo, s.Periods.Grace)
	return a, err
}

// AdminShops lists every shop with its last owner message, entries in the last 7 days and billing,
// in one query across shops.
func (s *Store) AdminShops(ctx context.Context) (*AdminOverview, error) {
	rows, err := query(ctx, s.system(), fmtAdmin(""), nil, s.scanAdminShop)
	if err != nil {
		return nil, err
	}
	o := &AdminOverview{Shops: make([]AdminShop, 0, len(rows)), Now: time.Now()}
	if len(rows) > 0 {
		o.Now = rows[0].now
	}
	ist := time.FixedZone("IST", 19800)
	n := o.Now.In(ist)
	today := time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, ist)
	for _, r := range rows {
		o.Shops = append(o.Shops, r.AdminShop)
		if r.IsDemo {
			continue
		}
		c := &o.Counts
		c.Shops++
		switch r.Billing.Status {
		case billing.Trial:
			c.Trial++
		case billing.Active:
			c.Active++
		case billing.Due:
			c.Due++
		case billing.Suspended:
			c.Suspended++
		}
		if !r.Onboarded {
			c.InSetup++
		}
		if r.LastActive != nil && !r.LastActive.Before(today) {
			c.ActiveToday++
		}
	}
	return o, nil
}

// AdminShop is one shop's row of the admin table, nil when there is no such shop.
func (s *Store) AdminShop(ctx context.Context, id int64) (*AdminShop, error) {
	rows, err := query(ctx, s.system(), fmtAdmin("WHERE s.id = $1"), []any{id}, s.scanAdminShop)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0].AdminShop, nil
}

func fmtAdmin(where string) string { return fmt.Sprintf(adminShopQuery, where) }

// AuditEntry is one line of the super admin's audit log.
type AuditEntry struct {
	ID       int64           `json:"id"`
	At       time.Time       `json:"at"`
	Action   string          `json:"action"`
	ShopID   *int64          `json:"shop_id"`
	ShopName string          `json:"shop_name"`
	Detail   json.RawMessage `json:"detail"`
	Actor    string          `json:"actor"`
}

func scanAudit(r pgx.CollectableRow) (AuditEntry, error) {
	var a AuditEntry
	err := r.Scan(&a.ID, &a.At, &a.Action, &a.ShopID, &a.ShopName, &a.Detail, &a.Actor)
	return a, err
}

// Audit writes a line to the admin audit log. Only the system role can read or write it.
func (s *Store) Audit(ctx context.Context, action string, shopID *int64, detail any, actor string) (*AuditEntry, error) {
	if detail == nil {
		detail = map[string]any{}
	}
	raw, err := json.Marshal(detail)
	if err != nil {
		return nil, err
	}
	rows, err := query(ctx, s.system(), `
WITH a AS (INSERT INTO admin_audit (action, shop_id, detail, actor) VALUES ($1, $2, $3, $4) RETURNING *)
SELECT a.id, a.at, a.action, a.shop_id, COALESCE(s.name, ''), a.detail, a.actor FROM a LEFT JOIN shops s ON s.id = a.shop_id`,
		[]any{action, shopID, raw, actor}, scanAudit)
	if err != nil {
		return nil, err
	}
	return &rows[0], nil
}

// AuditLog is the newest lines of the admin audit log.
func (s *Store) AuditLog(ctx context.Context, limit int) ([]AuditEntry, error) {
	return query(ctx, s.system(), `
SELECT a.id, a.at, a.action, a.shop_id, COALESCE(s.name, ''), a.detail, a.actor
FROM admin_audit a LEFT JOIN shops s ON s.id = a.shop_id ORDER BY a.id DESC LIMIT $1`, []any{limit}, scanAudit)
}

// AdminSessionsBefore is the newest logout's cutoff, in Unix milliseconds: admin sessions issued
// before it are over. It is 0 when the admin never logged out.
func (s *Store) AdminSessionsBefore(ctx context.Context) (int64, error) {
	var ms int64
	err := s.system().row(ctx, `
SELECT COALESCE(max((detail->>'sessions_before')::bigint), 0) FROM admin_audit
WHERE action = 'logout' AND detail ? 'sessions_before'`).Scan(&ms)
	return ms, err
}
