package store

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
)

func pushTokens(t *testing.T, st *Store, shopID int64, ownerOnly bool) []string {
	t.Helper()
	list, err := st.PushTokens(context.Background(), shopID, ownerOnly)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, p := range list {
		out = append(out, p.Token)
	}
	return out
}

// storedPushTokens is every token row, live or not, as the system role sees them.
func storedPushTokens(t *testing.T, st *Store) []string {
	t.Helper()
	list, err := query(context.Background(), st.system(), `SELECT token FROM push_tokens ORDER BY token`, nil, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func session(t *testing.T, st *Store, shopID, memberID int64, hash string) int64 {
	t.Helper()
	id, err := st.CreateSession(context.Background(), shopID, memberID, hash, "app", "", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func joinHelper(t *testing.T, st *Store, shopID, ownerID int64, phone string) *Member {
	t.Helper()
	ctx := context.Background()
	code, err := st.NewJoinCode(ctx, shopID, &ownerID, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	_, m, err := st.Join(ctx, phone, code)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestPushTokensBelongToTheirSession(t *testing.T) {
	st := New(dbtest.New(t))
	ctx := context.Background()
	shop, owner := newShop(t, st, "919812345601")
	helper := joinHelper(t, st, shop.ID, owner.ID, "919812345603")
	mine := session(t, st, shop.ID, owner.ID, "h1")
	theirs := session(t, st, shop.ID, helper.ID, "h2")

	if err := st.SavePushToken(ctx, shop.ID, mine, "owner-phone", "android"); err != nil {
		t.Fatal(err)
	}
	if err := st.SavePushToken(ctx, shop.ID, theirs, "helper-phone", "android"); err != nil {
		t.Fatal(err)
	}
	if got := pushTokens(t, st, shop.ID, true); !slices.Equal(got, []string{"owner-phone"}) {
		t.Fatalf("the owner's tokens: %v", got)
	}
	if got := pushTokens(t, st, shop.ID, false); !slices.Equal(got, []string{"owner-phone", "helper-phone"}) {
		t.Fatalf("every member's tokens: %v", got)
	}

	if err := st.SavePushToken(ctx, shop.ID, mine, "owner-phone-new", "android"); err != nil {
		t.Fatal(err)
	}
	if got := pushTokens(t, st, shop.ID, true); !slices.Equal(got, []string{"owner-phone-new"}) {
		t.Fatalf("a refreshed token replaces the session's old one: %v", got)
	}

	if err := st.DropSessionPushToken(ctx, shop.ID, mine); err != nil {
		t.Fatal(err)
	}
	if got := pushTokens(t, st, shop.ID, true); len(got) != 0 {
		t.Fatalf("unregistered, still: %v", got)
	}
	if err := st.SavePushToken(ctx, shop.ID, mine, "owner-phone", "ios"); err == nil {
		t.Fatal("a platform other than android was kept")
	}
}

func TestAShopCannotSaveATokenForAnotherShopsSession(t *testing.T) {
	st := New(dbtest.New(t))
	ctx := context.Background()
	shop, owner := newShop(t, st, "919812345601")
	other, otherOwner := newShop(t, st, "919812345602")
	theirs := session(t, st, other.ID, otherOwner.ID, "h2")
	session(t, st, shop.ID, owner.ID, "h1")

	if err := st.SavePushToken(ctx, shop.ID, theirs, "stolen", "android"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("saved under another shop's session: %v", err)
	}
	if got := storedPushTokens(t, st); len(got) != 0 {
		t.Fatalf("tokens kept: %v", got)
	}
	if err := st.SavePushToken(ctx, other.ID, theirs, "their-phone", "android"); err != nil {
		t.Fatal(err)
	}
	if got := pushTokens(t, st, shop.ID, false); len(got) != 0 {
		t.Fatalf("shop sees another shop's tokens: %v", got)
	}
	list, _ := st.PushTokens(ctx, other.ID, true)
	if err := st.DropPushToken(ctx, shop.ID, list[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := st.DropSessionPushToken(ctx, shop.ID, theirs); err != nil {
		t.Fatal(err)
	}
	if got := pushTokens(t, st, other.ID, true); !slices.Equal(got, []string{"their-phone"}) {
		t.Fatalf("another shop dropped the token: %v", got)
	}
}

func TestAPhoneSignedInByANewNumberStopsHearingTheOldShop(t *testing.T) {
	st := New(dbtest.New(t))
	ctx := context.Background()
	shop, owner := newShop(t, st, "919812345601")
	other, otherOwner := newShop(t, st, "919812345602")
	old := session(t, st, shop.ID, owner.ID, "h1")
	now := session(t, st, other.ID, otherOwner.ID, "h2")
	if err := st.SavePushToken(ctx, shop.ID, old, "one-phone", "android"); err != nil {
		t.Fatal(err)
	}
	if err := st.SavePushToken(ctx, other.ID, now, "one-phone", "android"); err != nil {
		t.Fatal(err)
	}
	if got := pushTokens(t, st, shop.ID, false); len(got) != 0 {
		t.Fatalf("the old shop still reaches the phone, though it was never logged out: %v", got)
	}
	if got := pushTokens(t, st, other.ID, false); !slices.Equal(got, []string{"one-phone"}) {
		t.Fatalf("the new shop: %v", got)
	}

	again := session(t, st, other.ID, otherOwner.ID, "h3")
	if err := st.SavePushToken(ctx, other.ID, again, "one-phone", "android"); err != nil {
		t.Fatal(err)
	}
	if list, err := st.PushTokens(ctx, other.ID, true); err != nil || len(list) != 1 {
		t.Fatalf("a phone signed in again to the same shop is told twice: %v %v", list, err)
	}
}

func TestAPhoneHearsEachShopItsNumberRuns(t *testing.T) {
	pool := dbtest.New(t)
	st := New(pool)
	ctx := context.Background()
	shop, owner := newShop(t, st, "919812345601")
	other, otherOwner := newShop(t, st, "919812345602")
	// One number owning several shops.
	if _, err := st.system().exec(ctx, `UPDATE shop_members SET phone = $2 WHERE id = $1`, otherOwner.ID, owner.Phone); err != nil {
		t.Fatal(err)
	}
	first := session(t, st, shop.ID, owner.ID, "h1")
	second := session(t, st, other.ID, otherOwner.ID, "h2")
	if err := st.SavePushToken(ctx, shop.ID, first, "one-phone", "android"); err != nil {
		t.Fatal(err)
	}
	if err := st.SavePushToken(ctx, other.ID, second, "one-phone", "android"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{shop.ID, other.ID} {
		if got := pushTokens(t, st, id, true); !slices.Equal(got, []string{"one-phone"}) {
			t.Fatalf("shop %d reaches %v, want the phone of the number that runs it", id, got)
		}
	}
	if err := st.EndSession(ctx, shop.ID, owner.ID, first); err != nil {
		t.Fatal(err)
	}
	if got := pushTokens(t, st, shop.ID, true); len(got) != 0 {
		t.Fatalf("signed out of the shop and it still reaches the phone: %v", got)
	}
	if got := pushTokens(t, st, other.ID, true); !slices.Equal(got, []string{"one-phone"}) {
		t.Fatalf("signing out of one shop stopped the other: %v", got)
	}
}

func TestPushTokensGoWhenTheSessionEnds(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		end  func(t *testing.T, st *Store, shop *Shop, helper *Member, sid int64) error
	}{
		{"logout", func(_ *testing.T, st *Store, shop *Shop, helper *Member, sid int64) error {
			return st.EndSession(ctx, shop.ID, helper.ID, sid)
		}},
		{"signed out by the owner", func(_ *testing.T, st *Store, shop *Shop, _ *Member, sid int64) error {
			return st.EndShopSession(ctx, shop.ID, sid)
		}},
		{"helper removed", func(_ *testing.T, st *Store, shop *Shop, helper *Member, _ int64) error {
			return st.RemoveMember(ctx, shop.ID, helper.ID)
		}},
		{"helper made this shop's owner", func(_ *testing.T, st *Store, shop *Shop, helper *Member, _ int64) error {
			return st.AttachPhone(ctx, shop.ID, helper.Phone)
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := New(dbtest.New(t))
			shop, owner := newShop(t, st, "919812345601")
			helper := joinHelper(t, st, shop.ID, owner.ID, "919812345603")
			keep := session(t, st, shop.ID, owner.ID, "h1")
			sid := session(t, st, shop.ID, helper.ID, "h2")
			if err := st.SavePushToken(ctx, shop.ID, keep, "owner-phone", "android"); err != nil {
				t.Fatal(err)
			}
			if err := st.SavePushToken(ctx, shop.ID, sid, "helper-phone", "android"); err != nil {
				t.Fatal(err)
			}
			if err := c.end(t, st, shop, helper, sid); err != nil {
				t.Fatal(err)
			}
			if got := storedPushTokens(t, st); !slices.Equal(got, []string{"owner-phone"}) {
				t.Fatalf("tokens left: %v", got)
			}
			if err := st.SavePushToken(ctx, shop.ID, sid, "helper-phone", "android"); !errors.Is(err, ErrNotFound) {
				t.Fatalf("a token saved for an ended session: %v", err)
			}
		})
	}
}

func TestAnExpiredSessionsTokenIsNeverUsedAndIsSweptAway(t *testing.T) {
	st := New(dbtest.New(t))
	ctx := context.Background()
	shop, owner := newShop(t, st, "919812345601")
	other, otherOwner := newShop(t, st, "919812345602")
	sid := session(t, st, shop.ID, owner.ID, "h1")
	live := session(t, st, other.ID, otherOwner.ID, "h2")
	if err := st.SavePushToken(ctx, shop.ID, sid, "old-phone", "android"); err != nil {
		t.Fatal(err)
	}
	if err := st.SavePushToken(ctx, other.ID, live, "live-phone", "android"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.system().exec(ctx, `UPDATE sessions SET expires_at = now() - interval '1 minute' WHERE id = $1`, sid); err != nil {
		t.Fatal(err)
	}
	if got := pushTokens(t, st, shop.ID, true); len(got) != 0 {
		t.Fatalf("an expired session's token is used: %v", got)
	}
	n, err := st.DropDeadPushTokens(ctx, time.Now())
	if err != nil || n != 1 {
		t.Fatalf("swept %d (err %v)", n, err)
	}
	if got := storedPushTokens(t, st); !slices.Equal(got, []string{"live-phone"}) {
		t.Fatalf("tokens left: %v", got)
	}
}

func TestARemovedMembersTokenIsNeverUsedEvenIfLeftBehind(t *testing.T) {
	st := New(dbtest.New(t))
	ctx := context.Background()
	shop, owner := newShop(t, st, "919812345601")
	helper := joinHelper(t, st, shop.ID, owner.ID, "919812345603")
	sid := session(t, st, shop.ID, helper.ID, "h1")
	if err := st.SavePushToken(ctx, shop.ID, sid, "helper-phone", "android"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.system().exec(ctx, `UPDATE shop_members SET removed_at = now() WHERE id = $1`, helper.ID); err != nil {
		t.Fatal(err)
	}
	if got := storedPushTokens(t, st); !slices.Equal(got, []string{"helper-phone"}) {
		t.Fatalf("the row should still be there for this test: %v", got)
	}
	if got := pushTokens(t, st, shop.ID, false); len(got) != 0 {
		t.Fatalf("a removed helper's phone is still told: %v", got)
	}
}
