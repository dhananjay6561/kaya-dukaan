package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	PurposeLogin = "login"
	PurposeAdd   = "add"
)

var (
	ErrTooManyCodes = errors.New("too many codes for this email, try again in an hour")
	ErrCodeGone     = errors.New("no live code for this email")
	ErrCodeWrong    = errors.New("wrong code")
	ErrCodeLocked   = errors.New("too many wrong codes, ask for a new one")
	ErrEmailTaken   = errors.New("this email already signs in to another shop")
)

// EmailCodeHash is what is kept of an email code. The email is part of it, so the same code sent
// to two people never has the same hash.
func EmailCodeHash(email, code string) string {
	sum := sha256.Sum256([]byte("kaya-email-code:" + email + ":" + code))
	return hex.EncodeToString(sum[:])
}

// NewEmailCode makes a 6-digit code for email and keeps only its hash. memberID is the owner adding
// the email for PurposeAdd, 0 for PurposeLogin. ErrTooManyCodes when the email already had perHour
// codes in the hour before now, of either purpose.
func (s *Store) NewEmailCode(ctx context.Context, email, purpose string, memberID int64, now time.Time, life time.Duration, perHour int) (id int64, code string, err error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return 0, "", err
	}
	code = fmt.Sprintf("%06d", n.Int64())
	var member *int64
	if memberID != 0 {
		member = &memberID
	}
	err = s.inSystem(ctx, func(tx pgx.Tx) error {
		// Two requests at once for one email take turns, so both cannot slip under the limit.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('email_codes:' || $1, 0))`, email); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM email_codes WHERE created_at < $1`, now.Add(-24*time.Hour)); err != nil {
			return err
		}
		var recent int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM email_codes WHERE email = $1 AND created_at > $2`, email, now.Add(-time.Hour)).Scan(&recent); err != nil {
			return err
		}
		if recent >= perHour {
			return ErrTooManyCodes
		}
		return tx.QueryRow(ctx, `INSERT INTO email_codes (email, purpose, member_id, code_hash, created_at, expires_at)
VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`, email, purpose, member, EmailCodeHash(email, code), now, now.Add(life)).Scan(&id)
	})
	if err != nil {
		return 0, "", err
	}
	return id, code, nil
}

// EmailCodesSince counts the codes sent to anyone since a time, for the server's daily cap.
func (s *Store) EmailCodesSince(ctx context.Context, since time.Time) (int, error) {
	var n int
	err := s.system().row(ctx, `SELECT count(*) FROM email_codes WHERE created_at > $1`, since).Scan(&n)
	return n, err
}

// DropEmailCode forgets a code whose email could not be sent, so it does not count against the hour.
func (s *Store) DropEmailCode(ctx context.Context, id int64) error {
	_, err := s.system().exec(ctx, `DELETE FROM email_codes WHERE id = $1`, id)
	return err
}

// liveCodesChecked is how many of an email's newest live codes a typed code is checked against, so
// a new code never kills one still on its way, while each guess stays one in a few hundred thousand.
const liveCodesChecked = 3

// UseEmailCode checks code against the newest live codes sent to email for this purpose (and, for
// PurposeAdd, asked for by memberID). A right code works once. Wrong ones count for the email, not
// one code: after maxTries wrong ones in an hour every code for it stops working until the hour has
// passed, however many codes or clients the guesses came from. left is the tries the email still
// has after a wrong one.
func (s *Store) UseEmailCode(ctx context.Context, email, purpose string, memberID int64, code string, now time.Time, maxTries int) (left int, err error) {
	var result error
	err = s.inSystem(ctx, func(tx pgx.Tx) error {
		// Tries at once for one email take turns, so they cannot all slip under the count.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('email_codes:' || $1, 0))`, email); err != nil {
			return err
		}
		var wrong int
		if err := tx.QueryRow(ctx, `SELECT COALESCE(sum(tries), 0) FROM email_codes
WHERE email = $1 AND purpose = $2 AND COALESCE(member_id, 0) = $3 AND created_at > $4`,
			email, purpose, memberID, now.Add(-time.Hour)).Scan(&wrong); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id, code_hash FROM email_codes
WHERE email = $1 AND purpose = $2 AND COALESCE(member_id, 0) = $3 AND used_at IS NULL AND expires_at > $4
ORDER BY id DESC LIMIT $5 FOR UPDATE`, email, purpose, memberID, now, liveCodesChecked)
		if err != nil {
			return err
		}
		var ids []int64
		var hashes []string
		for rows.Next() {
			var id int64
			var hash string
			if err := rows.Scan(&id, &hash); err != nil {
				rows.Close()
				return err
			}
			ids, hashes = append(ids, id), append(hashes, hash)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		switch {
		case len(ids) == 0:
			result = ErrCodeGone
			return nil
		case wrong >= maxTries:
			result = ErrCodeLocked
			return nil
		}
		typed := []byte(EmailCodeHash(email, code))
		for i, hash := range hashes {
			if subtle.ConstantTimeCompare(typed, []byte(hash)) == 1 {
				_, err := tx.Exec(ctx, `UPDATE email_codes SET used_at = $2 WHERE id = $1`, ids[i], now)
				return err
			}
		}
		left = maxTries - wrong - 1
		result = ErrCodeWrong
		if left <= 0 {
			result = ErrCodeLocked
		}
		_, err = tx.Exec(ctx, `UPDATE email_codes SET tries = tries + 1 WHERE id = $1`, ids[0])
		return err
	})
	if err != nil {
		return 0, err
	}
	return left, result
}

// MemberByEmail finds the shop and member a verified email signs in as. Like MemberByPhone it looks
// across shops, so it runs as the system role. Both are nil for an email no member has.
func (s *Store) MemberByEmail(ctx context.Context, email string) (*Shop, *Member, error) {
	var shop *Shop
	var m *Member
	err := s.inSystem(ctx, func(tx pgx.Tx) error {
		var err error
		m, err = scanMember(tx.QueryRow(ctx, `SELECT `+memberCols+` FROM shop_members WHERE email = $1 AND removed_at IS NULL`, email))
		if err != nil || m == nil {
			return err
		}
		shop, err = s.scanShop(tx.QueryRow(ctx, `SELECT `+shopCols+` FROM shops WHERE id = $1`, m.ShopID))
		return err
	})
	return shop, m, err
}

// CreateEmailShop makes a shop for a verified email. It has no WhatsApp yet, so like a shop made on
// the dashboard its number is a web- placeholder; its owner signs in with the email.
func (s *Store) CreateEmailShop(ctx context.Context, email string) (*Shop, *Member, error) {
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		return nil, nil, err
	}
	phone := WebPhonePrefix + hex.EncodeToString(raw)
	var sh *Shop
	var m *Member
	err := s.inSystem(ctx, func(tx pgx.Tx) error {
		var err error
		if sh, err = s.scanShop(tx.QueryRow(ctx, `INSERT INTO shops (phone) VALUES ($1) RETURNING `+shopCols, phone)); err != nil {
			return err
		}
		m, err = scanMember(tx.QueryRow(ctx, `INSERT INTO shop_members (shop_id, phone, role, email) VALUES ($1, $2, 'owner', $3)
RETURNING `+memberCols, sh.ID, phone, email))
		return err
	})
	if uniqueViolation(err) {
		return nil, nil, ErrEmailTaken
	}
	return sh, m, err
}

// SetMemberEmail saves a verified email on the shop's owner. ErrEmailTaken when another current
// member signs in with it; ErrNotFound when memberID is not this shop's current owner. An email
// held only by a shop it made that was never set up, as when the owner tried email sign-in before
// adding it, moves here: the owner proved the inbox is theirs, and that shop has nothing in it.
func (s *Store) SetMemberEmail(ctx context.Context, shopID, memberID int64, email string) error {
	set := func() error {
		return changed(s.shop(shopID).exec(ctx, `UPDATE shop_members SET email = $3
WHERE id = $2 AND shop_id = $1 AND role = 'owner' AND removed_at IS NULL`, shopID, memberID, email))
	}
	err := set()
	if !uniqueViolation(err) {
		return err
	}
	var freed int64
	err = s.inSystem(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE shop_members m SET email = NULL FROM shops s
WHERE m.email = $1 AND m.removed_at IS NULL AND m.role = 'owner' AND m.shop_id = s.id AND s.id <> $2
AND NOT s.onboarded AND NOT s.is_demo AND s.paid_until IS NULL AND left(s.phone, length($3)) = $3
AND NOT EXISTS (SELECT 1 FROM entries e WHERE e.shop_id = s.id)`, email, shopID, WebPhonePrefix)
		freed = tag.RowsAffected()
		return err
	})
	if err != nil {
		return err
	}
	if freed == 0 {
		return ErrEmailTaken
	}
	if err = set(); uniqueViolation(err) {
		return ErrEmailTaken
	}
	return err
}

// MemberEmail is the member's verified email, "" when they have none.
func (s *Store) MemberEmail(ctx context.Context, shopID, memberID int64) (string, error) {
	var email *string
	err := s.shop(shopID).row(ctx, `SELECT email FROM shop_members WHERE id = $2 AND shop_id = $1 AND removed_at IS NULL`, shopID, memberID).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && email == nil) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return *email, nil
}

func uniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
