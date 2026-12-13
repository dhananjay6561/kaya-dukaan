package agent

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/mail"
	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
	"github.com/dhananjay6561/kaya-dukaan/internal/store"
)

const (
	signupFor     = 10 * time.Minute
	signupKept    = 30 * time.Minute
	signupLive    = 5
	signupMax     = 10000
	strangerEvery = 24 * time.Hour
)

var (
	ErrBadPhone = errors.New("phone must be an Indian mobile number, like 9812345678")
	ErrBusy     = errors.New("too many sign-ups waiting, try again later")
)

// SignupStart is what the app or website shows: the code to send from WhatsApp, and the token it
// asks about until the code arrives. Only the person who started has the token.
type SignupStart struct {
	Token   string    `json:"token"`
	Code    string    `json:"code"`
	Phone   string    `json:"phone"`
	Expires time.Time `json:"expires_at"`
}

// SignupState is how a sign-up stands: waiting for the code on WhatsApp, verified (with the shop
// and the member it signed in as, and whether that shop was just made), or expired.
type SignupState struct {
	Status   SignupStage `json:"status"`
	ShopID   int64       `json:"shop_id,omitempty"`
	MemberID int64       `json:"member_id,omitempty"`
	Role     string      `json:"role,omitempty"`
	New      bool        `json:"new,omitempty"`
}

type SignupStage string

const (
	SignupWaiting  SignupStage = "waiting"
	SignupVerified SignupStage = "verified"
	SignupExpired  SignupStage = "expired"
)

// signup waits with doneAt zero, is claimed by the one message that verifies it while its shop is
// made, and is verified once doneAt is set. A claim that fails is let go, keeping in made the shop
// it got as far as making, so the code sent again finishes that shop as a new one.
type signup struct {
	phone    string
	codeHash string
	lang     string
	expires  time.Time
	made     int64
	shopID   int64
	memberID int64
	role     string
	isNew    bool
	doneAt   time.Time
	claimed  bool
	signedIn bool
}

// signups is kept in memory: a code lives ten minutes, so a restart costs at most one more tap,
// and a number that never sends its code leaves nothing in the database.
type signups struct {
	mu        sync.Mutex
	byToken   map[string]*signup
	byPhone   map[string][]string
	strangers map[string]time.Time
}

func hashOf(s string) string {
	sum := sha256.Sum256([]byte("kaya-signup:" + s))
	return hex.EncodeToString(sum[:])
}

// SignupPhone turns what was typed into the number WhatsApp reports, 91 and ten digits. Only Indian
// mobiles sign up, which also leaves little room for made-up numbers.
func SignupPhone(s string) (string, bool) {
	var b strings.Builder
	for _, r := range nlu.Translit(s) {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	p := strings.TrimLeft(b.String(), "0")
	if len(p) == 10 {
		p = "91" + p
	}
	if len(p) != 12 || !strings.HasPrefix(p, "91") || p[2] < '6' {
		return "", false
	}
	return p, true
}

func (s *signups) init() {
	if s.byToken == nil {
		s.byToken, s.byPhone, s.strangers = map[string]*signup{}, map[string][]string{}, map[string]time.Time{}
	}
}

func (s *signups) sweep(now time.Time) {
	for k, su := range s.byToken {
		if (su.doneAt.IsZero() && now.After(su.expires)) || (!su.doneAt.IsZero() && now.Sub(su.doneAt) > signupKept) {
			delete(s.byToken, k)
			s.unwait(su.phone, k)
		}
	}
	for p, t := range s.strangers {
		if now.Sub(t) >= strangerEvery {
			delete(s.strangers, p)
		}
	}
}

// unwait drops one waiting sign-up of phone.
func (s *signups) unwait(phone, key string) {
	keys := s.byPhone[phone]
	for i, k := range keys {
		if k == key {
			keys = append(keys[:i:i], keys[i+1:]...)
			break
		}
	}
	if len(keys) == 0 {
		delete(s.byPhone, phone)
	} else {
		s.byPhone[phone] = keys
	}
}

// StartSignup makes a 6-digit code for phone. Sending it to Kaya from that number on WhatsApp signs
// in, or signs up a new shop. A number keeps its last few codes, which makes it harder for someone
// starting sign-ups for another person's number to cancel the one that person is about to send.
func (a *Agent) StartSignup(phone string, now time.Time) (*SignupStart, error) {
	return a.StartSignupIn(phone, "", now)
}

// signupLangs are the languages the app and the website offer. Kaya's own lines are written in
// Hindi and English; Kannada and Tamil replies are translated, and are Hindi without a translator.
var signupLangs = map[string]bool{"hi": true, "en": true, "kn": true, "ta": true}

// StartSignupIn is StartSignup with the language the app was set to, which a new shop then starts
// in. Anything not in signupLangs leaves the shop's language to setup.
func (a *Agent) StartSignupIn(phone, lang string, now time.Time) (*SignupStart, error) {
	if !signupLangs[lang] {
		lang = ""
	}
	p, ok := SignupPhone(phone)
	if !ok {
		return nil, ErrBadPhone
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return nil, err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)

	s := &a.su
	s.mu.Lock()
	defer s.mu.Unlock()
	s.init()
	s.sweep(now)
	if len(s.byToken) >= signupMax {
		return nil, ErrBusy
	}
	if keys := s.byPhone[p]; len(keys) >= signupLive {
		delete(s.byToken, keys[0])
		s.unwait(p, keys[0])
	}
	su := &signup{phone: p, codeHash: hashOf(code), lang: lang, expires: now.Add(signupFor)}
	s.byToken[hashOf(token)] = su
	s.byPhone[p] = append(s.byPhone[p], hashOf(token))
	return &SignupStart{Token: token, Code: code, Phone: p, Expires: su.expires}, nil
}

// SignupStatus says how the sign-up with this token stands.
func (a *Agent) SignupStatus(token string, now time.Time) SignupState {
	s := &a.su
	s.mu.Lock()
	defer s.mu.Unlock()
	s.init()
	s.sweep(now)
	su, ok := s.byToken[hashOf(token)]
	switch {
	case !ok:
		return SignupState{Status: SignupExpired}
	case su.doneAt.IsZero():
		return SignupState{Status: SignupWaiting}
	}
	return SignupState{Status: SignupVerified, ShopID: su.shopID, MemberID: su.memberID, Role: su.role, New: su.isNew}
}

// SignupSession is SignupStatus for the one caller that may sign in with it: first is true only
// for the first call that finds the sign-up verified, so a token gives one session, however often
// it is asked about.
func (a *Agent) SignupSession(token string, now time.Time) (st SignupState, first bool) {
	st = a.SignupStatus(token, now)
	if st.Status != "verified" {
		return st, false
	}
	s := &a.su
	s.mu.Lock()
	defer s.mu.Unlock()
	su, ok := s.byToken[hashOf(token)]
	if !ok || su.signedIn {
		return st, false
	}
	su.signedIn = true
	return st, true
}

// SignupSessionFailed gives a verified sign-up back its one session when saving it failed, so the
// app's or website's next status call can try again instead of finding it used up.
func (a *Agent) SignupSessionFailed(token string) {
	s := &a.su
	s.mu.Lock()
	defer s.mu.Unlock()
	if su, ok := s.byToken[hashOf(token)]; ok {
		su.signedIn = false
	}
}

var kayaWord = regexp.MustCompile(`(?i)^\s*kaa?yaa?\b[\s:,.-]*`)

// signupCode reads "KAYA 482913", or the code alone, as the wa.me link fills it in. named is true
// when the message starts with "KAYA", so it can only be a sign-up code.
func signupCode(text string) (code string, named bool) {
	t := nlu.Translit(text)
	rest := kayaWord.ReplaceAllString(t, "")
	return nlu.JoinCode(rest), rest != t
}

// waiting is the live sign-up of phone whose code is code, if there is one.
func (s *signups) waiting(phone, code string, now time.Time) (string, *signup) {
	s.init()
	s.sweep(now)
	h := []byte(hashOf(code))
	for _, k := range s.byPhone[phone] {
		su := s.byToken[k]
		if su != nil && su.doneAt.IsZero() && now.Before(su.expires) && subtle.ConstantTimeCompare(h, []byte(su.codeHash)) == 1 {
			return k, su
		}
	}
	return "", nil
}

// signupTries keys the wrong "KAYA" codes of a number apart from its other 6-digit messages, so an
// owner who types amounts like 150000 can still sign in with the right code.
func signupTries(phone string) string { return "signup:" + phone }

// VerifySignup answers a sign-up code sent from WhatsApp. The code must come from the number it was
// made for, so typing someone else's number never signs in to their shop. A number with no shop
// gets a new one and starts setup here; a number that has one is signed in to it. handled is false
// when the message is not this number's sign-up code, so a helper code or a 6-digit message from a
// known owner goes on as usual even while a sign-up waits. r is nil when there is nothing to say,
// as for the same code arriving twice.
func (a *Agent) VerifySignup(ctx context.Context, phone, text string, shop *store.Shop, member *store.Member) (r *Reply, handled bool, err error) {
	code, named := signupCode(text)
	if code == "" {
		return nil, false, nil
	}
	now := time.Now()
	s := &a.su
	s.mu.Lock()
	key, su := s.waiting(phone, code, now)
	s.mu.Unlock()
	lang := "hi"
	if shop != nil && signupLangs[shop.Lang] {
		lang = shop.Lang
	}
	if nlu.DetectLang(text) == "en" {
		lang = "en"
	}
	var shopID int64
	if shop != nil {
		shopID = shop.ID
	}
	if su == nil {
		if !named {
			return nil, false, nil
		}
		if !a.codeTriesLeft(phone, shopID, now) {
			return say(lCodeWait, lang).with("signup", nil), true, nil
		}
		// "Kaya, code 268271" may be a helper code said to Kaya by name: let it join. Join counts
		// a wrong code itself, so only the stale line is left to send.
		r, ok, err := a.Join(ctx, phone, text, shopID)
		if err != nil {
			return nil, false, err
		}
		if ok && !r.is(lBadCode) {
			return r, true, nil
		}
		if !ok && shopID == 0 {
			a.codeTried(phone, shopID, now)
		}
		a.codeTried(signupTries(phone), 0, now)
		r = sayRich(rSignupStale, lang).with("signup", nil)
		a.finish(ctx, r)
		return r, true, nil
	}
	if !a.codeTriesLeft(signupTries(phone), 0, now) {
		return say(lCodeWait, lang).with("signup", nil), true, nil
	}

	s.mu.Lock()
	claimed := s.byToken[key] == su && su.doneAt.IsZero() && !su.claimed
	if claimed {
		su.claimed = true
	}
	made := su.made
	s.mu.Unlock()
	if !claimed {
		return nil, true, nil
	}
	isNew := shop == nil || shop.ID == made
	if isNew {
		if shop, member, err = a.signupShop(ctx, phone, su.lang, shop); err != nil {
			s.mu.Lock()
			su.claimed = false
			if shop != nil {
				su.made = shop.ID
			}
			s.mu.Unlock()
			return nil, false, err
		}
		if su.lang != "" {
			lang = su.lang
		}
	}
	s.mu.Lock()
	su.shopID, su.isNew, su.doneAt = shop.ID, isNew, now
	if member != nil {
		su.memberID, su.role = member.ID, member.Role
	}
	for _, k := range s.byPhone[phone] {
		if k != key {
			delete(s.byToken, k)
		}
	}
	delete(s.byPhone, phone)
	s.mu.Unlock()

	if !isNew {
		r = sayRich(rSignedIn, lang).with("signed_in", nil)
		a.finish(ctx, r)
		return r, true, nil
	}
	r = sayRich(rSignedUp.then(rIntro).then(rPitch).then(rAskShop), lang).with("welcome", nil)
	a.finish(ctx, r)
	if _, err := a.Store.AddMessage(ctx, shop.ID, store.Message{Role: "kaya", Text: r.Text, Speak: r.Speak, Lang: r.Lang, Source: "whatsapp"}); err != nil {
		return nil, false, err
	}
	a.changed(shop.ID)
	return r, true, nil
}

// WelcomeByEmail starts setup in a shop just made from a verified email, in the language the page
// was set to: as after a WhatsApp sign-up, Kaya's first line asks the shop's name, here in the chat.
func (a *Agent) WelcomeByEmail(ctx context.Context, shopID int64, lang string) error {
	if signupLangs[lang] {
		if err := a.Store.SetLang(ctx, shopID, lang); err != nil {
			return err
		}
	} else {
		lang = "hi"
	}
	r := sayRich(rEmailSignedUp.then(rIntro).then(rPitch).then(rAskShop), lang).with("welcome", nil)
	a.finish(ctx, r)
	if _, err := a.Store.AddMessage(ctx, shopID, store.Message{Role: "kaya", Text: r.Text, Speak: r.Speak, Lang: r.Lang, Source: "web"}); err != nil {
		return err
	}
	a.changed(shopID)
	return nil
}

// EmailAdded tells the owner, in the shop's chat and on WhatsApp when the shop has it, that an email
// now signs in to the shop, so an owner whose session was used by someone else hears about it. The
// email is saved already, so a failure here is only logged.
func (a *Agent) EmailAdded(ctx context.Context, shopID int64, email string) {
	shop, err := a.Store.Shop(ctx, shopID)
	if err != nil {
		a.Log.Warn("email added", "shop", shopID, "err", err)
		return
	}
	owner, err := a.Store.Owner(ctx, shopID)
	if err != nil {
		a.Log.Warn("email added", "shop", shopID, "err", err)
	}
	r := sayRich(rEmailAdded.shows(mail.Mask(email)), shop.Lang).with("email_added", nil)
	a.finish(ctx, r)
	if _, err := a.Store.AddMessage(ctx, shopID, store.Message{Role: "kaya", Text: r.Text, Speak: r.Speak, Lang: r.Lang, Source: "web", MemberID: memberID(owner)}); err != nil {
		a.Log.Warn("email added", "shop", shopID, "err", err)
	}
	if owner != nil && !store.IsWebPhone(owner.Phone) && a.Sender != nil && a.Sender.Connected() {
		if err := a.Sender.SendText(ctx, owner.Phone, r.Text); err != nil {
			a.Log.Warn("email added", "shop", shopID, "err", err)
		}
	}
	a.changed(shopID)
}

// signupShop makes a signed-up number's shop and its owner, in lang ("" leaves it to setup), or
// finishes shop, made by an earlier try. The shop is returned once it exists, even with an error.
func (a *Agent) signupShop(ctx context.Context, phone, lang string, shop *store.Shop) (*store.Shop, *store.Member, error) {
	if shop == nil {
		var err error
		if shop, err = a.Store.CreateShop(ctx, phone); err != nil {
			return nil, nil, err
		}
	}
	owner, err := a.Store.Owner(ctx, shop.ID)
	if err != nil {
		return shop, nil, err
	}
	if lang != "" {
		if err := a.Store.SetLang(ctx, shop.ID, lang); err != nil {
			return shop, nil, err
		}
	}
	return shop, owner, nil
}

// Stranger answers a number that belongs to no shop: where to sign up, once a day. nil means stay
// quiet. Nothing about the number is written down.
func (a *Agent) Stranger(phone, text string, now time.Time) *Reply {
	s := &a.su
	s.mu.Lock()
	defer s.mu.Unlock()
	s.init()
	s.sweep(now)
	if _, ok := s.strangers[phone]; ok {
		return nil
	}
	if len(s.strangers) >= signupMax {
		return nil
	}
	s.strangers[phone] = now
	lang := "hi"
	if nlu.DetectLang(text) == "en" {
		lang = "en"
	}
	r := rNotSignedUp
	if a.SignupURL != "" {
		r = r.then(rSignupAt.shows(a.SignupURL))
	}
	return sayRich(r, lang).with("not_signed_up", nil)
}
