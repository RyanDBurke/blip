# Architecture and coding conventions

How Blip is designed, how its code is organized, and the rules it follows. Read this before writing code. When a design or coding decision is made or changed, update this file in the same change.

Numbers like #52 are [GitHub issues](https://github.com/RyanDBurke/blip/issues), where all open work is tracked.

## Overview

Blip is two Windows programs built from one Go module:

```
Claude Code ──(event JSON on stdin)──▶ blip.exe hook
                                            │ writes
                                            ▼
                      %LOCALAPPDATA%\Blip\sessions\<session-id>.json
                                            │ watches
                                            ▼
                            blip-tray.exe ──▶ tray icons + hover text
```

- **`blip.exe`**: a console program. `blip hook` is run by Claude Code's hooks on every event; `blip install` and `blip uninstall` manage those hooks.
- **`blip-tray.exe`**: a GUI program with no visible window. It owns the tray icons and reads the status files.
- They talk only through the status files, never directly. Either can run without the other.

## Decisions

Choices that shaped Blip, so they aren't reopened by accident. Decisions about one part of the code are in that part's section below.

- **Go**, over C# (Native AOT), Rust and C++. All four can make a single exe with nothing else to install. Go has the simplest toolchain (no Visual C++, and ARM64 is one setting from any PC), starts fast enough for a hook, and is easy to learn and read.
- **Status files, not a direct connection** between the two programs. Nothing breaks if the tray is closed or restarting: it reads the files when it starts and catches up. Each session writes its own file, so sessions never overwrite each other, and the files are easy to look at when debugging.
- **State is a color, shown as a dot.** The tray could also show Blip himself, on a square of the state's color (**Select tray icon**), until #94: at 16 px his face is a blur, the dot was already the default, and every picture had to be made and tested twice. Blip is still the name, the program icon and the README's top picture.
- **Blip stays on the taskbar, asleep, when no sessions are open**, instead of hiding, so his menu is always reachable.
- **Distributed by GitHub Releases and winget only.** There is no one-line `irm | iex` installer.
- **Install and uninstall say exactly what they will change and ask first** (`--yes` skips the question).
- **The dots are ready-made PNGs** (#94), one for each color, frame, background and size, rather than drawn while Blip runs. The tray only picks one, and each can be opened and checked by itself.
- **No custom icons** (#94): `blip-24.png` or `blip-16.png` in `%LOCALAPPDATA%\Blip\icons\` used to replace Blip's art. They were never promoted, and needed code to scale art and paint dots on it. Files left there are ignored.

## Layout

Follows the Go team's guide, [Organizing a Go module](https://go.dev/doc/modules/layout): `cmd/` for each program, `internal/` for everything else. `assets/` and `docs/` are borrowed from [golang-standards/project-layout](https://github.com/golang-standards/project-layout), a popular community layout that is **not** an official standard.

```
blip/
├── go.mod
├── cmd/
│   ├── blip/            console program: hook, install, uninstall
│   └── blip-tray/       tray program (GUI subsystem)
├── internal/            all real code; can't be imported by other modules
│   ├── hook/            parse a hook event, write the status file, start the tray
│   ├── session/         the status files: their format, reading and writing them
│   ├── transcript/      titles from Claude Code history files
│   ├── overview/        sessions → which tray icon shows which (Layout), each icon's state + plain hover text; watches the sessions folder
│   ├── tray/            hidden window, message loop, tray icons, the session list and the menu, timers
│   ├── art/             the states, and the ready-made picture for each → Windows icons
│   ├── focus/           find and focus the right terminal window, and its Windows Terminal tab
│   ├── setup/           install and uninstall: the programs, settings.json hooks on Windows and in WSL (wsl.go), Installed apps
│   ├── prefs/           the tray's preferences in the registry: Blip's own settings, pinning, Start with Windows; Windows' light or dark
│   ├── atomicfile/      replace a file whole, trying again while another program has it open
│   ├── home/            find Blip's folder, %LOCALAPPDATA%\Blip
│   ├── logfile/         append errors to %LOCALAPPDATA%\Blip\blip.log
│   └── win/             Windows system calls that x/sys/windows doesn't have
├── assets/              package assets: embeds icons/dot/ for any package to use
│   ├── icons/dot/       the tray's and the menu's dots, a folder per size (see Making the art)
│   ├── icons/16/        blip-outline.png: a small outlined Blip, for the program icon
│   └── icons/24/        blip-outline.png (program icon and README); blip.png, the original without an outline, which both outlined ones come from
├── tools/appicon/        developer tool: draws the dots in assets/icons/dot/, the program icon → .syso files in cmd/*/, and the README's animated Blip (see Making the art)
├── docs/
├── build.ps1            local build and install
└── .github/workflows/
    ├── ci.yml           checks and builds every push and pull request to main
    └── release.yml      a version tag on main → GitHub Release with both zips
```

Rules:
- **`cmd/*/main.go` stays thin**: parse arguments, call into `internal/`, exit. No logic worth testing lives there.
- **Everything else goes in `internal/`.** Blip is an app, not a library, so there is **no `pkg/`**.
- **Few, meaningful packages.** A package is a responsibility, not a file type. Don't create `util`, `common`, `helpers` or `models`. Merge a package back if it ends up tiny.
- **Embedded files live in `assets/`.** `//go:embed` can only reach files in the package's own folder or below, so the art sits in a small `assets` package that other packages import.
- **Test samples go in `testdata/`** next to the code that uses them (e.g. `internal/hook/testdata/`). Go tools ignore those folders when building.
- Developer-only programs (never shipped, not built by `build.ps1`) go in `tools/<name>/`, run with `go run ./tools/<name>`.
- No `/src`, `/build`, `/scripts` or `/test` folders. `build.ps1` stays at the root because it's the one command developers run.

### Who imports whom

```
cmd/blip       → hook, setup, logfile, win
cmd/blip-tray  → tray, overview, session, win, logfile, prefs
tools/appicon  → art
tray           → art, win, overview, focus, prefs, logfile; gets its sessions through the `tray.Source` interface, which `overview.Reader` satisfies
overview       → session, transcript, art, logfile
hook           → session, prefs, logfile
art            → assets, win
focus          → session, win, logfile
session        → atomicfile, home
setup          → prefs, atomicfile, win, home
logfile        → home
```

- `win`, `assets`, `home`, `prefs`, `atomicfile` and `transcript` import nothing from this module; `logfile` imports only `home`. They're the bottom layer, which keeps import cycles out and `blip hook` fast.
- `hook` must stay small and must **never** import `tray`, `art` or `focus`: it runs on every Claude Code tool call and has to start fast.
- **The tray must never import `setup`** (#53), which edits `settings.json` and deletes folders. What both need is in `prefs`, such as the tray's lock name and window class, each defined only there (#60).
- No import cycles (Go refuses to build them anyway).

## Dependencies

- Go standard library, plus **`golang.org/x/sys/windows`** (maintained by the Go team). Its `registry` subpackage is used for registry access.
- Adding any other module needs a reason written here, in this section.
- **No cgo** (`CGO_ENABLED=0`). This keeps builds free of a C compiler and lets any machine build both x64 and ARM64. The one exception is CI's tests, since the race detector needs cgo; the programs are still built without it.
- Developer tools are recorded with `go.mod`'s `tool` directive, so everyone (and CI) runs the same version with `go tool <name>`. They are never compiled into Blip's programs.
  - **`honnef.co/go/tools/cmd/staticcheck`** (v0.8.2): catches bugs and dead code that `go vet` misses. Its own dependencies appear in `go.mod` as `// indirect`.
  - **`golang.org/x/vuln/cmd/govulncheck`** (v1.11.0, from the Go team): finds known vulnerabilities in the code Blip calls, Go's standard library included. Its dependencies are listed the same way.

## Windows system calls

These are calls to functions inside Windows' own DLLs (user32, shell32, gdi32, kernel32, advapi32, ole32, oleaut32, shcore) and UI Automation, a COM API in UIAutomationCore.dll. They stay on this PC; **Blip makes no network calls at all.**

- Use `golang.org/x/sys/windows` when it already has the function or constant.
- Otherwise declare it in `internal/win`, loading DLLs with `windows.NewLazySystemDLL` (System32 only, never the current folder).
- Wrap every raw call in a small typed Go function that converts arguments and returns a Go `error`. Raw `uintptr` calls don't leave `internal/win`.
- Check every return value that can signal failure.
- All window and tray work happens on **one OS thread**: the tray's `main` calls `runtime.LockOSThread()` before creating the window and runs the message loop there. Other goroutines send work to it rather than touching windows directly.
- **The window's thread never reads session or history files** (#54), since a slow disk would freeze the dots, the session list and the menu. The source (`overview.Reader.Watch`) reads them on its own goroutine and gives the tray whole lists. `Tray.deliver` leaves the newest in an atomic pointer and posts one `wmRefresh`, however many come before the window gets to it, and the window's thread takes it from there (`Tray.take`).
  - **A click, the session list and the menu use the last list taken**, normally less than 0.1 s old, and never wait for a new one.
  - **If the disk gets stuck,** the dots keep blinking and everything can be clicked, but statuses stay as they were until the read ends. No icon is added before the first list, or Blip would look asleep while sessions are open.
- **The tray's state is in a struct, `tray.Tray`** (#54), and the session list's and the menu's in another inside it, `sessionList`, so that tests can make their own. Windows calls window procedures as plain functions, so those find the running one in a package variable, `current`, and pass the message on to a method. Nothing else may use it.
- **DPI awareness is set in code**, not in an embedded manifest: `blip-tray` calls `SetProcessDpiAwarenessContext(PER_MONITOR_AWARE_V2)` as its first step, before any window exists. The exes do embed a resource, but only the program icon (see Building).
- The tray owns a **hidden top-level window**, never shown. Not a message-only window (`HWND_MESSAGE`): those can't receive the `TaskbarCreated` broadcast sent when Explorer restarts.
- Whether a session's `claude.exe` is still running is checked by process ID **and start time** (`session.Running`), because Windows reuses process IDs. When unsure (access denied, PID unknown), assume it's running: only remove a session when sure. The exception is a session whose `claude.exe` was never found, which can't be checked at all: it's removed after 12 hours without an event (`maxQuiet`, #41), or its dot could stay forever. If it was still open, its next event brings the dot back.
- **An update renames the exe of a running Claude Code** (#119), and Windows then gives the new name for that process: `claude.exe.old.<time>.<pid>` from the native installer, `claude.exe.old.<time>` from npm. So `FindClaude` (`internal/hook/process.go`) accepts `claude.exe` and any name starting with `claude.exe.old.`. Everything else goes by process ID.
- **A session in WSL is tied to its `wsl.exe`** (#49), since Claude Code is a Linux process there and Windows can't see it. WSL gives a Windows program started from Linux the terminal's `wsl.exe` as its parent, which has the terminal's console and exits when it closes, so finding the window and tab, and the check above, work as they are. `FindWSL` takes the nearest one and never looks past it: WSL may have been started from a Claude Code session on Windows, which would be picked instead. Once that `wsl.exe` has gone, the parent is `wslhost.exe`, which has no window and counts as not found.
  - **Known limit:** all of a tmux server's sessions count as in the tab that first started tmux, and a detached one has no window (#133).
  - **The Claude desktop app's sessions in WSL have no `wsl.exe`** (#131): the app runs one server in the distro for all of them, so their hooks come from a shared `wslhost.exe`. Clicking uses the app's link (below), and their dots go when `SessionEnd` arrives, which archiving a session and quitting the app both send. **Known limit:** if the app crashes, they stay until `maxQuiet`.
- **Finding a session's window** (`internal/focus`): attach to the `claude.exe` process's console (`AttachConsole`, only safe in `blip-tray`, which has no console of its own) and take the console window's **owner**: Windows Terminal owns each tab's hidden `PseudoConsoleWindow`. Else the console window itself (classic console), else the nearest parent process with a visible window (VS Code, or mintty, which is Git Bash's own window). In Git Bash a process between the shell and mintty has always exited (#115). Windows still gives its parent, though not its name, because mintty holds a handle to it, so the search goes on past it. It stops at Explorer, at a "parent" that started after its child (Windows reuses process IDs), and after 32 processes (`maxParents`; shells inside shells add up to three each).
- **Switching to a session's Windows Terminal tab** (`internal/focus/tab.go`): Windows Terminal can't say which tab runs which process, but a tab's name is its console's title, which `win.ConsoleOf` reads while attached. After the window comes forward, UI Automation lists the window's tabs (`TabItem`s) and selects the one with that name (its `SelectionItem` pattern, as a click). If several share it, the console gets a unique title for a moment (`win.SwapConsoleTitle`) to tell them apart, then its own back, unless something changed it meanwhile. No match leaves the window as it is. Only for windows of class `CASCADIA_HOSTING_WINDOW_CLASS`. Console attaching is process-wide, so `win`'s console functions share a mutex.
  - **Known limit:** while attached to a session's console, the tray also gets its signals, so a Ctrl+C, Ctrl+Break or close there at that moment ends the tray (#46). Accepted, because it's so unlikely: an attach takes under a millisecond, a click makes at most four, and Claude Code normally reads Ctrl+C as a key, so Windows sends no signal. The next hook event that updates a status file starts the tray again. A fix would have to set its handler after each attach, since attaching resets them (so `signal.Notify` doesn't help), and nothing in the tray itself was found to stop a close.
- **Clicking a session in the Claude desktop app** (#131, `internal/focus/app.go`): all its sessions share one window, and closing it only hides it, so finding the window isn't enough. The app gives its hooks its own ID for the session, `CLAUDE_CODE_HOST_SESSION_ID` (`local_<uuid>`), which goes in the status file (`appSession`). After bringing the window forward as usual, a click opens `claude://code/continue?session=<id>`, which shows the window and that session. Neither the variable nor the link is documented (seen in app 20.3155): if they change, a click still brings the app forward if its window is open. `claude://resume`, which takes Claude Code's own ID, wasn't used: it goes through the app's import of terminal sessions.
- **COM** (UI Automation): objects are called through their method tables in `internal/win/uia.go`, by positions read from UIAutomationCore.dll's type library; `win.UIA` and `win.Element` wrap them. The tab switch runs on its own goroutine, locked to its thread with COM in the multithreaded apartment (what UI Automation recommends for clients), so the tray's thread never waits on another program; only `CoInitializeEx` happens outside `internal/win`, through `x/sys/windows`.
- **The session list** (#140; `internal/tray/list.go` is its logic, `listwindow.go` its window, `internal/win/popup.go` and `listbox.go` the calls it needs): hovering over an icon, and clicking one that stands for several sessions, show the same list in Blip's own window: a row per session with its dot, its title and, on the right, its status. Clicking a row opens its session. It's drawn with GDI in the menu font, slightly bigger, and follows the apps' light or dark setting.
  - **Why its own window:** Windows' own hover text is plain text only, and a Windows menu takes over the mouse and keyboard while it's open, so it can't be shown for hovering.
  - **Its look** (#143): no headings, roomy rows, and each status in the color of its dot. The dots' own colors are too faint for text (yellow on light is 1.5:1), so `colors` in `list.go` has a shade of each for dark and light, all at least 4.5:1, highlighted or not (a test checks). A grayed row's status is gray too. The words alone say the status, so it doesn't depend on color.
  - **The highlight is a picture** (`roundedBox`, drawn with `Canvas.Picture`), since GDI's `RoundRect` has jagged corners. GDI+ draws smooth ones, but would need starting up and shutting down for this one shape.
  - **The rows are a standard list box** that Blip draws (`LBS_OWNERDRAWVARIABLE` with `LBS_HASSTRINGS`), so screen readers can read them and the arrow keys work. Drawing them in Blip's own window would need a hand-written UI Automation provider.
  - **Hovering never takes the focus.** The icons are added without `NIF_SHOWTIP`, so Windows sends `NIN_POPUPOPEN` and `NIN_POPUPCLOSE` instead of showing its hover text. The second is ignored, since the mouse may be on its way to the list: a 100 ms timer closes the list once the mouse has been away from the icon, the list and the gap between them for 300 ms.
  - **Reaching an icon with the keyboard opens nothing** on Windows 11 (#60), only Enter does.
  - **Clicking, or Enter on the icon, gives it the focus.** It closes with Esc, or when it loses the focus. A click on its own icon takes the focus first and only then arrives, so that click is ignored (`closedByClick`), or it would open the list again. If Windows refuses it the focus, the hovering rules apply.
  - **Rows keep their places while it's open**, each tied to its session ID, so a click opens the session the user aimed at. Only their text, dot and graying change. A session that closes stays, grayed, as **Closed**, and a new one shows the next time. The size is fixed too, with room for the widest status.
  - **If its window can't be made**, Windows' hover text (`overview.Tip`, 127 characters) and a plain Windows menu (`windowsMenu`, with only the sessions and **Exit**) are used instead. That text is always set, since the icon's name for screen readers comes from it (see below).
- **The right-click menu** (#45; `internal/tray/menu.go`) is the session list's window with every session in it, and Blip's settings below them. So it looks the same, and shares the code for drawing, the mouse, the keyboard and staying up to date.
  - **Why not a Windows menu**, which it was until #45: Windows draws those its own way and in one text color, they close at every click, and a row can't have several controls. Dark ones also needed undocumented functions.
  - **Its settings are all in one place, with no submenu:** a switch for each setting that's on or off, and for **Blinking dots** a dot per color. An outline (at least 3:1 against the row) means that color blinks. A switch that's on has the user's Windows accent color (`prefs.Accent`, from the undocumented `AccentPalette` value), in the shade Windows' own switches have. If that's less than 3:1 against the row it has the text's color, and if it can't be read it's Windows' default blue. The dots themselves don't blink there. Only screen readers are told what each one stands for; the README says it for everyone else.
  - **It stays open when a setting is changed**, and always has the focus, so it closes like a list that was clicked. It opens by the icon, whether with the mouse or the keyboard.
  - **Keyboard:** Up and Down go from row to row, and Enter or Space does what a click does. Left and Right go from dot to dot, and change the zoom.
  - **Screen readers** get each setting's name and value as its row's text, such as "Blinking dots, Thinking, on". A change replaces the text, so it's read again.
  - **A line between groups isn't a row**, but the top of the one below it (`listRow.line`), so the keyboard skips it. Clicking it does nothing.
- **Zoom** (#45; `internal/tray/zoom.go`) makes the session list and the menu bigger: 100, 125, 150, 175 or 200% (`prefs.Zooms`), on top of the display scaling. They're drawn as if the scaling were that much higher (`sessionList.dpi`), so nothing else has to know about it. The tray icons don't zoom, since Windows decides their size.
  - **Only zooms that fit the screen can be picked.** One fits if the menu does with 5 sessions, "+N more" and the settings, in the room beside the icon (`zoomFits`). A longer list is cut short instead. 100% is always allowed.
  - **What's saved is what the user picked.** If that stops fitting, such as on a laptop's own screen after undocking, the biggest that fits is used, and the picked one comes back when there's room.
  - **The menu changes size at once**, and its edge by the taskbar stays put. The − and + still move a little, so after a click on one, the mouse counts as on it until it has moved 6 px (`sessionList.stuck`). Otherwise a quick second click could hit something else.
- **They show 15 sessions at most** (`maxSessions`, #47, #140), the most urgent first, or as many as fit the screen beside the icon, with the settings if it's the menu. Then comes a grayed "+N more". The ones left out can't be opened from Blip until they move up the list. A session is grayed only if Blip has neither a process ID nor the Claude desktop app's ID for it (`canOpen`): the app's sessions in WSL have only the second.
- **The dot's ring** is light on a dark taskbar and near-black on a light one. (In the session list and the menu it follows their color instead.) `prefs.LightTaskbar` reads the taskbar's own setting, `SystemUsesLightTheme` under `HKCU\...\Themes\Personalize`, which is separate from the apps' one the session list and the menu follow; unreadable means dark. Windows broadcasts `WM_SETTINGCHANGE` when it changes, and the tray switches its icons then.
- **Display scaling can change while Blip runs** (#45), in Settings or by docking a laptop. `win.ScreenDPI` asks for the main screen's scaling each time with `GetDpiForMonitor`: `GetDpiForSystem` keeps the value from when the program started, `GetDpiForWindow` does the same for a hidden window, and for the taskbar's window it's about half a second late. `followTaskbar` compares it on `WM_SETTINGCHANGE`, `WM_DISPLAYCHANGE` and every refresh (at least once a second), makes the icons again if it changed, and closes an open list, whose size would be wrong. A list reads the scaling as it opens, and keeps to that one number (`sessionList.screen`) for as long as it's open.
- **Registry:** Blip's own settings live under `HKCU\Software\Blip`: `PinnedOnce` (and `PinnedOnce2` to `PinnedOnce5` for the other icons), `SingleIcon` (1 = the menu's **One icon per session** off: one icon for all sessions; missing = an icon per session, the default), and **Blinking dots**' `BlinkGreen` (**Done or stopped**), `SteadyYellow` (**Thinking**) and `SteadyRed` (**Needs your input or API error**) (each 1 = the user changed that color from its default: green steady, yellow and red blinking), and `Zoom` (in percent; missing = 100). The tray applies them all at once, without a restart. Two older values are no longer read, `DotOnly` (v0.4.0) and `ShowBlip` (the Blip tray style, dropped in #94); uninstall still removes them with the key. Pinning sets `IsPromoted` in `HKCU\Control Panel\NotifyIconSettings` **once** per icon (when Windows first records it) so a later choice by the user sticks: icon 1 is pinned; icons 2 to 5 copy icon 1's `IsPromoted`, so if the user moved Blip into the `^` overflow, they start there too. Start with Windows is the `Blip` value under `HKCU\...\CurrentVersion\Run`.
- **One tray icon per session**: up to 5 icons (`maxIcons` in `internal/tray`), IDs (`uID`) 1–5, never more. Windows keys each icon's taskbar setting (`NotifyIconSettings`, by exe path and `UID`) and its place on the taskbar to its ID, so reusing the same few IDs keeps both: an icon removed and added again returns to its old place. Each new ID went to the left of the ones before, so they sit 5 | 4 | 3 | 2 | 1 from left to right. **Windows has no API to place a tray icon**; Blip only picks which session each ID shows. `overview.Layout` hands them out by age (`claude.exe`'s start time, then session ID), so the **newest session is on the left**: icon 1 the oldest, icon 5 the newest; when a session closes, the newer ones move one icon along (to the right). Keeping each on its own icon would look the same, since Windows closes the gap an icon leaves, and Blip would have to remember which session had which (#47). A session that moves to another window has another `claude.exe`, so its dot can change place too (#88). With more than 5 sessions, icon 5 shows the newest ones together; with none, icon 1 shows Blip asleep, so the menu is always reachable. If the user drags the icons into another order, Windows keeps theirs and the newest-left order no longer holds. With **One icon per session** off, icon 1 shows everything. Blinking icons share one timer and frame, so they blink together. Every colored dot has a bright and a dim picture; the tray shows both only for the colors the user lets blink (`blinkFrames` in `internal/tray`), and the timer runs only while one of those is shown. With `NOTIFYICON_VERSION_4`, a click's `lParam` high word is the icon's ID, so a left-click opens that icon's session (the session list if it stands for several); a right-click on any icon shows the full menu.
- **An icon's name, which screen readers read** (#138, `renameIcon` in `internal/tray/tray.go`): Windows 11 names an icon after the text it was added with, then its own hover text if that's on (`NIF_SHOWTIP`). Changing the text doesn't change the first part, and Blip leaves the second off for the session list, so names used to stay as they started ("No sessions open" with a session thinking). So when the text changes, Blip hides the icon (`NIS_HIDDEN`) and shows it again, and Windows makes a new button with the right name, in the same place and with no visible gap. None of this is documented; it was measured on build 28000.
  - **Only while a screen reader is running** (`SPI_GETSCREENREADER`, checked at every refresh, under a microsecond), since nothing else needs the names. Narrator turns it on; one that doesn't still gets old names. When one starts, the next refresh puts them all right.
  - **Not while the taskbar has the keyboard:** a new button loses the focus, which jumps to the next item, and `NIM_SETFOCUS` doesn't bring it back. **Known limit:** a status that changes meanwhile keeps its old name until the user leaves the taskbar.
  - **What didn't work:** `NIF_SHOWTIP` gives the old text followed by the new, and Windows' hover text instead of Blip's list. Removing and adding the icon leaves a visible gap.
- **An icon that stands for several sessions is two overlapping dots** (`overview.Icon.Dots`, #47), whether it's icon 5 or the only one. The front dot is always the icon's oldest session, so that it's one particular session like every other dot; the back one is the most urgent of the rest. Each follows its own color's blink setting. **Known limit:** a session that needs the user may show only on the back dot, which is partly covered. In the session list and the menu each row is one session, so those keep the single dot.
- The tray re-adds its icons on the `TaskbarCreated` broadcast (Explorer restarted). If adding one fails (say, the taskbar isn't ready at sign-in), the next refresh, at most a second later, tries again.
- **Picking a picture** (`art.Dot`): the ready-made PNGs come in the sizes Windows asks for at its usual display scalings, 100% to 500%. A custom scaling can ask for any size from 16 to 80 px, and gets the nearest (the bigger, if halfway); Windows then scales it. So a picture's own size, not the size asked for, is what goes to `win.CreateIconFromBGRA`.
- Tray icons are 32-bit with **straight (not premultiplied) alpha**, built from BGRA bytes by `win.CreateIconFromBGRA`.
- Only one `blip-tray` runs per Windows session, enforced by the named mutex `Local\Blip.Tray` (`prefs.TrayMutex`). Uninstall holds it too, to keep a tray from starting. `blip-tray --quit` finds the running copy by its window class (`prefs.TrayClass`) and sends it `WM_CLOSE`.

## The two programs

| | `blip.exe` | `blip-tray.exe` |
|---|---|---|
| Windows subsystem | console | GUI (`-ldflags "-H=windowsgui"`) |
| Runs | per hook event, or by hand | continuously, one copy (named mutex) |
| Output | `install`/`uninstall` print to the terminal; `hook` prints **nothing** | none |

Why two: a GUI program can't print to the terminal or ask `y/N`, and a console program started at login flashes a window.

### Hard rules for `blip hook`

- **Always exit 0**, and recover from panics. A failing hook must never disturb Claude Code.
- **Print nothing** to stdout or stderr. On some events Claude Code passes hook output to the model.
- **Be fast**: Blip's own work stays under ~10 ms on top of the cost of starting a program (about 19 ms on a typical PC, which Blip can't change). No transcript parsing, no icon work, nothing slow. Finding `claude.exe` takes most of that (about 7.5 ms), so only a start, resume, prompt or `SessionEnd` looks it up (#88); tool events reuse it from the status file. The prompt's hook is `async`, so Claude Code doesn't wait for its lookup. Benchmarks: `go test -bench . ./internal/hook`.
- **In WSL the hooks run the same `blip.exe`**, as `blip hook --wsl <distro>` (#49), and the status file says which distro (`wsl`). Starting a Windows program from Linux adds about 19 ms: some 35 ms for a tool event and 42 ms for a prompt, against 16 and 23 ms on Windows. A name that can't be a distro's is dropped, since it goes into a path (`session.ValidDistro`).
- **Never wait long for another program** (#40): up to 500 ms each for the session's lock, for a status file in use, and for the rest of the input. Claude Code gives all `SessionEnd` hooks 1.5 s together.
- **Hooks of one session take turns** (`session.Lock`, the mutex `Local\Blip.Session.<session-id>`), so reading the status file, comparing and writing it is one step. It costs almost nothing when free. A hook that can't get the lock in time carries on without it: a possible clash is better than a lost event. The tray never takes it.
- **Stop reading the event at `tool_response`** (`tool_calls` in `PostToolBatch`), the tools' whole output, once the fields Blip needs are in, so its size doesn't matter. Fields after it, such as `tool_use_id`, aren't read; `agent_id` and `tool_input` come before it. The rest of the input is read and dropped after the status file is updated, so Claude Code doesn't get an error writing it. In any other field order the whole event is parsed.
- Start `blip-tray.exe` fully detached if it isn't running, so Claude Code never waits on it.
- Start programs that outlive us (the tray) **in their own exe's folder** (`cmd.Dir`), never the inherited one: Windows won't delete, rename or move a folder that is a running program's working directory, and a hook's is the user's project. `internal/setup` does the same (`detachedCommand`).
- **Start the tray with only the variables it needs** (#61, `prefs.TrayEnv`), or it keeps Claude Code's whole environment, API keys included, until it closes. `internal/setup` and `build.ps1` do the same. With Start with Windows, Windows starts it with the user's own variables, which aren't Claude Code's. It gets:
  - `LOCALAPPDATA`, to find Blip's folder (`home.Dir`), the same one as the program that started it. If it isn't set, the tray asks Windows.
  - `SystemRoot`, since many of Windows' own components are registered with it in their path, and Windows fills it in from the tray's environment.

## Files and data

- Status files are JSON, one per session, in `%LOCALAPPDATA%\Blip\sessions\`.
- **Write atomically** (`atomicfile.Write`): write to a temp file in the same folder, then rename over the target. Readers never see a half-written file.
- **The newest event wins** (#40): Claude Code runs hooks at the same time and sends no timestamp, so events are ordered by when their `blip.exe` started (`updated` in the status file). An older one that finishes later changes nothing except the open prompts and which window the dot goes with (next two points). A saved time in the future is ignored, since the clock must have been changed.
- **The dot goes with the window last used** (#88). A resumed session keeps its ID but has a new `claude.exe`, and the old one may still be running, in a hidden terminal say. So `SessionStart` and `UserPromptSubmit` tie the session to the `claude.exe` that sent them (`tie` in `internal/hook/hook.go`): `claudePid` and `claudeStarted` in the status file, which clicking the dot and the clean-up go by. No other event moves it, and a `SessionEnd` from another `claude.exe` is ignored, so closing the old window leaves the dot alone. In WSL, closing a window sends its `SessionEnd` when its `wsl.exe` has already gone, so it can't say which window it was: it's ignored while the session's own `wsl.exe` is running, and if that was only just closing, the clean-up removes the session within 5 s. `claudeAt` is when the event that last tied it started: an older one that finishes later doesn't move it back, but one overtaken only by other events still counts.
  - **Known limits:** a background subagent reporting back sends `UserPromptSubmit` too, so one in the old window moves the dot there until the next prompt in the new one. Tool events from the old window still change the dot's state. Closing the window the dot is tied to removes it even if the session is open in another; it comes back at the next event there.
- **The dot is red while any prompt is open** (#34, `internal/hook/prompts.go`). A session can have several at once: parallel tools, and subagents, each ask separately. So the status file lists them (`waiting`), each with its agent, tool and a hash of the tool's input (never the input, which may be private).
  - **What closes them:** the same tool finishing (`PostToolUse`) closes one, and so does it failing (`PostToolUseFailure`). `PostToolBatch` closes all of that agent's; it's the only event after a denied tool, but it waits for every tool running alongside. A new prompt from the user, `Stop`, `StopFailure` or `Interrupt` (Esc) closes the main conversation's. `Stop` closes subagents' too once no agents are running in the background; until then they're kept, since `background_tasks` may not name the agent that asked.
  - **Matching** is by agent, tool and input, because `PermissionRequest` has no `tool_use_id`. Questions and plans leave out the input, which changes once they're answered.
  - **Late events:** an event that a newer one overtook still opens or closes prompts, but only closes those older than itself. `closed` in the status file is when each agent's prompts were last closed together, so a late prompt that's already over isn't added.
  - **Approving a permission prompt sends no event** until the approved tool finishes (#98, checked in Claude Code 2.1.358). So while a session has open prompts, the tray also reads Claude Code's own file for it, `sessions\<pid>.json` in its config folder (`internal/overview/claudefile.go`). Its `status` is `waiting` until every prompt is answered, subagents' included, and then `busy`, and the dot turns yellow within a second. It's also `busy` just before a prompt opens, so it only counts if it changed (`statusUpdatedAt`) after every open prompt's hook started. The status file isn't changed: only hooks write it. That file isn't documented, so if it's missing or different the dot stays red until the tool finishes. Answering a question finishes its tool, so that has an event.
  - **`claude agents --json` wasn't used** instead, though it's documented: it starts all of Claude Code (about 0.3 s) each time.
  - **Known limits:** a prompt known only from a `Notification` (a sandboxed command's network access, an MCP server's question) doesn't say who asked, so any tool finishing closes it.
- **A turn ends with one of three events** (#35): `Stop`; `Interrupt`, for Esc or No at a prompt, saved as "stopped"; or `StopFailure`, for an API error, saved as "failed". A subagent's `StopFailure` is ignored: the main conversation goes on.
  - **An API error is red**, with its own label, **API error**: like a prompt, it needs the user, since Claude won't carry on by itself. It ranks with **Needs your input** and follows the same blinking setting. Claude Code retries first and sends nothing meanwhile, so the dot stays yellow until it gives up. The next prompt clears it. So does a background subagent that's still working (yellow): it reports back, and Claude tries again.
  - **Esc right after sending a prompt** shows "stopped" too, not the state from before the prompt: `Interrupt` looks the same early or late, and "stopped" is true.
  - **The prompt's hook is `async`.** Claude Code normally starts the turn only once the `UserPromptSubmit` hooks have finished. Esc before that cancels the prompt and sends nothing, so the dot stayed yellow. With `async` it doesn't wait for Blip. It's the only async hook.
  - **So a turn that ends at once can start its two hooks in either order.** Both events have the prompt's `prompt_id` (saved as `promptId`): if they match, the turn is over, whichever hook started last (`sameTurn` in `internal/hook/hook.go`). Without an ID, the newest wins as usual.
  - **Another program's `UserPromptSubmit` hook still makes Claude Code wait** (GitKraken's takes about 170 ms), and Esc during it sends no event. So while the last event is a `UserPromptSubmit`, the tray reads Claude Code's own file then too: `status` going back to `idle` after the prompt (or to `shell`, which is idle with a background shell running) means it was canceled, and the dot shows "stopped" within a second. If the file is missing or different, the dot stays yellow until the next prompt.
- **One event is one read** (#54): writing a status file changes the folder 3 or 4 times within a few milliseconds. So `Reader.Watch` waits until there's been no change for 20 ms, but at most 100 ms, or sessions that never stop writing would hold up every dot.
- **The tray also refreshes once a second**, not only when a status file changes (`Reader.Watch`). Esc rarely needs it now that it has an event (#35), but it stays: an approval, or a prompt canceled during another program's hook, shows only in Claude Code's own file (above), new titles and `/rename` are only in the history files, sessions whose `claude.exe` was killed send nothing (checked every 5 s), and an icon that couldn't be added is tried again.
- **Background agents keep the dot yellow** (#34): when Claude stops, `background_tasks` (Claude Code 2.1.145 or later; missing means none) lists what's still running. A subagent or workflow means yellow, since it reports back and Claude carries on, which ends in another `Stop`. A shell may run forever, so it doesn't count; nor do monitors and teammates, until #105 decides. Blip doesn't use `SubagentStop`: it lists the subagent that's finishing as still running.
- **Compacting isn't a new session** (#34): it sends a `SessionStart` with `source` `compact`, maybe in the middle of a task, which is ignored.
- **A blank chat in the VS Code extension's panel gets no dot until its first prompt** (#102). The extension starts a `claude.exe` as soon as the panel opens, before the user types or picks a recent chat, and picking one starts a second and leaves the blank one running until the panel closes. `/clear` in the panel leaves a blank chat too, so its dot goes until the next prompt. So `blip hook` ignores a `SessionStart` with `source` `startup` or `clear` when `CLAUDE_CODE_ENTRYPOINT` is `claude-vscode` (seen in extension 2.1.353). Resumed chats, and new or cleared sessions in any terminal, VS Code's included, get their dot at once. The same goes for `claude-desktop`, the Claude desktop app (#131), which may start a chat's `claude.exe` before its first prompt.
- **Try again when a file is in use:** Windows won't replace or delete a file while another program reads it, or always open one that's being replaced. `internal/atomicfile` retries for up to 500 ms, for status files and `settings.json` alike (#60). Reading a status file retries for about 20 ms, since the other sessions' dots wait for it.
- Treat unreadable or partial files as "skip for now", never as a crash.
- **A status file not named after the session ID inside it is ignored** (#41), such as a copy someone made. It would show the session twice, and files are deleted by session ID, so cleaning up an old copy would delete the live session's file.
- **Titles and folder names come from outside**, so `overview.Reader` makes each a single line without control characters before anything shows it.
- **A name set with `/rename` always beats a generated title** (#39), however long ago it was set. Claude Code currently writes the rename again beside each generated title, but that isn't documented, so reading only the end of a history file could miss it. `internal/transcript` reads each file in full once while the tray runs, then only the lines added since.
- **Titles of sessions in WSL** (#49, `internal/overview/wsl.go`) come from their history files at `\\wsl.localhost\<distro>\...`. Opening a file there starts a stopped distro, and doing so every second keeps it running, when it would otherwise stop after about 15 s. So Blip only reads while the session's own `wsl.exe` is running, and then shows the title it has, or the folder. It reads in the background, one read at a time per session, since a stuck distro would hold up every session's dot; a title shows about a second later than on Windows.
  - **The desktop app's sessions there** have no `wsl.exe` to check (#131), so Blip reads their titles for 10 s after each event (`distroInUse`). A name changed later shows at the next event, and after a restart the tray shows the folder until then.
  - **Known limit:** Claude Code's own file for a session (`claudefile.go`) is named after its Linux process ID, which Blip doesn't know. So in WSL, the dot stays red after an approval until the tool finishes, and Esc during another program's `UserPromptSubmit` hook leaves it yellow until the next prompt.
- Use `encoding/json` with explicit struct tags (`json:"sessionId"`).
- When editing a user's `settings.json`, keep every key Blip doesn't own, back the file up first, and make the change idempotent (running it twice changes nothing). Also (#37):
  - **Read it again after the question.** Install and uninstall work out the change to show it, but apply it to the file as it is when the user answers, so an edit saved meanwhile isn't lost (`applyLatest`); they say when that happened.
  - **Accept exactly what Claude Code accepts:** one JSON object, then only whitespace. Text after it, comments or trailing commas make Claude Code ignore the whole file, so Blip refuses to change it rather than drop the extra text. A UTF-8 byte order mark is fine (Claude Code accepts it) and is written back.
  - **Write through a symbolic link** to the file it points to, so the link stays (dotfiles repos). A hard link loses its other names: the atomic rename makes a new file (#96).
  - **Backups never overwrite each other:** `settings.json.blip-<date>-<time>.bak`, or `-2.bak`, `-3.bak`… if install and uninstall run in the same second (`writeBackup`).

### What Blip reads and stores

Everything stays on this PC. Update this list when a change adds to it.

**Stored by Blip:**

| Where | What |
|---|---|
| `%LOCALAPPDATA%\Blip\sessions\` | One file per open session: its ID, state, last event and prompt ID; the project folder; the history file's path; the process ID and start time of its `claude.exe` (or `wsl.exe`); the WSL distro; the Claude desktop app's ID for it; the open prompts, each with its agent, its tool and a hash of the tool's input; when things happened; and whether the tray failed to start |
| `%LOCALAPPDATA%\Blip\` | The programs, and `blip.log` and `blip.log.1`: errors only, which can include file paths and session IDs |
| Registry, under `HKCU` | Blip's settings (`Software\Blip`), Start with Windows, each icon's place on the taskbar, and the Installed apps entry |
| Claude Code's `settings.json`, on Windows and in WSL | Blip's hooks. Before changing a file, Blip saves a backup of all of it beside it, which stays after uninstall |
| `%TEMP%` | `blip-uninstall.log` after a failed uninstall, and for a moment the `blip.exe` that's uninstalling itself |

**Only read:**

| What | What Blip uses |
|---|---|
| Hook events from Claude Code | The fields in `hook.Event`. A tool's input is hashed and not kept, its output is dropped, and a notification's text is only searched for the word "permission" |
| Claude Code's history files | The sessions' titles, kept in memory. Each file is read whole once, then only what's added |
| Claude Code's `sessions\<pid>.json` | The session's ID and status, when that changed, and when the user last sent a prompt |
| Claude Code's version and environment | `claude --version` and `CLAUDE_CONFIG_DIR` when installing; `CLAUDE_CODE_ENTRYPOINT` and `CLAUDE_CODE_HOST_SESSION_ID` in a hook |
| Windows | Processes' names, parents and start times; windows, and the console's title and Windows Terminal's tab names when a session is clicked; light or dark, the accent color, display scaling and whether a screen reader is running; the list of WSL distros; where the user's folders are |

### Installing

- **Install and uninstall each plan, print, ask and then apply** (#53, `install.go` and `uninstall.go` in `internal/setup`). `planInstall` and `planUninstall` work out everything first and change nothing. `print` shows only what's in the plan, and `apply` does it. Planning and applying never print: they give each message to a `reporter`, which in a terminal prints it, since looking in WSL takes seconds and the user should see why.
- **Hooks run `blip.exe` without a shell** (#36): each entry in `settings.json` has `blip.exe`'s path as `command` and `"args": ["hook"]`. With `args`, Claude Code starts the program itself; without it, the command goes to Git Bash, or PowerShell if that's missing, whose rules differ and which break on characters Windows allows in user names (space, `&`, `'`, `(`, `$`).
  - **`args` came with Claude Code 2.1.139**, older than the version Blip needs (next point). Even older ones may run `blip.exe` with no arguments, so that exits 1, never 2: 2 from a hook blocks the user's prompt.
  - **Hooks from before this (`...blip.exe hook` in `command`) aren't recognized**, by install or uninstall: Blip was in beta with no public users. Remove them by hand, or each event runs Blip twice.
- **WSL is part of the one install** (#49, `internal/setup/wsl.go`). Claude Code in a WSL distro has its own `settings.json`, so install adds hooks to each distro that has a `~/.claude`, listed above the same question as everything else, and uninstall removes them the same way. There's no separate question or option.
  - **Finding distros:** Windows lists them in the registry (`HKCU\...\Lxss`). WSL 1 and the distros Docker, Rancher and Podman make for themselves are left out. The rest are started to look for Claude Code, which takes a few seconds.
  - **The file is only read and changed from inside the distro**, by short `/bin/sh` scripts run with `wsl.exe --exec`. Through `\\wsl.localhost`, Windows can't follow a Linux symbolic link, and a replaced file loses its permissions. The scripts write a new file, check its size and then rename it over the old one, so stopping halfway never leaves half a file.
  - **Each hook** has `/usr/bin/env` as `command` and `["WSLENV=CLAUDE_CODE_ENTRYPOINT:CLAUDE_CODE_HOST_SESSION_ID", "/mnt/c/.../blip.exe", "hook", "--wsl", "<distro>"]` as `args`. A Windows program only gets the Linux environment variables `WSLENV` names. Install and uninstall also recognize the list from before #131 (`wslPassOnOld`), or a changed one would leave the old hooks beside the new. `wslpath` gives `blip.exe`'s path, since `/mnt` can be changed.
  - **A distro that can't have hooks doesn't stop the install**, which says why: it doesn't start, it can't run Windows programs, its file is broken, or its `~/.claude` is a link to the Windows one (a file can only have one kind of hooks). Uninstall fails, naming the file, if it can't remove them, as on Windows. But a distro it can't look in at all only gets a note: Windows still lists one whose disk is gone, and hooks there can't run.
  - **Known limits:** only the distro's default user, and not a `CLAUDE_CONFIG_DIR` set inside WSL. A distro that gets Claude Code later needs another `blip install` (#134), and so does one that's renamed. VS Code's WSL extension isn't tested (#132).
  - **Claude Code in WSL started in the Windows user folder** (`/mnt/c/Users/<you>`, where `wsl` typed in PowerShell starts) takes the Windows `.claude/settings.json` for that folder's project settings, and shows `ENOENT` for every hook in it, Blip's included. The distro's own hooks still run, so the dot works. Claude Code has no setting for a hook that only runs on one system, and no path to `blip.exe` works in both, so it's only documented here. The messages are harmless, and starting Claude Code in any other folder, such as after `cd ~`, avoids them.
- **Blip needs Claude Code 2.1.335** (`setup.MinClaude`, #35), the first with `Interrupt`, which is how Blip knows about Esc. Older ones open a "Settings Warning" at every start, because the hooks name an event they don't know. `install` runs `claude --version` and prints a note if it's older or can't be found (normal with only the VS Code extension, which has its own `claude.exe`), but installs anyway: Claude Code usually updates itself.
- **Blip's home is `%LOCALAPPDATA%\Blip`**: programs, status files and the log. Uninstall deletes it.
- **Finding the folders:** a missing variable must never turn into a relative path, which would be in the user's project (#43). Only these two functions work the folders out. Nothing else reads the variables, except `prefs.TrayEnv`, which passes `LOCALAPPDATA` on to the tray.
  - Blip's home (`home.Dir`): `LOCALAPPDATA` if it's a full path, else Windows is asked (`SHGetKnownFolderPath`, about 5 ms, so only when needed; with the user's token, or Windows would trust a wrong `USERPROFILE`).
  - Claude Code's `settings.json` (`setup.SettingsPath`): `CLAUDE_CONFIG_DIR` if it's set, else `.claude` in `USERPROFILE` if that's a full path, else in the profile folder Windows gives (`GetUserProfileDirectory`).
  - If Windows can't say either, `install` and `uninstall` say how to fix it and change nothing (`setup.FindFolders`), `blip hook` does nothing (still exiting 0 and printing nothing), and the tray shows its error box and exits.
- `blip install` run from anywhere else (an unzipped download) **copies** `blip.exe` and `blip-tray.exe` there and points the hooks at that copy, so the download can be deleted (`internal/setup/copy.go`). It copies only files that are missing or differ, so installing a newer zip updates the programs even when the hooks are unchanged. A running tray is closed first (it locks its exe) and the new one started; if that hasn't appeared after 5 s, install warns but still succeeds. A running `blip.exe` (a hook) can't be overwritten but can be renamed: it's moved aside to `.old` and deleted later.
- **The exception, run in place:** already in `%LOCALAPPDATA%\Blip` (what `build.ps1` does).
- **winget installs are zip installs:** winget unzips Blip to a temp folder and runs `blip install --yes` there (see winget), so Blip has no code of its own for winget.
- **Double-click:** `blip.exe` with no arguments checks whether it has a console window of its own (`win.OwnConsole`: it's the only process attached, so Explorer started it). If so it runs `install` and waits for Enter before the window closes; from a terminal it prints usage.
- **Installed apps entry** (`internal/setup/apps.go`): `blip install` writes `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\Blip` (per user, no admin): name, version, publisher, icon, size, repo links, no Modify/Repair, and `UninstallString` `"…\blip.exe" uninstall` (`QuietUninstallString` adds `--yes`). It keeps the first `InstallDate`, and an install with nothing else to do still adds a missing entry. winget finds Blip by this entry too, to upgrade and uninstall it. Failing to write it is reported but not fatal.
- **Uninstall only says "Done" once everything is gone** (`internal/setup/uninstall.go` and `remove.go`, #44). After the question it works in this order: (1) remove the hooks; (2) close the tray and hold its single-instance lock until the end (`lockTray`), so no hook or sign-in starts another, and if the tray won't close within about 5 s, stop there, leaving the rest so the user can try again; (3) delete `%LOCALAPPDATA%\Blip` whole; (4) clear the registry, even if (3) failed: a tray still running could write its settings back, so this comes after (2).
- **How `blip.exe` deletes the folder it runs from:** Windows won't delete a running exe but will rename it, so it moves itself to `%TEMP%\blip-uninstall-<pid>.exe` (or next to Blip's folder if `%TEMP%` is on another drive), then deletes the folder, retrying for 5 s (`os.RemoveAll` doesn't follow links inside). A hidden PowerShell, run by its full System32 path with `-EncodedCommand`, deletes only that moved exe once `blip.exe` has exited; if that fails, an unused file stays in `%TEMP%`. Only a folder named `Blip` given as an absolute path is ever deleted (`canDeleteDataDir`).
- **A broken or unreadable `settings.json` doesn't stop uninstall:** it leaves the file alone, does every other step, then names the lines with a `blip.exe` command to delete by hand (`hooksLeft`, `blipLines`) and fails (exit 1). With no such lines it succeeds: nothing in the file runs Blip.
- **When uninstall fails** it says what's left and what to do, exits 1, and writes the same message to `%TEMP%\blip-uninstall.log` (Blip's own log is in the folder being deleted). The Installed apps entry goes even if the folder couldn't be deleted, since its `blip.exe` has moved. Run from Installed apps, `blip.exe` has a console of its own, so uninstall waits for Enter (not with `--yes`, which may be unattended).

## Errors

- Return errors; don't panic for expected failures (missing file, closed process, denied registry key).
- Add context when passing an error up: `fmt.Errorf("read status %s: %w", path, err)`.
- Panics are for programmer mistakes only. `blip hook` recovers from them (logs, exits 0); `blip-tray`'s `main` recovers panics on its own thread (logs, shows a box saying Blip crashed, exits).
- **Every goroutine starts with `defer logfile.Recover(then)`** (#42). Go can only recover a panic in the goroutine it happened in, so without this one would end the program unlogged. In the tray, `then` is `tray.Crash`: it closes Blip, so the next hook event starts a fresh one, and ends the program after 3 s if that didn't work. Never recover and carry on: the dots would stop changing. Fatal runtime errors (e.g. concurrent map writes) can't be recovered, so they aren't logged.
- **While the crash box is open, the tray's windows only handle closing** (`tray.Abandon`). The box keeps delivering messages to them, and handling the once-a-second refresh could panic again and take the box down. `main` stays locked to its thread, so `--quit`, install and uninstall can still close Blip then.

### The log file

- Errors that can't be shown go to **`%LOCALAPPDATA%\Blip\blip.log`** (`internal/logfile`), one line each: time, program and version, message. A panic's stack trace follows on indented lines. Only errors: a working Blip writes nothing.
- `blip hook` logs `hook.Handle`'s error and any recovered panic, still printing nothing and exiting 0. It only opens the file when something failed, so the fast path is unchanged.
- A tray that `blip hook` can't start is logged once per session, not at every event: `trayFailed` in the status file says it's been done.
- `blip-tray` logs startup failures (and still shows the message box, which now names the log), and failed clicks and menu actions (focusing a window, switching to its tab, Start with Windows).
- At 1 MiB the log moves to `blip.log.1`, replacing the older one, so it stays under about 2 MiB. Programs take turns (the mutex `Local\Blip.Log`) and check the size again first, or the second of two would replace the older half with the log just started. One that can't get its turn within 200 ms just adds to the full log.
- Logging never fails loudly: if the file can't be written, or Blip's folder can't be found, the entry is dropped.
- `blip install`/`uninstall` print errors to the terminal instead; a failed uninstall also writes its message to `%TEMP%\blip-uninstall.log` (see Installing).

## Style

- **`gofmt`** on every file; CI rejects unformatted code.
- **`go vet`** and **`staticcheck`** clean (`go tool staticcheck ./...`). CI and `build.ps1` both check.
- Names follow [Effective Go](https://go.dev/doc/effective_go#names) and [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments): short lowercase package names, no underscores, `MixedCaps`, no stutter (`session.File`, not `session.SessionFile`). **Exception:** constants in `internal/win` keep Windows' own names (`WM_CLOSE`, `SW_RESTORE`), so they can be looked up in Microsoft's docs.
- Every exported identifier has a doc comment starting with its name.
- Keep code plain. Add a short comment where a Go idiom or a Windows quirk isn't obvious from the code.
- **American English** everywhere: code, comments, docs and what users see ("color", "gray", "behavior").
- **Comments about open work name their GitHub issue:** `// Issue #63: <short note>`, never a bare `TODO`. Remove the comment in the change that fixes it. See `CONTRIBUTING.md`.
- **Security problems never go in public.** The repo is public, so a problem someone could exploit stays out of issues, code comments, commits and pull requests: it goes in a private GitHub security advisory until the fix is released (`SECURITY.md`).
- Line endings are LF in the repo (`.gitattributes`).

## Testing

- `go test ./...` runs everything. The project is Windows-only, so tests and CI run on Windows.
- Prefer table-driven tests for anything with several cases (hook event → state, title selection, icon fitting).
- Sample inputs (hook payloads, transcript snippets, PNGs) go in the package's `testdata/`.
- **An error while setting up stops the test** with `t.Fatal`, and is never ignored: otherwise the test fails later for a reason that isn't the real one, or passes. Steps used often have a small helper that calls `t.Helper()`, such as `writeFile` and `readFile` in `internal/setup`.
- Tests give functions a `t.TempDir()` to work in. To point Blip itself at another folder, set `LOCALAPPDATA` and `CLAUDE_CONFIG_DIR` to full paths. With `LOCALAPPDATA` empty or relative, Blip uses the **real** folder, so a test that does that may only look at the path.
- Code that needs real windows, the tray or the registry is kept thin and checked by hand (Manual tests); the logic around it is pulled out into plain functions that can be unit tested. The session list's window is tested too, off screen and without the focus (`internal/tray/listwindow_test.go`). Each test makes its own window and destroys it, since only the thread that made a window can use it: sending to one whose thread has moved on waits forever.
- **The tray reaches Windows and the settings through two interfaces** (#54, `internal/tray/desktop.go`): `desktop` for the taskbar, timers, the focus and the plain Windows menu, and `preferences` for Blip's settings and the ones of Windows it follows. The tests give it fakes, so they can click icons and change settings without touching the real ones. Calls about the list's own window, which the tests have too, go straight to `internal/win`.
- **Install and uninstall reach the tray and the registry, and delete Blip's folder, through `setup.System`** (#53). `cmd/blip` passes the real one, `setup.ThisPC()`, and every test a fake. `failures_test.go` checks the order of the steps and what's left when one fails.
- **Everything install and uninstall print is compared with files** in `internal/setup/testdata/output/` (`TestOutput`). After changing the text on purpose, write them again with the command in the test's comment and check the difference.

## Building

- `.\build.ps1` builds both programs for the current processor and installs them to `%LOCALAPPDATA%\Blip`. `-Arch x64|arm64` overrides the processor.
- `build.ps1` first fails on unformatted code (`gofmt -l`), then runs `go vet`, `staticcheck` and `go test` for this PC's processor, then builds into `dist\<arch>\` (gitignored). CI runs the same checks, plus two that `build.ps1` leaves out: the race detector, which on Windows only works on x64 and needs a C compiler, and `govulncheck`, which needs the internet.
- **It leaves the shell as it was** (#59), even when it fails: the environment variables it sets and the current folder are put back in a `finally`. It checks only the folders `go list` gives, so not other worktrees in `.claude\worktrees`, and starts the tray in Blip's own folder, or Windows would keep the checkout locked. While the tray starts, the variables it doesn't need are removed, then put back.
- Build settings: `CGO_ENABLED=0`, `GOOS=windows`, `GOARCH=amd64|arm64`, `-trimpath`, `-ldflags "-s -w"` (plus `-H=windowsgui` for the tray).
- **Program icon** (what Explorer and Task Manager show): `cmd/blip/` and `cmd/blip-tray/` each hold committed `rsrc_windows_amd64.syso` and `rsrc_windows_arm64.syso` files, which `go build` links in by itself. Icon only: no manifest (DPI is set in code) and no version info (it would go stale). They're made by `tools/appicon` (outlined Blip at 16–256 px, nearest-neighbor, no dot) and then `go-winres`, run by pinned version with `go run`, so it isn't in `go.mod`.
  - **The white outline** is there because his coat is nearly the color of a dark window, so without it only his markings show (#63).
  - **Two pieces of art:** pixel art stays sharp only when it's enlarged by whole numbers, and the 18 px wide Blip in `icons/24/blip-outline.png` would blur at 16 px and fill little more than half of 32 px. So 16, 32, 48 and 64 px use `icons/16/blip-outline.png`, 16 px wide with a slightly smaller face, and the other sizes use the first, which has more detail.
- The version is `git describe --tags --always --dirty`, stamped into both programs with `-X main.version=...`.
- Releases are built by GitHub Actions, not by hand.

### Making the art

Blip draws no art while it runs: every dot is a committed PNG in `assets/icons/dot/<size>/`, 100 at each of 12 sizes (`art.Sizes`).

- **Names:** the color (`gray`, `green`, `yellow`, `red`), `-dim` for the frame it blinks with, then what it's shown on: `-on-dark` has a light ring, `-on-light` a near-black one. Two dots are named front first, such as `green-over-yellow-dim-on-dark`: 43 pairs, every one but a bright and a dim dot of the same color, which never show together.
- **To change them,** change `tools/appicon` (the colors are at the top of `dot.go`), run the commands in its `main.go`, and commit the results: `assets/icons/dot/`, `docs/readme-images/` and the `.syso` files. Tests compare the committed dots and the icon in the `.syso` files with what the tool draws, so CI fails if they don't match.
- **The README's dots** are the 48 px ones, shown smaller. It picks with `<picture>`: `-on-dark` for GitHub's dark mode, `-on-light` for light mode. Any new README picture with an outline needs both.
- **The README's animated Blip** (`docs/readme-images/blip-*.gif`) is also made by the tool: `assets/icons/24/blip-outline.png` (Blip with a 1 px white outline) enlarged by whole pixels, with a green dot in his corner switching between bright and dim, 560 ms each, looping. `blip-light.gif` has the outline recolored near-black. It's written with the standard library's `image/gif`, and fails rather than change the art if the art ever has partly transparent pixels or more than 255 colors, which a GIF can't show.
- **`showcase.gif` and the app icons** (`works-in-*.png`) aren't made by the tool, so they don't change with the art. They're made in a separate, private repo of the maintainer's, which draws its own copy of the dots and the session list; its README says how. When Blip's look or the apps it works in change, update them there and copy the new files here. The icons are one file each for light and dark pages: the ring around the check mark is see-through, and the name is a gray that reads on both. The videos on rburke.dev come from there too.
- **`tools/appicon` stays** (#111), though it only runs when the art changes: the tests need it to check the committed files.

`claude-logo.png`, the Claude logo in the README's intro, isn't made by the tool. It has empty space below so `align="absmiddle"` lines its letters up with the sentence. How much is worked out for `height="22"` in an `<h3>`, so changing the text size or the height means working it out again. It's all orange so one file reads on light and dark pages: GitHub doesn't switch `<picture>` versions when its theme changes until the page reloads, which left white letters on a white page. README only, never part of Blip's art.

## CI

`.github/workflows/ci.yml` runs on every push and pull request to `main`, and by hand (`workflow_dispatch`):
- The `build` job, on `windows-latest`: `gofmt -l`, `go vet`, `staticcheck`, `govulncheck`, `go test -race`, then builds both exes for x64 and ARM64 with the same settings as `build.ps1`. The exes are kept as 7-day artifacts (`blip-x64`, `blip-arm64`).
- **The tests run with the race detector**, which reports goroutines using the same data without taking turns. It only sees code the tests run.
- **A `govulncheck` finding fails the check**, so it blocks merging and releases, even when the change didn't cause it. If the problem is in Go itself, raise the version in `go.mod`.
- ARM64 is only cross-compiled; it's tested by hand on an ARM64 PC.
- Go's version comes from `go.mod`.
- **Security:** the token is read-only (`permissions: contents: read`), checkout doesn't keep credentials, and every action is pinned to a full commit SHA with its tag in a comment. To update an action, look up the new release's commit and change both.
- A newer push to the same branch cancels the older run, so stale runs don't pile up.
- **Pull requests that only change `.md` files skip `build`.** A quick job before it, `changes`, compares the files. Pushes to `main` and releases always run everything, so a docs change still gets the full checks once it's merged.
  - **Not with `paths-ignore`:** that skips the whole workflow, and the required check would stay pending and block the merge. GitHub counts a skipped job as passed.
  - **If in doubt, `build` runs**, such as when `changes` fails, since a skipped `build` would let unchecked code merge.
  - **Only `.md` files**, not all of `docs/`: `tools/appicon` makes some of the pictures there. A test that reads an `.md` file wouldn't run on these pull requests.
- **The check is named `build`.** The `main` ruleset requires it, so a pull request can't merge until it passes. (When `release.yml` runs this workflow, the same job shows as `ci / build`; don't make that one required, it never runs on pull requests.) Renaming the job means updating the ruleset too.

## Repo rules

- **`main`** (ruleset `main`, no bypass): changes only by pull request, with `build` passing; no deletion or force push. Pull requests need 0 approvals, since a sole maintainer can't approve their own.
- **Release tags** (ruleset `release tags`, `v*`): only a Repository admin can create them; they can't be moved, deleted or force-pushed.
- **Outside contributors:** workflows on their pull requests run only after a maintainer approves.
- **Environment `release`:** required reviewer RyanDBurke, `v*` tags only, no admin bypass (see Releases).

## Releases

How a change gets from a pull request to a release:

- **Pull requests merge to `main` as soon as they're done**, not held for a release. `main` should always be ready to release, so unfinished work stays on its own branch.
- **A milestone holds the issues a release waits for**, and is named after its version. The release also includes everything else merged to `main` by then. The exception is **Post v1.0**: ideas for after v1.0.0, which no release waits for.
- **Every release is tagged on `main`; there are no release branches.** A fix for a released version goes to `main` like any other change and ships in the next version. Only the latest release gets security fixes (`SECURITY.md`).

### Making a release

Only the maintainer can do this.

1. Check that every issue in the milestone is closed. Move any that won't be finished to the next one.
2. Tag `main` and push the tag: `git fetch origin`, `git tag v0.3.0 origin/main`, `git push origin v0.3.0`.
3. When the run shows **Waiting for review**, open it → **Review deployments** → **release** → **Approve and deploy**.
4. Once the release is published, close the milestone.

### The release workflow

`.github/workflows/release.yml` runs when a tag like `v0.1.0` is pushed:
1. Runs `ci.yml` itself (`workflow_call`), so a release gets exactly the same checks, tests and builds as every push.
2. A second job on `ubuntu-latest` (cheaper; no Windows needed) fails unless the tagged commit is on `main`, zips each processor's two exes as `Blip-<version>-x64.zip` and `Blip-<version>-arm64.zip` (`<version>` is the tag without the `v`), writes `SHA256SUMS.txt`, and creates the GitHub Release with generated notes.
3. Tags `v0.*` and any tag with a suffix (`v1.0.0-rc1`) are marked pre-releases.

- Only the release job gets `contents: write`; everything else is read-only.
- **The release job runs in the `release` environment:** it waits until the maintainer approves the run (required reviewer; self-review allowed, since the maintainer pushes the tags; no admin bypass), and the environment accepts only `v*` tags. Secrets for publishing (e.g. a winget token) belong in this environment, nowhere else.

## winget

Blip's winget ID is `RyanDBurke.Blip`. It isn't in the catalog yet: the first submission, microsoft/winget-pkgs#509929 (`v0.6.0`), was closed on 2026-12-19, and Blip will be submitted again with a later version (#50).

The maintainer submits new versions, from their own fork; contributors don't need to do any of this.

- **Manifests:** three YAML files (version, installer, `locale.en-US`), schema 1.28.0 (what winget-pkgs asks for): `InstallerType: zip`, `NestedInstallerType: exe` running `blip.exe install --yes` (so `winget install` is the whole install), `Scope: user`, `ProductCode: Blip` (Blip's Installed apps key, which is how winget finds it to upgrade, and to uninstall with its `QuietUninstallString`), no moniker, one installer each for x64 and arm64 pointing at the release zips, with their SHA256 from `SHA256SUMS.txt` (uppercase). Once Blip is in the catalog, the published ones are in microsoft/winget-pkgs under `manifests/r/RyanDBurke/Blip/<version>/`.
- **New version:** copy the previous version's folder from winget-pkgs (until Blip is in the catalog, the files in microsoft/winget-pkgs#509929) into `dist\winget\` (gitignored), change `PackageVersion`, both `InstallerUrl`s and `InstallerSha256`s, `ReleaseDate` and `ReleaseNotesUrl`, then:
  1. `winget validate --manifest <folder>`.
  2. Test: `winget install --manifest <folder>` (needs `winget settings --enable LocalManifestFiles`, run once as admin), check `& "$env:LOCALAPPDATA\Blip\blip.exe" version`, then `winget uninstall --product-code Blip` (a local-manifest install isn't found by `--id`). It's a real install: set `CLAUDE_CONFIG_DIR` to a test folder first and back up Blip's folder and registry keys (Manual tests). SmartScreen warns here, since winget marks local-manifest downloads as from the internet; someone has to click **Run anyway**. Downloads from winget's catalog are marked trusted instead.
  3. Submit from the fork `RyanDBurke/winget-pkgs`, without cloning it (it's huge): through GitHub's API, create blobs for the three files, a tree on upstream `master`'s tree, one commit (`New version: RyanDBurke.Blip version X.Y.Z`; first time was `New package: …`), and a branch `RyanDBurke.Blip-X.Y.Z`; then `gh pr create -R microsoft/winget-pkgs --head RyanDBurke:RyanDBurke.Blip-X.Y.Z --base master`, filling in winget-pkgs' PR template.
  4. Microsoft's 10 validation steps run (installation validation took ~1 h), then a volunteer moderator approves; it merges itself.
- Automating this from `release.yml` is #51.

## Manual tests

Testing install, uninstall or winget behavior by hand can change your own Blip and Claude Code setup. To keep it safe:
- Point Blip elsewhere: set `LOCALAPPDATA` (Blip's folder) and `CLAUDE_CONFIG_DIR` (Claude Code's `settings.json`) to folders in a scratch directory for the test's shell. Use full paths: an empty or relative `LOCALAPPDATA` means your real one.
- Shared anyway, since they're per-user registry keys: `HKCU\Software\Blip` (its `PinnedOnce` value is normally 1), `HKCU\...\Run\Blip`, `HKCU\...\Uninstall\Blip`. Read them before and put them back after. The tray is single-instance, so a test closes the real one.
- Afterward: `.\build.ps1`, then `& "$env:LOCALAPPDATA\Blip\blip.exe" install --yes` (`--yes` in case `build.ps1` ran where nobody can answer its install question), and check the hooks in `~\.claude\settings.json` run `%LOCALAPPDATA%\Blip\blip.exe` and the tray runs from there.
- **WSL:** `CLAUDE_CONFIG_DIR` doesn't apply there, so answering yes to a test build's `blip install` changes the real `~/.claude/settings.json` in every distro. To test only the scripts, in a temporary folder in a distro: `$env:BLIP_TEST_DISTRO = "Ubuntu"; go test ./internal/setup -run InWSL`. CI has no distro, so it skips that test.
- Some things can only be checked by hand: clicks in Settings, prompts typed into Claude Code, and anything on a real ARM64 PC. If you couldn't check one that your change affects, say so in the pull request.
- **Several sessions without opening them**: write fake status files to `%LOCALAPPDATA%\Blip\sessions\` named `<sessionId>.json`, with no `claudePid` and a recent `updated` (the clean-up keeps those for 12 hours), as UTF-8 without a BOM (Windows PowerShell's `Set-Content -Encoding utf8` adds one; use `[IO.File]::WriteAllText` with `UTF8Encoding($false)`), and delete them afterward. Give each a `cwd` (its title) and a `claudeStarted` (the order icons are handed out).
- **Reading the tray without a screen:** UI Automation lists the taskbar's tray buttons (`Shell_TrayWnd`'s descendants) with their hover text as the name and their position, so a script can check which icons show what. The names are only kept current while a screen reader is running (#138), so start Narrator first: without one, a name is the text its icon was added with. Windows' records of each icon are in `HKCU\Control Panel\NotifyIconSettings` (`ExecutablePath`, `UID`, `IsPromoted`, `InitialTooltip`).
