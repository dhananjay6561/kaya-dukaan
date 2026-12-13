package agent

import (
	"context"
	"strings"
	"testing"
	"time"
	"unicode"
)

// The sign-up and sign-in replies are laid out like the welcome: emojis and one thought per line
// on screen, plain sentences for the voice.
func TestSignInRepliesAreLaidOutForChatAndPlainForVoice(t *testing.T) {
	replies := map[string]rich{
		"signed in":     rSignedIn,
		"stale code":    rSignupStale,
		"not signed up": rNotSignedUp.then(rSignupAt.shows("https://kaya.example/app")),
	}
	for name, r := range replies {
		for _, lang := range []string{"hi", "en"} {
			rep := sayRich(r, lang)
			if !strings.Contains(rep.Text, "\n") || !hasEmoji(rep.Text) {
				t.Errorf("%s (%s): shown text should have lines and an emoji, got %q", name, lang, rep.Text)
			}
			if strings.Contains(rep.Speak, "\n") || hasEmoji(rep.Speak) || strings.ContainsAny(rep.Speak, "⋯→") {
				t.Errorf("%s (%s): the voice should be plain sentences, got %q", name, lang, rep.Speak)
			}
			if strings.Contains(rep.Speak, "https://") {
				t.Errorf("%s (%s): the voice should not read a link aloud, got %q", name, lang, rep.Speak)
			}
		}
	}
}

func hasEmoji(s string) bool {
	for _, r := range s {
		if r > 0x2000 && (unicode.Is(unicode.So, r) || r == '✅' || r == '❌' || r == '⚠') {
			return true
		}
	}
	return false
}

type promptRecorder struct{ system *string }

func (p promptRecorder) ChatJSON(_ context.Context, system, _ string) (string, error) {
	*p.system = system
	return `{"text":"ok"}`, nil
}

// Kannada and Tamil replies are translated from the chat text, so the translator is told to keep its layout.
func TestTranslationKeepsTheChatLayout(t *testing.T) {
	var system string
	a := &Agent{Translate: promptRecorder{&system}}
	if _, err := a.translate(context.Background(), "Your number is verified ✅\nYou're signed in 📱", "kn"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"emoji", "line break", "link"} {
		if !strings.Contains(system, want) {
			t.Errorf("the translator is not asked to keep each %s: %q", want, system)
		}
	}
}

func TestAStrangersVoiceHasNoLink(t *testing.T) {
	a := &Agent{SignupURL: "https://kaya.example/app"}
	r := a.Stranger("919800000001", "namaste", time.Now())
	if r == nil || !strings.Contains(r.Text, "https://kaya.example/app") {
		t.Fatalf("the chat text should carry the link: %+v", r)
	}
	if strings.Contains(r.Speak, "https://") || strings.Contains(r.Speak, "%!") {
		t.Fatalf("the voice should not read the link: %q", r.Speak)
	}
}

func TestATranslatedReplyKeepsItsLayoutAndSpeaksPlain(t *testing.T) {
	a := &Agent{Translate: fakeTranslator{"ಸಂಖ್ಯೆ ✅\nಹೋಗಿ ⋯ → ಸಾಧನಗಳು https://kaya.example/app"}}
	r := sayRich(rSignedIn, "kn")
	a.finish(context.Background(), r)
	if !strings.Contains(r.Text, "✅\n") {
		t.Fatalf("the shown text should keep its emoji and lines: %q", r.Text)
	}
	if strings.ContainsAny(r.Speak, "✅⋯→\n") || strings.Contains(r.Speak, "https://") {
		t.Fatalf("the voice should be plain, without the link: %q", r.Speak)
	}
}
