# Blip to-do list

The single list of what's open, shelved and done. `CLAUDE.md` says when and how to update it.

## How IDs work

- Every task has a permanent ID: `TODO` + three digits, e.g. `TODO014`.
- **Next free ID: `TODO041`.** Use it for the next new task, then bump this line.
- IDs are never reused or renumbered. A task keeps its ID when it moves to Shelved or Done.
- Reference IDs in code comments above the relevant code, in commit messages, and in `docs/plan.md`:
  ```go
  // TODO015: replace with the hand-tuned 16×16 art once it exists.
  ```
  Find every reference with `grep -rn TODO015 .`
- When a task is done, remove or update the code comments that point to it.

Format: `- [ ] TODO### task` (open) · `- [x] TODO### task (YYYY-MM-DD)` (done) · shelved items give the date and a reason.

## Open

### Art
- [ ] TODO014 **User:** redraw Blip as a French bulldog at 24×24 (`icons/24/blip.png`): bat ears, a coat that reads on dark and light taskbars, bottom-right corner (8×8) free of the eyes and nose since the dot covers it.
- [ ] TODO015 **User:** make a hand-tuned 16×16 version, `icons/16/blip.png`. Until then the app trims the 24×24 art's empty margin and scales it (plan 4.5).
- [ ] TODO016 Pick the dot's ring color once the coat color is known.
- [ ] TODO017 Decide the `stopped` (Esc) dot: reuse green, or its own color.

### Later, maybe
- [ ] TODO018 Faces per state (working, needs you, done, sleeping) on top of the dot.
- [ ] TODO019 Dot shapes per state as a color-blind aid, if faces aren't added.

### Build (in order; grouped into phases in `docs/phase.md`; don't start until the user says to begin coding)
- [ ] TODO020 Install Go: `winget install GoLang.Go`.
- [ ] TODO021 Step 1: skeleton. Go module, `blip.exe` + `blip-tray.exe`, static tray icon from `icons/24/blip.png`, `build.ps1`.
- [ ] TODO022 Step 2: art. Trim-and-scale the art, add the state dots, preview sheet on dark and light. **Checkpoint:** user approves.
- [ ] TODO023 Step 3: reporter. Fake events per hook type; confirm real hook input fields (TODO031).
- [ ] TODO024 Step 4: tray app. State icons, hover text, titles, sleeping.
- [ ] TODO025 Step 5: edge cases. Esc detection, closed-terminal cleanup, Explorer restart.
- [ ] TODO026 Step 6: clicks. Focus, menus, pinning, Start with Windows.
- [ ] TODO027 Step 7: install and real-world test. **Checkpoint:** tell the user before `install` edits `settings.json`. Time the reporter.
- [ ] TODO028 Step 8: CI workflow (`ci.yml`).
- [ ] TODO029 Step 9: release workflow (`release.yml`); private pre-release; test ARM64 zip on the laptop.
- [ ] TODO030 Step 10: go public (user's call).

### To confirm during the build
- [ ] TODO031 Real hook input fields (`session_id`, `transcript_path`, `cwd`, `hook_event_name`, `notification_type`, `tool_name`).
- [ ] TODO032 Notification fires immediately for permission prompts, not after a delay.
- [ ] TODO033 GitHub Actions minute allowance for the private repo.

### Before going public
- [ ] TODO034 Write `README.md` (install via Releases and winget, `blip install`, uninstall, custom icons).
- [ ] TODO035 Repo settings: require approval for outside contributors' workflows; rulesets for `main` and `v*` tags; `release` environment with the user as reviewer.
- [ ] TODO036 Pick the winget package ID (e.g. `RyanDBurke.Blip`); first winget submission.
- [ ] TODO037 Decide on code signing (antivirus and SmartScreen warnings).
- [ ] TODO038 Add a license.

## Shelved
- TODO013 Showing state with body color, a collar/bandana, an outline, or expression only. Corner dot chosen instead. (2026-12-16)
- TODO012 C# / .NET Native AOT implementation. Go chosen instead; C# was the runner-up. (2026-12-16)
- TODO011 Clawd-like first icon. Replaced with an original dog; Anthropic's mascot must not ship. (2026-12-16)
- TODO010 One-line `irm | iex` installer. User isn't keen; Releases + winget instead. (2026-12-16)

## Done
- [x] TODO040 Decided one branch per phase, named `phase-<3-digit number>-<name>`; created and checked out `phase-001-setup-and-skeleton`. (2026-12-16)
- [x] TODO039 Wrote the phase plan, `docs/phase.md` (gitignored): Phases 1–10 plus an Art track, each with its to-do IDs and exit check. (2026-12-16)
- [x] TODO009 Took in the 24×24 art as `icons/24/blip.png`; decided one 24×24 source is used on all devices and scaled to fit. Removed the old 16×16 draft (identical to the new art's center). (2026-12-16)
- [x] TODO008 Decided how state is shown: a colored dot in the bottom-right corner, added by the app; faces maybe later. (2026-12-16)
- [x] TODO007 Set up the docs system: `CLAUDE.md`, `docs/plan.md` (gitignored), `docs/to-do.md` with IDs. (2026-12-16)
- [x] TODO006 Chose the language: Go. (2026-12-16)
- [x] TODO005 Chose distribution: GitHub Releases + winget, built by GitHub Actions; repo private until ready. (2026-12-16)
- [x] TODO004 Planned open-source safety for Actions (who can trigger releases). (2026-12-16)
- [x] TODO003 Placed the first-draft icon. (2026-12-16)
- [x] TODO002 Checked this PC's facts (x64, 100% scaling, 16 px icons, dark taskbar, Windows Terminal, Claude Code paths, transcript format). (2026-12-15)
- [x] TODO001 Created `C:\Users\Ryan\blip`, git on `main`, private repo RyanDBurke/blip as `origin`. (2026-12-15)
