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

// autoMoveForwardLine matches an auto_move_forward assignment: the prefix up
// to the value, the value, and whatever follows it (spaces, a comment).
var autoMoveForwardLine = regexp.MustCompile(`^(\s*auto_move_forward\s*=\s*)([^\s#]*)(.*)$`)

// SetProjectAutoMoveForward sets auto_move_forward in the project config at
// path. An existing line is changed in place (keeping a trailing comment);
// otherwise a line is appended at the end. The file is left untouched when it
// already holds that value. A missing file is created.
func SetProjectAutoMoveForward(path string, value bool) error {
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

	lines := strings.Split(text, "\n")
	found := false
	for i, line := range lines {
		cr := strings.HasSuffix(line, "\r")
		m := autoMoveForwardLine.FindStringSubmatch(strings.TrimSuffix(line, "\r"))
		if m == nil {
			continue
		}
		if m[2] == want {
			return nil
		}
		lines[i] = m[1] + want + m[3]
		if cr {
			lines[i] += "\r"
		}
		found = true
		break
	}

	var out string
	if found {
		out = strings.Join(lines, "\n")
	} else {
		out = text
		if out != "" && !strings.HasSuffix(out, "\n") {
			out += eol
		}
		out += "auto_move_forward = " + want + eol
	}
	return writeFilePreservingMode(path, out)
}

// UnsetProjectAutoMoveForward removes the auto_move_forward line from the
// project config at path, leaving everything else as it is. The file is left
// untouched when the key is absent or the file does not exist.
func UnsetProjectAutoMoveForward(path string) error {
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
		if autoMoveForwardLine.MatchString(strings.TrimSuffix(line, "\r")) {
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

// SetUserAutoMoveForward sets auto_move_forward in the user config, keeping
// the other preferences and creating the file and its directory if missing.
// The file is not rewritten when it already holds that value.
func SetUserAutoMoveForward(value bool) error {
	p := LoadUserPrefs()
	if p.AutoMoveForward != nil && *p.AutoMoveForward == value {
		return nil
	}
	p.AutoMoveForward = &value
	return SaveUserPrefs(p)
}

// UnsetUserAutoMoveForward removes auto_move_forward from the user config,
// keeping the other preferences. The file is not touched when the key is
// absent.
func UnsetUserAutoMoveForward() error {
	p := LoadUserPrefs()
	// An invalid value reads as unset in the prefs but is still in the file.
	if _, present := userAutoMoveForwardRaw(); !present {
		return nil
	}
	p.AutoMoveForward = nil
	return SaveUserPrefs(p)
}

// userAutoMoveForwardRaw returns the auto_move_forward value in the user
// config whatever its type, and whether the key is there.
func userAutoMoveForwardRaw() (any, bool) {
	path, err := userConfigPath()
	if err != nil {
		return nil, false
	}
	var raw map[string]any
	if _, err := toml.DecodeFile(path, &raw); err != nil {
		return nil, false
	}
	v, ok := raw["auto_move_forward"]
	return v, ok
}
