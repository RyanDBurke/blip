# Blip

A Windows taskbar tray icon (Blip, a French bulldog; art in `assets/icons/24/blip.png`) that shows the state of every Claude Code session: working, needs you, done, or sleeping. Written in Go, for x64 and ARM64 Windows.

## Docs

| File | What it is | In git? |
|---|---|---|
| `docs/plan.md` | The full design and its decisions | **No.** Gitignored; never commit it |
| `docs/phase.md` | Phases 1–11: what was built in what order, with each phase's exit check | **No.** Gitignored; never commit it |
| `docs/architecture.md` | **Repo conventions:** code layout, package rules, dependencies, Windows API usage, style, testing, building | Yes |

Open work (bugs, features and tasks) is in [GitHub issues](https://github.com/RyanDBurke/blip/issues), not in files.

**For repo conventions, look in `docs/architecture.md`.** Read it before writing or reviewing code, and follow it. When a coding decision is made or changed (a new package, a dependency, a convention), update it in the same change.

## Required: keep the docs current

**At the start of every session:** read `docs/architecture.md`, and `docs/phase.md` and `docs/plan.md` if they exist, before doing any work. If the work is for an issue, read it and the issues it links to (`gh issue view <number>`). Never work on `main` directly: each piece of work has its own branch from `main`. Check you're on the right branch before changing anything.

**Update `docs/phase.md`** when a phase's exit check passes (mark it done with the date).

**Update `docs/plan.md`** when a design decision is made or changed. Keep its `Updated:` line current.

Before ending a turn that changed anything, check that the docs reflect it.

## GitHub issues

- **Type:** every issue is a **Bug** (Blip does something wrong), a **Feature** (something new for the people who use Blip) or a **Task** (tests, tidying, docs, checks, release work). Set it with `gh issue create --type`.
- **Size:** one issue is one pull request. Put related work in the same issue.
- **Text:** Markdown with two sections, `## ISSUE` (one or two bullets, a short sentence each) and `## ACCEPTANCE` (a checklist of what must be true when it's done).
- **New work found along the way:** check whether an open issue covers it. If not, draft one and show it to the user. The repo is public, so create, edit or close issues only when the user says so.
- **Never put an exploitable security problem in an issue**, a code comment, a commit or a pull request. See `SECURITY.md`.
- **Working on one:** name it in commit messages (`#34: …`) and put `Fixes #34` in the pull request, so merging closes it. If it only does part of the issue, write `Part of #34`.
- **In code,** put `// Issue #34: <short note>` above code that an open issue affects (a placeholder, a known limit, unfinished work). Don't write bare `TODO` comments. Find them with `git grep -n "Issue #34:"`, and remove them in the change that fixes the issue.
- Don't keep to-dos anywhere else (not in files, not in chat only).

## Rules

- `docs/plan.md`'s **Status** line says whether coding has started. Don't write code until it says so.
- Never commit `docs/plan.md` or `docs/phase.md`.
- Blip's art must stay original: never recreate Clawd (Anthropic's mascot) or other existing characters.
