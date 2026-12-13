"use strict";

// Sign in with WhatsApp: the number gets a code, the owner sends "KAYA <code>" to Kaya from that
// phone, and this page signs in as soon as Kaya has it. Or, when the server can send email, with a
// 6-digit code sent to an email address.

const T = {
  hi: {
    tag: "आप बोलिए,\nकाया लिखेगी।",
    perk1: "उधार, पेमेंट, स्टॉक: बस बोलकर लिखवाइए",
    perk2: "WhatsApp पर भी, ऐप पर भी, एक ही खाता",
    perk3: "रोज़ रात 9 बजे पूरा हिसाब",
    title: "लॉगिन या नई दुकान खोलिए",
    sub: "अपना WhatsApp नंबर डालिए। पहले से दुकान है तो लॉगिन होगा, नहीं तो नई दुकान बन जाएगी।",
    phoneLabel: "WhatsApp नंबर",
    send: "आगे बढ़िए",
    free: "जो WhatsApp आप रोज़ चलाते हैं, उसी से लॉगिन।",
    waitTitle: "अब काया को कोड भेजिए",
    waitSub: "नीचे का बटन दबाइए, WhatsApp खुलेगा और मैसेज लिखा मिलेगा। बस Send दबाइए।",
    openWa: "WhatsApp पर भेजिए",
    scan: "लैपटॉप पर हैं? फ़ोन से ये QR स्कैन कीजिए।",
    orSend: "या खुद भेजिए",
    toKaya: "इस नंबर पर",
    waiting: "कोड का इंतज़ार",
    again: "नया कोड लीजिए",
    doneTitle: "लॉगिन हो गया ✅",
    newTitle: "आपकी दुकान बन गई 🎉",
    newSub: "काया ने WhatsApp पर आपकी दुकान का नाम पूछा है। वहाँ जवाब दीजिए, 30 सेकंड में सेटअप हो जाएगा।",
    openShop: "दुकान खोलिए",
    doneSub: "आपकी दुकान खुल रही है…",
    badPhone: "10 अंकों का मोबाइल नंबर डालिए, जैसे 98123 45678।",
    tooMany: "बहुत सारे कोड माँगे गए। थोड़ी देर बाद कोशिश कीजिए।",
    waOff: "काया का WhatsApp अभी जुड़ा नहीं है। थोड़ी देर बाद कोशिश कीजिए।",
    expired: "कोड का समय खत्म हो गया। नया कोड लीजिए।",
    failed: "कुछ गड़बड़ हुई। फिर से कोशिश कीजिए।",
    left: (m, s) => `${m}:${String(s).padStart(2, "0")} बाकी`,
    or: "या",
    useEmail: "ईमेल से शुरू करें",
    emailTitle: "ईमेल से लॉगिन या नई दुकान",
    emailSub: "अपना ईमेल डालिए, हम 6 अंकों का कोड भेजेंगे। पहले से दुकान है तो लॉगिन होगा, नहीं तो नई दुकान बन जाएगी।",
    emailLabel: "ईमेल",
    sendCode: "कोड भेजिए",
    useWa: "WhatsApp से करें",
    codeTitle: "ईमेल में कोड देखिए",
    codeSub: "6 अंकों का कोड यहाँ भेजा है:",
    codeLabel: "कोड",
    verify: "लॉगिन कीजिए",
    spam: "ईमेल नहीं मिला? Spam फ़ोल्डर भी चेक करें।",
    resend: "नया कोड भेजिए",
    resendIn: (s) => `नया कोड ${s} सेकंड में`,
    changeEmail: "दूसरा ईमेल डालिए",
    sentAgain: "नया कोड भेज दिया।",
    newSubEmail: "डैशबोर्ड पर काया आपकी दुकान का नाम पूछेगी। बोलकर या लिखकर जवाब दीजिए, 30 सेकंड में सेटअप हो जाएगा।",
    badEmail: "सही ईमेल डालिए, जैसे ramesh@example.com।",
    codeShort: "ईमेल में आया 6 अंकों का कोड डालिए।",
    badCode: (n) => `कोड गलत है। ${n} कोशिश बाकी।`,
    locked: "बहुत बार गलत कोड डाला गया। नया कोड लीजिए।",
    codeExpired: "ये कोड पुराना हो गया या इस्तेमाल हो चुका। नया कोड लीजिए।",
    mailFailed: "ईमेल नहीं जा सका। एक मिनट बाद फिर कोशिश कीजिए।",
    emailOff: "ईमेल से लॉगिन अभी चालू नहीं है। WhatsApp से कीजिए।",
  },
  en: {
    tag: "You speak.\nKaya writes.",
    perk1: "Credit, payments, stock: just say it",
    perk2: "One khata on WhatsApp, the app and the web",
    perk3: "Your day's summary every night at 9",
    title: "Sign in or open your shop",
    sub: "Enter your WhatsApp number. Already on Kaya? You'll sign in. New? Your shop is made in the same step.",
    phoneLabel: "WhatsApp number",
    send: "Continue",
    free: "Sign in with the WhatsApp you already use.",
    waitTitle: "Now send the code to Kaya",
    waitSub: "Tap the button: WhatsApp opens with the message ready. Just press Send.",
    openWa: "Send on WhatsApp",
    scan: "On a laptop? Scan this with your phone.",
    orSend: "Or send",
    toKaya: "to",
    waiting: "Waiting for the code",
    again: "Get a new code",
    doneTitle: "Signed in ✅",
    newTitle: "Your shop is ready 🎉",
    newSub: "Kaya just asked your shop's name on WhatsApp. Answer there; setup takes 30 seconds.",
    openShop: "Open my shop",
    doneSub: "Opening your shop…",
    badPhone: "Enter a 10-digit mobile number, like 98123 45678.",
    tooMany: "Too many codes asked for. Please try again later.",
    waOff: "Kaya's WhatsApp isn't connected right now. Please try again soon.",
    expired: "The code expired. Get a new one.",
    failed: "Something went wrong. Please try again.",
    left: (m, s) => `${m}:${String(s).padStart(2, "0")} left`,
    or: "or",
    useEmail: "Start with email",
    emailTitle: "Sign in or open your shop with email",
    emailSub: "Enter your email and we'll send a 6-digit code. Already on Kaya? You'll sign in. New? Your shop is made in the same step.",
    emailLabel: "Email",
    sendCode: "Send code",
    useWa: "Use WhatsApp instead",
    codeTitle: "Check your email",
    codeSub: "We sent a 6-digit code to",
    codeLabel: "Code",
    verify: "Sign in",
    spam: "Can't find it? Check your Spam folder too.",
    resend: "Send a new code",
    resendIn: (s) => `New code in ${s}s`,
    changeEmail: "Use a different email",
    sentAgain: "A new code is on its way.",
    newSubEmail: "Kaya will ask your shop's name on the dashboard. Answer by voice or typing; setup takes 30 seconds.",
    badEmail: "Enter a valid email, like ramesh@example.com.",
    codeShort: "Enter the 6-digit code from the email.",
    badCode: (n) => `That code is wrong. ${n} ${n === 1 ? "try" : "tries"} left.`,
    locked: "Too many wrong codes. Get a new one.",
    codeExpired: "This code has expired or was already used. Get a new one.",
    mailFailed: "The email couldn't be sent. Try again in a minute.",
    emailOff: "Email sign-in isn't available right now. Use WhatsApp.",
  },
  kn: {
    tag: "ನೀವು ಹೇಳಿ,\nಕಾಯಾ ಬರೆಯುತ್ತಾಳೆ.",
    perk1: "ಸಾಲ, ಪಾವತಿ, ಸ್ಟಾಕ್: ಹೇಳಿದರೆ ಸಾಕು",
    perk2: "WhatsApp, ಆ್ಯಪ್, ವೆಬ್: ಎಲ್ಲೆಡೆ ಒಂದೇ ಖಾತೆ",
    perk3: "ಪ್ರತಿ ರಾತ್ರಿ 9 ಗಂಟೆಗೆ ದಿನದ ಲೆಕ್ಕ",
    title: "ಲಾಗಿನ್ ಆಗಿ ಅಥವಾ ಹೊಸ ಅಂಗಡಿ ತೆರೆಯಿರಿ",
    sub: "ನಿಮ್ಮ WhatsApp ನಂಬರ್ ಹಾಕಿ. ಈಗಾಗಲೇ ಅಂಗಡಿ ಇದ್ದರೆ ಲಾಗಿನ್ ಆಗುತ್ತೀರಿ, ಇಲ್ಲದಿದ್ದರೆ ಹೊಸ ಅಂಗಡಿ ಆಗುತ್ತದೆ.",
    phoneLabel: "WhatsApp ನಂಬರ್",
    send: "ಮುಂದುವರಿಸಿ",
    free: "ನೀವು ದಿನಾ ಬಳಸುವ WhatsApp ನಿಂದಲೇ ಲಾಗಿನ್.",
    waitTitle: "ಈಗ ಕಾಯಾಗೆ ಕೋಡ್ ಕಳುಹಿಸಿ",
    waitSub: "ಕೆಳಗಿನ ಬಟನ್ ಒತ್ತಿ: WhatsApp ತೆರೆದು ಮೆಸೇಜ್ ಸಿದ್ಧವಾಗಿರುತ್ತದೆ. Send ಒತ್ತಿದರೆ ಸಾಕು.",
    openWa: "WhatsApp ನಲ್ಲಿ ಕಳುಹಿಸಿ",
    scan: "ಲ್ಯಾಪ್‌ಟಾಪ್‌ನಲ್ಲಿದ್ದೀರಾ? ಫೋನ್‌ನಿಂದ ಈ QR ಸ್ಕ್ಯಾನ್ ಮಾಡಿ.",
    orSend: "ಅಥವಾ ನೀವೇ ಕಳುಹಿಸಿ",
    toKaya: "ಈ ನಂಬರ್‌ಗೆ",
    waiting: "ಕೋಡ್‌ಗಾಗಿ ಕಾಯುತ್ತಿದ್ದೇವೆ",
    again: "ಹೊಸ ಕೋಡ್ ಪಡೆಯಿರಿ",
    doneTitle: "ಲಾಗಿನ್ ಆಯಿತು ✅",
    newTitle: "ನಿಮ್ಮ ಅಂಗಡಿ ಸಿದ್ಧ 🎉",
    newSub: "ಕಾಯಾ WhatsApp ನಲ್ಲಿ ನಿಮ್ಮ ಅಂಗಡಿಯ ಹೆಸರು ಕೇಳಿದ್ದಾಳೆ. ಅಲ್ಲಿ ಉತ್ತರಿಸಿ, 30 ಸೆಕೆಂಡಿನಲ್ಲಿ ಸೆಟಪ್ ಮುಗಿಯುತ್ತದೆ.",
    openShop: "ಅಂಗಡಿ ತೆರೆಯಿರಿ",
    doneSub: "ನಿಮ್ಮ ಅಂಗಡಿ ತೆರೆಯುತ್ತಿದೆ…",
    badPhone: "10 ಅಂಕಿಯ ಮೊಬೈಲ್ ನಂಬರ್ ಹಾಕಿ, ಉದಾ: 98123 45678.",
    tooMany: "ತುಂಬಾ ಕೋಡ್‌ಗಳನ್ನು ಕೇಳಲಾಗಿದೆ. ಸ್ವಲ್ಪ ಸಮಯದ ನಂತರ ಪ್ರಯತ್ನಿಸಿ.",
    waOff: "ಕಾಯಾದ WhatsApp ಈಗ ಸಂಪರ್ಕದಲ್ಲಿಲ್ಲ. ಸ್ವಲ್ಪ ಸಮಯದ ನಂತರ ಪ್ರಯತ್ನಿಸಿ.",
    expired: "ಕೋಡ್‌ನ ಸಮಯ ಮುಗಿದಿದೆ. ಹೊಸ ಕೋಡ್ ಪಡೆಯಿರಿ.",
    failed: "ಏನೋ ತಪ್ಪಾಯಿತು. ಮತ್ತೆ ಪ್ರಯತ್ನಿಸಿ.",
    left: (m, s) => `${m}:${String(s).padStart(2, "0")} ಉಳಿದಿದೆ`,
    or: "ಅಥವಾ",
    useEmail: "ಇಮೇಲ್ ಮೂಲಕ ಶುರು ಮಾಡಿ",
    emailTitle: "ಇಮೇಲ್ ಮೂಲಕ ಲಾಗಿನ್ ಅಥವಾ ಹೊಸ ಅಂಗಡಿ",
    emailSub: "ನಿಮ್ಮ ಇಮೇಲ್ ಹಾಕಿ, ನಾವು 6 ಅಂಕಿಯ ಕೋಡ್ ಕಳುಹಿಸುತ್ತೇವೆ. ಈಗಾಗಲೇ ಅಂಗಡಿ ಇದ್ದರೆ ಲಾಗಿನ್ ಆಗುತ್ತೀರಿ, ಇಲ್ಲದಿದ್ದರೆ ಹೊಸ ಅಂಗಡಿ ಆಗುತ್ತದೆ.",
    emailLabel: "ಇಮೇಲ್",
    sendCode: "ಕೋಡ್ ಕಳುಹಿಸಿ",
    useWa: "WhatsApp ಮೂಲಕ ಮಾಡಿ",
    codeTitle: "ನಿಮ್ಮ ಇಮೇಲ್ ನೋಡಿ",
    codeSub: "6 ಅಂಕಿಯ ಕೋಡ್ ಇಲ್ಲಿಗೆ ಕಳುಹಿಸಲಾಗಿದೆ:",
    codeLabel: "ಕೋಡ್",
    verify: "ಲಾಗಿನ್ ಆಗಿ",
    spam: "ಇಮೇಲ್ ಸಿಗಲಿಲ್ಲವೇ? Spam ಫೋಲ್ಡರ್ ಕೂಡ ನೋಡಿ.",
    resend: "ಹೊಸ ಕೋಡ್ ಕಳುಹಿಸಿ",
    resendIn: (s) => `${s} ಸೆಕೆಂಡಿನಲ್ಲಿ ಹೊಸ ಕೋಡ್`,
    changeEmail: "ಬೇರೆ ಇಮೇಲ್ ಹಾಕಿ",
    sentAgain: "ಹೊಸ ಕೋಡ್ ಕಳುಹಿಸಲಾಗಿದೆ.",
    newSubEmail: "ಡ್ಯಾಶ್‌ಬೋರ್ಡ್‌ನಲ್ಲಿ ಕಾಯಾ ನಿಮ್ಮ ಅಂಗಡಿಯ ಹೆಸರು ಕೇಳುತ್ತಾಳೆ. ಮಾತನಾಡಿ ಅಥವಾ ಟೈಪ್ ಮಾಡಿ ಉತ್ತರಿಸಿ, 30 ಸೆಕೆಂಡಿನಲ್ಲಿ ಸೆಟಪ್ ಮುಗಿಯುತ್ತದೆ.",
    badEmail: "ಸರಿಯಾದ ಇಮೇಲ್ ಹಾಕಿ, ಉದಾ: ramesh@example.com.",
    codeShort: "ಇಮೇಲ್‌ನಲ್ಲಿ ಬಂದ 6 ಅಂಕಿಯ ಕೋಡ್ ಹಾಕಿ.",
    badCode: (n) => `ಕೋಡ್ ತಪ್ಪಾಗಿದೆ. ಇನ್ನೂ ${n} ಪ್ರಯತ್ನ ಉಳಿದಿದೆ.`,
    locked: "ತುಂಬಾ ಬಾರಿ ತಪ್ಪು ಕೋಡ್ ಹಾಕಲಾಗಿದೆ. ಹೊಸ ಕೋಡ್ ಪಡೆಯಿರಿ.",
    codeExpired: "ಈ ಕೋಡ್‌ನ ಸಮಯ ಮುಗಿದಿದೆ ಅಥವಾ ಈಗಾಗಲೇ ಬಳಸಲಾಗಿದೆ. ಹೊಸ ಕೋಡ್ ಪಡೆಯಿರಿ.",
    mailFailed: "ಇಮೇಲ್ ಕಳುಹಿಸಲು ಆಗಲಿಲ್ಲ. ಒಂದು ನಿಮಿಷದ ನಂತರ ಪ್ರಯತ್ನಿಸಿ.",
    emailOff: "ಇಮೇಲ್ ಲಾಗಿನ್ ಈಗ ಲಭ್ಯವಿಲ್ಲ. WhatsApp ಬಳಸಿ.",
  },
  ta: {
    tag: "சொல்லுங்கள்,\nகாயா எழுதுவாள்.",
    perk1: "கடன், வரவு, சரக்கு: சொன்னாலே போதும்",
    perk2: "WhatsApp, ஆப், இணையம்: எங்கும் ஒரே கணக்கு",
    perk3: "தினமும் இரவு 9 மணிக்கு அன்றைய கணக்கு",
    title: "உள்நுழையுங்கள் அல்லது புதிய கடையைத் திறங்கள்",
    sub: "உங்கள் WhatsApp எண்ணை உள்ளிடுங்கள். ஏற்கனவே கடை இருந்தால் உள்நுழைவீர்கள், இல்லையெனில் புதிய கடை உருவாகும்.",
    phoneLabel: "WhatsApp எண்",
    send: "தொடரவும்",
    free: "நீங்கள் தினமும் பயன்படுத்தும் WhatsApp மூலமே உள்நுழைவு.",
    waitTitle: "இப்போது காயாவுக்குக் குறியீட்டை அனுப்புங்கள்",
    waitSub: "கீழே உள்ள பட்டனை அழுத்துங்கள்: செய்தி தயாராக WhatsApp திறக்கும். Send அழுத்தினால் போதும்.",
    openWa: "WhatsApp-ல் அனுப்புங்கள்",
    scan: "லேப்டாப்பில் இருக்கிறீர்களா? போனில் இந்த QR-ஐ ஸ்கேன் செய்யுங்கள்.",
    orSend: "அல்லது நீங்களே அனுப்புங்கள்",
    toKaya: "இந்த எண்ணுக்கு",
    waiting: "குறியீட்டுக்காகக் காத்திருக்கிறோம்",
    again: "புதிய குறியீடு பெறுங்கள்",
    doneTitle: "உள்நுழைந்துவிட்டீர்கள் ✅",
    newTitle: "உங்கள் கடை தயார் 🎉",
    newSub: "காயா WhatsApp-ல் உங்கள் கடையின் பெயரைக் கேட்டிருக்கிறாள். அங்கே பதில் சொல்லுங்கள், 30 வினாடிகளில் அமைப்பு முடியும்.",
    openShop: "கடையைத் திறங்கள்",
    doneSub: "உங்கள் கடை திறக்கிறது…",
    badPhone: "10 இலக்க மொபைல் எண்ணை உள்ளிடுங்கள், எ.கா. 98123 45678.",
    tooMany: "பல குறியீடுகள் கேட்கப்பட்டன. சிறிது நேரம் கழித்து முயலுங்கள்.",
    waOff: "காயாவின் WhatsApp இப்போது இணைக்கப்படவில்லை. சிறிது நேரம் கழித்து முயலுங்கள்.",
    expired: "குறியீட்டின் நேரம் முடிந்தது. புதிய குறியீடு பெறுங்கள்.",
    failed: "ஏதோ தவறு நடந்தது. மீண்டும் முயலுங்கள்.",
    left: (m, s) => `${m}:${String(s).padStart(2, "0")} மீதம்`,
    or: "அல்லது",
    useEmail: "மின்னஞ்சல் மூலம் தொடங்குங்கள்",
    emailTitle: "மின்னஞ்சல் மூலம் உள்நுழைவு அல்லது புதிய கடை",
    emailSub: "உங்கள் மின்னஞ்சலை உள்ளிடுங்கள், 6 இலக்கக் குறியீட்டை அனுப்புவோம். ஏற்கனவே கடை இருந்தால் உள்நுழைவீர்கள், இல்லையெனில் புதிய கடை உருவாகும்.",
    emailLabel: "மின்னஞ்சல்",
    sendCode: "குறியீட்டை அனுப்புங்கள்",
    useWa: "WhatsApp மூலம் செய்யுங்கள்",
    codeTitle: "உங்கள் மின்னஞ்சலைப் பாருங்கள்",
    codeSub: "6 இலக்கக் குறியீடு இங்கே அனுப்பப்பட்டது:",
    codeLabel: "குறியீடு",
    verify: "உள்நுழையுங்கள்",
    spam: "கிடைக்கவில்லையா? Spam கோப்புறையையும் பாருங்கள்.",
    resend: "புதிய குறியீடு அனுப்புங்கள்",
    resendIn: (s) => `${s} வினாடிகளில் புதிய குறியீடு`,
    changeEmail: "வேறு மின்னஞ்சலை உள்ளிடுங்கள்",
    sentAgain: "புதிய குறியீடு அனுப்பப்பட்டது.",
    newSubEmail: "டாஷ்போர்டில் காயா உங்கள் கடையின் பெயரைக் கேட்பாள். பேசி அல்லது தட்டச்சு செய்து பதில் சொல்லுங்கள், 30 வினாடிகளில் அமைப்பு முடியும்.",
    badEmail: "சரியான மின்னஞ்சலை உள்ளிடுங்கள், எ.கா. ramesh@example.com.",
    codeShort: "மின்னஞ்சலில் வந்த 6 இலக்கக் குறியீட்டை உள்ளிடுங்கள்.",
    badCode: (n) => `குறியீடு தவறு. இன்னும் ${n} முயற்சிகள் உள்ளன.`,
    locked: "பலமுறை தவறான குறியீடு. புதிய குறியீடு பெறுங்கள்.",
    codeExpired: "இந்தக் குறியீட்டின் நேரம் முடிந்தது அல்லது ஏற்கனவே பயன்படுத்தப்பட்டது. புதிய குறியீடு பெறுங்கள்.",
    mailFailed: "மின்னஞ்சல் அனுப்ப முடியவில்லை. ஒரு நிமிடம் கழித்து முயலுங்கள்.",
    emailOff: "மின்னஞ்சல் உள்நுழைவு இப்போது இல்லை. WhatsApp பயன்படுத்துங்கள்.",
  },
};

const $ = (q) => document.querySelector(q);
const saved = (() => { try { return localStorage.getItem("kd.signinLang"); } catch { return null; } })();
const browserLang = (navigator.language || "").toLowerCase().slice(0, 2);
let lang = T[saved] ? saved : T[browserLang] ? browserLang : "hi";
let token = null, expires = 0, pollTimer = null, tickTimer = null;
let email = "", resendAt = 0, resendTimer = null;

function setLang(l) {
  lang = l;
  try { localStorage.setItem("kd.signinLang", l); } catch {}
  document.documentElement.lang = l;
  document.querySelectorAll("[data-t]").forEach((el) => { el.textContent = T[l][el.dataset.t]; });
  document.querySelectorAll("#langs button").forEach((b) => b.setAttribute("aria-checked", String(b.dataset.lang === l)));
  tick();
  resendTick();
}

function show(step) {
  for (const id of ["stepPhone", "stepWait", "stepDone", "stepEmail", "stepCode"]) $("#" + id).hidden = id !== step;
}

function showErr(el, key, ...args) {
  const v = T[lang][key] || T[lang].failed;
  el.textContent = typeof v === "function" ? v(...args) : v;
  el.hidden = false;
}

// digits keeps what was typed as a 10-digit Indian mobile, or "" when it is not one.
function digits(v) {
  let d = v.replace(/\D/g, "");
  if (d.length === 12 && d.startsWith("91")) d = d.slice(2);
  if (d.length === 11 && d.startsWith("0")) d = d.slice(1);
  return /^[6-9]\d{9}$/.test(d) ? d : "";
}

async function post(path, body) {
  const res = await fetch(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
  let data = null;
  try { data = await res.json(); } catch {}
  return { ok: res.ok, status: res.status, data: data || {} };
}

async function start(e) {
  e?.preventDefault();
  const err = $("#phoneErr");
  err.hidden = true;
  const phone = digits($("#phone").value);
  if (!phone) return showErr(err, "badPhone");
  $("#sendBtn").disabled = true;
  try {
    const r = await post("/api/auth/whatsapp/start", { phone, lang });
    if (!r.ok) {
      return showErr(err, { bad_phone: "badPhone", too_many: "tooMany", whatsapp_off: "waOff" }[r.data.error]);
    }
    token = r.data.token;
    expires = new Date(r.data.expires_at).getTime();
    $("#waLink").href = r.data.wa_link;
    $("#msg").textContent = r.data.message;
    $("#kaya").textContent = "+" + r.data.kaya_number;
    if (r.data.wa_qr) {
      $("#qr").src = r.data.wa_qr;
      $("#qrBox").hidden = false;
    }
    $("#waitErr").hidden = true;
    show("stepWait");
    clearInterval(tickTimer);
    tickTimer = setInterval(tick, 1000);
    tick();
    poll();
  } catch {
    showErr(err, "failed");
  } finally {
    $("#sendBtn").disabled = false;
  }
}

function tick() {
  if (!token) return;
  const ms = Math.max(0, expires - Date.now());
  $("#left").textContent = T[lang].left(Math.floor(ms / 60000), Math.floor(ms / 1000) % 60);
}

async function poll() {
  clearTimeout(pollTimer);
  if (!token) return;
  try {
    const r = await post("/api/auth/whatsapp/status", { token, client: "web", device: deviceName() });
    if (r.ok && r.data.status === "verified" && !r.data.signed_in) {
      // Verified, but this page got no session (another tab took it): don't pretend it worked.
      stop();
      return showErr($("#waitErr"), "failed");
    }
    if (r.ok && r.data.status === "verified") {
      stop();
      return signedIn(r.data.new, "newSub");
    }
    if (r.ok && r.data.status === "expired") {
      stop();
      return showErr($("#waitErr"), "expired");
    }
  } catch {}
  pollTimer = setTimeout(poll, document.hidden ? 4000 : 2000);
}

function stop() {
  clearTimeout(pollTimer);
  clearInterval(tickTimer);
  token = null;
}

function signedIn(isNew, sub) {
  try { localStorage.setItem("kd.signedIn", "1"); } catch {}
  show("stepDone");
  if (isNew) {
    // A new shop still needs its name, so say where Kaya asks before opening the dashboard.
    $("#stepDone h1").textContent = T[lang].newTitle;
    $("#stepDone .sub").textContent = T[lang][sub];
    $("#openShop").hidden = false;
    return;
  }
  setTimeout(() => location.replace("/"), 700);
}

const emailErrors = { bad_email: "badEmail", too_many: "tooMany", email_off: "emailOff", mail_failed: "mailFailed" };

async function sendEmail(e) {
  e?.preventDefault();
  const again = !e;
  const err = again ? $("#codeErr") : $("#emailErr");
  err.hidden = true;
  $("#codeNote").hidden = true;
  const typed = again ? email : $("#email").value.trim();
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(typed)) return showErr(err, "badEmail");
  const btn = again ? $("#resendBtn") : $("#emailBtn");
  btn.disabled = true;
  try {
    const r = await post("/api/auth/email/start", { email: typed, lang });
    if (!r.ok) return showErr(err, emailErrors[r.data.error]);
    email = r.data.email || typed;
    $("#emailShown").textContent = email;
    resendAt = Date.now() + (r.data.resend_after || 60) * 1000;
    clearInterval(resendTimer);
    resendTimer = setInterval(resendTick, 1000);
    $("#code").value = "";
    $("#codeErr").hidden = true;
    if (again) {
      $("#codeNote").textContent = T[lang].sentAgain;
      $("#codeNote").hidden = false;
    }
    show("stepCode");
    $("#code").focus();
  } catch {
    showErr(err, "failed");
  } finally {
    btn.disabled = false;
    resendTick();
  }
}

function resendTick() {
  const btn = $("#resendBtn");
  const s = Math.ceil((resendAt - Date.now()) / 1000);
  btn.disabled = s > 0;
  btn.textContent = s > 0 ? T[lang].resendIn(s) : T[lang].resend;
  if (s <= 0) clearInterval(resendTimer);
}

async function verifyEmail(e) {
  e?.preventDefault();
  const err = $("#codeErr");
  err.hidden = true;
  $("#codeNote").hidden = true;
  const code = $("#code").value.replace(/\D/g, "");
  if (code.length !== 6) return showErr(err, "codeShort");
  $("#codeBtn").disabled = true;
  try {
    const r = await post("/api/auth/email/verify", { email, code, client: "web", device: deviceName(), lang });
    if (r.ok && r.data.signed_in) {
      clearInterval(resendTimer);
      return signedIn(r.data.new, "newSubEmail");
    }
    $("#code").value = "";
    $("#code").focus();
    const key = { bad_code: r.data.tries_left ? "badCode" : "codeShort", locked: "locked", expired: "codeExpired", ...emailErrors }[r.data.error];
    showErr(err, key, r.data.tries_left);
  } catch {
    showErr(err, "failed");
  } finally {
    $("#codeBtn").disabled = false;
  }
}

function deviceName() {
  const ua = navigator.userAgent;
  const browser = /Edg\//.test(ua) ? "Edge" : /Chrome\//.test(ua) ? "Chrome" : /Firefox\//.test(ua) ? "Firefox" : /Safari\//.test(ua) ? "Safari" : "Browser";
  const os = /Android/.test(ua) ? "Android" : /iPhone|iPad/.test(ua) ? "iPhone" : /Mac OS X/.test(ua) ? "Mac" : /Windows/.test(ua) ? "Windows" : /Linux/.test(ua) ? "Linux" : "";
  return os ? `${browser} on ${os}` : browser;
}

$("#phoneForm").addEventListener("submit", start);
$("#openShop").addEventListener("click", () => location.replace("/"));
$("#againBtn").addEventListener("click", () => { stop(); show("stepPhone"); $("#phone").focus(); });
$("#langs").addEventListener("click", (e) => { const b = e.target.closest("[data-lang]"); if (b) setLang(b.dataset.lang); });
document.addEventListener("visibilitychange", () => { if (!document.hidden && token) poll(); });
$("#emailLink").addEventListener("click", () => { show("stepEmail"); $("#emailErr").hidden = true; $("#email").focus(); });
$("#backToWa").addEventListener("click", () => { show("stepPhone"); $("#phone").focus(); });
$("#changeEmail").addEventListener("click", () => { show("stepEmail"); $("#email").value = email; $("#email").focus(); });
$("#emailForm").addEventListener("submit", sendEmail);
$("#codeForm").addEventListener("submit", verifyEmail);
$("#resendBtn").addEventListener("click", () => sendEmail());
$("#code").addEventListener("input", (e) => {
  const d = e.target.value.replace(/\D/g, "").slice(0, 6);
  if (e.target.value !== d) e.target.value = d;
  if (d.length === 6 && !$("#codeBtn").disabled) verifyEmail();
});
// Email is the second way in, offered only when the server can send it.
fetch("/api/config").then((r) => r.json()).then((c) => { $("#emailWay").hidden = !c.email; }).catch(() => {});

// Already signed in: straight to the shop.
if ((() => { try { return localStorage.getItem("kd.signedIn"); } catch { return null; } })()) {
  fetch("/api/me").then((r) => { if (r.ok) location.replace("/"); }).catch(() => {});
}
setLang(lang);
$("#phone").focus();
