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

- [What it does](#what-it-does)
- [Install](#install)
- [Uninstall](#uninstall)
- [Developers](#developers)
- [License](#license)

---

## What it does

Each Claude Code session gets its own dot in your taskbar, or they can all share one.

- <picture><source media="(prefers-color-scheme: dark)" srcset="assets/icons/dot/48/red-on-dark.png"><img src="assets/icons/dot/48/red-on-light.png" width="18" align="absmiddle" alt="Red dot"></picture> **RED** needs your input, or hit an API error
- <picture><source media="(prefers-color-scheme: dark)" srcset="assets/icons/dot/48/yellow-on-dark.png"><img src="assets/icons/dot/48/yellow-on-light.png" width="18" align="absmiddle" alt="Yellow dot"></picture> **YELLOW** is thinking
- <picture><source media="(prefers-color-scheme: dark)" srcset="assets/icons/dot/48/green-on-dark.png"><img src="assets/icons/dot/48/green-on-light.png" width="18" align="absmiddle" alt="Green dot"></picture> **GREEN** is done
- <picture><source media="(prefers-color-scheme: dark)" srcset="assets/icons/dot/48/gray-on-dark.png"><img src="assets/icons/dot/48/gray-on-light.png" width="18" align="absmiddle" alt="Gray dot"></picture> **GRAY** is waiting for its first prompt, or no sessions are open
- <picture><source media="(prefers-color-scheme: dark)" srcset="assets/icons/dot/48/green-over-yellow-on-dark.png"><img src="assets/icons/dot/48/green-over-yellow-on-light.png" width="20" align="absmiddle" alt="A green dot in front of a yellow one"></picture> **OVERLAPPING** is several sessions sharing one dot

<!-- keeps the two lists apart -->

- **HOVER** over a dot to see its sessions and their status
- **CLICK** it to open a session
- **RIGHT-CLICK** it for all your sessions and Blip's settings
- **COMBINE** all your sessions into one dot by turning off `One icon per session` in that menu

## Install

[![Latest release](https://img.shields.io/github/v/release/RyanDBurke/blip?include_prereleases&label=latest%20release)](https://github.com/RyanDBurke/blip/releases)

1. **DOWNLOAD** the `x64` zip, or the `arm64` one for ARM PCs such as Snapdragon
2. **EXTRACT** the zipped folder
3. **DOUBLE-CLICK** `blip.exe`, then type `y` to install

> [!WARNING]
> Windows may warn you that Blip isn't signed yet. Click `More info`, then `Run anyway`

> [!NOTE]
> You need Windows 11 and Claude Code 2.1.335 or later. `winget install RyanDBurke.Blip` is coming soon

## Uninstall

**OPEN** your Windows settings

```text
Settings
└── Apps
    └── Installed apps
        └── Blip → Uninstall
```

## Developers

1. **REQUIREMENTS** [Golang](https://go.dev/dl/)
2. **THEN** run this in PowerShell from the repo's root

   ```powershell
   .\build.ps1 -NoInstall  # check, test and build
   .\build.ps1             # the same, then install it
   ```

> [!NOTE]
> How to contribute is in [`CONTRIBUTING.md`](CONTRIBUTING.md), and design conventions are in [`docs/architecture.md`](docs/architecture.md)

## License

[MIT](LICENSE)
