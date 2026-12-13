package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/dhananjay6561/kaya-dukaan/internal/billing"
)

const (
	RoleOwner  = "owner"
	RoleHelper = "helper"
)

// Member is a phone that can talk to Kaya for a shop: its owner, or a helper the owner added.
type Member struct {
	ID        int64     `json:"id"`
	ShopID    int64     `json:"shop_id"`
	Phone     string    `json:"phone"`
	Role      string    `json:"role"`
	AddedBy   *int64    `json:"added_by,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

func (m *Member) IsOwner() bool { return m != nil && m.Role == RoleOwner }

func (m *Member) IsHelper() bool { return m != nil && m.Role == RoleHelper }

// Writer is the member who wrote an entry or action, or sent a message, as the dashboard shows it.
type Writer struct {
	MemberID int64  `json:"member_id"`
	Role     string `json:"role"`
	Name     string `json:"name,omitempty"`
	Phone    string `json:"phone,omitempty"`
}

// WebPhonePrefix starts the placeholder number of a shop made on the dashboard, which has no WhatsApp.
const WebPhonePrefix = "web-"

func IsWebPhone(phone string) bool { return strings.HasPrefix(phone, WebPhonePrefix) }

// MaskPhone shows a number as 98xxxx12: enough to tell helpers apart, not enough to call them.
func MaskPhone(phone string) string {
	if IsWebPhone(phone) {
		return ""
	}
	var d []byte
	for i := 0; i < len(phone); i++ {
		if phone[i] >= '0' && phone[i] <= '9' {
			d = append(d, phone[i])
		}
	}
	if len(d) > 10 {
		d = d[len(d)-10:]
	}
	if len(d) < 6 {
		return ""
	}
	return string(d[:2]) + "xxxx" + string(d[len(d)-2:])
}

const memberCols = `id, shop_id, phone, role, added_by, created_at`

func scanMember(r pgx.Row) (*Member, error) {
	var m Member
	if err := r.Scan(&m.ID, &m.ShopID, &m.Phone, &m.Role, &m.AddedBy, &m.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

// MemberByPhone finds the shop a WhatsApp number belongs to, and as whom. It is the one lookup
// across shops, so it runs as the system role. Both are nil for a number no shop knows.
func (s *Store) MemberByPhone(ctx context.Context, phone string) (*Shop, *Member, error) {
	var shop *Shop
	var m *Member
	err := s.inSystem(ctx, func(tx pgx.Tx) error {
		var err error
		m, err = scanMember(tx.QueryRow(ctx, `SELECT `+memberCols+` FROM shop_members WHERE phone = $1 AND removed_at IS NULL`, phone))
		if err != nil || m == nil {
			return err
		}
		shop, err = s.scanShop(tx.QueryRow(ctx, `SELECT `+shopCols+` FROM shops WHERE id = $1`, m.ShopID))
		return err
	})
	return shop, m, err
}

// Members lists the shop's current members, the owner first.
func (s *Store) Members(ctx context.Context, shopID int64) ([]Member, error) {
	return query(ctx, s.shop(shopID), `SELECT `+memberCols+` FROM shop_members WHERE shop_id = $1 AND removed_at IS NULL
ORDER BY role = 'owner' DESC, id`, []any{shopID}, func(r pgx.CollectableRow) (Member, error) {
		m, err := scanMember(r)
		if err != nil {
			return Member{}, err
		}
		return *m, nil
	})
}

// Member is a current member of the shop, nil once removed.
func (s *Store) Member(ctx context.Context, shopID, memberID int64) (*Member, error) {
	return scanMember(s.shop(shopID).row(ctx, `SELECT `+memberCols+` FROM shop_members WHERE id = $2 AND shop_id = $1 AND removed_at IS NULL`, shopID, memberID))
}

// Owner is the shop's owner member, nil for a shop with no number (the demo shop before one is attached).
func (s *Store) Owner(ctx context.Context, shopID int64) (*Member, error) {
	return scanMember(s.shop(shopID).row(ctx, `SELECT `+memberCols+` FROM shop_members WHERE shop_id = $1 AND role = 'owner' AND removed_at IS NULL`, shopID))
}

// RemoveMember takes a helper out of the shop. The row stays, so what they wrote still says who
// wrote it, but the number is free: its next message starts a shop of its own. The owner cannot be removed.
func (s *Store) RemoveMember(ctx context.Context, shopID, memberID int64) error {
	return changed(s.shop(shopID).exec(ctx, `UPDATE shop_members SET removed_at = now()
WHERE id = $2 AND shop_id = $1 AND role = 'helper' AND removed_at IS NULL`, shopID, memberID))
}

var (
	ErrBadCode    = errors.New("join code is wrong, used or expired")
	ErrPhoneTaken = errors.New("this number already belongs to a shop")
	ErrShopOff    = errors.New("the code's shop is suspended")
	// ErrHeldEntries means the number's own shop, still in setup, holds entries Kaya promised to
	// write; JoinDroppingHeld joins once the person agrees to lose them.
	ErrHeldEntries = errors.New("the number's shop holds entries said during setup")
)

func codeHash(code string) string {
	sum := sha256.Sum256([]byte("kaya-join:" + code))
	return hex.EncodeToString(sum[:])
}

// NewJoinCode makes the shop's 6-digit helper code, valid for ttl. It replaces any code the shop
// had, so a shop has one live code at a time. Only its hash is kept.
func (s *Store) NewJoinCode(ctx context.Context, shopID int64, by *int64, ttl time.Duration) (string, error) {
	for range 5 {
		n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
		if err != nil {
			return "", err
		}
		code := fmt.Sprintf("%06d", n.Int64())
		_, err = s.shop(shopID).exec(ctx, `
INSERT INTO join_codes (shop_id, code_hash, created_by, expires_at)
VALUES ($1, $2, (SELECT m.id FROM shop_members m WHERE m.id = $3 AND m.shop_id = $1), now() + make_interval(secs => $4))
ON CONFLICT (shop_id) DO UPDATE SET code_hash = EXCLUDED.code_hash, created_by = EXCLUDED.created_by,
  expires_at = EXCLUDED.expires_at, created_at = now()`, shopID, codeHash(code), by, ttl.Seconds())
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			continue
		}
		return code, err
	}
	return "", errors.New("could not make a unique join code")
}

// Join adds phone to the shop whose live code this is, as a helper, and uses the code up. A
// suspended shop gets ErrShopOff and keeps its code. A shop the number only started (setup not
// done, nothing written, as when a helper says hello first) is deleted so the number can join,
// unless it holds entries said during setup (ErrHeldEntries). A number that belongs to a real shop
// gets ErrPhoneTaken and the code stays live for the right phone.
func (s *Store) Join(ctx context.Context, phone, code string) (*Shop, *Member, error) {
	return s.join(ctx, phone, code, false)
}

// JoinDroppingHeld is Join for a number that agreed to lose the entries it said during setup.
func (s *Store) JoinDroppingHeld(ctx context.Context, phone, code string) (*Shop, *Member, error) {
	return s.join(ctx, phone, code, true)
}

func (s *Store) join(ctx context.Context, phone, code string, dropHeld bool) (*Shop, *Member, error) {
	var shop *Shop
	var m *Member
	err := s.inSystem(ctx, func(tx pgx.Tx) error {
		var shopID int64
		var by *int64
		err := tx.QueryRow(ctx, `SELECT shop_id, created_by FROM join_codes WHERE code_hash = $1 AND expires_at > now() FOR UPDATE`,
			codeHash(code)).Scan(&shopID, &by)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrBadCode
		}
		if err != nil {
			return err
		}
		if sh, err := s.scanShop(tx.QueryRow(ctx, `SELECT `+shopCols+` FROM shops WHERE id = $1`, shopID)); err != nil {
			return err
		} else if sh == nil || sh.Billing.Status == billing.Suspended {
			return ErrShopOff
		}
		const started = `shop_members m WHERE m.phone = $1 AND m.role = 'owner' AND m.removed_at IS NULL AND s.id = m.shop_id AND s.id <> $2
  AND NOT s.onboarded AND NOT s.is_demo AND s.paid_until IS NULL AND NOT EXISTS (SELECT 1 FROM entries e WHERE e.shop_id = s.id)`
		if !dropHeld {
			var held bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM shops s, `+started+` AND EXISTS (SELECT 1 FROM pending p
  WHERE p.shop_id = s.id AND p.kind = 'onboard' AND jsonb_typeof(p.payload->'held') = 'array' AND p.payload->'held' <> '[]'::jsonb))`,
				phone, shopID).Scan(&held); err != nil {
				return err
			}
			if held {
				return ErrHeldEntries
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM join_codes WHERE shop_id = $1`, shopID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM shops s USING `+started, phone, shopID); err != nil {
			return err
		}
		m, err = scanMember(tx.QueryRow(ctx, `INSERT INTO shop_members (shop_id, phone, role, added_by) VALUES ($1, $2, 'helper', $3) RETURNING `+memberCols,
			shopID, phone, by))
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ErrPhoneTaken
		}
		if err != nil {
			return err
		}
		shop, err = s.scanShop(tx.QueryRow(ctx, `SELECT `+shopCols+` FROM shops WHERE id = $1`, shopID))
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	return shop, m, nil
}
