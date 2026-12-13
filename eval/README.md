# Parser eval

`dataset.csv` is 126 test sentences we wrote ourselves, in Hinglish, Hindi, English, Kannada and Tamil (script and Roman), each with what Kaya should read from it: the intent, the customer, the amount, the product and quantity, and what she should do (save, ask, answer). Every name in it is made up; the customers and products are the demo shop's. Text only, no audio.

Run it:

```bash
go test -tags accuracy -count=1 -v ./eval
```

That runs the built-in parser over every line with the demo shop's customers, products and distributors, and prints one row per line (✓ or ✗, with what was read and what was expected) and a summary by language: lines fully right, intent right, amount right, and wrong amounts read (an amount that is not the one said, or any amount for an entry that said none).

With a test database it also sends every line to the agent, on a freshly reset demo shop, and scores what it did: saved an entry, moved stock, asked a question, or only replied. Its summary counts wrong amounts written and wrong writes (an entry saved where Kaya should have asked, or to the wrong customer or as the wrong kind):

```bash
KD_TEST_DB='postgres://postgres:pg@localhost:55432/postgres?sslmode=disable' go test -tags accuracy -count=1 -v ./eval
```

The eval never fails; it reports. It only builds with the `accuracy` tag, so `go test ./...` and CI skip it. The latest numbers are in [RESULTS.md](RESULTS.md).
