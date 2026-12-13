package nlu

import (
	"strings"
	"unicode"
)

// unitTable is every spelling of each unit, under the unit's one name. The parser and the units
// package both read it, so a spelling added here is understood everywhere. Spellings that come
// from speech or Devanagari ("boree", "लीटर", "बोरियां") are matched through the spelling fold.
var unitTable = map[string]string{
	"kg":      "kg kgs kilo kilos kilogram kilograms kila",
	"g":       "g gm gms gram grams gramme",
	"quintal": "quintal quintals kuintal kvintal kwintal qtl",
	"paav":    "paav pav paaw pao pau",
	"l":       "l ltr litre litres liter liters litar",
	"ml":      "ml millilitre milliliter",
	"dozen":   "dozen dozens darjan darjen dozan",
	"piece":   "piece pieces pc pcs nag pis",
	"bori":    "bori bora boriyan boriya bag bags katta kattha kattah katte moote mootai moottai ಮೂಟೆ மூட்டை",
	"peti":    "peti petiyan petiya carton cartons case",
	"dibba":   "dibba dibbe dabba dabbe box boxes",
	"packet":  "packet packets pack packs paket paiket",
	"bottle":  "bottle bottles botal botle botlen",
	"thaili":  "thaili thaila thailiyan pouch",
}

var unitNames, unitFolded = map[string]string{}, map[string]string{}

func init() {
	for name, words := range unitTable {
		for _, w := range strings.Fields(words) {
			unitNames[w] = name
			unitFolded[Canon(Translit(w))] = name
		}
	}
}

// UnitOf is the one name of a unit word, whatever its spelling: "kilo", "KG" and "किलो" are "kg",
// "bag", "boree" and "बोरियां" are "bori". It is "" for a word that is not a unit.
func UnitOf(word string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(word) {
		if unicode.IsLetter(r) {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return ""
	}
	if name, ok := unitNames[b.String()]; ok {
		return name
	}
	return unitFolded[Canon(Translit(word))]
}

// UnitSpellings is every spelling in the unit table, for tests that try each one.
func UnitSpellings() map[string]string {
	out := map[string]string{}
	for w, name := range unitNames {
		out[w] = name
	}
	return out
}

// isUnit is whether a token is a unit word.
func isUnit(tok string) bool { return UnitOf(tok) != "" }
