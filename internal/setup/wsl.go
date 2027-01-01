package setup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Claude Code in a WSL distro is a separate install with its own settings.json,
// so Blip adds hooks to each distro that has one. They run the same blip.exe as
// on Windows.
//
// The file is always read and changed from inside the distro, with short shell
// scripts. Through \\wsl.localhost Windows can't follow a Linux symbolic link,
// and a replaced file loses its permissions.

// WSL is how install and uninstall reach WSL, so tests can swap it out.
type WSL struct {
	// Distros lists the distros Blip may look in.
	Distros func() []string
	// Run runs a script with /bin/sh in a distro, starting the distro if need
	// be, and returns what it printed.
	Run func(distro, script string, stdin []byte, args ...string) ([]byte, error)
}

// SystemWSL is this PC's WSL.
func SystemWSL() *WSL {
	return &WSL{Distros: distros, Run: runInDistro}
}

// lxssKey is where Windows records each user's WSL distros, one key for each.
const lxssKey = `Software\Microsoft\Windows\CurrentVersion\Lxss`

// distros lists the WSL distros Blip may look in (see mayHaveClaude). It doesn't start WSL.
func distros() []string {
	k, err := registry.OpenKey(registry.CURRENT_USER, lxssKey, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil // no WSL
	}
	defer k.Close()
	keys, _ := k.ReadSubKeyNames(-1)
	var names []string
	for _, key := range keys {
		d, err := registry.OpenKey(k, key, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		name, _, err := d.GetStringValue("DistributionName")
		version, _, _ := d.GetIntegerValue("Version")
		state, _, _ := d.GetIntegerValue("State")
		d.Close()
		if err == nil && mayHaveClaude(name, version, state) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// mayHaveClaude reports whether to look for Claude Code in a distro, going by
// what Windows records about it: it's WSL 2, it's installed (state 1, not
// halfway in or out) and it isn't one that a container program made for itself.
func mayHaveClaude(name string, version, state uint64) bool {
	if name == "" || version != 2 || state != 1 {
		return false
	}
	for _, prefix := range []string{"docker-desktop", "rancher-desktop", "podman-"} {
		if strings.HasPrefix(strings.ToLower(name), prefix) {
			return false
		}
	}
	return true
}

// wslWait is how long a script may take. Starting a distro takes a few seconds.
const wslWait = 30 * time.Second

// runInDistro is WSL.Run for this PC.
func runInDistro(distro, script string, stdin []byte, args ...string) ([]byte, error) {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), wslWait)
	defer cancel()
	// --exec: without it, wsl.exe passes everything through the user's shell.
	args = append([]string{"-d", distro, "--exec", "/bin/sh", "-c", script, "sh"}, args...)
	c := exec.CommandContext(ctx, filepath.Join(system, "wsl.exe"), args...)
	c.Dir = system // not the user's folder: WSL would look for it in the distro
	c.Env = append(os.Environ(), "WSL_UTF8=1")
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	c.WaitDelay = time.Second
	c.Stdin = bytes.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	c.Stdout, c.Stderr = &stdout, &stderr
	err = c.Run()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("it didn't answer within %v", wslWait)
	}
	if err != nil {
		// wsl.exe prints its own errors to stdout.
		for _, said := range []string{stderr.String(), stdout.String()} {
			if first, _, _ := strings.Cut(strings.TrimSpace(said), "\n"); first != "" {
				return nil, errors.New(strings.TrimSpace(first))
			}
		}
		return nil, err
	}
	return stdout.Bytes(), nil
}

// lookScript prints what Blip needs to know about Claude Code in a distro, a
// line each, then the contents of settings.json. If Claude Code isn't set up
// there, it prints nothing. Its arguments are Windows paths: blip.exe, and a
// harmless program that shows whether the distro can run Windows programs.
//
// Only the usual folder is looked in: a CLAUDE_CONFIG_DIR set in the distro is
// in a shell's startup files, which don't run here.
//
// Issue #134: a distro that gets Claude Code later isn't noticed
const lookScript = `
dir=$HOME/.claude
[ -d "$dir" ] || exit 0
f=$dir/settings.json
echo "$f"
real=$(readlink -f "$f") || real=$f
wslpath -w "$(dirname "$real")" 2>/dev/null || echo
wslpath -u "$1" 2>/dev/null || echo
if "$(wslpath -u "$2")" </dev/null >/dev/null 2>&1; then echo yes; else echo no; fi
claude=$HOME/.local/bin/claude
[ -x "$claude" ] || claude=$(command -v claude)
case $claude in ''|/mnt/*) echo;; *) "$claude" --version </dev/null 2>/dev/null | head -n 1 | grep . || echo;; esac
if [ -e "$f" ]; then echo yes; cat "$f"; else echo no; fi
`

// readScript prints a file, after a line saying whether it exists.
const readScript = `if [ -e "$1" ]; then echo yes; cat "$1"; else echo no; fi`

// writeScript replaces a file ($1, or what it links to) with its input, whose
// size is $2, keeping its permissions. Everything goes to a new file first, so
// if Windows or WSL stops halfway, the old one is still whole.
const writeScript = `
f=$(readlink -f "$1") || f=$1
t=$(mktemp "$f.XXXXXX") || exit 1
trap 'rm -f "$t"' EXIT
if [ -e "$f" ]; then cp -p "$f" "$t" || exit 1; fi
cat >"$t" || exit 1
[ "$(wc -c <"$t")" -eq "$2" ] || { echo "only part of the file was written" >&2; exit 1; }
mv -f "$t" "$f"
`

// backupScript saves its input, whose size is $2, as $1.bak, or with -2, -3...
// added if that's taken, and prints the name. set -C never overwrites a file.
const backupScript = `
umask 077
set -C
i=1
while [ $i -le 100 ]; do
	b=$1.bak
	[ $i -eq 1 ] || b=$1-$i.bak
	if [ ! -e "$b" ] && { cat >"$b"; } 2>/dev/null; then
		[ "$(wc -c <"$b")" -eq "$2" ] || { rm -f "$b"; echo "only part of the backup was written" >&2; exit 1; }
		echo "$b"
		exit 0
	fi
	i=$((i+1))
done
echo "can't write $1.bak" >&2
exit 1
`

// wslFile is Claude Code's settings file in a WSL distro.
type wslFile struct {
	wsl    *WSL
	distro string
	path   string // in the distro, e.g. /home/ann/.claude/settings.json
}

func (f wslFile) String() string { return f.path + " in " + f.distro }

func (f wslFile) read() ([]byte, bool, error) {
	out, err := f.wsl.Run(f.distro, readScript, nil, f.path)
	if err != nil {
		return nil, false, err
	}
	return cutExists(out)
}

func (f wslFile) write(data []byte) error {
	_, err := f.wsl.Run(f.distro, writeScript, data, f.path, strconv.Itoa(len(data)))
	return err
}

func (f wslFile) backUp(now time.Time, data []byte) (string, error) {
	base := strings.TrimSuffix(BackupPath(f.path, now), ".bak")
	out, err := f.wsl.Run(f.distro, backupScript, data, base, strconv.Itoa(len(data)))
	return strings.TrimSpace(string(out)), err
}

// cutExists splits what a script printed about a file: a line saying whether it
// exists, then its contents.
func cutExists(out []byte) (data []byte, exists bool, err error) {
	line, rest, _ := bytes.Cut(out, []byte("\n"))
	switch string(line) {
	case "yes":
		return rest, true, nil
	case "no":
		return nil, false, nil
	}
	return nil, false, fmt.Errorf("WSL gave an answer Blip doesn't know: %.40q", line)
}

// wslClaude is Claude Code in one distro, as lookScript found it.
type wslClaude struct {
	file    wslFile
	folder  string // the Windows path of the folder the settings file is really in; "" if unknown
	blip    string // blip.exe's path in the distro
	interop bool   // the distro can run Windows programs
	version string // Claude Code's version; "" if unknown
	data    []byte
	exists  bool
}

// lookIn finds Claude Code in a distro. It returns nil if it isn't set up there.
func (w *WSL) lookIn(distro, blipExe string) (*wslClaude, error) {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return nil, err
	}
	out, err := w.Run(distro, lookScript, nil, blipExe, filepath.Join(system, "hostname.exe"))
	if err != nil || len(out) == 0 {
		return nil, err
	}
	parts := bytes.SplitN(out, []byte("\n"), 6)
	if len(parts) < 6 {
		return nil, fmt.Errorf("WSL gave an answer Blip doesn't know: %.40q", out)
	}
	c := &wslClaude{
		file:    wslFile{w, distro, string(parts[0])},
		folder:  string(parts[1]),
		blip:    string(parts[2]),
		interop: string(parts[3]) == "yes",
		version: versionPattern.FindString(string(parts[4])),
	}
	c.data, c.exists, err = cutExists(parts[5])
	return c, err
}

// sharesFile reports whether the distro's settings file is really the Windows
// one, as when ~/.claude in WSL is a link to it. It can only have one kind of
// hooks, and Windows' are already there.
func (c *wslClaude) sharesFile(settings string) bool {
	folder := filepath.Dir(settings)
	if real, err := filepath.EvalSymlinks(settings); err == nil {
		folder = filepath.Dir(real)
	} else if real, err := filepath.EvalSymlinks(folder); err == nil {
		folder = real
	}
	return c.folder != "" && strings.EqualFold(filepath.Clean(c.folder), filepath.Clean(folder))
}

// wslEnv runs blip.exe for the hooks in WSL. A Windows program only gets the
// Linux environment variables that WSLENV names. blip hook needs the first to
// tell a blank chat in VS Code's panel or the Claude desktop app, and the second
// to open the app's session when its dot is clicked.
//
// Issue #132: not tested with VS Code's WSL extension
const (
	wslEnv       = "/usr/bin/env"
	wslPassOnOld = "WSLENV=CLAUDE_CODE_ENTRYPOINT" // before #131
	wslPassOn    = wslPassOnOld + ":CLAUDE_CODE_HOST_SESSION_ID"
)

// wslHookArgs are the arguments wslEnv gets in a distro's hooks, given
// blip.exe's path there.
func wslHookArgs(blip, distro string) []string {
	return []string{wslPassOn, blip, "hook", "--wsl", distro}
}

// isWSLHook reports whether a hook is one of Blip's in WSL, from any folder and
// for any distro (one that was renamed or copied has its old name in it).
func isWSLHook(command string, args []string) bool {
	return command == wslEnv && len(args) == 5 && (args[0] == wslPassOn || args[0] == wslPassOnOld) &&
		isBlipExe(args[1]) && args[2] == "hook" && args[3] == "--wsl"
}

// wslChange is a change to a distro's settings file, worked out before the
// question is asked.
type wslChange struct {
	file          wslFile
	before, after []byte
	exists        bool
	backup        string                       // where it will be backed up; "" if there's no file yet
	change        func([]byte) ([]byte, error) // makes the change
	problem       error                        // uninstall only: why Blip can't make it
	unreachable   bool                         // uninstall only: the distro can't be looked in at all
}

// planWSLInstall works out which distros' settings need Blip's hooks. It says
// so for any that can't have them, but that never stops an install.
func (o Options) planWSLInstall(blipExe string, report reporter) []wslChange {
	var changes []wslChange
	o.eachDistro(blipExe, report, func(distro string, c *wslClaude, err error) {
		skip := func(format string, args ...any) {
			report.printf("Blip can't show sessions in %s (WSL): %s\n", distro, fmt.Sprintf(format, args...))
		}
		if err != nil {
			skip("%v.", err)
			return
		}
		if c.sharesFile(o.Settings) {
			skip("it uses the same settings file as Windows, and its hooks have to be different.")
			return
		}
		if !c.interop || c.blip == "" {
			skip("it can't run Windows programs, which the hooks need.\n" +
				"Check the [interop] and [automount] settings in its /etc/wsl.conf, then install Blip again.")
			return
		}
		change := func(b []byte) ([]byte, error) { return addHooksTo(b, wslEnv, wslHookArgs(c.blip, distro)) }
		after, err := change(c.data)
		if err != nil {
			skip("%s can't be read: %v.", c.file.path, err)
			return
		}
		if c.version != "" && olderVersion(c.version, MinClaude) {
			report.printf("Note: %s has Claude Code %s, and Blip needs %s or later. Update it there (run: claude update).\n",
				distro, c.version, MinClaude)
		}
		if c.exists && bytes.Equal(c.data, after) {
			return // it has them already
		}
		w := wslChange{file: c.file, before: c.data, after: after, exists: c.exists, change: change}
		if c.exists {
			w.backup = BackupPath(c.file.path, o.Now)
		}
		changes = append(changes, w)
	})
	return changes
}

// planWSLUninstall works out which distros' settings have Blip's hooks. Those
// Blip can't read or change have a problem.
func (o Options) planWSLUninstall(report reporter) []wslChange {
	var changes []wslChange
	o.eachDistro(o.BlipExe, report, func(distro string, c *wslClaude, err error) {
		if err != nil {
			f := wslFile{o.WSL, distro, "~/.claude/settings.json"}
			changes = append(changes, wslChange{file: f, problem: err, unreachable: true})
			return
		}
		if !c.exists || c.sharesFile(o.Settings) {
			return // no hooks, or uninstall removes them on Windows
		}
		after, broken := RemoveHooks(c.data)
		if broken != nil && len(blipLines(c.data)) == 0 || broken == nil && !hasBlipHooks(c.data) {
			return
		}
		changes = append(changes, wslChange{file: c.file, before: c.data, after: after, exists: true,
			backup: BackupPath(c.file.path, o.Now), change: RemoveHooks, problem: broken})
	})
	return changes
}

// eachDistro calls f with what's in each distro: Claude Code, or why Blip
// couldn't look. Distros without Claude Code are left out.
func (o Options) eachDistro(blipExe string, report reporter, f func(distro string, c *wslClaude, err error)) {
	if o.WSL == nil {
		return
	}
	names := o.WSL.Distros()
	if len(names) == 0 {
		return
	}
	// Starting a distro takes a few seconds, so say what's happening.
	report.printf("Looking for Claude Code in WSL (%s)...\n", strings.Join(names, ", "))
	for _, distro := range names {
		if c, err := o.WSL.lookIn(distro, blipExe); c != nil || err != nil {
			f(distro, c, err)
		}
	}
	report("\n")
}

// printWSLInstall describes the changes in WSL, as part of install's summary.
func printWSLInstall(w io.Writer, changes []wslChange) {
	for _, c := range changes {
		fmt.Fprintf(w, "  Also in WSL:     Blip's hooks in %s\n", c.file)
		if c.exists {
			fmt.Fprintf(w, "                   (backup first: %s)\n", c.backup)
		} else {
			fmt.Fprintln(w, "                   (the file doesn't exist yet; it will be created)")
		}
	}
}

// installWSL adds Blip's hooks in each distro. One that fails doesn't stop the
// rest: Blip works without it.
func (o Options) installWSL(changes []wslChange, report reporter) {
	for _, c := range changes {
		if err := o.addHooks(c.file, c.before, c.after, c.backup, c.change, report); err != nil {
			report.printf("Couldn't add Blip's hooks in %s: %v.\nTo try again, install Blip again.\n", c.file.distro, err)
		}
	}
}

// printWSLUninstall describes the changes in WSL, as part of uninstall's summary.
func printWSLUninstall(w io.Writer, changes []wslChange) {
	for _, c := range changes {
		if c.problem != nil {
			fmt.Fprintf(w, "  - leave %s alone: it can't be read (%v)\n", c.file, c.problem)
			continue
		}
		fmt.Fprintf(w, "  - remove its hooks from %s\n", c.file)
		fmt.Fprintf(w, "    (backup first: %s; nothing else in the file changes)\n", c.backup)
	}
}

// uninstallWSL removes Blip's hooks in each distro. Its error says which files
// still have them. A distro that can't be looked in isn't an error: Windows still
// lists one whose disk is gone, say, and hooks there can't run anyway.
func (o Options) uninstallWSL(changes []wslChange, report reporter) error {
	var left []error
	for _, c := range changes {
		if c.unreachable {
			report.printf("Couldn't look for Blip's hooks in %s (WSL). If you still use it, delete any hook\n"+
				"that runs blip.exe from its %s by hand.\n", c.file.distro, c.file.path)
			continue
		}
		problem := c.problem
		if problem == nil {
			problem = o.removeHooks(c.file, c.before, c.after, c.backup, report)
		}
		left = append(left, hooksLeft(c.file, problem))
	}
	return errors.Join(left...)
}
