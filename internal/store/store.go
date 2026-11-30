package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

type Shop struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Phone     string `json:"phone"`
	Lang      string `json:"lang"`
	Onboarded bool   `json:"onboarded"`
	Paused    bool   `json:"paused"`
	IsDemo    bool   `json:"is_demo"`
}

type Customer struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Aliases     []string   `json:"aliases"`
	Phone       string     `json:"phone,omitempty"`
	Balance     int64      `json:"balance"`
	LastPayment *time.Time `json:"last_payment,omitempty"`
	LastEntry   *time.Time `json:"last_entry,omitempty"`
	FirstEntry  *time.Time `json:"first_entry,omitempty"`
	Overdue     bool       `json:"overdue"`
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
	Stock           int      `json:"stock"`
	ReorderLevel    int      `json:"reorder_level"`
	ReorderQty      int      `json:"reorder_qty"`
	DistributorID   *int64   `json:"distributor_id,omitempty"`
	DistributorName string   `json:"distributor_name"`
}

type Order struct {
	ID              int64     `json:"id"`
	DistributorName string    `json:"distributor_name"`
	ProductName     string    `json:"product_name"`
	Qty             int       `json:"qty"`
	Unit            string    `json:"unit"`
	Message         string    `json:"message"`
	Status          string    `json:"status"`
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
}

type Pending struct {
	Kind    string          `json:"kind"`
	Payload json.RawMessage `json:"payload"`
}

const shopCols = `id, name, COALESCE(phone, ''), lang, onboarded, paused, is_demo`

func scanShop(row pgx.Row) (*Shop, error) {
	var s Shop
	if err := row.Scan(&s.ID, &s.Name, &s.Phone, &s.Lang, &s.Onboarded, &s.Paused, &s.IsDemo); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &s, nil
}

func (s *Store) Shop(ctx context.Context, id int64) (*Shop, error) {
	return scanShop(s.pool.QueryRow(ctx, `SELECT `+shopCols+` FROM shops WHERE id = $1`, id))
}

func (s *Store) DemoShop(ctx context.Context) (*Shop, error) {
	return scanShop(s.pool.QueryRow(ctx, `SELECT `+shopCols+` FROM shops WHERE is_demo ORDER BY id LIMIT 1`))
}

func (s *Store) ShopByPhone(ctx context.Context, phone string) (*Shop, error) {
	return scanShop(s.pool.QueryRow(ctx, `SELECT `+shopCols+` FROM shops WHERE phone = $1`, phone))
}

func (s *Store) CreateShop(ctx context.Context, phone string) (*Shop, error) {
	return scanShop(s.pool.QueryRow(ctx,
		`INSERT INTO shops (phone) VALUES ($1) RETURNING `+shopCols, phone))
}

func (s *Store) Shops(ctx context.Context) ([]Shop, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+shopCols+` FROM shops ORDER BY is_demo DESC, id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Shop, error) {
		sh, err := scanShop(r)
		if err != nil {
			return Shop{}, err
		}
		return *sh, nil
	})
}

func (s *Store) FinishOnboarding(ctx context.Context, shopID int64, name, lang string) error {
	_, err := s.pool.Exec(ctx, `UPDATE shops SET name = $2, lang = $3, onboarded = TRUE WHERE id = $1`, shopID, name, lang)
	return err
}

func (s *Store) SetLang(ctx context.Context, shopID int64, lang string) error {
	_, err := s.pool.Exec(ctx, `UPDATE shops SET lang = $2 WHERE id = $1`, shopID, lang)
	return err
}

func (s *Store) SetPaused(ctx context.Context, shopID int64, paused bool) error {
	_, err := s.pool.Exec(ctx, `UPDATE shops SET paused = $2 WHERE id = $1`, shopID, paused)
	return err
}

const customerQuery = `
SELECT c.id, c.name, c.aliases, COALESCE(c.phone, ''),
       COALESCE(SUM(CASE WHEN e.kind = 'credit' THEN e.amount ELSE -e.amount END) FILTER (WHERE e.undone_at IS NULL), 0)::BIGINT,
       MAX(e.created_at) FILTER (WHERE e.kind = 'payment' AND e.undone_at IS NULL),
       MAX(e.created_at) FILTER (WHERE e.undone_at IS NULL),
       MIN(e.created_at) FILTER (WHERE e.kind = 'credit' AND e.undone_at IS NULL)
FROM customers c
LEFT JOIN entries e ON e.customer_id = c.id
WHERE c.shop_id = $1 %s
GROUP BY c.id
ORDER BY 5 DESC, c.name`

func scanCustomer(r pgx.CollectableRow) (Customer, error) {
	var c Customer
	err := r.Scan(&c.ID, &c.Name, &c.Aliases, &c.Phone, &c.Balance, &c.LastPayment, &c.LastEntry, &c.FirstEntry)
	cutoff := time.Now().Add(-OverdueAfter)
	c.Overdue = c.Balance > 0 && c.FirstEntry != nil && c.FirstEntry.Before(cutoff) && (c.LastPayment == nil || c.LastPayment.Before(cutoff))
	return c, err
}

func (s *Store) Customers(ctx context.Context, shopID int64) ([]Customer, error) {
	rows, err := s.pool.Query(ctx, fmt.Sprintf(customerQuery, ""), shopID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanCustomer)
}

func (s *Store) Customer(ctx context.Context, shopID, id int64) (*Customer, error) {
	rows, err := s.pool.Query(ctx, fmt.Sprintf(customerQuery, "AND c.id = $2"), shopID, id)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, scanCustomer)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

func (s *Store) CreateCustomer(ctx context.Context, shopID int64, name string, aliases []string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx,
		`INSERT INTO customers (shop_id, name, aliases) VALUES ($1, $2, $3) RETURNING id`,
		shopID, name, aliases).Scan(&id)
	return id, err
}

func (s *Store) AddEntry(ctx context.Context, shopID, customerID int64, kind string, amount int64, items, transcript string, audioID *int64, source string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `
INSERT INTO entries (shop_id, customer_id, kind, amount, items, transcript, audio_id, source)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
		shopID, customerID, kind, amount, items, transcript, audioID, source).Scan(&id)
	return id, err
}

const entryQuery = `
SELECT e.id, e.customer_id, c.name, e.kind, e.amount, e.items, e.transcript, e.audio_id, e.source, e.created_at, e.undone_at
FROM entries e JOIN customers c ON c.id = e.customer_id
WHERE e.shop_id = $1 %s
ORDER BY e.created_at DESC, e.id DESC
LIMIT $2`

func scanEntry(r pgx.CollectableRow) (Entry, error) {
	var e Entry
	err := r.Scan(&e.ID, &e.CustomerID, &e.CustomerName, &e.Kind, &e.Amount, &e.Items, &e.Transcript, &e.AudioID, &e.Source, &e.CreatedAt, &e.UndoneAt)
	return e, err
}

func (s *Store) Entries(ctx context.Context, shopID int64, limit int) ([]Entry, error) {
	rows, err := s.pool.Query(ctx, fmt.Sprintf(entryQuery, ""), shopID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanEntry)
}

func (s *Store) CustomerEntries(ctx context.Context, shopID, customerID int64, limit int) ([]Entry, error) {
	rows, err := s.pool.Query(ctx, fmt.Sprintf(entryQuery, "AND e.customer_id = $3 AND e.undone_at IS NULL"), shopID, limit, customerID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanEntry)
}

func (s *Store) Distributors(ctx context.Context, shopID int64) ([]Distributor, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, name, COALESCE(phone, '') FROM distributors WHERE shop_id = $1 ORDER BY id`, shopID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Distributor, error) {
		var d Distributor
		err := r.Scan(&d.ID, &d.Name, &d.Phone)
		return d, err
	})
}

func (s *Store) Products(ctx context.Context, shopID int64) ([]Product, error) {
	rows, err := s.pool.Query(ctx, `
SELECT p.id, p.name, p.aliases, p.unit, p.stock, p.reorder_level, p.reorder_qty, p.distributor_id, COALESCE(d.name, '')
FROM products p LEFT JOIN distributors d ON d.id = p.distributor_id
WHERE p.shop_id = $1
ORDER BY (p.stock <= p.reorder_level) DESC, p.name`, shopID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Product, error) {
		var p Product
		err := r.Scan(&p.ID, &p.Name, &p.Aliases, &p.Unit, &p.Stock, &p.ReorderLevel, &p.ReorderQty, &p.DistributorID, &p.DistributorName)
		return p, err
	})
}

func (s *Store) CreateOrder(ctx context.Context, shopID, distributorID int64, productID *int64, qty int, unit, message string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `
INSERT INTO orders (shop_id, distributor_id, product_id, qty, unit, message)
VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`, shopID, distributorID, productID, qty, unit, message).Scan(&id)
	return id, err
}

func (s *Store) SetOrderStatus(ctx context.Context, id int64, status string) error {
	_, err := s.pool.Exec(ctx, `UPDATE orders SET status = $2 WHERE id = $1`, id, status)
	return err
}

func (s *Store) Orders(ctx context.Context, shopID int64, limit int) ([]Order, error) {
	rows, err := s.pool.Query(ctx, `
SELECT o.id, d.name, COALESCE(p.name, ''), o.qty, o.unit, o.message,
       CASE WHEN o.undone_at IS NOT NULL THEN 'cancelled' ELSE o.status END, o.created_at
FROM orders o JOIN distributors d ON d.id = o.distributor_id LEFT JOIN products p ON p.id = o.product_id
WHERE o.shop_id = $1 ORDER BY o.created_at DESC LIMIT $2`, shopID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Order, error) {
		var o Order
		err := r.Scan(&o.ID, &o.DistributorName, &o.ProductName, &o.Qty, &o.Unit, &o.Message, &o.Status, &o.CreatedAt)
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
	Qty         int
	Unit        string
}

func (s *Store) OrderInfo(ctx context.Context, id int64) (*OrderInfo, error) {
	var o OrderInfo
	err := s.pool.QueryRow(ctx, `
SELECT o.id, o.status, d.name, COALESCE(d.phone, ''), COALESCE(p.name, ''), o.qty, o.unit
FROM orders o JOIN distributors d ON d.id = o.distributor_id LEFT JOIN products p ON p.id = o.product_id
WHERE o.id = $1`, id).Scan(&o.ID, &o.Status, &o.Distributor, &o.Phone, &o.Product, &o.Qty, &o.Unit)
	return &o, err
}

// QueuedReminder is an approved reminder waiting for WhatsApp.
type QueuedReminder struct {
	ID      int64
	ShopID  int64
	Phone   string
	Message string
}

func (s *Store) QueuedReminders(ctx context.Context, limit int) ([]QueuedReminder, error) {
	rows, err := s.pool.Query(ctx, `
SELECT r.id, r.shop_id, c.phone, r.message FROM reminders r JOIN customers c ON c.id = r.customer_id
WHERE r.status = 'approved' AND COALESCE(c.phone, '') <> '' ORDER BY r.id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (QueuedReminder, error) {
		var q QueuedReminder
		err := r.Scan(&q.ID, &q.ShopID, &q.Phone, &q.Message)
		return q, err
	})
}

func (s *Store) SetReminderStatus(ctx context.Context, id int64, status string) error {
	_, err := s.pool.Exec(ctx, `UPDATE reminders SET status = $2 WHERE id = $1`, id, status)
	return err
}

func (s *Store) CreateReminder(ctx context.Context, shopID, customerID, amount int64, message, status string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `
INSERT INTO reminders (shop_id, customer_id, amount, message, status)
VALUES ($1, $2, $3, $4, $5) RETURNING id`, shopID, customerID, amount, message, status).Scan(&id)
	return id, err
}

func (s *Store) Reminders(ctx context.Context, shopID int64, limit int) ([]Reminder, error) {
	rows, err := s.pool.Query(ctx, `
SELECT r.id, c.name, r.amount, r.message, r.status, r.created_at
FROM reminders r JOIN customers c ON c.id = r.customer_id
WHERE r.shop_id = $1 ORDER BY r.created_at DESC LIMIT $2`, shopID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Reminder, error) {
		var m Reminder
		err := r.Scan(&m.ID, &m.CustomerName, &m.Amount, &m.Message, &m.Status, &m.CreatedAt)
		return m, err
	})
}

func (s *Store) RecordAction(ctx context.Context, shopID int64, kind, summary, refTable string, refID int64) error {
	_, err := s.pool.Exec(ctx, `
INSERT INTO actions (shop_id, kind, summary, ref_table, ref_id) VALUES ($1, $2, $3, $4, $5)`,
		shopID, kind, summary, refTable, refID)
	return err
}

func (s *Store) Actions(ctx context.Context, shopID int64, limit int) ([]Action, error) {
	rows, err := s.pool.Query(ctx, `
SELECT id, kind, summary, ref_table, ref_id, created_at, undone_at
FROM actions WHERE shop_id = $1 ORDER BY id DESC LIMIT $2`, shopID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Action, error) {
		var a Action
		err := r.Scan(&a.ID, &a.Kind, &a.Summary, &a.RefTable, &a.RefID, &a.CreatedAt, &a.UndoneAt)
		return a, err
	})
}

// MoveStock adds delta to a product's stock (never below zero) and records the move so it can be undone.
func (s *Store) MoveStock(ctx context.Context, shopID, productID int64, delta int, transcript string) (moveID int64, stock int, err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback(ctx)
	var before int
	if err = tx.QueryRow(ctx, `SELECT stock FROM products WHERE id = $1 AND shop_id = $2 FOR UPDATE`, productID, shopID).Scan(&before); err != nil {
		return 0, 0, err
	}
	stock = before + delta
	if stock < 0 {
		stock, delta = 0, -before
	}
	if _, err = tx.Exec(ctx, `UPDATE products SET stock = $2 WHERE id = $1`, productID, stock); err != nil {
		return 0, 0, err
	}
	if err = tx.QueryRow(ctx, `
INSERT INTO stock_moves (shop_id, product_id, delta, transcript) VALUES ($1, $2, $3, $4) RETURNING id`,
		shopID, productID, delta, transcript).Scan(&moveID); err != nil {
		return 0, 0, err
	}
	return moveID, stock, tx.Commit(ctx)
}

var ErrNothingToUndo = errors.New("nothing to undo")

// UndoLast reverses the newest undoable action made within the window.
func (s *Store) UndoLast(ctx context.Context, shopID int64, window time.Duration) (*Action, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var a Action
	err = tx.QueryRow(ctx, `
SELECT id, kind, summary, ref_table, ref_id, created_at
FROM actions
WHERE shop_id = $1 AND undone_at IS NULL AND ref_table IN ('entries', 'orders', 'stock_moves')
  AND created_at > now() - make_interval(secs => $2)
ORDER BY id DESC LIMIT 1 FOR UPDATE`, shopID, window.Seconds()).Scan(&a.ID, &a.Kind, &a.Summary, &a.RefTable, &a.RefID, &a.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNothingToUndo
	}
	if err != nil {
		return nil, err
	}
	switch a.RefTable {
	case "entries":
		_, err = tx.Exec(ctx, `UPDATE entries SET undone_at = now() WHERE id = $1`, a.RefID)
	case "orders":
		_, err = tx.Exec(ctx, `UPDATE orders SET undone_at = now() WHERE id = $1`, a.RefID)
	case "stock_moves":
		_, err = tx.Exec(ctx, `
UPDATE products p SET stock = GREATEST(0, p.stock - m.delta)
FROM stock_moves m WHERE m.id = $1 AND p.id = m.product_id AND m.undone_at IS NULL`, a.RefID)
		if err == nil {
			_, err = tx.Exec(ctx, `UPDATE stock_moves SET undone_at = now() WHERE id = $1`, a.RefID)
		}
	}
	if err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, `UPDATE actions SET undone_at = now() WHERE id = $1`, a.ID); err != nil {
		return nil, err
	}
	return &a, tx.Commit(ctx)
}

type DaySummary struct {
	CreditGiven      int64      `json:"credit_given"`
	CreditCount      int        `json:"credit_count"`
	PaymentsReceived int64      `json:"payments_received"`
	PaymentCount     int        `json:"payment_count"`
	Outstanding      int64      `json:"outstanding"`
	CustomersOwing   int        `json:"customers_owing"`
	Overdue          []Customer `json:"overdue"`
}

// OverdueAfter is how long a customer can owe without paying before Kaya offers a reminder.
const OverdueAfter = 14 * 24 * time.Hour

// Summary covers entries since `since`; overdue lists customers who owe, took credit before the
// cutoff, and have not paid since it.
func (s *Store) Summary(ctx context.Context, shopID int64, since time.Time) (*DaySummary, error) {
	var d DaySummary
	err := s.pool.QueryRow(ctx, `
SELECT COALESCE(SUM(amount) FILTER (WHERE kind = 'credit'), 0)::BIGINT,
       COUNT(*) FILTER (WHERE kind = 'credit'),
       COALESCE(SUM(amount) FILTER (WHERE kind = 'payment'), 0)::BIGINT,
       COUNT(*) FILTER (WHERE kind = 'payment')
FROM entries WHERE shop_id = $1 AND undone_at IS NULL AND created_at >= $2`, shopID, since).
		Scan(&d.CreditGiven, &d.CreditCount, &d.PaymentsReceived, &d.PaymentCount)
	if err != nil {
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
		d.Outstanding += c.Balance
		d.CustomersOwing++
		if c.Overdue {
			d.Overdue = append(d.Overdue, c)
		}
	}
	return &d, nil
}

func (s *Store) GetPending(ctx context.Context, shopID int64) (*Pending, error) {
	var p Pending
	err := s.pool.QueryRow(ctx, `
SELECT kind, payload FROM pending WHERE shop_id = $1 AND created_at > now() - interval '15 minutes'`, shopID).
		Scan(&p.Kind, &p.Payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &p, err
}

func (s *Store) SetPending(ctx context.Context, shopID int64, kind string, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
INSERT INTO pending (shop_id, kind, payload) VALUES ($1, $2, $3)
ON CONFLICT (shop_id) DO UPDATE SET kind = EXCLUDED.kind, payload = EXCLUDED.payload, created_at = now()`,
		shopID, kind, raw)
	return err
}

func (s *Store) ClearPending(ctx context.Context, shopID int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM pending WHERE shop_id = $1`, shopID)
	return err
}

// LastTurn is what Kaya last answered, so short follow-ups ("aur cheeni?") can carry on from it.
type LastTurn struct {
	Intent   string `json:"intent"`
	Product  string `json:"product"`
	Customer string `json:"customer"`
	Reply    string `json:"-"`
}

func (s *Store) LastTurn(ctx context.Context, shopID int64, within time.Duration) (*LastTurn, error) {
	var raw []byte
	var text string
	err := s.pool.QueryRow(ctx, `
SELECT COALESCE(meta->'intent', 'null'::jsonb), text FROM messages
WHERE shop_id = $1 AND role = 'kaya' AND created_at > now() - make_interval(secs => $2)
  AND COALESCE(meta->'intent'->>'intent', '') NOT IN ('', 'yes', 'no', 'unknown', 'greeting', 'help', 'pause', 'resume', 'status')
ORDER BY id DESC LIMIT 1`, shopID, within.Seconds()).Scan(&raw, &text)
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

func (s *Store) SaveAudio(ctx context.Context, shopID int64, mime string, data []byte) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `INSERT INTO audio (shop_id, mime, data) VALUES ($1, $2, $3) RETURNING id`, shopID, mime, data).Scan(&id)
	return id, err
}

func (s *Store) Audio(ctx context.Context, id int64) (string, []byte, error) {
	var mime string
	var data []byte
	err := s.pool.QueryRow(ctx, `SELECT mime, data FROM audio WHERE id = $1`, id).Scan(&mime, &data)
	return mime, data, err
}

func (s *Store) AddMessage(ctx context.Context, shopID int64, m Message) (*Message, error) {
	if m.Meta == nil {
		m.Meta = json.RawMessage(`{}`)
	}
	err := s.pool.QueryRow(ctx, `
INSERT INTO messages (shop_id, role, text, speak, lang, audio_id, source, meta)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id, created_at`,
		shopID, m.Role, m.Text, m.Speak, m.Lang, m.AudioID, m.Source, m.Meta).Scan(&m.ID, &m.CreatedAt)
	return &m, err
}

func (s *Store) Messages(ctx context.Context, shopID int64, limit int) ([]Message, error) {
	rows, err := s.pool.Query(ctx, `
SELECT id, role, text, speak, lang, audio_id, source, meta, created_at FROM (
  SELECT * FROM messages WHERE shop_id = $1 ORDER BY id DESC LIMIT $2
) m ORDER BY id`, shopID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Message, error) {
		var m Message
		err := r.Scan(&m.ID, &m.Role, &m.Text, &m.Speak, &m.Lang, &m.AudioID, &m.Source, &m.Meta, &m.CreatedAt)
		return m, err
	})
}
