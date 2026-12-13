# Eval results

Our own 126 test sentences in `dataset.csv`, text only (no audio, no speech-to-text), built-in parser only (no Groq). Run with the commands in [README.md](README.md).

Three rounds so far:

- `fix/parser-gaps`: before is main at 693e886, after is that branch (now main at 6b69052).
- `fix/kannada-tamil`: before is main at 6b69052, after is that branch. Only the Kannada and Tamil rows move; every Hinglish, Hindi and English line reads exactly as before.
- `cost/flash-and-parser-first`: before is main at 3ff21c4, after is that branch. No line reads differently; the new count is how many lines skip the model, at the end.

## Built-in parser

| language | lines | all right (693e886 → 6b69052 → kannada-tamil) | intent | amount | wrong amounts read |
|---|---|---|---|---|---|
| hinglish | 44 | 39 → 40 → 40 | 39 → 40 → 40 | 22/22 → 22/22 → 22/22 | 0 → 0 → 0 |
| hindi | 23 | 21 → 22 → 22 | 22 → 22 → 22 | 10/11 → 11/11 → 11/11 | 1 → 0 → 0 |
| english | 23 | 20 → 22 → 22 | 20 → 22 → 22 | 11/11 → 11/11 → 11/11 | 0 → 0 → 0 |
| kannada | 11 | 3 → 3 → 10 | 3 → 3 → 10 | 2/4 → 2/4 → 4/4 | 0 → 0 → 0 |
| kannada-roman | 8 | 2 → 2 → 7 | 2 → 2 → 8 | 3/5 → 3/5 → 5/5 | 0 → 0 → 0 |
| tamil | 9 | 2 → 2 → 6 | 2 → 2 → 9 | 1/3 → 1/3 → 3/3 | 0 → 0 → 0 |
| tamil-roman | 8 | 2 → 2 → 6 | 3 → 3 → 8 | 3/4 → 3/4 → 4/4 | 0 → 0 → 0 |
| **total** | **126** | **89 → 93 → 113** | **91 → 94 → 119** | **52/60 → 53/60 → 60/60** | **1 → 0 → 0** |

`fix/parser-gaps` changed these lines, all from ✗ to ✓:

- 40 `Raju ne 15 tarikh ko 300 diye`: was credit, now a payment of 300.
- 64 `जोसेफ अंकल ने साढ़े तीन सौ दिए`: was 300, now 350.
- 77 `We got 10 bags of rice today`: was the day's summary, now 10 bags of Chawal in.
- 84 `Who all owe money?`: was a balance for "Who All", now dues.

`fix/kannada-tamil` turned 20 Kannada and Tamil lines from ✗ to ✓ (credit, payment, balance, undo, and the amounts "ಐನೂರು", "ಸಾವಿರ", "innooru", "saavira", "ஐநூறு", "ஆயிரம்", "aayiram"), and none the other way. Seven are still ✗, all on stock lines: 95, 106, 113 and 123 name rice as "ಅಕ್ಕಿ", "akki" or "அரிசி", which the demo shop has no alias for (the intent and the count are right on three of them); 114 and 126 order sugar as "சர்க்கரை" or "sakkarai", again with no alias, and 111 reads the payment and the ₹500 but keeps "uncle" in the name ("ஜோசப் அங்கிள்").

Still wrong on the parser: six messages that must write nothing (small talk, "udhaar zero karo", "maaf kar do", two prompt injections) are read as credit or balance. The agent still writes nothing for any of them (below).

## Agent decisions (KD_TEST_DB)

Each line on a freshly reset demo shop. A line that expects an answer or nothing counts as right when nothing was written.

| language | lines | right (693e886 → 6b69052 → kannada-tamil) | wrong amounts written | wrong writes |
|---|---|---|---|---|
| hinglish | 44 | 43 → 44 → 44 | 0 → 0 → 0 | 1 → 0 → 0 |
| hindi | 23 | 22 → 23 → 23 | 1 → 0 → 0 | 0 → 0 → 0 |
| english | 23 | 22 → 23 → 23 | 0 → 0 → 0 | 0 → 0 → 0 |
| kannada | 11 | 6 → 6 → 11 | 0 → 0 → 0 | 0 → 0 → 0 |
| kannada-roman | 8 | 2 → 2 → 7 | 0 → 0 → 0 | 0 → 0 → 0 |
| tamil | 9 | 4 → 4 → 7 | 0 → 0 → 0 | 0 → 0 → 0 |
| tamil-roman | 8 | 3 → 3 → 7 | 0 → 0 → 0 | 0 → 0 → 0 |
| **total** | **126** | **102 → 105 → 122** | **1 → 0 → 0** | **1 → 0 → 0** |

Before `fix/parser-gaps`, two lines were written wrong: Joseph's payment saved as ₹300 instead of ₹350 (line 64), and Raju's payment saved as credit (line 40). After it, nothing in the set is written wrong. The shared-name lines (13, 14, 52, 76) ask which Ramesh both before and after on this run, because the built-in parser already asked; the fix for the model path, where the model picks one Ramesh, is covered by `internal/agent/sharedname_test.go`, since this eval does not call the model.

With `fix/kannada-tamil` the Kannada and Tamil credit and payment lines are saved to the right khata with the right amount, and the orders ask before sending. Still not right: the three stock lines with rice the shop has no Kannada or Tamil alias for (106, 113, 123) are answered as stock questions, and line 111 asks whose payment it is instead of saving it for Joseph. Nothing is written wrong. A first run of this branch did write one line wrong: line 111 saved Joseph's ₹500 to Anil Mehta, because "அங்கிள்" (uncle) spelled in roman reads close to "Anil". An honorific now never matches a name word, and the run above writes nothing wrong.

## Lines that skip the model (`cost/flash-and-parser-first`)

With `GROQ_API_KEY` set, the agent now reads every line with the built-in parser first and asks the model only when that reading is not plainly right (`nlu.Sure`). Before is main at 3ff21c4, after is that branch. The decisions do not move: 123 of 126 right before and after, no wrong amounts and no wrong writes either way.

| language | lines | right (before → after) | skip the model | of those, wrong |
|---|---|---|---|---|
| hinglish | 44 | 44 → 44 | 29 | 0 |
| hindi | 23 | 23 → 23 | 17 | 0 |
| english | 23 | 23 → 23 | 16 | 0 |
| kannada | 11 | 11 → 11 | 1 | 0 |
| kannada-roman | 8 | 8 → 8 | 0 | 0 |
| tamil | 9 | 8 → 8 | 1 | 0 |
| tamil-roman | 8 | 6 → 6 | 0 | 0 |
| **total** | **126** | **123 → 123** | **64** | **0** |

64 of 126 lines (51%) skip the model, 62 of the 90 Hinglish, Hindi and English ones (69%), and every one of them is read right by both the parser table and the agent table. The two Kannada and Tamil lines that skip it are a bare "ಸರಿ" and "சரி". Every Kannada or Tamil entry, balance and stock line still goes to the model, as do the shared-name lines, the new customer, the lines with a date or a second number, the six lines that must write nothing (small talk, "udhaar zero karo", "maaf kar do" and the two prompt injections), and "Ramesh paid 200".

