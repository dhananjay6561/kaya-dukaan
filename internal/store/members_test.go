package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
)

func TestMaskPhone(t *testing.T) {
	for in, want := range map[string]string{
		"919812345612":     "98xxxx12",
		"9812345612":       "98xxxx12",
		"+91 98123 45612":  "98xxxx12",
		"12345":            "",
		"web-abc123":       "",
		"web-1a2b3c4d5e6f": "",
	} {
		if got := MaskPhone(in); got != want {
			t.Errorf("MaskPhone(%q) = %q, want %q", in, got, want)
		}
	}
}

func newShop(t *testing.T, st *Store, phone string) (*Shop, *Member) {
	t.Helper()
	ctx := context.Background()
	sh, err := st.CreateShop(ctx, phone)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := st.Owner(ctx, sh.ID)
	if err != nil || owner == nil || owner.Phone != phone || owner.Role != RoleOwner {
		t.Fatalf("owner of a new shop: %+v (err %v)", owner, err)
	}
	return sh, owner
}

func TestAJoinCodeAddsOneHelper(t *testing.T) {
	ctx := context.Background()
	st := New(dbtest.New(t))
	shop, owner := newShop(t, st, "919800000001")
	other, _ := newShop(t, st, "919800000002")
	if err := st.FinishOnboarding(ctx, other.ID, "Balaji Stores", "", "hi"); err != nil {
		t.Fatal(err)
	}

	code, err := st.NewJoinCode(ctx, shop.ID, &owner.ID, 10*time.Minute)
	if err != nil || len(code) != 6 {
		t.Fatalf("code %q, err %v", code, err)
	}
	wrong := "000000"
	if code == wrong {
		wrong = "000001"
	}
	if _, _, err := st.Join(ctx, "919800000010", wrong); !errors.Is(err, ErrBadCode) {
		t.Fatalf("a wrong code: %v", err)
	}
	if _, _, err := st.Join(ctx, "919800000002", code); !errors.Is(err, ErrPhoneTaken) {
		t.Fatalf("another shop's owner used the code: %v", err)
	}
	got, helper, err := st.Join(ctx, "919800000010", code)
	if err != nil {
		t.Fatalf("the code did not work for the right phone after a refused one: %v", err)
	}
	if got.ID != shop.ID || helper.Role != RoleHelper || helper.ShopID != shop.ID || helper.AddedBy == nil || *helper.AddedBy != owner.ID {
		t.Fatalf("joined %d as %+v, want a helper of %d added by %d", got.ID, helper, shop.ID, owner.ID)
	}
	if _, _, err := st.Join(ctx, "919800000011", code); !errors.Is(err, ErrBadCode) {
		t.Fatalf("a used code worked again: %v", err)
	}
	s, m, err := st.MemberByPhone(ctx, "919800000010")
	if err != nil || s == nil || s.ID != shop.ID || m.ID != helper.ID {
		t.Fatalf("the helper's number finds shop %+v as %+v (err %v)", s, m, err)
	}
	members, err := st.Members(ctx, shop.ID)
	if err != nil || len(members) != 2 || members[0].Role != RoleOwner || members[1].ID != helper.ID {
		t.Fatalf("members %+v (err %v)", members, err)
	}
	if list, err := st.Members(ctx, other.ID); err != nil || len(list) != 1 {
		t.Fatalf("the other shop's members: %+v (err %v)", list, err)
	}
}

func TestAJoinCodeExpiresAndIsReplaced(t *testing.T) {
	ctx := context.Background()
	st := New(dbtest.New(t))
	shop, owner := newShop(t, st, "919800000001")
	old, err := st.NewJoinCode(ctx, shop.ID, &owner.ID, 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	code, err := st.NewJoinCode(ctx, shop.ID, &owner.ID, 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if old != code {
		if _, _, err := st.Join(ctx, "919800000010", old); !errors.Is(err, ErrBadCode) {
			t.Fatalf("the replaced code still works: %v", err)
		}
	}
	if _, err := st.system().exec(ctx, `UPDATE join_codes SET expires_at = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.Join(ctx, "919800000010", code); !errors.Is(err, ErrBadCode) {
		t.Fatalf("an expired code: %v", err)
	}
	var n int
	if err := st.system().row(ctx, `SELECT count(*) FROM join_codes WHERE shop_id = $1`, shop.ID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("%d codes for the shop, want its one (err %v)", n, err)
	}
}

func TestRemovingAHelperFreesTheNumber(t *testing.T) {
	ctx := context.Background()
	st := New(dbtest.New(t))
	shop, owner := newShop(t, st, "919800000001")
	other, otherOwner := newShop(t, st, "919800000002")
	code, err := st.NewJoinCode(ctx, shop.ID, &owner.ID, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	_, helper, err := st.Join(ctx, "919800000010", code)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddEntry(ctx, shop.ID, mustCustomer(t, st, shop.ID), "credit", 50, "", "", nil, "whatsapp", &helper.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.RemoveMember(ctx, other.ID, helper.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another shop removed the helper: %v", err)
	}
	if err := st.RemoveMember(ctx, shop.ID, owner.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the owner was removed: %v", err)
	}
	if err := st.RemoveMember(ctx, other.ID, otherOwner.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the other owner was removed: %v", err)
	}
	if err := st.RemoveMember(ctx, shop.ID, helper.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.RemoveMember(ctx, shop.ID, helper.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("removed twice: %v", err)
	}
	if s, m, err := st.MemberByPhone(ctx, "919800000010"); err != nil || s != nil || m != nil {
		t.Fatalf("a removed helper's number still finds %+v as %+v (err %v)", s, m, err)
	}
	entries, err := st.Entries(ctx, shop.ID, 5)
	if err != nil || len(entries) != 1 || entries[0].WrittenBy == nil || entries[0].WrittenBy.MemberID != helper.ID ||
		entries[0].WrittenBy.Role != RoleHelper || entries[0].WrittenBy.Phone != "98xxxx10" {
		t.Fatalf("the removed helper's entry: %+v (err %v)", entries, err)
	}
	again, err := st.CreateShop(ctx, "919800000010")
	if err != nil {
		t.Fatalf("the freed number could not start its own shop: %v", err)
	}
	if s, m, err := st.MemberByPhone(ctx, "919800000010"); err != nil || s.ID != again.ID || !m.IsOwner() {
		t.Fatalf("the freed number finds %+v as %+v (err %v)", s, m, err)
	}
}

func mustCustomer(t *testing.T, st *Store, shopID int64) int64 {
	t.Helper()
	id, err := st.CreateCustomer(context.Background(), shopID, "Ramesh", []string{"ramesh"})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestTheAppRoleCannotAddOrChangeMembers(t *testing.T) {
	ctx := context.Background()
	st := New(dbtest.New(t))
	shop, owner := newShop(t, st, "919800000001")
	for _, sql := range []string{
		`INSERT INTO shop_members (shop_id, phone, role) VALUES ($1, '919800000099', 'helper')`,
		`UPDATE shop_members SET role = 'helper' WHERE shop_id = $1`,
		`UPDATE shop_members SET phone = '919800000099' WHERE shop_id = $1`,
		`UPDATE shop_members SET shop_id = shop_id WHERE shop_id = $1`,
		`DELETE FROM shop_members WHERE shop_id = $1`,
	} {
		if _, err := st.shop(shop.ID).exec(ctx, sql, shop.ID); !rlsDenied(err) {
			t.Errorf("the app role ran %s: %v", sql, err)
		}
	}
	if m, err := st.Owner(ctx, shop.ID); err != nil || m == nil || m.ID != owner.ID || m.Phone != owner.Phone {
		t.Fatalf("owner after the refused writes: %+v (err %v)", m, err)
	}
}

func TestAttachPhoneTakesTheNumberFromWhoeverHadIt(t *testing.T) {
	ctx := context.Background()
	st := New(dbtest.New(t))
	shop, owner := newShop(t, st, "919800000001")
	demo, _ := newShop(t, st, "919800000002")
	code, err := st.NewJoinCode(ctx, shop.ID, &owner.ID, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.Join(ctx, "919800000010", code); err != nil {
		t.Fatal(err)
	}
	if err := st.AttachPhone(ctx, demo.ID, "919800000010"); err != nil {
		t.Fatal(err)
	}
	s, m, err := st.MemberByPhone(ctx, "919800000010")
	if err != nil || s.ID != demo.ID || !m.IsOwner() || s.Phone != "919800000010" {
		t.Fatalf("the attached number finds %+v as %+v (err %v)", s, m, err)
	}
	if s, _, _ := st.MemberByPhone(ctx, "919800000002"); s != nil {
		t.Fatalf("the demo's old number still finds shop %d", s.ID)
	}
	if list, err := st.Members(ctx, shop.ID); err != nil || len(list) != 1 {
		t.Fatalf("the helper was not taken off its old shop: %+v (err %v)", list, err)
	}
	if err := st.AttachPhone(ctx, demo.ID, "919800000010"); err != nil {
		t.Fatal(err)
	}
	if list, err := st.Members(ctx, demo.ID); err != nil || len(list) != 1 || list[0].Phone != "919800000010" {
		t.Fatalf("attaching twice: %+v (err %v)", list, err)
	}
}

func TestAHelperUndoesOnlyTheirOwnEntries(t *testing.T) {
	ctx := context.Background()
	st := New(dbtest.New(t))
	shop, owner := newShop(t, st, "919800000001")
	code, err := st.NewJoinCode(ctx, shop.ID, &owner.ID, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	_, helper, err := st.Join(ctx, "919800000010", code)
	if err != nil {
		t.Fatal(err)
	}
	cust := mustCustomer(t, st, shop.ID)
	write := func(by *int64, amount int64) {
		t.Helper()
		id, err := st.AddEntry(ctx, shop.ID, cust, "credit", amount, "", "", nil, "whatsapp", by)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.RecordAction(ctx, shop.ID, "entry", "entry", "entries", id, by); err != nil {
			t.Fatal(err)
		}
	}
	write(&helper.ID, 10)
	write(&owner.ID, 20)
	a, err := st.UndoLast(ctx, shop.ID, time.Minute, UndoScope{By: &helper.ID})
	if err != nil {
		t.Fatal(err)
	}
	if a.MemberID == nil || *a.MemberID != helper.ID {
		t.Fatalf("the helper undid %+v", a)
	}
	if _, err := st.UndoLast(ctx, shop.ID, time.Minute, UndoScope{By: &helper.ID}); !errors.Is(err, ErrNotYours) {
		t.Fatalf("the helper's undo with only the owner's entry left: %v", err)
	}
	if a, err := st.UndoLast(ctx, shop.ID, time.Minute, UndoScope{}); err != nil || *a.MemberID != owner.ID {
		t.Fatalf("the owner's undo: %+v (err %v)", a, err)
	}
	if _, err := st.UndoLast(ctx, shop.ID, time.Minute, UndoScope{By: &helper.ID}); !errors.Is(err, ErrNothingToUndo) {
		t.Fatalf("nothing left: %v", err)
	}
}

func TestAPendingQuestionIsAnsweredByWhoItWasAsked(t *testing.T) {
	owner, helper, other := &Member{ID: 1, Role: RoleOwner}, &Member{ID: 2, Role: RoleHelper}, &Member{ID: 3, Role: RoleHelper}
	asked := func(id int64) *Pending { return &Pending{MemberID: &id} }
	for _, c := range []struct {
		p    *Pending
		m    *Member
		want bool
	}{
		{&Pending{}, nil, true},
		{&Pending{}, owner, true},
		{&Pending{}, helper, false},
		{asked(2), helper, true},
		{asked(2), other, false},
		{asked(2), owner, false},
		{asked(1), owner, true},
		{asked(1), nil, false},
	} {
		if got := c.p.For(c.m); got != c.want {
			t.Errorf("pending for %v answered by %+v: %v, want %v", c.p.MemberID, c.m, got, c.want)
		}
	}
}

func TestJoiningNeverDeletesASetUpOrPaidShop(t *testing.T) {
	ctx := context.Background()
	st := New(dbtest.New(t))
	shop, owner := newShop(t, st, "919800000001")
	started, _ := newShop(t, st, "919800000010")
	paid, _ := newShop(t, st, "919800000011")
	if err := st.MarkPaid(ctx, paid.ID, time.Hour); err != nil {
		t.Fatal(err)
	}
	set, _ := newShop(t, st, "919800000012")
	if err := st.FinishOnboarding(ctx, set.ID, "Verma General Store", "", "hi"); err != nil {
		t.Fatal(err)
	}
	for _, phone := range []string{"919800000011", "919800000012"} {
		code, err := st.NewJoinCode(ctx, shop.ID, &owner.ID, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := st.Join(ctx, phone, code); !errors.Is(err, ErrPhoneTaken) {
			t.Fatalf("%s joined past its own shop: %v", phone, err)
		}
	}
	code, err := st.NewJoinCode(ctx, shop.ID, &owner.ID, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, m, err := st.Join(ctx, "919800000010", code); err != nil || m.ShopID != shop.ID {
		t.Fatalf("the number that only started a shop could not join: %+v (err %v)", m, err)
	}
	for id, want := range map[int64]bool{started.ID: false, paid.ID: true, set.ID: true} {
		if sh, err := st.Shop(ctx, id); err != nil || (sh != nil) != want {
			t.Fatalf("shop %d kept %v, want %v (err %v)", id, sh != nil, want, err)
		}
	}
}
