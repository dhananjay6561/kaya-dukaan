package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Session is one signed-in website or app. Only the hash of its token is kept.
type Session struct {
	ID        int64     `json:"id"`
	ShopID    int64     `json:"shop_id"`
	MemberID  int64     `json:"member_id"`
	Role      string    `json:"role"`
	Client    string    `json:"client"`
	Device    string    `json:"device"`
	CreatedAt time.Time `json:"created_at"`
	LastSeen  time.Time `json:"last_seen"`
	ExpiresAt time.Time `json:"expires_at"`
}

const sessionCols = `s.id, s.shop_id, s.member_id, m.role, s.client, s.device, s.created_at, s.last_seen, s.expires_at`

func scanSession(r pgx.Row) (*Session, error) {
	var x Session
	if err := r.Scan(&x.ID, &x.ShopID, &x.MemberID, &x.Role, &x.Client, &x.Device, &x.CreatedAt, &x.LastSeen, &x.ExpiresAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &x, nil
}

// CreateSession keeps a new session for a current member of the shop and returns its id.
func (s *Store) CreateSession(ctx context.Context, shopID, memberID int64, tokenHash, client, device string, expires time.Time) (int64, error) {
	var id int64
	err := s.shop(shopID).row(ctx, `INSERT INTO sessions (shop_id, member_id, token_hash, client, device, expires_at)
SELECT $1, m.id, $3, $4, $5, $6 FROM shop_members m WHERE m.id = $2 AND m.shop_id = $1 AND m.removed_at IS NULL
RETURNING id`, shopID, memberID, tokenHash, client, device, expires).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	return id, err
}

// SessionByToken finds a live session by its token's hash: not ended, not expired, and its member
// still in the shop. The token names no shop, so this lookup runs as the system role. A session last
// seen more than touchEvery ago is marked seen now and kept for another keep. nil when there is none.
func (s *Store) SessionByToken(ctx context.Context, tokenHash string, now time.Time, touchEvery, keep time.Duration) (*Session, error) {
	var x *Session
	err := s.inSystem(ctx, func(tx pgx.Tx) error {
		var err error
		x, err = scanSession(tx.QueryRow(ctx, `SELECT `+sessionCols+` FROM sessions s
JOIN shop_members m ON m.id = s.member_id AND m.shop_id = s.shop_id AND m.removed_at IS NULL
WHERE s.token_hash = $1 AND s.ended_at IS NULL AND s.expires_at > $2`, tokenHash, now))
		if err != nil || x == nil || now.Sub(x.LastSeen) < touchEvery {
			return err
		}
		x.LastSeen, x.ExpiresAt = now, now.Add(keep)
		_, err = tx.Exec(ctx, `UPDATE sessions SET last_seen = $2, expires_at = $3 WHERE id = $1`, x.ID, x.LastSeen, x.ExpiresAt)
		return err
	})
	return x, err
}

// Sessions lists a member's live sessions, the most recently used first.
func (s *Store) Sessions(ctx context.Context, shopID, memberID int64, now time.Time) ([]Session, error) {
	return query(ctx, s.shop(shopID), `SELECT `+sessionCols+` FROM sessions s JOIN shop_members m ON m.id = s.member_id
WHERE s.shop_id = $1 AND s.member_id = $2 AND s.ended_at IS NULL AND s.expires_at > $3
ORDER BY s.last_seen DESC, s.id DESC`, []any{shopID, memberID, now}, func(r pgx.CollectableRow) (Session, error) {
		x, err := scanSession(r)
		if err != nil {
			return Session{}, err
		}
		return *x, nil
	})
}

// ShopSessions lists every live session in a shop, the owner's and the helpers', for the owner.
func (s *Store) ShopSessions(ctx context.Context, shopID int64, now time.Time) ([]Session, error) {
	return query(ctx, s.shop(shopID), `SELECT `+sessionCols+` FROM sessions s
JOIN shop_members m ON m.id = s.member_id AND m.removed_at IS NULL
WHERE s.shop_id = $1 AND s.ended_at IS NULL AND s.expires_at > $2
ORDER BY s.last_seen DESC, s.id DESC`, []any{shopID, now}, func(r pgx.CollectableRow) (Session, error) {
		x, err := scanSession(r)
		if err != nil {
			return Session{}, err
		}
		return *x, nil
	})
}

// EndShopSession signs out any session in a shop, as the owner may. ErrNotFound when it is not in
// this shop or already ended.
func (s *Store) EndShopSession(ctx context.Context, shopID, id int64) error {
	return s.endSession(ctx, shopID, `UPDATE sessions SET ended_at = now()
WHERE id = $2 AND shop_id = $1 AND ended_at IS NULL RETURNING id`, shopID, id)
}

// EndSession signs out one of a member's sessions. ErrNotFound when it is not theirs or already ended.
func (s *Store) EndSession(ctx context.Context, shopID, memberID, id int64) error {
	return s.endSession(ctx, shopID, `UPDATE sessions SET ended_at = now()
WHERE id = $3 AND shop_id = $1 AND member_id = $2 AND ended_at IS NULL RETURNING id`, shopID, memberID, id)
}

// endSession ends the session the update returns, and forgets its phone's push token with it, so a
// signed-out phone hears nothing more from the shop.
func (s *Store) endSession(ctx context.Context, shopID int64, update string, args ...any) error {
	return s.inShop(ctx, shopID, func(tx pgx.Tx) error {
		var id int64
		if err := tx.QueryRow(ctx, update, args...).Scan(&id); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM push_tokens WHERE shop_id = $1 AND session_id = $2`, shopID, id)
		return err
	})
}
