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
		"மீனாவோட":      "மீனாவ",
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
