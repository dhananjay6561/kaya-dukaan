package nlu

import (
	"slices"
	"strings"
)

// southScript spells the Kannada or Tamil script in roman. Neither drops the inherent "a" the way
// Hindi does, so a consonant with no vowel sign and no virama always gets one.
type southScript struct {
	from, to, zero            rune
	virama, anusvara, visarga rune
	vowels, consonants, signs map[rune]string
}

var kannadaScript = &southScript{
	from: 0x0C80, to: 0x0CFF, zero: '೦', virama: '್', anusvara: 'ಂ', visarga: 'ಃ',
	vowels: map[rune]string{
		'ಅ': "a", 'ಆ': "aa", 'ಇ': "i", 'ಈ': "ee", 'ಉ': "u", 'ಊ': "oo", 'ಋ': "ru",
		'ಎ': "e", 'ಏ': "e", 'ಐ': "ai", 'ಒ': "o", 'ಓ': "o", 'ಔ': "au",
	},
	consonants: map[rune]string{
		'ಕ': "k", 'ಖ': "kh", 'ಗ': "g", 'ಘ': "gh", 'ಙ': "n",
		'ಚ': "ch", 'ಛ': "chh", 'ಜ': "j", 'ಝ': "jh", 'ಞ': "n",
		'ಟ': "t", 'ಠ': "th", 'ಡ': "d", 'ಢ': "dh", 'ಣ': "n",
		'ತ': "t", 'ಥ': "th", 'ದ': "d", 'ಧ': "dh", 'ನ': "n",
		'ಪ': "p", 'ಫ': "ph", 'ಬ': "b", 'ಭ': "bh", 'ಮ': "m",
		'ಯ': "y", 'ರ': "r", 'ಱ': "r", 'ಲ': "l", 'ವ': "v", 'ಶ': "sh", 'ಷ': "sh", 'ಸ': "s", 'ಹ': "h", 'ಳ': "l", 'ೞ': "l",
	},
	signs: map[rune]string{
		'ಾ': "aa", 'ಿ': "i", 'ೀ': "ee", 'ು': "u", 'ೂ': "oo", 'ೃ': "ru",
		'ೆ': "e", 'ೇ': "e", 'ೈ': "ai", 'ೊ': "o", 'ೋ': "o", 'ೌ': "au",
	},
}

var tamilScript = &southScript{
	from: 0x0B80, to: 0x0BFF, zero: '௦', virama: '்', visarga: 'ஃ',
	vowels: map[rune]string{
		'அ': "a", 'ஆ': "aa", 'இ': "i", 'ஈ': "ee", 'உ': "u", 'ஊ': "oo",
		'எ': "e", 'ஏ': "e", 'ஐ': "ai", 'ஒ': "o", 'ஓ': "o", 'ஔ': "au",
	},
	consonants: map[rune]string{
		'க': "k", 'ங': "n", 'ச': "s", 'ஞ': "n", 'ட': "t", 'ண': "n", 'த': "th", 'ந': "n",
		'ப': "p", 'ம': "m", 'ய': "y", 'ர': "r", 'ல': "l", 'வ': "v", 'ழ': "zh", 'ள': "l", 'ற': "r", 'ன': "n",
		'ஜ': "j", 'ஷ': "sh", 'ஸ': "s", 'ஹ': "h",
	},
	signs: map[rune]string{
		'ா': "aa", 'ி': "i", 'ீ': "ee", 'ு': "u", 'ூ': "oo",
		'ெ': "e", 'ே': "e", 'ை': "ai", 'ொ': "o", 'ோ': "o", 'ௌ': "au",
	},
}

// tamilStops are written with one letter whether voiced or not: at the start of a word or after
// another consonant, between vowels, after a nasal, and doubled.
var tamilStops = map[rune][4]string{
	'க': {"k", "g", "g", "k"},
	'ச': {"s", "s", "j", "ch"},
	'ட': {"t", "d", "d", "t"},
	'த': {"th", "d", "d", "th"},
	'ப': {"p", "b", "b", "p"},
}

var tamilNasals = map[rune]bool{'ங': true, 'ஞ': true, 'ண': true, 'ந': true, 'ம': true, 'ன': true}

// datives are the Kannada and Tamil "to" endings a name takes: "ರವಿಗೆ", "Ravige", "ரவிக்கு",
// "Ravikku". The usual reading of a word comes first.
var datives = []string{"ನಿಗೆ", "ಿಗೆ", "ಕ್ಕೆ", "ಗೆ", "வுக்கு", "ுக்கு", "க்கு", "கு", "ukku", "kku", "kke", "ge", "ige", "ku"}

// nameEndings are the datives and the Tamil "of" ("ரவியோட"); caseEndings add the Kannada "of"
// ("ರವಿಯ", "ರಮೇಶನ"), a single letter many names end in, so it is only tried on known names.
var (
	nameEndings = append(append([]string(nil), datives...), "யோட", "வோட", "ோட", "yoda", "voda", "oda")
	caseEndings = append(append([]string(nil), nameEndings...), "ಯ", "ನ")
)

// caseStems is a word without each case ending in ends it may have, as it can be read more than
// one way ("Ravige" is Ravi with -ge, "Rameshige" Ramesh with -ige).
func caseStems(tok string, ends []string) []string {
	var out []string
	for _, e := range ends {
		if bare, ok := strings.CutSuffix(tok, e); ok && len([]rune(bare)) >= 3 {
			out = append(out, bare)
		}
	}
	return out
}

// stems are Kannada and Tamil word stems, keyed like Canon. Both languages put the person, tense
// or case on the end of the word ("kottaru", "kottidaare", "ಕೊಟ್ಟರು"), so a stem of five letters
// or more matches with any ending, and a shorter one only with one of southEnds: "kottaru" is a
// payment, "kotambari" is not.
type stems []string

func stemSet(words string) stems {
	var s stems
	for _, w := range strings.Fields(words) {
		s = append(s, Canon(w))
	}
	return s
}

var southEnds = set("a aru ru anu nu alu lu e evu idare idaru idane idale ide ive idu itu u aytu ke da dali")

func (s stems) has(c string) bool {
	for _, st := range s {
		if rest, ok := strings.CutPrefix(c, st); ok && (rest == "" || len([]rune(st)) >= 5 || southEnds[rest]) {
			return true
		}
	}
	return false
}

func (s stems) in(canon []string) bool {
	for _, c := range canon {
		if s.has(c) {
			return true
		}
	}
	return false
}

var (
	southCredit = stemSet("saala ಸಾಲ kadan கடன்")
	southWrite  = stemSet("barey barkoli tagond thagond tegedukond ezhud ezhuth vaangi")
	southPay    = stemSet("kott koduth kuduth")
	southIn     = stemSet("band bantu vandu vandh vanth")
	southOut    = stemSet("maarid maaraat kharch vithu vitru")
	southLeft   = stemSet("ulid meethi மீதி")
	southUndo   = stemSet("alisi alisb tappaag tappaay azhich")
	southHow    = set("eshtu estu ಎಷ್ಟು evvalavu evlo evvalo எவ்வளவு எவ்ளோ")
	southDue    = set("baaki ಬಾಕಿ பாக்கி paakki")
	southOrder  = set("ಆರ್ಡರ್ ஆர்டர் aarder arder ardar")
	dativeWords = set("ge ige ku kku ಗೆ கு")
)

// southUndoes reads "ಕೊನೆಯದು ಅಳಿಸಿ", "ತಪ್ಪಾಗಿದೆ", "அழிச்சிடுங்க" and "தப்பா போச்சு".
func southUndoes(canon []string) bool {
	return southUndo.in(canon) || anyOf(canon, "tappu", "thappu", "thappa pochu", "thappaa pochu", "azhi", "ತಪ್ಪು", "தப்பு", "அழி")
}

// southEntry is a Kannada or Tamil word for money given, taken or written.
func southEntry(c string) bool {
	return southCredit.has(c) || southWrite.has(c) || southPay.has(c)
}

// southWord is any Kannada or Tamil word the parser acts on.
func southWord(c string) bool {
	return southEntry(c) || southIn.has(c) || southOut.has(c) || southLeft.has(c) || southUndo.has(c) || southHow[c] || southDue[c] || southOrder[c]
}

// dativeName reports a name said with a "to" ending: "ರವಿಗೆ", "Meenakku".
func dativeName(tok string) bool {
	return len(caseStems(tok, datives)) > 0
}

// notKeywords drops names that only matched a Kannada or Tamil word the parser acts on, as
// "ಆರ್ಡರ್" (order) reads close to "arhar".
func notKeywords(matches []Match, canon []string) []Match {
	return slices.DeleteFunc(matches, func(m Match) bool {
		for _, c := range canon[m.Start:m.End] {
			if !southWord(c) && !honorifics[c] {
				return false
			}
		}
		return true
	})
}

// leadName is the name a Kannada or Tamil sentence starts with, where Hindi says "ne": "ರವಿ ಐನೂರು
// ಕೊಟ್ಟರು", "Meenakku 300 kadan". It stops at the first number or word the parser knows, and drops a
// case ending from the last word.
func leadName(toks, canon []string) string {
	var name []string
	for i, c := range canon {
		if isNumStr(toks[i]) || numberWords[c] != 0 && numberContext(toks, i, false) || southWord(c) || moneyAfter[c] || particles[c] || isUnit(toks[i]) || fillerWords[c] {
			break
		}
		name = append(name, toks[i])
	}
	if len(name) == 0 || len(name) > 3 {
		return ""
	}
	if bare := caseStems(name[len(name)-1], nameEndings); len(bare) > 0 {
		name[len(name)-1] = bare[0]
	}
	return titleCase(strings.Join(name, " "))
}

func southOf(r rune) *southScript {
	for _, s := range []*southScript{kannadaScript, tamilScript} {
		if r >= s.from && r <= s.to {
			return s
		}
	}
	return nil
}

// southDigit turns a Kannada or Tamil digit into the plain one.
func southDigit(r rune) rune {
	if sc := southOf(r); sc != nil && r >= sc.zero && r <= sc.zero+9 {
		return '0' + (r - sc.zero)
	}
	return r
}

// SouthRoman spells Kannada and Tamil script in roman the way it is usually typed, so a word has
// one key in its script and in roman: "ಸಾಲ" is "saala", "ಕೊಟ್ಟರು" "kottaru", "கடன்" "kadan".
// Other text passes through unchanged.
func SouthRoman(s string) string {
	if !strings.ContainsFunc(s, func(r rune) bool { return southOf(r) != nil }) {
		return s
	}
	var b strings.Builder
	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		sc := southOf(r)
		switch {
		case sc == nil:
			b.WriteRune(r)
		case sc.vowels[r] != "":
			b.WriteString(sc.vowels[r])
		case sc.consonants[r] != "":
			b.WriteString(sc.consonant(runes, i))
			if i+1 < len(runes) {
				if v, ok := sc.signs[runes[i+1]]; ok {
					b.WriteString(v)
					i++
					continue
				}
				if runes[i+1] == sc.virama {
					i++
					continue
				}
			}
			b.WriteString("a")
		case r == sc.anusvara:
			if i+1 < len(runes) && strings.ContainsAny(sc.consonants[runes[i+1]], "pbm") {
				b.WriteString("m")
			} else {
				b.WriteString("n")
			}
		case r == sc.visarga:
			b.WriteString("h")
		case southDigit(r) != r:
			b.WriteRune(southDigit(r))
		}
	}
	return b.String()
}

// consonant spells the consonant at runes[i]. A Tamil stop is voiced between vowels and after a
// nasal, so "கடன்" is "kadan", "எழுதுங்க" "ezhudunga" and "கொடுத்தார்" "koduthaar".
func (sc *southScript) consonant(runes []rune, i int) string {
	r := runes[i]
	forms, stop := tamilStops[r]
	if sc != tamilScript || !stop && r != 'ற' {
		return sc.consonants[r]
	}
	var next rune
	if i+2 < len(runes) && runes[i+1] == sc.virama {
		next = runes[i+2]
	}
	if r == 'ற' {
		if next == 'ற' {
			return "t"
		}
		return "r"
	}
	switch {
	case r == 'ட' && next == 'ச':
		// Tamil writes the Sanskrit "ksh" this way: "லட்சுமி" is Lakshmi, "லட்சம்" a lakh.
		return "k"
	case r == 'ச' && i >= 2 && runes[i-1] == sc.virama && runes[i-2] == 'ட':
		return "sh"
	case next != 0:
		return forms[3][:1]
	case i == 0 || southOf(runes[i-1]) != sc:
		return forms[0]
	case runes[i-1] != sc.virama:
		return forms[1]
	case i >= 2 && runes[i-2] == r:
		return forms[3]
	case i >= 2 && tamilNasals[runes[i-2]]:
		return forms[2]
	}
	return forms[0]
}
