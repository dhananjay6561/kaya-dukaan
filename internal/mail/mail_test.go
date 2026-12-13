package mail

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"html"
	"io"
	"math/big"
	"mime"
	"net"
	netmail "net/mail"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAddress(t *testing.T) {
	for in, want := range map[string]string{
		"ramesh@example.com":           "ramesh@example.com",
		"  Ramesh.Kirana@Example.COM ": "ramesh.kirana@example.com",
		"ramesh+shop@example.co.in":    "ramesh+shop@example.co.in",
		"":                             "",
		"ramesh":                       "",
		"ramesh@example":               "",
		"@example.com":                 "",
		"ramesh@.example.com":          "",
		"ramesh@example..com":          "",
		"ramesh@example.com.":          "",
		"Ramesh <ramesh@example.com>":  "",
		"ramesh@example.com\r\nBcc: x@example.com": "",
		"a@example.com, b@example.com":             "",
		"रमेश@example.com":                         "",
		strings.Repeat("a", 250) + "@example.com":  "",
	} {
		got, ok := Address(in)
		if got != want || ok != (want != "") {
			t.Errorf("Address(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestTheCodeEmailIsInHindiAndEnglish(t *testing.T) {
	m := Code("ramesh@example.com", "482913", false)
	if m.To != "ramesh@example.com" || !strings.Contains(m.Subject, "482913") {
		t.Fatalf("message %+v", m)
	}
	for _, want := range []string{"482913", "लॉगिन", "sign in", "10 मिनट", "10 minutes", "ignore this email"} {
		if !strings.Contains(m.Text, want) || !strings.Contains(m.HTML, want) {
			t.Errorf("the email is missing %q", want)
		}
	}
	add := Code("ramesh@example.com", "482913", true)
	if !strings.Contains(add.Text, "add this email to your shop") || strings.Contains(add.Text, "sign in to") {
		t.Fatalf("the add email: %s", add.Text)
	}
}

func TestTheCodeEmailPutsOneThoughtOnEachLine(t *testing.T) {
	m := Code("ramesh@example.com", "482913", false)
	lines := strings.Split(m.Text, "\n")
	has := func(want string) bool {
		for _, l := range lines {
			if strings.TrimSpace(l) == want {
				return true
			}
		}
		return false
	}
	for _, want := range []string{"नमस्ते 🙏", "Hello 🙏", "482913"} {
		if !has(want) {
			t.Errorf("no line of its own for %q:\n%s", want, m.Text)
		}
	}
	for _, start := range []string{"🔒 यह कोड किसी को मत बताइए", "⏱️ यह 10 मिनट", "🔒 Don't share this code", "⏱️ It works once, for 10 minutes"} {
		found := false
		for _, l := range lines {
			found = found || strings.HasPrefix(l, start)
		}
		if !found {
			t.Errorf("no line starts with %q:\n%s", start, m.Text)
		}
		if !strings.Contains(m.HTML, "<p>"+html.EscapeString(start)) {
			t.Errorf("the html has no paragraph starting with %q", start)
		}
	}
}

func TestBuildWritesSafeHeaders(t *testing.T) {
	from, _ := netmail.ParseAddress("Kaya Dukaan <codes@example.com>")
	raw, err := build(from, "ramesh@example.com", Message{Subject: "कोड 482913", Text: "line one\nline two", HTML: "<p>hi</p>"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	msg, err := netmail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	subject, _ := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if subject != "कोड 482913" || msg.Header.Get("To") != "ramesh@example.com" || !strings.Contains(msg.Header.Get("From"), "codes@example.com") {
		t.Fatalf("headers %v, subject %q", msg.Header, subject)
	}
	if !strings.HasSuffix(msg.Header.Get("Message-ID"), "@example.com>") || !strings.HasPrefix(msg.Header.Get("Content-Type"), "multipart/alternative") {
		t.Fatalf("headers %v", msg.Header)
	}
	if _, err := build(from, "ramesh@example.com", Message{Subject: "x\r\nBcc: someone@example.com"}, time.Now()); err == nil {
		t.Fatal("a subject with a line break was built")
	}
}

func TestNewSMTPChecksTheSettings(t *testing.T) {
	if _, err := NewSMTP("", "", "u", "p", "codes@example.com"); err == nil {
		t.Fatal("no host")
	}
	if _, err := NewSMTP("smtp.example.com", "", "u", "p", "not an address"); err == nil {
		t.Fatal("a bad MAIL_FROM")
	}
	s, err := NewSMTP("smtp.example.com", "", "codes@example.com", "p", "")
	if err != nil || s.Port != "587" || s.from.Address != "codes@example.com" {
		t.Fatalf("defaults: %+v (err %v)", s, err)
	}
}

// fakeSMTP is a mail server on localhost that records what it was sent.
type fakeSMTP struct {
	addr     string
	cert     *x509.Certificate
	starttls bool

	mu   sync.Mutex
	auth string
	from string
	rcpt string
	data string
	tls  bool
}

func newFakeSMTP(t *testing.T, starttls bool) *fakeSMTP {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "localhost"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	f := &fakeSMTP{addr: ln.Addr().String(), cert: cert, starttls: starttls}
	serverTLS := &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(conn, serverTLS)
		}
	}()
	return f
}

func (f *fakeSMTP) serve(conn net.Conn, cfg *tls.Config) {
	defer conn.Close()
	r, w := bufio.NewReader(conn), conn
	say := func(s string) { _, _ = io.WriteString(w, s+"\r\n") }
	secure := false
	say("220 fake ESMTP")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		cmd := strings.ToUpper(strings.SplitN(line, " ", 2)[0])
		switch cmd {
		case "EHLO":
			if !secure && f.starttls {
				say("250-fake\r\n250 STARTTLS")
			} else {
				say("250-fake\r\n250 AUTH PLAIN")
			}
		case "STARTTLS":
			say("220 go ahead")
			tc := tls.Server(conn, cfg)
			if tc.Handshake() != nil {
				return
			}
			conn, secure = tc, true
			r, w = bufio.NewReader(tc), tc
			f.mu.Lock()
			f.tls = true
			f.mu.Unlock()
		case "AUTH":
			parts := strings.Fields(line)
			raw, _ := base64.StdEncoding.DecodeString(parts[len(parts)-1])
			f.mu.Lock()
			f.auth = string(raw)
			f.mu.Unlock()
			say("235 ok")
		case "MAIL":
			f.mu.Lock()
			f.from = line
			f.mu.Unlock()
			say("250 ok")
		case "RCPT":
			f.mu.Lock()
			f.rcpt = line
			f.mu.Unlock()
			say("250 ok")
		case "DATA":
			say("354 go")
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				b.WriteString(l)
			}
			f.mu.Lock()
			f.data = b.String()
			f.mu.Unlock()
			say("250 queued")
		case "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func (f *fakeSMTP) sender(t *testing.T) *SMTP {
	t.Helper()
	host, port, _ := net.SplitHostPort(f.addr)
	s, err := NewSMTP(host, port, "codes@example.com", "app-password", "Kaya Dukaan <codes@example.com>")
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(f.cert)
	s.TLS = &tls.Config{RootCAs: roots, ServerName: host, MinVersion: tls.VersionTLS12}
	s.Timeout = 5 * time.Second
	return s
}

func TestSMTPSendsOverSTARTTLS(t *testing.T) {
	f := newFakeSMTP(t, true)
	if err := f.sender(t).Send(context.Background(), Code("ramesh@example.com", "482913", false)); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.tls || f.auth != "\x00codes@example.com\x00app-password" || !strings.Contains(f.from, "<codes@example.com>") || !strings.Contains(f.rcpt, "<ramesh@example.com>") {
		t.Fatalf("tls %v auth %q from %q rcpt %q", f.tls, f.auth, f.from, f.rcpt)
	}
	if !strings.Contains(f.data, "Subject: Kaya Dukaan code: 482913\r\n") || !strings.Contains(f.data, "To: ramesh@example.com\r\n") {
		t.Fatalf("data: %s", f.data)
	}
}

func TestSMTPRefusesAServerWithoutSTARTTLS(t *testing.T) {
	f := newFakeSMTP(t, false)
	if err := f.sender(t).Send(context.Background(), Code("ramesh@example.com", "482913", false)); err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("sent without STARTTLS: %v", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.auth != "" || f.data != "" {
		t.Fatalf("the password or the code went out in the clear: auth %q data %q", f.auth, f.data)
	}
}

func TestSMTPRefusesABadAddress(t *testing.T) {
	f := newFakeSMTP(t, true)
	if err := f.sender(t).Send(context.Background(), Message{To: "ramesh@example.com\r\nRCPT TO:<x@example.com>", Subject: "x", Text: "x"}); err == nil {
		t.Fatal("sent to an address with a line break")
	}
}

func TestTheChangeNoticeFitsAShopWithNoWhatsApp(t *testing.T) {
	m := EmailChanged("ramesh@example.com", "suresh@example.com", true)
	if m.To != "ramesh@example.com" || !strings.Contains(m.Text, "s*****@example.com") || strings.Contains(m.Text, "suresh@") || !strings.Contains(m.Text, "sign in with WhatsApp") {
		t.Fatalf("the notice: %s", m.Text)
	}
	web := EmailChanged("ramesh@example.com", "suresh@example.com", false)
	if strings.Contains(web.Text, "WhatsApp") || !strings.Contains(web.Text, "no longer signs in") {
		t.Fatalf("the notice for a shop with no whatsapp: %s", web.Text)
	}
}
