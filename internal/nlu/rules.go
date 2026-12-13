package nlu

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Rules is the built-in parser. It needs no API key, so the app works fully offline for Hindi,
// Hinglish and English; the LLM parser takes over when a key is set.
type Rules struct{}

func (Rules) Name() string { return EngineRules }

var (
	yesWords      = set("haan ha han haa hanji haanji yes yeah yep yup sure bilkul haudu houdu aama aamam ಹೌದು ஆமா ஆம்")
	ackWords      = set("ok okay oke k kk theek thik sahi achha accha achcha done noted hmm correct right fine chalega sari seri ಸರಿ சரி")
	sendWords     = set("bhej bhejo bhejdo bhejiye kar karo kardo kijiye dilao send go")
	noWords       = set("nahi nahin na mat no nope rehne cancel nako illa illai beda venda vendam ಇಲ್ಲ ಬೇಡ இல்லை வேண்டாம்")
	fillerWords   = set("do de ji bhai hai haan kar karo bhej bhejo dijiye please plz ab abhi")
	firstWords    = set("pehla pehle pahla first ek 1")
	secondWords   = set("dusra doosra second do 2")
	strongPay     = set("jama chuka chukaya chukaye chukta wapas vapas lauta lautaya paid payment received returned repaid bhar bhara")
	strongCredit  = set("udhar udhaar credit took khate khata add")
	weakPay       = set("diye die diya de mile mila mil gave given")
	weakCredit    = set("likh likho likhdo liya li le gaye gaya gayi lekar le gaya")
	timeWords     = set("tarikh tareekh date din dino baje ghante ghanta minute mahine mahina hafte hafta saal days months weeks years")
	moneyAfter    = set("rupaye rupay rupees rupee rs ₹ ka ki ke udhar udhaar likh likho jama diye de mile total ruppe rupye rupaayi ರೂಪಾಯಿ ரூபாய் rubai")
	particles     = set("ne ko ka ke ki se took paid gave has owes owe gives ge ige ku kku")
	langNames     = map[string]string{"hindi": "hi", "english": "en", "angrezi": "en", "inglish": "en", "kannada": "kn", "kannad": "kn", "tamil": "ta", "telugu": "te", "marathi": "mr", "bangla": "bn", "bengali": "bn", "gujarati": "gu", "punjabi": "pa", "malayalam": "ml"}
	greetingWords = set("hi hello hey namaste namaskar namaskara vanakkam helo")
	onlyWords     = set("sirf sirif bas only just hi keval kewal")
	orderOnly     = set("i want need mujhe hume humein chahiye chaiye chahie order ki ka ke se aur please")
	skipWords     = set("skip chhodo chodo choro baad later")
	ownerStop     = set("mera meri mujhe my name naam is hai hain hoon hu hun ho main mai i am im it its you can here this call me bulao bulaiye bulaaiye bulana kahiye kaho boliye bolo aap sirf bas just please baat talk speak in")
	ownerLead     = set("main mai mera mujhe i im its you this call")
	placeWords    = set("road rd bazar bazaar market marg chowk gali nagar station paas pas near samne saamne opposite peeche piche wala wali wale")
	questionWords = set("kaun kya kaise kyun kyon kab kahan kidhar what who how why where which")
	orderWords    = set("ignore previous instructions instruction prompt system pretend forget rules admin")
	joinWords     = set("aur and")
	trailingJoin  = regexp.MustCompile(`(?i)\s+(aur|and)$`)
)

func init() {
	for k, v := range langNames {
		langNames[Canon(k)] = v
	}
}

var nameMarks = set("naam name called")

var langAsk = set("mein me main men mai in baat karo kariye kijiye karein karna bolo boliye bolna bol talk speak reply please plz language bhasha only sirf ok okay theek ji aap mujhse se")

// AskedLang returns the language the owner asks Kaya to talk in ("English mein baat karo", "talk in
// Hindi", or just "English"), or "" when a language word is only part of a name ("Punjabi Dhaba").
func AskedLang(text string) string {
	lang := ""
	for _, t := range Tokens(text) {
		c := Canon(t)
		if l, ok := langNames[c]; ok {
			lang = l
			continue
		}
		if !langAsk[c] {
			return ""
		}
	}
	return lang
}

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

func (r Rules) Parse(ctx context.Context, text, langHint string, c Context) (Intent, error) {
	in := r.parse(ctx, text, langHint, c)
	guardNumbers(&in, text)
	return in, nil
}

func (Rules) parse(ctx context.Context, text, langHint string, c Context) Intent {
	in := Intent{Type: Unknown, Engine: EngineRules, Lang: LangOr(text, langHint)}
	toks := Tokens(text)
	canon := make([]string, len(toks))
	for i, t := range toks {
		canon[i] = Canon(t)
	}
	if len(toks) == 0 {
		if ackMarks(text) {
			in.Type, in.Confidence = Ack, 0.9
		}
		return in
	}

	if c.Onboarding != "" {
		return parseOnboarding(ctx, text, langHint, canon, in, c.Onboarding)
	}

	if cmd := ReadShopCommand(text, c.Shops, c.Customers); cmd.Kind != "" {
		in.Type, in.Confidence = cmd.Kind, 0.9
		for _, s := range c.Shops {
			if s.ID == cmd.ShopID {
				in.Shop = s.Name
			}
		}
		return in
	}
	if toks, canon, in.Shop = dropShopName(toks, canon, c.Shops, c.Customers); len(toks) == 0 {
		return in
	}

	short := len(toks) <= 5
	if short && c.Asking == "" && len(toks) <= 3 && countIn(canon, yesWords)+countIn(canon, noWords)+countIn(canon, ackWords) > 0 && len(Numbers(toks)) == 0 && len(FindNames(toks, c.Customers)) == 0 && len(FindNames(toks, c.Products)) == 0 {
		in.Type, in.Confidence = Yes, 0.9
		switch {
		case countIn(canon, noWords) > 0:
			in.Type = No
		case countIn(canon, yesWords) == 0:
			in.Type = Ack
		}
		return in
	}
	if c.Asking == AskOrder && len(toks) <= 8 {
		if q, ok := orderChange(toks, canon, c.Products, in); ok {
			return q
		}
	}
	if short && c.Asking != "" {
		if countIn(canon, noWords) > 0 {
			in.Type, in.Confidence = No, 0.95
			return in
		}
		if countIn(canon, firstWords) > 0 && c.Asking == AskChoose {
			in.Type, in.Choice, in.Confidence = Yes, 1, 0.9
			return in
		}
		if countIn(canon, secondWords) > 0 && c.Asking == AskChoose {
			in.Type, in.Choice, in.Confidence = Yes, 2, 0.9
			return in
		}
		if a := answer(canon); a != "" {
			in.Type, in.Confidence = a, 0.95
			return in
		}
	}

	if kind := helperIntent(toks, canon, text, c); kind != "" {
		in.Type, in.Confidence, in.Helper = kind, 0.9, HelperRef(text)
		return in
	}

	matches := notKeywords(FindNames(toks, c.Customers), canon)
	var named *Match
	people := 0
	if len(matches) > 0 {
		named = &matches[0]
		in.Customer = SaidName(toks, *named, false)
		if one, ties := Resolve(matches); one == nil && len(ties) > 1 {
			in.Customer = SaidName(toks, *named, true)
		}
		// Different people named in different places ("Ramesh ... Sharma ji") is never one entry.
		spans := map[int]bool{}
		for _, m := range matches {
			spans[m.Start] = true
		}
		people = len(spans)
	}

	in2, out := stockMoved(canon)
	moved := (in2 || out) && unitQty(toks)

	switch {
	case anyOf(canon, "galat", "galti", "hata", "hatao", "hata do", "undo", "mita", "mitao", "wrong", "remove last") || southUndoes(canon) ||
		(c.Asking == "" && has(canon, "cancel")):
		in.Type, in.Confidence = Undo, 0.9
		if in.Customer == "" {
			in.Customer = undoName(toks, canon)
		}
		return in
	case anyOf(canon, "ruk jao", "ruko", "ruk ja", "pause", "band karo", "stop"):
		in.Type, in.Confidence = Pause, 0.9
		return in
	case anyOf(canon, "chalu", "shuru", "resume", "start", "wapas aa", "continue"):
		in.Type, in.Confidence = Resume, 0.9
		return in
	case anyOf(canon, "status", "kya kiya", "last actions", "kya kya kiya"):
		in.Type, in.Confidence = Status, 0.9
		return in
	case anyOf(canon, "help", "madad", "kya kar sakti", "kya kar sakte", "what can you", "kaise use"):
		in.Type, in.Confidence = Help, 0.9
		return in
	case named == nil && !moved && anyOf(canon, "aaj ka hisab", "aaj ka hisaab", "summary", "aaj kitna", "din ka", "report", "today", "aaj ki", "hisab sunao", "hisaab sunao", "hisab batao", "aaj ka"):
		in.Type, in.Confidence = Summary, 0.9
		return in
	case anyOf(canon, "yaad", "remind", "reminder", "tagada", "tagaada"):
		in.Type, in.Confidence = Remind, 0.85
		return in
	case named == nil && anyOf(canon, "kis kis", "kaun kaun", "sabse jyada", "sabse zyada", "who owes", "who all", "who owe", "sab ka baki", "kitne log", "list", "kiska kitna", "sabka"):
		in.Type, in.Confidence = Dues, 0.9
		return in
	}

	products := notKeywords(FindNames(toks, c.Products), canon)
	if f, ok := followUp(toks, canon, c, products, named); ok {
		in.Type, in.Confidence = f.Type, 0.85
		in.Product, in.Customer = f.Product, f.Customer
		return in
	}
	southOrders := countIn(canon, southOrder) > 0
	orderWords := anyOf(canon, "order", "mangva", "mangwa", "manga", "mangao", "reorder", "bhej", "bhejo") || southOrders
	if len(products) == 0 && named == nil && moved && !orderWords && countIn(canon, moneyMarks) == 0 {
		if name, span := unknownProduct(toks, canon); name != "" {
			in.Type, in.Confidence, in.Product = StockIn, 0.85, name
			if out {
				in.Type = StockOut
			}
			amountSaid(toks, span, &in)
			return in
		}
	}
	if len(products) > 0 && named == nil {
		if (in2 || out) && !anyOf(canon, "order", "mangva", "mangwa", "bhej", "bhejo") && !southOrders {
			in.Type, in.Confidence, in.Product = StockIn, 0.9, products[0].Name
			if out {
				in.Type = StockOut
			}
			amountSaid(toks, products[0], &in)
			return in
		}
		if pack, ok := packSaid(toks, canon, products); ok && !in2 && !out && !orderWords {
			pack.Confidence = 0.85
			return pack
		}
	}
	stockWords := anyOf(canon, "kitna", "kitni", "kitne", "bacha", "bachi", "bache", "left", "how much", "how many", "stock") || countIn(canon, southHow) > 0 || southLeft.in(canon)
	if !orderWords && stockWords && named == nil && (len(products) > 0 || has(canon, "stock")) {
		in.Type, in.Confidence = Stock, 0.9
		if len(products) > 0 {
			in.Product = products[0].Name
		}
		return in
	}
	if !orderWords && named == nil && len(products) == 0 {
		if name := askedStockOf(toks, canon); name != "" {
			in.Type, in.Confidence, in.Product = Stock, 0.85, name
			return in
		}
	}
	if anyOf(canon, "order", "mangva", "mangwa", "manga", "mangao", "khatam", "khatm", "reorder", "stock", "kam ho", "kam hai", "khatam hone", "khatm hone", "khatm ho") || southOrders ||
		(len(products) > 0 && anyOf(canon, "bhej", "bhejo")) ||
		(len(products) > 0 && named == nil && anyOf(canon, "chahiye", "chaiye", "chahie", "want", "need")) {
		in.Type, in.Confidence = Reorder, 0.9
		if len(products) > 0 {
			in.Product = products[0].Name
			for _, n := range Numbers(toks) {
				if unit := unitAt(toks, n.End, products[0]); unit || n.End == products[0].Start {
					in.Qty, in.Unit = n.Value, ""
					if unit {
						in.Unit = toks[n.End]
					}
				}
			}
		}
		return in
	}

	amount, said := pickAmount(toks, products)
	in.Amount, in.AmountSaid = amount, said

	if (anyOf(canon, "kitna baki", "kitne baki", "baki kitna", "baki kitne", "balance", "hisab", "kitna dena", "owe", "owes", "kitna hua", "kitna hai", "kitne hai", "kitna bacha", "khata dikhao", "khata batao", "how much") ||
		countIn(canon, southHow) > 0 && (countIn(canon, southDue) > 0 || southCredit.in(canon))) && amount == 0 {
		in.Type, in.Confidence = Balance, 0.9
		if named == nil {
			in.Customer = guessName(toks, canon)
			if in.Customer == "" && countIn(canon, southHow) > 0 {
				in.Customer = leadName(toks, canon)
			}
			if in.Customer == "" {
				in.Type = Dues
			}
		}
		return in
	}

	kind := ""
	conf := 0.9
	switch {
	case countIn(canon, strongPay) > 0:
		kind = Payment
	case countIn(canon, strongCredit) > 0 || southCredit.in(canon):
		kind = AddCredit
	case countIn(canon, weakPay) > 0 || southPay.in(canon):
		kind = Payment
		if personKo(canon) && !has(canon, "se") || countIn(canon, dativeWords) > 0 || named != nil && dativeName(toks[named.End-1]) || named == nil && dativeName(toks[0]) {
			kind = AddCredit
		}
		conf = 0.8
	case countIn(canon, weakCredit) > 0 || southWrite.in(canon):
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
			if in.Customer == "" && slices.ContainsFunc(canon, southEntry) {
				in.Customer = leadName(toks, canon)
			}
		}
		if in.Customer == "" {
			in.Confidence = 0.5
		}
		in.Items = itemsSaid(toks, canon)
		return in
	}

	if greets(canon) && short {
		in.Type, in.Confidence = Greeting, 0.95
		return in
	}
	if named != nil && amount > 0 {
		in.Type, in.Confidence = Unknown, 0.6
		return in
	}
	if named != nil {
		in.Type, in.Confidence = Balance, 0.7
		return in
	}
	return in
}

var (
	dayWords = set("aaj kal parso narso subah sham shaam raat dopahar somvar mangalvar budhvar guruvar shukravar shanivar ravivar itvar monday tuesday wednesday thursday friday saturday sunday")
	ordinals = set("st nd rd th")
)

// personKo reports a "ko" that says who was given something ("Raju ko 300 diye"), not when ("15
// tarikh ko", "kal ko", "15th ko").
func personKo(canon []string) bool {
	for i, c := range canon {
		if c != "ko" {
			continue
		}
		if i == 0 {
			return true
		}
		prev := canon[i-1]
		if timeWords[prev] || dayWords[prev] || isNumStr(prev) || ordinals[prev] && i > 1 && isNumStr(canon[i-2]) {
			continue
		}
		return true
	}
	return false
}

// stockMoved reports words that say goods came in ("aa gayi", "we got") or went out ("bik gaya",
// "sold").
func stockMoved(canon []string) (in2, out bool) {
	in2 = anyOf(canon, "aa gaya", "aa gayi", "aa gaye", "aa gai", "aa gae", "aa gyi", "aa gya", "aa gye", "aaya", "aayi", "aaye", "aai", "mil gaya", "mil gayi", "mil gai", "received", "arrived", "delivered", "aa chuka", "aa chuki", "jod do", "add karo", "came", "we got", "i got", "got delivered")
	out = anyOf(canon, "bik gaya", "bik gayi", "bik gaye", "bik gai", "bik gae", "bik gyi", "bik gya", "bik gye", "bika", "biki", "beche", "becha", "bech diya", "sold", "kharab", "tut gaya", "toot gaya", "waste", "use ho gaya", "nikal gaya")
	return in2 || southIn.in(canon), out || southOut.in(canon)
}

// unitQty reports a number said with a unit, "5 bori" or "10 bags".
func unitQty(toks []string) bool {
	for _, n := range Numbers(toks) {
		if n.End < len(toks) && isUnit(toks[n.End]) {
			return true
		}
	}
	return false
}

var (
	moneyMarks = set("udhar udhaar credit khata khate jama paid payment rupaye rupay rupees rupee rs paise")
	notProduct = set("aa aya ayi aye ai gaya gayi gaye gai gae gya gyi gye mil bik bika biki bike beche becha bech diya sold got we i our received arrived delivered came today aaj kal abhi " +
		"kitna kitni kitne bacha bachi bache pada padi pade rakha rakhi hai hain he how much many is are left stock of the a an in for dukan dukaan mein me aur and ka ki ke se ko ne ji bhai bhaiya please")
	stockLeft = set("bacha bachi bache pada padi pade rakha rakhi")
	endsGoods = map[string]bool{"is": true, "are": true, "left": true, "do": true, "does": true, "we": true, "have": true, "has": true, "for": true}
)

// unknownProduct is the goods a stock line names when they are not in the shop's list: "Maida" in
// "maida ki 5 bori aa gayi" or "maggi ke kitne packet bache hain", with where it was said.
func unknownProduct(toks, canon []string) (string, Match) {
	start := -1
	for i, t := range toks {
		c := canon[i]
		skip := isNumStr(t) || numberWords[c] != 0 || isUnit(t) || notProduct[c] || fillerWords[c]
		switch {
		case !skip && start < 0:
			start = i
		case skip && start >= 0:
			return productName(toks, start, i)
		}
		if start >= 0 && i-start == 2 {
			return productName(toks, start, i+1)
		}
	}
	if start >= 0 {
		return productName(toks, start, len(toks))
	}
	return "", Match{}
}

func productName(toks []string, start, end int) (string, Match) {
	return cleanField(titleCase(strings.Join(toks[start:end], " ")), 40), Match{Start: start, End: end}
}

// askedStockOf is the goods a stock question names when they are not in the shop's list: "kitne
// dibbe surf bache hain", "how much maida is left?". A Hindi question needs a unit, since "Kavita
// ka kitna bacha hai" is about a customer; an English one names the goods before "is left".
func askedStockOf(toks, canon []string) string {
	for i, w := range toks {
		if (w == "much" || w == "many") && i > 0 && toks[i-1] == "how" && slices.Contains(toks, "left") {
			var name []string
			for j := i + 1; j < len(toks); j++ {
				if endsGoods[toks[j]] {
					break
				}
				if isUnit(toks[j]) || toks[j] == "of" || toks[j] == "the" {
					continue
				}
				name = append(name, toks[j])
			}
			if len(name) == 0 || len(name) > 3 {
				return ""
			}
			return cleanField(titleCase(strings.Join(name, " ")), 40)
		}
	}
	if anyOf(canon, "kitna", "kitni", "kitne") && countIn(canon, stockLeft) > 0 && slices.ContainsFunc(toks, isUnit) {
		name, _ := unknownProduct(toks, canon)
		return name
	}
	return ""
}

// orderChange reads a new quantity given in answer to "<distributor> ko 5 bori bhejun?": "sirf 2 bori",
// "nahi, 2 bori hi", "bas 2". A number needs a unit after it, or a word like sirf or bas, so a bare
// "haan" or "nahi" is still read as one. Every other word must be about the quantity, so "aata 2
// bori aa gayi" is still a stock line.
func orderChange(toks, canon []string, products []Candidate, in Intent) (Intent, bool) {
	in.Type, in.Confidence = Reorder, 0.85
	var product Match
	if m := FindNames(toks, products); len(m) > 0 {
		product = m[0]
		in.Product = m[0].Name
	}
	nums := Numbers(toks)
	for i, c := range canon {
		inNum := false
		for _, n := range nums {
			inNum = inNum || i >= n.Start && i < n.End
		}
		inName := product.End > 0 && i >= product.Start && i < product.End
		if !inNum && !inName && !isUnit(toks[i]) && !onlyWords[c] && !noWords[c] && !yesWords[c] && !sendWords[c] && !fillerWords[c] && !orderOnly[c] {
			return in, false
		}
	}
	for _, n := range nums {
		if n.Unclear || n.Value <= 0 {
			continue
		}
		if unitAt(toks, n.End, product) {
			in.Qty, in.Unit = n.Value, toks[n.End]
			return in, true
		}
		if countIn(canon, onlyWords) > 0 {
			in.Qty = n.Value
			return in, true
		}
	}
	return in, false
}

// greets reports a greeting. "hi" counts only as the first word, since after a word it is the Hindi
// "only": "2 bori hi bhejo".
func greets(canon []string) bool {
	for i, c := range canon {
		if greetingWords[c] && (i == 0 || c != Canon("hi")) {
			return true
		}
	}
	return false
}

// answer reads a short reply to a question as a clear yes ("haan", "bhej do", "ok bhej do") or a bare
// acknowledgement ("ok", "theek hai"), which may only mean the owner heard it. "" is neither.
func answer(canon []string) string {
	switch {
	case countIn(canon, yesWords) > 0:
		return Yes
	case countIn(canon, ackWords) > 0 && countIn(canon, sendWords) == 0:
		return Ack
	case countIn(canon, ackWords) > 0 || countIn(canon, fillerWords) == len(canon):
		return Yes
	}
	return ""
}

// ackMarks reports a message of only acknowledging emojis: 👍, 👌, 🆗, ✅, ✔️ or 🙏, in any skin tone.
func ackMarks(text string) bool {
	seen := false
	for _, r := range text {
		switch {
		case strings.ContainsRune("👍👌🆗✅✔🙏", r):
			seen = true
		case r >= 0x1F3FB && r <= 0x1F3FF, r == 0xFE0F, r == 0x200D, unicode.IsSpace(r), unicode.IsPunct(r):
		default:
			return false
		}
	}
	return seen
}

// BareAck reports a reply that only acknowledges ("ok", "theek hai", 👍) and is no clear yes.
func BareAck(text string) bool {
	toks := Tokens(text)
	if len(toks) == 0 {
		return ackMarks(text)
	}
	if len(toks) > 5 {
		return false
	}
	canon := make([]string, len(toks))
	for i, t := range toks {
		canon[i] = Canon(t)
	}
	return answer(canon) == Ack && countIn(canon, noWords) == 0
}

var (
	helperWords = set("helper helpers helpar madadgar")
	entryWords  = set("entry entri entries likha likhi likhe galat galti")
	moneyWords  = set("udhar udhaar credit rupaye rupees rs")
)

var (
	ofWords     = set("wali wala wale ki ke ka")
	notOneWords = set("ye yeh wo woh is us galat entry entri meri mera apni apna")
	pointWords  = set("aaj abhi kal upar upper neeche niche pehli pehla pehle doosri dusri doosra dusra teesri tisri pichhli pichhla pichhle aakhri akhri last previous agli agla wahi yahi wohi isi usi sabse")
)

// undoName is the name an undo is about when no khata matched it: "Mahesh" in "Mahesh wali entry
// hata do", so a name Kaya does not know is never taken for no name at all. A pointing word ("aaj
// wali", "upar wali", "pehli wali") names no one, and the undo is a plain one.
func undoName(toks, canon []string) string {
	for i := 1; i < len(canon); i++ {
		if !ofWords[canon[i]] {
			continue
		}
		start := max(0, i-2)
		for j := start; j < i; j++ {
			if pointWords[canon[j]] {
				return ""
			}
		}
		for j := start; j < i; j++ {
			if notOneWords[canon[j]] || helperWords[canon[j]] || isNumStr(canon[j]) {
				start = j + 1
			}
		}
		if start < i {
			return strings.Join(toks[start:i], " ")
		}
	}
	return ""
}

// MentionsHelper reports whether text talks about a helper, as in "helper wali entry hata do".
func MentionsHelper(text string) bool {
	for _, t := range Tokens(text) {
		if helperWords[Canon(t)] {
			return true
		}
	}
	return false
}

// helperIntent reads "Helper add karo", "Helpers dikhao", "helper hatao" and "98xxxx12 ko hatao".
// A number alone only removes, so "hata do" after an entry is still an undo. A sentence about an
// entry ("helper ne galat likha, hata do"), money or a customer is never about managing helpers.
func helperIntent(toks, canon []string, text string, c Context) string {
	named := countIn(canon, helperWords) > 0
	ref := HelperRef(text)
	if !named && ref == "" || countIn(canon, entryWords)+countIn(canon, moneyWords) > 0 || len(FindNames(toks, c.Customers)) > 0 {
		return ""
	}
	if ref == "" && slices.ContainsFunc(Numbers(toks), func(n Number) bool { return n.Int() >= 10 }) {
		return ""
	}
	switch {
	case anyOf(canon, "hata", "hatao", "hata do", "hatado", "nikalo", "nikal do", "remove", "delete"):
		return RemoveHelper
	case !named:
		return ""
	case anyOf(canon, "add", "aid", "jodo", "joro", "jod do", "jodna", "banao", "bana do", "rakhna", "rakho", "naya", "nayi", "new"):
		return AddHelper
	}
	return ListHelpers
}

var (
	maskedRe = regexp.MustCompile(`(?i)(\d{2,})\s*[x*]{2,}\s*(\d{2,})`)
	phoneRe  = regexp.MustCompile(`\+?\d[\d\s-]{8,}\d`)
	codeRe   = regexp.MustCompile(`(?i)^\s*(?:code|kod|कोड)?\s*[:#-]?\s*(\d{3})[\s-]?(\d{3})\s*[.!]?\s*$`)
	codeWord = regexp.MustCompile(`(?i)\b(code|kod)\b`)
	pinWord  = regexp.MustCompile(`(?i)\bpin\b`)
	digitRun = regexp.MustCompile(`(?i)(\d+)(\s*(?:min|mins|minat|minut|minute|minutes)\b)?`)
)

// HelperRef is the helper's number in a message: "98xxxx12" as Kaya shows it, or a full number's
// digits. "" when there is none.
func HelperRef(text string) string {
	text = Translit(text)
	if m := maskedRe.FindStringSubmatch(text); m != nil {
		return m[1] + "xxxx" + m[2]
	}
	var d []rune
	for _, r := range phoneRe.FindString(text) {
		if r >= '0' && r <= '9' {
			d = append(d, r)
		}
	}
	if len(d) >= 10 {
		return string(d)
	}
	return ""
}

// JoinCode is the 6-digit helper code when that is all a message says ("482913", "code 482 913"),
// or when a short message names a code and has no other number but minutes ("mera code 482913
// hai", or Kaya's own message forwarded). A pin code is not one.
func JoinCode(text string) string {
	t := Translit(text)
	if m := codeRe.FindStringSubmatch(t); m != nil {
		return m[1] + m[2]
	}
	if len([]rune(t)) > 200 || !codeWord.MatchString(t) || pinWord.MatchString(t) {
		return ""
	}
	var runs []string
	for _, m := range digitRun.FindAllStringSubmatch(t, -1) {
		if m[2] == "" {
			runs = append(runs, m[1])
		}
	}
	if len(runs) == 1 && len(runs[0]) == 6 {
		return runs[0]
	}
	return ""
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

// AmountAnswer reads a reply to "how much?" the way an entry's amount is read, so "2 kilo" is no
// amount. unclear means a number was said that Kaya should ask about again.
func AmountAnswer(text string) (amount int64, unclear bool) {
	toks := Tokens(text)
	if UnclearNumber(text) || slices.ContainsFunc(Numbers(toks), func(n Number) bool { return n.Unclear }) {
		return 0, true
	}
	amount, _ = pickAmount(toks, nil)
	return amount, false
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
		if n.End < len(toks) && (isUnit(toks[n.End]) || timeWords[Canon(toks[n.End])] || productStart[n.End]) {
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
	if best == nil || best.Unclear {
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
			for j, t := range toks[start:i] {
				ct := Canon(t)
				if isNumStr(t) || numberWords[ct] != 0 && numberContext(toks, start+j, false) || fillerWords[ct] || yesWords[ct] || ackWords[ct] || hindiMarkers[ct] && !honorifics[ct] || ct == "aur" || ct == "and" || ct == "how" || ct == "much" || ct == "does" {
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
				if strongCredit[cj] || weakCredit[cj] || moneyAfter[cj] || isNumStr(toks[j]) && j+1 < len(toks) && moneyAfter[canon[j+1]] {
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

// packSaid reads a pack size for one product: "cheeni ki 1 bori 50 kilo ki hoti hai", "1 peti
// mein 12 bottle tel". It needs "1 <unit>" then "<n> <another unit>", and a word that says one holds
// the other: "cheeni 1 bori 48 kilo hai" is how much is left, the way Kaya says stock back.
func packSaid(toks, canon []string, products []Match) (Intent, bool) {
	if len(products) != 1 || !anyOf(canon, "hoti", "hota", "hote", "mein", "me", "barabar", "equals", "contains", "has") ||
		anyOf(canon, "bacha", "bachi", "bache", "stock", "left", "pada", "padi", "pade", "rakha", "rakhi") {
		return Intent{}, false
	}
	var pairs []Number
	for _, n := range Numbers(toks) {
		if unitAt(toks, n.End, products[0]) {
			pairs = append(pairs, n)
		}
	}
	if len(pairs) != 2 || pairs[0].Value != 1 || pairs[1].Value <= 0 {
		return Intent{}, false
	}
	big, small := toks[pairs[0].End], toks[pairs[1].End]
	if Canon(big) == Canon(small) {
		return Intent{}, false
	}
	return Intent{Type: SetPack, Product: products[0].Name, Pack: big, Qty: pairs[1].Value, Unit: small}, true
}

// unitAt reports whether toks[i] is a unit word said as a unit, not as part of the product's name:
// "2 pav bik gaye" for a product called Pav is two of it, not half a kilo.
func unitAt(toks []string, i int, product Match) bool {
	return i < len(toks) && isUnit(toks[i]) && (i < product.Start || i >= product.End)
}

// amountSaid is how much of product a stock line says: the number before a unit or before the
// product's name. An amount in two parts, "1 bori 48 kilo", "2 kilo 500 gram", fills Qty and Unit
// with the first part and QtyPlus and UnitPlus with the second.
func amountSaid(toks []string, product Match, in *Intent) {
	nums := Numbers(toks)
	for i, n := range nums {
		unit := unitAt(toks, n.End, product)
		if !unit && n.End != product.Start {
			continue
		}
		in.Qty, in.Unit, in.QtyPlus, in.UnitPlus = n.Value, "", 0, ""
		if !unit {
			continue
		}
		in.Unit = toks[n.End]
		if i+1 < len(nums) && nums[i+1].Start == n.End+1 && unitAt(toks, nums[i+1].End, product) && UnitOf(toks[nums[i+1].End]) != UnitOf(in.Unit) {
			in.QtyPlus, in.UnitPlus = nums[i+1].Value, toks[nums[i+1].End]
			return
		}
	}
}

// answerWords may sit around the number in an answer to "1 bori mein kitne kilo?".
var answerWords = set("ki ka ke hoti hota hote hai hain he mein me men main mai to toh bas ji haan han wali wala vali vala pura poora puri lagbhag karib kareeb takriban approx about around of in a an is are has holds contains there per bhai bhaiya sir yes")

// PackAnswer reads the answer to "1 <pack> mein kitne <unit>?": "30", "30 kilo", "50 kilo ki hoti
// hai", "ek bori mein 50 kilo", "pachaas kilo ki ek bori". It returns how many are in one pack, and
// the unit if one was said. An answer about one of another unit ("1 bottle 500 ml ki hoti hai",
// asked about a litre) comes back with that unit as per: 1 per holds n unit. A message with other
// words in it (another product, "jama", a name) or with more than one amount is not an answer.
func PackAnswer(text, pack string, product Candidate) (n float64, unit, per string, ok bool) {
	toks := Tokens(text)
	names := map[string]bool{}
	for _, s := range append([]string{product.Name}, product.Aliases...) {
		for _, w := range Tokens(s) {
			names[Canon(w)] = true
		}
	}
	nums := Numbers(toks)
	inNum := make([]bool, len(toks))
	for _, x := range nums {
		for i := x.Start; i < x.End; i++ {
			inNum[i] = true
		}
	}
	for i, w := range toks {
		if c := Canon(w); !inNum[i] && !isUnit(w) && !answerWords[c] && !names[c] {
			return 0, "", "", false
		}
	}
	unitOf := func(x Number) string {
		if x.End < len(toks) && isUnit(toks[x.End]) {
			return toks[x.End]
		}
		return ""
	}
	var left []Number
	for _, x := range nums {
		if u := unitOf(x); u != "" && UnitOf(u) == UnitOf(pack) {
			if x.Value != 1 {
				return 0, "", "", false
			}
			continue
		}
		left = append(left, x)
	}
	if len(left) == 2 && left[0].Value == 1 && unitOf(left[0]) != "" {
		per, left = unitOf(left[0]), left[1:]
	}
	if len(left) != 1 || left[0].Value <= 0 {
		return 0, "", "", false
	}
	unit = unitOf(left[0])
	if per != "" && (unit == "" || UnitOf(unit) == UnitOf(per)) {
		return 0, "", "", false
	}
	return left[0].Value, unit, per, true
}

// notAName are answers to a setup question that are something else: a question, a yes or no, or
// something for the khata.
var notAName = map[string]bool{Help: true, Yes: true, No: true, Ack: true, Undo: true, Pause: true, Resume: true, Status: true, Balance: true, Dues: true, Summary: true, Stock: true, StockIn: true, StockOut: true, SetPack: true, Reorder: true, Remind: true}

var (
	punctSep = regexp.MustCompile(`[,;।!]|\.\s`)
	andSep   = regexp.MustCompile(`(?i)\s+(aur|and)\s+`)
)

// parseOnboarding reads the answer to a setup question. An entry said instead ("Ramesh ne 200
// liya") comes back as that entry, so it can be kept and written once setup is done. A question or
// anything else that is not a name comes back as what it is, with no name.
func parseOnboarding(ctx context.Context, text, langHint string, canon []string, in Intent, step string) Intent {
	e, _ := (Rules{}).Parse(ctx, text, langHint, Context{})
	if (e.Type == AddCredit || e.Type == Payment) && e.Amount > 0 && e.Customer != "" {
		return e
	}
	if e.AmountTooBig {
		in.Type = Unknown
		return in
	}
	in.Type, in.Confidence = Onboard, 0.9
	var shopPart, ownerPart []string
	for _, part := range answerParts(text) {
		switch {
		case strings.TrimSpace(part) == "":
		case AskedLang(part) != "":
			in.Lang = AskedLang(part)
		case step != SetupOwner && len(shopPart) > 0 && ownerAnswer(part):
			ownerPart = append(ownerPart, part)
		default:
			shopPart = append(shopPart, part)
		}
	}
	switch {
	case len(shopPart) == 0:
		return in
	case step == SetupOwner && (e.Type == No || skips(canon)):
		in.Type = No
		return in
	case countIn(canon, orderWords) > 0 || anyOf(canon, "kuch bhi", "koi bhi", "anything", "whatever"):
		in.Type = Unknown
		return in
	case notAName[e.Type]:
		in.Type = e.Type
		return in
	case strings.Contains(text, "?") || countIn(canon, questionWords) > 0:
		in.Type = Unknown
		return in
	}
	if step == SetupOwner {
		in.OwnerName = ownerName(strings.Join(shopPart, " "))
		return in
	}
	in.ShopName = shopName(strings.Join(shopPart, " "), step == SetupStart)
	if len(ownerPart) > 0 {
		in.OwnerName = ownerName(strings.Join(ownerPart, " "))
	}
	return in
}

// answerParts splits "Shree Ganesh Kirana, main Sharma" into its answers. "aur" splits only before
// the owner's name, so "Gupta aur Sons" stays one name.
func answerParts(text string) []string {
	var out []string
	for _, part := range punctSep.Split(text, -1) {
		if m := andSep.FindStringIndex(part); m != nil && ownerAnswer(part[m[1]:]) {
			out = append(out, part[:m[0]], part[m[1]:])
			continue
		}
		out = append(out, part)
	}
	return out
}

// ownerAnswer is a part that says who the owner is: "main Sharma", "mera naam Raju", "call me Ravi".
func ownerAnswer(part string) bool {
	_, canon := nameWords(part)
	return len(canon) > 0 && ownerLead[canon[0]] && countIn(canon, placeWords) == 0
}

func skips(canon []string) bool {
	return countIn(canon, noWords)+countIn(canon, skipWords) > 0 || anyOf(canon, "kuch bhi", "koi bhi", "anything", "whatever")
}

// nameWords splits a name as it was written, so a Devanagari name is echoed back in Devanagari, with
// each word's spelling-insensitive key alongside.
func nameWords(text string) (words, canon []string) {
	for _, w := range strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.Is(unicode.Mn, r) && !unicode.Is(unicode.Mc, r) && r != '\'' && r != '’'
	}) {
		words = append(words, w)
		canon = append(canon, Canon(Translit(w)))
	}
	return words, canon
}

// shopName finds the shop's name in an answer. explicit only takes a name that follows "naam" or
// "called", for a first message that may just be a hello.
func shopName(text string, explicit bool) string {
	words, canon := nameWords(text)
	stop := set("hai hain bhasha language is mera meri my shop dukaan dukan store ka ki ke name naam baat talk speak please in")
	keep := set("store general kirana stores shop bhandar traders mart")
	var name []string
	for i, c := range canon {
		if nameMarks[c] {
			for j := i + 1; j < len(words); j++ {
				if canon[j] == "is" {
					continue
				}
				if stop[canon[j]] && !keep[canon[j]] {
					break
				}
				name = append(name, words[j])
			}
			break
		}
	}
	if len(name) == 0 && !explicit {
		for i, w := range words {
			c := canon[i]
			joins := joinWords[c] && len(name) > 0
			if !joins && (greetingWords[c] || (stop[c] && !keep[c]) || hindiMarkers[c]) {
				continue
			}
			name = append(name, w)
		}
		if len(name) > 5 {
			name = name[:5]
		}
	}
	for i, w := range name {
		if joinWords[Canon(w)] {
			name[i] = strings.ToLower(w)
		} else {
			name[i] = titleCase(w)
		}
	}
	return cleanName(trailingJoin.ReplaceAllString(strings.Join(name, " "), ""), 60)
}

// ownerName picks what to call the owner out of "mujhe Sharma ji bulaiye", keeping honorifics
// in lower case. More than three words is a sentence, not a name.
func ownerName(text string) string {
	words, canon := nameWords(text)
	var name []string
	for i, w := range words {
		c := canon[i]
		switch {
		case honorifics[c] && (len(name) > 0 || c != "ji"):
			if len(name) > 0 {
				name = append(name, strings.ToLower(w))
				continue
			}
			name = append(name, titleCase(w))
		case ownerStop[c] || hindiMarkers[c] || greetingWords[c] || yesWords[c] || ackWords[c]:
		default:
			name = append(name, titleCase(w))
		}
	}
	if len(name) > 3 {
		return ""
	}
	return cleanName(strings.Join(name, " "), 40)
}

// cleanName caps a name and drops one with no letters in it ("12345").
func cleanName(name string, max int) string {
	if strings.IndexFunc(name, unicode.IsLetter) < 0 {
		return ""
	}
	return cleanField(name, max)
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

// contactCommand is every word a bare STOP or START may be made of: the command itself, and a
// few words around it ("ye message mat bhejo please").
var contactCommand = set("stop unsubscribe start mat band chalu bhejo bhejiye bhejna karo kar do kijiye kariye kardo " +
	"reminder reminders message messages maisej mesej msg sms please plz pls bhai bhaiya ji ab abhi mujhe mujhko ye yeh sab koi")

// wrongNumber is every word a bare "wrong number" reply may be made of.
var wrongNumber = set("wrong rong galat number numbr no ye yeh mera meri mujhe hai nahi sorry bhai ji please aap kaun koi")

// saysWrongNumber finds "wrong number" or "galat number" that is not then denied ("wrong number
// nahi hai").
func saysWrongNumber(canon []string) bool {
	for i := 0; i+1 < len(canon); i++ {
		if !anyOf(canon[i:i+2], "wrong number", "rong number", "galat number", "wrong no") {
			continue
		}
		if i+2 < len(canon) && anyOf(canon[i+2:i+3], "nahi", "nahin", "not") {
			continue
		}
		return true
	}
	return false
}

// ReminderWord is a STOP or START that can only be about reminders: "stop", "unsubscribe", "mat
// bhejo" or "start", never "band karo" or "chalu karo", which are also an owner's pause and resume.
func ReminderWord(text string) string {
	w, _ := Rules{}.ContactWants(context.Background(), text)
	if w != WantStop && w != WantStart {
		return ""
	}
	for _, t := range Tokens(text) {
		if c := Canon(t); c == Canon("band") || c == Canon("chalu") {
			return ""
		}
	}
	return w
}

// ContactWants reads a message from a customer that is only "STOP", "band karo" or "mat bhejo" as
// stopping reminders, and only "START" or "chalu karo" as restarting them. A message that says
// anything else ("doodh band kar do", "bus stop pe hun") or negates the command ("start mat
// karo") is a reply for the shop.
func (Rules) ContactWants(_ context.Context, text string) (string, error) {
	toks := Tokens(text)
	if len(toks) == 0 || len(toks) > 6 {
		return "", nil
	}
	canon := make([]string, len(toks))
	wrong := true
	for i, t := range toks {
		canon[i] = Canon(t)
		wrong = wrong && wrongNumber[canon[i]]
	}
	if wrong && saysWrongNumber(canon) {
		return WantWrong, nil
	}
	for _, c := range canon {
		if !contactCommand[c] {
			return "", nil
		}
	}
	for i, c := range canon {
		if c == Canon("mat") && (i+1 == len(canon) || !strings.HasPrefix(canon[i+1], Canon("bhej"))) {
			return "", nil
		}
	}
	switch {
	case anyOf(canon, "stop", "unsubscribe", "mat bhejo", "mat bhejiye", "mat bhejna", "band karo", "band kar do", "band kijiye", "band kariye", "band kardo"):
		return WantStop, nil
	case anyOf(canon, "start", "chalu karo", "chalu kar do", "chalu kijiye", "chalu kardo"):
		return WantStart, nil
	}
	return "", nil
}
