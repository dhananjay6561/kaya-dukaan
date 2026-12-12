package agent

import (
	"context"
	"testing"
	"time"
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
