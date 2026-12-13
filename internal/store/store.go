package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dhananjay6561/kaya-dukaan/internal/billing"
	"github.com/dhananjay6561/kaya-dukaan/internal/limits"
	"github.com/dhananjay6561/kaya-dukaan/internal/units"
)

type Store struct {
	pool       *pgxpool.Pool
	Periods    billing.Periods
	AudioQuota AudioQuota

	mu         sync.Mutex
	appRole    string
	systemRole string
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool, Periods: billing.Defaults(), AudioQuota: DefaultAudioQuota()}
}

// ErrNotFound means the row the caller named by id does not exist in this shop. A lookup that may
// find nothing (Shop, DemoShop, Member, Owner, MemberByPhone, AdminShop, GetPending, LastTurn)
// returns nil and no error instead, so callers check for nil.
var ErrNotFound = errors.New("not found in this shop")

// ErrOutOfRange means an amount or count is outside what Kaya writes (see package limits).
var ErrOutOfRange = errors.New("amount or count out of range")

// sum adds up amounts as numeric, which no number of rows can overflow, and keeps the result
// within ±limits.Total.
func sum(expr, filter string) string {
	return fmt.Sprintf("LEAST(GREATEST(COALESCE(SUM(%s) FILTER (WHERE %s), 0), -%[3]d), %[3]d)::BIGINT", expr, filter, limits.Total)
}

func found(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func changed(tag pgconn.CommandTag, err error) error {
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

type Shop struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Phone     string `json:"phone"`
	Lang      string `json:"lang"`
	Onboarded bool   `json:"onboarded"`
	Paused    bool   `json:"paused"`
	IsDemo    bool   `json:"is_demo"`
	OwnerName string `json:"owner_name"`

	Billing billing.State `json:"billing"`
}

type Customer struct {
	ID           int64      `json:"id"`
	Name         string     `json:"name"`
	Aliases      []string   `json:"aliases"`
	Phone        string     `json:"phone,omitempty"`
	Balance      int64      `json:"balance"`
	LastPayment  *time.Time `json:"last_payment,omitempty"`
	LastEntry    *time.Time `json:"last_entry,omitempty"`
	FirstEntry   *time.Time `json:"first_entry,omitempty"`
	Overdue      bool       `json:"overdue"`
	RemindersOff bool       `json:"reminders_off"`
	Replied      bool       `json:"replied"`
	// PhoneCheck is a number from the phone's contacts that Kaya asks about before its first reminder.
	PhoneCheck bool `json:"-"`
}

// MarshalJSON shows only the last four digits of the customer's number: pages need to know there
// is one and which, never the whole number.
func (c Customer) MarshalJSON() ([]byte, error) {
	type plain Customer
	v := plain(c)
	v.Phone = LastFour(c.Phone)
	return json.Marshal(v)
}

type Entry struct {
	ID           int64      `json:"id"`
	CustomerID   int64      `json:"customer_id"`
	CustomerName string     `json:"customer_name"`
	Kind         string     `json:"kind"`
	Amount       int64      `json:"amount"`
	Items        string     `json:"items"`
	Transcript   string     `json:"transcript"`
	AudioID      *int64     `json:"audio_id,omitempty"`
	Source       string     `json:"source"`
	CreatedAt    time.Time  `json:"created_at"`
	UndoneAt     *time.Time `json:"undone_at,omitempty"`
	WrittenBy    *Writer    `json:"written_by,omitempty"`
}

type Distributor struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Phone string `json:"phone,omitempty"`
}

type Product struct {
	ID              int64    `json:"id"`
	Name            string   `json:"name"`
	Aliases         []string `json:"aliases"`
	Unit            string   `json:"unit"`
	Stock           float64  `json:"stock"`
	ReorderLevel    float64  `json:"reorder_level"`
	ReorderQty      float64  `json:"reorder_qty"`
	DistributorID   *int64   `json:"distributor_id,omitempty"`
	DistributorName string   `json:"distributor_name"`
	// Packs is how many of Unit each pack holds ({"bori": 50}). StockText and ReorderText say the
	// amounts with them, like "1 bori 48 kilo".
	Packs       units.Packs `json:"packs"`
	StockText   string      `json:"stock_text"`
	ReorderText string      `json:"reorder_text"`
	// ReorderQtyText is how much one order brings, said the same way.
	ReorderQtyText string `json:"reorder_qty_text"`
}

// The statuses an order or a reminder is stored with. The database refuses any other.
// OrderCancelled is only shown, for an undone order.
const (
	OrderConfirmed = "confirmed"
	OrderSent      = "sent"
	OrderCancelled = "cancelled"

	ReminderApproved = "approved"
	ReminderSent     = "sent"
	ReminderNoPhone  = "no_phone"
	ReminderExpired  = "expired"
	ReminderOptedOut = "opted_out"
)

type Order struct {
	ID              int64     `json:"id"`
	DistributorName string    `json:"distributor_name"`
	ProductName     string    `json:"product_name"`
	Qty             float64   `json:"qty"`
	Unit            string    `json:"unit"`
	Message         string    `json:"message"`
	Status          string    `json:"status"`
	Goods           string    `json:"goods"`
	CreatedAt       time.Time `json:"created_at"`
}

type Reminder struct {
	ID           int64     `json:"id"`
	CustomerName string    `json:"customer_name"`
	Amount       int64     `json:"amount"`
	Message      string    `json:"message"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
}

type Action struct {
	ID        int64      `json:"id"`
	Kind      string     `json:"kind"`
	Summary   string     `json:"summary"`
	RefTable  string     `json:"ref_table"`
	RefID     int64      `json:"ref_id"`
	CreatedAt time.Time  `json:"created_at"`
	UndoneAt  *time.Time `json:"undone_at,omitempty"`
	WrittenBy *Writer    `json:"written_by,omitempty"`
	MemberID  *int64     `json:"-"`
}

type Message struct {
	ID        int64           `json:"id"`
	Role      string          `json:"role"`
	Text      string          `json:"text"`
	Speak     string          `json:"speak"`
	Lang      string          `json:"lang"`
	AudioID   *int64          `json:"audio_id,omitempty"`
	Source    string          `json:"source"`
	Meta      json.RawMessage `json:"meta"`
	CreatedAt time.Time       `json:"created_at"`
	MemberID  *int64          `json:"-"`
	Member    *Writer         `json:"member,omitempty"`
}

type Pending struct {
	Kind     string          `json:"kind"`
	Payload  json.RawMessage `json:"payload"`
	MemberID *int64          `json:"member_id,omitempty"`
}

// For reports whether m may answer the question: the member it was asked of, or the owner for a
// question asked of nobody in particular (on the dashboard, or before members).
func (p *Pending) For(m *Member) bool {
	if p.MemberID == nil {
		return m == nil || m.IsOwner()
	}
	return m != nil && m.ID == *p.MemberID
}

// writerJoin and writerCols read who wrote a row of table alias %[1]s, from the same shop only.
const writerJoin = ` LEFT JOIN shop_members wm ON wm.id = %[1]s.member_id AND wm.shop_id = %[1]s.shop_id LEFT JOIN shops ws ON ws.id = wm.shop_id`

const writerCols = `wm.id, COALESCE(wm.role, ''), COALESCE(wm.phone, ''), COALESCE(CASE WHEN wm.role = 'owner' THEN ws.owner_name END, '')`

type writerScan struct {
	id                *int64
	role, phone, name string
}

func (w *writerScan) dest() []any { return []any{&w.id, &w.role, &w.phone, &w.name} }

func (w *writerScan) writer() *Writer {
	if w.id == nil {
		return nil
	}
	return &Writer{MemberID: *w.id, Role: w.role, Name: w.name, Phone: MaskPhone(w.phone)}
}

// memberOf is the member id in memberArg when it belongs to the shop in shopArg, else NULL.
func memberOf(shopArg, memberArg string) string {
	return `(SELECT m.id FROM shop_members m WHERE m.id = ` + memberArg + ` AND m.shop_id = ` + shopArg + `)`
}

// shopCols ends with the database's now(), so billing is worked out on the same clock that wrote it.
const shopCols = `id, name, COALESCE(phone, ''), lang, onboarded, paused, is_demo, owner_name, paid_until, plan, admin_paused, now()`

func (s *Store) scanShop(row pgx.Row) (*Shop, error) {
	var sh Shop
	var paidUntil *time.Time
	var plan string
	var adminPaused bool
	var now time.Time
	if err := row.Scan(&sh.ID, &sh.Name, &sh.Phone, &sh.Lang, &sh.Onboarded, &sh.Paused, &sh.IsDemo, &sh.OwnerName, &paidUntil, &plan, &adminPaused, &now); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	sh.Billing = billing.Derive(now, paidUntil, plan, adminPaused, sh.IsDemo, s.Periods.Grace)
	return &sh, nil
}

func (s *Store) Shop(ctx context.Context, id int64) (*Shop, error) {
	return s.scanShop(s.shop(id).row(ctx, `SELECT `+shopCols+` FROM shops WHERE id = $1`, id))
}

func (s *Store) DemoShop(ctx context.Context) (*Shop, error) {
	return s.scanShop(s.system().row(ctx, `SELECT `+shopCols+` FROM shops WHERE is_demo ORDER BY id LIMIT 1`))
}

// CreateShop makes a shop with phone as its owner and as the number's active shop. shops.phone
// keeps a copy of the owner's number. When the number's first messages arrive at once, the one shop
// they started is returned.
func (s *Store) CreateShop(ctx context.Context, phone string) (*Shop, error) {
	return s.addShop(ctx, phone, "", "", true)
}

// AddShop is CreateShop for a number that may own shops already: the new shop starts with the
// language and owner's name given, when they are not empty.
func (s *Store) AddShop(ctx context.Context, phone, lang, ownerName string) (*Shop, error) {
	return s.addShop(ctx, phone, lang, ownerName, false)
}

// addShop holds a lock on the number for the transaction, since shops.phone is not unique: with
// first, a shop the number already owns (one a message just before this one made) is returned
// instead of a second one.
func (s *Store) addShop(ctx context.Context, phone, lang, ownerName string, first bool) (*Shop, error) {
	var sh *Shop
	err := s.inSystem(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('kaya-shop-phone:' || $1, 0))`, phone); err != nil {
			return err
		}
		var err error
		if first {
			if sh, err = s.scanShop(tx.QueryRow(ctx, `SELECT `+shopCols+` FROM shops WHERE id = (SELECT m.shop_id FROM shop_members m
WHERE m.phone = $1 AND m.role = 'owner' AND m.removed_at IS NULL ORDER BY COALESCE(m.active_at, m.created_at) DESC, m.id DESC LIMIT 1)`, phone)); err != nil || sh != nil {
				return err
			}
		}
		if sh, err = s.scanShop(tx.QueryRow(ctx, `INSERT INTO shops (phone, lang, owner_name) VALUES ($1, COALESCE(NULLIF($2, ''), 'hi'), $3) RETURNING `+shopCols,
			phone, lang, ownerName)); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO shop_members (shop_id, phone, role, active_at) VALUES ($1, $2, 'owner', clock_timestamp())`, sh.ID, phone)
		return err
	})
	return sh, err
}

// NamedShop is a shop the dashboard adds for a number that is signed in: set up already, with its
// name, and the language and owner's name of a shop the number owns. WAPhone is the owner's linked
// WhatsApp to keep, so the shop needs no linking of its own.
type NamedShop struct {
	Name, Lang, OwnerName, WAPhone string
}

// ErrTooManyShops is a number that owns as many shops as it may.
var ErrTooManyShops = errors.New("this number owns as many shops as it may")

// AddNamedShop makes a set-up shop with phone as its owner, unless phone owns max shops already.
// Unlike a shop added on WhatsApp it never becomes the number's active WhatsApp shop: that moves only
// when the owner switches there. It holds the same lock on the number as addShop, so two at once
// cannot both pass the count.
func (s *Store) AddNamedShop(ctx context.Context, phone string, sh NamedShop, max int) (*Shop, error) {
	var out *Shop
	err := s.inSystem(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('kaya-shop-phone:' || $1, 0))`, phone); err != nil {
			return err
		}
		var owned int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM shop_members m JOIN shops s ON s.id = m.shop_id AND NOT s.is_demo
WHERE m.role = 'owner' AND m.removed_at IS NULL AND (m.phone = $1 OR m.wa_phone = $1)`, phone).Scan(&owned); err != nil {
			return err
		}
		if owned >= max {
			return ErrTooManyShops
		}
		var err error
		if out, err = s.scanShop(tx.QueryRow(ctx, `INSERT INTO shops (phone, name, lang, owner_name, onboarded)
VALUES ($1, $2, COALESCE(NULLIF($3, ''), 'hi'), $4, TRUE) RETURNING `+shopCols, phone, sh.Name, sh.Lang, sh.OwnerName)); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO shop_members (shop_id, phone, role, wa_phone, active_at, wa_active_at)
VALUES ($1, $2, 'owner', NULLIF($3, ''), '-infinity', CASE WHEN $3 <> '' THEN '-infinity'::timestamptz END)`, out.ID, phone, sh.WAPhone)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// StartTrial starts a shop's trial when it finishes onboarding, so a number that messaged once
// and never set up is not suspended before it starts. A shop added by an owner whose other shop
// is past its paid-until date, or paused by the admin, gets no trial: it starts due.
func (s *Store) StartTrial(ctx context.Context, shopID int64) error {
	return s.inSystem(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
UPDATE shops s SET paid_until = CASE WHEN EXISTS (
    SELECT 1 FROM shop_members m JOIN shop_members o ON o.phone = m.phone AND o.role = 'owner' AND o.removed_at IS NULL AND o.shop_id <> s.id
    JOIN shops os ON os.id = o.shop_id AND NOT os.is_demo
    WHERE m.shop_id = s.id AND m.role = 'owner' AND m.removed_at IS NULL AND (os.paid_until < now() OR os.admin_paused))
  THEN now() ELSE now() + make_interval(secs => $2) END
WHERE s.id = $1 AND s.paid_until IS NULL AND NOT s.is_demo`, shopID, s.Periods.Trial.Seconds())
		return err
	})
}

// StartTrials gives onboarded shops that have no paid_until yet (those from before billing) a fresh trial.
// It is always the default trial, so a first start with short demo periods cannot cut it short.
// A shop with an unknown plan is skipped, since its row breaks a check and would stop every start.
func (s *Store) StartTrials(ctx context.Context) (int64, error) {
	tag, err := s.system().exec(ctx, `UPDATE shops SET paid_until = now() + make_interval(secs => $1)
WHERE paid_until IS NULL AND onboarded AND NOT is_demo AND plan IN ($2, $3)`,
		billing.DefaultTrial.Seconds(), billing.PlanTrial, billing.PlanPaid)
	return tag.RowsAffected(), err
}

func (s *Store) Shops(ctx context.Context) ([]Shop, error) {
	return query(ctx, s.system(), `SELECT `+shopCols+` FROM shops ORDER BY is_demo DESC, id`, nil, func(r pgx.CollectableRow) (Shop, error) {
		sh, err := s.scanShop(r)
		if err != nil {
			return Shop{}, err
		}
		return *sh, nil
	})
}

func (s *Store) FinishOnboarding(ctx context.Context, shopID int64, name, owner, lang string) error {
	_, err := s.shop(shopID).exec(ctx, `UPDATE shops SET name = $2, owner_name = $3, lang = $4, onboarded = TRUE WHERE id = $1`, shopID, name, owner, lang)
	return err
}

// SetShopName saves the shop's name as soon as setup hears it, before setup is done.
func (s *Store) SetShopName(ctx context.Context, shopID int64, name string) error {
	_, err := s.shop(shopID).exec(ctx, `UPDATE shops SET name = $2 WHERE id = $1`, shopID, name)
	return err
}

func (s *Store) SetLang(ctx context.Context, shopID int64, lang string) error {
	return changed(s.shop(shopID).exec(ctx, `UPDATE shops SET lang = $2,
  lang_soon_at = CASE WHEN lang = $2 THEN lang_soon_at END WHERE id = $1`, shopID, lang))
}

// LangSoonOnce reports whether this is the first time WhatsApp tells the shop that its language,
// picked in the app, is coming soon, and records that it has. A new language is told again.
func (s *Store) LangSoonOnce(ctx context.Context, shopID int64) (bool, error) {
	tag, err := s.shop(shopID).exec(ctx, `UPDATE shops SET lang_soon_at = now() WHERE id = $1 AND lang_soon_at IS NULL`, shopID)
	return err == nil && tag.RowsAffected() == 1, err
}

func (s *Store) SetPaused(ctx context.Context, shopID int64, paused bool) error {
	_, err := s.shop(shopID).exec(ctx, `UPDATE shops SET paused = $2 WHERE id = $1`, shopID, paused)
	return err
}

var customerQuery = `
SELECT c.id, c.name, c.aliases, COALESCE(c.phone, ''),
       ` + sum("CASE WHEN e.kind = 'credit' THEN e.amount ELSE -e.amount END", "e.undone_at IS NULL") + `,
       MAX(e.created_at) FILTER (WHERE e.kind = 'payment' AND e.undone_at IS NULL),
       MAX(e.created_at) FILTER (WHERE e.undone_at IS NULL),
       MIN(e.created_at) FILTER (WHERE e.kind = 'credit' AND e.undone_at IS NULL),
       c.reminders_off_at IS NOT NULL, c.replied_at IS NOT NULL, c.phone_check
FROM customers c
LEFT JOIN entries e ON e.customer_id = c.id AND e.shop_id = c.shop_id
WHERE c.shop_id = $1 %s
GROUP BY c.id
ORDER BY 5 DESC, c.name`

func scanCustomer(r pgx.CollectableRow) (Customer, error) {
	var c Customer
	err := r.Scan(&c.ID, &c.Name, &c.Aliases, &c.Phone, &c.Balance, &c.LastPayment, &c.LastEntry, &c.FirstEntry, &c.RemindersOff, &c.Replied, &c.PhoneCheck)
	cutoff := time.Now().Add(-OverdueAfter)
	c.Overdue = c.Balance > 0 && c.FirstEntry != nil && c.FirstEntry.Before(cutoff) && (c.LastPayment == nil || c.LastPayment.Before(cutoff))
	return c, err
}

func (s *Store) Customers(ctx context.Context, shopID int64) ([]Customer, error) {
	return query(ctx, s.shop(shopID), fmt.Sprintf(customerQuery, ""), []any{shopID}, scanCustomer)
}

func (s *Store) Customer(ctx context.Context, shopID, id int64) (*Customer, error) {
	list, err := query(ctx, s.shop(shopID), fmt.Sprintf(customerQuery, "AND c.id = $2"), []any{shopID, id}, scanCustomer)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	return &list[0], nil
}

func (s *Store) CreateCustomer(ctx context.Context, shopID int64, name string, aliases []string) (int64, error) {
	var id int64
	err := s.shop(shopID).row(ctx,
		`INSERT INTO customers (shop_id, name, aliases) VALUES ($1, $2, $3) RETURNING id`,
		shopID, name, aliases).Scan(&id)
	return id, err
}

// AddEntry writes a credit or payment. memberID is who said it, nil when nobody is known.
func (s *Store) AddEntry(ctx context.Context, shopID, customerID int64, kind string, amount int64, items, transcript string, audioID *int64, source string, memberID *int64) (int64, error) {
	if !limits.AmountOK(amount) {
		return 0, ErrOutOfRange
	}
	var id int64
	err := s.shop(shopID).row(ctx, `
INSERT INTO entries (shop_id, customer_id, kind, amount, items, transcript, audio_id, source, member_id)
SELECT $1, c.id, $3, $4::bigint, $5, $6, (SELECT a.id FROM audio a WHERE a.id = $7 AND a.shop_id = $1), $8, `+memberOf("$1", "$9")+`
FROM customers c WHERE c.id = $2 AND c.shop_id = $1
RETURNING id`,
		shopID, customerID, kind, amount, items, transcript, audioID, source, memberID).Scan(&id)
	return id, found(err)
}

// EntriesEver counts every entry the shop has written, undone ones included.
func (s *Store) EntriesEver(ctx context.Context, shopID int64) (int, error) {
	var n int
	err := s.shop(shopID).row(ctx, `SELECT count(*) FROM entries WHERE shop_id = $1`, shopID).Scan(&n)
	return n, err
}

var entryQuery = `
SELECT e.id, e.customer_id, c.name, e.kind, e.amount, e.items, e.transcript, e.audio_id, e.source, e.created_at, e.undone_at, ` + writerCols + `
FROM entries e JOIN customers c ON c.id = e.customer_id AND c.shop_id = e.shop_id` + fmt.Sprintf(writerJoin, "e") + `
WHERE e.shop_id = $1 %s
ORDER BY e.created_at DESC, e.id DESC
LIMIT $2`

func scanEntry(r pgx.CollectableRow) (Entry, error) {
	var e Entry
	var w writerScan
	err := r.Scan(append([]any{&e.ID, &e.CustomerID, &e.CustomerName, &e.Kind, &e.Amount, &e.Items, &e.Transcript, &e.AudioID, &e.Source, &e.CreatedAt, &e.UndoneAt}, w.dest()...)...)
	e.WrittenBy = w.writer()
	return e, err
}

func (s *Store) Entries(ctx context.Context, shopID int64, limit int) ([]Entry, error) {
	return query(ctx, s.shop(shopID), fmt.Sprintf(entryQuery, ""), []any{shopID, limit}, scanEntry)
}

func (s *Store) CustomerEntries(ctx context.Context, shopID, customerID int64, limit int) ([]Entry, error) {
	return query(ctx, s.shop(shopID), fmt.Sprintf(entryQuery, "AND e.customer_id = $3 AND e.undone_at IS NULL"), []any{shopID, limit, customerID}, scanEntry)
}

func (s *Store) Distributors(ctx context.Context, shopID int64) ([]Distributor, error) {
	return query(ctx, s.shop(shopID), `SELECT id, name, COALESCE(phone, '') FROM distributors WHERE shop_id = $1 ORDER BY id`, []any{shopID}, func(r pgx.CollectableRow) (Distributor, error) {
		var d Distributor
		err := r.Scan(&d.ID, &d.Name, &d.Phone)
		return d, err
	})
}

func (s *Store) Products(ctx context.Context, shopID int64) ([]Product, error) {
	return query(ctx, s.shop(shopID), `
SELECT p.id, p.name, p.aliases, p.unit, p.stock, p.reorder_level, p.reorder_qty, p.distributor_id, COALESCE(d.name, ''), p.packs
FROM products p LEFT JOIN distributors d ON d.id = p.distributor_id AND d.shop_id = p.shop_id
WHERE p.shop_id = $1
ORDER BY (p.stock <= p.reorder_level) DESC, p.name`, []any{shopID}, func(r pgx.CollectableRow) (Product, error) {
		var p Product
		err := r.Scan(&p.ID, &p.Name, &p.Aliases, &p.Unit, &p.Stock, &p.ReorderLevel, &p.ReorderQty, &p.DistributorID, &p.DistributorName, &p.Packs)
		if p.Packs == nil {
			p.Packs = units.Packs{}
		}
		p.StockText = units.Format(p.Stock, p.Unit, p.Packs).Hi
		p.ReorderText = units.Format(p.ReorderLevel, p.Unit, p.Packs).Hi
		p.ReorderQtyText = units.Format(p.ReorderQty, p.Unit, p.Packs).Hi
		return p, err
	})
}

// SetPacks saves a product's pack sizes, each as how many of its stock unit one pack holds, and
// keeps the sizes it replaced in pack_changes so undo can put them back.
func (s *Store) SetPacks(ctx context.Context, shopID, productID int64, packs units.Packs) (changeID int64, err error) {
	err = s.inShop(ctx, shopID, func(tx pgx.Tx) error {
		return found(tx.QueryRow(ctx, `
WITH old AS (SELECT id, packs FROM products WHERE id = $2 AND shop_id = $1 FOR UPDATE),
     upd AS (UPDATE products p SET packs = $3 FROM old WHERE p.id = old.id AND p.shop_id = $1)
INSERT INTO pack_changes (shop_id, product_id, before, after) SELECT $1, old.id, old.packs, $3 FROM old RETURNING id`,
			shopID, productID, packs).Scan(&changeID))
	})
	return changeID, err
}

func (s *Store) CreateOrder(ctx context.Context, shopID, distributorID int64, productID *int64, qty float64, unit, message string) (int64, error) {
	qty = units.Round(qty)
	if !limits.QtyOK(qty) {
		return 0, ErrOutOfRange
	}
	var id int64
	err := s.shop(shopID).row(ctx, `
INSERT INTO orders (shop_id, distributor_id, product_id, qty, unit, message, goods)
SELECT $1, d.id, p.id, $4::numeric, $5, $6, CASE WHEN p.id IS NULL THEN 'none' ELSE 'awaited' END
FROM distributors d LEFT JOIN products p ON p.id = $3 AND p.shop_id = $1
WHERE d.id = $2 AND d.shop_id = $1 AND ($3::bigint IS NULL OR p.id IS NOT NULL)
RETURNING id`, shopID, distributorID, productID, qty, unit, message).Scan(&id)
	return id, found(err)
}

func (s *Store) SetOrderStatus(ctx context.Context, shopID, id int64, status string) error {
	return changed(s.shop(shopID).exec(ctx, `UPDATE orders SET status = $3, sent_at = CASE WHEN $3 = 'sent' THEN now() ELSE sent_at END
WHERE id = $2 AND shop_id = $1`, shopID, id, status))
}

func (s *Store) Orders(ctx context.Context, shopID int64, limit int) ([]Order, error) {
	return query(ctx, s.shop(shopID), `
SELECT o.id, d.name, COALESCE(p.name, ''), o.qty, o.unit, o.message,
       CASE WHEN o.undone_at IS NOT NULL THEN 'cancelled' ELSE o.status END, o.goods, o.created_at
FROM orders o JOIN distributors d ON d.id = o.distributor_id AND d.shop_id = o.shop_id
LEFT JOIN products p ON p.id = o.product_id AND p.shop_id = o.shop_id
WHERE o.shop_id = $1 ORDER BY o.created_at DESC LIMIT $2`, []any{shopID, limit}, func(r pgx.CollectableRow) (Order, error) {
		var o Order
		err := r.Scan(&o.ID, &o.DistributorName, &o.ProductName, &o.Qty, &o.Unit, &o.Message, &o.Status, &o.Goods, &o.CreatedAt)
		return o, err
	})
}

// OrderInfo is what is needed to tell a distributor an order was cancelled.
type OrderInfo struct {
	ID          int64
	Status      string
	Distributor string
	Phone       string
	Product     string
	Qty         float64
	Unit        string
}

func (s *Store) OrderInfo(ctx context.Context, shopID, id int64) (*OrderInfo, error) {
	var o OrderInfo
	err := s.shop(shopID).row(ctx, `
SELECT o.id, o.status, d.name, COALESCE(d.phone, ''), COALESCE(p.name, ''), o.qty, o.unit
FROM orders o JOIN distributors d ON d.id = o.distributor_id AND d.shop_id = o.shop_id
LEFT JOIN products p ON p.id = o.product_id AND p.shop_id = o.shop_id
WHERE o.id = $2 AND o.shop_id = $1`, shopID, id).Scan(&o.ID, &o.Status, &o.Distributor, &o.Phone, &o.Product, &o.Qty, &o.Unit)
	if err != nil {
		return nil, found(err)
	}
	return &o, nil
}

// QueuedReminder is an approved reminder waiting for WhatsApp.
type QueuedReminder struct {
	ID      int64
	ShopID  int64
	Phone   string
	Message string
}

// QueuedReminders lists reminders waiting to go out, leaving out the shops in skip and customers
// who turned reminders off.
func (s *Store) QueuedReminders(ctx context.Context, limit int, skip []int64) ([]QueuedReminder, error) {
	return query(ctx, s.system(), `
SELECT r.id, r.shop_id, c.phone, r.message FROM reminders r JOIN customers c ON c.id = r.customer_id AND c.shop_id = r.shop_id
WHERE r.status = 'approved' AND COALESCE(c.phone, '') <> '' AND c.reminders_off_at IS NULL AND r.shop_id <> ALL(COALESCE($2::bigint[], '{}')) ORDER BY r.id LIMIT $1`, []any{limit, skip}, func(r pgx.CollectableRow) (QueuedReminder, error) {
		var q QueuedReminder
		err := r.Scan(&q.ID, &q.ShopID, &q.Phone, &q.Message)
		return q, err
	})
}

func (s *Store) SetReminderStatus(ctx context.Context, shopID, id int64, status string) error {
	return changed(s.shop(shopID).exec(ctx, `UPDATE reminders SET status = $3, sent_at = CASE WHEN $3 = 'sent' THEN now() ELSE sent_at END
WHERE id = $2 AND shop_id = $1`, shopID, id, status))
}

func (s *Store) CreateReminder(ctx context.Context, shopID, customerID, amount int64, message, status string) (int64, error) {
	if amount < 1 || amount > limits.Total {
		return 0, ErrOutOfRange
	}
	var id int64
	err := s.shop(shopID).row(ctx, `
INSERT INTO reminders (shop_id, customer_id, amount, message, status, sent_at)
SELECT $1, c.id, $3::bigint, $4, $5, CASE WHEN $5 = 'sent' THEN now() END FROM customers c WHERE c.id = $2 AND c.shop_id = $1
RETURNING id`, shopID, customerID, amount, message, status).Scan(&id)
	return id, found(err)
}

func (s *Store) Reminders(ctx context.Context, shopID int64, limit int) ([]Reminder, error) {
	return query(ctx, s.shop(shopID), `
SELECT r.id, c.name, r.amount, r.message, r.status, r.created_at
FROM reminders r JOIN customers c ON c.id = r.customer_id AND c.shop_id = r.shop_id
WHERE r.shop_id = $1 ORDER BY r.created_at DESC LIMIT $2`, []any{shopID, limit}, func(r pgx.CollectableRow) (Reminder, error) {
		var m Reminder
		err := r.Scan(&m.ID, &m.CustomerName, &m.Amount, &m.Message, &m.Status, &m.CreatedAt)
		return m, err
	})
}

func (s *Store) RecordAction(ctx context.Context, shopID int64, kind, summary, refTable string, refID int64, memberID *int64) error {
	_, err := s.shop(shopID).exec(ctx, `
INSERT INTO actions (shop_id, kind, summary, ref_table, ref_id, member_id) VALUES ($1, $2, $3, $4, $5, `+memberOf("$1", "$6")+`)`,
		shopID, kind, summary, refTable, refID, memberID)
	return err
}

func (s *Store) Actions(ctx context.Context, shopID int64, limit int) ([]Action, error) {
	return query(ctx, s.shop(shopID), `
SELECT a.id, a.kind, a.summary, a.ref_table, a.ref_id, a.created_at, a.undone_at, `+writerCols+`
FROM actions a`+fmt.Sprintf(writerJoin, "a")+` WHERE a.shop_id = $1 ORDER BY a.id DESC LIMIT $2`, []any{shopID, limit}, func(r pgx.CollectableRow) (Action, error) {
		var a Action
		var w writerScan
		err := r.Scan(append([]any{&a.ID, &a.Kind, &a.Summary, &a.RefTable, &a.RefID, &a.CreatedAt, &a.UndoneAt}, w.dest()...)...)
		if a.WrittenBy = w.writer(); a.WrittenBy != nil {
			a.MemberID = &a.WrittenBy.MemberID
		}
		return a, err
	})
}

// MoveStock adds delta to a product's stock (never below zero or above limits.Stock) and records
// the move so it can be undone. moved is the change made, less than asked when more was taken out
// than there was or the stock reached the cap.
func (s *Store) MoveStock(ctx context.Context, shopID, productID int64, delta float64, transcript string) (moveID int64, stock, moved float64, err error) {
	delta = units.Round(delta)
	if !limits.QtyOK(delta) && !limits.QtyOK(-delta) {
		return 0, 0, 0, ErrOutOfRange
	}
	err = s.inShop(ctx, shopID, func(tx pgx.Tx) error {
		var before float64
		if err := tx.QueryRow(ctx, `SELECT stock FROM products WHERE id = $1 AND shop_id = $2 FOR UPDATE`, productID, shopID).Scan(&before); err != nil {
			return found(err)
		}
		stock = units.Round(min(max(before+delta, 0), max(before, limits.Stock)))
		delta = units.Round(stock - before)
		if _, err := tx.Exec(ctx, `UPDATE products SET stock = $2 WHERE id = $1 AND shop_id = $3`, productID, stock, shopID); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
INSERT INTO stock_moves (shop_id, product_id, delta, transcript) VALUES ($1, $2, $3, $4) RETURNING id`,
			shopID, productID, delta, transcript).Scan(&moveID)
	})
	if err != nil {
		return 0, 0, 0, err
	}
	return moveID, stock, delta, nil
}

var (
	ErrNothingToUndo = errors.New("nothing to undo")
	ErrNotYours      = errors.New("someone else made the last change")
)

// ChangedSinceError is UndoLast refusing a pack change because the product's sizes were changed
// again after it, by anyone: undoing it would wipe those later sizes.
type ChangedSinceError struct{ Product string }

func (e *ChangedSinceError) Error() string {
	return e.Product + "'s pack sizes changed again after this"
}

// UndoScope narrows what UndoLast may reverse. By is the member asking: only their own change (for
// the owner, a change written by nobody in particular counts as theirs), and ErrNotYours comes
// with someone else's when only theirs is left. Customer keeps to that customer's entries, and
// Helpers to changes a helper wrote.
type UndoScope struct {
	By       *int64
	Customer *int64
	Helpers  bool
}

// UndoLast reverses the newest undoable action in scope made within the window.
func (s *Store) UndoLast(ctx context.Context, shopID int64, window time.Duration, scope UndoScope) (*Action, error) {
	var a Action
	err := s.inShop(ctx, shopID, func(tx pgx.Tx) error {
		var mine bool
		err := tx.QueryRow(ctx, `
SELECT id, kind, summary, ref_table, ref_id, created_at, member_id,
       $3::bigint IS NULL OR COALESCE(member_id = $3, FALSE)
         OR member_id IS NULL AND EXISTS (SELECT 1 FROM shop_members m WHERE m.id = $3 AND m.shop_id = $1 AND m.role = 'owner') AS mine
FROM actions
WHERE shop_id = $1 AND undone_at IS NULL AND ref_table IN ('entries', 'orders', 'stock_moves', 'pack_changes')
  AND created_at > now() - make_interval(secs => $2)
  AND ($4::bigint IS NULL OR ref_table = 'entries' AND ref_id IN (SELECT e.id FROM entries e WHERE e.shop_id = $1 AND e.customer_id = $4))
  AND (NOT $5 OR member_id IN (SELECT m.id FROM shop_members m WHERE m.shop_id = $1 AND m.role = 'helper'))
ORDER BY mine DESC, id DESC LIMIT 1 FOR UPDATE`, shopID, window.Seconds(), scope.By, scope.Customer, scope.Helpers).
			Scan(&a.ID, &a.Kind, &a.Summary, &a.RefTable, &a.RefID, &a.CreatedAt, &a.MemberID, &mine)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNothingToUndo
		}
		if err != nil {
			return err
		}
		if !mine {
			return ErrNotYours
		}
		switch a.RefTable {
		case "entries":
			err = changed(tx.Exec(ctx, `UPDATE entries SET undone_at = now() WHERE id = $1 AND shop_id = $2`, a.RefID, shopID))
		case "orders":
			err = changed(tx.Exec(ctx, `UPDATE orders SET undone_at = now() WHERE id = $1 AND shop_id = $2`, a.RefID, shopID))
		case "stock_moves":
			err = changed(tx.Exec(ctx, `
UPDATE products p SET stock = GREATEST(0, p.stock - m.delta)
FROM stock_moves m WHERE m.id = $1 AND m.shop_id = $2 AND p.id = m.product_id AND p.shop_id = $2 AND m.undone_at IS NULL`, a.RefID, shopID))
			if err == nil {
				err = changed(tx.Exec(ctx, `UPDATE stock_moves SET undone_at = now() WHERE id = $1 AND shop_id = $2`, a.RefID, shopID))
			}
			if err == nil {
				_, err = tx.Exec(ctx, `UPDATE orders SET goods = 'awaited', goods_move_id = NULL, goods_at = NULL
WHERE goods_move_id = $1 AND shop_id = $2 AND goods = 'received'`, a.RefID, shopID)
			}
		case "pack_changes":
			// A change puts back the whole map from before it, so it is undone only while it is
			// the product's newest: undoing an older one would wipe the sizes told since.
			var product string
			var later bool
			if err = tx.QueryRow(ctx, `
SELECT p.name, EXISTS (SELECT 1 FROM pack_changes n WHERE n.shop_id = c.shop_id AND n.product_id = c.product_id AND n.id > c.id AND n.undone_at IS NULL)
FROM pack_changes c JOIN products p ON p.id = c.product_id AND p.shop_id = c.shop_id
WHERE c.id = $1 AND c.shop_id = $2`, a.RefID, shopID).Scan(&product, &later); err != nil {
				return err
			}
			if later {
				return &ChangedSinceError{Product: product}
			}
			err = changed(tx.Exec(ctx, `
UPDATE products p SET packs = c.before
FROM pack_changes c WHERE c.id = $1 AND c.shop_id = $2 AND p.id = c.product_id AND p.shop_id = $2 AND c.undone_at IS NULL`, a.RefID, shopID))
			if err == nil {
				err = changed(tx.Exec(ctx, `UPDATE pack_changes SET undone_at = now() WHERE id = $1 AND shop_id = $2`, a.RefID, shopID))
			}
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE actions SET undone_at = now() WHERE id = $1 AND shop_id = $2`, a.ID, shopID)
		return err
	})
	if errors.Is(err, ErrNotYours) {
		return &a, err
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

type DaySummary struct {
	CreditGiven      int64      `json:"credit_given"`
	CreditCount      int        `json:"credit_count"`
	PaymentsReceived int64      `json:"payments_received"`
	PaymentCount     int        `json:"payment_count"`
	Outstanding      int64      `json:"outstanding"`
	CustomersOwing   int        `json:"customers_owing"`
	Overdue          []Customer `json:"overdue"`
	// GoodsAwaited counts orders whose goods have not come yet.
	GoodsAwaited int `json:"goods_awaited"`
}

// OverdueAfter is how long a customer can owe without paying before Kaya offers a reminder.
const OverdueAfter = 14 * 24 * time.Hour

// Summary covers entries since `since`; overdue lists customers who owe, took credit before the
// cutoff, and have not paid since it.
func (s *Store) Summary(ctx context.Context, shopID int64, since time.Time) (*DaySummary, error) {
	var d DaySummary
	err := s.shop(shopID).row(ctx, `
SELECT `+sum("amount", "kind = 'credit'")+`,
       COUNT(*) FILTER (WHERE kind = 'credit'),
       `+sum("amount", "kind = 'payment'")+`,
       COUNT(*) FILTER (WHERE kind = 'payment')
FROM entries WHERE shop_id = $1 AND undone_at IS NULL AND created_at >= $2`, shopID, since).
		Scan(&d.CreditGiven, &d.CreditCount, &d.PaymentsReceived, &d.PaymentCount)
	if err != nil {
		return nil, err
	}
	if err := s.shop(shopID).row(ctx, `SELECT count(*) FROM orders o JOIN products p ON p.id = o.product_id AND p.shop_id = o.shop_id
WHERE o.shop_id = $1 AND o.goods = 'awaited' AND o.undone_at IS NULL`, shopID).Scan(&d.GoodsAwaited); err != nil {
		return nil, err
	}
	customers, err := s.Customers(ctx, shopID)
	if err != nil {
		return nil, err
	}
	for _, c := range customers {
		if c.Balance <= 0 {
			continue
		}
		d.Outstanding = limits.Add(d.Outstanding, c.Balance)
		d.CustomersOwing++
		if c.Overdue {
			d.Overdue = append(d.Overdue, c)
		}
	}
	return &d, nil
}

// A question is forgotten PendingFor after it was asked, except setup, which waits until it is done.
const (
	PendingOnboard = "onboard"
	PendingFor     = 15 * time.Minute
)

func (s *Store) GetPending(ctx context.Context, shopID int64) (*Pending, error) {
	var p Pending
	err := s.shop(shopID).row(ctx, `
SELECT kind, payload, member_id FROM pending
WHERE shop_id = $1 AND (kind = $2 OR created_at > now() - make_interval(secs => $3))`, shopID, PendingOnboard, PendingFor.Seconds()).
		Scan(&p.Kind, &p.Payload, &p.MemberID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &p, err
}

// SetPending saves the one question the shop is waiting on, asked of memberID (nil: nobody in particular).
func (s *Store) SetPending(ctx context.Context, shopID int64, kind string, payload any, memberID *int64) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = s.shop(shopID).exec(ctx, `
INSERT INTO pending (shop_id, kind, payload, member_id) VALUES ($1, $2, $3, `+memberOf("$1", "$4")+`)
ON CONFLICT (shop_id) DO UPDATE SET kind = EXCLUDED.kind, payload = EXCLUDED.payload, member_id = EXCLUDED.member_id, created_at = now()`,
		shopID, kind, raw, memberID)
	return err
}

func (s *Store) ClearPending(ctx context.Context, shopID int64) error {
	_, err := s.shop(shopID).exec(ctx, `DELETE FROM pending WHERE shop_id = $1`, shopID)
	return err
}

// LastTurn is what Kaya last answered, so short follow-ups ("aur cheeni?") can carry on from it.
type LastTurn struct {
	Intent   string `json:"intent"`
	Product  string `json:"product"`
	Customer string `json:"customer"`
	Reply    string `json:"-"`
}

// LastTurn is Kaya's last answer to this member, so one member's follow-up never carries on another's.
func (s *Store) LastTurn(ctx context.Context, shopID int64, within time.Duration, memberID *int64) (*LastTurn, error) {
	var raw []byte
	var text string
	err := s.shop(shopID).row(ctx, `
SELECT COALESCE(meta->'intent', 'null'::jsonb), text FROM messages
WHERE shop_id = $1 AND role = 'kaya' AND created_at > now() - make_interval(secs => $2) AND member_id IS NOT DISTINCT FROM $3
  AND COALESCE(meta->'intent'->>'intent', '') NOT IN ('', 'yes', 'no', 'ack', 'unknown', 'greeting', 'help', 'pause', 'resume', 'status', 'add_helper')
ORDER BY id DESC LIMIT 1`, shopID, within.Seconds(), memberID).Scan(&raw, &text)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var lt LastTurn
	if string(raw) != "null" {
		_ = json.Unmarshal(raw, &lt)
	}
	lt.Reply = text
	return &lt, nil
}

// LastKayaAt is when Kaya last replied to the shop, nil if she never has.
func (s *Store) LastKayaAt(ctx context.Context, shopID int64) (*time.Time, error) {
	var at *time.Time
	err := s.shop(shopID).row(ctx, `SELECT max(created_at) FROM messages WHERE shop_id = $1 AND role = 'kaya'`, shopID).Scan(&at)
	return at, err
}

// AudioRoom reports whether the shop may still keep n more bytes of recordings today; past that a
// voice note is not heard either.
func (s *Store) AudioRoom(ctx context.Context, shopID int64, n int) (bool, error) {
	var used int64
	err := s.shop(shopID).row(ctx, `SELECT COALESCE(sum(length(data)), 0) FROM audio WHERE shop_id = $1 AND created_at > now() - interval '1 day'`, shopID).Scan(&used)
	return used+int64(n) <= s.AudioQuota.Day, err
}

// Ping checks that the database answers, as the app's own roles.
func (s *Store) Ping(ctx context.Context) error {
	var one int
	return s.system().row(ctx, `SELECT 1`).Scan(&one)
}

func (s *Store) SaveAudio(ctx context.Context, shopID int64, mime string, data []byte) (int64, error) {
	mime, ok := AudioType(mime)
	if !ok {
		return 0, ErrNotAudio
	}
	q := s.AudioQuota
	var id int64
	err := s.inShop(ctx, shopID, func(tx pgx.Tx) error {
		// One shop's recordings are counted one at a time, so parallel uploads cannot all fit under the quota.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('kd-audio:' || $1::bigint, 0))`, shopID); err != nil {
			return err
		}
		var used int64
		if err := tx.QueryRow(ctx, `SELECT COALESCE(sum(length(data)), 0) FROM audio WHERE shop_id = $1 AND created_at > now() - interval '1 day'`, shopID).Scan(&used); err != nil {
			return err
		}
		if used+int64(len(data)) > q.Day {
			return ErrAudioQuota
		}
		return tx.QueryRow(ctx, `INSERT INTO audio (shop_id, mime, data) VALUES ($1, $2, $3) RETURNING id`, shopID, mime, data).Scan(&id)
	})
	if err == nil {
		// Old recordings go a batch at a time, after the new one is safe; a failure only leaves them for the next save.
		_, _ = s.shop(shopID).exec(ctx, `
DELETE FROM audio WHERE id IN (
  SELECT id FROM audio WHERE shop_id = $1 AND created_at < now() - make_interval(secs => $2) ORDER BY created_at LIMIT 100
)`, shopID, q.Keep.Seconds())
	}
	return id, err
}

func (s *Store) Audio(ctx context.Context, shopID, id int64) (string, []byte, error) {
	var mime string
	var data []byte
	err := s.shop(shopID).row(ctx, `SELECT mime, data FROM audio WHERE id = $2 AND shop_id = $1`, shopID, id).Scan(&mime, &data)
	return mime, data, found(err)
}

func (s *Store) AddMessage(ctx context.Context, shopID int64, m Message) (*Message, error) {
	if m.Meta == nil {
		m.Meta = json.RawMessage(`{}`)
	}
	err := s.shop(shopID).row(ctx, `
INSERT INTO messages (shop_id, role, text, speak, lang, audio_id, source, meta, member_id)
VALUES ($1, $2, $3, $4, $5, (SELECT a.id FROM audio a WHERE a.id = $6 AND a.shop_id = $1), $7, $8, `+memberOf("$1", "$9")+`)
RETURNING id, audio_id, created_at, member_id`,
		shopID, m.Role, m.Text, m.Speak, m.Lang, m.AudioID, m.Source, m.Meta, m.MemberID).Scan(&m.ID, &m.AudioID, &m.CreatedAt, &m.MemberID)
	return &m, err
}

func (s *Store) Messages(ctx context.Context, shopID int64, limit int) ([]Message, error) {
	return query(ctx, s.shop(shopID), `
SELECT g.id, g.role, g.text, g.speak, g.lang, g.audio_id, g.source, g.meta, g.created_at, `+writerCols+` FROM (
  SELECT * FROM messages WHERE shop_id = $1 ORDER BY id DESC LIMIT $2
) g`+fmt.Sprintf(writerJoin, "g")+` ORDER BY g.id`, []any{shopID, limit}, func(r pgx.CollectableRow) (Message, error) {
		var m Message
		var w writerScan
		err := r.Scan(append([]any{&m.ID, &m.Role, &m.Text, &m.Speak, &m.Lang, &m.AudioID, &m.Source, &m.Meta, &m.CreatedAt}, w.dest()...)...)
		if m.Member = w.writer(); m.Member != nil {
			m.MemberID = &m.Member.MemberID
		}
		return m, err
	})
}
