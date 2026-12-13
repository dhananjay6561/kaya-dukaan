package nlu

import (
	"strings"
	"unicode"
)

var devVowels = map[rune]string{
	'अ': "a", 'आ': "aa", 'इ': "i", 'ई': "ee", 'उ': "u", 'ऊ': "oo", 'ऋ': "ri",
	'ए': "e", 'ऐ': "ai", 'ओ': "o", 'औ': "au", 'ऑ': "o",
}

var devConsonants = map[rune]string{
	'क': "k", 'ख': "kh", 'ग': "g", 'घ': "gh", 'ङ': "n",
	'च': "ch", 'छ': "chh", 'ज': "j", 'झ': "jh", 'ञ': "n",
	'ट': "t", 'ठ': "th", 'ड': "d", 'ढ': "dh", 'ण': "n",
	'त': "t", 'थ': "th", 'द': "d", 'ध': "dh", 'न': "n",
	'प': "p", 'फ': "ph", 'ब': "b", 'भ': "bh", 'म': "m",
	'य': "y", 'र': "r", 'ल': "l", 'व': "v", 'श': "sh", 'ष': "sh", 'स': "s", 'ह': "h",
	'\u0958': "q", '\u0959': "kh", '\u095A': "g", '\u095B': "z", '\u095C': "r", '\u095D': "rh", '\u095E': "f", '\u095F': "y",
}

var devMatras = map[rune]string{
	'ा': "aa", 'ि': "i", 'ी': "ee", 'ु': "u", 'ू': "oo", 'ृ': "ri",
	'े': "e", 'ै': "ai", 'ो': "o", 'ौ': "au", 'ॉ': "o", 'ॅ': "e",
}

var nuktaForms = map[rune]string{'क': "q", 'ख': "kh", 'ग': "g", 'ज': "z", 'ड': "r", 'ढ': "rh", 'फ': "f"}

const (
	virama    = '्'
	nukta     = '़'
	anusvara  = 'ं'
	candra    = 'ँ'
	visarga   = 'ः'
	devDanda  = '।'
	devDigit0 = '०'
)

// HasDevanagari reports whether s contains any Devanagari letter.
func HasDevanagari(s string) bool {
	for _, r := range s {
		if r >= 0x0900 && r <= 0x097F {
			return true
		}
	}
	return false
}

type syl struct {
	cons  string
	vowel string
	hasV  bool
}

// Translit turns Devanagari into simple roman Hinglish ("रमेश भैया ने 260" -> "ramesh bhaiya ne 260").
// Other text passes through unchanged.
func Translit(s string) string {
	if !HasDevanagari(s) {
		return s
	}
	var out strings.Builder
	runes := []rune(s)
	i := 0
	for i < len(runes) {
		r := runes[i]
		if r >= devDigit0 && r <= devDigit0+9 {
			out.WriteRune('0' + (r - devDigit0))
			i++
			continue
		}
		if r == devDanda || r == '॥' {
			out.WriteRune('.')
			i++
			continue
		}
		if _, ok := devConsonants[r]; ok || devVowels[r] != "" {
			j := i
			for j < len(runes) && isDevLetter(runes[j]) {
				j++
			}
			out.WriteString(translitWord(runes[i:j]))
			i = j
			continue
		}
		if isDevLetter(r) {
			i++
			continue
		}
		out.WriteRune(r)
		i++
	}
	return out.String()
}

func isDevLetter(r rune) bool {
	return r >= 0x0900 && r <= 0x097F && r != devDanda && r != '॥' && (r < devDigit0 || r > devDigit0+9)
}

func translitWord(w []rune) string {
	var syls []syl
	for i := 0; i < len(w); i++ {
		r := w[i]
		switch {
		case devVowels[r] != "":
			syls = append(syls, syl{vowel: devVowels[r], hasV: true})
		case devConsonants[r] != "":
			c := devConsonants[r]
			if i+1 < len(w) && w[i+1] == nukta {
				if f, ok := nuktaForms[r]; ok {
					c = f
				}
				i++
			}
			s := syl{cons: c}
			if i+1 < len(w) {
				next := w[i+1]
				if m, ok := devMatras[next]; ok {
					s.vowel, s.hasV = m, true
					i++
				} else if next == virama {
					s.hasV = true
					i++
				}
			}
			syls = append(syls, s)
		case r == anusvara || r == candra:
			if len(syls) > 0 {
				syls[len(syls)-1].vowel = inherent(syls[len(syls)-1]) + "n"
				syls[len(syls)-1].hasV = true
			}
		case r == visarga:
			if len(syls) > 0 {
				syls[len(syls)-1].vowel = inherent(syls[len(syls)-1]) + "h"
				syls[len(syls)-1].hasV = true
			}
		}
	}
	var b strings.Builder
	for i, s := range syls {
		b.WriteString(s.cons)
		if s.hasV {
			b.WriteString(s.vowel)
			continue
		}
		if i == len(syls)-1 && len(syls) > 1 {
			continue
		}
		// Schwa deletion: V C(a) C V -> drop the inherent a.
		if i > 0 && i+1 < len(syls) && endsInVowel(syls[i-1]) && syls[i+1].cons != "" && (syls[i+1].hasV && syls[i+1].vowel != "") {
			continue
		}
		b.WriteString("a")
	}
	return b.String()
}

func inherent(s syl) string {
	if s.hasV {
		return s.vowel
	}
	return "a"
}

func endsInVowel(s syl) bool {
	return !s.hasV || s.vowel != ""
}

// Canon reduces a roman word to a spelling-insensitive key: "Udhaar" and "udhar" both become "udhar".
// A Kannada or Tamil word is spelled in roman first, so "ಸಾಲ" and "saala" share a key, except the
// Tamil yes "ஆம்", which in roman is the English "am".
func Canon(word string) string {
	w := Normalize(word)
	if w != "ஆம்" {
		w = SouthRoman(w)
	}
	w = strings.ToLower(w)
	var b strings.Builder
	for _, r := range w {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	w = b.String()
	for _, p := range [][2]string{{"chh", "ch"}, {"sh", "s"}, {"ph", "f"}, {"w", "v"}, {"z", "j"}, {"q", "k"}, {"ee", "i"}, {"oo", "u"}, {"aa", "a"}, {"ii", "i"}, {"uu", "u"}} {
		w = strings.ReplaceAll(w, p[0], p[1])
	}
	var out []rune
	for _, r := range w {
		if len(out) > 0 && out[len(out)-1] == r {
			continue
		}
		out = append(out, r)
	}
	if n := len(out); n > 2 && out[n-1] == 'h' && strings.ContainsRune("aeiou", out[n-2]) {
		out = out[:n-1]
	}
	return string(out)
}

// Tokens splits text into lowercase words, keeping digits joined ("1,140" -> "1140", "₹260" -> "260",
// "260.50" -> "260.50").
func Tokens(text string) []string {
	text = strings.ToLower(Translit(strings.Map(southDigit, Normalize(text))))
	text = strings.NewReplacer("₹", " ₹ ", "rs.", " rs ", "/-", " ").Replace(text)
	var toks []string
	var cur strings.Builder
	runes := []rune(text)
	flush := func() {
		if cur.Len() > 0 {
			toks = append(toks, cur.String())
			cur.Reset()
		}
	}
	for i, r := range runes {
		switch {
		case r == ',' && cur.Len() > 0 && isDigitStr(cur.String()) && i+1 < len(runes) && unicode.IsDigit(runes[i+1]):
		case r == '.' && cur.Len() > 0 && numeric(cur.String()) && i+1 < len(runes) && unicode.IsDigit(runes[i+1]):
			cur.WriteRune(r)
		case unicode.IsDigit(r):
			if cur.Len() > 0 && !numeric(cur.String()) {
				flush()
			}
			cur.WriteRune(r)
		case unicode.IsLetter(r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r):
			if cur.Len() > 0 && numeric(cur.String()) {
				flush()
			}
			cur.WriteRune(r)
		case r == '₹':
			flush()
			toks = append(toks, "₹")
		default:
			flush()
		}
	}
	flush()
	return toks
}

func isDigitStr(s string) bool {
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return s != ""
}

func numeric(s string) bool {
	return strings.Trim(s, ".") != "" && isDigitStr(strings.ReplaceAll(s, ".", ""))
}

// isNumStr reports whether s is a number token: digits, with at most one decimal point inside.
func isNumStr(s string) bool {
	whole, frac, dot := strings.Cut(s, ".")
	return isDigitStr(whole) && (!dot || isDigitStr(frac))
}
