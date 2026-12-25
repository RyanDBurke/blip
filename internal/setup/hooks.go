// Issue #53: this package does several unrelated jobs; split it up

package setup

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

// Hook is one of Blip's entries in Claude Code's settings.json.
type Hook struct {
	Event   string // Claude Code hook event, e.g. "Stop"
	Matcher string // which tools it applies to; "" for all
	Async   bool   // Claude Code carries on without waiting for it
}

// Issue #60: this comment is out of date

// Hooks are the events Blip listens to. Notification has
// no matcher: `blip hook` itself ignores idle reminders. PermissionRequest
// makes "needs you" show as soon as a permission prompt appears. PostToolBatch
// clears prompts that were denied. A turn ends with one of Stop, StopFailure
// (an API error) and Interrupt (Esc). Interrupt needs Claude Code MinClaude;
// older versions warn about it at every start.
//
// UserPromptSubmit is async because Claude Code otherwise starts the turn only
// once the hook has finished, and sends nothing if Esc is pressed before that.
var Hooks = []Hook{
	{Event: "SessionStart"},
	{Event: "UserPromptSubmit", Async: true},
	{Event: "PreToolUse", Matcher: "AskUserQuestion|ExitPlanMode"},
	{Event: "PermissionRequest"},
	{Event: "Notification"},
	{Event: "PostToolUse"},
	{Event: "PostToolUseFailure"},
	{Event: "PostToolBatch"},
	{Event: "Stop"},
	{Event: "StopFailure"},
	{Event: "Interrupt"},
	{Event: "SessionEnd"},
}

// SettingsPath is Claude Code's user settings file: settings.json in
// CLAUDE_CONFIG_DIR if that's set, else in %USERPROFILE%\.claude. If
// USERPROFILE is missing or isn't a full path, it asks Windows where the
// folder is: a relative path could be a project's own .claude\settings.json.
func SettingsPath() (string, error) {
	return settingsPath(os.Getenv("CLAUDE_CONFIG_DIR"), os.Getenv("USERPROFILE"),
		windows.GetCurrentProcessToken().GetUserProfileDirectory)
}

// settingsPath is SettingsPath, given the two variables' values and how to ask
// Windows for the user's profile folder.
func settingsPath(configDir, profile string, ask func() (string, error)) (string, error) {
	if configDir != "" {
		return filepath.Join(configDir, "settings.json"), nil
	}
	if filepath.IsAbs(profile) {
		return filepath.Join(profile, ".claude", "settings.json"), nil
	}
	dir, err := ask()
	if err == nil && !filepath.IsAbs(dir) {
		err = fmt.Errorf("it answered %q, which isn't a full path", dir)
	}
	if err != nil {
		problem := "isn't set"
		if profile != "" {
			problem = fmt.Sprintf("is %q, which isn't a full path", profile)
		}
		return "", fmt.Errorf("can't find your user folder, where Claude Code keeps its settings.\n"+
			"The USERPROFILE environment variable %s, and Windows couldn't say where the folder is:\n  %w", problem, err)
	}
	return filepath.Join(dir, ".claude", "settings.json"), nil
}

// hookArgs are the arguments each hook gives blip.exe. They're a list of their
// own in settings.json ("args"), which makes Claude Code (2.1.139 or later)
// start blip.exe itself. Without "args" it passes the command to a shell, Git
// Bash or PowerShell, where a space, & or $ in the user's name can break it.
var hookArgs = []string{"hook"}

// HookCommand is the program each hook runs: blip.exe's full path, with
// forward slashes. It's never quoted, since no shell reads it (see hookArgs).
func HookCommand(blipExe string) string {
	return filepath.ToSlash(blipExe)
}

// isBlipExe reports whether a hook's command is the path of a blip.exe, in
// any folder.
func isBlipExe(command string) bool {
	c := strings.ToLower(strings.ReplaceAll(command, `\`, "/"))
	return c == "blip.exe" || strings.HasSuffix(c, "/blip.exe")
}

// isBlipHook reports whether a hook runs blip.exe with hookArgs, or as it's run
// in WSL, from any folder, so a reinstall from a new place replaces the old
// entries.
func isBlipHook(command string, args []string) bool {
	return isBlipExe(command) && slices.Equal(args, hookArgs) || isWSLHook(command, args)
}

// AddHooks returns settings (the contents of settings.json; empty means none)
// with Blip's hooks in place: any old Blip entries are removed, then one
// entry per event is added at the end of that event's list. Everything else
// is kept, in its original order.
func AddHooks(settings []byte, command string) ([]byte, error) {
	return addHooksTo(settings, command, hookArgs)
}

// addHooksTo is AddHooks for hooks that run command with args.
func addHooksTo(settings []byte, command string, args []string) ([]byte, error) {
	top, err := parseObject(settings)
	if err != nil {
		return nil, err
	}
	hooks, err := removeBlip(top)
	if err != nil {
		return nil, err
	}
	for _, h := range Hooks {
		groups, err := eventGroups(hooks, h.Event)
		if err != nil {
			return nil, err
		}
		groups = append(groups, blipGroup(h, command, args))
		hooks.set(h.Event, mustMarshal(groups))
	}
	top.set("hooks", hooks.marshal())
	return formatLike(settings, top)
}

// RemoveHooks returns settings with every Blip hook entry removed, and any
// event list, or the "hooks" section itself, that only Blip used.
func RemoveHooks(settings []byte) ([]byte, error) {
	top, err := parseObject(settings)
	if err != nil {
		return nil, err
	}
	hooks, err := removeBlip(top)
	if err != nil {
		return nil, err
	}
	if len(hooks.keys) == 0 {
		top.remove("hooks")
	} else {
		top.set("hooks", hooks.marshal())
	}
	return formatLike(settings, top)
}

// Normalize formats settings the way AddHooks and RemoveHooks write them, so
// callers can tell whether anything would really change.
func Normalize(settings []byte) ([]byte, error) {
	top, err := parseObject(settings)
	if err != nil {
		return nil, err
	}
	return formatLike(settings, top)
}

// bom is the UTF-8 byte order mark. Claude Code accepts a settings.json that
// starts with one (some Windows editors add it), so Blip does too.
var bom = []byte("\xEF\xBB\xBF")

// formatLike formats top as settings.json, starting it with a byte order
// mark if settings (the file it was read from) had one.
func formatLike(settings []byte, top *object) ([]byte, error) {
	out, err := format(top.marshal())
	if err != nil || !bytes.HasPrefix(settings, bom) {
		return out, err
	}
	return append(append([]byte(nil), bom...), out...), nil
}

// removeBlip takes Blip's entries out of the "hooks" section of top and
// returns that section (empty if there was none).
func removeBlip(top *object) (*object, error) {
	hooks := &object{}
	if raw, ok := top.get("hooks"); ok {
		var err error
		if hooks, err = parseObject(raw); err != nil {
			return nil, fmt.Errorf(`"hooks": %w`, err)
		}
	}
	for _, event := range append([]string(nil), hooks.keys...) {
		groups, err := eventGroups(hooks, event)
		if err != nil {
			return nil, err
		}
		var kept []json.RawMessage
		for _, g := range groups {
			g, keep, err := withoutBlip(g)
			if err != nil {
				return nil, fmt.Errorf("hooks.%s: %w", event, err)
			}
			if keep {
				kept = append(kept, g)
			}
		}
		if len(kept) == 0 {
			hooks.remove(event)
		} else {
			hooks.set(event, mustMarshal(kept))
		}
	}
	return hooks, nil
}

// eventGroups returns an event's list of matcher groups ({"matcher", "hooks"}).
func eventGroups(hooks *object, event string) ([]json.RawMessage, error) {
	raw, ok := hooks.get(event)
	if !ok {
		return nil, nil
	}
	var groups []json.RawMessage
	if err := json.Unmarshal(raw, &groups); err != nil {
		return nil, fmt.Errorf("hooks.%s isn't a list: %w", event, err)
	}
	return groups, nil
}

// withoutBlip removes Blip's commands from one matcher group. It returns the
// group (unchanged, byte for byte, if it had none of Blip's) and whether any
// hooks are left in it.
func withoutBlip(group json.RawMessage) (json.RawMessage, bool, error) {
	g, err := parseObject(group)
	if err != nil {
		return nil, false, err
	}
	raw, ok := g.get("hooks")
	if !ok {
		return group, true, nil
	}
	var list []json.RawMessage
	if err := json.Unmarshal(raw, &list); err != nil {
		return group, true, nil // not something Blip wrote; leave it alone
	}
	var kept []json.RawMessage
	for _, h := range list {
		var cmd struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		}
		if json.Unmarshal(h, &cmd) == nil && isBlipHook(cmd.Command, cmd.Args) {
			continue
		}
		kept = append(kept, h)
	}
	if len(kept) == len(list) {
		return group, true, nil
	}
	if len(kept) == 0 {
		return nil, false, nil
	}
	g.set("hooks", mustMarshal(kept))
	return g.marshal(), true, nil
}

// blipGroup is the settings.json entry for one of Blip's hooks.
func blipGroup(h Hook, command string, args []string) json.RawMessage {
	type entry struct {
		Type    string   `json:"type"`
		Command string   `json:"command"`
		Args    []string `json:"args"`
		Async   bool     `json:"async,omitempty"`
	}
	type group struct {
		Matcher string  `json:"matcher,omitempty"`
		Hooks   []entry `json:"hooks"`
	}
	return mustMarshal(group{Matcher: h.Matcher, Hooks: []entry{{"command", command, args, h.Async}}})
}

// BackupPath is where the settings file is backed up before Blip changes it:
// next to it, as settings.json.blip-<date>-<time>.bak.
func BackupPath(path string, now time.Time) string {
	return path + ".blip-" + now.Format("20060102-150405") + ".bak"
}

// writeBackup saves data as a new backup of the settings file: at
// BackupPath, or with -2, -3… added if that name is taken (install and
// uninstall in the same second), so a backup never replaces an earlier one.
// It returns the backup's path.
func writeBackup(settings string, now time.Time, data []byte) (string, error) {
	base := strings.TrimSuffix(BackupPath(settings, now), ".bak")
	for i := 1; i <= 100; i++ {
		path := base + ".bak"
		if i > 1 {
			path = fmt.Sprintf("%s-%d.bak", base, i)
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, werr := f.Write(data)
		if err := errors.Join(werr, f.Close()); err != nil {
			os.Remove(path)
			return "", err
		}
		return path, nil
	}
	return "", fmt.Errorf("%s.bak and 99 more backups like it already exist", base)
}

// Issue #56: a copy of code or a name in another package; nothing checks they match

// WriteSettings replaces the settings file atomically: a temp file in the
// same folder, renamed over the old one. If the file is a symbolic link, the
// file it points to is replaced and the link stays. (A hard link loses its
// other names: #96.)
func WriteSettings(path string, data []byte) error {
	if fi, err := os.Lstat(path); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
		target, err := filepath.EvalSymlinks(path)
		if err != nil {
			return err
		}
		path = target
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "settings.json.*.tmp")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

// format writes JSON the way Claude Code does: two-space indents, a newline
// at the end, and "<", ">", "&" left as they are.
func format(data []byte) ([]byte, error) {
	var compact, out bytes.Buffer
	if err := json.Compact(&compact, data); err != nil {
		return nil, err
	}
	if err := json.Indent(&out, compact.Bytes(), "", "  "); err != nil {
		return nil, err
	}
	out.WriteByte('\n')
	return out.Bytes(), nil
}

// mustMarshal encodes v without escaping "<", ">" and "&". It only gets
// values that always encode.
func mustMarshal(v any) json.RawMessage {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		panic(err)
	}
	return bytes.TrimSpace(b.Bytes())
}

// object is a JSON object that keeps its keys in order. A Go map would
// shuffle the user's settings every time Blip saved them.
type object struct {
	keys []string
	vals map[string]json.RawMessage
}

// parseObject reads a JSON object, keeping key order. Empty input is an
// empty object (no settings file yet).
func parseObject(data []byte) (*object, error) {
	o := &object{vals: map[string]json.RawMessage{}}
	data = bytes.TrimPrefix(data, bom)
	if len(bytes.TrimSpace(data)) == 0 {
		return o, nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, errors.New("not a JSON object")
	}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key := tok.(string) // inside an object, the decoder only gives string keys here
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil {
			return nil, err
		}
		o.set(key, val)
	}
	if _, err := dec.Token(); err != nil { // the closing }
		return nil, err
	}
	// Only whitespace may follow; Claude Code doesn't load the file otherwise.
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("extra text after the settings")
	}
	return o, nil
}

func (o *object) get(key string) (json.RawMessage, bool) {
	v, ok := o.vals[key]
	return v, ok
}

// set replaces a value in place, or adds the key at the end.
func (o *object) set(key string, val json.RawMessage) {
	if o.vals == nil {
		o.vals = map[string]json.RawMessage{}
	}
	if _, ok := o.vals[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.vals[key] = val
}

func (o *object) remove(key string) {
	if _, ok := o.vals[key]; !ok {
		return
	}
	delete(o.vals, key)
	for i, k := range o.keys {
		if k == key {
			o.keys = append(o.keys[:i], o.keys[i+1:]...)
			break
		}
	}
}

// marshal writes the object back out, keys in order.
func (o *object) marshal() json.RawMessage {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(mustMarshal(k))
		b.WriteByte(':')
		b.Write(o.vals[k])
	}
	b.WriteByte('}')
	return b.Bytes()
}
