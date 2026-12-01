package store

import (
	"errors"
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// The project config.toml is versioned and may carry comments, so the
// functions below edit its text line by line instead of re-encoding it
// (see SPEC DEC-1.6).

// autoMoveToDoneLine matches an auto_move_to_done assignment: the prefix up
// to the value, the value, and whatever follows it (spaces, a comment).
var autoMoveToDoneLine = regexp.MustCompile(`^(\s*auto_move_to_done\s*=\s*)([^\s#]*)(.*)$`)

// autoMoveForwardLine matches an assignment of the old, refused key.
var autoMoveForwardLine = regexp.MustCompile(`^\s*auto_move_forward\s*=`)

// SetProjectAutoMoveToDone sets auto_move_to_done in the project config at
// path. An existing line is changed in place (keeping a trailing comment);
// otherwise a line is appended at the end. The file is left untouched when it
// already holds that value and has no auto_move_forward line; every such line
// is removed (SPEC MTD-3). A missing file is created.
func SetProjectAutoMoveToDone(path string, value bool) error {
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	text := string(data)
	want := strconv.FormatBool(value)
	eol := "\n"
	if strings.Contains(text, "\r\n") {
		eol = "\r\n"
	}

	all := strings.Split(text, "\n")
	lines := all[:0:0]
	for _, line := range all {
		if !autoMoveForwardLine.MatchString(line) {
			lines = append(lines, line)
		}
	}
	dropped := len(lines) != len(all)
	found := false
	changed := false
	for i, line := range lines {
		cr := strings.HasSuffix(line, "\r")
		m := autoMoveToDoneLine.FindStringSubmatch(strings.TrimSuffix(line, "\r"))
		if m == nil {
			continue
		}
		found = true
		if m[2] != want {
			lines[i] = m[1] + want + m[3]
			if cr {
				lines[i] += "\r"
			}
			changed = true
		}
		break
	}
	if found && !changed && !dropped {
		return nil
	}

	out := strings.Join(lines, "\n")
	if !found {
		if out != "" && !strings.HasSuffix(out, "\n") {
			out += eol
		}
		out += "auto_move_to_done = " + want + eol
	}
	return writeFilePreservingMode(path, out)
}

// UnsetProjectAutoMoveToDone removes the auto_move_to_done line from the
// project config at path, together with any auto_move_forward line, leaving
// everything else as it is. The file is left untouched when both are absent or the file does not exist.
func UnsetProjectAutoMoveToDone(path string) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	lines := strings.Split(string(data), "\n")
	kept := lines[:0:0]
	for _, line := range lines {
		if autoMoveToDoneLine.MatchString(strings.TrimSuffix(line, "\r")) || autoMoveForwardLine.MatchString(line) {
			continue
		}
		kept = append(kept, line)
	}
	if len(kept) == len(lines) {
		return nil
	}
	return writeFilePreservingMode(path, strings.Join(kept, "\n"))
}

func writeFilePreservingMode(path, content string) error {
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	return os.WriteFile(path, []byte(content), mode)
}

// SetUserAutoMoveToDone sets the option in the user config, keeping
// the other preferences and creating the file and its directory if missing.
// The file is not rewritten when it already holds that value.
func SetUserAutoMoveToDone(value bool) error {
	p := LoadUserPrefs()
	if p.AutoMoveToDone != nil && *p.AutoMoveToDone == value && !userHasOldKey() {
		return nil
	}
	p.AutoMoveToDone = &value
	return SaveUserPrefs(p)
}

// UnsetUserAutoMoveToDone removes the option from the user config,
// keeping the other preferences. The file is not touched when the key is
// absent.
func UnsetUserAutoMoveToDone() error {
	p := LoadUserPrefs()
	// An invalid value reads as unset in the prefs but is still in the file.
	if _, present := userAutoMoveToDoneRaw(); !present && !userHasOldKey() {
		return nil
	}
	p.AutoMoveToDone = nil
	return SaveUserPrefs(p)
}

// userHasOldKey reports whether the user config still has auto_move_forward.
// SaveUserPrefs only encodes known preferences, so rewriting drops it.
func userHasOldKey() bool {
	path, err := userConfigPath()
	if err != nil {
		return false
	}
	var raw map[string]any
	if _, err := toml.DecodeFile(path, &raw); err != nil {
		return false
	}
	_, ok := raw["auto_move_forward"]
	return ok
}

// userAutoMoveToDoneRaw returns the the option value in the user
// config whatever its type, and whether the key is there.
func userAutoMoveToDoneRaw() (any, bool) {
	path, err := userConfigPath()
	if err != nil {
		return nil, false
	}
	var raw map[string]any
	if _, err := toml.DecodeFile(path, &raw); err != nil {
		return nil, false
	}
	v, ok := raw["auto_move_to_done"]
	return v, ok
}
