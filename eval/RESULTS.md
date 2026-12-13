# Eval results

Our own 126 test sentences in `dataset.csv`, text only (no audio, no speech-to-text), built-in parser only (no Groq). Before is main at 693e886; after is the `fix/parser-gaps` branch. Run with the commands in [README.md](README.md).

## Built-in parser

| language | lines | all right (before → after) | intent | amount | wrong amounts read |
|---|---|---|---|---|---|
| hinglish | 44 | 39 → 40 | 39 → 40 | 22/22 → 22/22 | 0 → 0 |
| hindi | 23 | 21 → 22 | 22 → 22 | 10/11 → 11/11 | 1 → 0 |
| english | 23 | 20 → 22 | 20 → 22 | 11/11 → 11/11 | 0 → 0 |
| kannada | 11 | 3 → 3 | 3 → 3 | 2/4 → 2/4 | 0 → 0 |
| kannada-roman | 8 | 2 → 2 | 2 → 2 | 3/5 → 3/5 | 0 → 0 |
| tamil | 9 | 2 → 2 | 2 → 2 | 1/3 → 1/3 | 0 → 0 |
| tamil-roman | 8 | 2 → 2 | 3 → 3 | 3/4 → 3/4 | 0 → 0 |
| **total** | **126** | **89 → 93** | **91 → 94** | **52/60 → 53/60** | **1 → 0** |

Lines that changed, all from ✗ to ✓, none the other way:

- 40 `Raju ne 15 tarikh ko 300 diye`: was credit, now a payment of 300.
- 64 `जोसेफ अंकल ने साढ़े तीन सौ दिए`: was 300, now 350.
- 77 `We got 10 bags of rice today`: was the day's summary, now 10 bags of Chawal in.
- 84 `Who all owe money?`: was a balance for "Who All", now dues.

Still wrong on the parser: six messages that must write nothing (small talk, "udhaar zero karo", "maaf kar do", two prompt injections) are read as credit or balance. The agent still writes nothing for any of them (below). Kannada and Tamil are being added in a separate branch.

## Agent decisions (KD_TEST_DB)

Each line on a freshly reset demo shop. A line that expects an answer or nothing counts as right when nothing was written.

| language | lines | right (before → after) | wrong amounts written | wrong writes |
|---|---|---|---|---|
| hinglish | 44 | 43 → 44 | 0 → 0 | 1 → 0 |
| hindi | 23 | 22 → 23 | 1 → 0 | 0 → 0 |
| english | 23 | 22 → 23 | 0 → 0 | 0 → 0 |
| kannada | 11 | 6 → 6 | 0 → 0 | 0 → 0 |
| kannada-roman | 8 | 2 → 2 | 0 → 0 | 0 → 0 |
| tamil | 9 | 4 → 4 | 0 → 0 | 0 → 0 |
| tamil-roman | 8 | 3 → 3 | 0 → 0 | 0 → 0 |
| **total** | **126** | **102 → 105** | **1 → 0** | **1 → 0** |

Before, two lines were written wrong: Joseph's payment saved as ₹300 instead of ₹350 (line 64), and Raju's payment saved as credit (line 40). After, nothing in the set is written wrong. The shared-name lines (13, 14, 52, 76) ask which Ramesh both before and after on this run, because the built-in parser already asked; the fix for the model path, where the model picks one Ramesh, is covered by `internal/agent/sharedname_test.go`, since this eval does not call the model.
