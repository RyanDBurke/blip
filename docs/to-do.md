# Blip to-do list

The single list of what's open, shelved and done. `CLAUDE.md` says when and how to update it.

## How IDs work

- Every task has a permanent ID: `TODO` + three digits, e.g. `TODO014`.
- **Next free ID: `TODO060`.** Use it for the next new task, then bump this line.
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
- [ ] TODO014 **User:** redraw Blip as a French bulldog at 24×24 (`assets/icons/24/blip.png`): bat ears, a coat that reads on dark and light taskbars, bottom-right corner (8×8) free of the eyes and nose since the dot covers it. Also redraw the README's outlined version, `assets/icons/24/blip-outline.png` (1 px white outline). Afterwards, regenerate the program icon and the README's pictures (`tools/appicon`, TODO044).
- [ ] TODO015 **User:** make a hand-tuned 16×16 version, `assets/icons/16/blip.png`. Until then the app trims the 24×24 art's empty margin and scales it (plan 4.5).
- [ ] TODO016 Pick the dot's final ring color once the coat color is known. Light ring (`#F5F5F5`) is the current choice (user, 2026-12-16); dark ring stays in the preview sheet for comparison. Afterwards, regenerate the README's pictures (`tools/appicon`).

### Later, maybe
- [ ] TODO018 Faces per state (working, needs you, done, sleeping) on top of the dot.
- [ ] TODO019 Dot shapes per state as a color-blind aid, if faces aren't added.

### Build (in order; grouped into phases in `docs/phase.md`; don't start until the user says to begin coding)
- [ ] TODO050 One Blip per Claude Code session instead of one Blip for all of them: a tray icon for each session (added on SessionStart, removed on SessionEnd), each with its own dot and hover text, and a click opening that session (TODO049). Open questions: Windows puts every new icon in the `^` overflow, and its show-on-taskbar setting is stored per icon, so pinning each new one needs a fixed set of icon IDs or GUIDs to reuse; whether to keep an overall Blip too; a cap on how many icons to show. **Decided 2026-12-16:** keep one Blip for now; revisit after the real-world test in Phase 7.
- [ ] TODO052 Clicking a session in a Windows Terminal window with several tabs should switch to that session's tab, not just bring the window forward (found in the Phase 7 real test, 2026-12-16). Windows Terminal has no API mapping a process to a tab; `wt focus-tab` needs a tab number. Likely approach: UI Automation (COM, no cgo): list the window's tab items and select the one whose name matches the session title (Claude Code sets the tab title to it, e.g. `◑ [blip]`). Ambiguous when two tabs share a title. Phase: after Phase 7, before release, or later; user's call.
- [ ] TODO053 Check for an `Interrupt` hook event: a summary of the hooks docs (2026-12-16) mentions one that fires when Esc ends a turn, but the name wasn't found in Claude Code 2.1.348. If a later version has it, hook it for an instant "stopped" and keep the history-file check as a fallback. Don't add an event name Claude Code doesn't know: it may reject the settings file.
- [ ] TODO054 Check that Start with Windows survives a sign-out/sign-in: tick it in Blip's menu, sign out and back in, and Blip should be in the tray before any Claude Code session starts. (Moved from Phase 6, then out of Phase 7 at the user's request, 2026-12-16; the registry entry itself is tested.)
- [ ] TODO056 Test the ARM64 release zip on the ARM64 laptop (`C:\Users\ryanb`): from a terminal, `blip install` from the unzipped folder; `blip-tray.exe` shows ARM64 in Task Manager; sharp 24 px icon at 150%; every state with real sessions (working, needs you, done, stopped, sleeping), clicks and menu. Moved out of Phase 9 at the user's request (2026-12-17); now Phase 10, before going public. Use the latest release's zip.
- [ ] TODO030 Step 10: go public (user's call).

### Before going public
- [ ] TODO059 Install by double-clicking `blip.exe` (user, 2026-12-17). **Built 2026-12-17** (user OK'd it), unit-tested, and the double-click detection checked with a hidden console; **left:** the user's real double-click test from an unzipped release. Design: started with no arguments from Explorer (its own console window), `blip.exe` runs `install` and waits for Enter before closing; from a terminal it still prints usage. `install` copies both exes to `%LOCALAPPDATA%\Blip` (stopping a running tray first) and points the hooks there, so the unzipped folder can be deleted; except when run from winget's package folder, where winget owns the files and upgrades them. The README already describes this flow.
- [ ] TODO034 Write `README.md` (install via Releases and winget, `blip install`, uninstall, custom icons). Say plainly that `blip install` runs in a terminal: double-clicking `blip.exe` just flashes a console and does nothing (found in the x64 release check, 2026-12-17). **Written 2026-12-17**; revised with the user's 10 suggestions (picture and badges at the top, separate install sections, no custom icons or known limits, "How it works / Privacy", "For developers"). The install steps depend on TODO059. When TODO036 lands, replace the winget section's "Coming soon".
- [ ] TODO035 Repo settings: require approval for outside contributors' workflows; rulesets for `main` and `v*` tags; `release` environment with the user as reviewer, and add `environment: release` to `release.yml`'s release job (GitHub Free can't use environments on a private repo, so it waits until public; found 2026-12-17).
- [ ] TODO036 winget: first submission to `winget-pkgs`, later updates from `release.yml`. **Decided 2026-12-17:** ID `RyanDBurke.Blip` (winget IDs must be `Publisher.Package`), moniker `blip` so `winget install blip` works. An unrelated Microsoft Store app "Blip: Send Files in a Click" also matches `blip`, so winget may ask users to choose; `winget install RyanDBurke.Blip` always works.

### Later
- [ ] TODO058 A custom-icon workflow in Blip's UI, instead of copying PNGs into `%LOCALAPPDATA%\Blip\icons\` by hand: e.g. right-click → **Change icon…** opens a file picker, checks the PNG, copies it in, and reloads the icon without a restart (plus **Reset to Blip**). Then replace the menu's **Open icons folder**. Kept out of the README until then (user, 2026-12-17).
- [ ] TODO057 Code-sign the exes one day, to remove SmartScreen's "Windows protected your PC" warning and lower antivirus flags. Options: Azure Trusted Signing (monthly fee, identity check, signs in `release.yml`) or a bought certificate. (User, 2026-12-17.) Watch for Defender detections of `blip-tray`, which attaches to other processes' consoles to find terminal windows (`win.ConsoleWindowOf`); a throwaway unsigned test program doing that was flagged (2026-12-16).

## Shelved
- TODO013 Showing state with body color, a collar/bandana, an outline, or expression only. Corner dot chosen instead. (2026-12-16)
- TODO012 C# / .NET Native AOT implementation. Go chosen instead; C# was the runner-up. (2026-12-16)
- TODO011 Clawd-like first icon. Replaced with an original dog; Anthropic's mascot must not ship. (2026-12-16)
- TODO010 One-line `irm | iex` installer. User isn't keen; Releases + winget instead. (2026-12-16)

## Done
- [x] TODO044 Program icon in both exes for x64 and ARM64: `tools/appicon` makes a 16–256 px `.ico` from the art (nearest-neighbor, no dot), `go-winres` v0.3.3 (run with `go run`, not in `go.mod`) turns it into committed `.syso` files in `cmd/*/`. Icon only: no version info or description (Windows shows a description only with a version, which would go stale), no manifest. Checked: icon extracted from the built exe is sharp. Rerun after art changes. (2026-12-17)
- [x] TODO045 Log file: `internal/logfile` appends errors to `%LOCALAPPDATA%\Blip\blip.log` (time, program and version, message; moves to `blip.log.1` at 1 MiB). `blip hook` logs `Handle` errors and panics, still silent and exit 0 (tested with broken events). `blip-tray` logs startup failures (the message box names the log), unreadable custom icons, failed focus and Start with Windows, and panics on its main thread. (2026-12-17)
- [x] TODO038 Added the MIT `LICENSE`, copyright "RyanDBurke". (2026-12-17)
- [x] TODO037 Decided on code signing: ship unsigned for now; the README explains the SmartScreen warning. Signing later is TODO057. (2026-12-17)
- [x] TODO029 Phase 9 releases: `release.yml` on `v*` tags reuses `ci.yml`, checks the tag is on `main`, zips each processor's exes as `Blip-<version>-<arch>.zip` with `SHA256SUMS.txt`, and creates the release (`v0.*` = pre-release). `v0.1.0` released as a private pre-release; checksums verified; x64 zip tested on a separate laptop (TODO055). The ARM64 laptop test moved to TODO056. (2026-12-17)
- [x] TODO055 Checked the released x64 zip (v0.1.0) on a separate x64 laptop, a clean first install (planned for this PC; the user used another machine instead, which also tests a fresh install): `blip install` from the unzipped folder worked, and Blip appeared next to `^` on first run. Lesson: double-clicking `blip.exe` only prints usage and closes; install must be run from a terminal (README, TODO034). (2026-12-17)
- [x] TODO028 Phase 8 CI: `.github/workflows/ci.yml` on push and pull request to `main`; one Windows job checks, tests and builds x64 and ARM64 (7-day artifacts). Read-only token, SHA-pinned actions. First run green on PR #1 in 2m47s. (2026-12-17)
- [x] TODO042 CI fails on unformatted code (`gofmt -l`) and runs `go vet` and `staticcheck` (v0.8.2, a `go.mod` tool); `build.ps1` runs the same checks. (2026-12-17)
- [x] TODO033 Checked Actions billing (`gh api users/RyanDBurke/settings/billing/usage`): GitHub Free plan; every Actions charge so far was fully covered by the included allowance ($0 net), including 47 Windows minutes in Nov 2026; December so far: 2 Linux minutes. Windows minutes are billed at $0.010 vs Linux $0.006, so they use the allowance faster. One CI run is one Windows job (a few minutes), so normal use fits easily. Recheck if CI runs get long or frequent. (2026-12-17)
- [x] TODO027 Phase 7 install and real-world test: `blip install` shows exactly what changes, asks y/N (`--yes` skips), backs up `settings.json`, adds Blip's hooks keeping every other key and hook in order, and says "update" when replacing older Blip hooks. `blip uninstall` removes exactly Blip's hooks (file byte-for-byte equal to the pre-Blip backup on this PC), the Run entry and `HKCU\Software\Blip`, closes the tray and deletes status files. `build.ps1` runs `blip install`. Real test with two sessions passed every transition. Hook timing in real use: ~24 ms per event, ~2 ms of it Blip's own work. (2026-12-16)
- [x] TODO051 Uninstall removes Blip's registry entries (Run value, `HKCU\Software\Blip`). Done as part of TODO027. (2026-12-16)
- [x] TODO048 Faster "needs you" for permission prompts: Blip now also hooks `PermissionRequest`, which Claude Code sends just before a permission prompt appears (the `permission_prompt` Notification comes ~6 s later). `blip hook` prints nothing, so the prompt is unchanged. Real test: prompt looked normal, Blip turned red instantly. (2026-12-16)
- [x] TODO026 Phase 6 clicks and Windows integration: left-click focuses the session's window (one session) or shows a picker (several); right-click menu lists sessions, then Clear finished, Open icons folder, Start with Windows, Exit. `internal/focus` finds the window from `claude.exe` (console owner → Windows Terminal; classic console; else nearest parent with a window). `internal/setup` pins Blip next to `^` once (`IsPromoted`, remembered in `HKCU\Software\Blip`) and toggles the `Run` entry. Can't switch Windows Terminal tabs. (2026-12-16)
- [x] TODO049 Click Blip to open a session's window. Decided: several sessions → a picker menu (not the most urgent one). Done as part of TODO026. (2026-12-16)
- [x] TODO046 Hover text wording: title first, short states, e.g. `[blip]: needs you`; nothing open → "Blip is sleeping"; a too-long title is shortened but keeps its state. (2026-12-16)
- [x] TODO025 Phase 5 edge cases: Esc (or turning down a permission prompt) shows "stopped": while working or needs you, the history file's last user/assistant line is an interrupt newer than the last hook event. Every 5 s, sessions whose `claude.exe` is gone (PID + start time + exit code) are removed. The icon is re-added on `TaskbarCreated`, and retried if the taskbar isn't ready at start. Broken status files are skipped (tested). Exit check passed; user confirmed on screen, including an Explorer restart. (2026-12-16)
- [x] TODO024 Phase 4 tray app core: the tray reads every status file, watches the sessions folder (plus a 1 s recheck), shows the most urgent state (needs you > working > done; ready or no sessions → sleeping), hover text has one line per session (most urgent first, "+N more" past 127 characters), titles come from `/rename`, then the generated title, then the folder name. Test menu removed. Exit check passed; user confirmed on screen. (2026-12-16)
- [x] TODO023 Phase 3 reporter: `blip hook` maps the seven events to states, writes status files atomically, finds `claude.exe` once per session, starts the tray detached, prints nothing, always exits 0. Blip's own work ~7 ms on top of ~19 ms program start (target revised to under ~10 ms on top). (2026-12-16)
- [x] TODO047 Undid the capture setup: `settings.json` restored from its backup (verified identical), captures deleted, `--capture` removed from the code. The backup file is kept. (2026-12-16)
- [x] TODO032 Measured: the `permission_prompt` Notification arrives ~6–7 s after a permission prompt appears, not immediately. PreToolUse for questions and plan approvals is instant. Follow-up: TODO048. (2026-12-16)
- [x] TODO031 Confirmed real hook input (Claude Code 2.1.348): field names match; permission message is "Claude needs your permission"; idle reminders are `idle_prompt` ~60 s after Stop; Esc sends no event; SessionEnd reasons seen: `prompt_input_exit`, `other`. Fixtures updated. (2026-12-16)
- [x] TODO022 Phase 2 icons and dots: smooth shrinking, state dot with light ring, one icon per state (working and needs you blink), stopped shares green, custom art from `%LOCALAPPDATA%\Blip\icons`, `tools/preview` sheet, temporary "Show state (test)" menu. User approved the preview and every state in the tray. (2026-12-16)
- [x] TODO017 Decided the `stopped` (Esc) dot reuses done's green; the hover text says "stopped". (2026-12-16)
- [x] TODO021 Phase 1 skeleton: Go module, `blip.exe` (stub) + `blip-tray.exe` (tray icon, right-click → Exit, single instance, `--quit`), art trim-and-fit, `build.ps1`. Exit check passed; user confirmed the icon and Exit by hand. (2026-12-16)
- [x] TODO041 Added `.gitattributes`: LF in the repo, CRLF for `.ps1`, PNG/ICO/SYSO binary; renormalized tracked files. (2026-12-16)
- [x] TODO020 Installed Go 1.27.5 with winget. (2026-12-16)
- [x] TODO043 Adopted the Go layout conventions (`cmd/`, `internal/`, `assets/`, `testdata/`; no `pkg/`), moved the art to `assets/icons/24/blip.png`, and started `docs/architecture.md` for coding conventions. (2026-12-16)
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
