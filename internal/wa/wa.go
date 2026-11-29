package wa

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	_ "github.com/lib/pq"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waCompanionReg"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
)

type Incoming struct {
	Phone     string
	Name      string
	Text      string
	Audio     []byte
	AudioMime string
}

type Outgoing struct {
	Text    string
	Voice   []byte // OGG/Opus voice note, optional
	Seconds uint32
}

type Handler func(ctx context.Context, in Incoming) (*Outgoing, error)

// Client keeps one linked WhatsApp device. The owner talks to that number; Kaya answers there and
// sends orders and reminders from it.
type Client struct {
	log       *slog.Logger
	container *sqlstore.Container
	handler   Handler

	mu      sync.RWMutex
	cli     *whatsmeow.Client
	state   string
	qr      string
	me      string
	started time.Time
	sent    map[types.MessageID]bool
	renews  int
}

func New(ctx context.Context, dbURL string, log *slog.Logger, handler Handler) (*Client, error) {
	name := "Kaya Dukaan"
	store.DeviceProps.Os = &name
	store.DeviceProps.PlatformType = waCompanionReg.DeviceProps_DESKTOP.Enum()
	container, err := sqlstore.New(ctx, "postgres", dbURL, waLog.Noop)
	if err != nil {
		return nil, fmt.Errorf("whatsapp store: %w", err)
	}
	return &Client{log: log, container: container, handler: handler, state: "starting", sent: map[types.MessageID]bool{}}, nil
}

type Status struct {
	State string `json:"state"`
	QR    string `json:"qr,omitempty"`
	Phone string `json:"phone,omitempty"`
}

func (c *Client) Status() Status {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return Status{State: c.state, QR: c.qr, Phone: c.me}
}

func (c *Client) setState(state, qr string) {
	c.mu.Lock()
	c.state, c.qr = state, qr
	c.mu.Unlock()
}

func (c *Client) Connected() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.cli != nil && c.state == "connected" && c.cli.IsConnected()
}

func (c *Client) Start(ctx context.Context) error {
	device, err := c.container.GetFirstDevice(ctx)
	if err != nil {
		return err
	}
	cli := whatsmeow.NewClient(device, waLog.Noop)
	cli.AddEventHandler(func(evt any) { c.onEvent(ctx, evt) })
	c.mu.Lock()
	c.cli = cli
	c.started = time.Now()
	c.mu.Unlock()

	if cli.Store.ID == nil {
		return c.pair(ctx, cli)
	}
	c.setState("connecting", "")
	return cli.ConnectContext(ctx)
}

func (c *Client) pair(ctx context.Context, cli *whatsmeow.Client) error {
	ch, err := cli.GetQRChannel(ctx)
	if err != nil {
		return err
	}
	if err := cli.ConnectContext(ctx); err != nil {
		return err
	}
	c.setState("qr", "")
	go func() {
		for item := range ch {
			if !c.isCurrent(cli) {
				return
			}
			switch item.Event {
			case "code":
				c.setState("qr", item.Code)
			case "success":
				c.mu.Lock()
				c.state, c.qr, c.renews = "connecting", "", 0
				c.mu.Unlock()
				c.log.Info("whatsapp linked")
				return
			case "timeout":
				c.setState("qr_expired", "")
				c.mu.Lock()
				c.renews++
				again := c.renews <= 6
				c.mu.Unlock()
				if again {
					go func() {
						time.Sleep(2 * time.Second)
						if !c.isCurrent(cli) || c.Status().State != "qr_expired" {
							return
						}
						if err := c.Repair(context.Background()); err != nil {
							c.log.Warn("whatsapp qr refresh failed", "err", err)
						}
					}()
				}
			default:
				if item.Error != nil {
					c.log.Warn("whatsapp pairing", "event", item.Event, "err", item.Error)
				}
			}
		}
	}()
	return nil
}

func (c *Client) isCurrent(cli *whatsmeow.Client) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.cli == cli
}

// PairCode links by phone number instead of QR: WhatsApp on that phone asks for this 8-character code
// under Linked devices → Link with phone number.
func (c *Client) PairCode(ctx context.Context, phone string) (string, error) {
	phone = strings.TrimPrefix(strings.ReplaceAll(phone, " ", ""), "+")
	if st := c.Status().State; st == "connected" {
		return "", fmt.Errorf("whatsapp is already linked")
	} else if st != "qr" {
		if err := c.Repair(ctx); err != nil {
			return "", err
		}
		for i := 0; i < 50 && c.Status().State != "qr"; i++ {
			time.Sleep(100 * time.Millisecond)
		}
	}
	c.mu.RLock()
	cli := c.cli
	c.mu.RUnlock()
	return cli.PairPhone(ctx, phone, true, whatsmeow.PairClientChrome, "Chrome (Linux)")
}

// Repair drops an expired or logged-out session and shows a fresh QR code.
func (c *Client) Repair(ctx context.Context) error {
	c.mu.Lock()
	old := c.cli
	c.mu.Unlock()
	return c.restart(ctx, old)
}

// Fresh starts a new linking session on request and resets the automatic refresh budget.
func (c *Client) Fresh(ctx context.Context) error {
	c.mu.Lock()
	c.renews = 0
	old := c.cli
	c.mu.Unlock()
	return c.restart(ctx, old)
}

func (c *Client) restart(ctx context.Context, old *whatsmeow.Client) error {
	if old != nil {
		if old.Store.ID != nil && old.IsLoggedIn() {
			return nil
		}
		old.Disconnect()
	}
	return c.Start(ctx)
}

func (c *Client) onEvent(ctx context.Context, evt any) {
	switch e := evt.(type) {
	case *events.Connected:
		c.mu.Lock()
		if c.cli == nil || c.cli.Store.ID == nil {
			c.mu.Unlock()
			return
		}
		c.state, c.qr, c.renews = "connected", "", 0
		if c.cli != nil && c.cli.Store.ID != nil {
			c.me = c.cli.Store.ID.User
		}
		c.mu.Unlock()
		c.log.Info("whatsapp connected", "phone", c.me)
	case *events.LoggedOut:
		c.setState("logged_out", "")
		go func() {
			c.mu.Lock()
			old := c.cli
			c.mu.Unlock()
			if old != nil {
				old.Disconnect()
				if old.Store.ID != nil {
					_ = old.Store.Delete(context.Background())
				}
			}
			if err := c.Start(context.Background()); err != nil {
				c.log.Warn("whatsapp re-pair failed", "err", err)
			}
		}()
	case *events.Disconnected:
		if c.Status().State == "connected" {
			c.setState("connecting", "")
		}
	case *events.Message:
		go c.onMessage(ctx, e)
	}
}

func (c *Client) onMessage(ctx context.Context, e *events.Message) {
	info := e.Info
	c.mu.Lock()
	cli, own, started := c.cli, c.sent[info.ID], c.started
	c.mu.Unlock()
	if own || info.IsGroup || info.Chat.Server == types.BroadcastServer || info.Timestamp.Before(started.Add(-time.Minute)) {
		return
	}
	if info.IsFromMe && !c.isSelfChat(ctx, cli, info.Chat) {
		return
	}
	msg := e.Message
	in := Incoming{Phone: c.phoneOf(ctx, cli, info.Sender, info.SenderAlt), Name: info.PushName}
	switch {
	case msg.GetAudioMessage() != nil:
		a := msg.GetAudioMessage()
		data, err := cli.Download(ctx, a)
		if err != nil {
			c.log.Warn("voice note download failed", "err", err)
			return
		}
		in.Audio, in.AudioMime = data, a.GetMimetype()
	case msg.GetConversation() != "":
		in.Text = msg.GetConversation()
	case msg.GetExtendedTextMessage().GetText() != "":
		in.Text = msg.GetExtendedTextMessage().GetText()
	default:
		return
	}
	_ = cli.MarkRead(ctx, []types.MessageID{info.ID}, time.Now(), info.Chat, info.Sender)
	_ = cli.SendChatPresence(ctx, info.Chat, types.ChatPresenceComposing, types.ChatPresenceMediaAudio)

	out, err := c.handler(ctx, in)
	_ = cli.SendChatPresence(ctx, info.Chat, types.ChatPresencePaused, "")
	if err != nil {
		c.log.Warn("handling whatsapp message failed", "err", err)
		return
	}
	if out == nil {
		return
	}
	to := info.Chat
	if len(out.Voice) > 0 {
		if err := c.sendVoice(ctx, to, out.Voice, out.Seconds); err != nil {
			c.log.Warn("voice reply failed", "err", err)
		}
	}
	if out.Text != "" {
		if err := c.send(ctx, to, &waE2E.Message{Conversation: proto.String(out.Text)}); err != nil {
			c.log.Warn("text reply failed", "err", err)
		}
	}
}

func (c *Client) isSelfChat(ctx context.Context, cli *whatsmeow.Client, chat types.JID) bool {
	if cli.Store.ID == nil {
		return false
	}
	if chat.User == cli.Store.ID.User {
		return true
	}
	if chat.Server == types.HiddenUserServer {
		if pn, err := cli.Store.LIDs.GetPNForLID(ctx, chat); err == nil && pn.User == cli.Store.ID.User {
			return true
		}
		if lid := cli.Store.LID; !lid.IsEmpty() && chat.User == lid.User {
			return true
		}
	}
	return false
}

func (c *Client) phoneOf(ctx context.Context, cli *whatsmeow.Client, sender, alt types.JID) string {
	if sender.Server == types.DefaultUserServer {
		return sender.User
	}
	if alt.Server == types.DefaultUserServer {
		return alt.User
	}
	if sender.Server == types.HiddenUserServer {
		if pn, err := cli.Store.LIDs.GetPNForLID(ctx, sender.ToNonAD()); err == nil && !pn.IsEmpty() {
			return pn.User
		}
		if lid := cli.Store.LID; !lid.IsEmpty() && sender.User == lid.User && cli.Store.ID != nil {
			return cli.Store.ID.User
		}
	}
	return sender.User
}

func (c *Client) send(ctx context.Context, to types.JID, m *waE2E.Message) error {
	c.mu.RLock()
	cli := c.cli
	c.mu.RUnlock()
	if cli == nil {
		return fmt.Errorf("whatsapp not started")
	}
	id := cli.GenerateMessageID()
	c.mu.Lock()
	c.sent[id] = true
	c.mu.Unlock()
	_, err := cli.SendMessage(ctx, to, m, whatsmeow.SendRequestExtra{ID: id})
	return err
}

func (c *Client) sendVoice(ctx context.Context, to types.JID, ogg []byte, seconds uint32) error {
	c.mu.RLock()
	cli := c.cli
	c.mu.RUnlock()
	up, err := cli.Upload(ctx, ogg, whatsmeow.MediaAudio)
	if err != nil {
		return err
	}
	return c.send(ctx, to, &waE2E.Message{AudioMessage: &waE2E.AudioMessage{
		URL:           proto.String(up.URL),
		DirectPath:    proto.String(up.DirectPath),
		MediaKey:      up.MediaKey,
		Mimetype:      proto.String("audio/ogg; codecs=opus"),
		FileEncSHA256: up.FileEncSHA256,
		FileSHA256:    up.FileSHA256,
		FileLength:    proto.Uint64(up.FileLength),
		Seconds:       proto.Uint32(seconds),
		PTT:           proto.Bool(true),
	}})
}

// SendText sends a message to a phone number (digits with country code).
func (c *Client) SendText(ctx context.Context, phone, text string) error {
	phone = strings.TrimPrefix(strings.ReplaceAll(phone, " ", ""), "+")
	return c.send(ctx, types.NewJID(phone, types.DefaultUserServer), &waE2E.Message{Conversation: proto.String(text)})
}

// SendVoice sends a voice note (and its text) to a phone number; used for the 9 pm summary.
func (c *Client) SendVoice(ctx context.Context, phone string, out *Outgoing) error {
	phone = strings.TrimPrefix(strings.ReplaceAll(phone, " ", ""), "+")
	to := types.NewJID(phone, types.DefaultUserServer)
	if len(out.Voice) > 0 {
		if err := c.sendVoice(ctx, to, out.Voice, out.Seconds); err != nil {
			return err
		}
	}
	return c.send(ctx, to, &waE2E.Message{Conversation: proto.String(out.Text)})
}
