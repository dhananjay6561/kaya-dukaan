package web

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/skip2/go-qrcode"

	"github.com/dhananjay6561/kaya-dukaan/internal/agent"
	"github.com/dhananjay6561/kaya-dukaan/internal/store"
)

const (
	startsPerClient = 20
	startsIn        = time.Hour
	startClients    = 10000
)

// startLimiter caps sign-up codes per client, so one person cannot fill the waiting list or keep
// replacing someone else's codes.
type startLimiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func (l *startLimiter) take(key string, now time.Time) bool {
	return l.takeUpTo(key, now, startsPerClient)
}

// takeUpTo is take with its own number per hour, for the email codes.
func (l *startLimiter) takeUpTo(key string, now time.Time, limit int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.prune(now)
	if len(l.hits[key]) >= limit || (len(l.hits[key]) == 0 && len(l.hits) >= startClients) {
		return false
	}
	l.hits[key] = append(l.hits[key], now)
	return true
}

// used is how many times key was taken in the last hour, for limits that count only failures.
func (l *startLimiter) used(key string, now time.Time) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.prune(now)
	return len(l.hits[key])
}

// giveBack undoes key's last take, for a code whose email could not be sent.
func (l *startLimiter) giveBack(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if n := len(l.hits[key]); n > 0 {
		l.hits[key] = l.hits[key][:n-1]
	}
}

func (l *startLimiter) forget(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, key)
}

func (l *startLimiter) prune(now time.Time) {
	if l.hits == nil {
		l.hits = map[string][]time.Time{}
	}
	for k, ts := range l.hits {
		kept := ts[:0]
		for _, t := range ts {
			if now.Sub(t) < startsIn {
				kept = append(kept, t)
			}
		}
		if len(kept) == 0 {
			delete(l.hits, k)
		} else {
			l.hits[k] = kept
		}
	}
}

func (s *Server) signupRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/auth/whatsapp/start", s.signupStart)
	mux.HandleFunc("POST /api/auth/whatsapp/status", s.signupStatus)
}

// signupStart gives the app or website a code to send to Kaya on WhatsApp from the number typed,
// and a wa.me link that opens the chat with the message filled in.
func (s *Server) signupStart(w http.ResponseWriter, r *http.Request) {
	if s.WA == nil || !s.WA.Connected() || s.WA.Status().Phone == "" {
		fail(w, http.StatusServiceUnavailable, "whatsapp_off", "Kaya's WhatsApp is not connected right now")
		return
	}
	var body struct {
		Phone string `json:"phone"`
		Lang  string `json:"lang"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body); err != nil {
		fail(w, http.StatusBadRequest, "bad_phone", "send the phone number as JSON: {\"phone\": \"9812345678\"}")
		return
	}
	now := time.Now()
	if _, ok := agent.SignupPhone(body.Phone); !ok {
		fail(w, http.StatusBadRequest, "bad_phone", agent.ErrBadPhone.Error())
		return
	}
	if !s.starts.take(loginKey(s.clientAddr(r)), now) {
		fail(w, http.StatusTooManyRequests, "too_many", "too many sign-up codes from here, try again later")
		return
	}
	st, err := s.Agent.StartSignupIn(body.Phone, body.Lang, now)
	switch {
	case errors.Is(err, agent.ErrBadPhone):
		fail(w, http.StatusBadRequest, "bad_phone", err.Error())
		return
	case errors.Is(err, agent.ErrBusy):
		fail(w, http.StatusTooManyRequests, "too_many", err.Error())
		return
	case err != nil:
		s.broke(w, "signup", err)
		return
	}
	kaya := s.WA.Status().Phone
	text := "KAYA " + st.Code
	link := "https://wa.me/" + kaya + "?text=" + strings.ReplaceAll(url.QueryEscape(text), "+", "%20")
	out := map[string]any{
		"token":       st.Token,
		"code":        st.Code,
		"phone":       st.Phone,
		"expires_at":  st.Expires,
		"kaya_number": kaya,
		"message":     text,
		"wa_link":     link,
	}
	// On a laptop the owner scans this with their phone to open the chat with the code filled in.
	if png, err := qrcode.Encode(link, qrcode.Medium, 320); err == nil {
		out["wa_qr"] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	}
	writeJSON(w, http.StatusOK, out)
}

// signupStatus tells the page that started a sign-up whether the code has arrived on WhatsApp.
func (s *Server) signupStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var body struct {
		Token  string `json:"token"`
		Client string `json:"client"`
		Device string `json:"device"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body); err != nil || body.Token == "" {
		fail(w, http.StatusBadRequest, "bad_token", "send the token from start as JSON")
		return
	}
	if body.Client != "" && body.Client != "app" && body.Client != "web" {
		fail(w, http.StatusBadRequest, "bad_client", "client is app or web")
		return
	}
	// The website's cookie may only be set for Kaya's own sign-up page.
	if body.Client == "web" && !sameOrigin(r) {
		fail(w, http.StatusForbidden, "cross_site", "sign in from Kaya's own page")
		return
	}
	now := time.Now()
	if body.Client == "" {
		writeJSON(w, http.StatusOK, s.Agent.SignupStatus(body.Token, now))
		return
	}
	st, first := s.Agent.SignupSession(body.Token, now)
	out := map[string]any{"status": st.Status}
	if st.Status == "verified" {
		out["shop_id"], out["member_id"], out["role"] = st.ShopID, st.MemberID, st.Role
		if st.New {
			out["new"] = true
		}
	}
	if first {
		token, err := s.startSession(w, r, st.ShopID, st.MemberID, body.Client, deviceName(body.Device))
		if errors.Is(err, store.ErrNotFound) {
			// The member left the shop between sending the code and this call: there is nothing to sign in to.
			writeJSON(w, http.StatusOK, map[string]any{"status": "expired"})
			return
		}
		if err != nil {
			s.Agent.SignupSessionFailed(body.Token)
			s.broke(w, "db", err)
			return
		}
		if token != "" {
			out["session"] = token
		}
		out["signed_in"] = true
	}
	writeJSON(w, http.StatusOK, out)
}
