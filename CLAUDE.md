# Blip

A Windows taskbar tray icon that shows the status of every Claude Code session.

## Docs

**Read `docs/architecture.md` before writing or reviewing code**, and follow it. It has the design decisions and the repo conventions. When a change makes or alters one (how Blip behaves, a new package, a dependency, a convention), update it in the same change, and check that before ending your turn.

## Starting work

If the work is for an issue, read it and the issues it links to (`gh issue view <number>`). Never work on `main` directly: each piece of work has its own branch from `main`. Check you're on the right branch before changing anything.

**Use a normal branch, not a worktree:** create it in the main checkout from the latest `main` (`git fetch origin`, then `git switch --no-track -c <name> origin/main`). If the checkout has uncommitted changes or is on another piece of work's branch, another session may be using it: ask before switching. Use a worktree only when the person you're working with asks for one, or agrees to one because the checkout is in use.

**Check your changes** with `.\build.ps1 -NoInstall`: format check, vet, staticcheck, tests and a build. Without `-NoInstall` it also replaces the Blip on this PC, so ask first.

## Issues and pull requests

Follow `CONTRIBUTING.md`: it has the format for issues, how to name them in commits and pull requests, and the `// Issue #34: <short note>` comments used instead of `TODO`. Also:

- Set an issue's type with `gh issue create --type`.
- **New work found along the way:** check whether an open issue covers it. If not, draft one and show it to the person you're working with. The repo is public, so create, edit or close issues only when they say so.
- **Never put an exploitable security problem in an issue**, a code comment, a commit or a pull request. See `SECURITY.md`.
- Open work (bugs, features and tasks) is in [GitHub issues](https://github.com/RyanDBurke/blip/issues). Don't keep to-dos anywhere else (not in files, not in chat only).
