# Blip

A Windows taskbar tray icon (Blip, a French bulldog; art in `assets/icons/24/blip.png`) that shows the state of every Claude Code session: working, needs you, done, or sleeping. Written in Go, for x64 and ARM64 Windows.

## Docs

| File | What it is | In git? |
|---|---|---|
| `docs/plan.md` | The full design and its decisions | **No.** Gitignored; never commit it |
| `docs/phase.md` | Phases 1–11: what to build in what order, with each phase's to-do IDs and exit check | **No.** Gitignored; never commit it |
| `docs/architecture.md` | **Repo conventions:** code layout, package rules, dependencies, Windows API usage, style, testing, building | Yes |
| `docs/to-do.md` | The one list of open, shelved, obsolete and done tasks | Yes |

**For repo conventions, look in `docs/architecture.md`.** Read it before writing or reviewing code, and follow it. When a coding decision is made or changed (a new package, a dependency, a convention), update it in the same change.

## Required: keep the docs current

**At the start of every session:** read `docs/to-do.md` and `docs/architecture.md`, and `docs/phase.md` and `docs/plan.md` if they exist, before doing any work. Work on the current phase; don't skip ahead. Each phase has its own branch, `phase-<3-digit number>-<name>` (e.g. `phase-001-setup-and-skeleton`); the full list is in `docs/phase.md`. Check you're on the right branch before changing anything, and never work on `main` directly.

**Update `docs/phase.md`** when a phase's exit check passes (mark it done with the date), or when tasks move between phases.

**Update `docs/to-do.md` in the same turn, without being asked, whenever:**
- a task is **completed**: tick it, add the date, and move it to Done
- a task is **shelved** (paused, may come back): move it to Shelved with the date and a one-line reason
- a task is **obsolete** (no longer relevant, or overtaken by events): move it to Obsolete with the date and a one-line reason
- a **new task** comes up (from the user, a decision, or something found while working): add it under Open with the next free ID
- a decision changes an existing task: rewrite that task, keeping its ID

**To-do IDs:**
- Every task has a permanent ID like `TODO_0014`. The next free ID is written at the top of `docs/to-do.md`; use it and bump it. IDs are `TODO_` plus 4 digits, zero-padded (`TODO_0060`, `TODO_0100`, `TODO_0999`). Commits from before this change use the earlier style (`TODO060`): search git history for both.
- Never reuse or renumber an ID. Tasks keep their ID in Shelved, Obsolete and Done.
- In code, put `// TODO_####: <short note>` above code that a task affects (a placeholder, a known limit, unfinished work). Use the same ID in commit messages and in `docs/plan.md`.
- To find a task's code: `grep -rn TODO_#### .`
- When a task is done, remove or update its code comments in the same change.
- Don't write bare `TODO` comments without an ID.

**Update `docs/plan.md`** when a design decision is made or changed. Keep its `Updated:` line current.

Before ending a turn that changed anything, check that the docs reflect it. Don't keep to-dos anywhere else (not in code comments, not in chat only).

## Rules

- `docs/plan.md`'s **Status** line says whether coding has started. Don't write code until it says so.
- Never commit `docs/plan.md` or `docs/phase.md`.
- Blip's art must stay original: never recreate Clawd (Anthropic's mascot) or other existing characters.
