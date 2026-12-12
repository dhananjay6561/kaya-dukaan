package store

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	KindCustomer    = "customer"
	KindDistributor = "distributor"
)

// A number's reply counts as a contact's only while a shop has written to it recently.
const (
	ContactWindow = 30 * 24 * time.Hour
	FreshWindow   = 72 * time.Hour
)

// ContactRef is a shop's customer or distributor found by phone: which shop and which row, nothing
// more, since the lookup reads across shops.
type ContactRef struct {
	ShopID int64
	Kind   string
	ID     int64
	// Fresh is whether the shop sent this phone a reminder or an order within FreshWindow.
	Fresh bool
}

// Contact is a customer or distributor of one shop, read inside that shop.
type Contact struct {
	Kind         string
	ID           int64
	Name         string
	Phone        string
	RemindersOff bool
}

// phoneKey is how a saved number is compared: its digits without leading zeros. The indexes on
// customers and distributors use the same expression.
func phoneKey(col string) string {
	return `ltrim(regexp_replace(` + col + `, '[^0-9]', '', 'g'), '0')`
}

// PhoneKeys are the saved forms that match a WhatsApp number: its digits, and for an Indian number
// also the ten digits a shop may have saved without 91.
func PhoneKeys(phone string) []string {
	var b strings.Builder
	for _, r := range phone {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	d := strings.TrimLeft(b.String(), "0")
	if len(d) < 6 {
		return nil
	}
	keys := []string{d}
	if len(d) == 12 && strings.HasPrefix(d, "91") {
		keys = append(keys, d[2:])
	}
	return keys
}

// ContactsByPhone finds every shop that saved phone as a customer or distributor and sent it a
// reminder or an order within ContactWindow, the most recent first. Like MemberByPhone it reads
// across shops, so it runs as the system role, and it returns only ids.
func (s *Store) ContactsByPhone(ctx context.Context, phone string) ([]ContactRef, error) {
	keys := PhoneKeys(phone)
	if len(keys) == 0 {
		return nil, nil
	}
	return query(ctx, s.system(), `
SELECT shop_id, kind, id, last > now() - make_interval(secs => $3) FROM (
  SELECT c.shop_id, 'customer' AS kind, c.id,
         (SELECT max(r.created_at) FROM reminders r WHERE r.customer_id = c.id AND r.shop_id = c.shop_id AND r.status = 'sent') AS last
  FROM customers c WHERE `+phoneKey("c.phone")+` = ANY($1)
  UNION ALL
  SELECT d.shop_id, 'distributor', d.id,
         (SELECT max(o.created_at) FROM orders o WHERE o.distributor_id = d.id AND o.shop_id = d.shop_id AND o.status = 'sent')
  FROM distributors d WHERE `+phoneKey("d.phone")+` = ANY($1)
) x WHERE last > now() - make_interval(secs => $2)
ORDER BY last DESC, kind, shop_id, id`, []any{keys, ContactWindow.Seconds(), FreshWindow.Seconds()}, func(r pgx.CollectableRow) (ContactRef, error) {
		var c ContactRef
		err := r.Scan(&c.ShopID, &c.Kind, &c.ID, &c.Fresh)
		return c, err
	})
}

// Contact reads one customer or distributor of the shop.
func (s *Store) Contact(ctx context.Context, shopID int64, kind string, id int64) (*Contact, error) {
	sql := `SELECT id, name, COALESCE(phone, ''), reminders_off_at IS NOT NULL FROM customers WHERE id = $2 AND shop_id = $1`
	if kind == KindDistributor {
		sql = `SELECT id, name, COALESCE(phone, ''), FALSE FROM distributors WHERE id = $2 AND shop_id = $1`
	}
	c := Contact{Kind: kind}
	err := s.shop(shopID).row(ctx, sql, shopID, id).Scan(&c.ID, &c.Name, &c.Phone, &c.RemindersOff)
	if err != nil {
		return nil, found(err)
	}
	return &c, nil
}

// SetRemindersOff stops (off) or restarts reminders from the shop to every customer saved with
// phone, and returns the customers whose setting changed. Stopping also drops their reminders still
// waiting for WhatsApp, so a START later does not send an old balance.
func (s *Store) SetRemindersOff(ctx context.Context, shopID int64, phone string, off bool) ([]string, error) {
	keys := PhoneKeys(phone)
	if len(keys) == 0 {
		return nil, nil
	}
	var names []string
	err := s.inShop(ctx, shopID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
UPDATE customers SET reminders_off_at = CASE WHEN $3 THEN now() END
WHERE shop_id = $1 AND `+phoneKey("phone")+` = ANY($2) AND (reminders_off_at IS NULL) = $3
RETURNING id, name`, shopID, keys, off)
		if err != nil {
			return err
		}
		var ids []int64
		for rows.Next() {
			var id int64
			var name string
			if err := rows.Scan(&id, &name); err != nil {
				return err
			}
			ids, names = append(ids, id), append(names, name)
		}
		if err := rows.Err(); err != nil || !off || len(ids) == 0 {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE reminders SET status = 'opted_out' WHERE shop_id = $1 AND status = 'approved' AND customer_id = ANY($2)`, shopID, ids)
		return err
	})
	return names, err
}

// MarkReplied records that the customers of the shop saved with phone have replied to Kaya's
// number, so their next reminder may carry the khata lines.
func (s *Store) MarkReplied(ctx context.Context, shopID int64, phone string) error {
	keys := PhoneKeys(phone)
	if len(keys) == 0 {
		return nil
	}
	_, err := s.shop(shopID).exec(ctx, `UPDATE customers SET replied_at = now()
WHERE shop_id = $1 AND `+phoneKey("phone")+` = ANY($2) AND replied_at IS NULL`, shopID, keys)
	return err
}

// IsMember reports whether phone, in any form a shop may have saved it, is a current owner or
// helper of some shop. It reads across shops, so only the answer leaves the store.
func (s *Store) IsMember(ctx context.Context, phone string) (bool, error) {
	keys := PhoneKeys(phone)
	if len(keys) == 0 {
		return false, nil
	}
	if ten := keys[len(keys)-1]; len(ten) == 10 {
		keys = append(keys, "91"+ten)
	}
	var yes bool
	err := s.system().row(ctx, `SELECT EXISTS (SELECT 1 FROM shop_members WHERE phone = ANY($1) AND removed_at IS NULL)`, keys).Scan(&yes)
	return yes, err
}
