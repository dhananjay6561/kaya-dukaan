package nlu

import (
	"context"
	"strings"
	"unicode"
)

// Rules is the built-in parser. It needs no API key, so the app works fully offline for Hindi,
// Hinglish and English; the LLM parser takes over when a key is set.
type Rules struct{}

func (Rules) Name() string { return "built-in" }

var (
	yesWords      = set("haan ha han haa hanji haanji ok okay theek thik yes yeah yep sure bilkul chalega sahi correct right done kardo")
	noWords       = set("nahi nahin na mat no nope rehne cancel nako illa")
	fillerWords   = set("do de ji bhai hai haan kar karo bhej bhejo dijiye please plz ab abhi")
	firstWords    = set("pehla pehle pahla first ek 1")
	secondWords   = set("dusra doosra second do 2")
	strongPay     = set("jama chuka chukaya chukaye chukta wapas vapas lauta lautaya paid payment received returned repaid bhar bhara")
	strongCredit  = set("udhar udhaar credit took khate khata add")
	weakPay       = set("diye diya de mile mila mil gave given")
	weakCredit    = set("likh likho likhdo liya li le gaye gaya gayi lekar le gaya")
	unitWords     = set("kilo kg kgs kilogram gram gm grams litre liter ltr litres packet packets pack bori bag bags peti dibba dabba box boxes carton dozen darjan piece pieces pc bottle botal quintal katta kattha thaili")
	moneyAfter    = set("rupaye rupay rupees rupee rs ₹ ka ki ke udhar udhaar likh likho jama diye de mile total ruppe rupye")
	particles     = set("ne ko ka ke ki se took paid gave has owes owe gives")
	langNames     = map[string]string{"hindi": "hi", "english": "en", "angrezi": "en", "inglish": "en", "kannada": "kn", "kannad": "kn", "tamil": "ta", "telugu": "te", "marathi": "mr", "bangla": "bn", "bengali": "bn", "gujarati": "gu", "punjabi": "pa", "malayalam": "ml"}
	greetingWords = set("hi hello hey namaste namaskar namaskara vanakkam helo")
)

func has(canon []string, phrase string) bool {
	words := strings.Fields(phrase)
	for i := range canon {
		if i+len(words) > len(canon) {
			return false
		}
		ok := true
		for j, w := range words {
			if canon[i+j] != Canon(w) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func anyOf(canon []string, phrases ...string) bool {
	for _, p := range phrases {
		if has(canon, p) {
			return true
		}
	}
	return false
}

func countIn(canon []string, m map[string]bool) int {
	n := 0
	for _, c := range canon {
		if m[c] {
			n++
		}
	}
	return n
}

func (Rules) Parse(_ context.Context, text, langHint string, c Context) (Intent, error) {
	in := Intent{Type: Unknown, Engine: "built-in", Lang: LangOr(text, langHint)}
	toks := Tokens(text)
	canon := make([]string, len(toks))
	for i, t := range toks {
		canon[i] = Canon(t)
	}
	if len(toks) == 0 {
		return in, nil
	}

	if c.Onboarding {
		return parseOnboarding(toks, canon, in), nil
	}

	short := len(toks) <= 5
	if short && c.Asking == "" && len(toks) <= 3 && countIn(canon, yesWords)+countIn(canon, noWords) > 0 && len(Numbers(toks)) == 0 && len(FindNames(toks, c.Customers)) == 0 && len(FindNames(toks, c.Products)) == 0 {
		in.Type, in.Confidence = Yes, 0.9
		if countIn(canon, noWords) > 0 {
			in.Type = No
		}
		return in, nil
	}
	if short && c.Asking != "" {
		if countIn(canon, noWords) > 0 {
			in.Type, in.Confidence = No, 0.95
			return in, nil
		}
		if countIn(canon, firstWords) > 0 && c.Asking == "choose" {
			in.Type, in.Choice, in.Confidence = Yes, 1, 0.9
			return in, nil
		}
		if countIn(canon, secondWords) > 0 && c.Asking == "choose" {
			in.Type, in.Choice, in.Confidence = Yes, 2, 0.9
			return in, nil
		}
		if countIn(canon, yesWords) > 0 || (countIn(canon, fillerWords) == len(canon)) {
			in.Type, in.Confidence = Yes, 0.95
			return in, nil
		}
	}

	matches := FindNames(toks, c.Customers)
	var named *Match
	people := 0
	if len(matches) > 0 {
		named = &matches[0]
		in.Customer = strings.TrimSpace(strings.Join(toks[named.Start:named.End], " "))
		if one, ties := Resolve(matches); one == nil && len(ties) > 1 {
			in.Customer = toks[named.Start]
		}
		// Different people named in different places ("Ramesh ... Sharma ji") is never one entry.
		spans := map[int]bool{}
		for _, m := range matches {
			spans[m.Start] = true
		}
		people = len(spans)
	}

	switch {
	case anyOf(canon, "galat", "galti", "hata", "hatao", "hata do", "undo", "mita", "mitao", "wrong", "remove last") ||
		(c.Asking == "" && has(canon, "cancel")):
		in.Type, in.Confidence = Undo, 0.9
		return in, nil
	case anyOf(canon, "ruk jao", "ruko", "ruk ja", "pause", "band karo", "stop"):
		in.Type, in.Confidence = Pause, 0.9
		return in, nil
	case anyOf(canon, "chalu", "shuru", "resume", "start", "wapas aa", "continue"):
		in.Type, in.Confidence = Resume, 0.9
		return in, nil
	case anyOf(canon, "status", "kya kiya", "last actions", "kya kya kiya"):
		in.Type, in.Confidence = Status, 0.9
		return in, nil
	case anyOf(canon, "help", "madad", "kya kar sakti", "kya kar sakte", "what can you", "kaise use"):
		in.Type, in.Confidence = Help, 0.9
		return in, nil
	case named == nil && anyOf(canon, "aaj ka hisab", "aaj ka hisaab", "summary", "aaj kitna", "din ka", "report", "today", "aaj ki", "hisab sunao", "hisaab sunao", "hisab batao", "aaj ka"):
		in.Type, in.Confidence = Summary, 0.9
		return in, nil
	case anyOf(canon, "yaad", "remind", "reminder", "tagada", "tagaada"):
		in.Type, in.Confidence = Remind, 0.85
		return in, nil
	case named == nil && anyOf(canon, "kis kis", "kaun kaun", "sabse jyada", "sabse zyada", "who owes", "sab ka baki", "kitne log", "list", "kiska kitna", "sabka"):
		in.Type, in.Confidence = Dues, 0.9
		return in, nil
	}

	products := FindNames(toks, c.Products)
	if f, ok := followUp(toks, canon, c, products, named); ok {
		in.Type, in.Confidence = f.Type, 0.85
		in.Product, in.Customer = f.Product, f.Customer
		return in, nil
	}
	orderWords := anyOf(canon, "order", "mangva", "mangwa", "manga", "mangao", "reorder", "bhej", "bhejo")
	if len(products) > 0 && named == nil {
		in2 := anyOf(canon, "aa gaya", "aa gayi", "aa gaye", "aa gai", "aa gae", "aa gyi", "aa gya", "aa gye", "aaya", "aayi", "aaye", "aai", "mil gaya", "mil gayi", "mil gai", "received", "arrived", "delivered", "aa chuka", "aa chuki", "jod do", "add karo", "came")
		out := anyOf(canon, "bik gaya", "bik gayi", "bik gaye", "bik gai", "bik gae", "bik gyi", "bik gya", "bik gye", "bika", "biki", "beche", "becha", "bech diya", "sold", "kharab", "tut gaya", "toot gaya", "waste", "use ho gaya", "nikal gaya")
		if (in2 || out) && !anyOf(canon, "order", "mangva", "mangwa", "bhej", "bhejo") {
			in.Type, in.Confidence, in.Product = StockIn, 0.9, products[0].Name
			if out {
				in.Type = StockOut
			}
			for _, n := range Numbers(toks) {
				if n.End < len(toks) && (unitWords[Canon(toks[n.End])] || n.End == products[0].Start) {
					in.Qty = int(n.Int())
					if unitWords[Canon(toks[n.End])] {
						in.Unit = toks[n.End]
					}
				}
			}
			return in, nil
		}
	}
	stockWords := anyOf(canon, "kitna", "kitni", "kitne", "bacha", "bachi", "bache", "left", "how much", "how many", "stock")
	if !orderWords && stockWords && named == nil && (len(products) > 0 || has(canon, "stock")) {
		in.Type, in.Confidence = Stock, 0.9
		if len(products) > 0 {
			in.Product = products[0].Name
		}
		return in, nil
	}
	if anyOf(canon, "order", "mangva", "mangwa", "manga", "mangao", "khatam", "khatm", "reorder", "stock", "kam ho", "kam hai", "khatam hone", "khatm hone", "khatm ho") ||
		(len(products) > 0 && anyOf(canon, "bhej", "bhejo")) {
		in.Type, in.Confidence = Reorder, 0.9
		if len(products) > 0 {
			in.Product = products[0].Name
			for _, n := range Numbers(toks) {
				if n.End < len(toks) && (unitWords[Canon(toks[n.End])] || n.End == products[0].Start) {
					in.Qty = int(n.Int())
					in.Unit = toks[n.End]
					if !unitWords[Canon(in.Unit)] {
						in.Unit = ""
					}
				}
			}
		}
		return in, nil
	}

	amount, said := pickAmount(toks, products)
	in.Amount, in.AmountSaid = amount, said

	if anyOf(canon, "kitna baki", "kitne baki", "baki kitna", "baki kitne", "balance", "hisab", "kitna dena", "owe", "owes", "kitna hua", "kitna hai", "kitne hai", "kitna bacha", "khata dikhao", "khata batao", "how much") && amount == 0 {
		in.Type, in.Confidence = Balance, 0.9
		if named == nil {
			in.Customer = guessName(toks, canon)
			if in.Customer == "" {
				in.Type = Dues
			}
		}
		return in, nil
	}

	kind := ""
	conf := 0.9
	switch {
	case countIn(canon, strongPay) > 0:
		kind = Payment
	case countIn(canon, strongCredit) > 0:
		kind = AddCredit
	case countIn(canon, weakPay) > 0:
		kind = Payment
		if has(canon, "ko") && !has(canon, "se") {
			kind = AddCredit
		}
		conf = 0.8
	case countIn(canon, weakCredit) > 0:
		kind = AddCredit
		conf = 0.8
	}
	if kind != "" {
		if people > 1 {
			conf = 0.3
		}
		in.Type, in.Confidence = kind, conf
		if named == nil {
			in.Customer = guessName(toks, canon)
		}
		if in.Customer == "" {
			in.Confidence = 0.5
		}
		in.Items = itemsSaid(toks, canon)
		return in, nil
	}

	if countIn(canon, greetingWords) > 0 && short {
		in.Type, in.Confidence = Greeting, 0.95
		return in, nil
	}
	if named != nil && amount > 0 {
		in.Type, in.Confidence = Unknown, 0.6
		return in, nil
	}
	if named != nil {
		in.Type, in.Confidence = Balance, 0.7
		return in, nil
	}
	return in, nil
}

var followWords = set("aur and or what about kya hai hain ka ki ke ji bhi")

// followUp reads "aur cheeni?" after a stock question as a stock question about cheeni, and
// "aur Sharma ji ka?" after a balance question as a balance question about Sharma ji.
func followUp(toks, canon []string, c Context, products []Match, named *Match) (Intent, bool) {
	if c.PrevIntent == "" || len(toks) > 5 {
		return Intent{}, false
	}
	for i, cw := range canon {
		inName := (named != nil && i >= named.Start && i < named.End)
		for _, p := range products {
			if i >= p.Start && i < p.End {
				inName = true
			}
		}
		if !inName && !followWords[cw] {
			return Intent{}, false
		}
	}
	switch c.PrevIntent {
	case Stock, StockIn, StockOut, Reorder:
		if len(products) > 0 {
			return Intent{Type: Stock, Product: products[0].Name}, true
		}
	case Balance, Remind:
		if named != nil {
			return Intent{Type: Balance, Customer: strings.Join(toks[named.Start:named.End], " ")}, true
		}
	}
	return Intent{}, false
}

// pickAmount prefers a number next to a money word ("260 udhaar", "₹500") and skips quantities
// ("do kilo", "ek tel").
func pickAmount(toks []string, products []Match) (int64, string) {
	nums := Numbers(toks)
	productStart := map[int]bool{}
	for _, p := range products {
		productStart[p.Start] = true
	}
	var best, fallback *Number
	for i := range nums {
		n := &nums[i]
		if n.Value <= 0 {
			continue
		}
		if n.End < len(toks) && (unitWords[Canon(toks[n.End])] || productStart[n.End]) {
			continue
		}
		if n.Start > 0 && (toks[n.Start-1] == "₹" || Canon(toks[n.Start-1]) == "rs") {
			best = n
			continue
		}
		if n.End < len(toks) && moneyAfter[Canon(toks[n.End])] {
			best = n
			continue
		}
		if n.End == len(toks) || n.Value >= 10 {
			fallback = n
		}
	}
	if best == nil {
		best = fallback
	}
	if best == nil {
		return 0, ""
	}
	return best.Int(), strings.Join(toks[best.Start:best.End], " ")
}

func guessName(toks, canon []string) string {
	for i, c := range canon {
		if particles[c] && i > 0 {
			start := i - 3
			if start < 0 {
				start = 0
			}
			var name []string
			for _, t := range toks[start:i] {
				ct := Canon(t)
				if isDigitStr(t) || numberWords[ct] != 0 || fillerWords[ct] || yesWords[ct] || hindiMarkers[ct] && !honorifics[ct] || ct == "aur" || ct == "and" || ct == "how" || ct == "much" || ct == "does" {
					name = nil
					continue
				}
				name = append(name, t)
			}
			if len(name) > 0 {
				return titleCase(strings.Join(name, " "))
			}
		}
	}
	for i, c := range canon {
		if c == "does" || c == "did" || c == "is" {
			var name []string
			for _, t := range toks[i+1:] {
				if particles[Canon(t)] || Canon(t) == "balance" {
					break
				}
				name = append(name, t)
			}
			if len(name) > 0 && len(name) <= 3 {
				return titleCase(strings.Join(name, " "))
			}
		}
	}
	return ""
}

func itemsSaid(toks, canon []string) string {
	var items []string
	for i, c := range canon {
		if c == "ne" || c == "took" {
			for j := i + 1; j < len(toks); j++ {
				cj := canon[j]
				if strongCredit[cj] || weakCredit[cj] || moneyAfter[cj] || isDigitStr(toks[j]) && j+1 < len(toks) && moneyAfter[canon[j+1]] {
					break
				}
				items = append(items, toks[j])
			}
			break
		}
	}
	s := strings.Join(items, " ")
	if len([]rune(s)) > 60 {
		return ""
	}
	return s
}

func parseOnboarding(toks, canon []string, in Intent) Intent {
	in.Type, in.Confidence = Onboard, 0.9
	for _, c := range canon {
		if l, ok := langNames[c]; ok {
			in.Lang = l
		}
	}
	stop := set("hai hain aur and bhasha language is mera meri my shop dukaan dukan store ka ki ke name naam")
	keep := set("store general kirana stores shop bhandar traders mart")
	var name []string
	for i, c := range canon {
		if c == "naam" || c == "name" || c == "called" {
			for _, t := range toks[i+1:] {
				ct := Canon(t)
				if ct == "is" {
					continue
				}
				if (stop[ct] && !keep[ct]) || langNames[ct] != "" {
					break
				}
				name = append(name, t)
			}
			break
		}
	}
	if len(name) == 0 {
		for i, t := range toks {
			ct := canon[i]
			if langNames[ct] != "" || greetingWords[ct] || (stop[ct] && !keep[ct]) || hindiMarkers[ct] {
				continue
			}
			name = append(name, t)
		}
		if len(name) > 5 {
			name = name[:5]
		}
	}
	in.ShopName = titleCase(strings.Join(name, " "))
	return in
}

func titleCase(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		r := []rune(w)
		r[0] = unicode.ToUpper(r[0])
		words[i] = string(r)
	}
	return strings.Join(words, " ")
}
