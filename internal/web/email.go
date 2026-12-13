package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/mail"
	"github.com/dhananjay6561/kaya-dukaan/internal/store"
)

const (
	emailCodeLife        = 10 * time.Minute
	emailCodeTries       = 10 // wrong codes for one email in an hour, from everyone, so guessing stays bounded
	emailWrongPerAsker   = 5  // wrong codes one client may type for one email in an hour
	emailCodesPerHour    = 10 // per email, from everyone
	emailCodesPerAsker   = 2  // per email, from one client; fewer than the live codes checked
	emailStartsPerClient = 10
	emailTriesPerClient  = 30
	emailResendAfter     = 60
	emailSendTimeout     = 25 * time.Second
)

func (s *Server) emailRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/auth/email/start", s.emailStart)
	mux.HandleFunc("POST /api/auth/email/verify", s.emailVerify)
	mux.HandleFunc("POST /api/auth/email/add", s.signedIn(s.emailAdd))
	mux.HandleFunc("POST /api/auth/email/add/verify", s.signedIn(s.emailAddVerify))
}

// otherSite is true when a browser says the request came from another site's page. The app sends
// neither header, so it is not refused.
func otherSite(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" {
		return site != "same-origin" && site != "none"
	}
	if o := r.Header.Get("Origin"); o != "" {
		u, err := url.Parse(o)
		return err != nil || u.Host != r.Host
	}
	return false
}

// emailOn answers 503 email_off when no mail server is set, so the page hides email sign-in.
func (s *Server) emailOn(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Cache-Control", "no-store")
	if s.Mail == nil || s.Store == nil {
		fail(w, http.StatusServiceUnavailable, "email_off", "email sign-in is not set up on this server (SMTP_HOST)")
		return false
	}
	if otherSite(r) {
		fail(w, http.StatusForbidden, "cross_site", "sign in from Kaya's own page")
		return false
	}
	return true
}

type emailBody struct {
	Email  string `json:"email"`
	Code   string `json:"code"`
	Lang   string `json:"lang"`
	Client string `json:"client"`
	Device string `json:"device"`
}

func readEmailBody(w http.ResponseWriter, r *http.Request) (emailBody, string, bool) {
	var body emailBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body); err != nil {
		fail(w, http.StatusBadRequest, "bad_email", "send the email as JSON: {\"email\": \"ramesh@example.com\"}")
		return body, "", false
	}
	email, ok := mail.Address(body.Email)
	if !ok {
		fail(w, http.StatusBadRequest, "bad_email", "that is not an email address")
		return body, "", false
	}
	return body, email, true
}

// sendCode makes a code for email and sends it. The answer is the same whether or not the email
// belongs to a shop, so it never tells anyone who is on Kaya.
func (s *Server) sendCode(w http.ResponseWriter, r *http.Request, email, purpose string, memberID int64) {
	now := time.Now()
	client := loginKey(s.clientAddr(r))
	if !s.emailStarts.takeUpTo(client, now, emailStartsPerClient) {
		fail(w, http.StatusTooManyRequests, "too_many", "too many email codes from here, try again later")
		return
	}
	asker := purpose + " " + email + " " + client
	asked := s.emailAskers.takeUpTo(asker, now, emailCodesPerAsker)
	// Only a code that went out counts against the client's limits.
	sent := false
	defer func() {
		if !sent {
			s.emailStarts.giveBack(client)
			if asked {
				s.emailAskers.giveBack(asker)
			}
		}
	}()
	if !asked {
		fail(w, http.StatusTooManyRequests, "too_many", store.ErrTooManyCodes.Error())
		return
	}
	if s.MailPerDay > 0 {
		today, err := s.Store.EmailCodesSince(r.Context(), now.Add(-24*time.Hour))
		if err != nil {
			fail(w, http.StatusInternalServerError, "db", err.Error())
			return
		}
		if today >= s.MailPerDay {
			s.Log.Error("email codes stopped: MAIL_DAILY_LIMIT reached", "sent", today, "limit", s.MailPerDay)
			fail(w, http.StatusServiceUnavailable, "mail_busy", "no more email codes can be sent today, try WhatsApp or try again later")
			return
		}
		if today >= s.MailPerDay*4/5 {
			s.Log.Warn("email codes are close to MAIL_DAILY_LIMIT", "sent", today, "limit", s.MailPerDay)
		}
	}
	id, code, err := s.Store.NewEmailCode(r.Context(), email, purpose, memberID, now, emailCodeLife, emailCodesPerHour)
	if errors.Is(err, store.ErrTooManyCodes) {
		fail(w, http.StatusTooManyRequests, "too_many", err.Error())
		return
	}
	if err != nil {
		fail(w, http.StatusInternalServerError, "db", err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), emailSendTimeout)
	defer cancel()
	if err := s.Mail.Send(ctx, mail.Code(email, code, purpose == store.PurposeAdd)); err != nil {
		s.Log.Error("email code not sent", "err", err)
		if err := s.Store.DropEmailCode(context.WithoutCancel(r.Context()), id); err != nil {
			s.Log.Error("drop unsent email code", "err", err)
		}
		fail(w, http.StatusBadGateway, "mail_failed", "the email could not be sent, try again in a minute")
		return
	}
	sent = true
	// A new code gives this client its wrong tries for the email back.
	s.emailWrong.forget(asker)
	writeJSON(w, http.StatusOK, map[string]any{"sent": true, "email": email, "expires_at": now.Add(emailCodeLife), "resend_after": emailResendAfter})
}

// useCode checks a typed code and answers the error itself when it does not work.
func (s *Server) useCode(w http.ResponseWriter, r *http.Request, email, purpose string, memberID int64, code string) bool {
	code = strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' {
			return -1
		}
		return r
	}, code)
	if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
		fail(w, http.StatusBadRequest, "bad_code", "the code is 6 digits")
		return false
	}
	now := time.Now()
	client := loginKey(s.clientAddr(r))
	asker := purpose + " " + email + " " + client
	// Each try is counted before it is checked, in one step, so tries sent at once cannot all
	// slip under the limits; tries that turn out not to be wrong are given back.
	if !s.emailTries.takeUpTo(client, now, emailTriesPerClient) {
		fail(w, http.StatusTooManyRequests, "too_many", "too many tries from here, try again later")
		return false
	}
	if !s.emailWrong.takeUpTo(asker, now, emailWrongPerAsker) {
		s.emailTries.giveBack(client)
		fail(w, http.StatusTooManyRequests, "locked", store.ErrCodeLocked.Error())
		return false
	}
	emailLeft, err := s.Store.UseEmailCode(r.Context(), email, purpose, memberID, code, now, emailCodeTries)
	if err == nil {
		s.emailTries.giveBack(client)
	}
	if !errors.Is(err, store.ErrCodeWrong) {
		s.emailWrong.giveBack(asker)
	}
	switch {
	case errors.Is(err, store.ErrCodeWrong):
		if left := min(emailWrongPerAsker-s.emailWrong.used(asker, now), emailLeft); left > 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad_code", "message": err.Error(), "tries_left": left})
		} else {
			fail(w, http.StatusTooManyRequests, "locked", store.ErrCodeLocked.Error())
		}
	case errors.Is(err, store.ErrCodeLocked):
		fail(w, http.StatusTooManyRequests, "locked", err.Error())
	case errors.Is(err, store.ErrCodeGone):
		fail(w, http.StatusBadRequest, "expired", "this code has expired or was used, ask for a new one")
	case err != nil:
		fail(w, http.StatusInternalServerError, "db", err.Error())
	default:
		return true
	}
	return false
}

// emailStart sends a 6-digit code to the email typed. The same code signs in to the shop the email
// belongs to, or makes a new shop for it.
func (s *Server) emailStart(w http.ResponseWriter, r *http.Request) {
	if !s.emailOn(w, r) {
		return
	}
	if _, email, ok := readEmailBody(w, r); ok {
		s.sendCode(w, r, email, store.PurposeLogin, 0)
	}
}

// emailVerify signs in with the code from the email: to the shop the email belongs to, or to a
// new shop made for it, with the same sessions as a WhatsApp sign-in.
func (s *Server) emailVerify(w http.ResponseWriter, r *http.Request) {
	if !s.emailOn(w, r) {
		return
	}
	body, email, ok := readEmailBody(w, r)
	if !ok {
		return
	}
	if body.Client != "app" && body.Client != "web" {
		fail(w, http.StatusBadRequest, "bad_client", "client is app or web")
		return
	}
	// The website's cookie may only be set for Kaya's own sign-in page.
	if body.Client == "web" && !sameOrigin(r) {
		fail(w, http.StatusForbidden, "cross_site", "sign in from Kaya's own page")
		return
	}
	if !s.useCode(w, r, email, store.PurposeLogin, 0, body.Code) {
		return
	}
	ctx := r.Context()
	shop, member, err := s.Store.MemberByEmail(ctx, email)
	isNew := false
	if err == nil && member == nil {
		shop, member, err = s.Store.CreateEmailShop(ctx, email)
		isNew = err == nil
		if errors.Is(err, store.ErrEmailTaken) {
			shop, member, err = s.Store.MemberByEmail(ctx, email)
		}
	}
	if err == nil && member == nil {
		err = store.ErrNotFound
	}
	if err != nil {
		fail(w, http.StatusInternalServerError, "db", err.Error())
		return
	}
	if isNew && s.Agent != nil {
		if err := s.Agent.WelcomeByEmail(ctx, shop.ID, body.Lang); err != nil {
			s.Log.Error("welcome email shop", "shop", shop.ID, "err", err)
		}
	} else if isNew {
		s.Notify(shop.ID)
	}
	token, err := s.startSession(w, r, shop.ID, member.ID, body.Client, deviceName(body.Device))
	if err != nil {
		fail(w, http.StatusInternalServerError, "db", err.Error())
		return
	}
	out := map[string]any{"status": "verified", "signed_in": true, "shop_id": shop.ID, "member_id": member.ID, "role": member.Role}
	if isNew {
		out["new"] = true
	}
	if token != "" {
		out["session"] = token
	}
	writeJSON(w, http.StatusOK, out)
}

// emailAdd sends a code to an email the signed-in owner wants to sign in with too.
func (s *Server) emailAdd(w http.ResponseWriter, r *http.Request) {
	x := sessionFrom(r.Context())
	if x.Role != store.RoleOwner {
		fail(w, http.StatusForbidden, "owner_only", "only the owner can add an email")
		return
	}
	if !s.emailOn(w, r) {
		return
	}
	if _, email, ok := readEmailBody(w, r); ok {
		s.sendCode(w, r, email, store.PurposeAdd, x.MemberID)
	}
}

// emailAddVerify saves the email once the owner types the code that was sent to it.
func (s *Server) emailAddVerify(w http.ResponseWriter, r *http.Request) {
	x := sessionFrom(r.Context())
	if x.Role != store.RoleOwner {
		fail(w, http.StatusForbidden, "owner_only", "only the owner can add an email")
		return
	}
	if !s.emailOn(w, r) {
		return
	}
	body, email, ok := readEmailBody(w, r)
	if !ok || !s.useCode(w, r, email, store.PurposeAdd, x.MemberID, body.Code) {
		return
	}
	old, err := s.Store.MemberEmail(r.Context(), x.ShopID, x.MemberID)
	if err != nil {
		fail(w, http.StatusInternalServerError, "db", err.Error())
		return
	}
	switch err := s.Store.SetMemberEmail(r.Context(), x.ShopID, x.MemberID, email); {
	case errors.Is(err, store.ErrEmailTaken):
		fail(w, http.StatusConflict, "email_taken", err.Error())
		return
	case err != nil:
		fail(w, http.StatusInternalServerError, "db", err.Error())
		return
	}
	if old != "" && old != email {
		whatsapp := true
		if shop, err := s.Store.Shop(r.Context(), x.ShopID); err == nil {
			whatsapp = !store.IsWebPhone(shop.Phone)
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), emailSendTimeout)
		defer cancel()
		if err := s.Mail.Send(ctx, mail.EmailChanged(old, email, whatsapp)); err != nil {
			s.Log.Error("email change notice not sent", "shop", x.ShopID, "err", err)
		}
	}
	if old != email && s.Agent != nil {
		s.Agent.EmailAdded(context.WithoutCancel(r.Context()), x.ShopID, email)
	}
	writeJSON(w, http.StatusOK, map[string]any{"email": email})
}
