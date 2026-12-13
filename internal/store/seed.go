package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/dhananjay6561/kaya-dukaan/internal/units"
)

type seedCustomer struct {
	name    string
	aliases []string
	entries []seedEntry
}

type seedEntry struct {
	daysAgo float64
	kind    string
	amount  int64
	items   string
	said    string
}

var seedCustomers = []seedCustomer{
	{"Ramesh Yadav", []string{"ramesh bhaiya", "ramesh", "yadav ji"}, []seedEntry{
		{12, "credit", 540, "aata 10 kilo, tel 1 litre", "Ramesh bhaiya ne das kilo aata aur ek tel liya, 540 likh do"},
		{9, "payment", 400, "", "Ramesh bhaiya ne 400 de diye"},
		{6, "credit", 460, "chawal 5 kilo, dal 2 kilo", "Ramesh bhaiya 460 ka saaman le gaye udhaar mein"},
		{2, "credit", 280, "doodh, bread, ande", "Ramesh bhaiya ka 280 aur likh do"},
	}},
	{"Ramesh Kumar", []string{"ramesh kumar"}, []seedEntry{
		{5, "credit", 150, "sabun, colgate", "Ramesh Kumar ne 150 ka saamaan liya udhaar"},
	}},
	{"Suresh Sharma", []string{"sharma ji", "sharma", "suresh"}, []seedEntry{
		{20, "credit", 900, "mahine ka raashan", "Sharma ji ka 900 udhaar likho"},
		{11, "credit", 650, "cheeni, chai patti, dal", "Sharma ji 650 ka le gaye"},
		{7, "payment", 300, "", "Sharma ji ne 300 jama kiye"},
		{3, "credit", 500, "tel, masale", "Sharma ji ka 500 aur likh do"},
	}},
	{"Fatima Khan", []string{"fatima didi", "fatima"}, []seedEntry{
		{8, "credit", 320, "chawal, dal", "Fatima didi ne 320 ka udhaar liya"},
		{1, "payment", 320, "", "Fatima didi ne poore 320 de diye"},
		{0.2, "credit", 180, "doodh, paneer", "Fatima didi 180 ka le gayi"},
	}},
	{"Lakshmi Gowda", []string{"lakshmi akka", "lakshmi"}, []seedEntry{
		{15, "credit", 1200, "ration for the month", "Lakshmi akka 1200 on credit"},
		{4, "payment", 600, "", "Lakshmi akka paid 600"},
	}},
	{"Pintu Singh", []string{"pintu"}, []seedEntry{
		{26, "credit", 380, "cigarette, chips, cold drink", "Pintu ka 380 likh do"},
		{19, "credit", 260, "maggi, biscuit", "Pintu 260 ka le gaya"},
	}},
	{"Meena Verma", []string{"meena aunty", "meena"}, []seedEntry{
		{10, "credit", 720, "aata, tel, sabun", "Meena aunty ka 720 udhaar"},
		{2, "payment", 500, "", "Meena aunty ne 500 diye"},
	}},
	{"Raju Naik", []string{"raju"}, []seedEntry{
		{3, "credit", 90, "bread, anda", "Raju ka 90 likh do"},
	}},
	{"Joseph DSouza", []string{"joseph uncle", "joseph"}, []seedEntry{
		{22, "credit", 1450, "monthly grocery", "Joseph uncle 1450 credit"},
		{17, "payment", 450, "", "Joseph uncle ne 450 diye"},
	}},
	{"Anil Mehta", []string{"mehta ji", "anil"}, []seedEntry{
		{6, "credit", 610, "dal, chawal, ghee", "Mehta ji ka 610 likh do"},
		{0.1, "payment", 610, "", "Mehta ji ne 610 chuka diye"},
	}},
}

type seedProduct struct {
	name, unit        string
	aliases           []string
	stock, level, qty float64
	distributor       int
	packs             units.Packs
}

var seedDistributors = []string{"Gupta Traders", "Shree Balaji Agencies", "Mahalaxmi Distributors"}

// seedProducts count stock in the unit they are sold in, with the packs they come in, so "2 kilo
// cheeni" and "10 bori aata" both work.
var seedProducts = []seedProduct{
	{"Aata", "kilo", []string{"aata", "atta", "aatta", "flour", "gehu ka aata"}, 100, 250, 500, 0, units.Packs{"bori": 50}},
	{"Chawal", "kilo", []string{"chawal", "chaawal", "rice", "basmati"}, 150, 100, 200, 0, units.Packs{"bori": 25}},
	{"Toor dal", "kilo", []string{"dal", "daal", "toor dal", "arhar"}, 18, 10, 25, 0, units.Packs{}},
	{"Sarson tel", "bottle", []string{"tel", "oil", "sarson tel", "mustard oil"}, 36, 24, 48, 1, units.Packs{"peti": 12}},
	{"Cheeni", "kilo", []string{"cheeni", "chini", "sugar", "shakkar"}, 100, 150, 250, 1, units.Packs{"bori": 50}},
	{"Parle-G", "packet", []string{"biscuit", "parle", "parle g"}, 96, 120, 240, 2, units.Packs{"dibba": 24}},
	{"Sabun", "piece", []string{"sabun", "soap"}, 96, 48, 72, 2, units.Packs{"dibba": 12}},
}

// DemoName is a customer or product of the demo shop and the other names it goes by.
type DemoName struct {
	Name    string
	Aliases []string
}

// DemoNames is the demo shop's customers, products and distributors as they are seeded, for the
// parser eval, which runs without a database.
func DemoNames() (customers, products []DemoName, distributors []string) {
	for _, c := range seedCustomers {
		customers = append(customers, DemoName{c.name, c.aliases})
	}
	for _, p := range seedProducts {
		products = append(products, DemoName{p.name, p.aliases})
	}
	return customers, products, append([]string(nil), seedDistributors...)
}

// SeedDemo creates the demo shop with ten customers, three distributors and a few weeks of khata,
// unless it already exists. Times are relative to now so the dashboard always looks current.
// When another start or reset seeds it at the same moment, the one demo shop index keeps theirs.
func (s *Store) SeedDemo(ctx context.Context) error {
	if shop, err := s.DemoShop(ctx); err != nil || shop != nil {
		return err
	}
	err := s.seedDemo(ctx)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "shops_one_demo" {
		return nil
	}
	return err
}

func (s *Store) seedDemo(ctx context.Context) error {
	return s.inSystem(ctx, func(tx pgx.Tx) error {
		var shopID int64
		if err := tx.QueryRow(ctx, `
INSERT INTO shops (name, lang, onboarded, is_demo) VALUES ('Apna Kirana Store', 'hi', TRUE, TRUE) RETURNING id`).Scan(&shopID); err != nil {
			return err
		}
		now := time.Now()
		for _, c := range seedCustomers {
			var id int64
			if err := tx.QueryRow(ctx, `
INSERT INTO customers (shop_id, name, aliases, created_at) VALUES ($1, $2, $3, $4) RETURNING id`,
				shopID, c.name, c.aliases, now.AddDate(0, -2, 0)).Scan(&id); err != nil {
				return err
			}
			for _, e := range c.entries {
				at := now.Add(-time.Duration(e.daysAgo * float64(24*time.Hour)))
				if _, err := tx.Exec(ctx, `
INSERT INTO entries (shop_id, customer_id, kind, amount, items, transcript, source, created_at)
VALUES ($1, $2, $3, $4, $5, $6, 'seed', $7)`, shopID, id, e.kind, e.amount, e.items, e.said, at); err != nil {
					return err
				}
			}
		}
		distIDs := make([]int64, len(seedDistributors))
		for i, name := range seedDistributors {
			if err := tx.QueryRow(ctx, `INSERT INTO distributors (shop_id, name) VALUES ($1, $2) RETURNING id`, shopID, name).Scan(&distIDs[i]); err != nil {
				return err
			}
		}
		for _, p := range seedProducts {
			if _, err := tx.Exec(ctx, `
INSERT INTO products (shop_id, name, aliases, unit, stock, reorder_level, reorder_qty, distributor_id, packs)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, shopID, p.name, p.aliases, p.unit, p.stock, p.level, p.qty, distIDs[p.distributor], p.packs); err != nil {
				return err
			}
		}
		return nil
	})
}

// ResetDemo deletes the demo shop and seeds it again. The phones a presenter attached (the owner's,
// and the distributors' and customers' by name, with a customer's STOP) are put back, so WhatsApp
// keeps reaching the demo and never a number that opted out.
func (s *Store) ResetDemo(ctx context.Context) error {
	type phone struct {
		table, name, phone string
		replied, off       bool
	}
	var owner string
	var phones []phone
	err := s.inSystem(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT m.phone FROM shop_members m JOIN shops s ON s.id = m.shop_id
WHERE s.is_demo AND m.role = 'owner' AND m.removed_at IS NULL ORDER BY s.id LIMIT 1`).Scan(&owner)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		rows, err := tx.Query(ctx, `
SELECT 'distributors', d.name, d.phone, false, false FROM distributors d JOIN shops s ON s.id = d.shop_id WHERE s.is_demo AND COALESCE(d.phone, '') <> ''
UNION ALL
SELECT 'customers', c.name, c.phone, c.replied_at IS NOT NULL, c.reminders_off_at IS NOT NULL FROM customers c JOIN shops s ON s.id = c.shop_id WHERE s.is_demo AND COALESCE(c.phone, '') <> ''`)
		if err != nil {
			return err
		}
		if phones, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (phone, error) {
			var p phone
			err := r.Scan(&p.table, &p.name, &p.phone, &p.replied, &p.off)
			return p, err
		}); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM shops WHERE is_demo`)
		return err
	})
	if err != nil {
		return err
	}
	if err := s.SeedDemo(ctx); err != nil {
		return err
	}
	demo, err := s.DemoShop(ctx)
	if err != nil || demo == nil {
		return err
	}
	if owner != "" {
		if err := s.AttachPhone(ctx, demo.ID, owner); err != nil {
			return err
		}
	}
	for _, p := range phones {
		if p.table == "distributors" {
			err = s.SetDistributorPhone(ctx, demo.ID, p.name, p.phone)
		} else {
			_, err = s.shop(demo.ID).exec(ctx, `UPDATE customers SET phone = $3, replied_at = CASE WHEN $4 THEN now() END,
  reminders_off_at = CASE WHEN $5 THEN now() END WHERE shop_id = $1 AND name = $2`, demo.ID, p.name, p.phone, p.replied, p.off)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// SetDistributorPhone points a distributor at a real WhatsApp number, so confirmed orders are delivered.
func (s *Store) SetDistributorPhone(ctx context.Context, shopID int64, name, phone string) error {
	_, err := s.shop(shopID).exec(ctx, `UPDATE distributors SET phone = $3 WHERE shop_id = $1 AND name = $2`, shopID, name, phone)
	return err
}

// SetCustomersPhone points every demo customer at one real number. It counts as having replied,
// so reminders on stage show the full khata lines.
func (s *Store) SetCustomersPhone(ctx context.Context, shopID int64, phone string) error {
	_, err := s.shop(shopID).exec(ctx, `UPDATE customers SET phone = $2, replied_at = COALESCE(replied_at, now()) WHERE shop_id = $1`, shopID, phone)
	return err
}

// AttachPhone makes a WhatsApp number the shop's owner (used to point the owner's phone at the demo
// shop). A number that newly becomes its owner switches to it; the number keeps its other shops.
func (s *Store) AttachPhone(ctx context.Context, shopID int64, phone string) error {
	return s.inSystem(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `WITH gone AS (UPDATE shop_members SET removed_at = now()
WHERE shop_id = $1 AND phone = $2 AND role <> 'owner' AND removed_at IS NULL RETURNING id)
DELETE FROM push_tokens WHERE member_id IN (SELECT id FROM gone)`, shopID, phone); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE shops SET phone = $2 WHERE id = $1`, shopID, phone); err != nil {
			return err
		}
		var owner string
		err := tx.QueryRow(ctx, `SELECT phone FROM shop_members WHERE shop_id = $1 AND role = 'owner' AND removed_at IS NULL`, shopID).Scan(&owner)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			_, err = tx.Exec(ctx, `INSERT INTO shop_members (shop_id, phone, role, active_at) VALUES ($1, $2, 'owner', clock_timestamp())`, shopID, phone)
		case err == nil && owner != phone:
			_, err = tx.Exec(ctx, `UPDATE shop_members SET phone = $2, active_at = clock_timestamp() WHERE shop_id = $1 AND role = 'owner' AND removed_at IS NULL`, shopID, phone)
		}
		return err
	})
}
