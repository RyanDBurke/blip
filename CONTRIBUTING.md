# Contributing to Blip

Thanks for helping! Blip is written in Go and runs only on Windows, so you need a Windows PC to run and test it.

## Set up

1. Install [Go](https://go.dev/dl/) (the version in `go.mod`).
2. Fork and clone the repo, and make a branch from `main`.
3. Read [`docs/architecture.md`](docs/architecture.md): the design decisions, the code layout and the conventions.

From the repo root, in PowerShell:

```powershell
.\build.ps1 -NoInstall  # format check, vet, staticcheck and tests, then build into dist\
.\build.ps1             # the same, then install it, replacing the Blip on this PC
```

CI runs the same checks on every pull request, except those that only change `.md` files, plus Go's race detector and `govulncheck` (known vulnerabilities). To try out installing and uninstalling without touching your own setup, see [Manual tests](docs/architecture.md#manual-tests).

## Issues

Open work is in [GitHub issues](https://github.com/RyanDBurke/blip/issues), not in files. Check whether an issue already covers yours before opening one.

**Reporting a bug:** say what happened, what you expected, and your Windows and Blip versions (`& "$env:LOCALAPPDATA\Blip\blip.exe" version`). Include `%LOCALAPPDATA%\Blip\blip.log` if there is one, after checking it for anything private.

**Security problems never go in public:** not in an issue, a code comment, a commit or a pull request. Report them privately, as [`SECURITY.md`](SECURITY.md) explains.

Issues for planned work follow a format:

- **Type:** a **Bug** (Blip does something wrong), a **Feature** (something new for the people who use Blip) or a **Task** (tests, tidying, docs, checks, release work). If you can't set the type, a maintainer will.
- **Size:** one issue is one pull request. Put related work in the same issue.
- **Text:** two sections, `## ISSUE` (one or two bullets, a short sentence each) and `## ACCEPTANCE` (a checklist of what must be true when it's done).

## Pull requests

- Changes reach `main` only by pull request, with the `build` check passing. If this is your first one, a maintainer may have to approve the CI run.
- **Name the issue** in commit messages (`#34: …`) and put `Fixes #34` in the pull request, so merging closes it. If it only does part of the issue, write `Part of #34`. A small fix doesn't need an issue.
- **Keep the docs current:** if you make or change a design or coding decision (how Blip behaves, a new package, a dependency, a convention), update `docs/architecture.md` in the same pull request.
- **No bare `TODO` comments.** Put `// Issue #34: <short note>` above code that an open issue affects (a placeholder, a known limit, unfinished work), and remove it in the change that fixes the issue. `git grep -n "Issue #34:"` finds them.
- **When it ships:** your change is in the next release after it merges. See [Releases](docs/architecture.md#releases).
