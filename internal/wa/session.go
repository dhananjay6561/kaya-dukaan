package wa

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	_ "github.com/lib/pq"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waCompanionReg"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
)

// LinkBrowser is how Kaya appears under Linked devices. WhatsApp rejects a link-by-code request
// unless this reads "Browser (OS)" with a common browser and OS.
const LinkBrowser = "Chrome (Linux)"

// session is the part of a WhatsApp connection the link lifecycle needs.
type session interface {
	AddEventHandler(handler whatsmeow.EventHandler) uint32
	GetQRChannel(ctx context.Context) (<-chan whatsmeow.QRChannelItem, error)
	ConnectContext(ctx context.Context) error
	Disconnect()
	IsConnected() bool
	IsLoggedIn() bool
	PairPhone(ctx context.Context, phone string, showPushNotification bool, clientType whatsmeow.PairClientType, clientDisplayName string) (string, error)
	Linked() bool
	OwnPhone() string
	DeleteDevice(ctx context.Context) error
	Raw() *whatsmeow.Client
}

type realSession struct{ *whatsmeow.Client }

func (r realSession) Linked() bool { return r.Store.ID != nil }

func (r realSession) OwnPhone() string {
	if r.Store.ID == nil {
		return ""
	}
	return r.Store.ID.User
}

func (r realSession) DeleteDevice(ctx context.Context) error { return r.Store.Delete(ctx) }

func (r realSession) Raw() *whatsmeow.Client { return r.Client }

// State is where the link is. The dashboard reads these words.
//
//	starting   -> connecting (stored device) or qr (new device)
//	qr         -> qr (next code), connecting (scanned or code entered), qr_expired (codes ran out)
//	qr_expired -> qr (automatic refresh while the budget lasts, or Fresh)
//	connecting -> connected
//	connected  -> connecting (connection dropped)
//	any        -> logged_out (removed on the phone) -> qr
type State string

const (
	Starting   State = "starting"
	Connecting State = "connecting"
	WaitingQR  State = "qr"
	QRExpired  State = "qr_expired"
	Connected  State = "connected"
	LoggedOut  State = "logged_out"
)

// Client keeps one linked WhatsApp device. The owner talks to that number; Kaya answers there and
// sends orders and reminders from it.
type Client struct {
	log        *slog.Logger
	handler    Handler
	newSession func(ctx context.Context) (session, error)
	renewDelay time.Duration
	maxRenews  int
	waitQR     time.Duration

	life sync.Mutex // serialises starting, restarting and logging out
	run  context.Context

	mu      sync.RWMutex
	sess    session
	state   State
	qr      string
	me      string
	started time.Time
	sent    map[types.MessageID]time.Time
	renews  int
	queue   *chatQueue

	// OnFail is the reply to a message Kaya could not handle, "" for none. retryWaits are the
	// pauses before handling a message again after ErrTryAgain.
	OnFail     func(err error) string
	retryWaits []time.Duration
}

func New(ctx context.Context, dbURL string, log *slog.Logger, handler Handler) (*Client, error) {
	name := "Kaya Dukaan"
	store.DeviceProps.Os = &name
	store.DeviceProps.PlatformType = waCompanionReg.DeviceProps_DESKTOP.Enum()
	container, err := sqlstore.New(ctx, "postgres", dbURL, waLog.Noop)
	if err != nil {
		return nil, fmt.Errorf("whatsapp store: %w", err)
	}
	newSession := func(ctx context.Context) (session, error) {
		device, err := container.GetFirstDevice(ctx)
		if err != nil {
			return nil, err
		}
		return newRealSession(device, log), nil
	}
	return newClient(log, handler, newSession), nil
}

// newRealSession keeps retrying a linked device's first connection that failed for network
// reasons, so a device that starts while the network is down connects when it comes back instead
// of staying in connecting. whatsmeow never retries an unlinked device, so that error is returned
// as before. Each failed retry is logged, since whatsmeow's own log is off.
func newRealSession(device *store.Device, log *slog.Logger) realSession {
	cli := whatsmeow.NewClient(device, waLog.Noop)
	cli.InitialAutoReconnect = device.ID != nil
	cli.AutoReconnectHook = func(err error) bool {
		log.Warn("whatsapp reconnect failed, trying again", "err", err)
		return true
	}
	return realSession{cli}
}

func newClient(log *slog.Logger, handler Handler, newSession func(ctx context.Context) (session, error)) *Client {
	return &Client{
		log: log, handler: handler, newSession: newSession,
		renewDelay: 2 * time.Second, maxRenews: 6, waitQR: 5 * time.Second,
		state: Starting, sent: map[types.MessageID]time.Time{}, queue: newChatQueue(time.Minute),
		retryWaits: []time.Duration{2 * time.Second, 8 * time.Second, 30 * time.Second},
	}
}

type Status struct {
	State string `json:"state"`
	QR    string `json:"qr,omitempty"`
	Phone string `json:"phone,omitempty"`
}

func (c *Client) Status() Status {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return Status{State: string(c.state), QR: c.qr, Phone: c.me}
}

func (c *Client) currentState() State {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.state
}

func (c *Client) setState(state State, qr string) {
	c.mu.Lock()
	c.state, c.qr = state, qr
	c.mu.Unlock()
}

func (c *Client) current() session {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.sess
}

func (c *Client) isCurrent(s session) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.sess == s
}

// raw returns the current whatsmeow client for messaging; callers hold c.mu.
func (c *Client) raw() *whatsmeow.Client {
	if c.sess == nil {
		return nil
	}
	return c.sess.Raw()
}

func (c *Client) Connected() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.sess != nil && c.state == Connected && c.sess.IsConnected()
}

// Start connects the stored device, or starts linking a new one. Every session, including the ones
// Fresh, Repair and PairCode start later, lives as long as ctx.
func (c *Client) Start(ctx context.Context) error {
	c.life.Lock()
	defer c.life.Unlock()
	c.run = ctx
	return c.start(ctx)
}

// start makes a new session; ctx only bounds finding the stored device. Callers hold c.life.
func (c *Client) start(ctx context.Context) error {
	s, err := c.newSession(ctx)
	if err != nil {
		return err
	}
	ctx = c.run
	if ctx == nil {
		ctx = context.Background()
	}
	s.AddEventHandler(func(evt any) { c.onEvent(ctx, s, evt) })
	c.mu.Lock()
	c.sess = s
	c.started = time.Now()
	c.mu.Unlock()
	if !s.Linked() {
		return c.pair(ctx, s)
	}
	c.setState(Connecting, "")
	return s.ConnectContext(ctx)
}

// pair shows QR codes for s. Every event is checked against the current session, so a timer or
// channel left over from an earlier session can never touch a newer one.
func (c *Client) pair(ctx context.Context, s session) error {
	ch, err := s.GetQRChannel(ctx)
	if err != nil {
		return err
	}
	if err := s.ConnectContext(ctx); err != nil {
		return err
	}
	c.setState(WaitingQR, "")
	go func() {
		for item := range ch {
			if !c.isCurrent(s) {
				return
			}
			switch item.Event {
			case "code":
				c.setState(WaitingQR, item.Code)
			case "success":
				c.mu.Lock()
				c.state, c.qr, c.renews = Connecting, "", 0
				c.mu.Unlock()
				c.log.Info("whatsapp linked")
				return
			case "timeout":
				c.mu.Lock()
				c.state, c.qr = QRExpired, ""
				c.renews++
				again := c.renews <= c.maxRenews
				c.mu.Unlock()
				if again {
					go c.renewAfter(s)
				}
				return
			default:
				if item.Error != nil {
					c.log.Warn("whatsapp pairing", "event", item.Event, "err", item.Error)
				}
			}
		}
	}()
	return nil
}

func (c *Client) renewAfter(s session) {
	time.Sleep(c.renewDelay)
	c.life.Lock()
	defer c.life.Unlock()
	if !c.isCurrent(s) || c.currentState() != QRExpired {
		return
	}
	if err := c.restart(context.Background(), s); err != nil {
		c.log.Warn("whatsapp qr refresh failed", "err", err)
	}
}

var ErrAlreadyLinked = errors.New("whatsapp is already linked")

// PairCode links by phone number instead of QR: WhatsApp on that phone asks for this 8-character code
// under Linked devices → Link with phone number instead. An expired session is replaced first.
func (c *Client) PairCode(ctx context.Context, phone string) (string, error) {
	phone = NormalizePhone(phone)
	if len(phone) < 10 {
		return "", fmt.Errorf("phone number needs the country code, like 919812345678")
	}
	if cur := c.current(); cur != nil && cur.Linked() {
		return "", ErrAlreadyLinked
	}
	switch c.currentState() {
	case Connected:
		return "", ErrAlreadyLinked
	case WaitingQR:
	default:
		if err := c.Fresh(ctx); err != nil {
			return "", err
		}
		deadline := time.Now().Add(c.waitQR)
		for c.currentState() != WaitingQR {
			if time.Now().After(deadline) {
				return "", fmt.Errorf("whatsapp did not get ready to link (state %s)", c.Status().State)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	s := c.current()
	if s == nil {
		return "", fmt.Errorf("whatsapp not started")
	}
	return s.PairPhone(ctx, phone, true, whatsmeow.PairClientChrome, LinkBrowser)
}

// NormalizePhone keeps only digits: "+91 98000-00001" -> "919800000001".
func NormalizePhone(phone string) string {
	var b strings.Builder
	for _, r := range phone {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Repair replaces an unlinked or expired session. A linked, logged-in device is left alone.
func (c *Client) Repair(ctx context.Context) error {
	c.life.Lock()
	defer c.life.Unlock()
	return c.restart(ctx, c.current())
}

// Fresh is Repair on request: it also resets the automatic QR refresh budget.
func (c *Client) Fresh(ctx context.Context) error {
	c.life.Lock()
	defer c.life.Unlock()
	c.mu.Lock()
	c.renews = 0
	c.mu.Unlock()
	return c.restart(ctx, c.current())
}

// restart never deletes a device; only a logout from the phone does that.
func (c *Client) restart(ctx context.Context, old session) error {
	if old != nil {
		if old.Linked() && old.IsLoggedIn() {
			return nil
		}
		old.Disconnect()
	}
	return c.start(ctx)
}

func (c *Client) onEvent(ctx context.Context, s session, evt any) {
	if !c.isCurrent(s) {
		return
	}
	switch e := evt.(type) {
	case *events.Connected:
		if !s.Linked() {
			return
		}
		c.mu.Lock()
		c.state, c.qr, c.renews, c.me = Connected, "", 0, s.OwnPhone()
		c.mu.Unlock()
		c.log.Info("whatsapp connected", "phone", s.OwnPhone())
	case *events.LoggedOut:
		c.mu.Lock()
		c.state, c.qr, c.me = LoggedOut, "", ""
		c.mu.Unlock()
		go c.relink(s)
	case *events.Disconnected:
		if c.currentState() == Connected {
			c.setState(Connecting, "")
		}
	case *events.Message:
		if e.Info.IsGroup || e.Info.Chat.Server == types.BroadcastServer {
			return
		}
		// One chat's messages are answered in the order they were sent.
		if c.queue.Push(e.Info.Chat.String(), func() { c.onMessage(ctx, e) }) == 1 {
			c.floodWarn(e.Info.Chat)
		}
	}
}

// relink runs after the phone removed Kaya from Linked devices: the dead device is deleted and
// linking starts again.
func (c *Client) relink(s session) {
	c.life.Lock()
	defer c.life.Unlock()
	if !c.isCurrent(s) {
		return
	}
	s.Disconnect()
	if s.Linked() {
		if err := s.DeleteDevice(context.Background()); err != nil {
			c.log.Warn("whatsapp delete device", "err", err)
		}
	}
	if err := c.start(context.Background()); err != nil {
		c.log.Warn("whatsapp re-link failed", "err", err)
	}
}
