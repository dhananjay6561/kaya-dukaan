package agent

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/dhananjay6561/kaya-dukaan/internal/limits"
)

// line is one reply in Hinglish (shown), Hindi in Devanagari (spoken) and English.
type line struct {
	hi, hiSpeak, en string
}

// is reports whether r says l, in any language.
func (r *Reply) is(l line) bool {
	return r != nil && (r.Text == l.hi || r.Text == l.hiSpeak || r.Text == l.en)
}

func (l line) f(args ...any) line {
	return line{fmt.Sprintf(l.hi, args...), fmt.Sprintf(l.hiSpeak, args...), fmt.Sprintf(l.en, args...)}
}

// fl fills each language with the same language of the args, for words that differ by language.
func (l line) fl(args ...line) line {
	pick := func(field func(line) string) []any {
		out := make([]any, len(args))
		for i, a := range args {
			out[i] = field(a)
		}
		return out
	}
	return line{
		fmt.Sprintf(l.hi, pick(func(a line) string { return a.hi })...),
		fmt.Sprintf(l.hiSpeak, pick(func(a line) string { return a.hiSpeak })...),
		fmt.Sprintf(l.en, pick(func(a line) string { return a.en })...),
	}
}

func (l line) join(o line) line {
	return line{strings.TrimSpace(l.hi + " " + o.hi), strings.TrimSpace(l.hiSpeak + " " + o.hiSpeak), strings.TrimSpace(l.en + " " + o.en)}
}

var (
	lUnclear        = line{"Awaaz saaf nahi aayi, ek baar phir boliye.", "आवाज़ साफ़ नहीं आई, एक बार फिर बोलिए।", "I couldn't hear that clearly. Please say it again."}
	lNotSure        = line{"Pakka samajh nahi aaya, isliye kuch nahi likha. Ek baar phir boliye?", "पक्का समझ नहीं आया, इसलिए कुछ नहीं लिखा। एक बार फिर बोलिए?", "I wasn't sure, so I saved nothing. Could you say it again?"}
	lAskAmount      = line{"%s ke khaate mein kitne rupaye likhun?", "%s के खाते में कितने रुपये लिखूँ?", "How much should I write for %s?"}
	lAskCustomer    = line{"%s kiske khaate mein likhun?", "%s किसके खाते में लिखूँ?", "Whose khata should %s go to?"}
	lChoose         = line{"%s ya %s?", "%s या %s?", "%s or %s?"}
	lNewCustomer    = line{"%s naya customer hai. Naya khata kholun?", "%s नया ग्राहक है। नया खाता खोलूँ?", "%s is a new customer. Open a new khata?"}
	lChooseKind     = line{"%s ke %s: udhaar likhun ya jama?", "%s के %s रुपये: उधार लिखूँ या जमा?", "%s, %s: is that credit or a payment?"}
	lCredited       = line{"%s ke khaate mein %s likh diya. Ab total baaki %s hai.", "%s के खाते में %s रुपये लिख दिए। अब कुल बाकी %s रुपये है।", "Added %[2]s to %[1]s's khata. Total due is now %[3]s."}
	lPaid           = line{"%s ke %s jama kar liye. Ab baaki %s hai.", "%s के %s रुपये जमा कर लिए। अब बाकी %s रुपये है।", "Got %[2]s from %[1]s. %[3]s is still due."}
	lPaidClear      = line{"%s ke %s jama kar liye. Ab koi baaki nahi, hisaab saaf.", "%s के %s रुपये जमा कर लिए। अब कोई बाकी नहीं, हिसाब साफ़।", "Got %[2]s from %[1]s. Nothing due now, all clear."}
	lPaidAdvance    = line{"%s ke %s jama kar liye. Unka %s advance hai.", "%s के %s रुपये जमा कर लिए। उनका %s रुपये एडवांस है।", "Got %[2]s from %[1]s. They have %[3]s in advance."}
	lBalance        = line{"%s ka %s baaki hai.", "%s का %s रुपये बाकी है।", "%s owes %s."}
	lBalanceClear   = line{"%s ka koi baaki nahi hai.", "%s का कोई बाकी नहीं है।", "%s owes nothing."}
	lNoCustomer     = line{"%s naam ka koi khata nahi mila.", "%s नाम का कोई खाता नहीं मिला।", "I couldn't find a khata for %s."}
	lOrderAsk       = line{"%s ko %s %s ka order bhejun?", "%s को %s %s का ऑर्डर भेजूँ?", "Send %s an order for %s of %s?"}
	lOrderSent      = line{"Order bhej diya. %s ko WhatsApp par mil gaya.", "ऑर्डर भेज दिया। %s को व्हाट्सऐप पर मिल गया।", "Order sent. %s got it on WhatsApp."}
	lOrderSaved     = line{"Order pakka ho gaya: %s ke liye taiyaar hai.", "ऑर्डर पक्का हो गया: %s के लिए तैयार है।", "Order confirmed and ready for %s."}
	lWhichProduct   = line{"Kaunsa saamaan mangwana hai?", "कौन सा सामान मंगवाना है?", "Which item should I order?"}
	lLowStock       = line{"%s. %s ko order bhejun?", "%s। %s को ऑर्डर भेजूँ?", "%s. Send the order to %s?"}
	lStockLeft      = line{"%s: %s stock mein hai.", "%s: %s स्टॉक में है।", "%s: %s in stock."}
	lStockLowAsk    = line{"%s ka stock kam hai, sirf %s. %s ko %s ka order bhejun?", "%s का स्टॉक कम है, सिर्फ़ %s। %s को %s का ऑर्डर भेजूँ?", "%[1]s is running low, only %[2]s left. Send %[3]s an order for %[4]s?"}
	lStockAdded     = line{"%s ki %s jod di. Ab %s hai.", "%s की %s जोड़ दी। अब %s है।", "Added %[2]s of %[1]s. Now %[3]s."}
	lStockRemoved   = line{"%s ki %s ghata di. Ab %s stock mein hai.", "%s की %s घटा दी। अब %s स्टॉक में है।", "Took %[2]s of %[1]s off. %[3]s left."}
	lStockNowLow    = line{"Ab kam hai. %s ko %s ka order bhejun?", "अब कम है। %s को %s का ऑर्डर भेजूँ?", "That's low now. Send %s an order for %s?"}
	lAmountTooBig   = line{"Ek baar mein %s se zyada nahi likhti, isliye kuch nahi likha.", "एक बार में %s रुपये से ज़्यादा नहीं लिखती, इसलिए कुछ नहीं लिखा।", "I write at most %s at a time, so I saved nothing."}
	lQtyTooBig      = line{"Ek baar mein %d se zyada nahi le sakti, isliye kuch nahi likha.", "एक बार में %d से ज़्यादा नहीं ले सकती, इसलिए कुछ नहीं लिखा।", "I take at most %d at a time, so I saved nothing."}
	lAskQty         = line{"%s kitni %s?", "%s कितनी %s?", "How many %[2]s of %[1]s?"}
	lTooLong        = line{"Message bahut lamba hai. Chhota karke boliye, jaise: 'Ramesh ne 200 udhaar liya'.", "मैसेज बहुत लंबा है। छोटा करके बोलिए।", "That message is too long. Please keep it short, like 'Ramesh took 200 on credit'."}
	lVoiceTooLong   = line{"Voice note bahut lamba hai. Chhota karke bhejiye, ya likh kar.", "वॉइस नोट बहुत लंबा है। छोटा करके भेजिए, या लिखकर।", "That voice note is too long. Please send a shorter one, or type it."}
	lVoiceUsedUp    = line{"Aaj ke voice notes ki seema poori ho gayi. Abhi likh kar bhejiye, kuch der baad voice note phir chalega.", "आज के वॉइस नोट की सीमा पूरी हो गई। अभी लिखकर भेजिए, कुछ देर बाद वॉइस नोट फिर चलेगा।", "Voice notes for today are used up. Please type for now; voice notes work again in a while."}
	lFailedNothing  = line{"Abhi kuch dikkat aa gayi, isliye ye message likha nahi gaya. Thodi der baad phir bhejiye.", "अभी कुछ दिक्कत आ गई, इसलिए ये मैसेज लिखा नहीं गया। थोड़ी देर बाद फिर भेजिए।", "Something went wrong, so this message was not saved. Please send it again in a little while."}
	lFailedMaybe    = line{"Abhi kuch dikkat aa gayi. Dobara bhejne se pehle 'status batao' bolkar dekh lijiye ki kya likha gaya.", "अभी कुछ दिक्कत आ गई। दोबारा भेजने से पहले स्टेटस बताओ बोलकर देख लीजिए कि क्या लिखा गया।", "Something went wrong. Before sending it again, say 'status' to see what was saved."}
	lSlowDown       = line{"Thoda ruk kar boliye, main ek-ek karke likh rahi hoon.", "थोड़ा रुककर बोलिए, मैं एक-एक करके लिख रही हूँ।", "Please slow down a little, I'm writing them one by one."}
	lOrderAskShort  = line{"%s ko %s ka order bhejun?", "%s को %s का ऑर्डर भेजूँ?", "Send %s an order for %s?"}
	lNotStocked     = line{"%s aapke stock mein nahi hai.", "%s आपके स्टॉक में नहीं है।", "%s isn't in your stock."}
	lStockOut       = line{"%s ka stock khatam ho gaya hai.", "%s का स्टॉक खत्म हो गया है।", "%s is out of stock."}
	lStockOutAsk    = line{"%s ka stock khatam ho gaya hai. %s ko %s ka order bhejun?", "%s का स्टॉक खत्म हो गया है। %s को %s का ऑर्डर भेजूँ?", "%[1]s is out of stock. Send %[2]s an order for %[3]s?"}
	lStockNowOut    = line{"%s ki %s ghata di. Ab %s ka stock khatam ho gaya.", "%s की %s घटा दी। अब %s का स्टॉक खत्म हो गया।", "Took %[2]s of %[1]s off. %[3]s is now out of stock."}
	lStockStatusOK  = line{"%s abhi %s stock mein hai.", "%s अभी %s स्टॉक में है।", "%s has %s in stock."}
	lStockStatusLo  = line{"%s ka stock kam hai, sirf %s.", "%s का स्टॉक कम है, सिर्फ़ %s।", "%[1]s is running low, only %[2]s left."}
	lStockShort     = line{"%s ki %s ghatani thi, par stock mein sirf %s tha. Ab %s ka stock khatam ho gaya.", "%s की %s घटानी थी, पर स्टॉक में सिर्फ़ %s था। अब %s का स्टॉक खत्म हो गया।", "%[1]s: %[2]s to take off, but only %[3]s was in stock. %[4]s is now out of stock."}
	lStockWasOut    = line{"%s ka stock pehle se khatam hai, kuch nahi ghataya.", "%s का स्टॉक पहले से खत्म है, कुछ नहीं घटाया।", "%s was already out of stock, so nothing was taken off."}
	lAskPack        = line{"%s: 1 %s mein kitne %s hote hain?", "%s: 1 %s में कितने %s होते हैं?", "%[1]s: how many %[3]s in 1 %[2]s?"}
	lPackSaved      = line{"Yaad rakh liya: 1 %s mein %s.", "याद रख लिया: 1 %s में %s।", "Noted: %[2]s in 1 %[1]s."}
	lPackAlways     = line{"1 %s mein hamesha %s hote hain, ise yaad rakhne ki zaroorat nahi.", "1 %s में हमेशा %s होते हैं, इसे याद रखने की ज़रूरत नहीं।", "1 %s is always %s, so there is nothing to note."}
	lPackLater      = line{"Iske baad %s ka size phir badla gaya hai, isliye ye nahi hataya. Sahi size phir se boliye.", "इसके बाद %s का साइज़ फिर बदला गया है, इसलिए ये नहीं हटाया। सही साइज़ फिर से बोलिए।", "%s's size was changed again after this, so I didn't remove it. Please say the right size again."}
	lPackDropped    = line{"(%s ki %s stock mein nahi likhi: 1 %s ka size nahi mila.)", "(%s की %s स्टॉक में नहीं लिखी: 1 %s का साइज़ नहीं मिला।)", "(%[2]s of %[1]s was not written to stock: I didn't get the size of 1 %[3]s.)"}
	lPackHow        = line{"%s ka pack aise batayein: '1 bori 50 kilo ki hoti hai'.", "%s का पैक ऐसे बताइए: एक bori पचास kilo की होती है।", "Tell me %s's pack like this: '1 bori holds 50 kilo'."}
	lTooLittle      = line{"%s %s bahut kam hai, %s ke hisaab mein nahi aata. Kuch nahi likha.", "%s %s बहुत कम है, %s के हिसाब में नहीं आता। कुछ नहीं लिखा।", "%s of %s is too little to count in %s. Nothing was written."}
	lPackNoLink     = line{"%s ka stock %s mein ginte hain. Aise batayein: 1 %s mein kitne %s.", "%s का स्टॉक %s में गिनते हैं। ऐसे बताइए: 1 %s में कितने %s।", "%[1]s is counted in %[2]s. Say it like: how many %[4]s in 1 %[3]s."}
	lStockFine      = line{"Abhi sab stock theek hai.", "अभी सब स्टॉक ठीक है।", "All stock looks fine right now."}
	lSummary        = line{"Aaj ka hisaab: %s udhaar diya, %s wapas aaye. Kul baaki %s, %d logon par.", "आज का हिसाब: %s रुपये उधार दिए, %s रुपये वापस आए। कुल बाकी %s रुपये, %d लोगों पर।", "Today: %s given on credit, %s received. Total due %s across %d customers."}
	lOverdue        = line{"%d log 14 din se nahi chukaye: %s. Inko yaad dilaun?", "%d लोगों ने 14 दिन से नहीं चुकाया: %s। इनको याद दिलाऊँ?", "%d haven't paid in 14 days: %s. Shall I remind them?"}
	lDues           = line{"Sabse zyada baaki: %s.", "सबसे ज़्यादा बाकी: %s।", "Most due: %s."}
	lNoDues         = line{"Kisi ka kuch baaki nahi hai.", "किसी का कुछ बाकी नहीं है।", "Nobody owes anything."}
	lRemindAsk      = line{"%s ko %s ki yaad dilaun?", "%s को %s रुपये की याद दिलाऊँ?", "Remind %s about %s?"}
	lReminded       = line{"%d logon ko yaad dila diya.", "%d लोगों को याद दिला दिया।", "Reminded %d customers."}
	lRemindQueued   = line{"%d reminder taiyaar hain, WhatsApp judte hi chale jayenge.", "%d रिमाइंडर तैयार हैं, व्हाट्सऐप जुड़ते ही चले जाएँगे।", "%d reminders are ready and go out once WhatsApp is connected."}
	lRemindNoPhone  = line{"%s ka number khata mein nahi hai, isliye unhe reminder nahi gaya.", "%s का नंबर खाते में नहीं है, इसलिए उन्हें रिमाइंडर नहीं गया।", "No phone number saved for %s, so no reminder went to them."}
	lRemindOff      = line{"%s ne reminders band kar diye hain, isliye unhe reminder nahi bheja.", "%s ने रिमाइंडर बंद कर दिए हैं, इसलिए उन्हें रिमाइंडर नहीं भेजा।", "%s turned reminders off, so no reminder went to them."}
	lContactSaid    = line{"%s (%s) ne Kaya ke number par jawab diya:\n%s\nKhata mein kuch nahi badla. Unhe jawab dena ho to seedha %s par likhiye.", "%s (%s) ने काया के नंबर पर जवाब दिया:\n%s\nखाते में कुछ नहीं बदला। उन्हें जवाब देना हो तो सीधे %s पर लिखिए।", "%s (%s) replied on Kaya's number:\n%s\nNothing in the khata changed. To answer them, write to %s directly."}
	lContactWrong   = line{"%s kehte hain ye galat number hai. Khate mein unka number theek kar lijiye.", "%s कहते हैं ये गलत नंबर है। खाते में उनका नंबर ठीक कर लीजिए।", "%s says this is the wrong number. Please fix their number in the khata."}
	lContactReplied = line{"Kaya ne unhe ye jawab bheja:\n%s", "काया ने उन्हें ये जवाब भेजा:\n%s", "Kaya sent them this reply:\n%s"}
	lContactCut     = line{"(Message lamba tha, upar sirf pehle %d akshar hain.)", "(मैसेज लंबा था, ऊपर सिर्फ़ पहले %d अक्षर हैं।)", "(The message was long; only the first %d characters are above.)"}
	lContactOff     = line{"%s ne reminders band karwa diye. Ab unhe reminder nahi jayega.", "%s ने रिमाइंडर बंद करवा दिए। अब उन्हें रिमाइंडर नहीं जाएगा।", "%s turned reminders off. No more reminders will go to them."}
	lContactOn      = line{"%s ne reminders phir se chalu karwa diye.", "%s ने रिमाइंडर फिर से चालू करवा दिए।", "%s turned reminders back on."}
	lCancelSent     = line{"%s ko order cancel ka message bhej diya.", "%s को ऑर्डर कैंसल का मैसेज भेज दिया।", "Sent %s a message cancelling the order."}
	lCancelNotSent  = line{"Par %s ko order mil chuka tha aur cancel ka message nahi ja paya. Unhe bata dijiye.", "पर %s को ऑर्डर मिल चुका था और कैंसल का मैसेज नहीं जा पाया। उन्हें बता दीजिए।", "But %s already got the order and the cancel message could not be sent. Please tell them."}
	lUndone         = line{"Hata diya: %s.", "हटा दिया: %s।", "Removed: %s."}
	lNothingUndo    = line{"Pichhle 10 minute mein hatane ko kuch nahi hai.", "पिछले दस मिनट में हटाने को कुछ नहीं है।", "Nothing from the last 10 minutes to undo."}
	lPaused         = line{"Theek hai, ruk gayi. 'Chalu karo' bolne par wapas aaungi.", "ठीक है, रुक गई। 'चालू करो' बोलने पर वापस आऊँगी।", "Okay, paused. Say 'resume' when you need me."}
	lIsPaused       = line{"Main abhi ruki hui hoon. 'Chalu karo' boliye.", "मैं अभी रुकी हुई हूँ। 'चालू करो' बोलिए।", "I'm paused. Say 'resume' to continue."}
	lResumed        = line{"Main wapas aa gayi. Boliye!", "मैं वापस आ गई। बोलिए!", "I'm back. Go ahead!"}
	lStatus         = line{"Pichhle kaam: %s.", "पिछले काम: %s।", "Recent actions: %s."}
	lNoStatus       = line{"Abhi tak koi kaam nahi kiya.", "अभी तक कोई काम नहीं किया।", "Nothing done yet."}
	lGreeting       = line{"Namaste! Boliye, kya likhna hai? Jaise: 'Ramesh ne 200 udhaar liya'.", "नमस्ते! बोलिए, क्या लिखना है?", "Hello! Tell me what to write, like 'Ramesh took 200 on credit'."}
	lHelp           = line{"Aap bol sakte hain: udhaar likhna, paise jama karna, kisi ka baaki poochhna, stock ka order, aaj ka hisaab, ya 'galat hai, hata do'.", "आप बोल सकते हैं: उधार लिखना, पैसे जमा करना, किसी का बाकी पूछना, स्टॉक का ऑर्डर, आज का हिसाब, या 'गलत है, हटा दो'।", "You can say: add credit, record a payment, ask someone's balance, order stock, today's summary, or 'that's wrong, remove it'."}
	lUnknown        = line{"Maaf kijiye, samajh nahi aaya. Aise boliye: 'Sharma ji ne 500 diye'.", "माफ़ कीजिए, समझ नहीं आया। ऐसे बोलिए: शर्मा जी ने पाँच सौ दिए।", "Sorry, I didn't get that. Try: 'Sharma paid 500'."}
	lCancelled      = line{"Theek hai, cancel kar diya.", "ठीक है, कैंसल कर दिया।", "Okay, cancelled."}
	lHello          = line{"Namaste %s!", "नमस्ते %s!", "Hello %s!"}
	lSuspended      = line{"Service abhi band hai. Dobara chalu karne ke liye admin se sampark karein.", "सर्विस अभी बंद है। दोबारा चालू करने के लिए एडमिन से संपर्क करें।", "Service is off right now. Please contact the admin to turn it back on."}
	lPlanDue        = line{"Aapka plan khatam ho gaya hai, %s mein service ruk jayegi.", "आपका प्लान खत्म हो गया है, %s में सर्विस रुक जाएगी।", "Your plan has ended. Service stops in %s."}
	lOwnerOnly      = line{"Ye sirf malik kar sakte hain.", "ये सिर्फ़ मालिक कर सकते हैं।", "Only the owner can do that."}
	lUndoOthers     = line{"Aapki likhi koi entry hatane ko nahi bachi. Pichhli entry helper ki hai: %s. Wo hatani ho to boliye: 'helper wali entry hata do'.", "आपकी लिखी कोई एंट्री हटाने को नहीं बची। पिछली एंट्री हेल्पर की है: %s। वो हटानी हो तो बोलिए, हेल्पर वाली एंट्री हटा दो।", "Nothing you wrote is left to undo. The last entry is a helper's: %s. To remove it, say 'undo the helper's entry'."}
	lUndoNotYours   = line{"Pichhli entry kisi aur ne likhi thi. Use sirf malik hata sakte hain.", "पिछली एंट्री किसी और ने लिखी थी। उसे सिर्फ़ मालिक हटा सकते हैं।", "Someone else wrote the last entry. Only the owner can remove it."}
	lHelperCode     = line{"Helper ke phone se mujhe ye code bhejiye: %s. Ye 10 minute chalega.", "हेल्पर के फ़ोन से मुझे ये कोड भेजिए: %s। ये दस मिनट चलेगा।", "From your helper's phone, send me this code: %s. It works for 10 minutes."}
	lJoinWelcome    = line{"Namaste! Ab aap %s mein helper hain. Udhaar aur jama likhwa sakte hain, aur baaki ya stock pooch sakte hain.", "नमस्ते! अब आप %s में हेल्पर हैं। उधार और जमा लिखवा सकते हैं, और बाकी या स्टॉक पूछ सकते हैं।", "Namaste! You are now a helper at %s. You can write credit and payments, and ask about balances or stock."}
	lBadCode        = line{"Ye code sahi nahi hai ya purana ho gaya. Malik se naya code mangiye.", "ये कोड सही नहीं है या पुराना हो गया। मालिक से नया कोड माँगिए।", "That code is wrong or has expired. Please ask the owner for a new one."}
	lAlreadyMember  = line{"Ye number pehle se is dukaan mein hai.", "ये नंबर पहले से इस दुकान में है।", "This number is already in that shop."}
	lJoinGoBack     = line{"Pichhli dukaan par wapas jaane ke liye boliye: %s pe chalo.", "पिछली दुकान पर वापस जाने के लिए बोलिए: %s पे चलो।", "To go back to the shop you were in, say: switch to %s."}
	lCodeWait       = line{"Bahut galat code aaye. Thodi der baad koshish kijiye.", "बहुत गलत कोड आए। थोड़ी देर बाद कोशिश कीजिए।", "Too many wrong codes. Please try again later."}
	lNoHelpers      = line{"Abhi koi helper nahi hai. Jodne ke liye 'Helper add karo' boliye.", "अभी कोई हेल्पर नहीं है। जोड़ने के लिए 'हेल्पर ऐड करो' बोलिए।", "You have no helpers yet. Say 'add a helper' to add one."}
	lHelpers        = line{"Aapke helper: %s.", "आपके हेल्पर: %s।", "Your helpers: %s."}
	lHelperJoined   = line{"%s ab aapki dukaan mein helper hai.", "%s अब आपकी दुकान में हेल्पर है।", "%s is now a helper in your shop."}
	lHelperRemoved  = line{"%s ko hata diya. Ye number ab is dukaan mein kuch nahi likh payega.", "%s को हटा दिया। ये नंबर अब इस दुकान में कुछ नहीं लिख पाएगा।", "Removed %s. That number can no longer write in this shop."}
	lConfirmHelper  = line{"%s ko hata dun?", "%s को हटा दूँ?", "Remove %s?"}
	lWhichHelper    = line{"Kise hataun? %s", "किसे हटाऊँ? %s", "Which helper should I remove? %s"}
	lJoinAskHeld    = line{"Setup ke dauraan boli %d entry abhi likhi nahi gayi. Helper banne par wo hat jayengi. Phir bhi judna hai to code ek baar aur bhejiye.", "सेटअप के दौरान बोली %d एंट्री अभी लिखी नहीं गई। हेल्पर बनने पर वो हट जाएँगी। फिर भी जुड़ना है तो कोड एक बार और भेजिए।", "The %d entries you said during setup are not written yet. Joining as a helper drops them. To join anyway, send the code once more."}
	lJoinDropped    = line{"Judne se pehle boli %d entry nahi likhi gayi, unhe phir se boliye.", "जुड़ने से पहले बोली %d एंट्री नहीं लिखी गई, उन्हें फिर से बोलिए।", "The %d entries you said before joining were not written. Please say them again."}
	lNoSuchHelper   = line{"%s wala koi helper nahi mila. Aapke helper: %s.", "%s वाला कोई हेल्पर नहीं मिला। आपके हेल्पर: %s।", "No helper matches %s. Your helpers: %s."}
	lNewShopName    = line{"Nayi dukaan ka naam boliye.", "नई दुकान का नाम बोलिए।", "Tell me the new shop's name."}
	lSetupPending   = line{"Ek nayi dukaan ka setup baaki hai. Uska naam boliye.", "एक नई दुकान का सेटअप बाकी है। उसका नाम बोलिए।", "A new shop is still being set up. Tell me its name."}
	lTooManyShops   = line{"Ek number par %d dukaan tak ho sakti hain.", "एक नंबर पर %d दुकानें तक हो सकती हैं।", "One number can have up to %d shops."}
	lSwitched       = line{"Ab %s ka khata khula hai.", "अब %s का खाता खुला है।", "%s's khata is open now."}
	lAlreadyIn      = line{"Aap abhi %s mein hi hain.", "आप अभी %s में ही हैं।", "You're already in %s."}
	lOnlyOneShop    = line{"Aapki ek hi dukaan hai. Nayi jodne ke liye boliye: nayi dukaan jodo.", "आपकी एक ही दुकान है। नई जोड़ने के लिए बोलिए: नई दुकान जोड़ो।", "You have just one shop. To add another, say: add a new shop."}
	lWhichShop      = line{"Kaun si dukaan? %s. Naam ya number boliye.", "कौन सी दुकान? %s। नाम या नंबर बोलिए।", "Which shop? %s. Say its name or number."}
	lAskNewShop     = line{"Nayi dukaan jodun? Haan boliye to jod dungi.", "नई दुकान जोड़ूँ? हाँ बोलिए तो जोड़ दूँगी।", "Add a new shop? Say yes and I'll add it."}
	lNoNewShop      = line{"Theek hai, nayi dukaan nahi jodi.", "ठीक है, नई दुकान नहीं जोड़ी।", "OK, no new shop added."}
	lNewShopDropped = line{"Nayi dukaan nahi jodi. Ab %s ka khata khula hai.", "नई दुकान नहीं जोड़ी। अब %s का खाता खुला है।", "The new shop was not added. %s's khata is open now."}
	lHeldNotKept    = line{"(Setup ke beech kahi %d entry nahi likhi. Unhe yahan dobara boliye.)", "(सेटअप के बीच कही %d एंट्री नहीं लिखी। उन्हें यहाँ दोबारा बोलिए।)", "(%d entries said during setup were not written. Please say them again here.)"}
	lShopNameTaken  = line{"%s naam ki dukaan pehle se hai. Ise alag naam dijiye, jaise ilaake ka naam jodkar.", "%s नाम की दुकान पहले से है। इसे अलग नाम दीजिए, जैसे इलाके का नाम जोड़कर।", "You already have a shop called %s. Give this one another name, such as with its area."}
	lOtherShopOff   = line{"%s ki service abhi band hai, isliye wahan kuch nahi likha. Aap abhi %s mein hain.", "%s की सर्विस अभी बंद है, इसलिए वहाँ कुछ नहीं लिखा। आप अभी %s में हैं।", "%s is switched off right now, so nothing was written there. You're still in %s."}
	lRemovedGoTo    = line{"Aapko %s se hata diya gaya hai. Ab aapke message %s mein jayenge.", "आपको %s से हटा दिया गया है। अब आपके मैसेज %s में जाएँगे।", "You were removed from %s. Your messages now go to %s."}
	lShopsList      = line{"Aapki dukaanein: %s. Abhi %s khuli hai.", "आपकी दुकानें: %s। अभी %s खुली है।", "Your shops: %s. %s is open now."}
	lOtherShop      = line{"Ye %s ke liye hai? Pehle boliye: %s pe chalo, phir dobara boliye.", "ये %s के लिए है? पहले बोलिए: %s पे चलो, फिर दोबारा बोलिए।", "Is this for %s? First say: switch to %s, then say it again."}
	lShopsOnPhone   = line{"Dukaan badalne ya nayi jodne ke liye WhatsApp par boliye: dukaan badlo, ya nayi dukaan jodo.", "दुकान बदलने या नई जोड़ने के लिए व्हाट्सऐप पर बोलिए: दुकान बदलो, या नई दुकान जोड़ो।", "To switch shops or add one, say it on WhatsApp: switch shop, or add a new shop."}
	lUnnamedShop    = line{"nayi dukaan", "नई दुकान", "new shop"}
)

// speakable drops what a voice cannot say from a chat reply (emojis, circled numbers, card and
// markdown characters) and joins its lines.
func speakable(s string) string {
	var b strings.Builder
	dropped := false
	for _, r := range s {
		switch {
		case unicode.In(r, unicode.So, unicode.No) || r > 0x7f && unicode.Is(unicode.Sm, r) || strings.ContainsRune("`*_~", r):
			dropped = true
			continue
		case r == 0xFE0F || r == 0x20E3 || r == 0x200D && dropped:
			continue
		case r == '\n':
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
		dropped = false
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// rich is a reply laid out for a chat screen (emojis, numbered steps, one thought per line) with a
// plain form for the voice.
type rich struct {
	show, voice line
}

func plain(l line) rich { return rich{l, l} }

func (r rich) f(args ...any) rich { return rich{r.show.f(args...), r.voice.f(args...)} }

func (r rich) fl(args ...line) rich { return rich{r.show.fl(args...), r.voice.fl(args...)} }

// shows fills only the shown text, for lines whose voice does not repeat the words filled in.
func (r rich) shows(args ...any) rich { return rich{r.show.f(args...), r.voice} }

func (r rich) then(o rich) rich {
	nl := func(a, b string) string { return strings.TrimSpace(a + "\n" + b) }
	return rich{line{nl(r.show.hi, o.show.hi), nl(r.show.hiSpeak, o.show.hiSpeak), nl(r.show.en, o.show.en)}, r.voice.join(o.voice)}
}

func sayRich(r rich, lang string) *Reply {
	text, _ := r.show.in(lang)
	_, speak := r.voice.in(lang)
	return &Reply{Text: text, Speak: speak, Lang: lang}
}

var (
	// What Kaya says in WhatsApp sign-up and sign-in.
	rSignupStale = rich{
		line{"Ye code nahi chala ❌\nGalat hai, purana ho gaya ya pehle hi use ho chuka.\n👉 App mein naya code lekar phir bhejiye.", "ये कोड नहीं चला ❌\nगलत है, पुराना हो गया या पहले ही इस्तेमाल हो चुका।\n👉 ऐप में नया कोड लेकर फिर भेजिए।", "That code didn't work ❌\nIt's wrong, expired or already used.\n👉 Get a new code in the app and send it again."},
		line{"Ye code nahi chala. Galat hai, purana ho gaya ya pehle hi use ho chuka. App mein naya code lekar phir bhejiye.", "ये कोड नहीं चला। गलत है, पुराना हो गया या पहले ही इस्तेमाल हो चुका। ऐप में नया कोड लेकर फिर भेजिए।", "That code didn't work. It's wrong, expired or already used. Get a new code in the app and send it again."},
	}
	rSignedIn = rich{
		line{"Number verify ho gaya ✅\nAap app ya website mein login ho gaye 📱\n⚠️ Ye code sirf aapke apne phone ya computer ke liye tha.\nKisi aur ke kehne par bheja hai? Kaya app ki Settings ya website ke ⋯ menu mein login wale devices kholkar us device ko turant sign out kijiye.", "नंबर वेरिफ़ाई हो गया ✅\nआप ऐप या वेबसाइट में लॉगिन हो गए 📱\n⚠️ ये कोड सिर्फ़ आपके अपने फ़ोन या कंप्यूटर के लिए था।\nकिसी और के कहने पर भेजा है? काया ऐप की सेटिंग्स या वेबसाइट के ⋯ मेन्यू में लॉगिन वाले डिवाइस खोलकर उस डिवाइस को तुरंत साइन आउट कीजिए।", "Your number is verified ✅\nYou're signed in on the app or the website 📱\n⚠️ This code was only for your own phone or computer.\nDid someone else ask you to send it? Open the signed-in devices in the Kaya app's Settings or the website's ⋯ menu, and sign that device out right away."},
		line{"Number verify ho gaya, aap app ya website mein login ho gaye. Ye code sirf aapke apne phone ya computer ke liye tha. Agar kisi aur ke kehne par bheja hai, to Kaya app ki Settings ya website ke menu mein login wale devices kholkar us device ko turant sign out kijiye.", "नंबर वेरिफ़ाई हो गया, आप ऐप या वेबसाइट में लॉगिन हो गए। ये कोड सिर्फ़ आपके अपने फ़ोन या कंप्यूटर के लिए था। अगर किसी और के कहने पर भेजा है, तो काया ऐप की सेटिंग्स या वेबसाइट के मेन्यू में लॉगिन वाले डिवाइस खोलकर उस डिवाइस को तुरंत साइन आउट कीजिए।", "Your number is verified and you're signed in on the app or the website. This code was only for your own phone or computer. If someone else asked you to send it, open the signed-in devices in the Kaya app's Settings or the website's menu, and sign that device out right away."},
	}
	rNotSignedUp = rich{
		line{"Namaste 🙏\nKaya Dukaan sirf registered dukaanon ke liye hai.\n👉 Judne ke liye Kaya app se sign up kijiye.", "नमस्ते 🙏\nकाया दुकान सिर्फ़ रजिस्टर्ड दुकानों के लिए है।\n👉 जुड़ने के लिए काया ऐप से साइन अप कीजिए।", "Namaste 🙏\nKaya Dukaan is only for registered shops.\n👉 To join, please sign up in the Kaya app."},
		line{"Namaste! Kaya Dukaan sirf registered dukaanon ke liye hai. Judne ke liye Kaya app se sign up kijiye.", "नमस्ते! काया दुकान सिर्फ़ रजिस्टर्ड दुकानों के लिए है। जुड़ने के लिए काया ऐप से साइन अप कीजिए।", "Namaste! Kaya Dukaan is only for registered shops. To join, please sign up in the Kaya app."},
	}
	rSignupAt = rich{
		line{"🔗 Yahan se: %s", "🔗 यहाँ से: %s", "🔗 Here: %s"},
		line{"Link chat mein hai.", "लिंक चैट में है।", "The link is in the chat."},
	}
	rSignedUp = rich{
		line{"Number verify ho gaya ✅", "नंबर वेरिफ़ाई हो गया ✅", "Your number is verified ✅"},
		line{"Number verify ho gaya.", "नंबर वेरिफ़ाई हो गया।", "Your number is verified."},
	}
	rIntro = rich{
		line{"Namaste 🙏 Main Kaya hoon, aapki dukaan ki munim.", "नमस्ते 🙏 मैं काया हूँ, आपकी दुकान की मुनीम।", "Namaste 🙏 I'm Kaya, your shop's munim."},
		line{"Namaste, main Kaya hoon, aapki dukaan ki munim.", "नमस्ते, मैं काया हूँ, आपकी दुकान की मुनीम।", "Namaste, I'm Kaya, your shop's munim."},
	}
	rPitch = rich{
		line{"Udhaar, payment, stock: bas bolke likhwaiye, main likh lungi.\nSetup mein bas 30 second ⏱️", "उधार, पेमेंट, स्टॉक: बस बोलकर लिखवाइए, मैं लिख लूँगी।\nसेटअप में बस 30 सेकंड ⏱️", "Credit, payments, stock: just say it and I'll write it down.\nSetup takes just 30 seconds ⏱️"},
		line{"Udhaar, payment, stock, bas bolke likhwaiye, main likh lungi. Setup mein bas 30 second lagenge.", "उधार, पेमेंट, स्टॉक, बस बोलकर लिखवाइए, मैं लिख लूँगी। सेटअप में बस 30 सेकंड लगेंगे।", "Credit, payments, stock: just say it and I'll write it down. Setup takes just 30 seconds."},
	}
	rAskShop = rich{
		line{"① Aapki dukaan ka naam kya hai?", "① आपकी दुकान का नाम क्या है?", "① What's your shop called?"},
		line{"Aapki dukaan ka naam kya hai?", "आपकी दुकान का नाम क्या है?", "What's your shop called?"},
	}
	rHoldCredit = plain(line{"Pehle dukaan ka naam bata dijiye, phir %s ka %s likh dungi.", "पहले दुकान का नाम बता दीजिए, फिर %s के %s रुपये लिख दूँगी।", "First tell me your shop's name, then I'll write %s's %s."})
	rHoldPaid   = plain(line{"Pehle dukaan ka naam bata dijiye, phir %s ke %s jama kar lungi.", "पहले दुकान का नाम बता दीजिए, फिर %s के %s रुपये जमा कर लूँगी।", "First tell me your shop's name, then I'll record %[2]s paid by %[1]s."})
	rNiceName   = rich{
		line{"%s ✨ bahut pyaara naam hai!", "%s ✨ बहुत प्यारा नाम है!", "%s ✨ what a lovely name!"},
		line{"%s, bahut pyaara naam hai!", "%s, बहुत प्यारा नाम है!", "%s, what a lovely name!"},
	}
	rAskOwner = rich{
		line{"② Aapko kya bulaaun? (jaise Sharma ji)", "② आपको क्या बुलाऊँ? (जैसे शर्मा जी)", "② What should I call you? (like Sharma ji)"},
		line{"Aapko kya bulaaun? Jaise Sharma ji.", "आपको क्या बुलाऊँ? जैसे शर्मा जी।", "What should I call you? Like Sharma ji."},
	}
	rOwnerOK = rich{
		line{"Theek hai %s 🙂", "ठीक है %s 🙂", "Okay %s 🙂"},
		line{"Theek hai %s.", "ठीक है %s।", "Okay %s."},
	}
	rOwnerSkip = rich{
		line{"Koi baat nahi 🙂", "कोई बात नहीं 🙂", "No problem 🙂"},
		line{"Koi baat nahi.", "कोई बात नहीं।", "No problem."},
	}
	rShopHint = rich{
		line{"① Bas dukaan ka naam boliye, jaise: Shree Ganesh Kirana", "① बस दुकान का नाम बोलिए, जैसे: श्री गणेश किराना", "① Just tell me the shop's name, like: Shree Ganesh Kirana"},
		line{"Bas dukaan ka naam boliye, jaise, Shree Ganesh Kirana.", "बस दुकान का नाम बोलिए, जैसे, श्री गणेश किराना।", "Just tell me the shop's name, like Shree Ganesh Kirana."},
	}
	rOwnerHint = rich{
		line{"② Bas itna bataiye ki aapko kya bulaaun, jaise: Sharma ji. Ya 'skip' boliye.", "② बस इतना बताइए कि आपको क्या बुलाऊँ, जैसे: शर्मा जी। या 'skip' बोलिए।", "② Just tell me what to call you, like: Sharma ji. Or say 'skip'."},
		line{"Bas itna bataiye ki aapko kya bulaaun, jaise Sharma ji. Ya skip boliye.", "बस इतना बताइए कि आपको क्या बुलाऊँ, जैसे शर्मा जी। या स्किप बोलिए।", "Just tell me what to call you, like Sharma ji. Or say skip."},
	}
	rAway = rich{
		line{"Chaliye, phir se shuru karte hain 🙂", "चलिए, फिर से शुरू करते हैं 🙂", "Let's start again 🙂"},
		line{"Chaliye, phir se shuru karte hain.", "चलिए, फिर से शुरू करते हैं।", "Let's start again."},
	}
	rShopAgain = rich{
		line{"Theek hai, phir se bataiye 🙂", "ठीक है, फिर से बताइए 🙂", "Okay, tell me again 🙂"},
		line{"Theek hai, phir se bataiye.", "ठीक है, फिर से बताइए।", "Okay, tell me again."},
	}
	lHeldCredit  = line{"%s ke %s", "%s के %s रुपये", "%s's %s"}
	lHeldPaid    = line{"%s ke %s jama", "%s के %s रुपये जमा", "%[2]s paid by %[1]s"}
	lHeldExpired = line{"%s ek din se zyada purane the, isliye nahi likhe. Zaroorat ho to phir se boliye.", "%s एक दिन से ज़्यादा पुराने थे, इसलिए नहीं लिखे। ज़रूरत हो तो फिर से बोलिए।", "%s was more than a day old, so I didn't write it. Say it again if you still need it."}
	rHeldWaiting = rich{
		line{"📝 %s abhi likhne baaki hain.", "📝 %s अभी लिखने बाकी हैं।", "📝 Still to write: %s."},
		line{"%s abhi likhne baaki hain.", "%s अभी लिखने बाकी हैं।", "Still to write: %s."},
	}
	rDropHeld = plain(line{"Theek hai, wo nahi likhungi.", "ठीक है, वो नहीं लिखूँगी।", "Okay, I won't write that."})
	rHeldFull = plain(line{"Setup se pehle %d entry tak rakh sakti hoon. Pehle dukaan ka naam bata dijiye, phir baaki boliye.", "सेटअप से पहले %d एंट्री तक रख सकती हूँ। पहले दुकान का नाम बता दीजिए, फिर बाकी बोलिए।", "I can keep up to %d entries before setup. First tell me your shop's name, then say the rest."})
	rSwitched = rich{
		line{"Theek hai 🙂", "ठीक है 🙂", "Sure 🙂"},
		line{"Theek hai.", "ठीक है।", "Sure."},
	}
	rOkay = rich{
		line{"👍 Theek hai!", "👍 ठीक है!", "👍 Okay!"},
		line{"Theek hai!", "ठीक है!", "Okay!"},
	}
	rOrderAgain = rich{
		line{"Order bhejun? Bhejna ho to 'Haan' boliye.", "ऑर्डर भेजूँ? भेजना हो तो 'हाँ' बोलिए।", "Send the order? Say 'yes' to send it."},
		line{"Order bhejun? Bhejna ho to haan boliye.", "ऑर्डर भेजूँ? भेजना हो तो हाँ बोलिए।", "Send the order? Say yes to send it."},
	}
	rRemindAgain = rich{
		line{"Yaad dilaun? Bhejna ho to 'Haan' boliye.", "याद दिलाऊँ? भेजना हो तो 'हाँ' बोलिए।", "Send reminders? Say 'yes' to send them."},
		line{"Yaad dilaun? Bhejna ho to haan boliye.", "याद दिलाऊँ? भेजना हो तो हाँ बोलिए।", "Send reminders? Say yes to send them."},
	}
	rSaved      = rich{line{"✅ Likh diya!", "✅ लिख दिया!", "✅ Saved!"}, line{}}
	rFirstKhata = rich{
		line{
			"🎉 Aapka pehla khata ban gaya!\nAb aap ye sab bol sakte hain:\n💰 \"%[1]s ne 100 diye\"\n🔍 \"%[1]s ka kitna baaki hai?\"",
			"🎉 आपका पहला खाता बन गया!\nअब आप ये सब बोल सकते हैं:\n💰 \"%[1]s ने 100 दिए\"\n🔍 \"%[1]s का कितना बाकी है?\"",
			"🎉 Your first khata is ready!\nNow you can say things like:\n💰 \"%[1]s paid 100\"\n🔍 \"How much does %[1]s owe?\"",
		},
		line{
			"Aapka pehla khata ban gaya! Ab aap bolke jama likhwa sakte hain, kisi ka baaki pooch sakte hain,",
			"आपका पहला खाता बन गया! अब आप बोलकर जमा लिखवा सकते हैं, किसी का बाकी पूछ सकते हैं,",
			"Your first khata is ready! Now you can record payments and ask anyone's balance by voice,",
		},
	}
	rTipStock = rich{
		line{"📦 \"%s kitna bacha hai?\"", "📦 \"%s कितना बचा है?\"", "📦 \"How much %s is left?\""},
		line{"stock dekh sakte hain,", "स्टॉक देख सकते हैं,", "check stock,"},
	}
	rTipEnd = rich{
		line{
			"↩️ \"Galti ho gayi, hata do\"\n🌙 Roz %s baje aapka hisaab aa jayega.",
			"↩️ \"गलती हो गई, हटा दो\"\n🌙 रोज़ %s बजे आपका हिसाब आ जाएगा।",
			"↩️ \"That's wrong, remove it\"\n🌙 Every day at %s your hisaab comes to you.",
		},
		line{
			"aur galti ho to bas boliye, hata do. Roz %s baje aapka hisaab aa jayega.",
			"और गलती हो तो बस बोलिए, हटा दो। रोज़ %s बजे आपका हिसाब आ जाएगा।",
			"and if something's wrong, just say remove it. Every day at %s your hisaab comes to you.",
		},
	}
	lCardCredit  = line{"Udhaar: %s", "उधार: %s", "Credit: %s"}
	lCardPaid    = line{"Jama: %s", "जमा: %s", "Paid: %s"}
	lCardDue     = line{"Kul baaki: %s", "कुल बाकी: %s", "Total due: %s"}
	lCardAdvance = line{"Advance: %s", "एडवांस: %s", "Advance: %s"}
	rTryEntry    = rich{
		line{"③ Ab ek baar try kijiye. Koi bhi udhaar bolke bhejiye,\njaise: \"Ramesh ne 200 ka udhaar liya\"", "③ अब एक बार ट्राई कीजिए। कोई भी उधार बोलकर भेजिए,\nजैसे: \"रमेश ने 200 का उधार लिया\"", "③ Now give it a try. Send any credit by voice,\nlike: \"Ramesh took 200 on credit\""},
		line{"Ab ek baar try kijiye. Koi bhi udhaar bolke bhejiye, jaise, Ramesh ne 200 ka udhaar liya.", "अब एक बार ट्राई कीजिए। कोई भी उधार बोलकर भेजिए, जैसे, रमेश ने 200 का उधार लिया।", "Now give it a try. Send any credit by voice, like: Ramesh took 200 on credit."},
	}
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

func amountTooBig() line { return lAmountTooBig.f(rupees(limits.Amount)) }

func qtyTooBig() line { return lQtyTooBig.f(limits.Qty) }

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

// timeLeft says a remaining time in days, hours or minutes, rounded up so it never reads zero.
func timeLeft(d time.Duration, days int) line {
	unit := func(n int, hi, hiOne, speak, speakOne, en string) line {
		if n == 1 {
			return line{fmt.Sprintf("1 %s", hiOne), fmt.Sprintf("1 %s", speakOne), fmt.Sprintf("1 %s", en)}
		}
		return line{fmt.Sprintf("%d %s", n, hi), fmt.Sprintf("%d %s", n, speak), fmt.Sprintf("%d %ss", n, en)}
	}
	switch {
	case d >= 24*time.Hour:
		return unit(days, "din", "din", "दिन", "दिन", "day")
	case d >= time.Hour:
		return unit(int(math.Ceil(d.Hours())), "ghante", "ghanta", "घंटे", "घंटा", "hour")
	}
	return unit(max(1, int(math.Ceil(d.Minutes()))), "minute", "minute", "मिनट", "मिनट", "minute")
}

var ist = time.FixedZone("IST", 5*3600+1800)

// summaryClock says when the daily summary goes out: "21:00" is raat 9, रात 9 and 9 pm.
func summaryClock(at string) line {
	t, err := time.Parse("15:04", at)
	if err != nil {
		t = time.Date(0, 1, 1, 21, 0, 0, 0, time.UTC)
	}
	clock := t.Format("3")
	if t.Minute() != 0 {
		clock = t.Format("3:04")
	}
	part := line{"subah", "सुबह", ""}
	switch h := t.Hour(); {
	case h >= 19 || h < 4:
		part = line{"raat", "रात", ""}
	case h >= 16:
		part = line{"shaam", "शाम", ""}
	case h >= 12:
		part = line{"dopahar", "दोपहर", ""}
	}
	return line{part.hi + " " + clock, part.hiSpeak + " " + clock, clock + " " + strings.ToLower(t.Format("PM"))}
}

func shortDate(t time.Time) string {
	return t.In(ist).Format("2 Jan")
}

func kindWord(kind string) line {
	if kind == "payment" {
		return line{"jama", "जमा", "paid"}
	}
	return line{"udhaar", "उधार", "credit"}
}
