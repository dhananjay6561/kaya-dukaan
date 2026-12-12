package web

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/store"
)

//go:embed admin
var adminFiles embed.FS

const (
	adminCookie     = "kd_admin"
	adminHostCookie = "__Host-kd_admin"
	adminSession    = 12 * time.Hour
	paidDays        = 30
)

const adminOff = `<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Kaya Dukaan admin</title><p>Set <code>ADMIN_PASSWORD</code> to enable the admin page.</p>
`

type adminAction struct {
	audit string
	run   func(ctx context.Context, st *store.Store, shopID int64) error
}

var adminActions = map[string]adminAction{
	"paid": {"mark_paid", func(ctx context.Context, st *store.Store, id int64) error {
		return st.MarkPaid(ctx, id, paidDays*24*time.Hour)
	}},
	"overdue": {"make_overdue", func(ctx context.Context, st *store.Store, id int64) error { return st.MakeOverdue(ctx, id) }},
	"suspend": {"make_suspended", func(ctx context.Context, st *store.Store, id int64) error { return st.MakeSuspended(ctx, id) }},
	"pause":   {"admin_pause", func(ctx context.Context, st *store.Store, id int64) error { return st.SetAdminPaused(ctx, id, true) }},
	"resume":  {"admin_resume", func(ctx context.Context, st *store.Store, id int64) error { return st.SetAdminPaused(ctx, id, false) }},
}

func (s *Server) adminRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin", s.adminPage)
	mux.HandleFunc("GET /admin/", s.adminPage)
	mux.HandleFunc("POST /api/admin/login", s.adminLogin)
	mux.HandleFunc("POST /api/admin/logout", s.admin(s.adminLogout))
	mux.HandleFunc("GET /api/admin/session", s.admin(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("GET /api/admin/shops", s.admin(s.adminShops))
	mux.HandleFunc("POST /api/admin/shops/{id}/{action}", s.admin(s.adminShopAction))
	mux.HandleFunc("GET /api/admin/audit", s.admin(s.adminAudit))
	mux.HandleFunc("GET /api/admin/events", s.admin(s.adminEvents))
}

func adminHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' https://fonts.googleapis.com; "+
		"font-src https://fonts.gstatic.com; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
}

func (s *Server) adminPage(w http.ResponseWriter, r *http.Request) {
	adminHeaders(w)
	if s.AdminPassword == "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(adminOff))
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/admin")
	name = strings.TrimPrefix(name, "/")
	if name == "" {
		name = "admin.html"
	}
	if name != "admin.html" && name != "admin.css" && name != "admin.js" {
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(adminFiles, "admin/"+name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", map[string]string{
		"admin.html": "text/html; charset=utf-8", "admin.css": "text/css; charset=utf-8", "admin.js": "text/javascript; charset=utf-8",
	}[name])
	_, _ = w.Write(data)
}

// sameOrigin is the CSRF check for state-changing admin calls: browsers send Sec-Fetch-Site, and
// otherwise the Origin must name this host. A request with neither is refused.
func sameOrigin(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" {
		return site == "same-origin"
	}
	u, err := url.Parse(r.Header.Get("Origin"))
	return err == nil && u.Host != "" && u.Host == r.Host
}

// clientAddr is where the request came from: the connection's address, or, when that is a proxy in
// TrustProxy, the last X-Forwarded-For entry, the one that proxy added. Entries before it are
// whatever the client sent, so they are never read.
func (s *Server) clientAddr(r *http.Request) netip.Addr {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		a, _ := netip.ParseAddr(r.RemoteAddr)
		return a.Unmap()
	}
	addr := peer.Addr().Unmap()
	for _, p := range s.TrustProxy {
		if !p.Contains(addr) {
			continue
		}
		if xff := r.Header.Values("X-Forwarded-For"); len(xff) > 0 {
			hops := strings.Split(xff[len(xff)-1], ",")
			if a, err := netip.ParseAddr(strings.TrimSpace(hops[len(hops)-1])); err == nil {
				return a.Unmap()
			}
		}
		break
	}
	return addr
}

func (s *Server) actor(r *http.Request) string { return "admin@" + s.clientAddr(r).String() }

// ParseTrustProxy reads TRUST_PROXY: the exact addresses (or CIDRs) a proxy connects from, comma
// separated, plus "loopback" for a tunnel on this machine. Anyone connecting from a trusted address
// picks their own client address, so there is no shortcut for whole private networks.
func ParseTrustProxy(v string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, part := range strings.Split(v, ",") {
		part = strings.TrimSpace(part)
		switch part {
		case "":
			continue
		case "loopback":
			out = append(out, netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128"))
			continue
		}
		if p, err := netip.ParsePrefix(part); err == nil {
			out = append(out, p.Masked())
			continue
		}
		a, err := netip.ParseAddr(part)
		if err != nil {
			return nil, fmt.Errorf("TRUST_PROXY entry %q is not an address, a CIDR or loopback; name the proxy's exact address", part)
		}
		out = append(out, netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()))
	}
	return out, nil
}

func (s *Server) admin(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		adminHeaders(w)
		if s.AdminPassword == "" {
			fail(w, http.StatusNotFound, "admin_off", "set ADMIN_PASSWORD to enable the admin page")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !sameOrigin(r) {
			fail(w, http.StatusForbidden, "cross_site", "admin changes must come from the admin page")
			return
		}
		if !s.adminAuthed(r) {
			fail(w, http.StatusUnauthorized, "login", "log in first")
			return
		}
		h(w, r)
	}
}

func (s *Server) adminMAC(issued, nonce string) string {
	pw := sha256.Sum256([]byte(s.AdminPassword))
	mac := hmac.New(sha256.New, s.AdminKey)
	fmt.Fprintf(mac, "kd-admin|%s|%s|%x", issued, nonce, pw)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *Server) adminTokenFor(issued int64) string {
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	at, nonce := strconv.FormatInt(issued, 10), base64.RawURLEncoding.EncodeToString(raw)
	return at + "." + nonce + "." + s.adminMAC(at, nonce)
}

// adminIssued reads a session cookie as issued.nonce.mac (issued in Unix milliseconds) and gives
// when it was issued. Changing ADMIN_PASSWORD ends every session.
func (s *Server) adminIssued(r *http.Request) (int64, bool) {
	c, err := r.Cookie(adminHostCookie)
	if err != nil {
		if c, err = r.Cookie(adminCookie); err != nil {
			return 0, false
		}
	}
	parts := strings.Split(c.Value, ".")
	if len(parts) != 3 || !hmac.Equal([]byte(parts[2]), []byte(s.adminMAC(parts[0], parts[1]))) {
		return 0, false
	}
	issued, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || time.Now().UnixMilli() >= issued+adminSession.Milliseconds() {
		return 0, false
	}
	return issued, true
}

// adminAuthed is a signed, unexpired session issued after the last logout. There is one admin, so a
// logout ends every session; its time is kept in the audit log, so this holds across restarts.
func (s *Server) adminAuthed(r *http.Request) bool {
	issued, ok := s.adminIssued(r)
	if !ok {
		return false
	}
	s.authMu.Lock()
	defer s.authMu.Unlock()
	cutoff, ok := s.cutoffLocked(r.Context())
	if !ok || issued <= cutoff {
		return false
	}
	s.maxIssued = max(s.maxIssued, issued)
	return true
}

// cutoffLocked is the last logout's time, which sessions must be issued after. It is read from the
// audit log once, then kept in memory. The caller holds authMu.
func (s *Server) cutoffLocked(ctx context.Context) (int64, bool) {
	if !s.cutoffLoaded && s.Store != nil {
		before, err := s.Store.AdminSessionsBefore(ctx)
		if err != nil {
			s.Log.Error("admin sessions cutoff", "err", err)
			return 0, false
		}
		s.sessionsBefore = max(s.sessionsBefore, before)
	}
	s.cutoffLoaded = true
	return s.sessionsBefore, true
}

func secure(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// sessionCookie is __Host- prefixed over https, so no subdomain or plain-http page can set it.
func sessionCookie(r *http.Request, value string, maxAge int) *http.Cookie {
	name := adminCookie
	if secure(r) {
		name = adminHostCookie
	}
	return &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: maxAge, HttpOnly: true, Secure: secure(r), SameSite: http.SameSiteStrictMode}
}

func (s *Server) adminLogin(w http.ResponseWriter, r *http.Request) {
	adminHeaders(w)
	if s.AdminPassword == "" {
		fail(w, http.StatusNotFound, "admin_off", "set ADMIN_PASSWORD to enable the admin page")
		return
	}
	if !sameOrigin(r) {
		fail(w, http.StatusForbidden, "cross_site", "log in from the admin page")
		return
	}
	key, now := loginKey(s.clientAddr(r)), time.Now()
	wait, attempt := s.logins.take(key, now)
	if wait > 0 {
		secs := int(math.Ceil(wait.Seconds()))
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		unit := "seconds"
		if secs == 1 {
			unit = "second"
		}
		fail(w, http.StatusTooManyRequests, "too_many", fmt.Sprintf("too many wrong passwords, try again in %d %s", secs, unit))
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body)
	got, want := sha256.Sum256([]byte(body.Password)), sha256.Sum256([]byte(s.AdminPassword))
	if subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
		if s.logins.auditFail(attempt, now) {
			s.audit(r, "login_failed", nil, map[string]int{"failures": attempt})
		}
		fail(w, http.StatusUnauthorized, "wrong_password", "wrong password")
		return
	}
	s.logins.done(key)
	s.authMu.Lock()
	cutoff, ok := s.cutoffLocked(r.Context())
	issued, fresh := sessionStamp(now.UnixMilli(), cutoff)
	if ok && fresh {
		s.maxIssued = max(s.maxIssued, issued)
	}
	s.authMu.Unlock()
	if !ok {
		fail(w, http.StatusInternalServerError, "db", "could not read the last logout")
		return
	}
	if !fresh {
		at := time.UnixMilli(cutoff).UTC().Format(time.RFC3339)
		fail(w, http.StatusServiceUnavailable, "clock_behind", "this server's clock is more than 12 hours behind the last logout ("+at+"); fix the clock, or that logout line in admin_audit, then log in")
		return
	}
	http.SetCookie(w, sessionCookie(r, s.adminTokenFor(issued), int(adminSession.Seconds())))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true, "audited": s.audit(r, "login", nil, nil)})
}

// sessionStamp is when a login at now is stamped: after the last logout even when this clock is a
// little behind the one that logged out, or the logout was this millisecond. A stamp a whole session
// ahead is refused, so no session outlives its 12 hours by more than that.
func sessionStamp(now, cutoff int64) (int64, bool) {
	issued := max(now, cutoff+1)
	return issued, issued-now < adminSession.Milliseconds()
}

// adminLogout ends every admin session, including other browsers, and closes their streams. The
// sessions end in memory either way; when the audit line that keeps this across restarts cannot be
// written, the answer is an error saying so.
func (s *Server) adminLogout(w http.ResponseWriter, r *http.Request) {
	s.authMu.Lock()
	before := max(time.Now().UnixMilli(), s.sessionsBefore+1, s.maxIssued)
	s.sessionsBefore = before
	s.authMu.Unlock()
	s.dropAll(&s.adminSubs)
	http.SetCookie(w, sessionCookie(r, "", -1))
	if !s.audit(r, "logout", nil, map[string]int64{"sessions_before": before}) {
		fail(w, http.StatusInternalServerError, "logout_not_saved", "logout not saved: sessions end now but may come back after a restart")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true, "audited": true})
}

// audit writes an admin audit line, shows it on open admin pages and reports whether it was written.
// A failed write is logged and reported, never undoing the action it describes.
func (s *Server) audit(r *http.Request, action string, shopID *int64, detail any) bool {
	if s.Store == nil {
		return false
	}
	entry, err := s.Store.Audit(context.WithoutCancel(r.Context()), action, shopID, detail, s.actor(r))
	if err != nil {
		s.Log.Error("admin audit", "action", action, "err", err)
		return false
	}
	s.adminBroadcast(event(eventAdminAudit, map[string]any{"entry": entry}))
	return true
}

func (s *Server) adminShops(w http.ResponseWriter, r *http.Request) {
	o, err := s.Store.AdminShops(r.Context())
	if err != nil {
		fail(w, http.StatusInternalServerError, "db", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (s *Server) adminAudit(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.AuditLog(r.Context(), 50)
	if err != nil {
		fail(w, http.StatusInternalServerError, "db", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) adminShopAction(w http.ResponseWriter, r *http.Request) {
	act, ok := adminActions[r.PathValue("action")]
	if !ok {
		fail(w, http.StatusNotFound, "no_action", "unknown action")
		return
	}
	id, ok := s.shopID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	before, err := s.Store.AdminShop(ctx, id)
	if err != nil {
		fail(w, http.StatusInternalServerError, "db", err.Error())
		return
	}
	if before == nil {
		s.audit(r, act.audit, &id, map[string]any{"result": "refused: not found"})
		fail(w, http.StatusNotFound, "no_shop", "shop not found")
		return
	}
	err = act.run(ctx, s.Store, id)
	after, _ := s.Store.AdminShop(ctx, id)
	if after == nil {
		after = before
	}
	detail := map[string]any{"result": "ok", "before": before.Billing.Status, "after": after.Billing.Status}
	if after.Billing.PaidUntil != nil {
		detail["paid_until"] = after.Billing.PaidUntil
	}
	if act.audit == "mark_paid" {
		detail["days"] = paidDays
	}
	switch {
	case errors.Is(err, store.ErrDemoShop):
		detail["result"] = "refused: demo shop"
	case errors.Is(err, store.ErrNotFound):
		detail["result"] = "refused: not found"
	case err != nil:
		detail["result"] = "error"
	}
	audited := s.audit(r, act.audit, &id, detail)
	switch {
	case errors.Is(err, store.ErrDemoShop):
		fail(w, http.StatusConflict, "demo_shop", "the demo shop is never billed")
	case errors.Is(err, store.ErrNotFound):
		fail(w, http.StatusNotFound, "no_shop", "shop not found")
	case err != nil:
		fail(w, http.StatusInternalServerError, "db", err.Error())
	default:
		s.Notify(id)
		writeJSON(w, http.StatusOK, map[string]any{"shop": after, "audited": audited})
	}
}

func (s *Server) adminBroadcast(msg string) { s.send(&s.adminSubs, msg) }

// adminChanged queues a shop's admin row to be sent to open admin pages. Changes that arrive while a
// send is running are coalesced, so a burst of messages costs one query per shop.
func (s *Server) adminChanged(shopID int64) {
	s.mu.Lock()
	if len(s.adminSubs) == 0 || s.Store == nil {
		s.mu.Unlock()
		return
	}
	s.adminDirty[shopID] = true
	if s.adminBusy {
		s.mu.Unlock()
		return
	}
	s.adminBusy = true
	s.mu.Unlock()
	go s.flushAdmin()
}

func (s *Server) flushAdmin() {
	for {
		s.mu.Lock()
		if len(s.adminDirty) == 0 {
			s.adminBusy = false
			s.mu.Unlock()
			return
		}
		ids := make([]int64, 0, len(s.adminDirty))
		for id := range s.adminDirty {
			ids = append(ids, id)
		}
		clear(s.adminDirty)
		s.mu.Unlock()
		for _, id := range ids {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			row, err := s.Store.AdminShop(ctx, id)
			cancel()
			if err != nil {
				s.Log.Warn("admin row", "shop", id, "err", err)
				continue
			}
			msg := event(eventAdminShop, map[string]any{"shop": row})
			if row == nil {
				msg = event(eventAdminShopGone, map[string]any{"shop_id": id})
			}
			s.adminBroadcast(msg)
		}
	}
}

// adminEvents ends when the session does: on logout, and at the first message or ping after it
// expires.
func (s *Server) adminEvents(w http.ResponseWriter, r *http.Request) {
	s.stream(w, r, &s.adminSubs, nil, func() bool { return s.adminAuthed(r) })
}
