package store

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// User preferences live outside the project, in $XDG_CONFIG_HOME/kb (or the
// platform's user config directory): they are personal, unlike the
// versioned .kanban/config.toml.

// UserPrefs are the personal preferences of the TUI user.
type UserPrefs struct {
	Theme        string `toml:"theme,omitempty"`
	ShowParents  *bool  `toml:"show_parents,omitempty"`  // epics and stories on the board
	BoardSort    string `toml:"board_sort,omitempty"`    // "recent" or "manual"
	CommandBar   string `toml:"command_bar,omitempty"`   // "compact" or "full"
	BoardCounter string `toml:"board_counter,omitempty"` // "cards" or "points"

	// AutoMoveToDone is the default for boards that do not set it; nil
	// means not set. Read and validated by ResolveAutoMoveToDone.
	AutoMoveToDone *bool `toml:"auto_move_to_done,omitempty"`

	// Cards holds the [cards] section keyed by full name ("cards.language");
	// it is written as the [cards] table. Validated by ResolveCards.
	Cards map[string]string `toml:"-"`

	// TUI holds the [tui] section keyed by full name ("tui.start_view"),
	// kept so that saving other preferences does not drop it. Validated by
	// ResolveTUI.
	TUI map[string]string `toml:"-"`
}

// Counter is the lane counter mode: "points", or "cards" for a missing or
// unknown value.
func (p UserPrefs) Counter() string {
	if p.BoardCounter == "points" {
		return "points"
	}
	return "cards"
}

func userConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "kb", "config.toml"), nil
}

// LoadUserPrefs reads the user preferences; missing or unreadable
// preferences are empty.
func LoadUserPrefs() UserPrefs {
	var p UserPrefs
	path, err := userConfigPath()
	if err != nil {
		return p
	}
	// The option is read loosely so that a non-boolean value does not
	// make the decoder drop the other preferences; a bad value reads as unset
	// (ResolveAutoMoveToDone reports it).
	raw := struct {
		UserPrefs
		AutoMoveToDone any            `toml:"auto_move_to_done"`
		Cards          map[string]any `toml:"cards"`
		TUI            map[string]any `toml:"tui"`
	}{}
	_, _ = toml.DecodeFile(path, &raw)
	p = raw.UserPrefs
	p.Cards = stringValues(sectionCards, raw.Cards)
	p.TUI = stringValues(sectionTUI, raw.TUI)
	if b, ok := raw.AutoMoveToDone.(bool); ok {
		p.AutoMoveToDone = &b
	}
	return p
}

// stringValues keeps the string values of a decoded section, keyed by full
// name; nil when there are none.
func stringValues(section string, raw map[string]any) map[string]string {
	var out map[string]string
	for k, v := range raw {
		if s, ok := v.(string); ok {
			if out == nil {
				out = map[string]string{}
			}
			out[section+"."+k] = s
		}
	}
	return out
}

// shortNames strips the section from the keys, as they are written in the
// file; nil when empty.
func shortNames(values map[string]string) map[string]string {
	if len(values) == 0 {
		return nil
	}
	out := make(map[string]string, len(values))
	for k, v := range values {
		_, short, _ := strings.Cut(k, ".")
		out[short] = v
	}
	return out
}

// SaveUserPrefs writes the user preferences.
func SaveUserPrefs(p UserPrefs) error {
	path, err := userConfigPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	buf.WriteString("# kb user preferences (not tied to a project).\n")
	out := struct {
		UserPrefs
		Cards map[string]string `toml:"cards,omitempty"`
		TUI   map[string]string `toml:"tui,omitempty"`
	}{UserPrefs: p, Cards: shortNames(p.Cards), TUI: shortNames(p.TUI)}
	if err := toml.NewEncoder(&buf).Encode(out); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

// LoadUserTheme returns the theme saved in the user preferences, or "".
func LoadUserTheme() string { return LoadUserPrefs().Theme }

// SaveUserTheme stores the theme, keeping the other preferences.
func SaveUserTheme(name string) error {
	p := LoadUserPrefs()
	p.Theme = name
	return SaveUserPrefs(p)
}

// SaveUserShowParents stores whether epics and stories are shown on the
// board, keeping the other preferences.
func SaveUserShowParents(show bool) error {
	p := LoadUserPrefs()
	p.ShowParents = &show
	return SaveUserPrefs(p)
}

// SaveUserBoardSort stores the order of the board columns ("recent" or
// "manual"), keeping the other preferences.
func SaveUserBoardSort(order string) error {
	p := LoadUserPrefs()
	p.BoardSort = order
	return SaveUserPrefs(p)
}

// SaveUserCommandBar stores the command bar mode ("compact" or "full"),
// keeping the other preferences.
func SaveUserCommandBar(mode string) error {
	p := LoadUserPrefs()
	p.CommandBar = mode
	return SaveUserPrefs(p)
}

// SaveUserBoardCounter stores what the board counters count ("cards" or
// "points"), keeping the other preferences.
func SaveUserBoardCounter(mode string) error {
	p := LoadUserPrefs()
	p.BoardCounter = mode
	return SaveUserPrefs(p)
}
