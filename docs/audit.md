# Audit

Known issues in Blip's code, found by auditing it before v1.0.0. Each Open entry has a matching `AUDIT_####` comment at every location in the code. Line numbers can drift as code changes, so search for the ID. IDs are never reused, and closed entries stay as history. Found a security problem? Please report it privately: see [SECURITY.md](../SECURITY.md).

**Severity:** Critical = exploitable, causes data loss, or crashes in production. High = a real bug or serious design flaw. Medium = tech debt that will hurt later. Low = polish.

First run: 2026-12-18, on `c4d7ab7` (`v0.6.0`). `gofmt`, `go vet`, `staticcheck`, `govulncheck` and `go test` were clean; `go test -race` **could not run** (see AUDIT_0018).

| ID | Severity | Category | Title | Status |
|---|---|---|---|---|
| AUDIT_0001 | High | Correctness | The tray keeps the project folder it was started from locked | Open |
| AUDIT_0002 | High | Correctness | "Needs your input" is cleared while Claude is still waiting | Open |
| AUDIT_0003 | High | Correctness | Failed tools and API errors leave the wrong state showing | Open |
| AUDIT_0004 | High | Correctness | Hooks fail for some Windows user names | Open |
| AUDIT_0005 | High | Correctness | Install and uninstall can undo settings changed while their question is open | Open |
| AUDIT_0006 | High | Correctness | A zero character in a session title crashes the tray | Open |
| AUDIT_0007 | Medium | Correctness | Broken text after the settings object is silently dropped | Open |
| AUDIT_0008 | Medium | Correctness | Blip can't be uninstalled while settings.json is broken | Open |
| AUDIT_0009 | Medium | Correctness | Without LOCALAPPDATA or USERPROFILE, Blip writes into the current folder | Open |
| AUDIT_0010 | Medium | Correctness | A resumed session keeps its old claude.exe's process ID | Open |
| AUDIT_0011 | Medium | Correctness | Hooks finishing together can lose an update | Open |
| AUDIT_0012 | Medium | Correctness | A name set with /rename is lost in long conversations | Open |
| AUDIT_0013 | Medium | Correctness | A crash outside the main thread vanishes, and logged crashes lack a stack trace | Open |
| AUDIT_0014 | Medium | Correctness | The tray failing to start leaves no trace | Open |
| AUDIT_0015 | Medium | Performance | Files are read on the tray's own thread, once per file event | Open |
| AUDIT_0016 | Medium | Architecture | The tray's logic can't be tested apart from Windows | Open |
| AUDIT_0017 | Medium | Architecture | Names and Windows code copied between packages must be kept in step by hand | Open |
| AUDIT_0018 | Medium | Testing | Nothing ever runs the race detector | Open |
| AUDIT_0019 | Medium | Testing | The most important promises have no tests | Open |
| AUDIT_0020 | Medium | Testing | The custom icon test passes even if custom icons are ignored | Open |
| AUDIT_0021 | Medium | Readability | The code for portable winget installs is no longer used | Open |
| AUDIT_0022 | Low | Readability | Three functions are about 100 lines long | Open |
| AUDIT_0023 | Low | Correctness | Very large tool output makes Blip miss the event | Open |
| AUDIT_0024 | Low | Correctness | Cleaning up trusts the ID inside a status file, not the file's name | Open |
| AUDIT_0025 | Low | Performance | Some things are never cleaned up while the tray runs | Open |
| AUDIT_0026 | Low | Correctness | Icons aren't redrawn when the display scaling changes | Open |
| AUDIT_0027 | Low | Correctness | Uninstall removes its settings before closing the tray | Open |
| AUDIT_0028 | Low | Security | Uninstall finds PowerShell through PATH, and nobody hears if the delete fails | Open |
| AUDIT_0029 | Low | Correctness | Ctrl+C in a session's console can close the tray | Open |
| AUDIT_0030 | Low | Correctness | Two programs rotating the log at once can lose the older half | Open |
| AUDIT_0031 | Low | Correctness | A settings.json that is a symbolic link is replaced by a plain file | Open |
| AUDIT_0032 | Low | Correctness | build.ps1 changes the shell it runs in and checks other worktrees | Open |
| AUDIT_0033 | Low | Readability | Leftover code only tests use, or nothing does | Open |
| AUDIT_0034 | Low | Testing | Some tests depend on short sleeps | Open |
| AUDIT_0035 | Low | Testing | Tests ignore errors while setting up | Open |
| AUDIT_0036 | Low | Documentation | Comments that no longer match the code | Open |
| AUDIT_0037 | Low | Documentation | Three exported names lack a proper doc comment | Open |
| AUDIT_0038 | Low | Documentation | The README understates what Blip reads and stores | Open |
| AUDIT_0039 | Medium | Correctness | The dot stays red while an approved command runs | Open |
| AUDIT_0040 | Medium | Architecture | `setup` does several unrelated jobs | Open |

### AUDIT_0001: The tray keeps the project folder it was started from locked
- **Status:** Open
- **Severity:** High
- **Category:** Correctness
- **Location(s):** `internal/hook/process.go:91`, `internal/setup/copy.go:120`
- **Problem:** Claude Code runs hooks in the session's current directory, and `EnsureTray` starts `blip-tray.exe` without setting `cmd.Dir`, so the tray's working directory is the user's project. Windows keeps a handle open on a running program's working directory, so that folder can't be deleted, renamed or moved (and `git worktree remove` fails) for as long as Blip runs, with nothing pointing at Blip as the reason. `startDetached` has the same problem: after an update from an unzipped download it starts the tray from that folder, then tells the user they can delete it. **Reproduced** with a small program using the same start flags: deleting the folder fails with "being used by another process" until the child exits.
- **Suggested fix:** Set `cmd.Dir` to the folder the tray's exe is in, in both places (`deleteAfterExit` already does this for the same reason). Consider a minimal `cmd.Env` too: the tray also inherits Claude Code's whole environment, API keys included, and needs none of it.

### AUDIT_0002: "Needs your input" is cleared while Claude is still waiting
- **Status:** Open
- **Severity:** High
- **Category:** Correctness
- **Location(s):** `internal/hook/event.go:73`
- **Problem:** Every `PostToolUse` writes `working`, on the assumption in the comment that "a tool ran, so any permission prompt or question was answered". That doesn't hold when Claude runs tools in parallel or a subagent is working: Claude Code fires `PostToolUse` for each of those too, with `agent_id` set for subagents. One of them finishing turns the red dot yellow while the prompt still waits, which is the one thing Blip exists to show. The `permission_prompt` notification may turn it red again after about 6 s, until the next tool finishes. **Reproduced** by feeding `Handle` a `PermissionRequest`, then a subagent's `PostToolUse`: the state becomes `working`.
- **Suggested fix:** Remember what is being waited for in the status file, and only leave `needs` on the matching `PostToolUse`, or on `UserPromptSubmit`, `Stop` or `SessionEnd`. The hooks reference says `PermissionRequest` has `tool_name` and `tool_input` but **no `tool_use_id`**, so match on the tool name and a hash of its input (plus `agent_id`, if real payloads turn out to carry it). Several prompts can be waiting at once, so keep a list. Add a table test of event sequences, not just single events.

### AUDIT_0003: Failed tools and API errors leave the wrong state showing
- **Status:** Open
- **Severity:** High
- **Category:** Correctness
- **Location(s):** `internal/setup/hooks.go:28`, `internal/hook/event.go:44`
- **Problem:** The hooks reference says `PostToolUse` fires only after a tool call *succeeds*; a failure fires `PostToolUseFailure`. And a turn that ends in an API error fires `StopFailure` *instead of* `Stop`. Blip listens to neither. So: approve a command that then fails, and the dot stays red (NEEDS YOUR INPUT) while Claude carries on; hit a rate limit or API error, and it blinks yellow (THINKING...) until the next prompt. **Reproduced** in `Handle`: both events are ignored and the old state stays.
- **Suggested fix:** Add both events to `Hooks` and `Decide` (`PostToolUseFailure` like `PostToolUse`, `StopFailure` like `Stop`), with real captured payloads as fixtures. The docs now list `Interrupt` as well, which TODO_0053 was waiting for. Check which Claude Code versions know these names before adding them, since TODO_0053 notes that an older one may reject the settings file.

### AUDIT_0004: Hooks fail for some Windows user names
- **Status:** Open
- **Severity:** High
- **Category:** Correctness
- **Location(s):** `internal/setup/hooks.go:55`
- **Problem:** `HookCommand` builds a shell command and quotes the path only if it has a space or tab. (1) Windows user names may contain `&`, `'`, `(`, `)` and `$`; unquoted, `C:/Users/R&D/.../blip.exe hook` runs as two broken commands. (2) Claude Code runs hooks in Git Bash, or in **PowerShell when Git Bash isn't installed**, where a quoted path followed by a word is a parse error. So anyone with a space in their user name and no Git Bash gets an error on every hook event, and Blip never works. **Reproduced:** bash reports `C:/Users/R: No such file or directory`; PowerShell reports `Unexpected token 'hook'`.
- **Suggested fix:** Use the hooks' exec form, which involves no shell: `"command": "C:/.../blip.exe", "args": ["hook"]`. Teach `isBlipCommand`, `withoutBlip` and `runsCommand` to recognize both forms, so updates and uninstall still find old entries. Check the oldest Claude Code version that supports `args`.

### AUDIT_0005: Install and uninstall can undo settings changed while their question is open
- **Status:** Open
- **Severity:** High
- **Category:** Correctness
- **Location(s):** `internal/setup/install.go:170`, `internal/setup/install.go:292`
- **Problem:** Both read `settings.json`, work out the new contents, then wait for an answer, possibly for minutes when the window was opened by a double-click. They then write what they worked out *before* the question. Anything Claude Code or the user saved in between is silently lost, and the backup doesn't have it either, because it's written from the same old copy. **Reproduced** with a test that edits the file while the question is open: the added setting is in neither the file nor the backup. Data loss would be Critical by the severity guide; it's High here because it needs a change within that window.
- **Suggested fix:** After the answer, read the file again. If it changed, redo `AddHooks`/`RemoveHooks` on the new contents and back those up. That leaves a window of milliseconds. Keep the reproduction as a test (an `In` reader that edits the file when read).

### AUDIT_0006: A zero character in a session title crashes the tray
- **Status:** Open
- **Severity:** High
- **Category:** Correctness
- **Location(s):** `internal/win/types.go:134`, `internal/tray/menu.go:262`
- **Problem:** `windows.StringToUTF16` panics on a string containing `\x00`. `SetTip` passes it the session title, read from Claude Code's history file (`aiTitle`, `customTitle`) or the hook's `cwd`; JSON allows `\u0000` in all of them. The status file stays on disk, so the tray would crash again each time the next hook event restarts it. In the menu the same title makes `AppendMenu` fail instead, with its error ignored, so the session is missing from the list. **Reproduced** in two steps: such a title reaches `overview.Tip` unchanged, and `SetTip` panics on it. Unlikely in practice, which is why it isn't Critical, but nothing from outside should be able to take the tray down.
- **Suggested fix:** Replace control characters (including newlines, which break the one-line-per-session text) where titles enter, in `Reader.title`. In `SetTip` use `windows.UTF16FromString` and handle its error. Test both.

### AUDIT_0007: Broken text after the settings object is silently dropped
- **Status:** Open
- **Severity:** Medium
- **Category:** Correctness
- **Location(s):** `internal/setup/hooks.go:320`
- **Problem:** `parseObject` takes *any* error after the closing brace to mean the file ended. Only `io.EOF` means that. So for `{"a":1},"b":2}` (a stray brace) Blip goes ahead, deletes everything after the first object and says that nothing else in the file changes. The design is to leave a file it can't read alone, and `TestBadSettings` checks `{} {}` but not this. **Reproduced** with `}`, ` xyz` and `,"b":2}` after the object. The backup does keep the original.
- **Suggested fix:** Return an error unless `errors.Is(err, io.EOF)`, and add the three cases to `TestBadSettings`.

### AUDIT_0008: Blip can't be uninstalled while settings.json is broken
- **Status:** Open
- **Severity:** Medium
- **Category:** Correctness
- **Location(s):** `internal/setup/install.go:240`
- **Problem:** `Uninstall` returns here if `settings.json` can't be parsed, before it closes the tray, removes the Start with Windows and Installed apps entries, or deletes the folder. Leaving the file alone is right; refusing everything else isn't. From Settings → Apps or `winget uninstall`, the user just sees the uninstall fail. A UTF-8 BOM is enough to cause it (TODO_0070). **Reproduced** with a half-written file: nothing is removed.
- **Suggested fix:** Do the rest of the uninstall, then report clearly that the hooks are still in the file and which lines to delete. Exit non-zero, so winget knows.

### AUDIT_0009: Without LOCALAPPDATA or USERPROFILE, Blip writes into the current folder
- **Status:** Open
- **Severity:** Medium
- **Category:** Correctness
- **Location(s):** `internal/session/session.go:49`, `internal/logfile/logfile.go:25`, `cmd/blip/main.go:119`, `cmd/blip-tray/main.go:91`, `internal/setup/hooks.go:46`
- **Problem:** If `LOCALAPPDATA` is unset (a trimmed environment, some CI and sandboxes), all of these become the relative path `Blip\...`. A hook would then create `Blip\sessions` in the user's project, and `install` would copy the programs there. `SettingsPath` drops `UserHomeDir`'s error the same way, so `install` could edit the *project's* `.claude\settings.json`. `canDeleteDataDir` guards against exactly this, but only for deleting. **Reproduced:** `DefaultDeps().Dir` is `Blip\sessions`. The path is also built separately in four places.
- **Suggested fix:** One function for Blip's folder, from `windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)`, returning an error if it fails. Use it everywhere, and return `UserHomeDir`'s error too.

### AUDIT_0010: A resumed session keeps its old claude.exe's process ID
- **Status:** Open
- **Severity:** Medium
- **Category:** Correctness
- **Location(s):** `internal/hook/hook.go:62`
- **Problem:** The comment says "a session's claude.exe never changes", but `claude --resume` continues the same session ID in a new process. If the old window was closed without a SessionEnd and its status file is still there, the new session is written with the dead process's ID. Within 5 s `Prune` takes it for closed and deletes it, so the dot vanishes until the next event; until then, clicking it fails. **Reproduced:** a `SessionStart` with `source: resume` keeps the old ID.
- **Suggested fix:** Always call `FindClaude` on `SessionStart`, and only reuse the recorded ID for other events.

### AUDIT_0011: Hooks finishing together can lose an update
- **Status:** Open
- **Severity:** Medium
- **Category:** Correctness
- **Location(s):** `internal/session/session.go:111`
- **Problem:** Claude Code fires `PostToolUse` hooks at the same time for parallel tool calls, so several `blip hook` processes replace one status file at once, while the tray reads it. Windows then refuses the rename, and `renameRetry` gives up after 10 tries of 2 ms. **Measured:** with 4 writers at once and a reader, 6 of 150 bursts lost a write ("Access is denied"); with 1 or 2 writers, none. Nothing orders the writes either, so an older event can overwrite a newer one. When all write `working` it doesn't matter; when one is a permission request, the dot is wrong.
- **Suggested fix:** Take a per-session named mutex around the read and the write in `Handle`, with a short timeout, or retry for longer with a growing, slightly random delay. Skip the write if the file's `Updated` is newer. Add a test with concurrent writers; nothing tests this now.

### AUDIT_0012: A name set with /rename is lost in long conversations
- **Status:** Open
- **Severity:** Medium
- **Category:** Correctness
- **Location(s):** `internal/transcript/transcript.go:68`
- **Problem:** `Title` promises the latest `/rename` name if there is one, else the generated title. But `readTitle` accepts *any* title from the last 512 KB. Once the `/rename` line is further back than that and a generated title is in the tail, the generated one wins and the user's name disappears from the popup and menu. **Reproduced** with a custom title, 1 MB of messages, then a generated title. How often it happens depends on whether Claude Code keeps rewriting the custom title, which wasn't checked.
- **Suggested fix:** Have `scan` return both kinds. Keep a file's custom title in the cache once seen (the file only grows), and when the tail has only a generated title and the file hasn't been fully scanned yet, scan it once.

### AUDIT_0013: A crash outside the main thread vanishes, and logged crashes lack a stack trace
- **Status:** Open
- **Severity:** Medium
- **Category:** Correctness
- **Location(s):** `internal/focus/focus.go:39`, `internal/tray/tray.go:160`, `cmd/blip-tray/main.go:122`, `cmd/blip-tray/main.go:56`, `cmd/blip/main.go:78`
- **Problem:** `main` only recovers panics on its own goroutine. One in the folder watcher, the tab switcher (hand-written COM calls into another program's data) or the winget watcher ends the tray with nothing in `blip.log` and, as it's a GUI program, nothing on screen. The code and `docs/architecture.md` admit this. Where panics *are* recovered, only the message is logged ("index out of range"), with no stack trace, so a user's bug report can't be acted on.
- **Suggested fix:** A small helper that runs a function with a deferred recover and logs the panic with `debug.Stack()`; use it for every goroutine and in both `main`s. After a watcher panic, also close the tray, so the next hook event starts a fresh one. `logfile` puts an entry on one line; let it keep a stack trace readable.

### AUDIT_0014: The tray failing to start leaves no trace
- **Status:** Open
- **Severity:** Medium
- **Category:** Correctness
- **Location(s):** `internal/hook/process.go:98`, `internal/setup/install.go:160`
- **Problem:** If `blip-tray.exe` is missing, blocked by antivirus or held by SmartScreen (likely for unsigned programs), `EnsureTray` drops the error. The README tells users whose Blip doesn't appear to look in `blip.log`, which is empty. `install` does the same after an update: it closes the old tray, ignores the failure to start the new one and prints "Done."
- **Suggested fix:** Have `EnsureTray` return an error and `Handle` pass it on, so `blip hook` logs it (it still prints nothing and exits 0). It would repeat on every event, so log it once per session. In `install`, print a warning.

### AUDIT_0015: Files are read on the tray's own thread, once per file event
- **Status:** Open
- **Severity:** Medium
- **Category:** Performance
- **Location(s):** `internal/tray/tray.go:187`, `internal/tray/tray.go:160`, `internal/tray/menu.go:83`
- **Problem:** `Entries` reads every status file and, for each conversation that has grown, up to 512 KB of its history file for the title (all of it if the tail has no title) plus 256 KB for interrupts. It runs on the window's thread, so a slow disk, an antivirus scan or a synced folder freezes the dots, popup and menus. The watcher also posts a refresh for each raw notification, and one hook event causes several (temp file created, written, renamed), so the work is repeated with nothing to merge it. **Measured** for the title alone: about 7 ms with a title in the tail, about 15 ms for a 48 MB file without one, per busy session. Fine today; it grows with sessions and conversation length.
- **Suggested fix:** Read in the watcher's goroutine and hand the finished `[]Entry` to the window's thread. Merge bursts: wait about 50 ms after a change, and don't post while a refresh is still pending.

### AUDIT_0016: The tray's logic can't be tested apart from Windows
- **Status:** Open
- **Severity:** Medium
- **Category:** Architecture
- **Location(s):** `internal/tray/tray.go:64`, `internal/tray/hover.go:45`, `internal/focus/focus.go:111`
- **Problem:** `tray` keeps everything in package variables and calls `setup.*` (registry) and `win.*` directly. Windows calls `wndProc` without a Go value, so *one* package variable is hard to avoid, but here every function uses it. So the parts most worth testing can't be: which icon is added, updated or removed, when blinking starts and stops, what a click does, retrying a failed add. Coverage is 3.8%, and all of it is checked by hand. `Source` shows the better pattern already in use.
- **Suggested fix:** Make it a `type tray struct` with methods, and keep one package variable that only `wndProc` reads. Give it two small interfaces defined in `tray`: the icon calls (add, modify, delete) and the settings it reads and writes. Then test `refresh`, `setSlot` and `pulse` with fakes. `focus` can pass its search through `EnumWindows`' parameter.

### AUDIT_0017: Names and Windows code copied between packages must be kept in step by hand
- **Status:** Open
- **Severity:** Medium
- **Category:** Architecture
- **Location(s):** `internal/hook/process.go:18`, `cmd/blip-tray/main.go:45`, `internal/setup/install.go:23`, `internal/tray/tray.go:24`, `internal/hook/process.go:51`, `internal/focus/focus.go:87`, `internal/session/session.go:78`, `internal/setup/hooks.go:234`
- **Problem:** The tray's lock name and window class are each written twice, held together by a "must match" comment. If the lock name drifted, every tool call would start another `blip-tray.exe`; if the class did, uninstall would never close the tray. The code for a process's name and parent exists twice, as does writing a file atomically, and the copies already differ: only the status file version retries when the rename fails, so saving `settings.json` can fail where a retry would work.
- **Suggested fix:** Put the lock name and window class in one small package that everything here may import, and the process lookup in `win` (`architecture.md` already allows `hook` to import it). Share one atomic write, with the retry.

### AUDIT_0018: Nothing ever runs the race detector
- **Status:** Open
- **Severity:** Medium
- **Category:** Testing
- **Location(s):** `.github/workflows/ci.yml:62`
- **Problem:** Neither CI nor `build.ps1` uses `-race`, though the tray shares state between the window's thread, the folder watcher, tab switching and the winget watcher. It can't run on the maintainer's PC (`-race is not supported on windows/arm64`), so CI is the only place it could. This audit couldn't run it either; reading the code found no race. `govulncheck` isn't in CI either (clean when run for this audit).
- **Suggested fix:** Add a CI step, `CGO_ENABLED=1 go test -race ./...` (GitHub's x64 Windows runners come with gcc), and a `govulncheck` step with a pinned version.

### AUDIT_0019: The most important promises have no tests
- **Status:** Open
- **Severity:** Medium
- **Category:** Testing
- **Location(s):** `cmd/blip/main.go:72`, `internal/focus/focus.go:58`, `internal/tray/menu.go:53`, `internal/setup/install.go:232`
- **Problem:** Coverage: `cmd/blip` and `cmd/blip-tray` 0%, `tray` 3.8%, `win` 4.2%, `focus` 4.9%, `hook` 48.8%, `setup` 56.9%. What matters in there: `blip hook` must always exit 0 and print nothing, even on bad input or a panic (the first hard rule in `architecture.md`); choosing the window to bring forward; what a click does; and everything install and uninstall do with `System` on, which deletes a folder and registry keys. Event *sequences* aren't tested either, only single events.
- **Suggested fix:** For `blip hook`, build the program in a test and run it with good, bad and empty input, checking the exit code and both outputs. For `System`, put the registry, tray and delete calls behind a small interface in `setup` and test the order and the error paths with a fake. AUDIT_0016 makes the tray testable.

### AUDIT_0020: The custom icon test passes even if custom icons are ignored
- **Status:** Open
- **Severity:** Medium
- **Category:** Testing
- **Location(s):** `internal/art/dot_test.go:151`
- **Problem:** The last case writes the *built-in* art as the custom file, then only checks that one image comes back, which is also what you get without any custom file. It ignores the error as well. **Confirmed:** with `LoadSources` changed to ignore custom art completely, the test still passes. Custom icons are a documented feature, so this is false comfort.
- **Suggested fix:** Write a different picture (say, 10×10 in one color) and check its size and a pixel. Check the error, which should still report the broken `blip-16.png`.

### AUDIT_0021: The code for portable winget installs is no longer used
- **Status:** Open
- **Severity:** Medium
- **Category:** Readability
- **Location(s):** `internal/setup/winget.go:30`, `internal/setup/copy.go:38`, `internal/setup/install.go:58`, `cmd/blip-tray/main.go:96`, `cmd/blip-tray/main.go:165`
- **Problem:** All of `winget.go` (331 lines), `--winget-check`, `--replace` and about half of `blip-tray`'s `main` serve an install type no published manifest makes any more. It's also the riskiest code to leave in place: it edits `settings.json` and the registry with no one asking for it, starts and replaces programs, and hands over locks. Already planned as TODO_0096; the user decided on 2026-12-18 that it goes before v1.0.0, without waiting for the winget manifest to merge.
- **Suggested fix:** Do TODO_0096 before v1.0.0. `StartProgram`, `HomeTray` and `sameContents` are the parts to check for other uses first.

### AUDIT_0022: Three functions are about 100 lines long
- **Status:** Open
- **Severity:** Low
- **Category:** Readability
- **Location(s):** `internal/setup/install.go:80`, `internal/setup/install.go:232`, `cmd/blip-tray/main.go:49`
- **Problem:** `Install` (102 lines) and `Uninstall` (100) each work out what to do, describe it, ask, do it and report, with a flag per step carried through. `blip-tray`'s `main` (105) holds start-up decisions, against the rule in `architecture.md` that `cmd/*/main.go` stays thin.
- **Suggested fix:** Split each into plan (a struct saying what will change), print and apply; the plan can then be tested without output matching. `main` mostly shrinks with AUDIT_0021.

### AUDIT_0023: Very large tool output makes Blip miss the event
- **Status:** Open
- **Severity:** Low
- **Category:** Correctness
- **Location(s):** `internal/hook/hook.go:42`
- **Problem:** `maxInput` is there so a big tool result isn't a problem, but cutting JSON short makes it invalid, so the whole event is dropped. **Reproduced** with 17 MiB: "unexpected EOF", and the state stays as it was. Below the limit, all of it is still parsed: about 9 ms at 5 MiB and 24 ms at 15 MiB, past the 10 ms target.
- **Suggested fix:** Read the object key by key and stop once the needed fields are in; they come before `tool_response` in the captured payloads. Add a test over the limit.

### AUDIT_0024: Cleaning up trusts the ID inside a status file, not the file's name
- **Status:** Open
- **Severity:** Low
- **Category:** Correctness
- **Location(s):** `internal/session/process.go:56`
- **Problem:** If `x.json` says its session is `other`, `Prune` deletes `other.json`, a live session, and `x.json` stays to do it again every 5 s. **Reproduced.** Blip never writes such a file itself, but a copied one is enough. There's also a small gap between checking and deleting in which a hook may have written a fresh status.
- **Suggested fix:** Have `ReadAll` skip files whose name doesn't match their session ID. Just before deleting, read the file again and check that the process ID is still the one found to be gone.

### AUDIT_0025: Some things are never cleaned up while the tray runs
- **Status:** Open
- **Severity:** Low
- **Category:** Performance
- **Location(s):** `internal/transcript/transcript.go:53`, `internal/transcript/interrupt.go:59`, `internal/session/session.go:90`
- **Problem:** The title and interrupt caches gain an entry per conversation and never lose one, in a program meant to run for weeks. The entries are small. If a hook is killed between making its temp file and renaming it, the `.tmp` stays in `sessions\` for good. (Sessions whose `claude.exe` was never found stay too: TODO_0078.)
- **Suggested fix:** Drop cache entries for conversations not in the latest read, and have `Prune` delete `.tmp` files over a minute old.

### AUDIT_0026: Icons aren't redrawn when the display scaling changes
- **Status:** Open
- **Severity:** Low
- **Category:** Correctness
- **Location(s):** `internal/tray/tray.go:366`, `internal/tray/tray.go:327`
- **Problem:** Icons are drawn once at `win.SmallIconSize()`. After going from 100% to 150%, or docking a laptop, Windows stretches the old 16 px icons until Blip restarts. Windows also sends `TaskbarCreated` when the main display's scaling changes, and that handler adds the same old icons again. **Not reproduced:** found by reading; it needs a check by hand.
- **Suggested fix:** Remember the size the icons were drawn at, and call `rebuildIcons` from both places when `SmallIconSize()` differs. Check whether `GetDpiForSystem` changes without signing out; if not, use the DPI of the taskbar's monitor.

### AUDIT_0027: Uninstall removes its settings before closing the tray
- **Status:** Open
- **Severity:** Low
- **Category:** Correctness
- **Location(s):** `internal/setup/install.go:306`
- **Problem:** `HKCU\Software\Blip` is deleted first and the tray closed after. A tray that is still pinning a new icon (`PinOnce` uses `CreateKey`) or whose menu is in use can put the key back in between. Likewise, a hook already running when its entry is removed can start the tray again after `stopTray`, and its locked exe then stops the folder being deleted. **Not reproduced:** both are short races found by reading.
- **Suggested fix:** Remove the hooks, close the tray and check that it went, then delete the registry values and files.

### AUDIT_0028: Uninstall finds PowerShell through PATH, and nobody hears if the delete fails
- **Status:** Open
- **Severity:** Low
- **Category:** Security
- **Location(s):** `internal/setup/apps.go:130`
- **Problem:** `exec.Command` runs the first `powershell.exe` on `PATH`. System32 normally comes before any folder a user can write to, so this is hardening, not a known hole; `internal/win` already takes the same care with DLLs. Also, a hidden PowerShell running an encoded command is what antivirus looks for in unsigned programs. If it's blocked, or a file is in use, the folder stays, after Blip has said it's "deleted as soon as this program closes".
- **Suggested fix:** Use the full path from `windows.GetSystemDirectory()`. Retry the delete for a few seconds and, if it still fails, leave a note in `%TEMP%`. Or do without PowerShell: `MoveFileEx` with `MOVEFILE_DELAY_UNTIL_REBOOT` needs admin rights, but a copy of `blip.exe` run from `%TEMP%` doesn't.

### AUDIT_0029: Ctrl+C in a session's console can close the tray
- **Status:** Open
- **Severity:** Low
- **Category:** Correctness
- **Location(s):** `internal/win/window.go:61`
- **Problem:** Windows sends Ctrl+C, Ctrl+Break and close events to every process attached to a console. While `blip-tray` is attached to a session's console (a moment, on each click), one of those ends the tray. **Not reproduced:** the window is a few milliseconds, and Claude Code usually reads Ctrl+C itself.
- **Suggested fix:** Call `SetConsoleCtrlHandler(NULL, TRUE)` before attaching, so Ctrl+C is ignored. Close events can't be ignored, so keep the attached time short.

### AUDIT_0030: Two programs rotating the log at once can lose the older half
- **Status:** Open
- **Severity:** Low
- **Category:** Correctness
- **Location(s):** `internal/logfile/logfile.go:41`
- **Problem:** Each hook is its own process. If two see a full log together, the first moves it to `.1`, and the second then moves the new, nearly empty log over it, so about 1 MB of errors is gone just when many are being logged. The comment covers a failed move but not this. **Not reproduced:** found by reading.
- **Suggested fix:** Check the size again just before renaming, or take a named mutex around the rotation.

### AUDIT_0031: A settings.json that is a symbolic link is replaced by a plain file
- **Status:** Open
- **Severity:** Low
- **Category:** Correctness
- **Location(s):** `internal/setup/hooks.go:249`
- **Problem:** People who keep their settings in a dotfiles repo link `settings.json` to it. Renaming over a link replaces the link, so the repo's file quietly stops being the one in use. **Not reproduced:** creating links needs rights this PC doesn't give, so this rests on how Windows' rename works.
- **Suggested fix:** Resolve the path with `filepath.EvalSymlinks` first when the file exists, and write next to the real file.

### AUDIT_0032: build.ps1 changes the shell it runs in and checks other worktrees
- **Status:** Open
- **Severity:** Low
- **Category:** Correctness
- **Location(s):** `build.ps1:57`, `build.ps1:65`
- **Problem:** Environment changes in a script last for the whole PowerShell session. After `.\build.ps1 -Arch arm64` on an x64 PC, `GOARCH=arm64` stays set and `go test` in that window fails. And `gofmt -l .` goes into hidden folders (**confirmed**), so unformatted code in any worktree under `.claude\worktrees` fails this branch's build; `go vet ./...` skips them.
- **Suggested fix:** Save the three variables and restore them in `try`/`finally`. Pass gofmt the folders to check: `assets cmd internal tools`.

### AUDIT_0033: Leftover code only tests use, or nothing does
- **Status:** Open
- **Severity:** Low
- **Category:** Readability
- **Location(s):** `internal/overview/overview.go:225`, `internal/art/dot.go:66`, `internal/art/icon.go:59`, `internal/win/types.go:13`, `internal/session/session.go:34`
- **Problem:** `Reader.Current` and `art.DefaultRing` are used only by tests, and the latter's comment says the tray uses it. Nothing reads `Icons.Size` or uses `win.WM_COMMAND`. `Status.Detail` is worked out, shortened and saved on every event, but nothing shows it; it also writes Claude's notification text to disk for no reason.
- **Suggested fix:** Delete them. In tests, use `Entries` with `Overall` and `Tip`, and `LightRing`. Either show `Detail` ("permission: Bash" would be useful in the popup) or remove it along with `truncate`.

### AUDIT_0034: Some tests depend on short sleeps
- **Status:** Open
- **Severity:** Low
- **Category:** Testing
- **Location(s):** `internal/overview/watch_test.go:18`, `internal/setup/winget_test.go:108`, `internal/setup/winget_test.go:119`, `internal/setup/winget_test.go:146`
- **Problem:** `watch_test` expects another goroutine to have made a folder within 100 ms. The `WatchTray` tests expect a file to be written back within 120 ms of being deleted, or the test sees an uninstall. All passed 10 to 12 repeats here; a busy CI machine is where they'd fail.
- **Suggested fix:** In `watch_test`, wait for `changed` to be called instead of sleeping. The `WatchTray` tests go with AUDIT_0021; otherwise use `testing/synctest` or pass in the ticks and the file check.

### AUDIT_0035: Tests ignore errors while setting up
- **Status:** Open
- **Severity:** Low
- **Category:** Testing
- **Location(s):** `internal/art/dot_test.go:142`, `internal/hook/bench_test.go:46`, `internal/overview/overview_test.go:76`, `internal/session/process_test.go:63`, `internal/session/session_test.go:103`, `internal/setup/copy_test.go:16`, `internal/setup/install_test.go:28`, `internal/setup/winget_test.go:20`, `internal/transcript/interrupt_test.go:84`, `internal/transcript/transcript_test.go:31`
- **Problem:** About 40 calls that prepare files drop their errors (the first in each file is listed). When one fails, the test fails later with a confusing message or, where it checks that something is *absent*, passes for the wrong reason.
- **Suggested fix:** Small `t.Helper` functions, like `writeLines` in `interrupt_test.go`, that call `t.Fatal` on an error: `writeFile`, `mkdir`, `writeStatus`.

### AUDIT_0036: Comments that no longer match the code
- **Status:** Open
- **Severity:** Low
- **Category:** Documentation
- **Location(s):** `internal/setup/registry.go:6`, `internal/hook/hook.go:39`, `internal/hook/event.go:42`, `internal/art/dot.go:11`, `internal/focus/focus.go:111`, `internal/setup/hooks.go:28`, `tools/appicon/main.go:112`
- **Problem:** In order: the package doc says Claude Code's hooks come "later" and leaves out install, uninstall and display settings; `blip hook` logs `Handle`'s errors, it doesn't ignore them; the detail isn't in the hover text; the tray picks a state per icon, not one for all; `Find` is now `find`; `docs/plan.md` is gitignored, so contributors can't follow that reference; the style is now called **Single dot**. `docs/architecture.md` also says `hook` imports `win`, which it doesn't.
- **Suggested fix:** Correct each one. For `Hooks`, put the needed reasoning in the comment or point to `architecture.md`.

### AUDIT_0037: Three exported names lack a proper doc comment
- **Status:** Open
- **Severity:** Low
- **Category:** Documentation
- **Location(s):** `internal/art/dot.go:27`, `internal/win/window.go:22`, `internal/win/window.go:27`
- **Problem:** `State.String` has none, and the comments on `GW_OWNER` and `SW_RESTORE` don't start with the name, which `architecture.md` asks for. These are the only gaps; every package has a package doc.
- **Suggested fix:** Add or reword the three. Consider turning on staticcheck's ST1020 to ST1022 in a `staticcheck.conf` so this stays true.

### AUDIT_0038: The README understates what Blip reads and stores
- **Status:** Open
- **Severity:** Low
- **Category:** Documentation
- **Location(s):** `README.md:136`
- **Problem:** The Privacy section says the hooks tell Blip "which session, which event" and that it reads "the end of" each history file. The status file also holds the project folder, the history file's path, the process ID, and the tool name or Claude's notification text. And Blip reads a history file from the start when its end has no title. None of it leaves the PC, but this is the section people check before trusting an unsigned program.
- **Suggested fix:** List what's stored, and say that Blip may read the whole file to find a title. Removing `Detail` (AUDIT_0033) shortens the list.

### AUDIT_0039: The dot stays red while an approved command runs
- **Status:** Open
- **Severity:** Medium
- **Category:** Correctness
- **Location(s):** `internal/hook/event.go:64`
- **Problem:** `PermissionRequest` turns the dot red, and the next event Blip gets is `PostToolUse`, when the tool has *finished*. Claude Code sends nothing when the user approves (its hooks reference lists no such event). So after approving a four-minute test run, the dot says NEEDS YOUR INPUT for four minutes while nothing is needed. Quick commands barely show it; builds, test runs and installs do, and false reds teach people to ignore red. Follows from the hooks reference and the code; not timed in a real session. A tool that then fails keeps it red for longer still: AUDIT_0003.
- **Suggested fix:** First find out whether anything else changes on approval, such as the conversation's history file, which the tray already reads: compare it before and after approving a slow command. If something does, use it to go back to `working`. If not, document it as a known limit in the README and close this as Won't Fix (the user's decision). Don't guess with a timer: that could hide a prompt that is still waiting. Do it together with AUDIT_0002, which changes the same rule.

### AUDIT_0040: `setup` does several unrelated jobs
- **Status:** Open
- **Severity:** Medium
- **Category:** Architecture
- **Location(s):** `internal/setup/display.go:3`, `internal/setup/hooks.go:3`, `internal/setup/registry.go:6`
- **Problem:** One package holds install and uninstall, editing Claude Code's `settings.json`, Blip's own display settings, Start with Windows, pinning, the Windows theme and the portable winget code. The tray needs only the settings, but has to import the package that also edits `settings.json` and deletes folders.
- **Suggested fix:** After AUDIT_0021 has removed `winget.go`, split it in three. `internal/prefs`: Blip's own settings, pinning, Start with Windows and the theme (`display.go`, `registry.go`). `internal/claudeconfig`: editing `settings.json` safely (`hooks.go`, and the backup helpers from `install.go`). `internal/setup`: install, uninstall, copying and the Installed apps entry, using the other two. The tray then imports only `prefs`. Move code without changing behavior, and update the layout and import table in `architecture.md`. Best done after the High fixes, so they don't conflict.
