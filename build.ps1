<#
.SYNOPSIS
    Builds Blip and installs it for the current user.

.DESCRIPTION
    Checks and tests the code, builds blip.exe and blip-tray.exe into dist\<arch>\,
    then (for this PC's processor) stops the running Blip, copies both programs to
    %LOCALAPPDATA%\Blip, starts the tray and runs `blip install`.

    `blip install` shows what it would change in Claude Code's settings and asks
    first; once Blip's hooks are in, it just says so.

.PARAMETER Arch
    x64 or arm64. Defaults to this PC's processor. Building for the other processor
    only builds; it never installs.

.PARAMETER NoInstall
    Build only.

.EXAMPLE
    .\build.ps1
    .\build.ps1 -Arch arm64
#>
[CmdletBinding()]
param(
    [ValidateSet('x64', 'arm64')]
    [string]$Arch,
    [switch]$NoInstall
)

$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

# Use Go from PATH, or from its default install folder if this shell
# started before Go was installed.
$go = (Get-Command go -ErrorAction SilentlyContinue).Source
if (-not $go) { $go = Join-Path $env:ProgramFiles 'Go\bin\go.exe' }
if (-not (Test-Path $go)) { throw 'Go is not installed. Run: winget install GoLang.Go' }

function Invoke-Go {
    & $go @args
    if ($LASTEXITCODE -ne 0) { throw "go $($args -join ' ') failed" }
}

# This PC's processor.
$hostArch = if ([System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture -eq 'Arm64') { 'arm64' } else { 'x64' }
if (-not $Arch) { $Arch = $hostArch }
$goArch = @{ x64 = 'amd64'; arm64 = 'arm64' }[$Arch]

$version = (git describe --tags --always --dirty 2>$null)
if (-not $version) { $version = 'dev' }

$out = Join-Path $PSScriptRoot "dist\$Arch"
New-Item -ItemType Directory -Force $out | Out-Null

# AUDIT_0032: these outlive the script; and gofmt also checks .claude/worktrees (see docs/audit.md)
$env:CGO_ENABLED = '0'
$env:GOOS = 'windows'

# Checks and tests run for this PC's processor (tests can't run on the other one).
$env:GOARCH = @{ x64 = 'amd64'; arm64 = 'arm64' }[$hostArch]
# The same checks CI runs (.github/workflows/ci.yml).
Write-Host 'Checking formatting, vet, staticcheck and tests...'
# AUDIT_0032: these outlive the script; and gofmt also checks .claude/worktrees (see docs/audit.md)
$unformatted = & (Join-Path (Split-Path $go) 'gofmt.exe') -l .
if ($unformatted) { throw "Not gofmt-formatted:`n$unformatted" }
Invoke-Go vet ./...
Invoke-Go tool staticcheck ./...
Invoke-Go test ./...

# Build both programs for the chosen processor.
$env:GOARCH = $goArch
$ldflags = "-s -w -X main.version=$version"
Write-Host "Building $version for $Arch..."
Invoke-Go build -trimpath -ldflags $ldflags -o (Join-Path $out 'blip.exe') ./cmd/blip
Invoke-Go build -trimpath -ldflags "$ldflags -H=windowsgui" -o (Join-Path $out 'blip-tray.exe') ./cmd/blip-tray
Write-Host "Built: $out"

if ($NoInstall -or $Arch -ne $hostArch) {
    if ($Arch -ne $hostArch) { Write-Host "Not installing: $Arch builds don't run on this $hostArch PC." }
    return
}

# Install to %LOCALAPPDATA%\Blip.
$dest = Join-Path $env:LOCALAPPDATA 'Blip'
$destTray = Join-Path $dest 'blip-tray.exe'
New-Item -ItemType Directory -Force $dest | Out-Null

# Stop the installed tray (only that copy) so its file can be replaced:
# ask it to close, then force it if it hasn't after 3 seconds.
$running = Get-Process blip-tray -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $destTray }
if ($running) {
    Write-Host 'Stopping the running Blip...'
    & $destTray --quit
    $running | Wait-Process -Timeout 3 -ErrorAction SilentlyContinue
    $running | Where-Object { -not $_.HasExited } | Stop-Process -Force
}

Copy-Item (Join-Path $out 'blip.exe'), (Join-Path $out 'blip-tray.exe') $dest -Force
Write-Host "Installed to $dest"

Start-Process $destTray
Write-Host 'Started Blip.'

# Add Blip's hooks to Claude Code's settings (asks first; does nothing once done).
Write-Host ''
& (Join-Path $dest 'blip.exe') install
