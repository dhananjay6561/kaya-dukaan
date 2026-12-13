package agent

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
)

func (r *rig) count(sql string) int {
	r.t.Helper()
	var n int
	if err := r.pool.QueryRow(context.Background(), sql).Scan(&n); err != nil {
		r.t.Fatal(err)
	}
	return n
}

const entriesWithoutAction = `SELECT count(*) FROM entries e WHERE e.source = 'test' AND e.undone_at IS NULL
AND NOT EXISTS (SELECT 1 FROM actions a WHERE a.ref_table = 'entries' AND a.ref_id = e.id)`

func TestAFailedUndoRecordWritesNoEntry(t *testing.T) {
	r := newRig(t)
	r.expect("Sharma ji ne 500 diye", "₹500")
	r.exec(`CREATE FUNCTION zz_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'actions down'; END $$;
CREATE TRIGGER zz_fail BEFORE INSERT ON actions FOR EACH ROW EXECUTE FUNCTION zz_fail()`)
	if _, err := r.a.Handle(context.Background(), r.shop, Input{Text: "Ramesh bhaiya ne 777 udhaar liya", STTConfidence: -1, Source: "test"}); err == nil {
		t.Fatal("the entry was answered as written while its undo record failed")
	}
	if n := r.count(`SELECT count(*) FROM entries WHERE amount = 777`); n != 0 {
		t.Fatalf("%d entries of 777 were kept without their undo record", n)
	}
	r.exec(`DROP TRIGGER zz_fail ON actions`)
	r.expect("Ramesh bhaiya ne 777 udhaar liya", "₹777")
	if n := r.count(`SELECT count(*) FROM entries WHERE amount = 777`); n != 1 {
		t.Fatalf("saying it again wrote %d entries of 777, want 1", n)
	}
	r.expect("galat hai hata do", "₹777")
	if n := r.count(`SELECT count(*) FROM entries WHERE amount = 500 AND undone_at IS NULL AND source = 'test'`); n != 1 {
		t.Fatal("undo removed the earlier payment")
	}
}

func TestACutTurnLeavesNoEntryWithoutItsUndoRecord(t *testing.T) {
	r := newRig(t)
	r.exec(`CREATE FUNCTION zz_slow() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_sleep(0.4); RETURN NEW; END $$;
CREATE TRIGGER zz_slow BEFORE INSERT ON actions FOR EACH ROW EXECUTE FUNCTION zz_slow()`)
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	_, _ = r.a.Handle(ctx, r.shop, Input{Text: "Ramesh bhaiya ne 777 udhaar liya", STTConfidence: -1, Source: "test"})
	if n := r.count(entriesWithoutAction); n != 0 {
		t.Fatalf("%d entries were left that undo cannot reach", n)
	}
	r.exec(`DROP TRIGGER zz_slow ON actions`)
	if n := r.count(`SELECT count(*) FROM entries WHERE amount = 777 AND undone_at IS NULL`); n == 1 {
		r.expect("galat hai hata do", "₹777")
	}
	if n := r.count(`SELECT count(*) FROM entries WHERE amount = 777 AND undone_at IS NULL`); n != 0 {
		t.Fatalf("%d entries of 777 are still live after undo", n)
	}
}

func TestATurnFinishesWhenItsCallerHasGone(t *testing.T) {
	r := newRig(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rep, err := r.a.Handle(ctx, r.shop, Input{Text: "Ramesh bhaiya ne 777 udhaar liya", STTConfidence: -1, Source: "test"})
	if err != nil || rep == nil {
		t.Fatalf("a turn whose caller went away was cut: %v", err)
	}
	if n := r.count(`SELECT count(*) FROM entries WHERE amount = 777`); n != 1 {
		t.Fatalf("%d entries of 777", n)
	}
}

func TestShutdownWaitsForRunningTurnsAndDropsItsLeases(t *testing.T) {
	r := newRig(t)
	r.exec(`CREATE FUNCTION zz_slow() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_sleep(0.5); RETURN NEW; END $$;
CREATE TRIGGER zz_slow BEFORE INSERT ON actions FOR EACH ROW EXECUTE FUNCTION zz_slow()`)
	done := make(chan *Reply)
	go func() {
		rep, err := r.a.Handle(context.Background(), r.shop, Input{Text: "Ramesh bhaiya ne 777 udhaar liya", STTConfidence: -1, Source: "test"})
		if err != nil {
			t.Error(err)
		}
		done <- rep
	}()
	for r.a.running.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	r.a.lmu.Lock()
	holder := r.a.holder
	r.a.lmu.Unlock()
	r.exec(`INSERT INTO shop_locks (shop_id, holder, until) VALUES (999999, $1, now() + interval '1 minute')`, holder)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := r.a.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case rep := <-done:
		if rep == nil {
			t.Fatal("the running turn gave no reply")
		}
	default:
		t.Fatal("shutdown returned while a turn was still running")
	}
	if n := r.count(entriesWithoutAction); n != 0 {
		t.Fatalf("%d entries without their undo record", n)
	}
	if n := r.count(`SELECT count(*) FROM messages WHERE role = 'kaya' AND text LIKE '%777%'`); n != 1 {
		t.Fatalf("the turn's reply was kept %d times", n)
	}
	if n := r.count(`SELECT count(*) FROM shop_locks`); n != 0 {
		t.Fatalf("%d leases left after shutdown", n)
	}
}

func TestShutdownGivesUpOnATurnThatOverstays(t *testing.T) {
	r := newRig(t)
	r.exec(`CREATE FUNCTION zz_slow() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_sleep(1); RETURN NEW; END $$;
CREATE TRIGGER zz_slow BEFORE INSERT ON actions FOR EACH ROW EXECUTE FUNCTION zz_slow()`)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = r.a.Handle(context.Background(), r.shop, Input{Text: "Ramesh bhaiya ne 777 udhaar liya", STTConfidence: -1, Source: "test"})
	}()
	for r.a.running.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if err := r.a.Shutdown(ctx); err == nil {
		t.Fatal("shutdown said every turn finished while one was still running")
	}
	<-done
}

func TestALockThatCannotBeHadWritesNothingAndCanBeTriedAgain(t *testing.T) {
	r := newRig(t)
	old := turnTimeout
	turnTimeout = 200 * time.Millisecond
	t.Cleanup(func() { turnTimeout = old })
	r.exec(`INSERT INTO shop_locks (shop_id, holder, until) VALUES ($1, 'other', now() + interval '1 minute')`, r.shop)
	_, err := r.a.Handle(context.Background(), r.shop, Input{Text: "Ramesh bhaiya ne 777 udhaar liya", STTConfidence: -1, Source: "test"})
	if !errors.Is(err, ErrNotHandled) {
		t.Fatalf("a turn that never got the lock: %v", err)
	}
	if n := r.count(`SELECT count(*) FROM messages WHERE text LIKE '%777%'`); n != 0 {
		t.Fatalf("a turn that never got the lock kept %d messages", n)
	}
}

func TestTwoInstancesUseUpOneYesOnce(t *testing.T) {
	r := newRig(t)
	r.sender.setConnected(true)
	ctx := context.Background()
	if err := r.st.SetDistributorPhone(ctx, r.shop, "Gupta Traders", "919800000001"); err != nil {
		t.Fatal(err)
	}
	other := &Agent{Store: r.st, Fallback: nlu.Rules{}, Sender: r.sender, Log: r.a.Log, RateLimit: 1000}
	const rounds = 15
	for range rounds {
		r.expect("aata ka order bhej do", "ऑर्डर भेजूँ")
		start := make(chan struct{})
		var wg sync.WaitGroup
		for _, a := range []*Agent{r.a, other} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				if _, err := a.Handle(ctx, r.shop, Input{Text: "haan, bhej do", STTConfidence: -1, Source: "test"}); err != nil {
					t.Error(err)
				}
			}()
		}
		close(start)
		wg.Wait()
	}
	if n := len(r.orders()); n != rounds {
		t.Fatalf("%d confirmations placed %d orders", rounds, n)
	}
	if n := len(r.sender.messages()); n != rounds {
		t.Fatalf("%d confirmations sent %d orders", rounds, n)
	}
}

func TestAnOrderThatCannotBeSavedIsNeverSent(t *testing.T) {
	r := newRig(t)
	r.sender.setConnected(true)
	if err := r.st.SetDistributorPhone(context.Background(), r.shop, "Gupta Traders", "919800000001"); err != nil {
		t.Fatal(err)
	}
	r.exec(`CREATE FUNCTION zz_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'orders down'; END $$;
CREATE TRIGGER zz_fail BEFORE INSERT ON orders FOR EACH ROW EXECUTE FUNCTION zz_fail()`)
	r.expect("aata ka order bhej do", "ऑर्डर भेजूँ")
	if _, err := r.a.Handle(context.Background(), r.shop, Input{Text: "haan, bhej do", STTConfidence: -1, Source: "test"}); err == nil {
		t.Fatal("an order that was not saved was answered as placed")
	}
	if sent := r.sender.messages(); len(sent) != 0 {
		t.Fatalf("the distributor got an order the shop has no record of: %q", sent)
	}
	r.exec(`DROP TRIGGER zz_fail ON orders`)
	r.expect("aata ka order bhej do", "ऑर्डर भेजूँ")
	r.expect("haan, bhej do", "ऑर्डर भेज दिया")
	if o := r.orders(); len(o) != 1 || o[0].Status != "sent" {
		t.Fatalf("orders after the retry: %+v", o)
	}
	if n := len(r.sender.messages()); n != 1 {
		t.Fatalf("%d order messages went out, want 1", n)
	}
}
