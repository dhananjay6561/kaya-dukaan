// Package mail sends Kaya's few emails, the sign-in codes, over plain SMTP.
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	netmail "net/mail"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"
)

// Message is one email with a plain-text body and an optional HTML one.
type Message struct {
	To      string
	Subject string
	Text    string
	HTML    string
}

// Sender sends one email.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// Address cleans up a typed email to lowercase without spaces. ok is false for anything that is not
// one plain ASCII address with a dotted domain.
func Address(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" || len(s) > 254 || strings.ContainsAny(s, " \t\r\n<>()\",;:\\[]") {
		return "", false
	}
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return "", false
		}
	}
	a, err := netmail.ParseAddress(s)
	if err != nil || a.Name != "" || a.Address != s {
		return "", false
	}
	at := strings.LastIndexByte(s, '@')
	domain := s[at+1:]
	if at < 1 || !strings.Contains(domain, ".") || strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") || strings.Contains(domain, "..") {
		return "", false
	}
	return s, true
}

// SMTP sends through a mail server that offers STARTTLS (port 587, the default) or TLS from the
// start (port 465), like Gmail, Brevo or Resend.
type SMTP struct {
	Host    string
	Port    string
	User    string
	Pass    string
	from    *netmail.Address
	TLS     *tls.Config
	Timeout time.Duration
}

// NewSMTP checks the settings. from is "Kaya Dukaan <codes@example.com>" or a bare address.
func NewSMTP(host, port, user, pass, from string) (*SMTP, error) {
	if host == "" {
		return nil, errors.New("SMTP_HOST is empty")
	}
	if port == "" {
		port = "587"
	}
	if from == "" {
		from = user
	}
	a, err := netmail.ParseAddress(from)
	if err != nil {
		return nil, fmt.Errorf("MAIL_FROM is not an email address: %w", err)
	}
	if strings.ContainsAny(a.Name+a.Address, "\r\n") {
		return nil, errors.New("MAIL_FROM has a line break")
	}
	return &SMTP{Host: host, Port: port, User: user, Pass: pass, from: a, Timeout: 20 * time.Second}, nil
}

func (s *SMTP) Send(ctx context.Context, m Message) error {
	to, ok := Address(m.To)
	if !ok {
		return errors.New("not an email address")
	}
	raw, err := build(s.from, to, m, time.Now())
	if err != nil {
		return err
	}
	cfg := s.TLS
	if cfg == nil {
		cfg = &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}
	}
	addr := net.JoinHostPort(s.Host, s.Port)
	dialer := &net.Dialer{Timeout: s.Timeout}
	var conn net.Conn
	if s.Port == "465" {
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: cfg}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return err
	}
	deadline := time.Now().Add(s.Timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetDeadline(deadline)
	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()
	if s.Port != "465" {
		// The password and the code never cross the network in the clear.
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New("the mail server does not offer STARTTLS")
		}
		if err := c.StartTLS(cfg); err != nil {
			return err
		}
	}
	if s.User != "" {
		if err := c.Auth(smtp.PlainAuth("", s.User, s.Pass, s.Host)); err != nil {
			return err
		}
	}
	if err := c.Mail(s.from.Address); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(raw); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// build writes the message with its headers, as plain text, or plain text and HTML.
func build(from *netmail.Address, to string, m Message, now time.Time) ([]byte, error) {
	if strings.ContainsAny(m.Subject, "\r\n") {
		return nil, errors.New("the subject has a line break")
	}
	id := make([]byte, 12)
	_, _ = rand.Read(id)
	domain := from.Address[strings.LastIndexByte(from.Address, '@')+1:]
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\n", from.String())
	fmt.Fprintf(&b, "To: %s\r\n", to)
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", m.Subject))
	fmt.Fprintf(&b, "Date: %s\r\n", now.Format(time.RFC1123Z))
	fmt.Fprintf(&b, "Message-ID: <%s@%s>\r\n", hex.EncodeToString(id), domain)
	b.WriteString("MIME-Version: 1.0\r\n")
	if m.HTML == "" {
		b.WriteString("Content-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
		if err := writeQP(&b, m.Text); err != nil {
			return nil, err
		}
		return b.Bytes(), nil
	}
	mw := multipart.NewWriter(&b)
	fmt.Fprintf(&b, "Content-Type: multipart/alternative; boundary=%q\r\n\r\n", mw.Boundary())
	for _, part := range []struct{ kind, body string }{{"text/plain", m.Text}, {"text/html", m.HTML}} {
		w, err := mw.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {part.kind + "; charset=utf-8"},
			"Content-Transfer-Encoding": {"quoted-printable"},
		})
		if err != nil {
			return nil, err
		}
		if err := writeQP(w, part.body); err != nil {
			return nil, err
		}
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func writeQP(w interface{ Write([]byte) (int, error) }, s string) error {
	qp := quotedprintable.NewWriter(w)
	if _, err := qp.Write([]byte(strings.ReplaceAll(s, "\n", "\r\n"))); err != nil {
		return err
	}
	return qp.Close()
}

// Log writes emails to the server log instead of sending them (MAIL_DEV_LOG=true). Only for
// trying email sign-in on your own machine: anyone who reads the log can sign in.
type Log struct {
	Log *slog.Logger
}

func (l Log) Send(_ context.Context, m Message) error {
	l.Log.Warn("email not sent, MAIL_DEV_LOG is on", "to", m.To, "subject", m.Subject)
	return nil
}

// Code is the email with a sign-in code, in Hindi and English. add is for an owner adding this
// email to their shop.
func Code(to, code string, add bool) Message {
	hi, en := "Kaya Dukaan में लॉगिन करने के लिए यह कोड डालिए:", "Enter this code to sign in to Kaya Dukaan:"
	if add {
		hi, en = "यह ईमेल अपनी Kaya Dukaan दुकान में जोड़ने के लिए यह कोड डालिए:", "Enter this code to add this email to your shop on Kaya Dukaan:"
	}
	hiShare, enShare := "🔒 यह कोड किसी को मत बताइए, Kaya कभी यह कोड नहीं माँगेगी।", "🔒 Don't share this code with anyone; Kaya will never ask you for it."
	hiTime, enTime := "⏱️ यह 10 मिनट तक और एक ही बार चलेगा।", "⏱️ It works once, for 10 minutes."
	hiIgnore := "अगर आपने यह कोड नहीं माँगा, तो इस ईमेल को अनदेखा कीजिए।"
	enIgnore := "If you didn't ask for this code, you can ignore this email."
	text := "नमस्ते 🙏\n\n" + hi + "\n\n    " + code + "\n\n" + hiShare + "\n" + hiTime + "\n\n---\n\nHello 🙏\n\n" + en + "\n\n    " + code + "\n\n" + enShare + "\n" + enTime +
		"\n\n" + hiIgnore + "\n" + enIgnore + "\n"
	p := func(s string) string { return "<p>" + html.EscapeString(s) + "</p>" }
	box := `<p style="font:600 30px/1.2 ui-monospace,Menlo,monospace;letter-spacing:6px;color:#17633d;margin:18px 0">` + html.EscapeString(code) + `</p>`
	body := `<div style="font-family:Arial,sans-serif;font-size:15px;line-height:1.5;color:#16211b;max-width:480px">` +
		p("नमस्ते 🙏") + p(hi) + box + p(hiShare) + p(hiTime) + `<hr style="border:0;border-top:1px solid #e4e0d6;margin:20px 0">` +
		p("Hello 🙏") + p(en) + box + p(enShare) + p(enTime) +
		`<p style="color:#6b7280;font-size:13px">` + html.EscapeString(hiIgnore) + "<br>" + html.EscapeString(enIgnore) + "</p></div>"
	return Message{To: to, Subject: "Kaya Dukaan code: " + code, Text: text, HTML: body}
}

// Mask hides an address but its first letter and domain, as r*****@example.com.
func Mask(email string) string {
	if at := strings.LastIndexByte(email, '@'); at > 1 {
		return email[:1] + strings.Repeat("*", at-1) + email[at:]
	}
	return email
}

// EmailChanged tells the old address that a shop now signs in with another email, so an owner
// whose session was used by someone else hears about it. whatsapp is false for a shop with no
// WhatsApp, whose owner cannot sign in another way.
func EmailChanged(to, now string, whatsapp bool) Message {
	shown := Mask(now)
	hiAct := "🔒 अगर यह आपने नहीं किया, तो WhatsApp से लॉगिन करके मेन्यू में ईमेल बदलिए और अनजान डिवाइस साइन आउट कीजिए।"
	enAct := "🔒 If this wasn't you, sign in with WhatsApp, change the email from the menu and sign out any device you don't know."
	if !whatsapp {
		hiAct = "🔒 अगर यह आपने नहीं किया, तो तुरंत अपने Kaya Dukaan चलाने वालों से बात कीजिए: यह ईमेल अब इस दुकान में लॉगिन नहीं करता।"
		enAct = "🔒 If this wasn't you, contact whoever runs Kaya Dukaan for you right away: this email no longer signs in to the shop."
	}
	hi := []string{"नमस्ते 🙏", "आपकी Kaya Dukaan दुकान अब इस ईमेल से नहीं, " + shown + " से लॉगिन होती है।", hiAct}
	en := []string{"Hello 🙏", "Your Kaya Dukaan shop now signs in with " + shown + " instead of this email.", enAct}
	text := strings.Join(hi, "\n\n") + "\n\n---\n\n" + strings.Join(en, "\n\n") + "\n"
	var body strings.Builder
	body.WriteString(`<div style="font-family:Arial,sans-serif;font-size:15px;line-height:1.5;color:#16211b;max-width:480px">`)
	for i, part := range [][]string{hi, en} {
		if i > 0 {
			body.WriteString(`<hr style="border:0;border-top:1px solid #e4e0d6;margin:20px 0">`)
		}
		for _, l := range part {
			body.WriteString("<p>" + html.EscapeString(l) + "</p>")
		}
	}
	body.WriteString("</div>")
	return Message{To: to, Subject: "Kaya Dukaan: your sign-in email changed", Text: text, HTML: body.String()}
}
