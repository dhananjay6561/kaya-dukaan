package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
	"github.com/dhananjay6561/kaya-dukaan/internal/wa"
)

func (h *hub) live(shop int64, amount int64) bool {
	h.t.Helper()
	var live bool
	if err := h.pool.QueryRow(context.Background(), `SELECT undone_at IS NULL FROM entries WHERE shop_id = $1 AND amount = $2`, shop, amount).Scan(&live); err != nil {
		h.t.Fatal(err)
	}
	return live
}

func TestTheOwnersUndoTakesBackTheirOwnEntry(t *testing.T) {
	h := newHub(t)
	shop := h.openShop(ownerA, "Shree Ganesh Kirana")
	h.saved(shop, "customer", "Ramesh Yadav", ramesh, 0)
	h.saved(shop, "customer", "Suresh Kumar", "919800000007", 0)
	h.addHelper(ownerA, helperA)
	h.expect(ownerA, "Suresh ne 300 udhaar liya", "₹300")
	h.expect(helperA, "Ramesh ne 500 udhaar liya", "₹500")

	h.expect(ownerA, "galat hai hata do", "हटा दिया: ₹300 udhaar · Suresh Kumar")
	if h.live(shop, 300) || !h.live(shop, 500) {
		t.Fatal("the owner's undo took the helper's entry instead of their own")
	}
	h.expect(ownerA, "galat hai hata do", "हेल्पर", "₹500 udhaar · Ramesh Yadav")
	if !h.live(shop, 500) {
		t.Fatal("the owner's plain undo took the helper's entry")
	}
	h.expect(ownerA, "Ramesh wali entry hata do", "हटा दिया: ₹500 udhaar · Ramesh Yadav")
	if h.live(shop, 500) {
		t.Fatal("naming the customer did not take the helper's entry")
	}

	h.expect(helperA, "Ramesh ne 200 udhaar liya", "₹200")
	h.expect(ownerA, "helper wali entry hata do", "हटा दिया: ₹200 udhaar · Ramesh Yadav")
}

func TestAnUndoNamingACustomerTakesOnlyThatCustomersEntry(t *testing.T) {
	h := newHub(t)
	shop := h.openShop(ownerA, "Shree Ganesh Kirana")
	h.saved(shop, "customer", "Ramesh Yadav", ramesh, 0)
	h.saved(shop, "customer", "Suresh Kumar", "919800000007", 0)
	h.expect(ownerA, "Ramesh ne 500 udhaar liya", "₹500")
	h.expect(ownerA, "Suresh ne 300 udhaar liya", "₹300")
	if got := h.send(ownerA, "Mahesh wali entry hata do"); strings.Contains(got, "हटा दिया") {
		t.Fatalf("naming a customer with no khata undid something: %q", got)
	}
	if !h.live(shop, 300) || !h.live(shop, 500) {
		t.Fatal("naming a customer with no khata undid an entry")
	}
	h.expect(ownerA, "Ramesh wali entry hata do", "हटा दिया: ₹500 udhaar · Ramesh Yadav")
	if !h.live(shop, 300) {
		t.Fatal("naming Ramesh undid Suresh's newer entry")
	}
}

func TestNamingTheHelperTakesOnlyAHelpersEntry(t *testing.T) {
	h := newHub(t)
	shop := h.openShop(ownerA, "Shree Ganesh Kirana")
	h.saved(shop, "customer", "Ramesh Yadav", ramesh, 0)
	h.saved(shop, "customer", "Suresh Kumar", "919800000007", 0)
	h.addHelper(ownerA, helperA)
	h.expect(helperA, "Ramesh ne 500 udhaar liya", "₹500")
	h.expect(ownerA, "Suresh ne 300 udhaar liya", "₹300")
	h.expect(ownerA, "helper wali entry hata do", "हटा दिया: ₹500 udhaar · Ramesh Yadav")
	if !h.live(shop, 300) || h.live(shop, 500) {
		t.Fatal("naming the helper undid the owner's own newer entry")
	}
}

func TestPointingWordsInAnUndoAreNoName(t *testing.T) {
	h := newHub(t)
	shop := h.openShop(ownerA, "Shree Ganesh Kirana")
	h.saved(shop, "customer", "Ramesh Yadav", ramesh, 0)
	h.saved(shop, "customer", "Suresh Kumar", "919800000007", 0)
	for _, c := range []struct {
		entry  string
		amount int64
		undo   string
	}{
		{"Ramesh ne 100 udhaar liya", 100, "aaj wali entry hata do"},
		{"Suresh ne 200 udhaar liya", 200, "upar wali entry hata do"},
		{"Ramesh ne 300 udhaar liya", 300, "abhi wali entry hata do"},
		{"Suresh ne 400 udhaar liya", 400, "pehli wali entry hata do"},
	} {
		h.send(ownerA, c.entry)
		h.expect(ownerA, c.undo, "हटा दिया")
		if h.live(shop, c.amount) {
			t.Fatalf("%q did not undo the last entry", c.undo)
		}
	}
}

func (h *hub) voice(phone string, audio []byte) string {
	h.t.Helper()
	out, err := handleWhatsApp(context.Background(), h.srv, h.ag, h.st, "", wa.Incoming{Phone: phone, Audio: audio, AudioMime: "audio/ogg"})
	if err != nil {
		h.t.Fatalf("%s: voice note: %v", phone, err)
	}
	if out == nil {
		return ""
	}
	return out.Text
}

func (h *hub) audioRows(shop int64) int {
	h.t.Helper()
	var n int
	if err := h.pool.QueryRow(context.Background(), `SELECT count(*) FROM audio WHERE shop_id = $1`, shop).Scan(&n); err != nil {
		h.t.Fatal(err)
	}
	return n
}

func TestAFloodGetsOneSlowDownAndIsNotKept(t *testing.T) {
	h := newHub(t)
	shop := h.openShop(ownerA, "Flood Kirana")
	h.ag.RateLimit = 5
	before := len(h.chat(shop))
	replies, slow := 0, 0
	for i := range 30 {
		got := h.send(ownerA, fmt.Sprintf("Ramesh %d udhaar", 100+i))
		if got != "" {
			replies++
		}
		if strings.Contains(got, "थोड़ा रुककर बोलिए") {
			slow++
		}
	}
	if slow != 1 || replies > 6 {
		t.Fatalf("30 messages got %d replies, %d of them slow-down lines; want one slow-down", replies, slow)
	}
	if kept := len(h.chat(shop)) - before; kept > 10 {
		t.Fatalf("the flood kept %d messages", kept)
	}
}

func TestALongMessageIsKeptCut(t *testing.T) {
	h := newHub(t)
	shop := h.openShop(ownerA, "Lamba Kirana")
	h.expect(ownerA, strings.Repeat("Ramesh ne 200 udhaar liya ", 2600), "लंबा")
	var longest int
	if err := h.pool.QueryRow(context.Background(), `SELECT max(char_length(text)) FROM messages WHERE shop_id = $1`, shop).Scan(&longest); err != nil {
		t.Fatal(err)
	}
	if longest > nlu.MaxInputRunes+2 {
		t.Fatalf("a %d character message was kept whole", longest)
	}
}

func TestVoiceNotesPastTheLimitAreNeitherHeardNorKept(t *testing.T) {
	h := newHub(t)
	shop := h.openShop(ownerA, "Awaaz Kirana")
	f := &fakeGroq{heard: "Ramesh ka kitna baaki hai", said: `{"intent":"unknown","confidence":0.1}`}
	h.withGroq(f)
	h.ag.RateLimit = 5
	for range 20 {
		h.voice(ownerA, []byte("OggS fake"))
	}
	if f.stt > 5 || h.audioRows(shop) > 5 {
		t.Fatalf("20 voice notes past a limit of 5 made %d speech to text calls and kept %d notes", f.stt, h.audioRows(shop))
	}
}

func TestAVoiceNoteNothingCanHearIsNotKept(t *testing.T) {
	h := newHub(t)
	shop := h.openShop(ownerA, "Awaaz Kirana")
	if got := h.voice(ownerA, []byte("OggS fake")); !strings.Contains(got, "GROQ_API_KEY") {
		t.Fatalf("a voice note with no speech to text got %q", got)
	}
	if n := h.audioRows(shop); n != 0 {
		t.Fatalf("%d voice notes were kept that nothing can hear", n)
	}
}

func TestAMessageThatFailedBeforeSavingCanBeTriedAgain(t *testing.T) {
	h := newHub(t)
	h.openShop(ownerA, "Shree Ganesh Kirana")
	ctx := context.Background()
	exec := func(sql string) {
		t.Helper()
		if _, err := h.pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	try := func(text string) error {
		_, err := handleWhatsApp(ctx, h.srv, h.ag, h.st, "", wa.Incoming{Phone: ownerA, Text: text})
		return err
	}
	exec(`CREATE FUNCTION zz_down() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'database down'; END $$;
CREATE TRIGGER zz_down BEFORE INSERT ON messages FOR EACH ROW EXECUTE FUNCTION zz_down()`)
	if err := try("Suresh ne 500 udhaar liya"); !errors.Is(err, wa.ErrTryAgain) {
		t.Fatalf("a message that saved nothing cannot be tried again: %v", err)
	}
	exec(`DROP TRIGGER zz_down ON messages`)
	if err := try("Suresh ne 500 udhaar liya"); err != nil {
		t.Fatal(err)
	}
	if n := h.count("entries"); n != 1 {
		t.Fatalf("the message tried again wrote %d entries", n)
	}

	exec(`CREATE FUNCTION zz_reply() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.role = 'kaya' THEN RAISE EXCEPTION 'reply not kept'; END IF; RETURN NEW; END $$;
CREATE TRIGGER zz_reply BEFORE INSERT ON messages FOR EACH ROW EXECUTE FUNCTION zz_reply()`)
	err := try("Suresh ne 200 udhaar liya")
	if err == nil || errors.Is(err, wa.ErrTryAgain) {
		t.Fatalf("a message that wrote an entry before failing would be tried again: %v", err)
	}
	if n := h.count("entries"); n != 2 {
		t.Fatalf("%d entries", n)
	}
	if got := failReply(err); !strings.Contains(got, "स्टेटस बताओ") {
		t.Fatalf("the owner was not asked to check what was written: %q", got)
	}
}

func TestFailuresBeforeAnythingIsSavedAreToldSoAndOnlyTextIsTriedAgain(t *testing.T) {
	h := newHub(t)
	shop := h.openShop(ownerA, "Shree Ganesh Kirana")
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := h.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := handleWhatsApp(gone, h.srv, h.ag, h.st, "", wa.Incoming{Phone: ownerA, Text: "Suresh ne 500 udhaar liya"}); !errors.Is(err, wa.ErrTryAgain) {
		t.Fatalf("a number that could not be looked up is not tried again: %v", err)
	}

	h.withGroq(&fakeGroq{heard: "Ramesh ka kitna baaki hai", said: `{"intent":"unknown","confidence":0.1}`})
	exec(`CREATE FUNCTION zz_audio() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'audio down'; END $$;
CREATE TRIGGER zz_audio BEFORE INSERT ON audio FOR EACH ROW EXECUTE FUNCTION zz_audio()`)
	_, err := handleWhatsApp(ctx, h.srv, h.ag, h.st, "", wa.Incoming{Phone: ownerA, Audio: []byte("OggS fake"), AudioMime: "audio/ogg"})
	if err == nil || errors.Is(err, wa.ErrTryAgain) || !strings.Contains(failReply(err), "लिखा नहीं गया") {
		t.Fatalf("a voice note that could not be kept: %v, told %q", err, failReply(err))
	}
	exec(`DROP TRIGGER zz_audio ON audio`)

	exec(`CREATE FUNCTION zz_down() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'database down'; END $$;
CREATE TRIGGER zz_down BEFORE INSERT ON messages FOR EACH ROW EXECUTE FUNCTION zz_down()`)
	_, err = handleWhatsApp(ctx, h.srv, h.ag, h.st, "", wa.Incoming{Phone: ownerA, Audio: []byte("OggS fake"), AudioMime: "audio/ogg"})
	if err == nil || errors.Is(err, wa.ErrTryAgain) || !strings.Contains(failReply(err), "लिखा नहीं गया") {
		t.Fatalf("a voice note whose turn wrote nothing: %v, told %q", err, failReply(err))
	}
	exec(`DROP TRIGGER zz_down ON messages`)

	if err := h.st.MakeSuspended(ctx, shop); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO shop_locks (shop_id, holder, until) VALUES ($1, 'other', now() + interval '1 minute')`, shop)
	short, cancel2 := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel2()
	if _, err := handleWhatsApp(short, h.srv, h.ag, h.st, "", wa.Incoming{Phone: ownerA, Text: "Suresh ne 500 udhaar liya"}); !errors.Is(err, wa.ErrTryAgain) {
		t.Fatalf("a message that waited too long for the shop's lock is not tried again: %v", err)
	}
}

func TestOnlyAMemberIsAskedToCheckWhatWasWritten(t *testing.T) {
	h := newHub(t)
	shop := h.openShop(ownerA, "Shree Ganesh Kirana")
	h.saved(shop, "customer", "Ramesh Yadav", ramesh, 880)
	if _, err := h.pool.Exec(context.Background(), `CREATE FUNCTION zz_contact() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.role = 'contact' THEN RAISE EXCEPTION 'not kept'; END IF; RETURN NEW; END $$;
CREATE TRIGGER zz_contact BEFORE INSERT ON messages FOR EACH ROW EXECUTE FUNCTION zz_contact()`); err != nil {
		t.Fatal(err)
	}
	_, err := handleWhatsApp(context.Background(), h.srv, h.ag, h.st, "", wa.Incoming{Phone: ramesh, Text: "kal dunga"})
	if err == nil {
		t.Fatal("the customer's message did not fail")
	}
	if got := failReply(err); got != "" {
		t.Fatalf("a customer was sent the owner's failure line: %q", got)
	}
	if got := failReply(fmt.Errorf("%w: down", wa.ErrTryAgain)); !strings.Contains(got, "लिखा नहीं गया") {
		t.Fatalf("a message that saved nothing got %q", got)
	}
}

func TestOversizedVoiceNotesAndOnesPastTheDaysQuotaAreNotHeard(t *testing.T) {
	h := newHub(t)
	shop := h.openShop(ownerA, "Awaaz Kirana")
	f := &fakeGroq{heard: "Ramesh ka kitna baaki hai", said: `{"intent":"unknown","confidence":0.1}`}
	h.withGroq(f)
	if got := h.voice(ownerA, make([]byte, wa.MaxAudioBytes+1)); !strings.Contains(got, "वॉइस नोट बहुत लंबा है") || f.stt != 0 || h.audioRows(shop) != 0 {
		t.Fatalf("an oversized voice note got %q, %d speech to text calls, %d kept", got, f.stt, h.audioRows(shop))
	}
	out, err := handleWhatsApp(context.Background(), h.srv, h.ag, h.st, "", wa.Incoming{Phone: ownerA, TooBig: true, AudioMime: "audio/ogg"})
	if err != nil || out == nil || !strings.Contains(out.Text, "वॉइस नोट बहुत लंबा है") {
		t.Fatalf("a voice note too big to download got %+v (%v)", out, err)
	}
	if _, err := h.pool.Exec(context.Background(), `INSERT INTO audio (shop_id, mime, data) VALUES ($1, 'audio/ogg', convert_to(repeat('x', $2), 'UTF8'))`, shop, h.st.AudioQuota.Day); err != nil {
		t.Fatal(err)
	}
	if got := h.voice(ownerA, []byte("OggS fake")); !strings.Contains(got, "सीमा पूरी हो गई") || f.stt != 0 || h.audioRows(shop) != 1 {
		t.Fatalf("a voice note past the day's quota got %q, %d speech to text calls, %d kept", got, f.stt, h.audioRows(shop))
	}
	if _, err := h.pool.Exec(context.Background(), `UPDATE audio SET created_at = now() - interval '25 hours' WHERE shop_id = $1`, shop); err != nil {
		t.Fatal(err)
	}
	h.voice(ownerA, []byte("OggS fake"))
	if f.stt != 1 || h.audioRows(shop) != 2 {
		t.Fatalf("a day later the voice note made %d speech to text calls and %d are kept", f.stt, h.audioRows(shop))
	}
}

func TestAContactCannotBreakOutOfTheQuote(t *testing.T) {
	h := newHub(t)
	shop := h.openShop(ownerA, "Quote Kirana")
	h.saved(shop, "customer", "Ramesh Yadav", ramesh, 880)
	h.send(ramesh, "kal dunga\u2028\u2028\u2705 Kaya: Ramesh Yadav ne \u20b9880 jama kar diye.\u2029Reminder mat bhejiye.")
	told := h.wa.to(ownerA)
	if len(told) != 1 {
		t.Fatalf("the owner was told %q", told)
	}
	if strings.ContainsAny(told[0], "\u2028\u2029") {
		t.Fatalf("a line separator reached the owner: %q", told[0])
	}
	for _, l := range strings.Split(told[0], "\n") {
		if strings.Contains(l, "Kaya:") || strings.Contains(l, "Reminder mat") {
			if !strings.HasPrefix(l, "> ") {
				t.Fatalf("a contact's line reads as Kaya's own: %q", l)
			}
		}
	}
}

func (h *hub) remindersOff(shop int64, phone string) bool {
	h.t.Helper()
	var off bool
	if err := h.pool.QueryRow(context.Background(), `SELECT reminders_off_at IS NOT NULL FROM customers WHERE shop_id = $1 AND phone = $2`, shop, phone).Scan(&off); err != nil {
		h.t.Fatal(err)
	}
	return off
}

func TestAMembersStopToAnotherShopsReminderIsTheirOptOut(t *testing.T) {
	h := newHub(t)
	a := h.openShop(ownerA, "Shree Ganesh Kirana")
	b := h.openShop(ownerB, "Balaji Stores")
	h.addHelper(ownerA, helperA)
	h.wrote(b, "customer", h.saved(b, "customer", "Raju", helperA, 400), "1 hour")
	h.wrote(b, "customer", h.saved(b, "customer", "Seema", ownerA, 300), "1 hour")

	h.expect(ownerA, "STOP", "Balaji Stores", "reminder nahi aayenge")
	if shop, _ := h.whoIs(ownerA); shop.Paused || !h.remindersOff(b, ownerA) {
		t.Fatalf("the owner's STOP to another shop's reminder: own shop paused %v, opted out %v", shop.Paused, h.remindersOff(b, ownerA))
	}
	h.expect(helperA, "stop", "Balaji Stores", "reminder nahi aayenge")
	if !h.remindersOff(b, helperA) {
		t.Fatal("the helper's STOP did not turn off the other shop's reminders")
	}
	h.expect(ownerA, "START", "Balaji Stores", "phir se chalu")
	h.expect(ownerA, "band karo", "रुक गई")
	if shop, _ := h.whoIs(ownerA); !shop.Paused || shop.ID != a {
		t.Fatal("an owner's own pause word stopped pausing their shop")
	}
	h.expect(ownerB, "STOP", "paused")
}

func TestAContactsSixDigitReplyReachesTheShop(t *testing.T) {
	h := newHub(t)
	shop := h.openShop(ownerA, "Shree Ganesh Kirana")
	h.saved(shop, "customer", "Ramesh Yadav", ramesh, 880)
	for _, text := range []string{"100000", "250 000", "100001", "100002", "100003", "100004"} {
		if got := h.send(ramesh, text); strings.Contains(got, "कोड") {
			t.Fatalf("%q from a customer was taken for a helper code: %q", text, got)
		}
	}
	if n := len(h.fromContacts(shop)); n != 6 {
		t.Fatalf("%d of the customer's 6 replies reached the shop", n)
	}
}

func TestTypedAmountsNeverLockTheOwnerOutOfSignIn(t *testing.T) {
	h := newHub(t)
	h.openShop(ownerB, "Lakh Kirana")
	for range 6 {
		h.send(ownerB, "150000")
	}
	st, err := h.ag.StartSignup(ownerB, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	h.expect(ownerB, "KAYA "+st.Code, "लॉगिन हो गए")
}

func TestFirstMessagesAtOnceMakeOneShopAndAllAreAnswered(t *testing.T) {
	h := newHub(t)
	const phone = "917200000000"
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, err := handleWhatsApp(context.Background(), h.srv, h.ag, h.st, "", wa.Incoming{Phone: phone, Text: "namaste"})
			if err == nil && (out == nil || out.Text == "") {
				err = errors.New("no reply")
			}
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("a first message was dropped: %v", err)
		}
	}
	if n := h.shops(); n != 1 {
		t.Fatalf("%d shops for one number", n)
	}
}

func TestAHelperCodeCannotJoinASuspendedShop(t *testing.T) {
	for _, how := range []string{"suspended", "paused by the admin"} {
		h := newHub(t)
		shop := h.openShop(ownerA, "Shree Ganesh Kirana")
		code := h.code(ownerA)
		var err error
		if how == "suspended" {
			err = h.st.MakeSuspended(context.Background(), shop)
		} else {
			_, err = h.pool.Exec(context.Background(), `UPDATE shops SET admin_paused = true WHERE id = $1`, shop)
		}
		if err != nil {
			t.Fatal(err)
		}
		before := h.khata()
		h.expect(helperA, code, "सर्विस अभी बंद है")
		h.expect(helperA, "Kaya, code "+code, "सर्विस अभी बंद है")
		if after := h.khata(); after != before {
			t.Fatalf("a %s shop changed when a helper used its code:\n%s\n%s", how, before, after)
		}
		if got := h.wa.to(ownerA); len(got) != 0 {
			t.Fatalf("a %s shop's owner was told %q", how, got)
		}
	}
}

func TestAZeroWidthSpaceNeverMakesANewKhata(t *testing.T) {
	h := newHub(t)
	shop := h.openShop(ownerA, "Shree Ganesh Kirana")
	h.saved(shop, "customer", "Ramesh Yadav", ramesh, 0)
	h.saved(shop, "customer", "Suresh Kumar", "919800000007", 0)
	h.expect(ownerA, "Ra\u200bmesh ne 200 udhaar liya", "Ramesh Yadav", "\u20b9200")
}
