package nlu

import "testing"

func TestEveryIndianScriptIsRead(t *testing.T) {
	for text, want := range map[string]string{
		"रमेश ने 200 लिए":  "hi",
		"ರಮೇಶ್ 200":        "kn",
		"ரமேஷ் 200":        "ta",
		"రమేష్ 200":        "te",
		"রমেশ 200":         "bn",
		"રમેશ 200":         "gu",
		"ਰਮੇਸ਼ ਨੇ 200 ਲਏ":  "pa",
		"രമേശ് 200 രൂപ":    "ml",
		"Ramesh ne 200":    "",
		"Ramesh took 200.": "",
	} {
		if got := ScriptLang(text); got != want {
			t.Errorf("ScriptLang(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestOnlyAScriptOfItsOwnIsSure(t *testing.T) {
	for code, want := range map[string]bool{"kn": true, "ta": true, "te": true, "bn": true, "gu": true, "pa": true, "ml": true, "hi": false, "mr": false, "en": false, "xx": false} {
		if got := OwnScript(code); got != want {
			t.Errorf("OwnScript(%q) = %v, want %v", code, got, want)
		}
	}
}

func TestEveryLanguageAskedForIsOneKayaKnows(t *testing.T) {
	for word, code := range langNames {
		if LangName(code) == "" {
			t.Errorf("%q asks for %q, which Kaya has no name for", word, code)
		}
	}
}
