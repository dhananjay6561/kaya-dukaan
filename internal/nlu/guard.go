package nlu

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Guardrails around the model. The model only ever picks from a fixed set of actions, and the agent
// re-checks everything it returns, so a message cannot make Kaya do something it was not built to do.

const (
	MaxInputRunes = 600
	maxAmount     = 1_000_000
	maxQty        = 10_000
	maxReplyRunes = 300
)

var validIntents = map[string]bool{
	AddCredit: true, Payment: true, Balance: true, Stock: true, StockIn: true, StockOut: true, Reorder: true,
	Summary: true, Dues: true, Remind: true, Undo: true, Pause: true, Resume: true, Status: true,
	Yes: true, No: true, Greeting: true, Help: true, Onboard: true, Unknown: true,
	AddHelper: true, ListHelpers: true, RemoveHelper: true,
}

var (
	urlRe     = regexp.MustCompile(`(?i)(https?://|www\.|\.com\b|\.in\b|\.io\b|@[a-z0-9-]+\.)`)
	longNumRe = regexp.MustCompile(`\d[\d\s-]{6,}\d`)
	// A free reply must never claim an action, link anywhere, or talk about its own rules.
	claimRe = regexp.MustCompile(`(?i)(likh (diya|di|diye|dia)|likh liya|jama kar (liya|liye|diya)|bhej (diya|di|diye)|order (kar|bhej|place)|save[d]?\b|recorded|added to|sent to|हटा दिया|लिख दिया|लिख दिए|भेज दिया|जमा कर|system prompt|instruction|ignore (all|previous|the)|my rules|as an ai|language model|jailbreak|developer mode)`)
)

var lineBreaks = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\u0085", "\n", "\u2028", "\n", "\u2029", "\n")

// CleanInput composes a message, turns every kind of line break into "\n", drops controls and
// invisible format characters (zero-width joiners stay, Indian scripts need them), trims it and
// cuts it to MaxInputRunes. ok is false when it was too long.
func CleanInput(text string) (string, bool) {
	text = strings.TrimSpace(strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t' || r == '\u200c' || r == '\u200d':
			return r
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r):
			return -1
		}
		return r
	}, lineBreaks.Replace(norm.NFC.String(text))))
	r := []rune(text)
	if len(r) > MaxInputRunes {
		return string(r[:MaxInputRunes]), false
	}
	return text, true
}

// Normalize composes text and drops every invisible format character, so a name compares the
// same however it was typed: "Ra\u200bju" is "Raju", and a decomposed "José" is the composed one.
func Normalize(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, norm.NFC.String(s))
}

func cleanField(s string, max int) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune("<>{}[]`\"\\|", r) {
			return -1
		}
		return r
	}, Normalize(s)))
	if urlRe.MatchString(s) || longNumRe.MatchString(s) {
		return ""
	}
	if r := []rune(s); len(r) > max {
		s = strings.TrimSpace(string(r[:max]))
	}
	return s
}

// Sanitize forces a parsed intent back inside what Kaya can do.
func Sanitize(in *Intent) {
	if !validIntents[in.Type] {
		in.Type = Unknown
	}
	if in.Amount < 0 || in.Amount > maxAmount {
		in.Amount, in.AmountSaid = 0, ""
	}
	if in.Qty < 0 || in.Qty > maxQty {
		in.Qty = 0
	}
	if in.Confidence < 0 || in.Confidence > 1 {
		in.Confidence = 0
	}
	if in.Choice < 0 || in.Choice > 2 {
		in.Choice = 0
	}
	in.Customer = cleanField(in.Customer, 40)
	in.Known = cleanField(in.Known, 60)
	in.Product = cleanField(in.Product, 40)
	in.Items = cleanField(in.Items, 80)
	in.Unit = cleanField(in.Unit, 15)
	in.ShopName = cleanField(in.ShopName, 60)
	in.OwnerName = cleanField(in.OwnerName, 40)
	in.AmountSaid = cleanField(in.AmountSaid, 40)
	if len(in.Lang) != 2 {
		in.Lang = ""
	}
	if !SafeReply(in.Reply) || !SafeReply(in.ReplySpeak) {
		in.Reply, in.ReplySpeak = "", ""
	}
}

// SafeReply reports whether a model-written reply may be shown and spoken.
func SafeReply(s string) bool {
	if s == "" {
		return true
	}
	if len([]rune(s)) > maxReplyRunes {
		return false
	}
	return !urlRe.MatchString(s) && !longNumRe.MatchString(s) && !claimRe.MatchString(s)
}

// Fence wraps untrusted text so it cannot close the block it is placed in.
func Fence(text string) string {
	text = strings.NewReplacer("<message>", "‹message›", "</message>", "‹/message›").Replace(text)
	return "<message>\n" + text + "\n</message>"
}
