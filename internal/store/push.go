package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// PushToken is a phone's Firebase token, kept for as long as the session that registered it.
type PushToken struct {
	ID    int64
	Token string
}

// livePushToken is a token whose session is still signed in, by a current member of its shop.
const livePushToken = `JOIN sessions s ON s.id = p.session_id AND s.shop_id = p.shop_id AND s.ended_at IS NULL AND s.expires_at > now()
JOIN shop_members m ON m.id = p.member_id AND m.shop_id = p.shop_id AND m.removed_at IS NULL`

// SavePushToken keeps token for a live session of the shop, replacing the one the session had. A
// phone has one token, so it is taken off the shop's other sessions, and off other shops' sessions
// of another number: a phone signed in by a new number must stop hearing the old one, even when the
// old session was never logged out. The same number keeps it in each shop it runs, so an owner of
// several shops hears each. That is why it runs as the system role.
// ErrNotFound when the session is not live or not in this shop.
func (s *Store) SavePushToken(ctx context.Context, shopID, sessionID int64, token, platform string) error {
	return s.inSystem(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM push_tokens p USING shop_members pm, sessions s, shop_members sm
WHERE p.token = $2 AND p.session_id <> $3 AND pm.id = p.member_id AND s.id = $3 AND sm.id = s.member_id
  AND (p.shop_id = $1 OR pm.phone <> sm.phone)`, shopID, token, sessionID); err != nil {
			return err
		}
		var id int64
		err := tx.QueryRow(ctx, `INSERT INTO push_tokens (session_id, shop_id, member_id, token, platform)
SELECT s.id, s.shop_id, s.member_id, $3, $4 FROM sessions s
JOIN shop_members m ON m.id = s.member_id AND m.shop_id = s.shop_id AND m.removed_at IS NULL
WHERE s.id = $2 AND s.shop_id = $1 AND s.ended_at IS NULL AND s.expires_at > now()
ON CONFLICT (session_id) DO UPDATE SET token = EXCLUDED.token, platform = EXCLUDED.platform, last_seen = now()
RETURNING id`, shopID, sessionID, token, platform).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
}

// DropSessionPushToken forgets the token of one of the shop's sessions.
func (s *Store) DropSessionPushToken(ctx context.Context, shopID, sessionID int64) error {
	_, err := s.shop(shopID).exec(ctx, `DELETE FROM push_tokens WHERE shop_id = $1 AND session_id = $2`, shopID, sessionID)
	return err
}

// DropPushToken forgets a token Firebase no longer knows.
func (s *Store) DropPushToken(ctx context.Context, shopID, id int64) error {
	_, err := s.shop(shopID).exec(ctx, `DELETE FROM push_tokens WHERE shop_id = $1 AND id = $2`, shopID, id)
	return err
}

// PushTokens lists the tokens of the shop's live sessions, only the owner's when ownerOnly.
func (s *Store) PushTokens(ctx context.Context, shopID int64, ownerOnly bool) ([]PushToken, error) {
	return query(ctx, s.shop(shopID), `SELECT p.id, p.token FROM push_tokens p `+livePushToken+`
WHERE p.shop_id = $1 AND (NOT $2 OR m.role = 'owner') ORDER BY p.id`, []any{shopID, ownerOnly}, pgx.RowToStructByPos[PushToken])
}

// DropDeadPushTokens forgets the tokens of sessions that ended, expired or whose member was
// removed, in every shop. Sending already skips them; this keeps the table small.
func (s *Store) DropDeadPushTokens(ctx context.Context, now time.Time) (int64, error) {
	tag, err := s.system().exec(ctx, `DELETE FROM push_tokens p USING sessions s, shop_members m
WHERE s.id = p.session_id AND m.id = p.member_id
  AND (s.ended_at IS NOT NULL OR s.expires_at <= $1 OR m.removed_at IS NOT NULL OR s.shop_id <> p.shop_id OR m.shop_id <> p.shop_id)`, now)
	return tag.RowsAffected(), err
}
