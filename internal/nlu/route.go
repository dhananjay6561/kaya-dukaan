package nlu

import (
	"slices"
	"strings"
)

// SureAt is the confidence a built-in reading needs before the model is skipped. A credit or
// payment said with a weaker word ("diye", "likh do") may be read at weakAt, when the sentence
// leaves no doubt who gave what.
const (
	SureAt = 0.9
	weakAt = 0.8
)

var (
	replyOnly  = set("haan ha han haa hanji haanji yes yeah yep yup sure bilkul ok okay oke k kk theek thik sahi achha accha achcha done noted hmm correct right fine chalega nahi nahin na mat no nope cancel rehne rahne bhej bhejo bhejdo bhejiye kar karo kardo kijiye send it do de ji hai please plz")
	greetOnly  = set("hi hello hey namaste namaskar helo ji kaya bhai bhaiya didi sir madam")
	undoOnly   = set("galat galti hata hatao hata mita mitao undo wrong remove delete last entry wali wala vali vala ka ki ke hai ho gaya gayi gai gya gyi gye do de dena karo kar please ji bhai pichla pichli pichhla pichhli aakhri akhri likha likhi likhe that was it this")
	notWords   = set("not never didnt dont doesnt bina")
	ifWords    = set("agar if shayad sayad maybe perhaps lagta")
	southReply = set("haudu houdu aama aamam ஆம் sari seri illa illai beda venda vendam nako")
	numberBits = []string{"sau", "hazar", "hajar", "lakh", "lac", "hundred", "thousand"}
	southNums  = map[string]bool{}
)

func init() {
	for _, words := range southNumbers {
		for _, w := range strings.Fields(words) {
			southNums[Canon(w)] = true
		}
	}
}

// Sure reports a built-in reading the model would only repeat, so the model need not be asked: a
// bare yes, no or ok, a greeting, an undo, the day's summary or dues, or a credit, payment, balance
// or stock line that names exactly one known customer or product and reads every number in it.
// Anything else still goes to the model: new names, shared names, two people, a second number,
// Kannada or Tamil entries, setup, a question Kaya is waiting on, and anything that tries to
// instruct her.
func Sure(in Intent, text string, c Context) bool {
	if in.Engine != EngineRules || in.Confidence < weakAt || c.Onboarding != "" || len(c.Shops) > 1 || in.Shop != "" ||
		in.AmountTooBig || in.QtyTooBig || UnclearNumber(text) {
		return false
	}
	toks := Tokens(text)
	if len(toks) == 0 {
		return in.Type == Ack && ackMarks(text)
	}
	canon := make([]string, len(toks))
	for i, t := range toks {
		canon[i] = Canon(t)
	}
	if countIn(canon, orderWords) > 0 {
		return false
	}
	nums := Numbers(toks)
	if in.Confidence < SureAt && in.Type != AddCredit && in.Type != Payment {
		return false
	}
	switch in.Type {
	case Yes, No, Ack:
		return len(nums) == 0 && only(canon, replyOnly) || ownSouthReply(text, canon)
	}
	if c.Asking != "" || southSaid(text, canon) || countIn(canon, noWords)+countIn(canon, notWords) > 0 {
		return false
	}
	asks := strings.Contains(text, "?") || countIn(canon, questionWords)+countIn(canon, ifWords) > 0
	people := notKeywords(FindNames(toks, c.Customers), canon)
	goods := notKeywords(FindNames(toks, c.Products), canon)
	switch in.Type {
	case Greeting:
		return len(toks) <= 3 && only(canon, greetOnly) && len(people) == 0
	case Summary, Dues:
		return len(nums) == 0 && len(people) == 0 && len(goods) == 0
	case Undo:
		if asks || len(nums) > 0 || len(goods) > 0 {
			return false
		}
		if in.Customer == "" {
			return len(people) == 0 && only(canon, undoOnly)
		}
		m, ok := one(in.Customer, people, c.Customers)
		return ok && only(slices.Delete(slices.Clone(canon), m.Start, m.End), undoOnly)
	case AddCredit, Payment:
		_, ok := one(in.Customer, people, c.Customers)
		return ok && !asks && in.Amount > 0 && len(nums) == 1 && !nums[0].Unclear && nums[0].Int() == in.Amount &&
			amountSpoken(text, in.Amount, in.AmountSaid) && !unread(toks, nums) && oneWay(in, canon)
	case Balance:
		_, ok := one(in.Customer, people, c.Customers)
		return ok && in.Amount == 0 && len(nums) == 0 && len(goods) == 0
	case Stock:
		_, ok := one(in.Product, goods, c.Products)
		return ok && len(nums) == 0 && len(people) == 0
	case StockIn, StockOut:
		_, ok := one(in.Product, goods, c.Products)
		return ok && !asks && len(people) == 0 && in.Qty > 0 && in.QtyPlus == 0 && len(nums) == 1 && !nums[0].Unclear &&
			nums[0].Value == in.Qty && !unread(toks, nums)
	}
	return false
}

// one is the single known name a line says, when the reading's name is that one: one place in the
// line names anyone, and it names one customer or product better than every other.
func one(said string, found []Match, cands []Candidate) (Match, bool) {
	if said == "" || len(found) == 0 {
		return Match{}, false
	}
	for _, m := range found[1:] {
		if m.Start != found[0].Start || m.End != found[0].End {
			if m.Start < found[0].End && found[0].Start < m.End {
				continue
			}
			return Match{}, false
		}
	}
	best, ties := Resolve(found)
	if best == nil || len(ties) > 0 {
		return Match{}, false
	}
	mine, _ := Resolve(FindNames(Tokens(said), cands))
	if mine == nil || mine.ID != best.ID {
		return Match{}, false
	}
	return *best, true
}

// oneWay reports a credit or payment whose words all point the same way: none says money was
// paid while another says it was taken, and nobody is named as receiving it ("Raju ko 300 diye",
// which reads either way). Read from a weaker word, it needs "ne" ("Sharma ji ne 500 diye") or
// a "ka … likh do".
func oneWay(in Intent, canon []string) bool {
	pays := countIn(canon, strongPay)+countIn(canon, weakPay) > 0
	takes := countIn(canon, strongCredit)+countIn(canon, weakCredit) > 0
	if pays && takes || slices.Contains(canon, "ko") || countIn(canon, dativeWords) > 0 {
		return false
	}
	if in.Confidence >= SureAt {
		return true
	}
	if slices.Contains(canon, "ne") {
		return true
	}
	return in.Type == AddCredit && countIn(canon, writeWords) > 0 && countIn(canon, possessive) > 0
}

var (
	writeWords = set("likh likho likhdo")
	possessive = set("ka ki ke")
)

func only(canon []string, words map[string]bool) bool {
	for _, c := range canon {
		if !words[c] {
			return false
		}
	}
	return true
}

// ownSouthReply is a bare Kannada or Tamil yes, no or ok written in its own script, whose language
// the script already gives.
func ownSouthReply(text string, canon []string) bool {
	l := ScriptLang(text)
	return l != "" && l != "hi" && OwnScript(l) && len(canon) <= 2 && only(canon, southReply)
}

// southSaid reports a line in Kannada or Tamil, in its script or typed in roman.
func southSaid(text string, canon []string) bool {
	if l := ScriptLang(text); l != "" && l != "hi" {
		return true
	}
	return slices.ContainsFunc(canon, func(c string) bool {
		return southEntry(c) || southUndo.has(c) || southHow[c] || southOrder[c] || dativeWords[c] || southReply[c] || southNums[c]
	})
}

// unread reports a number Kaya did not read: digits, or a number word, outside every number found.
func unread(toks []string, nums []Number) bool {
	for i, t := range toks {
		if slices.ContainsFunc(nums, func(n Number) bool { return i >= n.Start && i < n.End }) {
			continue
		}
		c := Canon(t)
		if strings.ContainsAny(t, "0123456789") || fractions[c] != 0 || fractionAdds[c] != 0 || beforeUnit[c] != 0 {
			return true
		}
		if v := numberWords[c]; v != 0 && c != "do" && c != "so" {
			return true
		}
		if slices.ContainsFunc(numberBits, func(b string) bool { return strings.Contains(c, b) }) {
			return true
		}
	}
	return false
}
