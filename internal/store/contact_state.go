package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Contact state is what Kaya keeps about a number that writes to her as some shop's customer or
// distributor: the which-shop question she asked it, the shop it picked, and when it was last
// told where its message went. It is about the number across shops, before any one shop is known,
// so it has no shop_id and only the system role can reach it. Every row expires.

// ContactState reads the unexpired value under key for phone into v. found is false when there
// is none.
func (s *Store) ContactState(ctx context.Context, phone, key string, v any) (found bool, err error) {
	var raw []byte
	err = s.system().row(ctx, `SELECT value FROM contact_state WHERE phone = $1 AND key = $2 AND expires_at > now()`, phone, key).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal(raw, v)
}

// SetContactState keeps v under key for phone for ttl, and clears the number's expired rows.
func (s *Store) SetContactState(ctx context.Context, phone, key string, v any, ttl time.Duration) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return s.inSystem(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM contact_state WHERE phone = $1 AND expires_at <= now()`, phone); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
INSERT INTO contact_state (phone, key, value, expires_at) VALUES ($1, $2, $3, now() + make_interval(secs => $4))
ON CONFLICT (phone, key) DO UPDATE SET value = EXCLUDED.value, expires_at = EXCLUDED.expires_at`, phone, key, raw, ttl.Seconds())
		return err
	})
}

// ClaimContactState takes key for phone for ttl unless it is already held, and reports whether
// this call took it. Two messages at once can never both take it.
func (s *Store) ClaimContactState(ctx context.Context, phone, key string, ttl time.Duration) (bool, error) {
	var took bool
	err := s.system().row(ctx, `
INSERT INTO contact_state (phone, key, expires_at) VALUES ($1, $2, now() + make_interval(secs => $3))
ON CONFLICT (phone, key) DO UPDATE SET value = '{}', expires_at = EXCLUDED.expires_at WHERE contact_state.expires_at <= now()
RETURNING TRUE`, phone, key, ttl.Seconds()).Scan(&took)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return took, err
}

// TakeContactState reads the unexpired value under key for phone into v and deletes it, and when
// putKey is set keeps putValue under putKey for ttl, all in one transaction. Of two calls at once
// only one finds the value, so held messages are never handed out twice.
func (s *Store) TakeContactState(ctx context.Context, phone, key string, v any, putKey string, putValue any, ttl time.Duration) (bool, error) {
	var put []byte
	if putKey != "" {
		var err error
		if put, err = json.Marshal(putValue); err != nil {
			return false, err
		}
	}
	var raw []byte
	err := s.inSystem(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `DELETE FROM contact_state WHERE phone = $1 AND key = $2 AND expires_at > now() RETURNING value`, phone, key).Scan(&raw)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if putKey == "" {
			return nil
		}
		_, err = tx.Exec(ctx, `
INSERT INTO contact_state (phone, key, value, expires_at) VALUES ($1, $2, $3, now() + make_interval(secs => $4))
ON CONFLICT (phone, key) DO UPDATE SET value = EXCLUDED.value, expires_at = EXCLUDED.expires_at`, phone, putKey, put, ttl.Seconds())
		return err
	})
	if err != nil || raw == nil {
		return false, err
	}
	return true, json.Unmarshal(raw, v)
}

// DropContactState forgets key for phone.
func (s *Store) DropContactState(ctx context.Context, phone, key string) error {
	_, err := s.system().exec(ctx, `DELETE FROM contact_state WHERE phone = $1 AND key = $2`, phone, key)
	return err
}

// DropExpiredContactState deletes every number's expired rows, so held messages never outlive
// their question.
func (s *Store) DropExpiredContactState(ctx context.Context) (int64, error) {
	tag, err := s.system().exec(ctx, `DELETE FROM contact_state WHERE expires_at <= now()`)
	return tag.RowsAffected(), err
}
