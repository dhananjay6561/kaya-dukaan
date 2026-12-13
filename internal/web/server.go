package web

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"net/http"
	"net/netip"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/skip2/go-qrcode"

	"github.com/dhananjay6561/kaya-dukaan/internal/agent"
	"github.com/dhananjay6561/kaya-dukaan/internal/billing"
	"github.com/dhananjay6561/kaya-dukaan/internal/groq"
	"github.com/dhananjay6561/kaya-dukaan/internal/mail"
	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
	"github.com/dhananjay6561/kaya-dukaan/internal/store"
	"github.com/dhananjay6561/kaya-dukaan/internal/voice"
	"github.com/dhananjay6561/kaya-dukaan/internal/wa"
)

//go:embed static
var static embed.FS

type Server struct {
	Store  *store.Store
	Agent  *agent.Agent
	Groq   *groq.Client // nil without GROQ_API_KEY
	TTS    *voice.TTS   // nil without ELEVENLABS_API_KEY
	WA     WhatsApp     // nil when WhatsApp is off
	Mail   mail.Sender  // nil without SMTP_HOST: email sign-in is off
	Log    *slog.Logger
	WAWant bool

	// MailPerDay caps the code emails sent in a day, to stay inside the mail plan; 0 is no cap.
	MailPerDay int

	// AdminPassword turns on /admin; AdminKey signs its session cookie (random per start when empty).
	AdminPassword string
	AdminKey      []byte
	// TrustProxy lists the proxies (like a local ngrok or cloudflared) whose X-Forwarded-For names
	// the client. Empty: the connection's own address is the client.
	TrustProxy []netip.Prefix
	// LoginRequired (WEB_LOGIN=required) lets the dashboard and the app see only the shop they signed
	// in to. Off, any page may open any shop, as in a demo.
	LoginRequired bool

	watchEvery time.Duration
	pingEvery  time.Duration
	// maxStreams and maxClientStreams cap open live streams in all and from one client; zero
	// means the defaults.
	maxStreams       int
	maxClientStreams int

	once       sync.Once
	mu         sync.Mutex
	subs       hub
	adminSubs  hub
	adminDirty map[int64]bool
	adminBusy  bool
	open       int
	openBy     map[string]int
	logins     loginLimiter
	starts     startLimiter
	// emailStarts and emailTries cap email codes asked for and failed per client; emailAskers and
	// emailWrong cap codes asked for and wrong codes typed per email and client.
	emailStarts startLimiter
	emailTries  startLimiter
	emailAskers startLimiter
	emailWrong  startLimiter

	authMu         sync.Mutex
	sessionsBefore int64
	cutoffLoaded   bool
	maxIssued      int64
}

// WhatsApp is the linked WhatsApp device as the server and the daily summary use it.
type WhatsApp interface {
	Status() wa.Status
	Fresh(ctx context.Context) error
	PairCode(ctx context.Context, phone string) (string, error)
	Connected() bool
	SendVoice(ctx context.Context, phone string, out *wa.Outgoing) error
}

// init sets up the live-update state once. WhatsApp may call Notify before Routes, so the maps are
// made under the lock and never replaced.
func (s *Server) init() {
	s.once.Do(func() {
		if s.AdminPassword != "" && len(s.AdminKey) == 0 {
			s.AdminKey = make([]byte, 32)
			_, _ = rand.Read(s.AdminKey)
		}
		s.mu.Lock()
		s.subs, s.adminSubs = hub{}, hub{}
		s.adminDirty = map[int64]bool{}
		s.mu.Unlock()
	})
}

func (s *Server) Routes() http.Handler {
	s.init()
	mux := http.NewServeMux()
	sub, _ := fs.Sub(static, "static")
	mux.Handle("GET /", http.FileServerFS(sub))
	mux.HandleFunc("GET /api/config", s.config)
	mux.HandleFunc("GET /api/shops", s.shops)
	mux.HandleFunc("POST /api/shops", s.newShop)
	mux.HandleFunc("GET /api/shops/{id}/state", s.shopGate(s.state))
	mux.HandleFunc("POST /api/shops/{id}/voice", s.shopGate(s.voice))
	mux.HandleFunc("POST /api/shops/{id}/say", s.shopGate(s.say))
	mux.HandleFunc("POST /api/shops/{id}/summary", s.ownerGate(s.summary))
	mux.HandleFunc("POST /api/shops/{id}/reset", s.shopGate(s.reset))
	mux.HandleFunc("POST /api/shops/{id}/lang", s.shopGate(s.setLang))
	mux.HandleFunc("GET /api/shops/{id}/audio/{audioId}", s.shopGate(s.audio))
	mux.HandleFunc("GET /api/shops/{id}/members", s.ownerGate(s.members))
	mux.HandleFunc("DELETE /api/shops/{id}/members/{memberId}", s.ownerGate(s.removeMember))
	mux.HandleFunc("POST /api/tts", s.loginGate(s.tts))
	mux.HandleFunc("GET /api/events", s.events)
	mux.HandleFunc("GET /api/whatsapp/qr.png", s.adminOnly(s.qr))
	mux.HandleFunc("POST /api/whatsapp/repair", s.adminOnly(s.repair))
	mux.HandleFunc("POST /api/whatsapp/pair-code", s.adminOnly(s.pairCode))
	s.adminRoutes(mux)
	s.signupRoutes(mux)
	s.emailRoutes(mux)
	s.authRoutes(mux)
	mux.HandleFunc("GET /healthz", s.healthz)
	return logRequests(s.Log, mux)
}

// healthz is ok only while the database answers, so a proxy or Docker sees an outage.
func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	if s.Store != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := s.Store.Ping(ctx); err != nil {
			s.Log.Warn("healthz: database not answering", "err", err)
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
	}
	_, _ = w.Write([]byte("ok"))
}

func logRequests(log *slog.Logger, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		h.ServeHTTP(w, r)
		if strings.HasPrefix(r.URL.Path, "/api/") && r.URL.Path != "/api/events" {
			log.Info("http", "method", r.Method, "path", r.URL.Path, "ms", time.Since(start).Milliseconds())
		}
	})
}

// eventType is a live event's "type". static/app.js and admin/admin.js switch on these, and a test
// checks they still do.
type eventType string

const (
	eventHello         eventType = "hello"
	eventShop          eventType = "shop"
	eventWhatsApp      eventType = "whatsapp"
	eventAdminShop     eventType = "admin_shop"
	eventAdminShopGone eventType = "admin_shop_gone"
	eventAdminAudit    eventType = "admin_audit"
)

var eventTypes = []eventType{eventHello, eventShop, eventWhatsApp, eventAdminShop, eventAdminShopGone, eventAdminAudit}

func event(typ eventType, fields map[string]any) string {
	m := map[string]any{"type": typ}
	maps.Copy(m, fields)
	raw, _ := json.Marshal(m)
	return string(raw)
}

// Notify tells every open dashboard that a shop changed.
func (s *Server) Notify(shopID int64) {
	s.broadcast(event(eventShop, map[string]any{"shop_id": shopID}))
	s.adminChanged(shopID)
}

// subBuffer is how far a page may fall behind. A page past it is dropped instead of missing events
// silently: it reconnects, and the hello makes it load everything again.
const subBuffer = 16

// subscriber is one open event stream; done is closed when the server drops it.
type subscriber struct {
	msgs chan string
	done chan struct{}
}

// hub is a set of open streams, guarded by Server.mu.
type hub map[*subscriber]struct{}

func (s *Server) join(h *hub) *subscriber {
	sub := &subscriber{msgs: make(chan string, subBuffer), done: make(chan struct{})}
	s.mu.Lock()
	(*h)[sub] = struct{}{}
	s.mu.Unlock()
	return sub
}

// Every live event goes to every open stream, so their number is what bounds that work.
const (
	defaultMaxStreams       = 500
	defaultMaxClientStreams = 50
)

// openStream takes a place for one more stream from client, and reports whether there was one.
func (s *Server) openStream(client string) bool {
	most, each := s.maxStreams, s.maxClientStreams
	if most <= 0 {
		most = defaultMaxStreams
	}
	if each <= 0 {
		each = defaultMaxClientStreams
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.openBy == nil {
		s.openBy = map[string]int{}
	}
	if s.open >= most || s.openBy[client] >= each {
		return false
	}
	s.open++
	s.openBy[client]++
	return true
}

func (s *Server) closeStream(client string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.open--
	if s.openBy[client]--; s.openBy[client] <= 0 {
		delete(s.openBy, client)
	}
}

func (s *Server) leave(h *hub, sub *subscriber) {
	s.mu.Lock()
	delete(*h, sub)
	s.mu.Unlock()
}

// send queues msg on every stream in h and drops the ones that are full.
func (s *Server) send(h *hub, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for sub := range *h {
		select {
		case sub.msgs <- msg:
		default:
			delete(*h, sub)
			close(sub.done)
		}
	}
}

// dropAll ends every stream in h.
func (s *Server) dropAll(h *hub) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for sub := range *h {
		delete(*h, sub)
		close(sub.done)
	}
}

// CloseStreams ends every shopkeeper and admin stream, so a shutdown does not wait on pages that
// stay open for good.
func (s *Server) CloseStreams() {
	s.dropAll(&s.subs)
	s.dropAll(&s.adminSubs)
}

func (s *Server) broadcast(msg string) { s.send(&s.subs, msg) }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": code, "message": msg})
}

// maxJSON is the most any JSON body may carry; a spoken line is a few hundred characters.
const maxJSON = 16 << 10

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	return json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSON)).Decode(v)
}

// tooLarge answers 413 when err says the body went over its limit, and reports whether it did.
func tooLarge(w http.ResponseWriter, err error) bool {
	var big *http.MaxBytesError
	if !errors.As(err, &big) {
		return false
	}
	fail(w, http.StatusRequestEntityTooLarge, "too_large", "request is too large")
	return true
}

func (s *Server) shopID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		fail(w, http.StatusBadRequest, "bad_shop", "shop id must be a number")
		return 0, false
	}
	return id, true
}

func (s *Server) config(w http.ResponseWriter, r *http.Request) {
	cfg := map[string]any{
		"stt":       "browser",
		"nlu":       "built-in",
		"tts":       "browser",
		"keys":      map[string]bool{"groq": s.Groq != nil, "elevenlabs": s.TTS != nil},
		"whatsapp":  map[string]any{"enabled": s.WA != nil, "wanted": s.WAWant},
		"undo_mins": 10,
	}
	if s.Groq != nil {
		cfg["stt"], cfg["nlu"] = "groq-whisper", "groq-llm"
	}
	if s.TTS != nil {
		cfg["tts"] = "elevenlabs"
	}
	if s.WA != nil {
		cfg["whatsapp"] = map[string]any{"enabled": true, "wanted": true, "status": s.waStatus(), "can_link": s.canLink(r)}
	}
	cfg["email"] = s.Mail != nil
	cfg["login"] = "open"
	if s.LoginRequired {
		cfg["login"] = "required"
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) shops(w http.ResponseWriter, r *http.Request) {
	if s.LoginRequired {
		s.signedIn(s.myShops)(w, r)
		return
	}
	list, err := s.Store.Shops(r.Context())
	if err != nil {
		s.broke(w, "db", err)
		return
	}
	out := make([]*store.Shop, 0, len(list))
	for i := range list {
		out = append(out, s.shopView(&list[i]))
	}
	writeJSON(w, http.StatusOK, out)
}

// shopView is a shop as a page sees it. Open, any page sees any shop, so the owner's number is
// masked like a helper's; the dashboard only needs to know there is one.
func (s *Server) shopView(shop *store.Shop) *store.Shop {
	if s.LoginRequired || shop == nil {
		return shop
	}
	v := *shop
	v.Phone = store.MaskPhone(v.Phone)
	return &v
}

// myShops is the shop list a signed-in page gets: its own shop.
func (s *Server) myShops(w http.ResponseWriter, r *http.Request) {
	shop, err := s.Store.Shop(r.Context(), sessionFrom(r.Context()).ShopID)
	if err != nil {
		s.broke(w, "db", err)
		return
	}
	list := []*store.Shop{}
	if shop != nil {
		list = append(list, shop)
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) newShop(w http.ResponseWriter, r *http.Request) {
	if s.LoginRequired {
		fail(w, http.StatusForbidden, "sign_up", "new shops sign up with WhatsApp or email")
		return
	}
	shop, err := s.Store.CreateShop(r.Context(), "web-"+strconv.FormatInt(time.Now().UnixNano(), 36))
	if err != nil {
		s.broke(w, "db", err)
		return
	}
	s.Notify(shop.ID)
	writeJSON(w, http.StatusCreated, s.shopView(shop))
}

func (s *Server) state(w http.ResponseWriter, r *http.Request) {
	id, ok := s.shopID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	shop, err := s.Store.Shop(ctx, id)
	if err != nil {
		s.broke(w, "db", err)
		return
	}
	if shop == nil {
		fail(w, http.StatusNotFound, "no_shop", "shop not found")
		return
	}
	out := map[string]any{"shop": s.shopView(shop)}
	var errs []error
	get := func(key string, f func() (any, error)) {
		v, err := f()
		if err != nil {
			errs = append(errs, err)
		}
		out[key] = v
	}
	get("customers", func() (any, error) { return s.Store.Customers(ctx, id) })
	get("entries", func() (any, error) { return s.Store.Entries(ctx, id, 40) })
	get("products", func() (any, error) { return s.Store.Products(ctx, id) })
	get("orders", func() (any, error) { return s.Store.Orders(ctx, id, 10) })
	get("reminders", func() (any, error) { return s.Store.Reminders(ctx, id, 10) })
	get("actions", func() (any, error) { return s.Store.Actions(ctx, id, 8) })
	get("messages", func() (any, error) { return s.Store.Messages(ctx, id, 60) })
	get("members", func() (any, error) { return s.memberList(ctx, shop) })
	get("today", func() (any, error) {
		n := time.Now().In(time.FixedZone("IST", 19800))
		return s.Store.Summary(ctx, id, time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, n.Location()))
	})
	if len(errs) > 0 {
		s.broke(w, "db", errors.Join(errs...))
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) sttPrompt(ctx context.Context, shopID int64) string {
	var names []string
	if cs, err := s.Store.Customers(ctx, shopID); err == nil {
		for _, c := range cs {
			names = append(names, c.Name)
			if len(c.Aliases) > 0 {
				names = append(names, c.Aliases[0])
			}
		}
	}
	return "रमेश भैया ने 260 उधार लिया। शर्मा जी ने 500 दे दिए। खाता, बाकी, जमा, आटा, चावल, ऑर्डर। " + strings.Join(names, ", ")
}

// Transcribe runs speech-to-text for a shop's voice note.
func (s *Server) Transcribe(ctx context.Context, shopID int64, audio []byte, filename, lang string) (*groq.Transcript, error) {
	if s.Groq == nil {
		return nil, errors.New("GROQ_API_KEY not set")
	}
	if voice.Silent(ctx, audio) {
		return &groq.Transcript{}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	return s.Groq.Transcribe(ctx, audio, filename, lang, s.sttPrompt(ctx, shopID))
}

// maxAudio is the biggest recording taken: minutes of speech, far more than one khata line needs.
const maxAudio = 4 << 20

var (
	errAudioTooLarge = errors.New("recording is too large")
	errNotAudio      = errors.New("recording is not audio")
)

// readForm parses a body of one recording and a few fields. On an error it answers, 413 past the
// limit, and reports false.
func readForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxAudio+maxJSON)
	if err := r.ParseMultipartForm(maxAudio + maxJSON); err != nil {
		if !tooLarge(w, err) {
			fail(w, http.StatusBadRequest, "bad_form", err.Error())
		}
		return false
	}
	return true
}

// audioRefused answers a recording that cannot be taken and reports whether it did.
func audioRefused(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, errAudioTooLarge):
		fail(w, http.StatusRequestEntityTooLarge, "too_large", "the recording is too long")
	case errors.Is(err, errNotAudio):
		fail(w, http.StatusUnsupportedMediaType, "not_audio", "send the recording as audio")
	default:
		return false
	}
	return true
}

func readAudio(r *http.Request) ([]byte, string, string, error) {
	f, hdr, err := r.FormFile("audio")
	if err != nil {
		return nil, "", "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxAudio+1))
	if err != nil {
		return nil, "", "", err
	}
	if len(data) > maxAudio {
		return nil, "", "", errAudioTooLarge
	}
	name := hdr.Filename
	mime := hdr.Header.Get("Content-Type")
	if base, _, _ := strings.Cut(mime, ";"); strings.TrimSpace(base) == "" || strings.EqualFold(strings.TrimSpace(base), "application/octet-stream") {
		mime = typeFor(name)
	}
	mime, ok := store.AudioType(mime)
	if !ok {
		return nil, "", "", errNotAudio
	}
	if name == "" || !strings.Contains(name, ".") {
		name = "note" + extFor(mime)
	}
	return data, mime, name, nil
}

// typeFor is the audio type a file name says, for a recording sent without one.
func typeFor(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".ogg", ".opus":
		return "audio/ogg"
	case ".m4a", ".mp4":
		return "audio/mp4"
	case ".mp3":
		return "audio/mpeg"
	case ".wav":
		return "audio/wav"
	}
	return "audio/webm"
}

func extFor(mime string) string {
	switch {
	case strings.Contains(mime, "ogg"):
		return ".ogg"
	case strings.Contains(mime, "mp4"), strings.Contains(mime, "m4a"), strings.Contains(mime, "aac"):
		return ".m4a"
	case strings.Contains(mime, "wav"):
		return ".wav"
	case strings.Contains(mime, "mpeg"), strings.Contains(mime, "mp3"):
		return ".mp3"
	}
	return ".webm"
}

// voice is the main path: a recorded voice note goes through Whisper, then the agent.
func (s *Server) voice(w http.ResponseWriter, r *http.Request) {
	id, ok := s.shopID(w, r)
	if !ok {
		return
	}
	if s.Groq == nil {
		fail(w, http.StatusPreconditionFailed, "key_not_set", "GROQ_API_KEY not set. Using the browser's speech recognition instead.")
		return
	}
	if !readForm(w, r) {
		return
	}
	ctx := r.Context()
	lang := r.FormValue("lang")
	if s.offLine(ctx, w, id, agent.Input{Text: "🎙️", Lang: sttLang(lang), Source: "web"}) {
		return
	}
	data, mime, name, err := readAudio(r)
	if audioRefused(w, err) {
		return
	}
	if err != nil {
		fail(w, http.StatusBadRequest, "no_audio", err.Error())
		return
	}
	var audioID *int64
	if aid, err := s.Store.SaveAudio(ctx, id, mime, data); errors.Is(err, store.ErrAudioQuota) {
		fail(w, http.StatusTooManyRequests, "audio_quota", agent.VoiceRefused("en", true))
		return
	} else if err != nil {
		s.broke(w, "db", err)
		return
	} else {
		audioID = &aid
	}
	t, err := s.Transcribe(ctx, id, data, name, sttLang(lang))
	if err != nil {
		s.Log.Warn("transcribe failed", "err", err)
		fail(w, http.StatusBadGateway, "stt_failed", "Speech-to-text failed. Try again, or type it.")
		return
	}
	who, err := s.writer(ctx, id)
	if err != nil {
		s.broke(w, "db", err)
		return
	}
	reply, err := s.Agent.Handle(ctx, id, agent.Input{Text: t.Text, Lang: t.Lang, STTConfidence: t.Confidence, AudioID: audioID, Source: "web", Member: who})
	if err != nil {
		s.broke(w, "agent", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"transcript": t.Text, "stt_confidence": t.Confidence, "lang": t.Lang, "engine": "groq-whisper", "reply": reply})
}

// offLine answers a suspended shop before any speech to text and reports whether it did. The
// reply is null while Kaya stays silent.
func (s *Server) offLine(ctx context.Context, w http.ResponseWriter, id int64, in agent.Input) bool {
	shop, err := s.Store.Shop(ctx, id)
	if err != nil {
		s.broke(w, "db", err)
		return true
	}
	if shop == nil {
		fail(w, http.StatusNotFound, "no_shop", "shop not found")
		return true
	}
	reply, suspended, err := s.Agent.SuspendedReply(ctx, shop, in)
	if err != nil {
		s.broke(w, "agent", err)
		return true
	}
	if suspended {
		writeJSON(w, http.StatusOK, map[string]any{"reply": reply})
	}
	return suspended
}

// settingsOff refuses a dashboard setting for a suspended shop, as WhatsApp answers the same words
// with the off line, and reports whether it did.
func (s *Server) settingsOff(ctx context.Context, w http.ResponseWriter, id int64) bool {
	shop, err := s.Store.Shop(ctx, id)
	switch {
	case err != nil:
		s.broke(w, "db", err)
	case shop == nil:
		fail(w, http.StatusNotFound, "no_shop", "shop not found")
	case shop.Billing.Status == billing.Suspended:
		fail(w, http.StatusForbidden, "suspended", agent.OffLine(shop.Lang))
	default:
		return false
	}
	return true
}

// writer is who a signed-in page writes as, so a helper's entries say so; nil without a session,
// and the dashboard then acts as the owner as before.
func (s *Server) writer(ctx context.Context, shopID int64) (*store.Member, error) {
	x := sessionFrom(ctx)
	if x == nil {
		return nil, nil
	}
	return s.Store.Member(ctx, shopID, x.MemberID)
}

func sttLang(uiLang string) string {
	if i := strings.Index(uiLang, "-"); i > 0 {
		uiLang = uiLang[:i]
	}
	if uiLang == "auto" {
		return ""
	}
	return uiLang
}

// sayOrigins are what a message to say may be saved as coming from: the dashboard's "web", "typed"
// and "tap", and "whatsapp", which the browser tests use to stand in for a phone. Anything else is
// saved as "web".
var sayOrigins = map[string]bool{"web": true, "typed": true, "tap": true, "whatsapp": true}

// say takes text from the browser's own speech recognition (no key needed), plus the recording.
func (s *Server) say(w http.ResponseWriter, r *http.Request) {
	id, ok := s.shopID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	var text, lang, source string
	conf := -1.0
	recorded := strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/")
	if recorded {
		if !readForm(w, r) {
			return
		}
		text, lang, source = r.FormValue("text"), r.FormValue("lang"), r.FormValue("source")
		if c, err := strconv.ParseFloat(r.FormValue("confidence"), 64); err == nil && c > 0 {
			conf = c
		}
	} else {
		var body struct {
			Text       string  `json:"text"`
			Lang       string  `json:"lang"`
			Confidence float64 `json:"confidence"`
			Source     string  `json:"source"`
		}
		if err := decodeJSON(w, r, &body); err != nil {
			if !tooLarge(w, err) {
				fail(w, http.StatusBadRequest, "bad_json", err.Error())
			}
			return
		}
		text, lang, source = body.Text, body.Lang, body.Source
		if body.Confidence > 0 {
			conf = body.Confidence
		}
	}
	if !sayOrigins[source] {
		source = "web"
	}
	if i := strings.Index(lang, "-"); i > 0 {
		lang = lang[:i]
	}
	if lang == "hi" && nlu.DetectLang(text) == "en" {
		lang = ""
	}
	who, err := s.writer(ctx, id)
	if err != nil {
		s.broke(w, "db", err)
		return
	}
	said := text
	if strings.TrimSpace(said) == "" {
		said = "…"
	}
	if s.offLine(ctx, w, id, agent.Input{Text: said, Lang: lang, Source: source, Member: who}) {
		return
	}
	var audioID *int64
	if recorded {
		data, mime, _, err := readAudio(r)
		if audioRefused(w, err) {
			return
		}
		if err == nil && len(data) > 0 {
			if aid, err := s.Store.SaveAudio(ctx, id, mime, data); err == nil {
				audioID = &aid
			}
		}
	}
	reply, err := s.Agent.Handle(ctx, id, agent.Input{Text: text, Lang: lang, STTConfidence: conf, AudioID: audioID, Source: source, Member: who})
	if err != nil {
		s.broke(w, "agent", err)
		return
	}
	transcript, _ := nlu.CleanInput(text)
	writeJSON(w, http.StatusOK, map[string]any{"transcript": transcript, "engine": "browser", "reply": reply})
}

func (s *Server) summary(w http.ResponseWriter, r *http.Request) {
	id, ok := s.shopID(w, r)
	if !ok {
		return
	}
	if s.offLine(r.Context(), w, id, agent.Input{Source: "scheduled"}) {
		return
	}
	reply, err := s.Agent.DailySummary(r.Context(), id, "scheduled")
	if err != nil {
		s.broke(w, "agent", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reply": reply})
}

func (s *Server) reset(w http.ResponseWriter, r *http.Request) {
	id, ok := s.shopID(w, r)
	if !ok {
		return
	}
	shop, err := s.Store.Shop(r.Context(), id)
	if err != nil {
		s.broke(w, "db", err)
		return
	}
	if shop == nil || !shop.IsDemo {
		fail(w, http.StatusBadRequest, "not_demo", "only the demo shop can be reset")
		return
	}
	if err := s.Store.ResetDemo(r.Context()); err != nil {
		s.broke(w, "db", err)
		return
	}
	demo, _ := s.Store.DemoShop(r.Context())
	s.Notify(demo.ID)
	writeJSON(w, http.StatusOK, s.shopView(demo))
}

func (s *Server) audio(w http.ResponseWriter, r *http.Request) {
	shopID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("audioId"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	mime, data, err := s.Store.Audio(r.Context(), shopID, id)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.broke(w, "db", err)
		return
	}
	// Only ever audio, and never a page: a recording from before types were checked could be anything.
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	h.Set("Cache-Control", "private, max-age=86400")
	if mime, ok := store.AudioType(mime); ok {
		h.Set("Content-Type", mime)
		h.Set("Content-Disposition", `inline; filename="note`+extFor(mime)+`"`)
	} else {
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", `attachment; filename="note.bin"`)
	}
	_, _ = w.Write(data)
}

// maxSpoken is the longest text read out, well past any reply; each one is a paid voice call.
const maxSpoken = 2000

func (s *Server) tts(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text string `json:"text"`
	}
	if err := decodeJSON(w, r, &body); tooLarge(w, err) {
		return
	} else if s.TTS == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	} else if err != nil || strings.TrimSpace(body.Text) == "" {
		fail(w, http.StatusBadRequest, "bad_json", "text required")
		return
	} else if utf8.RuneCountInString(body.Text) > maxSpoken {
		fail(w, http.StatusRequestEntityTooLarge, "too_large", "text is too long to speak")
		return
	}
	audio, err := s.TTS.Speak(r.Context(), body.Text)
	if err != nil {
		s.Log.Warn("tts failed", "err", err)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "audio/mpeg")
	_, _ = w.Write(audio)
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	var first []string
	if s.WA != nil {
		first = append(first, event(eventWhatsApp, map[string]any{"status": s.waStatus()}))
	}
	if !s.LoginRequired {
		s.stream(w, r, &s.subs, first, nil)
		return
	}
	s.signedIn(func(w http.ResponseWriter, r *http.Request) {
		shopID := sessionFrom(r.Context()).ShopID
		// A signed-in page hears about its own shop, and whether Kaya's WhatsApp is up, never its QR code.
		keep := func(msg string) bool {
			var e struct {
				Type   eventType `json:"type"`
				ShopID int64     `json:"shop_id"`
			}
			if json.Unmarshal([]byte(msg), &e) != nil {
				return false
			}
			return e.Type == eventWhatsApp || (e.Type == eventShop && e.ShopID == shopID)
		}
		alive := func() bool {
			still, err := s.Store.SessionByToken(r.Context(), sessionHash(mustToken(r)), time.Now(), sessionTouch, sessionKeep)
			return err != nil || still != nil
		}
		s.streamKept(w, r, &s.subs, first, alive, keep)
	})(w, r)
}

func mustToken(r *http.Request) string {
	t, _ := sessionToken(r)
	return t
}

// waStatus is Kaya's WhatsApp status as every page may see it. The pairing code would let anyone
// link Kaya's number to their own phone, so it never goes out: open, a short stand-in that changes
// with it tells the dashboard to reload the QR image, which only canLink gets.
func (s *Server) waStatus() wa.Status {
	st := s.WA.Status()
	switch {
	case s.LoginRequired || st.QR == "":
		st.QR = ""
	default:
		sum := sha256.Sum256([]byte("kaya-qr:" + st.QR))
		st.QR = hex.EncodeToString(sum[:8])
	}
	return st
}

// stream sends server-sent events from one hub: first, then a hello, then every message until the
// page goes away, the server drops it, or alive (checked once joined, then on every message and
// ping) says the page may no longer listen.
func (s *Server) stream(w http.ResponseWriter, r *http.Request, h *hub, first []string, alive func() bool) {
	s.streamKept(w, r, h, first, alive, nil)
}

// streamKept is stream that sends only the messages keep allows, or all of them when keep is nil.
func (s *Server) streamKept(w http.ResponseWriter, r *http.Request, h *hub, first []string, alive func() bool, keep func(string) bool) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	client := loginKey(s.clientAddr(r))
	if !s.openStream(client) {
		fail(w, http.StatusTooManyRequests, "too_many_streams", "too many live pages are open from here; close a tab and reload")
		return
	}
	defer s.closeStream(client)
	sub := s.join(h)
	defer s.leave(h, sub)
	if alive != nil && !alive() {
		fail(w, http.StatusUnauthorized, "login", "log in first")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	fmt.Fprint(w, "retry: 2000\n\n")
	for _, m := range first {
		fmt.Fprintf(w, "data: %s\n\n", m)
	}
	fmt.Fprintf(w, "data: %s\n\n", event(eventHello, nil))
	flusher.Flush()
	every := s.pingEvery
	if every <= 0 {
		every = 20 * time.Second
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-sub.done:
			return
		case msg := <-sub.msgs:
			if keep != nil && !keep(msg) {
				continue
			}
			if alive != nil && !alive() {
				return
			}
			fmt.Fprintf(w, "data: %s\n\n", msg)
			flusher.Flush()
		case <-tick.C:
			if alive != nil && !alive() {
				return
			}
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

// WatchWhatsApp pushes pairing changes (new QR, connected) to dashboards.
func (s *Server) WatchWhatsApp(ctx context.Context) {
	if s.WA == nil {
		return
	}
	last := ""
	every := s.watchEvery
	if every <= 0 {
		every = time.Second
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			st := s.waStatus()
			if key := st.State + "|" + st.QR; key != last {
				last = key
				s.broadcast(event(eventWhatsApp, map[string]any{"status": st}))
			}
		}
	}
}

func (s *Server) qr(w http.ResponseWriter, r *http.Request) {
	if s.WA == nil {
		http.NotFound(w, r)
		return
	}
	st := s.WA.Status()
	if st.QR == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	png, err := qrcode.Encode(st.QR, qrcode.Medium, 512)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(png)
}

func (s *Server) repair(w http.ResponseWriter, r *http.Request) {
	if s.WA == nil {
		fail(w, http.StatusBadRequest, "whatsapp_off", "WHATSAPP_ENABLED is not set")
		return
	}
	if err := s.WA.Fresh(context.Background()); err != nil {
		fail(w, http.StatusInternalServerError, "whatsapp", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.WA.Status())
}

func (s *Server) pairCode(w http.ResponseWriter, r *http.Request) {
	if s.WA == nil {
		fail(w, http.StatusBadRequest, "whatsapp_off", "WHATSAPP_ENABLED is not set")
		return
	}
	var body struct {
		Phone string `json:"phone"`
	}
	err := decodeJSON(w, r, &body)
	if tooLarge(w, err) {
		return
	}
	if err != nil || len(wa.NormalizePhone(body.Phone)) < 10 {
		fail(w, http.StatusBadRequest, "bad_phone", "phone with country code required, like 919812345678")
		return
	}
	code, err := s.WA.PairCode(r.Context(), body.Phone)
	if errors.Is(err, wa.ErrAlreadyLinked) {
		fail(w, http.StatusConflict, "already_linked", "WhatsApp is already linked")
		return
	}
	if err != nil {
		fail(w, http.StatusBadGateway, "whatsapp", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"code": code})
}

var shopLangs = map[string]bool{"hi": true, "en": true, "kn": true, "ta": true}

// setLang saves the language the owner picked; Kaya replies in it when a message carries no language of its own.
func (s *Server) setLang(w http.ResponseWriter, r *http.Request) {
	id, ok := s.shopID(w, r)
	if !ok {
		return
	}
	var body struct {
		Lang string `json:"lang"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		if !tooLarge(w, err) {
			fail(w, http.StatusBadRequest, "bad_json", err.Error())
		}
		return
	}
	lang := strings.ToLower(body.Lang)
	if i := strings.Index(lang, "-"); i > 0 {
		lang = lang[:i]
	}
	if !shopLangs[lang] {
		fail(w, http.StatusBadRequest, "bad_lang", "language must be hi, en, kn or ta")
		return
	}
	if s.settingsOff(r.Context(), w, id) {
		return
	}
	if err := s.Store.SetLang(r.Context(), id, lang); errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusNotFound, "no_shop", "shop not found")
		return
	} else if err != nil {
		s.broke(w, "db", err)
		return
	}
	s.Notify(id)
	writeJSON(w, http.StatusOK, map[string]string{"lang": lang})
}
