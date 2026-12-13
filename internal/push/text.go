package push

import "strconv"

// Kind is what a notification is about. Its words never name a customer or an amount: a phone's lock
// screen shows them to anyone who picks it up, so they only say that something is waiting in Kaya.
type Kind int

const (
	// Summary is the 9 pm summary, ready in the app.
	Summary Kind = iota
	// SummaryOverdue is the summary on a day some customers have owed for 14 days.
	SummaryOverdue
	// HelperEntry tells the owner a helper wrote in the khata.
	HelperEntry
)

type words struct{ title, body string }

var texts = map[Kind]map[string]words{
	Summary: {
		"hi": {"📒 आज का हिसाब", "आज का हिसाब तैयार है। देखने के लिए खोलिए।"},
		"en": {"📒 Today's summary", "Today's summary is ready. Open Kaya to see it."},
		"kn": {"📒 ಇಂದಿನ ಲೆಕ್ಕ", "ಇಂದಿನ ಲೆಕ್ಕ ಸಿದ್ಧವಾಗಿದೆ. ನೋಡಲು ತೆರೆಯಿರಿ."},
		"ta": {"📒 இன்றைய கணக்கு", "இன்றைய கணக்கு தயார். பார்க்கத் திறக்கவும்."},
	},
	SummaryOverdue: {
		"hi": {"📒 आज का हिसाब", "आज का हिसाब तैयार है। ⏰ कुछ ग्राहकों का उधार 14 दिन से बाकी है।"},
		"en": {"📒 Today's summary", "Today's summary is ready. ⏰ Some customers have owed for over 14 days."},
		"kn": {"📒 ಇಂದಿನ ಲೆಕ್ಕ", "ಇಂದಿನ ಲೆಕ್ಕ ಸಿದ್ಧವಾಗಿದೆ. ⏰ ಕೆಲವು ಗ್ರಾಹಕರ ಸಾಲ 14 ದಿನಗಳಿಂದ ಬಾಕಿ ಇದೆ."},
		"ta": {"📒 இன்றைய கணக்கு", "இன்றைய கணக்கு தயார். ⏰ சில வாடிக்கையாளர்களின் கடன் 14 நாட்களாக நிலுவையில் உள்ளது."},
	},
	HelperEntry: {
		"hi": {"✍️ नई एंट्री", "आपके हेल्पर ने खाते में एक एंट्री लिखी है।"},
		"en": {"✍️ New entry", "Your helper added an entry to the khata."},
		"kn": {"✍️ ಹೊಸ ನಮೂದು", "ನಿಮ್ಮ ಸಹಾಯಕರು ಖಾತೆಗೆ ಒಂದು ನಮೂದು ಸೇರಿಸಿದ್ದಾರೆ."},
		"ta": {"✍️ புதிய பதிவு", "உங்கள் உதவியாளர் கணக்கில் ஒரு பதிவைச் சேர்த்துள்ளார்."},
	},
}

// message is kind in the shop's language, Hindi for any other, for one phone. channel and data
// match what the app reads; shop_id lets a phone signed in to several shops open the right one, and
// the tag is per shop so one shop's notification never replaces another's.
func message(kind Kind, shopID int64, lang, token string) Message {
	w, ok := texts[kind][lang]
	if !ok {
		w = texts[kind]["hi"]
	}
	shop := strconv.FormatInt(shopID, 10)
	m := Message{Token: token, Title: w.title, Body: w.body, Channel: "summary", Tag: "summary-" + shop, Data: map[string]string{"screen": "home", "kind": "summary", "shop_id": shop}}
	if kind == HelperEntry {
		m.Channel, m.Tag, m.Data["kind"] = "entries", "entry-"+shop, "entry"
	}
	return m
}
