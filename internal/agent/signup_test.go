package agent

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestSignupPhone(t *testing.T) {
	for in, want := range map[string]string{
		"9812345678":       "919812345678",
		"+91 98123 45678":  "919812345678",
		"098123-45678":     "919812345678",
		"919812345678":     "919812345678",
		"९८१२३४५६७८":       "919812345678",
		"14155550100":      "",
		"+1 415 555 0100":  "",
		"12345":            "",
		"5812345678":       "",
		"91581234567":      "",
		"915812345678":     "",
		"9181234567890":    "",
		"9812345678901234": "",
		"":                 "",
	} {
		got, ok := SignupPhone(in)
		if got != want || ok != (want != "") {
			t.Errorf("SignupPhone(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestSignupCode(t *testing.T) {
	for in, want := range map[string]string{
		"KAYA 482913":   "482913",
		"kaya: 482 913": "482913",
		"Kaaya 482913":  "482913",
		"kayaa-482913":  "482913",
		"काया ४८२९१३":   "482913",
		"482913":        "482913",
		"KAYA 48291":    "",
		"KAYA":          "",
		"Ramesh ne 200": "",
		"KAYA 4829131":  "",
	} {
		if got, _ := signupCode(in); got != want {
			t.Errorf("signupCode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSignupCodeNamed(t *testing.T) {
	for in, want := range map[string]bool{"KAYA 482913": true, "काया ४८२९१३": true, "482913": false, "code 482913": false} {
		if _, named := signupCode(in); named != want {
			t.Errorf("signupCode(%q) named %v, want %v", in, named, want)
		}
	}
}

func TestStartSignup(t *testing.T) {
	a := &Agent{}
	now := time.Now()
	if _, err := a.StartSignup("12345", now); err != ErrBadPhone {
		t.Fatalf("a short number: %v", err)
	}
	first, err := a.StartSignup("9812345678", now)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Code) != 6 || first.Phone != "919812345678" || first.Token == "" || !first.Expires.Equal(now.Add(signupFor)) {
		t.Fatalf("start: %+v", first)
	}
	if st := a.SignupStatus(first.Token, now); st.Status != "waiting" {
		t.Fatalf("a new sign-up is %+v", st)
	}
	if st := a.SignupStatus(first.Token, now.Add(signupFor+time.Second)); st.Status != "expired" {
		t.Fatalf("a sign-up past ten minutes is %+v", st)
	}
	if st := a.SignupStatus("made-up", now); st.Status != "expired" {
		t.Fatalf("an unknown token is %+v", st)
	}
}

func TestANumberKeepsItsLastFiveCodes(t *testing.T) {
	a := &Agent{}
	now := time.Now()
	var starts []*SignupStart
	for i := range signupLive + 1 {
		st, err := a.StartSignup("9812345678", now.Add(time.Duration(i)*time.Second))
		if err != nil {
			t.Fatalf("code %d: %v", i+1, err)
		}
		starts = append(starts, st)
	}
	at := now.Add(time.Minute)
	if st := a.SignupStatus(starts[0].Token, at); st.Status != "expired" {
		t.Fatalf("the oldest of six codes is %+v", st)
	}
	for i, s := range starts[1:] {
		if st := a.SignupStatus(s.Token, at); st.Status != "waiting" {
			t.Fatalf("code %d is %+v", i+2, st)
		}
		a.su.mu.Lock()
		_, su := a.su.waiting("919812345678", s.Code, at)
		a.su.mu.Unlock()
		if su == nil {
			t.Fatalf("code %d does not count", i+2)
		}
	}
	a.su.mu.Lock()
	_, su := a.su.waiting("919812345678", starts[1].Code, now.Add(signupFor+2*time.Second))
	a.su.mu.Unlock()
	if su != nil {
		t.Fatal("a code past ten minutes still counts")
	}
}

func TestTheWaitingListIsCapped(t *testing.T) {
	a := &Agent{}
	now := time.Now()
	for i := range signupMax {
		if _, err := a.StartSignup(fmt.Sprintf("9%09d", i), now); err != nil {
			t.Fatalf("sign-up %d: %v", i+1, err)
		}
	}
	if _, err := a.StartSignup("9812345678", now); err != ErrBusy {
		t.Fatalf("past the cap: %v", err)
	}
	if _, err := a.StartSignup("9812345678", now.Add(signupFor+time.Second)); err != nil {
		t.Fatalf("once the old ones expire: %v", err)
	}
}

func TestAVerifiedSignUpIsKeptHalfAnHour(t *testing.T) {
	a := &Agent{}
	now := time.Now()
	st, err := a.StartSignup("9812345678", now)
	if err != nil {
		t.Fatal(err)
	}
	a.su.mu.Lock()
	su := a.su.byToken[hashOf(st.Token)]
	su.shopID, su.doneAt = 7, now
	a.su.mu.Unlock()
	if got := a.SignupStatus(st.Token, now.Add(signupKept-time.Second)); got.Status != "verified" || got.ShopID != 7 {
		t.Fatalf("just inside the window: %+v", got)
	}
	if got := a.SignupStatus(st.Token, now.Add(signupKept+time.Second)); got.Status != "expired" {
		t.Fatalf("after the window: %+v", got)
	}
}

func TestStrangerIsToldOnceADay(t *testing.T) {
	a := &Agent{SignupURL: "https://kaya.example/app"}
	now := time.Now()
	r := a.Stranger("919800000001", "Hi, how do I sign up for this?", now)
	if r == nil || !strings.Contains(r.Text, "sign up in the Kaya app") || !strings.Contains(r.Text, "https://kaya.example/app") {
		t.Fatalf("first message: %+v", r)
	}
	if r := a.Stranger("919800000001", "hello?", now.Add(time.Hour)); r != nil {
		t.Fatalf("second message the same day: %+v", r)
	}
	if r := a.Stranger("919800000002", "namaste", now.Add(time.Hour)); r == nil || !strings.Contains(r.Text, "साइन अप") || !strings.Contains(r.Text, "https://kaya.example/app") {
		t.Fatalf("another number: %+v", r)
	}
	if r := a.Stranger("919800000001", "hello", now.Add(strangerEvery)); r == nil {
		t.Fatal("a day later the number is told again")
	}
	if r := (&Agent{}).Stranger("919800000003", "namaste", now); r == nil || strings.Contains(r.Text, "https://") || strings.Contains(r.Speak, "🙏") {
		t.Fatalf("no link set: %+v", r)
	}
	b := &Agent{}
	for i := range signupMax {
		if r := b.Stranger(fmt.Sprintf("9%09d", i), "hi", now); r == nil {
			t.Fatalf("stranger %d got nothing", i+1)
		}
	}
	if r := b.Stranger("919800000009", "hi", now); r != nil {
		t.Fatalf("past the cap a stranger still got %+v", r)
	}
}

func TestAVerifiedSignupGivesASessionOnce(t *testing.T) {
	a := &Agent{}
	now := time.Now()
	st, err := a.StartSignup("9812345678", now)
	if err != nil {
		t.Fatal(err)
	}
	if got, first := a.SignupSession(st.Token, now); got.Status != "waiting" || first {
		t.Fatalf("waiting: %+v %v", got, first)
	}
	a.su.mu.Lock()
	for _, su := range a.su.byToken {
		su.doneAt, su.shopID, su.memberID, su.role = now, 7, 9, "owner"
	}
	a.su.mu.Unlock()
	if got, first := a.SignupSession(st.Token, now); got.Status != "verified" || got.ShopID != 7 || !first {
		t.Fatalf("first: %+v %v", got, first)
	}
	if got, first := a.SignupSession(st.Token, now); got.Status != "verified" || first {
		t.Fatalf("second: %+v %v", got, first)
	}
	if _, first := a.SignupSession("nope", now); first {
		t.Fatal("an unknown token gave a session")
	}
}

func TestAFailedSessionCanBeTriedAgain(t *testing.T) {
	a := &Agent{}
	now := time.Now()
	st, err := a.StartSignup("9812345678", now)
	if err != nil {
		t.Fatal(err)
	}
	a.su.mu.Lock()
	for _, su := range a.su.byToken {
		su.doneAt, su.shopID, su.memberID, su.role = now, 7, 9, "owner"
	}
	a.su.mu.Unlock()
	if _, first := a.SignupSession(st.Token, now); !first {
		t.Fatal("no first session")
	}
	a.SignupSessionFailed(st.Token)
	if _, first := a.SignupSession(st.Token, now); !first {
		t.Fatal("saving failed, and the sign-up stayed used up")
	}
	if _, first := a.SignupSession(st.Token, now); first {
		t.Fatal("a second session after the retry")
	}
	a.SignupSessionFailed("nope")
}
