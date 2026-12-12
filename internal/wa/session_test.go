package wa

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

type fakeSession struct {
	id int

	mu           sync.Mutex
	linked       bool
	loggedIn     bool
	connected    bool
	phone        string
	qr           chan whatsmeow.QRChannelItem
	handlers     []whatsmeow.EventHandler
	disconnected int
	deleted      int
	pairCalls    []pairCall
	pairErr      error
	qrErr        error
	qrCtx        context.Context
	connCtx      context.Context
}

type pairCall struct {
	phone, browser string
	clientType     whatsmeow.PairClientType
}

func (f *fakeSession) AddEventHandler(h whatsmeow.EventHandler) uint32 {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.handlers = append(f.handlers, h)
	return uint32(len(f.handlers))
}

func (f *fakeSession) GetQRChannel(ctx context.Context) (<-chan whatsmeow.QRChannelItem, error) {
	f.mu.Lock()
	f.qrCtx = ctx
	f.mu.Unlock()
	if f.qrErr != nil {
		return nil, f.qrErr
	}
	return f.qr, nil
}

func (f *fakeSession) ConnectContext(ctx context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.connCtx = ctx
	f.connected = true
	return nil
}

func (f *fakeSession) Disconnect() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.connected = false
	f.disconnected++
}

func (f *fakeSession) IsConnected() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.connected
}

func (f *fakeSession) IsLoggedIn() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.loggedIn
}

func (f *fakeSession) PairPhone(_ context.Context, phone string, _ bool, ct whatsmeow.PairClientType, browser string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pairCalls = append(f.pairCalls, pairCall{phone: phone, browser: browser, clientType: ct})
	if f.pairErr != nil {
		return "", f.pairErr
	}
	return "ABCD-1234", nil
}

func (f *fakeSession) Linked() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.linked
}

func (f *fakeSession) OwnPhone() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.phone
}

func (f *fakeSession) DeleteDevice(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted++
	f.linked = false
	return nil
}

func (f *fakeSession) Raw() *whatsmeow.Client { return nil }

// link marks the session as paired the way whatsmeow does after a successful scan or code.
func (f *fakeSession) link(phone string) {
	f.mu.Lock()
	f.linked, f.loggedIn, f.phone = true, true, phone
	f.mu.Unlock()
}

func (f *fakeSession) emit(evt any) {
	f.mu.Lock()
	hs := append([]whatsmeow.EventHandler(nil), f.handlers...)
	f.mu.Unlock()
	for _, h := range hs {
		h(evt)
	}
}

func (f *fakeSession) counts() (disconnected, deleted int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.disconnected, f.deleted
}

// rig hands out a new unlinked session every time the client asks for one.
type rig struct {
	t        *testing.T
	mu       sync.Mutex
	sessions []*fakeSession
	next     func(n int) *fakeSession
}

func newRig(t *testing.T) (*rig, *Client) {
	r := &rig{t: t}
	c := newClient(slog.New(slog.NewTextHandler(io.Discard, nil)), nil, func(context.Context) (session, error) {
		r.mu.Lock()
		defer r.mu.Unlock()
		n := len(r.sessions)
		s := &fakeSession{id: n, qr: make(chan whatsmeow.QRChannelItem, 8)}
		if r.next != nil {
			if custom := r.next(n); custom != nil {
				s = custom
				s.id = n
			}
		}
		r.sessions = append(r.sessions, s)
		return s, nil
	})
	c.renewDelay = 10 * time.Millisecond
	c.waitQR = time.Second
	return r, c
}

func (r *rig) session(i int) *fakeSession {
	r.mu.Lock()
	defer r.mu.Unlock()
	if i >= len(r.sessions) {
		r.t.Fatalf("session %d was never created (have %d)", i, len(r.sessions))
	}
	return r.sessions[i]
}

func (r *rig) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.sessions)
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func settle() { time.Sleep(80 * time.Millisecond) }

func mustStart(t *testing.T, c *Client) {
	t.Helper()
	if err := c.Start(context.Background()); err != nil {
		t.Fatalf("start: %v", err)
	}
}

// The bug from the first real link: an expired session's leftover timeout fired after a newer
// session had linked, restarted the client and deleted the fresh device, so the phone hung.
func TestStaleTimeoutCannotUndoNewLink(t *testing.T) {
	r, c := newRig(t)
	mustStart(t, c)
	old := r.session(0)

	if err := c.Fresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	fresh := r.session(1)
	fresh.qr <- whatsmeow.QRChannelItem{Event: "code", Code: "2@fresh"}
	waitFor(t, "fresh qr", func() bool { return c.Status().QR == "2@fresh" })

	fresh.link("919800000001")
	fresh.qr <- whatsmeow.QRChannelItem{Event: "success"}
	waitFor(t, "linking", func() bool { return c.Status().State == "connecting" })

	old.qr <- whatsmeow.QRChannelItem{Event: "timeout"}
	settle()
	fresh.emit(&events.Connected{})
	settle()

	if got := r.count(); got != 2 {
		t.Fatalf("a stale timeout started a new session: %d sessions", got)
	}
	if !c.isCurrent(fresh) {
		t.Fatal("the linked session is no longer current")
	}
	if d, del := fresh.counts(); d != 0 || del != 0 {
		t.Fatalf("linked session was disconnected %d times and deleted %d times", d, del)
	}
	if st := c.Status(); st.State != "connected" || st.Phone != "919800000001" {
		t.Fatalf("want connected as 919800000001, got %+v", st)
	}
}

func TestStaleEventsFromOldSessionAreIgnored(t *testing.T) {
	r, c := newRig(t)
	mustStart(t, c)
	old := r.session(0)
	if err := c.Fresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	old.link("911111111111")
	old.emit(&events.Connected{})
	old.emit(&events.LoggedOut{})
	settle()
	if st := c.Status(); st.State != "qr" || st.Phone != "" {
		t.Fatalf("old session changed the status: %+v", st)
	}
	if r.count() != 2 {
		t.Fatalf("old session's logout started a new session: %d", r.count())
	}
}

func TestStaleQRCodeIsIgnored(t *testing.T) {
	r, c := newRig(t)
	mustStart(t, c)
	old := r.session(0)
	if err := c.Fresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	old.qr <- whatsmeow.QRChannelItem{Event: "code", Code: "2@old"}
	settle()
	if c.Status().QR == "2@old" {
		t.Fatal("a QR code from the replaced session was shown")
	}
}

func TestTimeoutRefreshesQR(t *testing.T) {
	r, c := newRig(t)
	mustStart(t, c)
	r.session(0).qr <- whatsmeow.QRChannelItem{Event: "timeout"}
	waitFor(t, "a fresh session", func() bool { return r.count() == 2 })
	waitFor(t, "qr state", func() bool { return c.Status().State == "qr" })
	if d, del := r.session(0).counts(); d != 1 || del != 0 {
		t.Fatalf("expired session: disconnected %d, deleted %d; want 1, 0", d, del)
	}
}

func TestRefreshStopsAfterBudgetAndFreshResetsIt(t *testing.T) {
	r, c := newRig(t)
	c.maxRenews = 2
	mustStart(t, c)
	for i := 0; i < 2; i++ {
		r.session(i).qr <- whatsmeow.QRChannelItem{Event: "timeout"}
		waitFor(t, "refresh", func() bool { return r.count() == i+2 })
	}
	r.session(2).qr <- whatsmeow.QRChannelItem{Event: "timeout"}
	settle()
	if r.count() != 3 || c.Status().State != "qr_expired" {
		t.Fatalf("refresh should stop after the budget: %d sessions, state %s", r.count(), c.Status().State)
	}
	if err := c.Fresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r.count() != 4 || c.Status().State != "qr" {
		t.Fatalf("Fresh should start a new session: %d sessions, state %s", r.count(), c.Status().State)
	}
	r.session(3).qr <- whatsmeow.QRChannelItem{Event: "timeout"}
	waitFor(t, "refresh after reset", func() bool { return r.count() == 5 })
}

func TestRestartKeepsLinkedDevice(t *testing.T) {
	r, c := newRig(t)
	r.next = func(n int) *fakeSession {
		s := &fakeSession{qr: make(chan whatsmeow.QRChannelItem, 8)}
		s.link("919800000002")
		return s
	}
	mustStart(t, c)
	s := r.session(0)
	s.emit(&events.Connected{})
	for _, f := range []func(context.Context) error{c.Repair, c.Fresh} {
		if err := f(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if r.count() != 1 {
		t.Fatalf("restart replaced a linked device: %d sessions", r.count())
	}
	if d, del := s.counts(); d != 0 || del != 0 {
		t.Fatalf("linked device disconnected %d, deleted %d", d, del)
	}
	if c.Status().State != "connected" {
		t.Fatalf("want connected, got %s", c.Status().State)
	}
}

func TestPairCodeStartsFreshSessionWhenExpired(t *testing.T) {
	r, c := newRig(t)
	c.maxRenews = 0
	mustStart(t, c)
	r.session(0).qr <- whatsmeow.QRChannelItem{Event: "timeout"}
	waitFor(t, "expiry", func() bool { return c.Status().State == "qr_expired" })

	code, err := c.PairCode(context.Background(), "+91 98000-00001")
	if err != nil {
		t.Fatal(err)
	}
	if code != "ABCD-1234" {
		t.Fatalf("code %q", code)
	}
	if len(r.session(0).pairCalls) != 0 {
		t.Fatal("asked the expired session for a code")
	}
	calls := r.session(1).pairCalls
	if len(calls) != 1 {
		t.Fatalf("want one code request on the fresh session, got %d", len(calls))
	}
	if calls[0].phone != "919800000001" || calls[0].browser != LinkBrowser || calls[0].clientType != whatsmeow.PairClientChrome {
		t.Fatalf("bad code request: %+v", calls[0])
	}
}

func TestPairCodeUsesWaitingSession(t *testing.T) {
	r, c := newRig(t)
	mustStart(t, c)
	if _, err := c.PairCode(context.Background(), "919800000001"); err != nil {
		t.Fatal(err)
	}
	if r.count() != 1 || len(r.session(0).pairCalls) != 1 {
		t.Fatalf("a waiting session should be used as is: %d sessions", r.count())
	}
}

func TestPairCodeRefusesWhenLinked(t *testing.T) {
	r, c := newRig(t)
	r.next = func(int) *fakeSession {
		s := &fakeSession{qr: make(chan whatsmeow.QRChannelItem, 8)}
		s.link("919800000002")
		return s
	}
	mustStart(t, c)
	r.session(0).emit(&events.Connected{})
	if _, err := c.PairCode(context.Background(), "919800000001"); !errors.Is(err, ErrAlreadyLinked) {
		t.Fatalf("want ErrAlreadyLinked, got %v", err)
	}
}

func TestPairCodeRejectsShortNumber(t *testing.T) {
	_, c := newRig(t)
	mustStart(t, c)
	if _, err := c.PairCode(context.Background(), "98000"); err == nil {
		t.Fatal("a number without country code was accepted")
	}
}

func TestPairCodePassesServerError(t *testing.T) {
	r, c := newRig(t)
	r.next = func(int) *fakeSession {
		return &fakeSession{qr: make(chan whatsmeow.QRChannelItem, 8), pairErr: errors.New("info query returned status 400: bad-request")}
	}
	mustStart(t, c)
	if _, err := c.PairCode(context.Background(), "919800000001"); err == nil {
		t.Fatal("a WhatsApp error was swallowed")
	}
}

func TestLinkBrowserFormat(t *testing.T) {
	ok := regexp.MustCompile(`^(Chrome|Firefox|Safari|Edge|Opera) \((Linux|Windows|Mac OS|Ubuntu|ChromeOS)\)$`)
	if !ok.MatchString(LinkBrowser) {
		t.Fatalf("WhatsApp rejects link codes unless the name reads \"Browser (OS)\"; got %q", LinkBrowser)
	}
}

func TestLoggedOutDeletesDeviceAndShowsNewQR(t *testing.T) {
	r, c := newRig(t)
	r.next = func(n int) *fakeSession {
		s := &fakeSession{qr: make(chan whatsmeow.QRChannelItem, 8)}
		if n == 0 {
			s.link("919800000001")
		}
		return s
	}
	mustStart(t, c)
	linked := r.session(0)
	linked.emit(&events.Connected{})
	linked.emit(&events.LoggedOut{})
	waitFor(t, "a new linking session", func() bool { return r.count() == 2 && c.Status().State == "qr" })
	if _, del := linked.counts(); del != 1 {
		t.Fatalf("logged-out device deleted %d times, want 1", del)
	}
	if c.Status().Phone != "" {
		t.Fatalf("status still shows the logged-out phone: %+v", c.Status())
	}
}

func TestConcurrentRefreshesStartOneSessionEach(t *testing.T) {
	r, c := newRig(t)
	mustStart(t, c)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = c.Fresh(context.Background())
			_, _ = c.PairCode(context.Background(), "919800000001")
		}()
	}
	wg.Wait()
	cur := c.current()
	if cur == nil || c.Status().State != "qr" {
		t.Fatalf("want a waiting session, got state %s", c.Status().State)
	}
	for i := 0; i < r.count(); i++ {
		s := r.session(i)
		if s == cur {
			continue
		}
		if d, _ := s.counts(); d == 0 {
			t.Fatalf("replaced session %d was left connected", i)
		}
	}
}

func TestNormalizePhone(t *testing.T) {
	for in, want := range map[string]string{"+91 98000 00001": "919800000001", "91-9800-000002": "919800000002", "919800000001": "919800000001"} {
		if got := NormalizePhone(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

func TestPairCodeRefusesWhileLinkedDeviceReconnects(t *testing.T) {
	r, c := newRig(t)
	r.next = func(int) *fakeSession {
		s := &fakeSession{qr: make(chan whatsmeow.QRChannelItem, 8)}
		s.link("919800000002")
		return s
	}
	mustStart(t, c)
	if c.Status().State != "connecting" {
		t.Fatalf("want connecting before the first Connected event, got %s", c.Status().State)
	}
	if _, err := c.PairCode(context.Background(), "919800000001"); !errors.Is(err, ErrAlreadyLinked) {
		t.Fatalf("want ErrAlreadyLinked, got %v", err)
	}
	if r.count() != 1 {
		t.Fatalf("a reconnecting linked device was replaced: %d sessions", r.count())
	}
}

func TestSessionErrorsSurface(t *testing.T) {
	_, c := newRig(t)
	c.newSession = func(context.Context) (session, error) { return nil, errors.New("database is down") }
	if err := c.Start(context.Background()); err == nil {
		t.Fatal("Start hid a session error")
	}
	if _, err := c.PairCode(context.Background(), "919800000001"); err == nil {
		t.Fatal("PairCode hid a session error")
	}
	if c.current() != nil {
		t.Fatal("a failed start left a session behind")
	}
}

func TestQRChannelErrorSurfaces(t *testing.T) {
	r, c := newRig(t)
	r.next = func(int) *fakeSession { return &fakeSession{qrErr: errors.New("websocket closed")} }
	if err := c.Start(context.Background()); err == nil {
		t.Fatal("a QR channel error was swallowed")
	}
}

func TestDisconnectThenReconnect(t *testing.T) {
	r, c := newRig(t)
	r.next = func(int) *fakeSession {
		s := &fakeSession{qr: make(chan whatsmeow.QRChannelItem, 8)}
		s.link("919800000002")
		return s
	}
	mustStart(t, c)
	s := r.session(0)
	s.emit(&events.Connected{})
	s.emit(&events.Disconnected{})
	if c.Status().State != "connecting" {
		t.Fatalf("want connecting after a drop, got %s", c.Status().State)
	}
	s.emit(&events.Connected{})
	if st := c.Status(); st.State != "connected" || st.Phone != "919800000002" {
		t.Fatalf("want connected again, got %+v", st)
	}
	if r.count() != 1 {
		t.Fatal("a network drop replaced the linked session")
	}
}

func TestConnectedOnUnlinkedSessionIgnored(t *testing.T) {
	r, c := newRig(t)
	mustStart(t, c)
	r.session(0).emit(&events.Connected{})
	if c.Status().State != "qr" {
		t.Fatalf("an unlinked session must stay in qr, got %s", c.Status().State)
	}
}

func TestQRCodesRotateWhileWaiting(t *testing.T) {
	r, c := newRig(t)
	mustStart(t, c)
	for _, code := range []string{"2@a", "2@b", "2@c"} {
		r.session(0).qr <- whatsmeow.QRChannelItem{Event: "code", Code: code}
		want := code
		waitFor(t, "qr "+code, func() bool { return c.Status().QR == want })
	}
}

func TestPairingErrorEventKeepsWaiting(t *testing.T) {
	r, c := newRig(t)
	mustStart(t, c)
	r.session(0).qr <- whatsmeow.QRChannelItem{Event: "err-unexpected-state", Error: errors.New("unexpected")}
	r.session(0).qr <- whatsmeow.QRChannelItem{Event: "code", Code: "2@after"}
	waitFor(t, "next qr after an error", func() bool { return c.Status().QR == "2@after" })
	if r.count() != 1 {
		t.Fatal("a pairing error event restarted the session")
	}
}

func TestSentIDsAreForgottenAfterAWhile(t *testing.T) {
	_, c := newRig(t)
	now := time.Now()
	c.mu.Lock()
	c.remember("old", now)
	c.remember("recent", now.Add(sentMemory/2))
	c.remember("new", now.Add(sentMemory+time.Second))
	_, old := c.sent["old"]
	_, recent := c.sent["recent"]
	n := len(c.sent)
	c.mu.Unlock()
	if old || !recent || n != 2 {
		t.Fatalf("old kept %v, recent kept %v, %d ids held; want only the last ten minutes", old, recent, n)
	}
}

type logLines struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *logLines) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logLines) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func noServer(t *testing.T) *whatsmeow.MessengerConfig {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return &whatsmeow.MessengerConfig{WebsocketURL: "ws://" + addr + "/ws"}
}

func TestALinkedDeviceKeepsRetryingAFailedFirstConnectionAndSaysSo(t *testing.T) {
	var logs logLines
	s := newRealSession(&store.Device{ID: &types.JID{User: "919800000001", Device: 3, Server: types.DefaultUserServer}}, slog.New(slog.NewTextHandler(&logs, nil)))
	s.MessengerConfig = noServer(t)
	defer s.Disconnect()
	if err := s.ConnectContext(context.Background()); err != nil {
		t.Fatalf("a linked device's first connection gave up: %v", err)
	}
	deadline := time.Now().Add(8 * time.Second)
	for strings.Count(logs.String(), "whatsapp reconnect failed") < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("retrying stopped after %d failed tries", strings.Count(logs.String(), "whatsapp reconnect failed"))
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestAnUnlinkedDeviceGetsItsConnectionError(t *testing.T) {
	s := newRealSession(&store.Device{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	s.MessengerConfig = noServer(t)
	defer s.Disconnect()
	if err := s.ConnectContext(context.Background()); err == nil {
		t.Fatal("an unlinked device swallowed its connection error, and whatsmeow never retries it")
	}
}

func TestASessionStartedFromARequestOutlivesIt(t *testing.T) {
	r, c := newRig(t)
	mustStart(t, c)
	req, cancel := context.WithCancel(context.Background())
	if err := c.Fresh(req); err != nil {
		t.Fatal(err)
	}
	cancel()
	s := r.session(1)
	s.mu.Lock()
	qr, conn := s.qrCtx, s.connCtx
	s.mu.Unlock()
	if qr.Err() != nil || conn.Err() != nil {
		t.Fatal("the link started from the dashboard's request ended with the request, so linking by number could never finish")
	}
}

func TestKayasOwnMessageIsKnownByItsDevice(t *testing.T) {
	me := &types.JID{User: "919800000001", Device: 7, Server: types.DefaultUserServer}
	echo := types.MessageInfo{MessageSource: types.MessageSource{IsFromMe: true, Sender: types.JID{User: "919800000001", Device: 7, Server: types.DefaultUserServer}}}
	owner := types.MessageInfo{MessageSource: types.MessageSource{IsFromMe: true, Sender: types.JID{User: "919800000001", Server: types.DefaultUserServer}}}
	if !sentHere(echo, me) {
		t.Fatal("a late echo of Kaya's own message, its id forgotten, would be answered as the owner")
	}
	if sentHere(owner, me) {
		t.Fatal("the owner's message from their phone was taken for Kaya's own")
	}
	if sentHere(echo, nil) || sentHere(owner, &types.JID{User: "919800000001", Server: types.DefaultUserServer}) {
		t.Fatal("with no linked device id, nothing is Kaya's by device")
	}
}

func TestGroupsAndStatusesNeverReachTheChatQueue(t *testing.T) {
	r, c := newRig(t)
	mustStart(t, c)
	group := types.JID{User: "120363000000000001", Server: types.GroupServer}
	r.session(0).emit(&events.Message{Info: types.MessageInfo{MessageSource: types.MessageSource{Chat: group, IsGroup: true}}})
	r.session(0).emit(&events.Message{Info: types.MessageInfo{MessageSource: types.MessageSource{Chat: types.StatusBroadcastJID}}})
	if n := c.queue.size(); n != 0 {
		t.Fatalf("%d chats queued for messages Kaya never answers; a burst of statuses would hit the flood cap", n)
	}
	r.session(0).emit(&events.Message{Info: types.MessageInfo{MessageSource: types.MessageSource{Chat: types.JID{User: "919800000002", Server: types.DefaultUserServer}}}})
	if n := c.queue.size(); n != 1 {
		t.Fatalf("a direct message was not queued (%d chats)", n)
	}
}

func TestALaterSessionEndsWithTheClient(t *testing.T) {
	r, c := newRig(t)
	run, stop := context.WithCancel(context.Background())
	defer stop()
	if err := c.Start(run); err != nil {
		t.Fatal(err)
	}
	if err := c.Fresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	stop()
	s := r.session(1)
	s.mu.Lock()
	qr, conn := s.qrCtx, s.connCtx
	s.mu.Unlock()
	if qr.Err() == nil || conn.Err() == nil {
		t.Fatal("a session started by Fresh outlived the client's context, so shutdown would leave it running")
	}
}

func TestStatesAreTheWordsTheDashboardReads(t *testing.T) {
	words := map[State]string{
		Starting: "starting", Connecting: "connecting", WaitingQR: "qr",
		QRExpired: "qr_expired", Connected: "connected", LoggedOut: "logged_out",
	}
	for st, word := range words {
		if string(st) != word {
			t.Errorf("state %q is sent as %q; the dashboard reads %q", word, st, word)
		}
	}
}
