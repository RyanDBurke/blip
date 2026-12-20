<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/readme-images/blip-dark.gif"><img src="docs/readme-images/blip-light.gif" width="192" alt="Blip, a pixel-art French bulldog, with a blinking green dot"></picture>
</p>

<h1 align="center">Blip</h1>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="License: MIT"></a>
  <a href="https://github.com/RyanDBurke/blip/actions/workflows/ci.yml"><img src="https://github.com/RyanDBurke/blip/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/RyanDBurke/blip/releases"><img src="https://img.shields.io/github/v/release/RyanDBurke/blip?include_prereleases" alt="Latest release"></a>
  <img src="https://img.shields.io/badge/platform-Windows%20only%20(x64%20%7C%20ARM64)-0078D6" alt="Platform: Windows only (x64 | ARM64)">
</p>

<p align="center">
  Blip, a french bulldog who sits on your Windows taskbar, monitors your open command-line
  <a href="https://claude.com/claude-code"><img src="docs/readme-images/claude-logo.png" height="21" align="absmiddle" alt="Claude Code" title="Claude Code"></a> sessions, and gives you updates at a glance.
</p>

<table align="center">
  <tr><td><picture><source media="(prefers-color-scheme: dark)" srcset="docs/readme-images/dot-done-dark.png"><img src="docs/readme-images/dot-done-light.png" width="14" align="absmiddle" alt=""></picture> Private</td><td><picture><source media="(prefers-color-scheme: dark)" srcset="docs/readme-images/dot-done-dark.png"><img src="docs/readme-images/dot-done-light.png" width="14" align="absmiddle" alt=""></picture> Lightweight</td></tr>
  <tr><td><picture><source media="(prefers-color-scheme: dark)" srcset="docs/readme-images/dot-done-dark.png"><img src="docs/readme-images/dot-done-light.png" width="14" align="absmiddle" alt=""></picture> No network calls</td><td><picture><source media="(prefers-color-scheme: dark)" srcset="docs/readme-images/dot-done-dark.png"><img src="docs/readme-images/dot-done-light.png" width="14" align="absmiddle" alt=""></picture> 7 MB app size</td></tr>
  <tr><td><picture><source media="(prefers-color-scheme: dark)" srcset="docs/readme-images/dot-done-dark.png"><img src="docs/readme-images/dot-done-light.png" width="14" align="absmiddle" alt=""></picture> No Claude tokens used</td><td><picture><source media="(prefers-color-scheme: dark)" srcset="docs/readme-images/dot-done-dark.png"><img src="docs/readme-images/dot-done-light.png" width="14" align="absmiddle" alt=""></picture> About 30 MB of RAM</td></tr>
</table>

<p align="center">
  <img src="docs/readme-images/showcase.gif" width="800" alt="Three Claude Code sessions open in Windows Terminal, and each gets its own dot in the taskbar, yellow while Claude is thinking. Meanwhile, the person works in their browser. One dot turns green when its session is done; another turns red because Claude needs their input. Hovering over the red dot shows its session's name and status, and clicking it opens that session's tab. Once they answer, the dot turns yellow, and then all three turn green. It ends with the apps Blip works in: PowerShell, Command Prompt and VS Code.">
</p>

## Table of contents

- [What the dot means](#what-the-dot-means)
- [Using Blip](#using-blip)
- [Requirements](#requirements)
- [Install](#install)
  - [With winget (coming soon)](#with-winget-coming-soon)
  - [From GitHub Releases (recommended)](#from-github-releases-recommended)
  - [What installing changes](#what-installing-changes)
- [Uninstall](#uninstall)
- [How it works / Privacy](#how-it-works--privacy)
- [Troubleshooting](#troubleshooting)
- [For developers](#for-developers)
- [License](#license)

---

## What the dot means

Each Claude Code session gets its own dot in your taskbar, the newest on the left. With more than five sessions, the leftmost dot stands for the newest ones together and shows the most urgent of them.

| Dot | Status | Meaning | Blip with dot |
|---|---|---|:---:|
| <picture><source media="(prefers-color-scheme: dark)" srcset="docs/readme-images/dot-needs-dark.png"><img src="docs/readme-images/dot-needs-light.png" width="24" alt="Red dot"></picture> | **NEEDS YOUR INPUT** | A permission prompt, a question or a plan is waiting for you | <picture><source media="(prefers-color-scheme: dark)" srcset="docs/readme-images/state-needs-dark.png"><img src="docs/readme-images/state-needs-light.png" width="48" alt="Blip with a red dot"></picture> |
| <picture><source media="(prefers-color-scheme: dark)" srcset="docs/readme-images/dot-working-dark.png"><img src="docs/readme-images/dot-working-light.png" width="24" alt="Yellow dot"></picture> | **THINKING...** | Claude is thinking | <picture><source media="(prefers-color-scheme: dark)" srcset="docs/readme-images/state-working-dark.png"><img src="docs/readme-images/state-working-light.png" width="48" alt="Blip with a yellow dot"></picture> |
| <picture><source media="(prefers-color-scheme: dark)" srcset="docs/readme-images/dot-done-dark.png"><img src="docs/readme-images/dot-done-light.png" width="24" alt="Green dot"></picture> | **DONE** / **STOPPED** | Claude is ready for the next prompt / you pressed `ESC` | <picture><source media="(prefers-color-scheme: dark)" srcset="docs/readme-images/state-done-dark.png"><img src="docs/readme-images/state-done-light.png" width="48" alt="Blip with a green dot"></picture> |
| <picture><source media="(prefers-color-scheme: dark)" srcset="docs/readme-images/dot-sleeping-dark.png"><img src="docs/readme-images/dot-sleeping-light.png" width="24" alt="Gray dot"></picture> | **READY** / **SLEEPING** | A new session is waiting for its first prompt, or no Claude Code sessions are open | <picture><source media="(prefers-color-scheme: dark)" srcset="docs/readme-images/state-sleeping-dark.png"><img src="docs/readme-images/state-sleeping-light.png" width="48" alt="Blip with a gray dot"></picture> |

## Using Blip

- **Hover** over a dot to see its session and status. A dot that stands for several sessions lists them, most urgent first.
- **Left-click** a dot to bring its session's window to the front, switching to its tab in Windows Terminal. If it stands for several sessions, pick one from the menu.
- **Right-click** any dot for all your sessions and Blip's settings:

| Setting | What it does | &nbsp;&nbsp;&nbsp;&nbsp;Default&nbsp;&nbsp;&nbsp;&nbsp; |
|---|---|---|
| **Select tray icon** | **Single dot**, or **Blip with dot**: Blip with a small dot in his corner | <picture><source media="(prefers-color-scheme: dark)" srcset="docs/readme-images/dot-sleeping-dark.png"><img src="docs/readme-images/dot-sleeping-light.png" width="14" align="absmiddle" alt="Single dot" title="Single dot"></picture> |
| **One icon per session** | Gives each session its own dot. Untick it for one dot showing the most urgent status | On |
| **Blinking dots** | Picks which dots blink: <picture><source media="(prefers-color-scheme: dark)" srcset="docs/readme-images/dot-needs-dark.png"><img src="docs/readme-images/dot-needs-light.png" width="14" align="absmiddle" alt="Red dot"></picture> **Needs your input**, <picture><source media="(prefers-color-scheme: dark)" srcset="docs/readme-images/dot-working-dark.png"><img src="docs/readme-images/dot-working-light.png" width="14" align="absmiddle" alt="Yellow dot"></picture> **Thinking**, <picture><source media="(prefers-color-scheme: dark)" srcset="docs/readme-images/dot-done-dark.png"><img src="docs/readme-images/dot-done-light.png" width="14" align="absmiddle" alt="Green dot"></picture> **Done or stopped** | <picture><source media="(prefers-color-scheme: dark)" srcset="docs/readme-images/dot-needs-dark.png"><img src="docs/readme-images/dot-needs-light.png" width="14" align="absmiddle" alt="Red dot"></picture> Enabled<br><picture><source media="(prefers-color-scheme: dark)" srcset="docs/readme-images/dot-working-dark.png"><img src="docs/readme-images/dot-working-light.png" width="14" align="absmiddle" alt="Yellow dot"></picture> Enabled<br><picture><source media="(prefers-color-scheme: dark)" srcset="docs/readme-images/dot-done-dark.png"><img src="docs/readme-images/dot-done-light.png" width="14" align="absmiddle" alt="Green dot"></picture> Disabled |
| **Start with Windows** | Starts Blip when you sign in | Off |

**Exit** closes Blip only until a Claude Code session next does something, such as when you send a prompt; then he comes back. To remove him for good, [uninstall](#uninstall) him.

## Requirements

- Windows 11, x64 or ARM64 (e.g. Snapdragon PCs). Windows 10 may work but isn't tested.
- **Windows only:** Blip doesn't run on macOS or Linux, including Apple Silicon Macs.
- Claude Code, run in Windows Terminal, the classic console or VS Code's terminal.

There's nothing else to install: Blip is two small programs with no runtime.

## Install

### With winget (coming soon)

*Coming soon. For now, install it [from GitHub Releases](#from-github-releases-recommended).*

In a terminal:

```powershell
winget install RyanDBurke.Blip
```

That's the whole install. winget doesn't ask before it adds Blip's hooks to Claude Code's settings; see [what it changes](#what-installing-changes).

### From GitHub Releases (recommended)

1. Download the zip for your PC from the [latest release](https://github.com/RyanDBurke/blip/releases):
   - `Blip-<version>-x64.zip` for most PCs
   - `Blip-<version>-arm64.zip` for ARM PCs (e.g. Snapdragon). Not sure? Settings → System → About → **System type**.
2. Unzip it anywhere and double-click **`blip.exe`**.
3. Blip shows what it will change and asks before changing anything. Type `y` and press Enter.

You can delete the zip and the unzipped folder afterward.

**If you see "Windows protected your PC":** Blip isn't code-signed, so Windows SmartScreen may warn you the first time you run it. Click **More info** → **Run anyway**. You can check your download against `SHA256SUMS.txt` on the release page:

```powershell
Get-FileHash .\Blip-<version>-x64.zip
```

### What installing changes

Blip copies itself to `%LOCALAPPDATA%\Blip` and adds its hooks to Claude Code's settings (`%USERPROFILE%\.claude\settings.json`, or the one in `CLAUDE_CONFIG_DIR`), keeping everything else in the file as it is, and backs the file up first. The hooks work straight away, in sessions that are already open too: Blip appears in the tray the next time a session does something.

## Uninstall

If you installed with winget, in a terminal:

```powershell
winget uninstall RyanDBurke.Blip
```

However you installed, you can also open **Settings → Apps → Installed apps**, find **Blip**, and choose **Uninstall**. Or, in a terminal:

```powershell
& "$env:LOCALAPPDATA\Blip\blip.exe" uninstall
```

Uninstalling removes Blip's hooks from `settings.json` (backing the file up first, changing nothing else), the Start with Windows entry, Blip's saved settings in the registry and its Installed apps entry, closes Blip, and deletes the `%LOCALAPPDATA%\Blip` folder. A window shows what will be removed and asks first, except with winget, which doesn't ask.

If something can't be removed, such as a file another program is using, Blip says what's left and what to do. The message is also saved in `%TEMP%\blip-uninstall.log`.

Run from a terminal, `blip.exe install` and `blip.exe uninstall` both accept `--yes` to skip the question.

## How it works / Privacy

Blip makes **no network connections**. Everything stays on your PC:

<!-- Issue #60: incomplete about what is read and stored -->
- Claude Code's hooks tell Blip about each session event (which session, which event). Blip keeps one small status file per session in `%LOCALAPPDATA%\Blip\sessions\`, and deletes it when the session ends.
- To show session titles and notice when you press Esc, Blip reads the end of each session's history file, which Claude Code keeps in `%USERPROFILE%\.claude\projects\`. It never changes those files.
- If something goes wrong, Blip writes the error to `%LOCALAPPDATA%\Blip\blip.log`. Nothing else is logged.

Blip doesn't use your Claude tokens: he never calls Claude, and his hooks add nothing to your conversations. Each hook takes about 20–25 ms (measured on one PC), mostly Windows starting the program, and runs when you send a prompt, after each tool call, and when Claude stops or needs you. It doesn't affect how fast Claude writes its replies.

## Troubleshooting

- **Blip doesn't appear.** Check that the install finished, then start a new Claude Code session and send a prompt. If Blip is hidden behind the `^` arrow, drag him onto the taskbar. Each session's dot is a separate icon to Windows: the others first appear wherever the first one is, and after that each stays where you put it.
- **Something looks wrong.** Look in `%LOCALAPPDATA%\Blip\blip.log` and include it when you [open an issue](https://github.com/RyanDBurke/blip/issues).

## For developers

Want to help improve Blip? You need [Go](https://go.dev/dl/) (the version in `go.mod`). From the repo root, in PowerShell:

```powershell
.\build.ps1             # check, test, build for this PC and install it
.\build.ps1 -NoInstall  # just build, into dist\
.\build.ps1 -Arch arm64 # build for the other processor
```

[`CONTRIBUTING.md`](CONTRIBUTING.md) explains how to report bugs and send changes. How the code is organized, and its conventions, are in [`docs/architecture.md`](docs/architecture.md).

## License

[MIT](LICENSE)
