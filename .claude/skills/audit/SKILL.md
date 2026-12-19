---
name: audit
description: Audit Blip's Go code against its quality bar and keep docs/audit.md and the AUDIT_#### code comments in step. Use for /audit, "run the audit", "flag new issues", or "close fixed audit entries". Records issues only; never fixes them.
argument-hint: "[flag | close [AUDIT_####]]"
---

# Audit

Finds issues in this codebase and tracks them in `docs/audit.md`. **The output is a list, not fixes.** While this skill runs, change nothing in production code or tests except adding or removing `AUDIT_####` comments.

| Run | Does |
|---|---|
| `/audit` | **Close**, then **Flag** |
| `/audit close` | Only checks whether Open entries have been fixed |
| `/audit close AUDIT_0001` | The same, for that entry alone (`0001` or `1` works too; several IDs are fine) |
| `/audit flag` | Only looks for new issues |

## The bar

- **Safe:** no security issues, data races, unchecked errors, panics on untrusted input, leaked goroutines or resources, or unsafe concurrency.
- **Architecturally sound:** clear package boundaries, no import cycles or layering violations, small interfaces defined by the consumer, no global mutable state, dependencies injected rather than hard-wired.
- **Efficient:** no needless allocations in hot paths, N+1 calls, unbounded growth, missing context cancellation, or misuse of locks and channels.
- **Readable:** idiomatic Go (Effective Go, Go Code Review Comments), clear names, small focused functions, no dead code, nothing clever for its own sake.
- **Well tested:** flag tests that assert nothing meaningful, cover only the happy path, test the mock instead of the behavior, rely on sleeps or timing, are flaky, or are copies where a table belongs. Flag important untested paths too.
- **Well documented:** a proper godoc comment on every exported identifier, a package doc on every package, and *why* explained where the logic isn't obvious.

`docs/architecture.md` is part of the bar: breaking one of its rules is a finding, and so is a rule there that no longer matches the code.

## Before either mode

1. Read `docs/architecture.md`, `docs/to-do.md` and `docs/audit.md`. To close given IDs, only those entries in `docs/audit.md` and the tasks that name them in `docs/to-do.md`.
2. Check the branch: never work on `main`. If you're on it, make `audit/<name>` from the latest `main`.
3. Run `git status`. Leave changes that aren't yours alone, and keep them out of your commits.

## Close mode

For every entry whose Status is **Open**, or only the IDs given (`/audit close AUDIT_0001`). With IDs, don't read the code for any other entry or change its Status. If an ID doesn't exist or isn't Open, say so and stop there for that ID; never fall back to checking them all.

1. Read the code at its comment (`git grep -n "AUDIT_0001:"`). Line numbers in the entry may have drifted; the comment is what counts.
2. Decide from evidence, not from the commit message: the code no longer has the problem, and where the entry says how it was reproduced, that no longer reproduces it.
3. Then:
   - **Fixed and committed:** set Status to `Resolved (<short sha>, <YYYY-MM-DD>)` in the section *and* the summary table, and delete its code comments. The SHA is the commit that fixed it (`git log -L`, `git log -S` or `git blame`), not the one that closes the entry; the date is that commit's.
   - **Fixed but not committed:** leave it Open and say so.
   - **Partly fixed:** leave it Open, trim Location(s) and the comments to what's left, and note what changed under Problem.
   - **Still there, comment in place:** nothing to do, except correcting its line numbers.
   - **Still there, comment gone:** put the comment back and call it out in the report. A missing comment never means fixed.
4. **Won't Fix** is the user's decision, never yours. When they decide it, record their reason and delete the comments.

Never delete or reword a closed entry. If a resolved issue comes back, give it a new ID that mentions the old one.

## Flag mode

### 1. Run the tools

They don't depend on each other: run them at the same time.

```
gofmt -l assets cmd internal tools
go vet ./...
go tool staticcheck ./...
go tool staticcheck -checks all ./...          # extra style checks; judge each one
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
go run golang.org/x/tools/cmd/deadcode@latest -test ./...
go test -count=1 -cover ./...
go test -race ./...
```

- `-race` needs cgo and a C compiler, and doesn't exist for Windows on ARM64. Where it can't run, **say in the report that it didn't run**; don't count it as passing. Look for races by reading instead: list every goroutine and what it shares.
- `deadcode` misses exported fields, constants and methods only tests use. `git grep` for those.

### 2. Read every package

All of `cmd`, `internal`, `assets` and `tools`, whole files, tests included, plus `build.ps1` and `.github/workflows`. Not only the entry points, and not only what the tools point at. For each package ask:

- Where does input come from (hook JSON, history files, `settings.json`, the registry, environment variables, other programs' windows), and what if it's empty, huge, malformed, missing or hostile?
- What if two copies run at once, or the process dies halfway?
- What's started and never stopped, opened and never closed, cached and never dropped?
- Which error is dropped, and what would the user see?
- What runs on every hook event, every refresh, or on the tray's own thread?
- Would the test still pass if the code under test were broken?

### 3. Prove it

Reproduce a suspected bug before flagging it. Put throwaway tests in the scratchpad and add them with `go test -overlay <file.json>`, so the repo isn't touched; fuzz on a copy (a crash writes files next to the package). Don't touch the maintainer's real setup: no real `settings.json`, registry keys or running tray. Put what you saw under Problem. If something can't be reproduced, say **Not reproduced** and why.

Drop suspicions that don't hold up. Grade by what really happens, not by the worst wording.

### 4. Keep exploitable issues private

This repo is public: whatever is committed and pushed, anyone can read, and so are branch names and commit messages. So before writing anything up, ask of each finding: **could someone use this to harm a Blip user?** For example: run code, gain access they don't have, read or leak private data, or change or delete files, starting from something they control (a cloned repo, a file name, a web page, another account on the PC).

If yes, or if you're not sure:

1. Tell the user, in the report only, with the evidence. Put nothing about it in `docs/audit.md`, code comments, `docs/to-do.md`, commits, branches, issues or pull requests. Don't reserve an ID or hint at a gap.
2. Suggest tracking it in a private GitHub security advisory (the repo's **Security** tab) and fixing it in the advisory's private fork. Creating one is the user's decision.
3. Once the fix is released, add it as a normal entry with Status `Resolved`, and no code comment.

Hardening with no known way to use it, and bugs that only someone who already controls the user's account could trigger, go in `docs/audit.md` like the rest.

### 5. Write it up

- **Already known?** Skip anything that's in `docs/audit.md`, or an open task in `docs/to-do.md` (mention the `TODO_####` if a new entry touches on it).
- **Group repeats:** one entry for a repeated issue, listing every location. Many in one file can be one location with a count.
- **A judgment call** (architectural direction, API shape, whether something is intentional, a disputed severity) isn't a finding yet. Collect these and ask the user **in one batch**; flag them once they've answered.

## `docs/audit.md`

A summary table (`ID | Severity | Category | Title | Status`), then one section per entry, both in ID order:

```
### AUDIT_0001: <short title>
- **Status:** Open | Resolved (<sha>, <date>) | Won't Fix (<reason>)
- **Severity:** Critical | High | Medium | Low
- **Category:** Security | Correctness | Architecture | Performance | Readability | Testing | Documentation
- **Location(s):** `path/to/file.go:123`, ...
- **Problem:** what's wrong and why it matters
- **Suggested fix:** concrete recommendation
```

| Severity | Means |
|---|---|
| Critical | Exploitable, causes data loss, or crashes in production |
| High | A real bug or serious design flaw |
| Medium | Tech debt that will hurt us |
| Low | Polish |

If likelihood moves a bug away from the level its effect suggests, say so in the entry.

**IDs** are zero-padded, sequential and global. The next one is always the highest existing ID + 1. Never reuse or renumber one; closed entries stay as history.

## Code comments

One at **every** location of every Open entry, and nowhere else:

```go
// AUDIT_0001: <one-line summary> (see docs/audit.md)
```

- It goes directly above the line it's about. Line numbers in Location(s) point at that line, not at the comment.
- For a declaration with a doc comment, put it above the doc comment with a blank line between, so it doesn't become part of the godoc.
- Other files use their own comment marks: `# AUDIT_0001: ...` in PowerShell and YAML, `<!-- AUDIT_0001: ... -->` in Markdown.
- Add or remove whole lines only. Afterward `gofmt -l` must print nothing and `git diff` must show nothing but comment lines.

## Check

Run this before committing, and fix or report whatever it prints:

```
bash .claude/skills/audit/check.sh
```

It greps for the comments and fails if an Open entry has no comment, a comment has no Open entry, a location has no comment above it, an ID is duplicated or skipped, or the table and the sections disagree. Then run `go vet ./...` and `go test ./...` again: comments must not have broken anything. It always checks every entry, also after closing just one: it takes a moment, and removing comments moves the line numbers of other entries in the same file. Correct those.

## Commit

Separate commits, in this order, and only those with changes: this skill, `docs/audit.md`, the code comments. Don't push or open a pull request unless asked.

`docs/to-do.md` is the general list of bugs to fix and features to add; `docs/audit.md` only holds what this skill finds. An audit entry becomes a task there when the user decides to fix it, with both IDs named in each place.

## Report

Short:

1. Closed, still open, and comments that had gone missing (close mode).
2. New entries by severity and by category.
3. The top 5 to look at first, one line each.
4. Anything exploitable, kept out of the repo (Flag mode, step 4). Say plainly if there was nothing.
5. Anything that couldn't be run or reproduced.
6. Questions for the user, numbered.
