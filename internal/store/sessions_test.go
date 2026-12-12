package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
)

func TestSessionsLiveEndAndExpire(t *testing.T) {
	st := New(dbtest.New(t))
	ctx := context.Background()
	shop, owner := newShop(t, st, "919812345601")
	other, otherOwner := newShop(t, st, "919812345602")
	now := time.Now()

	id, err := st.CreateSession(ctx, shop.ID, owner.ID, "h1", "app", "Pixel 7", now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateSession(ctx, shop.ID, otherOwner.ID, "h2", "web", "", now.Add(time.Hour)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a session for another shop's member: %v", err)
	}
	got, err := st.SessionByToken(ctx, "h1", now, time.Minute, time.Hour)
	if err != nil || got == nil || got.ID != id || got.ShopID != shop.ID || got.MemberID != owner.ID || got.Role != RoleOwner || got.Device != "Pixel 7" {
		t.Fatalf("by token: %+v (err %v)", got, err)
	}
	if got, _ := st.SessionByToken(ctx, "nope", now, time.Minute, time.Hour); got != nil {
		t.Fatalf("an unknown token: %+v", got)
	}
	if got, _ := st.SessionByToken(ctx, "h1", now.Add(2*time.Hour), time.Minute, time.Hour); got != nil {
		t.Fatalf("an expired session: %+v", got)
	}

	later := now.Add(30 * time.Minute)
	got, err = st.SessionByToken(ctx, "h1", later, time.Minute, time.Hour)
	if err != nil || got == nil || !got.ExpiresAt.Equal(later.Add(time.Hour)) {
		t.Fatalf("a used session is kept longer: %+v (err %v)", got, err)
	}
	if got, _ := st.SessionByToken(ctx, "h1", now.Add(80*time.Minute), time.Minute, time.Hour); got == nil {
		t.Fatal("the session ended at its first expiry even though it was used")
	}

	list, err := st.Sessions(ctx, shop.ID, owner.ID, later)
	if err != nil || len(list) != 1 || list[0].ID != id {
		t.Fatalf("sessions: %+v (err %v)", list, err)
	}
	if err := st.EndSession(ctx, other.ID, otherOwner.ID, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another shop ended the session: %v", err)
	}
	if err := st.EndSession(ctx, shop.ID, owner.ID, id); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.SessionByToken(ctx, "h1", later, time.Minute, time.Hour); got != nil {
		t.Fatalf("an ended session: %+v", got)
	}
	if err := st.EndSession(ctx, shop.ID, owner.ID, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ending twice: %v", err)
	}
}

func TestARemovedHelpersSessionsStop(t *testing.T) {
	st := New(dbtest.New(t))
	ctx := context.Background()
	shop, owner := newShop(t, st, "919812345601")
	code, err := st.NewJoinCode(ctx, shop.ID, &owner.ID, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	_, helper, err := st.Join(ctx, "919812345603", code)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if _, err := st.CreateSession(ctx, shop.ID, helper.ID, "hh", "app", "", now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.SessionByToken(ctx, "hh", now, time.Minute, time.Hour); got == nil || got.Role != RoleHelper {
		t.Fatalf("the helper's session: %+v", got)
	}
	if err := st.RemoveMember(ctx, shop.ID, helper.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.SessionByToken(ctx, "hh", now, time.Minute, time.Hour); got != nil {
		t.Fatalf("a removed helper is still signed in: %+v", got)
	}
}
