package store

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
)

const (
	codeLife  = 10 * time.Minute
	codeTries = 5
	perHour   = 3
)

func TestAnEmailCodeIsKeptHashedAndWorksOnce(t *testing.T) {
	pool := dbtest.New(t)
	st := New(pool)
	ctx := context.Background()
	now := time.Now()
	id, code, err := st.NewEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, now, codeLife, perHour)
	if err != nil || len(code) != 6 || strings.Trim(code, "0123456789") != "" {
		t.Fatalf("new code %q (err %v)", code, err)
	}
	var hash string
	if err := pool.QueryRow(ctx, `SELECT code_hash FROM email_codes WHERE id = $1`, id).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if hash != EmailCodeHash("ramesh@example.com", code) || strings.Contains(hash, code) {
		t.Fatalf("kept %q for code %s", hash, code)
	}
	if EmailCodeHash("suresh@example.com", code) == hash {
		t.Fatal("the same code for another email has the same hash")
	}
	if _, err := st.UseEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, code, now.Add(time.Minute), codeTries); err != nil {
		t.Fatalf("the right code: %v", err)
	}
	if _, err := st.UseEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, code, now.Add(time.Minute), codeTries); !errors.Is(err, ErrCodeGone) {
		t.Fatalf("the same code again: %v", err)
	}
	if _, err := st.UseEmailCode(ctx, "nobody@example.com", PurposeLogin, 0, code, now, codeTries); !errors.Is(err, ErrCodeGone) {
		t.Fatalf("an email that was sent no code: %v", err)
	}
}

func TestAnEmailCodeExpiresAfterTenMinutes(t *testing.T) {
	st := New(dbtest.New(t))
	ctx := context.Background()
	now := time.Now()
	_, code, err := st.NewEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, now, codeLife, perHour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UseEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, code, now.Add(codeLife), codeTries); !errors.Is(err, ErrCodeGone) {
		t.Fatalf("at ten minutes: %v", err)
	}
	if _, err := st.UseEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, code, now.Add(codeLife-time.Second), codeTries); err != nil {
		t.Fatalf("just before ten minutes: %v", err)
	}
}

func TestFiveWrongEmailCodesLockIt(t *testing.T) {
	st := New(dbtest.New(t))
	ctx := context.Background()
	now := time.Now()
	_, code, err := st.NewEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, now, codeLife, perHour)
	if err != nil {
		t.Fatal(err)
	}
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	for i := 1; i < codeTries; i++ {
		left, err := st.UseEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, wrong, now, codeTries)
		if !errors.Is(err, ErrCodeWrong) || left != codeTries-i {
			t.Fatalf("wrong try %d: left %d, %v", i, left, err)
		}
	}
	if _, err := st.UseEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, wrong, now, codeTries); !errors.Is(err, ErrCodeLocked) {
		t.Fatalf("the fifth wrong try: %v", err)
	}
	if _, err := st.UseEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, code, now, codeTries); !errors.Is(err, ErrCodeLocked) {
		t.Fatalf("the right code after five wrong ones: %v", err)
	}
}

func TestAskingForANewEmailCodeKeepsTheOlderOneWorking(t *testing.T) {
	st := New(dbtest.New(t))
	ctx := context.Background()
	now := time.Now()
	_, first, err := st.NewEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, now, codeLife, perHour)
	if err != nil {
		t.Fatal(err)
	}
	_, second, err := st.NewEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, now.Add(time.Second), codeLife, perHour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UseEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, first, now.Add(time.Minute), codeTries); err != nil {
		t.Fatalf("the older code: %v", err)
	}
	if first == second {
		return
	}
	if _, err := st.UseEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, second, now.Add(time.Minute), codeTries); err != nil {
		t.Fatalf("the newer code: %v", err)
	}
}

func TestWrongEmailCodesCountForTheEmailNotOneCode(t *testing.T) {
	st := New(dbtest.New(t))
	ctx := context.Background()
	now := time.Now()
	_, first, err := st.NewEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, now, codeLife, 10)
	if err != nil {
		t.Fatal(err)
	}
	wrong := "000000"
	for i := 1; i < codeTries; i++ {
		if left, err := st.UseEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, wrong, now.Add(time.Minute), codeTries); !errors.Is(err, ErrCodeWrong) || left != codeTries-i {
			if first == wrong {
				return
			}
			t.Fatalf("wrong try %d: left %d, %v", i, left, err)
		}
	}
	_, second, err := st.NewEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, now.Add(2*time.Minute), codeLife, 10)
	if err != nil {
		t.Fatal(err)
	}
	if second == wrong {
		return
	}
	if _, err := st.UseEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, wrong, now.Add(3*time.Minute), codeTries); !errors.Is(err, ErrCodeLocked) {
		t.Fatalf("a new code gave the email more tries: %v", err)
	}
	if _, err := st.UseEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, second, now.Add(3*time.Minute), codeTries); !errors.Is(err, ErrCodeLocked) {
		t.Fatalf("the new code after the email's tries ran out: %v", err)
	}
}

func TestOnlyTheNewestThreeEmailCodesWork(t *testing.T) {
	st := New(dbtest.New(t))
	ctx := context.Background()
	now := time.Now()
	var codes []string
	for i := range liveCodesChecked + 1 {
		_, code, err := st.NewEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, now.Add(time.Duration(i)*time.Second), codeLife, 10)
		if err != nil {
			t.Fatal(err)
		}
		codes = append(codes, code)
	}
	for _, c := range codes[1:] {
		if c == codes[0] {
			return
		}
	}
	if _, err := st.UseEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, codes[0], now.Add(time.Minute), codeTries); !errors.Is(err, ErrCodeWrong) {
		t.Fatalf("the fourth newest code: %v", err)
	}
	if _, err := st.UseEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, codes[1], now.Add(time.Minute), codeTries); err != nil {
		t.Fatalf("the third newest code: %v", err)
	}
}

func TestThreeEmailCodesAnHour(t *testing.T) {
	st := New(dbtest.New(t))
	ctx := context.Background()
	now := time.Now()
	for i := range perHour {
		if _, _, err := st.NewEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, now.Add(time.Duration(i)*time.Minute), codeLife, perHour); err != nil {
			t.Fatalf("code %d: %v", i+1, err)
		}
	}
	if _, _, err := st.NewEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, now.Add(5*time.Minute), codeLife, perHour); !errors.Is(err, ErrTooManyCodes) {
		t.Fatalf("a fourth code in the hour: %v", err)
	}
	if _, _, err := st.NewEmailCode(ctx, "suresh@example.com", PurposeLogin, 0, now.Add(5*time.Minute), codeLife, perHour); err != nil {
		t.Fatalf("another email: %v", err)
	}
	if _, _, err := st.NewEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, now.Add(61*time.Minute), codeLife, perHour); err != nil {
		t.Fatalf("after the first one is an hour old: %v", err)
	}
}

func TestEmailCodesAskedForAtOnceKeepTheLimit(t *testing.T) {
	st := New(dbtest.New(t))
	ctx := context.Background()
	now := time.Now()
	var wg sync.WaitGroup
	var mu sync.Mutex
	made := 0
	for range 10 {
		wg.Go(func() {
			if _, _, err := st.NewEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, now, codeLife, perHour); err == nil {
				mu.Lock()
				made++
				mu.Unlock()
			} else if !errors.Is(err, ErrTooManyCodes) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if made != perHour {
		t.Fatalf("10 at once made %d codes", made)
	}
}

func TestAnUnsentEmailCodeDoesNotCount(t *testing.T) {
	st := New(dbtest.New(t))
	ctx := context.Background()
	now := time.Now()
	for range perHour {
		id, _, err := st.NewEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, now, codeLife, perHour)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.DropEmailCode(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := st.NewEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, now, codeLife, perHour); err != nil {
		t.Fatalf("after dropped codes: %v", err)
	}
}

func TestAnAddEmailCodeIsOnlyForTheOwnerWhoAsked(t *testing.T) {
	st := New(dbtest.New(t))
	ctx := context.Background()
	now := time.Now()
	_, a := newShop(t, st, "919812345611")
	_, b := newShop(t, st, "919812345612")
	_, code, err := st.NewEmailCode(ctx, "ramesh@example.com", PurposeAdd, a.ID, now, codeLife, perHour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UseEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, code, now, codeTries); !errors.Is(err, ErrCodeGone) {
		t.Fatalf("an add code used to sign in: %v", err)
	}
	if _, err := st.UseEmailCode(ctx, "ramesh@example.com", PurposeAdd, b.ID, code, now, codeTries); !errors.Is(err, ErrCodeGone) {
		t.Fatalf("an add code used by another owner: %v", err)
	}
	if _, err := st.UseEmailCode(ctx, "ramesh@example.com", PurposeAdd, a.ID, code, now, codeTries); err != nil {
		t.Fatalf("the owner who asked: %v", err)
	}
}

func TestAShopMadeByEmailAndAnAddedEmail(t *testing.T) {
	st := New(dbtest.New(t))
	ctx := context.Background()
	shop, owner, err := st.CreateEmailShop(ctx, "ramesh@example.com")
	if err != nil || !IsWebPhone(shop.Phone) || owner.Role != RoleOwner || owner.ShopID != shop.ID || owner.Phone != shop.Phone {
		t.Fatalf("email shop %+v owner %+v (err %v)", shop, owner, err)
	}
	if _, _, err := st.CreateEmailShop(ctx, "ramesh@example.com"); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("a second shop for the same email: %v", err)
	}
	found, m, err := st.MemberByEmail(ctx, "ramesh@example.com")
	if err != nil || found == nil || found.ID != shop.ID || m.ID != owner.ID {
		t.Fatalf("by email: %+v %+v (err %v)", found, m, err)
	}
	if found, m, err := st.MemberByEmail(ctx, "nobody@example.com"); found != nil || m != nil || err != nil {
		t.Fatalf("an unknown email: %+v %+v (err %v)", found, m, err)
	}

	if err := st.FinishOnboarding(ctx, shop.ID, "Verma Store", "Ramesh", "hi"); err != nil {
		t.Fatal(err)
	}
	other, otherOwner := newShop(t, st, "919812345621")
	if err := st.SetMemberEmail(ctx, other.ID, otherOwner.ID, "ramesh@example.com"); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("another shop's email: %v", err)
	}
	if err := st.SetMemberEmail(ctx, shop.ID, otherOwner.ID, "suresh@example.com"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a member of another shop: %v", err)
	}
	code, err := st.NewJoinCode(ctx, other.ID, &otherOwner.ID, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	_, helper, err := st.Join(ctx, "919812345622", code)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetMemberEmail(ctx, other.ID, helper.ID, "suresh@example.com"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a helper's email: %v", err)
	}
	if err := st.SetMemberEmail(ctx, other.ID, otherOwner.ID, "suresh@example.com"); err != nil {
		t.Fatal(err)
	}
	if got, err := st.MemberEmail(ctx, other.ID, otherOwner.ID); got != "suresh@example.com" || err != nil {
		t.Fatalf("member email %q (err %v)", got, err)
	}
	if got, err := st.MemberEmail(ctx, other.ID, helper.ID); got != "" || err != nil {
		t.Fatalf("a helper's member email %q (err %v)", got, err)
	}
	if _, m, _ := st.MemberByEmail(ctx, "suresh@example.com"); m == nil || m.ID != otherOwner.ID {
		t.Fatalf("by the added email: %+v", m)
	}
}

func TestAnEmailMovesFromAShopItMadeThatWasNeverSetUp(t *testing.T) {
	st := New(dbtest.New(t))
	ctx := context.Background()
	stray, strayOwner, err := st.CreateEmailShop(ctx, "ramesh@example.com")
	if err != nil {
		t.Fatal(err)
	}
	real, realOwner := newShop(t, st, "919812345631")
	if err := st.SetMemberEmail(ctx, real.ID, realOwner.ID, "ramesh@example.com"); err != nil {
		t.Fatalf("taking the email from a shop never set up: %v", err)
	}
	if found, m, err := st.MemberByEmail(ctx, "ramesh@example.com"); err != nil || found == nil || found.ID != real.ID || m.ID != realOwner.ID {
		t.Fatalf("the email signs in to %+v %+v (err %v)", found, m, err)
	}
	if got, err := st.MemberEmail(ctx, stray.ID, strayOwner.ID); got != "" || err != nil {
		t.Fatalf("the stray shop kept %q (err %v)", got, err)
	}
}

func TestEmailCodesOlderThanADayAreDeleted(t *testing.T) {
	st := New(dbtest.New(t))
	ctx := context.Background()
	now := time.Now()
	if _, _, err := st.NewEmailCode(ctx, "ramesh@example.com", PurposeLogin, 0, now.Add(-25*time.Hour), codeLife, perHour); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.NewEmailCode(ctx, "suresh@example.com", PurposeLogin, 0, now, codeLife, perHour); err != nil {
		t.Fatal(err)
	}
	if n, err := st.EmailCodesSince(ctx, now.Add(-48*time.Hour)); n != 1 || err != nil {
		t.Fatalf("%d codes kept (err %v), want only today's", n, err)
	}
}

func TestAnEmailStaysWithAShopThatHasEntriesOrANumber(t *testing.T) {
	st := New(dbtest.New(t))
	ctx := context.Background()
	used, _, err := st.CreateEmailShop(ctx, "ramesh@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.pool.Exec(ctx, `INSERT INTO customers (shop_id, name) VALUES ($1, 'Mohan')`, used.ID); err != nil {
		t.Fatal(err)
	}
	var cust int64
	if err := st.pool.QueryRow(ctx, `SELECT id FROM customers WHERE shop_id = $1`, used.ID).Scan(&cust); err != nil {
		t.Fatal(err)
	}
	if _, err := st.pool.Exec(ctx, `INSERT INTO entries (shop_id, customer_id, kind, amount) VALUES ($1, $2, 'credit', 100)`, used.ID, cust); err != nil {
		t.Fatal(err)
	}
	real, realOwner := newShop(t, st, "919812345651")
	if err := st.SetMemberEmail(ctx, real.ID, realOwner.ID, "ramesh@example.com"); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("taking the email from a shop with entries: %v", err)
	}
	other, otherOwner := newShop(t, st, "919812345652")
	if err := st.SetMemberEmail(ctx, other.ID, otherOwner.ID, "suresh@example.com"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetMemberEmail(ctx, real.ID, realOwner.ID, "suresh@example.com"); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("taking the email from a shop with a whatsapp number: %v", err)
	}
}
