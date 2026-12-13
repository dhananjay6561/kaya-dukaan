package nlu

import (
	"context"
	"testing"
)

func TestSouthScriptSharesTheRomanKey(t *testing.T) {
	for script, roman := range map[string]string{
		"ಸಾಲ":          "saala",
		"ಬರೆಯಿರಿ":      "bareyiri",
		"ಕೊಟ್ಟಿದ್ದಾರೆ": "kottidaare",
		"ಎಷ್ಟು":        "eshtu",
		"ಬಂದಿದೆ":       "bandide",
		"ಒಂಬತ್ತು":      "ombattu",
		"கடன்":         "kadan",
		"எழுதுங்க":     "ezhudunga",
		"கொடுத்தார்":   "koduthaar",
		"வாங்கினான்":   "vaanginaan",
		"எவ்வளவு":      "evvalavu",
		"வந்துடுச்சு":  "vanduduchu",
		"வித்துடுச்சு": "vithuduchu",
		"அழிச்சிடுங்க": "azhichidunga",
		"ஐநூறு":        "ainooru",
	} {
		if Canon(script) != Canon(roman) {
			t.Errorf("%s keys as %q, %s as %q", script, Canon(script), roman, Canon(roman))
		}
	}
	if in, _ := (Rules{}).Parse(context.Background(), "I am Kavya", "en", Context{Onboarding: SetupOwner}); in.OwnerName != "Kavya" {
		t.Errorf("the Tamil yes ஆம் must not read the English am: %+v", in)
	}
}

func TestSouthDigitsAreNumbers(t *testing.T) {
	for text, want := range map[string]int64{"೪೫೦": 450, "௭௫": 75} {
		if nums := Numbers(Tokens(text)); len(nums) != 1 || nums[0].Int() != want {
			t.Errorf("%q: got %+v want %d", text, nums, want)
		}
	}
}

func TestSouthScriptNameMatchesRomanName(t *testing.T) {
	cands := []Candidate{{ID: 7, Name: "Kavya Nair", Aliases: []string{"kavya"}}}
	for _, text := range []string{"ಕಾವ್ಯ", "காவ்யா"} {
		if m := FindNames(Tokens(text), cands); len(m) == 0 || m[0].ID != 7 {
			t.Errorf("%q did not find Kavya: %+v", text, m)
		}
	}
}

var southCtx = Context{
	Customers: []Candidate{
		{ID: 1, Name: "Ravi Kumar", Aliases: []string{"ravi", "ರವಿ", "ரவி"}},
		{ID: 2, Name: "Meena Selvam", Aliases: []string{"meena", "ಮೀನಾ", "மீனா"}},
		{ID: 3, Name: "Mohana", Aliases: []string{"ಮೋಹನ"}},
	},
	Products: []Candidate{
		{ID: 1, Name: "Sakkare", Aliases: []string{"ಸಕ್ಕರೆ", "சர்க்கரை", "sugar"}},
		{ID: 2, Name: "Akki", Aliases: []string{"ಅಕ್ಕಿ", "அரிசி", "arisi", "rice"}},
	},
}

func TestSouthCaseEndingsStillName(t *testing.T) {
	for text, want := range map[string]string{
		"ರವಿಗೆ":        "ರವಿ",
		"Ravige":       "ravi",
		"ರವಿಯ":         "ರವಿ",
		"ரவிக்கு":      "ரவி",
		"Ravikku":      "ravi",
		"மீனாவோட":      "மீனா",
		"Meenaoda":     "meena",
		"ಮೀನಾಗೆ":       "ಮೀನಾ",
		"ಮೋಹನ":         "ಮೋಹನ",
		"ரவியோட":       "ரவி",
		"meenakku":     "meena",
		"ರವಿ ಕುಮಾರ್ಗೆ": "ರವಿ ಕುಮಾರ್",
	} {
		in, _ := (Rules{}).Parse(context.Background(), text, "", southCtx)
		if in.Customer != want {
			t.Errorf("%q: customer %q, want %q", text, in.Customer, want)
		}
	}
}

func TestSouthNumberWords(t *testing.T) {
	for text, want := range map[string]int64{
		"ಒಂದು": 1, "eradu": 2, "ಮೂರು": 3, "naalku": 4, "ಐದು": 5, "aaru": 6, "ಏಳು": 7, "entu": 8, "ಒಂಬತ್ತು": 9, "hattu": 10,
		"ಹದಿನೈದು": 15, "aivattu": 50, "ನೂರು": 100, "innooru": 200, "ಮುನ್ನೂರು": 300, "ainooru": 500, "ಐನೂರು": 500, "ಒಂಬೈನೂರು": 900,
		"ಸಾವಿರ": 1000, "saavira": 1000, "ಮೂರು ಸಾವಿರ": 3000, "ಎರಡು ಸಾವಿರ ಐನೂರು": 2500, "nalku saavirada innooru": 4200,
		"ಇನ್ನೂರ ಎಪ್ಪತ್ತು": 270, "7 ಸಾವಿರ": 7000, "4 nooru": 400, "1 ಲಕ್ಷ": 100000,
		"ஒன்னு": 1, "rendu": 2, "மூணு": 3, "naalu": 4, "ஐந்து": 5, "ஆறு": 6, "ezhu": 7, "எட்டு": 8, "onbathu": 9, "பத்து": 10,
		"பன்னெண்டு": 12, "முப்பது": 30, "நூறு": 100, "nooru": 100, "இருநூறு": 200, "ஐநூறு": 500, "ezhunooru": 700,
		"ஆயிரம்": 1000, "aayiram": 1000, "ஆயிரத்து ஐநூறு": 1500, "ரெண்டாயிரம்": 2000, "moovaayirathu irunooru": 3200,
		"nootru aimbathu": 150, "நூற்றி இருபது": 120, "irunootri aimbathu": 250, "6 ஆயிரம்": 6000, "3 நூறு": 300,
	} {
		nums := Numbers(Tokens(text))
		if len(nums) == 0 || nums[0].Int() != want {
			t.Errorf("%q: got %+v want %d", text, nums, want)
		}
	}
	if in, _ := (Rules{}).Parse(context.Background(), "Anju ne 200 liya", "hi", Context{}); in.Customer != "Anju" || in.Amount != 200 {
		t.Errorf("the Tamil five must not eat the name Anju: %+v", in)
	}
}

func TestSouthIntents(t *testing.T) {
	for _, c := range []struct {
		text, intent, customer, product string
		amount                          int64
		qty                             float64
	}{
		{"ರವಿಗೆ ಐನೂರು ರೂಪಾಯಿ ಸಾಲ ಬರೆಯಿರಿ", AddCredit, "ರವಿ", "", 500, 0},
		{"Ravige 300 saala bareyiri", AddCredit, "ravi", "", 300, 0},
		{"ರವಿ ಎರಡು ಸಾವಿರ ಐನೂರು ಸಾಮಾನು ತಗೊಂಡ", AddCredit, "ರವಿ", "", 2500, 0},
		{"ಸುನಿಲ್ಗೆ 400 ಸಾಲ ಬರೆಯಿರಿ", AddCredit, "ಸುನಿಲ್", "", 400, 0},
		{"Ravige 650 kotte", AddCredit, "ravi", "", 650, 0},
		{"ரவிக்கு முன்னூறு ரூபாய் கடன் எழுதுங்க", AddCredit, "ரவி", "", 300, 0},
		{"Meenakku 450 kadan ezhudunga", AddCredit, "meena", "", 450, 0},
		{"செல்விக்கு 600 கடன் எழுதுங்க", AddCredit, "செல்வி", "", 600, 0},
		{"ரவி 350 ரூபாய்க்கு சாமான் வாங்கினான்", AddCredit, "ரவி", "", 350, 0},
		{"ರವಿ ಐನೂರು ಕೊಟ್ಟರು", Payment, "ರವಿ", "", 500, 0},
		{"Ravi 2 saavira 500 kottru", Payment, "ravi", "", 2500, 0},
		{"Ganesh 700 kottidaare", Payment, "Ganesh", "", 700, 0},
		{"ಮೀನಾ ಮುನ್ನೂರು ಕೊಟ್ಟಿದ್ದಾರೆ", Payment, "ಮೀನಾ", "", 300, 0},
		{"மீனா இருநூறு கொடுத்தாங்க", Payment, "மீனா", "", 200, 0},
		{"Meena 750 koduthaan", Payment, "meena", "", 750, 0},
		{"Selvi aayirathu ainooru koduthaar", Payment, "Selvi", "", 1500, 0},
		{"ರವಿ ಎಷ್ಟು ಬಾಕಿ", Balance, "ರವಿ", "", 0, 0},
		{"ರವಿಯ ಬಾಕಿ ಎಷ್ಟು", Balance, "ರವಿ", "", 0, 0},
		{"Ravi eshtu baaki", Balance, "ravi", "", 0, 0},
		{"மீனா எவ்வளவு பாக்கி", Balance, "மீனா", "", 0, 0},
		{"Suresh evvalavu baaki", Balance, "Suresh", "", 0, 0},
		{"ಸಕ್ಕರೆ 10 ಕಿಲೋ ಬಂದಿದೆ", StockIn, "", "Sakkare", 0, 10},
		{"sakkare 10 kilo bandide", StockIn, "", "Sakkare", 0, 10},
		{"அரிசி 5 கிலோ வந்துடுச்சு", StockIn, "", "Akki", 0, 5},
		{"arisi 8 kilo vithuduchu", StockOut, "", "Akki", 0, 8},
		{"அரிசி 2 கிலோ விற்றுடுச்சு", StockOut, "", "Akki", 0, 2},
		{"ಸಕ್ಕರೆ ಎಷ್ಟು ಉಳಿದಿದೆ", Stock, "", "Sakkare", 0, 0},
		{"akki eshtu ulidide", Stock, "", "Akki", 0, 0},
		{"ಸಕ್ಕರೆ 20 ಕಿಲೋ ಆರ್ಡರ್ ಮಾಡಿ", Reorder, "", "Sakkare", 0, 20},
		{"அரிசி 25 கிலோ ஆர்டர் பண்ணுங்க", Reorder, "", "Akki", 0, 25},
		{"ಕೊನೆಯದು ಅಳಿಸಿ", Undo, "", "", 0, 0},
		{"ತಪ್ಪಾಗಿದೆ", Undo, "", "", 0, 0},
		{"tappaagide, alisi", Undo, "", "", 0, 0},
		{"அதை அழிச்சிடுங்க", Undo, "", "", 0, 0},
		{"தப்பா போச்சு", Undo, "", "", 0, 0},
		{"adhu thappa pochu", Undo, "", "", 0, 0},
	} {
		in, _ := (Rules{}).Parse(context.Background(), c.text, "", southCtx)
		if in.Type != c.intent || in.Customer != c.customer || in.Product != c.product || in.Amount != c.amount || in.Qty != c.qty {
			t.Errorf("%q: got %s %q %q %d %v, want %s %q %q %d %v", c.text, in.Type, in.Customer, in.Product, in.Amount, in.Qty, c.intent, c.customer, c.product, c.amount, c.qty)
		}
	}
}

func TestSouthStemsNeedAnEnding(t *testing.T) {
	for _, text := range []string{"Kotambari 200 rupees", "Salaam bhaiya", "Vandana ne 300 diye"} {
		in, _ := (Rules{}).Parse(context.Background(), text, "hi", southCtx)
		if in.Type == Payment && text == "Kotambari 200 rupees" || in.Type == AddCredit && text == "Salaam bhaiya" || in.Type == StockIn {
			t.Errorf("%q read as %s", text, in.Type)
		}
	}
	if !southPay.has(Canon("kottaru")) || southPay.has(Canon("kotambari")) || !southCredit.has(Canon("ಸಾಲದ")) || southCredit.has(Canon("salaam")) {
		t.Error("a short stem must match only with a usual ending")
	}
}

func TestLLMSouthAmountMustMatchWhatWasSaid(t *testing.T) {
	for _, c := range []struct {
		text, out string
		want      int64
	}{
		{"ರವಿಗೆ ಐನೂರು ಸಾಲ ಬರೆಯಿರಿ", `{"intent":"add_credit","customer":"Ravi","amount":100,"amount_words":"ಐನೂರು"}`, 0},
		{"ರವಿಗೆ ಐನೂರು ಸಾಲ ಬರೆಯಿರಿ", `{"intent":"add_credit","customer":"Ravi","amount":100}`, 0},
		{"Ravi moovattu kottru", `{"intent":"payment","customer":"Ravi","amount":300,"amount_words":"moovattu"}`, 0},
		{"மீனா ஆயிரத்து இருநூறு கொடுத்தாங்க", `{"intent":"payment","customer":"Meena","amount":1020,"amount_words":"ஆயிரத்து இருநூறு"}`, 0},
		{"Meenakku ainooru kadan", `{"intent":"add_credit","customer":"Meena","amount":5,"amount_words":"ainooru"}`, 0},
		{"రవికి ఐదు వందలు అప్పు", `{"intent":"add_credit","customer":"Ravi","amount":500,"amount_words":"ఐదు వందలు"}`, 0},
		{"ರವಿಗೆ ಐನೂರು ಸಾಲ ಬರೆಯಿರಿ", `{"intent":"add_credit","customer":"Ravi","amount":500,"amount_words":"ಐನೂರು"}`, 500},
		{"மீனா ஆயிரத்து இருநூறு கொடுத்தாங்க", `{"intent":"payment","customer":"Meena","amount":1200,"amount_words":"ஆயிரத்து இருநூறு"}`, 1200},
		{"Ravi eradu saavirada ainooru kottru", `{"intent":"payment","customer":"Ravi","amount":2500}`, 2500},
	} {
		if in := parseWith(t, c.out, c.text); in.Amount != c.want {
			t.Errorf("%q with %s: amount %d, want %d", c.text, c.out, in.Amount, c.want)
		}
	}
}

func TestSouthKeywordsAndHonorificsAreNoNames(t *testing.T) {
	c := Context{
		Customers: []Candidate{{ID: 1, Name: "Anil Rao", Aliases: []string{"anil"}}, {ID: 2, Name: "Lakshmi Bai", Aliases: []string{"lakshmi"}}},
		Products:  []Candidate{{ID: 1, Name: "Arhar dal", Aliases: []string{"arhar"}}},
	}
	in, _ := (Rules{}).Parse(context.Background(), "ಜಾನ್ ಅಂಕಲ್ 300 ಕೊಟ್ಟರು", "", c)
	if in.Type != Payment || in.Customer != "ಜಾನ್ ಅಂಕಲ್" {
		t.Errorf("an uncle in Kannada is no Anil: %+v", in)
	}
	in, _ = (Rules{}).Parse(context.Background(), "ஜான் அங்கிள் 300 கொடுத்தார்", "", c)
	if in.Type != Payment || in.Customer != "ஜான் அங்கிள்" {
		t.Errorf("an uncle in Tamil is no Anil: %+v", in)
	}
	in, _ = (Rules{}).Parse(context.Background(), "5 ಮೂಟೆ ಆರ್ಡರ್ ಮಾಡಿ", "", c)
	if in.Type != Reorder || in.Product != "" {
		t.Errorf("the Kannada order word is no arhar: %+v", in)
	}
	in, _ = (Rules{}).Parse(context.Background(), "லட்சுமிக்கு 200 கடன் எழுதுங்க", "", c)
	if in.Type != AddCredit || in.Customer != "லட்சுமி" || in.Amount != 200 {
		t.Errorf("the Tamil ksh should find Lakshmi: %+v", in)
	}
	for _, w := range []string{"ಮೂಟೆ", "moote", "மூட்டை", "moottai"} {
		if UnitOf(w) != "bori" {
			t.Errorf("%s is a bori, got %q", w, UnitOf(w))
		}
	}
}
