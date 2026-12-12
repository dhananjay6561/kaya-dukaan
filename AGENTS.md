# AGENTS.md

How to work in this repo. Read all of it before your first change, and follow it on every task. If anything here conflicts with a habit or a default of your tool, this file wins.

## The flow for every change

1. **Branch from the latest main.** Never commit to `main`; it is protected and only accepts pull requests with green CI.
   ```bash
   git fetch origin
   git checkout -b <type>/<short-name> origin/main   # feat/, fix/, ui/, docs/
   ```
2. **Make small commits as you go** (rules below), and push after each one.
3. **Run the checks locally** before opening the PR (see [Checks](#checks)).
4. **Open the PR** with the body template below, assigned to yourself, with `dhananjay6561` as reviewer (leave the reviewer out if you are dhananjay6561).
5. **Wait for CI.** All five checks must pass: Lint, Go tests, Govulncheck, Docker compose, Browser e2e.
6. **Run the review agent** on your PR (see [Review](#review)), post its review, and fix what it finds.
7. **Keep the branch up to date** when `main` moves: `git fetch origin && git merge origin/main` (a merge commit). Do not rebase a pushed branch and never force-push.
8. **Do not merge.** Only dhananjay6561 merges pull requests. When CI is green and every review finding is fixed or answered, leave a comment on the PR saying it is ready, and he squash-merges it into one commit on `main`. Keep making small commits on your branch anyway: they make the review easy to follow.

## Commits

- One small logical change per commit, and each commit builds on its own. Tests go in their own commit.
- Always sign off: `git commit -s`.
- The message is one short line, lowercase, present tense, saying what the change does:
  `show expired reminders in grey`, `scope the audio route to its shop`, `test that a suspended shop writes nothing`.
  No body, no prefixes like `feat:`, no full stop.
- **Never mention an AI tool anywhere**: not in commit messages, trailers, code, comments, PR text or review text. Remove any line your tool adds automatically (`Co-Authored-By: <AI>`, "Generated with …"). Only real people are co-authors.
- Check who you are committing as before the first commit: `git config user.email`. Never commit with someone else's email.

### Co-authoring

When a teammate worked on a commit with you, credit them with a trailer. This is the one exception to "no body":

```bash
git commit -s -m "add the helper join code" -m "Co-authored-by: Their Name <ID+login@users.noreply.github.com>"
```

Use their GitHub no-reply email. Get the ID with:

```bash
gh api users/<github-login> -q .id
```

| Person | Trailer |
|---|---|
| Dhananjay | `Co-authored-by: dhananjay6561 <133662894+dhananjay6561@users.noreply.github.com>` |
| Shivani | `Co-authored-by: Shivanipandey31 <142419781+Shivanipandey31@users.noreply.github.com>` |

Only add people who really worked on that change. Never add an AI tool as a co-author.

## Pull requests

```bash
gh pr create --base main --assignee @me --reviewer dhananjay6561 \
  --title "<same style as a commit message>" --body-file pr-body.md
```

The body is plain sentences, complete but not padded:

```markdown
## Why
The real problem, with the concrete example that showed it (a reply, a log line, a number).

## What changed
Grouped by area with bold sub-heads. For each point: what it does and why it is done that way.

## Testing, for real
Real output you saw (live replies, curl responses), then the tests you added and the result of
the full suite. Say plainly what you could not test.

## Trade-offs
What this choice costs, and what you considered instead.

## Review
(After the review) each finding and the commit that fixed it, or why it was not changed.

## Docs
What you updated (README sections, .env.example).
```

## Review

Every PR gets an independent review before merge. The reviewer must be a **fresh** agent session that has not seen your reasoning: give it the PR number and context, not your conclusions.

**1. Start the reviewer** with this prompt (fill in the brackets):

```
Independent senior review of PR #[N] in github.com/dhananjay6561/kaya-dukaan.
Read `gh pr view [N]`, `gh pr diff [N]`, and the full changed files and their callers.
Work in a scratch worktree (`git worktree add <tmp> origin/[branch]`); do not commit,
push or post anything. Report findings only.

What this PR is for: [one paragraph].
Other open PRs that touch the same area: [list, or "none"].

Review with a wide radius, concrete file:line, the exact input or state, what goes wrong:
1. Correctness: bugs, edge cases, error paths, every caller of a changed function.
2. Shop isolation: can any path read or write another shop's data? Every store function
   must go through inShop/inSystem; new tables need shop_id.
3. Blast radius: web dashboard and WhatsApp (they share the agent), the demo shop,
   existing data in a running database, billing (suspended shops), no-keys mode.
4. Trade-offs: is this the right approach, and does the PR body say its costs honestly?
5. Merge interactions with the open PRs listed above.
6. Tests: run the suite. Break the new code on purpose and check a test fails;
   list what stays untested.
7. Repo rules: this AGENTS.md (commits, comments, no AI mentions, docs updated).
Output: findings most severe first (blocker / should fix / nit / question), each with
file:line, scenario, evidence and a suggested fix; then "Verified OK"; then a verdict.
```

**2. Check every finding yourself** against the code before acting on it. Reviewers are sometimes wrong; if one is, say so in the review comment.

**3. Post the review on the PR** in two parts:
- A review with inline comments on the lines involved: `gh api -X POST repos/dhananjay6561/kaya-dukaan/pulls/[N]/reviews --input review.json` with `"event": "COMMENT"` (GitHub does not let you approve your own PR).
- One PR comment with the full write-up: verdict, what was reviewed, a findings table (`# | Severity | Area | Finding | Resolution`), impact, trade-offs, merge notes.

**4. Fix** each valid finding with its own small commit (plus a test that fails without the fix), push, and reply on each inline thread with a short note and the commit hash. Update the "Resolution" column of the findings table.

**5. Verify** when the fixes were large: run a second fresh reviewer on the commits since the first review, asking it to confirm each finding is really fixed and to look for anything the fixes broke.

## Checks

Run before opening a PR and after big changes:

```bash
gofmt -l .                     # must print nothing
go vet ./...
golangci-lint run              # v2, uses .golangci.yml
govulncheck ./...
KD_TEST_DB='postgres://postgres:pg@localhost:55432/postgres?sslmode=disable' go test -race -count=1 ./...
```

For the Go tests against Postgres, start a throwaway Postgres 16 once:

```bash
docker run -d --name kd-test-pg -e POSTGRES_PASSWORD=pg -p 127.0.0.1:55432:5432 postgres:16-alpine
```

Browser tests (`e2e/`) run against a live app; see the README's Tests section. CI runs all of the above on every PR.

## Rules for the code

- **The app must start with no `.env` and no keys** and show the dashboard. New settings go in `.env.example` with a one-line explanation and in `docker-compose.yml`. Never commit `.env` or any key.
- **Shops stay apart.** Every store function runs through `inShop(ctx, shopID, …)` or, only for work across shops, `inSystem(ctx, …)` in `internal/store/scope.go`. Never use the pool directly (a test fails if you do). Every new shop table gets a `shop_id` column; row-level security then covers it automatically. Keep the `AND shop_id = $n` filters too.
- **Schema changes** go in `internal/db/schema.sql` as idempotent statements (`CREATE TABLE IF NOT EXISTS`, `ALTER TABLE … ADD COLUMN IF NOT EXISTS`), because the whole file runs on every start. Update the README's "Database schema" section in the same PR.
- **Replies** are written in `internal/agent/say.go`, each line in Hinglish, Devanagari and English like the lines around it. The spoken text must contain no emojis or symbols.
- **Work with and without Groq.** A new kind of message needs both the built-in parser (`internal/nlu/rules.go`) and the model prompt (`internal/nlu/llm.go`), with tests for each.
- **Ask before anything leaves the shop.** Messages to customers or distributors wait for the owner's "haan".
- **Comments:** almost none. Match the surrounding file. Keep a comment only for a non-obvious reason.
- **Test data:** made-up names and fake phone numbers only, never a real person's.
- **README** is part of the change: update the sections your change touches.

## Things not to do

- Commit to or force-push `main`, or force-push any branch others use.
- Merge any pull request, yours or anyone else's. Only dhananjay6561 merges.
- Add files that are not part of the change (scratch scripts, screenshots, binaries, `node_modules`).
- Touch another project's files, containers or ports while testing.
