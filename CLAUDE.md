# Blip

A Windows taskbar tray icon (Blip, a French bulldog; art in `icons/24/blip.png`) that shows the state of every Claude Code session: working, needs you, done, or sleeping. Written in Go, for x64 and ARM64 Windows.

## Docs

| File | What it is | In git? |
|---|---|---|
| `docs/plan.md` | The full design and its decisions | **No.** Gitignored; never commit it |
| `docs/phase.md` | Phases 1–10: what to build in what order, with each phase's to-do IDs and exit check | **No.** Gitignored; never commit it |
| `docs/to-do.md` | The one list of open, shelved and done tasks | Yes |

## Required: keep the docs current

**At the start of every session:** read `docs/to-do.md`, and `docs/phase.md` and `docs/plan.md` if they exist, before doing any work. Work on the current phase; don't skip ahead. Each phase has its own branch, `phase-<3-digit number>-<name>` (e.g. `phase-001-setup-and-skeleton`); the full list is in `docs/phase.md`. Check you're on the right branch before changing anything, and never work on `main` directly.

**Update `docs/phase.md`** when a phase's exit check passes (mark it done with the date), or when tasks move between phases.

**Update `docs/to-do.md` in the same turn, without being asked, whenever:**
- a task is **completed**: tick it, add the date, and move it to Done
- a task is **shelved** or dropped: move it to Shelved with the date and a one-line reason
- a **new task** comes up (from the user, a decision, or something found while working): add it under Open with the next free ID
- a decision changes an existing task: rewrite that task, keeping its ID

**To-do IDs:**
- Every task has a permanent ID like `TODO014`. The next free ID is written at the top of `docs/to-do.md`; use it and bump it.
- Never reuse or renumber an ID. Tasks keep their ID in Shelved and Done.
- In code, put `// TODO###: <short note>` above code that a task affects (a placeholder, a known limit, unfinished work). Use the same ID in commit messages and in `docs/plan.md`.
- To find a task's code: `grep -rn TODO### .`
- When a task is done, remove or update its code comments in the same change.
- Don't write bare `TODO` comments without an ID.

**Update `docs/plan.md`** when a design decision is made or changed. Keep its `Updated:` line current.

Before ending a turn that changed anything, check that both files reflect it. Don't keep to-dos anywhere else (not in code comments, not in chat only).

## Rules

- `docs/plan.md`'s **Status** line says whether coding has started. Don't write code until it says so.
- Commit or push only when the user asks. Never commit `docs/plan.md`.
- The repo is private until the user says to go public.
- Blip's art must stay original: never recreate Clawd (Anthropic's mascot) or other existing characters.
- Ask before anything edits the user's `~/.claude/settings.json`.
- The user is new to Go: keep code plain, and explain Go idioms in comments where they aren't obvious.
