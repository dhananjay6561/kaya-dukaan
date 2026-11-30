package agent

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// line is one reply in Hinglish (shown), Hindi in Devanagari (spoken) and English.
type line struct {
	hi, hiSpeak, en string
}

func (l line) f(args ...any) line {
	return line{fmt.Sprintf(l.hi, args...), fmt.Sprintf(l.hiSpeak, args...), fmt.Sprintf(l.en, args...)}
}

func (l line) join(o line) line {
	return line{strings.TrimSpace(l.hi + " " + o.hi), strings.TrimSpace(l.hiSpeak + " " + o.hiSpeak), strings.TrimSpace(l.en + " " + o.en)}
}

var (
	lUnclear       = line{"Awaaz saaf nahi aayi, ek baar phir boliye.", "आवाज़ साफ़ नहीं आई, एक बार फिर बोलिए।", "I couldn't hear that clearly. Please say it again."}
	lNotSure       = line{"Pakka samajh nahi aaya, isliye kuch nahi likha. Ek baar phir boliye?", "पक्का समझ नहीं आया, इसलिए कुछ नहीं लिखा। एक बार फिर बोलिए?", "I wasn't sure, so I saved nothing. Could you say it again?"}
	lAskAmount     = line{"%s ke khaate mein kitne rupaye likhun?", "%s के खाते में कितने रुपये लिखूँ?", "How much should I write for %s?"}
	lAskCustomer   = line{"%s kiske khaate mein likhun?", "%s किसके खाते में लिखूँ?", "Whose khata should %s go to?"}
	lChoose        = line{"%s ya %s?", "%s या %s?", "%s or %s?"}
	lNewCustomer   = line{"%s naya customer hai. Naya khata kholun?", "%s नया ग्राहक है। नया खाता खोलूँ?", "%s is a new customer. Open a new khata?"}
	lChooseKind    = line{"%s ke %s: udhaar likhun ya jama?", "%s के %s रुपये: उधार लिखूँ या जमा?", "%s, %s: is that credit or a payment?"}
	lCredited      = line{"%s ke khaate mein %s likh diya. Ab total baaki %s hai.", "%s के खाते में %s रुपये लिख दिए। अब कुल बाकी %s रुपये है।", "Added %[2]s to %[1]s's khata. Total due is now %[3]s."}
	lPaid          = line{"%s ke %s jama kar liye. Ab baaki %s hai.", "%s के %s रुपये जमा कर लिए। अब बाकी %s रुपये है।", "Got %[2]s from %[1]s. %[3]s is still due."}
	lPaidClear     = line{"%s ke %s jama kar liye. Ab koi baaki nahi, hisaab saaf.", "%s के %s रुपये जमा कर लिए। अब कोई बाकी नहीं, हिसाब साफ़।", "Got %[2]s from %[1]s. Nothing due now, all clear."}
	lPaidAdvance   = line{"%s ke %s jama kar liye. Unka %s advance hai.", "%s के %s रुपये जमा कर लिए। उनका %s रुपये एडवांस है।", "Got %[2]s from %[1]s. They have %[3]s in advance."}
	lBalance       = line{"%s ka %s baaki hai.", "%s का %s रुपये बाकी है।", "%s owes %s."}
	lBalanceClear  = line{"%s ka koi baaki nahi hai.", "%s का कोई बाकी नहीं है।", "%s owes nothing."}
	lLastEntries   = line{"Pichhli entries: %s.", "पिछली एंट्री: %s।", "Last entries: %s."}
	lNoCustomer    = line{"%s naam ka koi khata nahi mila.", "%s नाम का कोई खाता नहीं मिला।", "I couldn't find a khata for %s."}
	lOrderAsk      = line{"%s ko %d %s %s ka order bhejun?", "%s को %d %s %s का ऑर्डर भेजूँ?", "Send %s an order for %d %s of %s?"}
	lOrderSent     = line{"Order bhej diya. %s ko WhatsApp par mil gaya.", "ऑर्डर भेज दिया। %s को व्हाट्सऐप पर मिल गया।", "Order sent. %s got it on WhatsApp."}
	lOrderSaved    = line{"Order pakka ho gaya: %s ke liye taiyaar hai.", "ऑर्डर पक्का हो गया: %s के लिए तैयार है।", "Order confirmed and ready for %s."}
	lWhichProduct  = line{"Kaunsa saamaan mangwana hai?", "कौन सा सामान मंगवाना है?", "Which item should I order?"}
	lLowStock      = line{"%s. %s ko order bhejun?", "%s। %s को ऑर्डर भेजूँ?", "%s. Send the order to %s?"}
	lStockLeft     = line{"%s: %d %s stock mein hai.", "%s: %d %s स्टॉक में है।", "%s: %d %s in stock."}
	lStockLowAsk   = line{"%s ka stock kam hai, sirf %d %s. %s ko %d %s ka order bhejun?", "%s का स्टॉक कम है, सिर्फ़ %d %s। %s को %d %s का ऑर्डर भेजूँ?", "%[1]s is running low, only %[2]d %[3]s left. Send %[4]s an order for %[5]d %[6]s?"}
	lStockAdded    = line{"%s ki %d %s jod di. Ab %d %s hai.", "%s की %d %s जोड़ दी। अब %d %s है।", "Added %[2]d %[3]s of %[1]s. Now %[4]d %[5]s."}
	lStockRemoved  = line{"%s ki %d %s ghata di. Ab %d %s stock mein hai.", "%s की %d %s घटा दी। अब %d %s स्टॉक में है।", "Took %[2]d %[3]s of %[1]s off. %[4]d %[5]s left."}
	lStockNowLow   = line{"Ab kam hai. %s ko %d %s ka order bhejun?", "अब कम है। %s को %d %s का ऑर्डर भेजूँ?", "That's low now. Send %s an order for %d %s?"}
	lAskQty        = line{"%s kitni %s?", "%s कितनी %s?", "How many %[2]s of %[1]s?"}
	lTooLong       = line{"Message bahut lamba hai. Chhota karke boliye, jaise: 'Ramesh ne 200 udhaar liya'.", "मैसेज बहुत लंबा है। छोटा करके बोलिए।", "That message is too long. Please keep it short, like 'Ramesh took 200 on credit'."}
	lSlowDown      = line{"Thoda ruk kar boliye, main ek-ek karke likh rahi hoon.", "थोड़ा रुककर बोलिए, मैं एक-एक करके लिख रही हूँ।", "Please slow down a little, I'm writing them one by one."}
	lOrderAskShort = line{"%s ko %d %s ka order bhejun?", "%s को %d %s का ऑर्डर भेजूँ?", "Send %s an order for %d %s?"}
	lStockOut      = line{"%s ka stock khatam ho gaya hai.", "%s का स्टॉक खत्म हो गया है।", "%s is out of stock."}
	lStockOutAsk   = line{"%s ka stock khatam ho gaya hai. %s ko %d %s ka order bhejun?", "%s का स्टॉक खत्म हो गया है। %s को %d %s का ऑर्डर भेजूँ?", "%[1]s is out of stock. Send %[2]s an order for %[3]d %[4]s?"}
	lStockNowOut   = line{"%s ki %d %s ghata di. Ab %s ka stock khatam ho gaya.", "%s की %d %s घटा दी। अब %s का स्टॉक खत्म हो गया।", "Took %[2]d %[3]s of %[1]s off. %[4]s is now out of stock."}
	lStockStatusOK = line{"%s abhi %d %s stock mein hai.", "%s अभी %d %s स्टॉक में है।", "%s has %d %s in stock."}
	lStockStatusLo = line{"%s ka stock kam hai, sirf %d %s.", "%s का स्टॉक कम है, सिर्फ़ %d %s।", "%[1]s is running low, only %[2]d %[3]s left."}
	lStockFine     = line{"Abhi sab stock theek hai.", "अभी सब स्टॉक ठीक है।", "All stock looks fine right now."}
	lSummary       = line{"Aaj ka hisaab: %s udhaar diya, %s wapas aaye. Kul baaki %s, %d logon par.", "आज का हिसाब: %s रुपये उधार दिए, %s रुपये वापस आए। कुल बाकी %s रुपये, %d लोगों पर।", "Today: %s given on credit, %s received. Total due %s across %d customers."}
	lOverdue       = line{"%d log 14 din se nahi chukaye: %s. Inko yaad dilaun?", "%d लोगों ने 14 दिन से नहीं चुकाया: %s। इनको याद दिलाऊँ?", "%d haven't paid in 14 days: %s. Shall I remind them?"}
	lDues          = line{"Sabse zyada baaki: %s.", "सबसे ज़्यादा बाकी: %s।", "Most due: %s."}
	lNoDues        = line{"Kisi ka kuch baaki nahi hai.", "किसी का कुछ बाकी नहीं है।", "Nobody owes anything."}
	lRemindAsk     = line{"%s ko %s ki yaad dilaun?", "%s को %s रुपये की याद दिलाऊँ?", "Remind %s about %s?"}
	lReminded      = line{"%d logon ko yaad dila diya.", "%d लोगों को याद दिला दिया।", "Reminded %d customers."}
	lRemindQueued  = line{"%d reminder taiyaar hain, WhatsApp judte hi chale jayenge.", "%d रिमाइंडर तैयार हैं, व्हाट्सऐप जुड़ते ही चले जाएँगे।", "%d reminders are ready and go out once WhatsApp is connected."}
	lRemindNoPhone = line{"%s ka number khata mein nahi hai, isliye unhe reminder nahi gaya.", "%s का नंबर खाते में नहीं है, इसलिए उन्हें रिमाइंडर नहीं गया।", "No phone number saved for %s, so no reminder went to them."}
	lCancelSent    = line{"%s ko order cancel ka message bhej diya.", "%s को ऑर्डर कैंसल का मैसेज भेज दिया।", "Sent %s a message cancelling the order."}
	lCancelNotSent = line{"Par %s ko order mil chuka tha aur cancel ka message nahi ja paya. Unhe bata dijiye.", "पर %s को ऑर्डर मिल चुका था और कैंसल का मैसेज नहीं जा पाया। उन्हें बता दीजिए।", "But %s already got the order and the cancel message could not be sent. Please tell them."}
	lUndone        = line{"Hata diya: %s.", "हटा दिया: %s।", "Removed: %s."}
	lNothingUndo   = line{"Pichhle 10 minute mein hatane ko kuch nahi hai.", "पिछले दस मिनट में हटाने को कुछ नहीं है।", "Nothing from the last 10 minutes to undo."}
	lPaused        = line{"Theek hai, ruk gayi. 'Chalu karo' bolne par wapas aaungi.", "ठीक है, रुक गई। 'चालू करो' बोलने पर वापस आऊँगी।", "Okay, paused. Say 'resume' when you need me."}
	lIsPaused      = line{"Main abhi ruki hui hoon. 'Chalu karo' boliye.", "मैं अभी रुकी हुई हूँ। 'चालू करो' बोलिए।", "I'm paused. Say 'resume' to continue."}
	lResumed       = line{"Main wapas aa gayi. Boliye!", "मैं वापस आ गई। बोलिए!", "I'm back. Go ahead!"}
	lStatus        = line{"Pichhle kaam: %s.", "पिछले काम: %s।", "Recent actions: %s."}
	lNoStatus      = line{"Abhi tak koi kaam nahi kiya.", "अभी तक कोई काम नहीं किया।", "Nothing done yet."}
	lGreeting      = line{"Namaste! Boliye, kya likhna hai? Jaise: 'Ramesh ne 200 udhaar liya'.", "नमस्ते! बोलिए, क्या लिखना है?", "Hello! Tell me what to write, like 'Ramesh took 200 on credit'."}
	lHelp          = line{"Aap bol sakte hain: udhaar likhna, paise jama karna, kisi ka baaki poochhna, stock ka order, aaj ka hisaab, ya 'galat hai, hata do'.", "आप बोल सकते हैं: उधार लिखना, पैसे जमा करना, किसी का बाकी पूछना, स्टॉक का ऑर्डर, आज का हिसाब, या 'गलत है, हटा दो'।", "You can say: add credit, record a payment, ask someone's balance, order stock, today's summary, or 'that's wrong, remove it'."}
	lUnknown       = line{"Maaf kijiye, samajh nahi aaya. Aise boliye: 'Sharma ji ne 500 diye'.", "माफ़ कीजिए, समझ नहीं आया। ऐसे बोलिए: शर्मा जी ने पाँच सौ दिए।", "Sorry, I didn't get that. Try: 'Sharma paid 500'."}
	lCancelled     = line{"Theek hai, cancel kar diya.", "ठीक है, कैंसल कर दिया।", "Okay, cancelled."}
	lWhatFor       = line{"Kis baat ke liye? Boliye kya likhna hai.", "किस बात के लिए? बोलिए क्या लिखना है।", "For what? Tell me what to write."}
	lWelcome       = line{"Namaste, main Kaya hoon. Apni dukaan ka naam aur apni bhasha boliye.", "नमस्ते, मैं काया हूँ। अपनी दुकान का नाम और अपनी भाषा बोलिए।", "Hello, I'm Kaya. Tell me your shop's name and your language."}
	lOnboarded     = line{"Badhiya! %s ka khata taiyaar hai. Ab boliye, jaise: 'Ramesh ne 200 udhaar liya'.", "बढ़िया! %s का खाता तैयार है। अब बोलिए, जैसे: रमेश ने दो सौ उधार लिया।", "Great! %s's khata is ready. Now just speak, like 'Ramesh took 200 on credit'."}
	lAskShopName   = line{"Dukaan ka naam kya hai?", "दुकान का नाम क्या है?", "What's the shop's name?"}
	lSummaryTitle  = line{"Aaj ka hisaab", "आज का हिसाब", "Today's summary"}
)

// in returns the shown and spoken text. Hindi is shown in Devanagari, like it is spoken, with
// amounts kept as ₹ figures for reading at a glance.
func (l line) in(lang string) (text, speak string) {
	if lang == "en" {
		return l.en, l.en
	}
	return hindiDisplay(l.hiSpeak), l.hiSpeak
}

var rupeeWordRe = regexp.MustCompile(`(₹[\d,]+)\s*रुपये`)

func hindiDisplay(s string) string {
	return rupeeWordRe.ReplaceAllString(s, "$1")
}

// optionText shows quick-reply buttons in the reply's language; the parser understands all of them.
var optionText = map[string][2]string{
	"Haan":               {"हाँ", "Yes"},
	"Nahi":               {"नहीं", "No"},
	"Haan, bhej do":      {"हाँ, भेज दो", "Yes, send it"},
	"Galat hai, hata do": {"गलत है, हटा दो", "That's wrong, remove it"},
	"Udhaar":             {"उधार", "Credit"},
	"Jama":               {"जमा", "Payment"},
	"Haan, yaad dilao":   {"हाँ, याद दिलाओ", "Yes, remind them"},
}

func localOptions(opts []string, lang string) []string {
	out := make([]string, len(opts))
	for i, o := range opts {
		out[i] = o
		if tr, ok := optionText[o]; ok {
			if lang == "en" {
				out[i] = tr[1]
			} else {
				out[i] = tr[0]
			}
		}
	}
	return out
}

// rupees formats with Indian digit grouping: 125000 -> ₹1,25,000.
func rupees(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	if len(s) > 3 {
		head, tail := s[:len(s)-3], s[len(s)-3:]
		var parts []string
		for len(head) > 2 {
			parts = append([]string{head[len(head)-2:]}, parts...)
			head = head[:len(head)-2]
		}
		if head != "" {
			parts = append([]string{head}, parts...)
		}
		s = strings.Join(parts, ",") + "," + tail
	}
	if neg {
		return "-₹" + s
	}
	return "₹" + s
}

var ist = time.FixedZone("IST", 5*3600+1800)

func shortDate(t time.Time) string {
	return t.In(ist).Format("2 Jan")
}

func kindWord(kind string) line {
	if kind == "payment" {
		return line{"jama", "जमा", "paid"}
	}
	return line{"udhaar", "उधार", "credit"}
}
