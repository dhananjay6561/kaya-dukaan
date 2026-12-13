package push

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/store"
)

type fakeTokens struct {
	mu      sync.Mutex
	lang    map[int64]string
	tokens  map[int64][]store.PushToken
	dropped []int64
	asked   []bool
}

func (f *fakeTokens) Shop(_ context.Context, id int64) (*store.Shop, error) {
	return &store.Shop{ID: id, Lang: f.lang[id]}, nil
}

func (f *fakeTokens) PushTokens(_ context.Context, shopID int64, ownerOnly bool) ([]store.PushToken, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, ownerOnly)
	return f.tokens[shopID], nil
}

func (f *fakeTokens) DropPushToken(_ context.Context, shopID, id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dropped = append(f.dropped, id)
	var kept []store.PushToken
	for _, t := range f.tokens[shopID] {
		if t.ID != id {
			kept = append(kept, t)
		}
	}
	f.tokens[shopID] = kept
	return nil
}

type fakeSender struct {
	mu   sync.Mutex
	got  []Message
	fail map[string]error
	done chan struct{}
}

func (f *fakeSender) Send(_ context.Context, m Message) error {
	f.mu.Lock()
	f.got = append(f.got, m)
	err := f.fail[m.Token]
	f.mu.Unlock()
	f.done <- struct{}{}
	return err
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func running(t *testing.T, p *Pusher) {
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		p.Run(ctx)
		close(stopped)
	}()
	t.Cleanup(func() {
		cancel()
		<-stopped
	})
}

func wait(t *testing.T, s *fakeSender, n int) {
	t.Helper()
	for range n {
		select {
		case <-s.done:
		case <-time.After(5 * time.Second):
			t.Fatalf("only %d of %d notifications sent", len(s.got), n)
		}
	}
}

func TestNotifyReachesTheOwnersPhonesInTheShopsLanguage(t *testing.T) {
	langs := map[int64]string{1: "hi", 2: "en", 3: "kn", 4: "ta", 5: "mr"}
	tokens := &fakeTokens{lang: langs, tokens: map[int64][]store.PushToken{}}
	for id := range langs {
		tokens.tokens[id] = []store.PushToken{{ID: id * 10, Token: "phone-" + langs[id]}}
	}
	s := &fakeSender{done: make(chan struct{}, 10)}
	p := New(s, tokens, quiet())
	running(t, p)
	for id := range langs {
		if !p.Notify(id, Summary) {
			t.Fatal("not queued")
		}
	}
	wait(t, s, len(langs))
	byToken := map[string]Message{}
	for _, m := range s.got {
		byToken[m.Token] = m
	}
	want := map[string]string{
		"phone-hi": "आज का हिसाब तैयार है। देखने के लिए खोलिए।",
		"phone-en": "Today's summary is ready. Open Kaya to see it.",
		"phone-kn": "ಇಂದಿನ ಲೆಕ್ಕ ಸಿದ್ಧವಾಗಿದೆ. ನೋಡಲು ತೆರೆಯಿರಿ.",
		"phone-ta": "இன்றைய கணக்கு தயார். பார்க்கத் திறக்கவும்.",
		"phone-mr": "आज का हिसाब तैयार है। देखने के लिए खोलिए।",
	}
	for token, body := range want {
		if byToken[token].Body != body {
			t.Errorf("%s got %q, want %q", token, byToken[token].Body, body)
		}
	}
	for _, owner := range tokens.asked {
		if !owner {
			t.Fatal("asked for helpers' phones too; only the owner hears of the shop")
		}
	}
}

func TestATokenFirebaseForgotIsDroppedAndOthersKept(t *testing.T) {
	tokens := &fakeTokens{tokens: map[int64][]store.PushToken{7: {{ID: 1, Token: "gone"}, {ID: 2, Token: "flaky"}, {ID: 3, Token: "fine"}}}}
	s := &fakeSender{done: make(chan struct{}, 10), fail: map[string]error{"gone": ErrGone, "flaky": errors.New("fcm: 503")}}
	p := New(s, tokens, quiet())
	running(t, p)
	p.Notify(7, HelperEntry)
	wait(t, s, 3)
	deadline := time.Now().Add(5 * time.Second)
	for {
		tokens.mu.Lock()
		dropped := append([]int64(nil), tokens.dropped...)
		tokens.mu.Unlock()
		if len(dropped) == 1 && dropped[0] == 1 {
			break
		}
		if len(dropped) > 1 || time.Now().After(deadline) {
			t.Fatalf("dropped %v, want only the gone token", dropped)
		}
		time.Sleep(10 * time.Millisecond)
	}
	for _, m := range s.got {
		if m.Channel != "entries" || m.Data["kind"] != "entry" || m.Tag != "entry-7" {
			t.Fatalf("a helper's entry sent as %+v", m)
		}
	}
}

func TestNothingIsSentWhenPushIsOff(t *testing.T) {
	var p *Pusher
	if p.Notify(1, Summary) || p.Notify(1, HelperEntry) {
		t.Fatal("queued with push off")
	}
	if p.Reaches(context.Background(), 1) {
		t.Fatal("push off reaches a phone")
	}
	done := make(chan struct{})
	go func() {
		p.Run(context.Background())
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run with push off does not return")
	}
}

func TestAFullQueueDropsInsteadOfWaiting(t *testing.T) {
	tokens := &fakeTokens{tokens: map[int64][]store.PushToken{}}
	p := New(&fakeSender{}, tokens, quiet())
	queued := make(chan int)
	go func() {
		n := 0
		for i := range queueSize + 50 {
			if p.Notify(int64(i), Summary) {
				n++
			}
		}
		queued <- n
	}()
	select {
	case n := <-queued:
		if n != queueSize {
			t.Fatalf("queued %d, want %d", n, queueSize)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a full queue held up the caller")
	}
}

func TestAHelperWritingFastBuzzesTheOwnerOnce(t *testing.T) {
	p := New(&fakeSender{}, &fakeTokens{}, quiet())
	now := time.Date(2026, 12, 12, 18, 0, 0, 0, time.UTC)
	p.now = func() time.Time { return now }
	if !p.Notify(1, HelperEntry) {
		t.Fatal("the first entry was not queued")
	}
	if p.Notify(1, HelperEntry) {
		t.Fatal("a second entry within a minute buzzed again")
	}
	if !p.Notify(2, HelperEntry) || !p.Notify(1, Summary) {
		t.Fatal("the gap held up another shop or the summary")
	}
	now = now.Add(entryGap)
	if !p.Notify(1, HelperEntry) {
		t.Fatal("an entry after the gap was not queued")
	}
}

func TestReachesOnlyWithAnOwnersPhone(t *testing.T) {
	tokens := &fakeTokens{tokens: map[int64][]store.PushToken{1: {{ID: 1, Token: "x"}}}}
	p := New(&fakeSender{}, tokens, quiet())
	if !p.Reaches(context.Background(), 1) || p.Reaches(context.Background(), 2) {
		t.Fatal("Reaches")
	}
}

func TestNotificationsNameNoCustomerOrAmount(t *testing.T) {
	for kind, byLang := range texts {
		for _, lang := range []string{"hi", "en", "kn", "ta"} {
			w, ok := byLang[lang]
			if !ok || w.title == "" || w.body == "" {
				t.Fatalf("kind %d has no %s text", kind, lang)
			}
			if strings.ContainsAny(w.title+w.body, "₹%") {
				t.Errorf("kind %d %s carries an amount or a blank to fill: %q", kind, lang, w.body)
			}
		}
		m := message(kind, 7, "en", "t")
		if len(m.Data) != 3 || m.Data["screen"] == "" || m.Data["kind"] == "" || m.Data["shop_id"] != "7" {
			t.Errorf("kind %d data %v", kind, m.Data)
		}
	}
}

func TestNotificationsStartWithAnEmojiLikeKayasChat(t *testing.T) {
	emoji := map[Kind]string{Summary: "📒 ", SummaryOverdue: "📒 ", HelperEntry: "✍️ "}
	for kind, byLang := range texts {
		for _, lang := range []string{"hi", "en", "kn", "ta"} {
			w := byLang[lang]
			if !strings.HasPrefix(w.title, emoji[kind]) {
				t.Errorf("kind %d %s title %q does not start with %q", kind, lang, w.title, emoji[kind])
			}
			if strings.ContainsAny(strings.TrimPrefix(w.title, emoji[kind]), "📒✍⏰") {
				t.Errorf("kind %d %s title %q has more than one emoji", kind, lang, w.title)
			}
			overdue := strings.Contains(w.body, "⏰")
			if overdue != (kind == SummaryOverdue) {
				t.Errorf("kind %d %s body %q: the alarm clock belongs only to the overdue line", kind, lang, w.body)
			}
			if kind == SummaryOverdue && !strings.Contains(w.body, " ⏰ ") {
				t.Errorf("%s overdue line %q does not start with the alarm clock", lang, w.body)
			}
			if strings.HasPrefix(w.body, "⏰") || strings.ContainsAny(w.body, "📒✍") {
				t.Errorf("kind %d %s body %q", kind, lang, w.body)
			}
		}
	}
}

func TestASummaryWaitsForRoomInAFullQueue(t *testing.T) {
	tokens := &fakeTokens{tokens: map[int64][]store.PushToken{1: {{ID: 1, Token: "owner-phone"}}}}
	s := &fakeSender{done: make(chan struct{}, queueSize+10)}
	p := New(s, tokens, quiet())
	for i := range queueSize {
		p.Notify(int64(i+100), HelperEntry)
	}
	if p.Notify(1, HelperEntry) {
		t.Fatal("the queue is not full")
	}

	short, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if p.NotifyWait(short, 1, Summary) {
		t.Fatal("queued into a full queue")
	}

	queued := make(chan bool)
	go func() { queued <- p.NotifyWait(context.Background(), 1, Summary) }()
	select {
	case <-queued:
		t.Fatal("did not wait for room")
	case <-time.After(100 * time.Millisecond):
	}
	running(t, p)
	select {
	case ok := <-queued:
		if !ok {
			t.Fatal("the summary was dropped")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the summary never got into the queue")
	}
	wait(t, s, 1)
	for _, m := range s.got {
		if m.Token == "owner-phone" && m.Data["kind"] == "summary" {
			return
		}
	}
	t.Fatal("the summary never reached the owner")
}

func TestOneShopsNotificationNeverReplacesAnothers(t *testing.T) {
	tags := map[string]bool{}
	for _, shop := range []int64{1, 2} {
		for _, kind := range []Kind{Summary, HelperEntry} {
			tag := message(kind, shop, "en", "one-phone").Tag
			if tags[tag] {
				t.Fatalf("tag %q is shared, so one notification would replace another", tag)
			}
			tags[tag] = true
		}
	}
	if message(Summary, 1, "en", "x").Tag != message(SummaryOverdue, 1, "en", "x").Tag {
		t.Fatal("a shop's summary should replace its own older summary")
	}
}
