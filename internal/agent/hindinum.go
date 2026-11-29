package agent

import (
	"regexp"
	"strconv"
	"strings"
)

var hindiUpTo99 = strings.Fields(`एक दो तीन चार पाँच छह सात आठ नौ दस
ग्यारह बारह तेरह चौदह पंद्रह सोलह सत्रह अठारह उन्नीस बीस
इक्कीस बाईस तेईस चौबीस पच्चीस छब्बीस सत्ताईस अट्ठाईस उनतीस तीस
इकतीस बत्तीस तैंतीस चौंतीस पैंतीस छत्तीस सैंतीस अड़तीस उनतालीस चालीस
इकतालीस बयालीस तैंतालीस चवालीस पैंतालीस छियालीस सैंतालीस अड़तालीस उनचास पचास
इक्यावन बावन तिरेपन चौवन पचपन छप्पन सत्तावन अट्ठावन उनसठ साठ
इकसठ बासठ तिरेसठ चौंसठ पैंसठ छियासठ सड़सठ अड़सठ उनहत्तर सत्तर
इकहत्तर बहत्तर तिहत्तर चौहत्तर पचहत्तर छिहत्तर सतहत्तर अठहत्तर उनासी अस्सी
इक्यासी बयासी तिरासी चौरासी पचासी छियासी सत्तासी अट्ठासी नवासी नब्बे
इक्यानवे बानवे तिरानवे चौरानवे पचानवे छियानवे सत्तानवे अट्ठानवे निन्यानवे`)

// hindiNumber spells n the way it is said in Hindi: 1400 -> "एक हज़ार चार सौ".
// Voices read digit groups like "1,400" as "1 चार सौ", so spoken replies use words.
func hindiNumber(n int64) string {
	if n == 0 {
		return "शून्य"
	}
	if n < 0 {
		return "माइनस " + hindiNumber(-n)
	}
	var parts []string
	for _, u := range []struct {
		size int64
		name string
	}{{10000000, "करोड़"}, {100000, "लाख"}, {1000, "हज़ार"}, {100, "सौ"}} {
		if n >= u.size {
			parts = append(parts, hindiNumber(n/u.size), u.name)
			n %= u.size
		}
	}
	if n > 0 {
		parts = append(parts, hindiUpTo99[n-1])
	}
	return strings.Join(parts, " ")
}

var digitsRe = regexp.MustCompile(`\d[\d,]*`)

// spellNumbersHindi replaces every number in a Hindi spoken line with words.
func spellNumbersHindi(s string) string {
	return digitsRe.ReplaceAllStringFunc(s, func(m string) string {
		n, err := strconv.ParseInt(strings.ReplaceAll(m, ",", ""), 10, 64)
		if err != nil {
			return m
		}
		return hindiNumber(n)
	})
}
