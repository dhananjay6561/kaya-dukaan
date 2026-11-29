package wa

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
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

func (c *Client) onMessage(ctx context.Context, e *events.Message) {
	info := e.Info
	c.mu.Lock()
	cli, own, started := c.raw(), c.sent[info.ID], c.started
	c.mu.Unlock()
	if cli == nil || own || info.IsGroup || info.Chat.Server == types.BroadcastServer || info.Timestamp.Before(started.Add(-time.Minute)) {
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
	cli := c.raw()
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
