<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/readme-images/blip-dark.gif"><img src="docs/readme-images/blip-light.gif" width="192" alt="Blip, a pixel-art French bulldog, with a blinking green dot"></picture>
</p>

<h1 align="center">Blip</h1>

<p align="center">
  <img src="https://img.shields.io/github/downloads-pre/RyanDBurke/blip/total">
  <a href="https://github.com/RyanDBurke/blip/releases"><img src="https://img.shields.io/github/v/release/RyanDBurke/blip?include_prereleases" alt="Latest release"></a>  
  <br>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="License: MIT"></a>
  <a href="https://github.com/RyanDBurke/blip/actions/workflows/ci.yml"><img src="https://github.com/RyanDBurke/blip/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <img src="https://img.shields.io/badge/platform-Windows%20only%20(x64%20%7C%20ARM64)-0078D6" alt="Platform: Windows only (x64 | ARM64)">
</p>

<h3 align="center">
  A watchdog for your
  <a href="https://claude.com/claude-code"><img src="docs/readme-images/claude-logo.png" height="22" align="absmiddle" alt="Claude Code" title="Claude Code"></a> sessions.
</h3>

<p align="center">
  See what every agent is doing, right from your Windows taskbar.
</p>

<p align="center">
  <img src="docs/readme-images/works-in-powershell.png" width="104" alt="Works in PowerShell">
  <img src="docs/readme-images/works-in-command-prompt.png" width="104" alt="Works in Command Prompt">
  <img src="docs/readme-images/works-in-git-bash.png" width="104" alt="Works in Git Bash">
  <img src="docs/readme-images/works-in-wsl.png" width="104" alt="Works in WSL">
  <img src="docs/readme-images/works-in-vscode.png" width="104" alt="Works in VS Code">
  <img src="docs/readme-images/works-in-claude-desktop.png" width="104" alt="Works in the Claude desktop app">
</p>

<br>

<table align="center">
  <tr>
    <td>✅ Lightweight</td>
    <td>✅ No network calls</td>
    <td>✅ No Claude Tokens</td>
  </tr>
</table>

<p align="center">
  <img src="docs/readme-images/showcase.gif" width="800" alt="Someone reads a web page while two Claude Code sessions work, each with its own yellow dot in the taskbar. A legend explains the colors: red needs your input, yellow is thinking, green is done. One dot turns red: hovering over it shows the session's name and that it needs your input, and clicking it opens that session's tab in the terminal. It ends with Blip, his tagline and the apps he works in: PowerShell, Command Prompt, Git Bash, WSL, VS Code and the Claude desktop app.">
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
- [Troubleshooting](#troubleshooting)
- [For developers](#for-developers)
- [License](#license)

---

## What the dot means

Each Claude Code session gets its own dot in your taskbar, the newest on the left. With more than five sessions, the leftmost dot becomes two overlapping dots, <picture><source media="(prefers-color-scheme: dark)" srcset="assets/icons/dot/48/green-over-yellow-on-dark.png"><img src="assets/icons/dot/48/green-over-yellow-on-light.png" width="20" align="absmiddle" alt="A green dot in front of a yellow one"></picture>, that stand for the fifth session and every newer one: the front dot is the fifth session, and the back one is the most urgent of the rest.

| Dot | Status | Meaning |
|---|---|---|
| <picture><source media="(prefers-color-scheme: dark)" srcset="assets/icons/dot/48/red-on-dark.png"><img src="assets/icons/dot/48/red-on-light.png" width="24" alt="Red dot"></picture> | **Needs your input** / **API error** | A permission prompt, a question or a plan is waiting for you / an API error, such as a usage limit, stopped Claude |
| <picture><source media="(prefers-color-scheme: dark)" srcset="assets/icons/dot/48/yellow-on-dark.png"><img src="assets/icons/dot/48/yellow-on-light.png" width="24" alt="Yellow dot"></picture> | **Thinking** | Claude is thinking, or its subagents are still working in the background |
| <picture><source media="(prefers-color-scheme: dark)" srcset="assets/icons/dot/48/green-on-dark.png"><img src="assets/icons/dot/48/green-on-light.png" width="24" alt="Green dot"></picture> | **Done** / **Stopped** | Claude is ready for the next prompt / you pressed `ESC` |
| <picture><source media="(prefers-color-scheme: dark)" srcset="assets/icons/dot/48/gray-on-dark.png"><img src="assets/icons/dot/48/gray-on-light.png" width="24" alt="Gray dot"></picture> | **Ready** / **Sleeping** | A new session is waiting for its first prompt, or no Claude Code sessions are open |

After you answer a prompt, the dot turns yellow within about a second, unless another prompt is still waiting. In WSL, after you approve a permission prompt, it stays red until that command or tool finishes, because Blip can't tell there when you approve.

## Using Blip

- **Hover** over a dot to see its session and status, and click the session to open it. Two overlapping dots list their sessions, most urgent first (up to 15).
- **Left-click** a dot to bring its session's window to the front, switching to its tab in Windows Terminal. For two overlapping dots, pick a session from the list, with the mouse or the arrow keys and `Enter`.
- **Right-click** any dot for all your sessions (up to 15, most urgent first) and Blip's settings:

| Setting | What it does | &nbsp;&nbsp;&nbsp;&nbsp;Default&nbsp;&nbsp;&nbsp;&nbsp; |
|---|---|---|
| **One icon per session** | Gives each session its own dot. Turn it off for one icon for all of them: with several sessions open, the front dot is the oldest session and the back one is the most urgent of the rest | On |
| **Blinking dots** | Picks which dots blink:<br><picture><source media="(prefers-color-scheme: dark)" srcset="assets/icons/dot/48/red-on-dark.png"><img src="assets/icons/dot/48/red-on-light.png" width="14" align="absmiddle" alt="Red dot"></picture> **Needs your input or API error**<br><picture><source media="(prefers-color-scheme: dark)" srcset="assets/icons/dot/48/yellow-on-dark.png"><img src="assets/icons/dot/48/yellow-on-light.png" width="14" align="absmiddle" alt="Yellow dot"></picture> **Thinking**<br><picture><source media="(prefers-color-scheme: dark)" srcset="assets/icons/dot/48/green-on-dark.png"><img src="assets/icons/dot/48/green-on-light.png" width="14" align="absmiddle" alt="Green dot"></picture> **Done or stopped** | <br><picture><source media="(prefers-color-scheme: dark)" srcset="assets/icons/dot/48/red-on-dark.png"><img src="assets/icons/dot/48/red-on-light.png" width="14" align="absmiddle" alt="Red dot"></picture> On<br><picture><source media="(prefers-color-scheme: dark)" srcset="assets/icons/dot/48/yellow-on-dark.png"><img src="assets/icons/dot/48/yellow-on-light.png" width="14" align="absmiddle" alt="Yellow dot"></picture> On<br><picture><source media="(prefers-color-scheme: dark)" srcset="assets/icons/dot/48/green-on-dark.png"><img src="assets/icons/dot/48/green-on-light.png" width="14" align="absmiddle" alt="Green dot"></picture> Off |
| **Zoom** | Makes this menu and the session list bigger, from 100% to 200%, or as far as your screen has room for. The dots on the taskbar stay the same size, since Windows decides it | 100% |
| **Start with Windows** | Starts Blip when you sign in | Off |

**Exit** closes Blip only until a Claude Code session next does something, such as when you send a prompt; then he comes back. To remove him for good, [uninstall](#uninstall) him.

## Requirements

- Windows 11, x64 or ARM64 (e.g. Snapdragon PCs). Windows 10 may work but isn't tested.
- **Windows only:** Blip doesn't run on macOS or Linux, including Apple Silicon Macs.
- Claude Code 2.1.335 or later (`claude --version` shows yours, `claude update` updates it), run in Windows Terminal, the classic console, Git Bash, VS Code's terminal or the Claude desktop app.
- **Claude desktop app:** sessions in its **Code** tab get dots if they run on this PC, in Windows or WSL, and clicking a dot opens that session. Cloud and SSH sessions don't get one, since they run on other machines.
- **WSL:** Claude Code sessions in a WSL 2 terminal get dots too. In tmux, clicking a dot may open the wrong tab, or nothing if you've detached. VS Code's WSL extension isn't tested yet.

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

If you use Claude Code in WSL, Blip does the same in each WSL distro that has it (`~/.claude/settings.json`), after starting the distro to look. If you set up Claude Code in a distro later, install Blip again.

## Uninstall

If you installed with winget, in a terminal:

```powershell
winget uninstall RyanDBurke.Blip
```

However you installed, you can also open **Settings → Apps → Installed apps**, find **Blip**, and choose **Uninstall**. Or, in a terminal:

```powershell
& "$env:LOCALAPPDATA\Blip\blip.exe" uninstall
```

Uninstalling removes Blip's hooks from `settings.json`, in WSL too (backing the file up first, changing nothing else), the Start with Windows entry, Blip's saved settings in the registry and its Installed apps entry, closes Blip, and deletes the `%LOCALAPPDATA%\Blip` folder. A window shows what will be removed and asks first, except with winget, which doesn't ask.

If something can't be removed, such as a file another program is using, Blip says what's left and what to do. The message is also saved in `%TEMP%\blip-uninstall.log`.

Run from a terminal, `blip.exe install` and `blip.exe uninstall` both accept `--yes` to skip the question.

## Troubleshooting

- **Blip doesn't appear.** Check that the install finished, then start a new Claude Code session and send a prompt. If Blip is hidden behind the `^` arrow, drag him onto the taskbar. Each session's dot is a separate icon to Windows: the others first appear wherever the first one is, and after that each stays where you put it.
- **In WSL, Claude Code says Blip's hooks failed (`ENOENT`, `C:/Users/...`).** Claude Code was started in your Windows user folder (`/mnt/c/Users/<you>`), so it also reads your Windows settings, whose hooks can't run in Linux. The messages are harmless and the dot still works. To avoid them, start Claude Code in any other folder, e.g. `cd ~` first.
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
