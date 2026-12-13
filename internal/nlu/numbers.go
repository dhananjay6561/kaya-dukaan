package nlu

import (
	"errors"
	"math"
	"strconv"
	"strings"
)

var hindiUnits = strings.Fields(`
ek do teen char paanch chhah saat aath nau das
gyarah barah terah chaudah pandrah solah satrah atharah unnis bees
ikkis bais teis chaubis pachchis chhabbis sattais atthais untis tees
iktis battis taintis chauntis paintis chhattis saintis adtis untalis chalis
iktalis bayalis taintalis chavalis paintalis chhiyalis saintalis adtalis unchas pachaas
ikyavan bavan tirpan chauvan pachpan chhappan sattavan atthavan unsath saath
iksath basath tirsath chausath painsath chhiyasath sadsath adsath unhattar sattar
ikhattar bahattar tihattar chauhattar pachhattar chhihattar satattar athattar unasi assi
ikyasi bayasi tirasi chaurasi pachasi chhiyasi sattasi athasi navasi nabbe
ikyanve banve tiranve chauranve pachanve chhiyanve sattanve atthanve ninyanve`)

var englishSmall = strings.Fields(`one two three four five six seven eight nine ten
eleven twelve thirteen fourteen fifteen sixteen seventeen eighteen nineteen`)

var englishTens = map[string]int64{"twenty": 20, "thirty": 30, "forty": 40, "fifty": 50, "sixty": 60, "seventy": 70, "eighty": 80, "ninety": 90}

var numberWords = map[string]int64{}

const (
	mulHundred  = -100
	mulThousand = -1000
	mulLakh     = -100000
)

var fractions = map[string]float64{"dedh": 1.5, "derh": 1.5, "dhai": 2.5, "adhai": 2.5, "dhaai": 2.5}
var fractionAdds = map[string]float64{"sava": 0.25, "sawa": 0.25, "sade": 0.5, "sadhe": 0.5, "saade": 0.5, "saadhe": 0.5, "sarhe": 0.5, "paune": -0.25}

// beforeUnit are amounts said only before a unit: "aadha kilo", "paav kilo". "Ek paav" is a unit.
var beforeUnit = map[string]float64{"adha": 0.5, "adhi": 0.5, "adhe": 0.5, "half": 0.5, "pav": 0.25, "pao": 0.25, "pau": 0.25, "quarter": 0.25}

func unitNext(toks []string, i int) bool {
	return i+1 < len(toks) && isUnit(toks[i+1])
}

func init() {
	for i, w := range hindiUnits {
		numberWords[Canon(w)] = int64(i + 1)
	}
	for _, alt := range [][2]any{{"char", 4}, {"chaar", 4}, {"panch", 5}, {"chhe", 6}, {"chhai", 6}, {"chah", 6}, {"sat", 7}, {"nau", 9}, {"nao", 9}, {"pachas", 50}, {"pachaas", 50}, {"sath", 60}, {"nabe", 90}, {"nabbe", 90}, {"bis", 20}, {"tis", 30}} {
		numberWords[Canon(alt[0].(string))] = int64(alt[1].(int))
	}
	for i, w := range englishSmall {
		numberWords[Canon(w)] = int64(i + 1)
	}
	for w, v := range englishTens {
		numberWords[Canon(w)] = v
	}
	for _, w := range []string{"sau", "so", "hundred"} {
		numberWords[Canon(w)] = mulHundred
	}
	for _, w := range []string{"hazaar", "hazar", "hajar", "thousand", "hazaar"} {
		numberWords[Canon(w)] = mulThousand
	}
	for _, w := range []string{"lakh", "lac", "lakhs"} {
		numberWords[Canon(w)] = mulLakh
	}
	// "do" is also "do" (give) in "likh do"; "so" collides with English. Handled by context in Numbers.
}

// Number is a numeric value found in the token stream. Unclear marks one Kaya should ask about
// instead of using, like "100 lakh lakh".
type Number struct {
	Value   float64
	Start   int
	End     int // exclusive
	Unclear bool
}

// Int rounds to the nearest whole number, half up, so "260.50" is 261. A value too big for an
// int64 gives the largest one.
func (n Number) Int() int64 {
	if n.Value >= math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(math.Floor(n.Value + 0.5))
}

func digits(t string) (float64, bool) {
	if !isNumStr(t) {
		return 0, false
	}
	v, err := strconv.ParseFloat(t, 64)
	return v, err == nil || errors.Is(err, strconv.ErrRange)
}

// Numbers finds digit and spoken numbers: "do sau saath" -> 260, "dhai sau" -> 250, "two fifty" -> 250,
// "1,140" -> 1140, "sade teen hazaar" -> 3500, "1.5 lakh" -> 150000, "2 lakh 50 hazaar" -> 250000.
func Numbers(toks []string) []Number {
	var out []Number
	i := 0
	for i < len(toks) {
		start := i
		var total, current, lastBig float64
		var got, unclear bool
		var frac, fracAdd float64
		for i < len(toks) {
			t := toks[i]
			c := Canon(t)
			if v, ok := digits(t); ok {
				if got && (lastBig == 0 || current != 0 || v >= lastBig || !endsAmount(toks, i)) {
					break
				}
				current += v + fracAdd
				fracAdd = 0
				got = true
				i++
				continue
			}
			if f, ok := fractions[c]; ok && !got && unitNext(toks, i) {
				// "dedh kilo" is 1.5; "dedh sau" is 150, below.
				current = f
				got = true
				i++
				continue
			}
			if f, ok := beforeUnit[c]; ok && !got && unitNext(toks, i) {
				current = f
				got = true
				i++
				continue
			}
			if f, ok := fractions[c]; ok && i+1 < len(toks) && numberWords[Canon(toks[i+1])] < 0 {
				frac = f
				got = true
				i++
				continue
			}
			if f, ok := fractionAdds[c]; ok && !got && f != 0.5 && unitNext(toks, i) {
				// "sava kilo" is 1.25, "paune kilo" 0.75.
				current = 1 + f
				got = true
				i++
				continue
			}
			if f, ok := fractionAdds[c]; ok && i+1 < len(toks) && (numberWords[Canon(toks[i+1])] != 0 || isNumStr(toks[i+1])) {
				fracAdd = f
				i++
				continue
			}
			if got && (c == "and" || c == "aur") && i+1 < len(toks) && numberWords[Canon(toks[i+1])] > 0 {
				i++
				continue
			}
			v, ok := numberWords[c]
			if !ok || !numberContext(toks, i, got) {
				break
			}
			switch {
			case v > 0:
				if got && current > 0 && current < 10 && v >= 10 && v < 100 && !words2(toks, start, i) {
					// "two fifty" -> 250
					current = current*100 + float64(v)
				} else {
					current += float64(v)
				}
				if fracAdd != 0 {
					current += fracAdd
					fracAdd = 0
				}
			case v < 0:
				mul := float64(-v)
				base := current
				if frac != 0 {
					base, frac = frac, 0
				}
				if base == 0 {
					// "sava sau" is 125, "paune hazaar" 750.
					base, fracAdd = 1+fracAdd, 0
				}
				if mul >= 1000 {
					unclear = unclear || lastBig != 0 && mul >= lastBig
					total += base * mul
					current, lastBig = 0, mul
				} else {
					current = base * mul
				}
			}
			got = true
			i++
		}
		if got {
			out = append(out, Number{Value: total + current, Start: start, End: i, Unclear: unclear})
		}
		if i == start {
			i++
		}
	}
	return out
}

// endsAmount reports whether the digits at i close an amount after lakh or hazaar, as in
// "2 lakh 50 hazaar" or "1 hazaar 500 udhaar", and not "5 hazaar 15 tarikh ko".
func endsAmount(toks []string, i int) bool {
	if i+1 >= len(toks) {
		return true
	}
	c := Canon(toks[i+1])
	return numberWords[c] < 0 || moneyAfter[c] || strongCredit[c] || weakCredit[c] || strongPay[c] || weakPay[c]
}

func words2(toks []string, start, i int) bool {
	for _, t := range toks[start:i] {
		if v := numberWords[Canon(t)]; v < 0 {
			return true
		}
	}
	return false
}

// numberContext rules out number words used as ordinary words ("likh do", "so").
func numberContext(toks []string, i int, inNumber bool) bool {
	c := Canon(toks[i])
	switch c {
	case "do":
		if inNumber {
			return true
		}
		if i > 0 {
			switch Canon(toks[i-1]) {
			case "likh", "bhej", "de", "kar", "hata", "bata", "rakh", "chod", "jod", "dal", "mita", "le", "dila", "sun", "rehne":
				return false
			}
		}
		if i+1 >= len(toks) {
			return false
		}
		return true
	case "so":
		return inNumber
	case "ek":
		return true
	}
	return true
}
