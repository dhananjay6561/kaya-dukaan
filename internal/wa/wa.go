package wa

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	kdstore "github.com/dhananjay6561/kaya-dukaan/internal/store"
)

// MaxAudioBytes is the biggest voice note Kaya downloads; a minute of a WhatsApp voice note is
// about 100 KB.
const MaxAudioBytes = 2 << 20

type Incoming struct {
	Phone     string
	Name      string
	Text      string
	Audio     []byte
	AudioMime string
	// TooBig is a voice note over MaxAudioBytes, which is not downloaded.
	TooBig bool
}

type Outgoing struct {
	Text    string
	Voice   []byte // OGG/Opus voice note, optional
	Seconds uint32
}

type Handler func(ctx context.Context, in Incoming) (*Outgoing, error)

// ErrTryAgain marks a handler error from before anything was saved, so the message can be handled
// again.
var ErrTryAgain = errors.New("nothing was saved")

func (c *Client) onMessage(ctx context.Context, e *events.Message) {
	info := e.Info
	c.mu.Lock()
	_, own := c.sent[info.ID]
	cli, started := c.raw(), c.started
	c.mu.Unlock()
	if cli == nil || own || sentHere(info, cli.Store.ID) || info.IsGroup || info.Chat.Server == types.BroadcastServer || info.Timestamp.Before(started.Add(-time.Minute)) {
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
		if a.GetFileLength() > MaxAudioBytes {
			in.TooBig, in.AudioMime = true, a.GetMimetype()
			break
		}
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
	_ = cli.SendChatPresence(ctx, info.Chat, types.ChatPresenceComposing, types.ChatPresenceMediaAudio)
	c.answer(ctx, in, func(out *Outgoing) {
		_ = cli.SendChatPresence(ctx, info.Chat, types.ChatPresencePaused, "")
		if out == nil {
			return
		}
		if len(out.Voice) > 0 {
			if err := c.sendVoice(ctx, info.Chat, out.Voice, out.Seconds); err != nil {
				c.log.Warn("voice reply failed", "err", err)
			}
		}
		if out.Text != "" {
			if err := c.send(ctx, info.Chat, &waE2E.Message{Conversation: proto.String(out.Text)}); err != nil {
				c.log.Warn("text reply failed", "err", err)
			}
		}
	}, func() { _ = cli.MarkRead(ctx, []types.MessageID{info.ID}, time.Now(), info.Chat, info.Sender) })
}

// answer handles in, sends what it says back with reply (nil for silence), and only then marks
// the message read, so blue ticks never show on a message Kaya has not handled.
func (c *Client) answer(ctx context.Context, in Incoming, reply func(*Outgoing), read func()) {
	reply(c.handle(ctx, in))
	read()
}

// handle runs the handler, again after a pause when it failed before saving anything, and turns a
// final failure into the OnFail reply, so a message is never silently lost. The blue ticks only
// show once it is handled.
func (c *Client) handle(ctx context.Context, in Incoming) *Outgoing {
	for try := 0; ; try++ {
		out, err := c.handler(ctx, in)
		if err == nil {
			return out
		}
		c.log.Warn("handling whatsapp message failed", "err", err, "try", try+1)
		if !errors.Is(err, ErrTryAgain) || try >= len(c.retryWaits) {
			if c.OnFail == nil {
				return nil
			}
			if text := c.OnFail(err); text != "" {
				return &Outgoing{Text: text}
			}
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(c.retryWaits[try]):
		}
	}
}

// sentHere reports a message this linked device sent itself, which needs no memory of its id: the
// owner's phone is device 0, and each linked device has its own number.
func sentHere(info types.MessageInfo, me *types.JID) bool {
	return info.IsFromMe && me != nil && me.Device != 0 && info.Sender.Device == me.Device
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
	cli := c.raw()
	c.mu.RUnlock()
	if cli == nil {
		return fmt.Errorf("whatsapp not started")
	}
	id := cli.GenerateMessageID()
	c.mu.Lock()
	c.remember(id, time.Now())
	c.mu.Unlock()
	_, err := cli.SendMessage(ctx, to, m, whatsmeow.SendRequestExtra{ID: id})
	return err
}

// floodWarn says once per flood that a chat's messages are being dropped.
func (c *Client) floodWarn(chat types.JID) {
	c.log.Warn("whatsapp chat flooded, dropping its messages until it catches up", "chat", kdstore.MaskPhone(chat.User), "waiting", maxWaiting)
}

// sentMemory is how long Kaya knows her own message when WhatsApp hands it back in the owner's
// chat with themselves.
const sentMemory = 10 * time.Minute

// remember notes a message Kaya sent and forgets the old ones; callers hold c.mu.
func (c *Client) remember(id types.MessageID, now time.Time) {
	for old, at := range c.sent {
		if now.Sub(at) > sentMemory {
			delete(c.sent, old)
		}
	}
	c.sent[id] = now
}

func (c *Client) sendVoice(ctx context.Context, to types.JID, ogg []byte, seconds uint32) error {
	c.mu.RLock()
	cli := c.raw()
	c.mu.RUnlock()
	if cli == nil {
		return fmt.Errorf("whatsapp not started")
	}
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
