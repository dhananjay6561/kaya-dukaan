package nlu

import (
	"context"
	"maps"
	"slices"
	"strings"
)

const (
	AddCredit = "add_credit"
	Payment   = "payment"
	Balance   = "balance"
	Reorder   = "reorder"
	Stock     = "stock"
	StockIn   = "stock_in"
	StockOut  = "stock_out"
	Summary   = "summary"
	Dues      = "dues"
	Remind    = "remind"
	Undo      = "undo"
	Pause     = "pause"
	Resume    = "resume"
	Status    = "status"
	Yes       = "yes"
	No        = "no"
	Ack       = "ack"
	Greeting  = "greeting"
	Help      = "help"
	Unknown   = "unknown"
	Onboard   = "onboard"

	AddHelper    = "add_helper"
	ListHelpers  = "list_helpers"
	RemoveHelper = "remove_helper"
)

// Where a new shop is in setup: Kaya has not spoken yet, or has asked for the shop's name, or for
// what to call the owner.
const (
	SetupStart = "start"
	SetupShop  = "shop_name"
	SetupOwner = "owner_name"
)

type Intent struct {
	Type       string  `json:"intent"`
	Customer   string  `json:"customer,omitempty"`
	Amount     int64   `json:"amount,omitempty"`
	AmountSaid string  `json:"amount_words,omitempty"`
	Items      string  `json:"items,omitempty"`
	Product    string  `json:"product,omitempty"`
	Qty        int     `json:"qty,omitempty"`
	Unit       string  `json:"unit,omitempty"`
	Lang       string  `json:"lang,omitempty"`
	Confidence float64 `json:"confidence"`
	ShopName   string  `json:"shop_name,omitempty"`
	OwnerName  string  `json:"owner_name,omitempty"`
	Choice     int     `json:"choice,omitempty"`
	Known      string  `json:"customer_known,omitempty"`
	Reply      string  `json:"reply,omitempty"`
	ReplySpeak string  `json:"reply_speak,omitempty"`
	Helper     string  `json:"helper,omitempty"`
	Engine     string  `json:"engine"`
	// AmountTooBig and QtyTooBig are set when an amount or quantity was said but is above the cap,
	// so it was dropped.
	AmountTooBig bool `json:"-"`
	QtyTooBig    bool `json:"-"`
}

// AskChoose is Context.Asking while Kaya waits for the owner to pick one of the options she offered.
const AskChoose = "choose"

// Context is what the parser knows about the shop.
type Context struct {
	Customers    []Candidate
	Products     []Candidate
	Distributors []string
	Asking       string // the question Kaya is waiting on, if any
	Onboarding   string // the setup question Kaya asked a new shop: SetupShop or SetupOwner
	// The previous turn, for follow-ups like "aur cheeni?" or "aur Sharma ji ka?".
	PrevIntent   string
	PrevProduct  string
	PrevCustomer string
	PrevReply    string
}

// The parsers, as Intent.Engine names them.
const (
	EngineLLM   = "groq-llm"
	EngineRules = "built-in"
)

type Parser interface {
	Parse(ctx context.Context, text, langHint string, c Context) (Intent, error)
	Name() string
}

// Intents is every intent a parser may return.
func Intents() []string { return slices.Sorted(maps.Keys(validIntents)) }

// What a customer's reply to Kaya's number can ask for. Anything else is passed on to the shop as it is.
const (
	WantStop  = "stop"
	WantStart = "start"
	WantWrong = "wrong_number"
)

// ContactReader reads a reply from a shop's customer for what Kaya acts on herself: stopping or
// restarting reminders, or being told the number is wrong. It returns WantStop, WantStart,
// WantWrong or "".
type ContactReader interface {
	ContactWants(ctx context.Context, text string) (string, error)
}

// DetectLang guesses the language from script and common Hindi words.
func DetectLang(text string) string {
	if l := ScriptLang(text); l != "" {
		return l
	}
	hindi, english := 0, 0
	for _, t := range Tokens(text) {
		c := Canon(t)
		if hindiMarkers[c] {
			hindi++
		}
		if englishMarkers[strings.ToLower(t)] {
			english++
		}
	}
	switch {
	case hindi > 0 && hindi >= english:
		return "hi"
	case english > 0:
		return "en"
	}
	return ""
}

var englishWords = map[string]bool{"i": true, "im": true, "you": true, "can": true, "call": true, "called": true, "me": true, "this": true, "here": true, "it": true, "its": true, "am": true, "are": true, "hello": true, "hi": true}

// EnglishSentence reports a clearly English sentence ("My shop is called Balaji Stores"), not a bare
// name: at least two English words, no Hindi ones, in Roman script.
func EnglishSentence(text string) bool {
	if ScriptLang(text) != "" {
		return false
	}
	n := 0
	for _, t := range Tokens(text) {
		if hindiMarkers[Canon(t)] {
			return false
		}
		if englishMarkers[t] || englishWords[t] {
			n++
		}
	}
	return n >= 2
}

// languages are the languages Kaya answers in: hi and en from written replies, the rest translated
// by the model. Each Indian script is read as the first language written in it.
var languages = []struct {
	code, name string
	from, to   rune
}{
	{"hi", "Hindi", 0x0900, 0x097F},
	{"en", "English", 0, 0},
	{"kn", "Kannada", 0x0C80, 0x0CFF},
	{"ta", "Tamil", 0x0B80, 0x0BFF},
	{"te", "Telugu", 0x0C00, 0x0C7F},
	{"bn", "Bengali", 0x0980, 0x09FF},
	{"gu", "Gujarati", 0x0A80, 0x0AFF},
	{"pa", "Punjabi", 0x0A00, 0x0A7F},
	{"ml", "Malayalam", 0x0D00, 0x0D7F},
	{"mr", "Marathi", 0x0900, 0x097F},
}

// LangName is the language's name in English, "" for a code Kaya does not answer in.
func LangName(code string) string {
	for _, l := range languages {
		if l.code == code {
			return l.name
		}
	}
	return ""
}

// OwnScript reports a language whose script no other language here is written in, so text in that
// script is surely that language.
func OwnScript(code string) bool {
	n, own := 0, false
	for _, l := range languages {
		if l.code == code && l.from != 0 {
			own = true
			for _, o := range languages {
				if o.from == l.from {
					n++
				}
			}
		}
	}
	return own && n == 1
}

// ScriptLang names the language of an Indian script in the text, or "" for Roman text.
func ScriptLang(text string) string {
	for _, r := range text {
		for _, l := range languages {
			if l.from != 0 && r >= l.from && r <= l.to {
				return l.code
			}
		}
	}
	return ""
}

// LangOr is DetectLang with a fallback for utterances that carry no language signal ("Ramesh Kumar", "260").
func LangOr(text, fallback string) string {
	if l := DetectLang(text); l != "" {
		return l
	}
	if fallback == "" {
		return "hi"
	}
	return fallback
}

var englishMarkers = map[string]bool{}

func init() {
	for _, w := range strings.Fields("the a an to of is was took take paid pay gave give how much does did owe owes on credit today summary order send remove wrong that it yes no please what who whom has have stock running low bags bag rupees remind reminder status pause resume stop start help and for from with my shop name language left many") {
		englishMarkers[w] = true
	}
}

var hindiMarkers = set("ruk jao ruko chalu shuru galat hata hatao sunao batao bhejo khatam mangwa de diye mile wapas kaun kis sab sabse yaad dilao dilaun theek nahin ne ka ki ke ko hai hain likh likho diye diya kitna kitne baki baaki udhar udhaar jama haan han nahi kya aaj bhej bhejo mein aur bhaiya ji karo kar raha rahi gaye gaya liya hisab hisaab namaste dukaan dukan bolo bataiye batao")

func set(words string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(words) {
		m[Canon(w)] = true
	}
	return m
}
