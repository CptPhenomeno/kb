package store

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/CptPhenomeno/kb/internal/core"
)

// Sections of the config files that hold keys with a closed set of values.
const (
	sectionCards = "cards"
	sectionTUI   = "tui"
)

// ConfigKey describes one key of a section ([cards] or [tui]). Both sections
// share the same mechanism: closed values, the first one the default, and
// resolution project, then global, then default.
type ConfigKey struct {
	Name    string   // Full name, e.g. "cards.language" or "tui.start_view".
	Allowed []string // Allowed values; the first one is the default.
}

// Section is the config section the key lives in, the part of the name
// before the dot.
func (k ConfigKey) Section() string {
	sec, _, _ := strings.Cut(k.Name, ".")
	return sec
}

// Short is the key name inside its section, e.g. "language".
func (k ConfigKey) Short() string {
	_, short, _ := strings.Cut(k.Name, ".")
	return short
}

// formatKey builds a key that allows the given formats, the first being the
// default. The format names are defined by core alone: naming one it does
// not define is a programming error, caught when the package loads.
func formatKey(name string, formats ...string) ConfigKey {
	known := core.CardFormats()
	for _, f := range formats {
		if !slices.Contains(known, f) {
			panic(fmt.Sprintf("%s allows %q, which core does not define as a card format", name, f))
		}
	}
	return ConfigKey{Name: name, Allowed: formats}
}

// CardsKeys lists the cards.* keys in display order. Formats and languages
// come from core; each key only states which of them it allows.
var CardsKeys = []ConfigKey{
	{"cards.language", core.CardLanguages()},
	formatKey("cards.epic", core.FormatEpicBrief, core.FormatFree),
	formatKey("cards.story", core.FormatUserStory, core.FormatJobStory, core.FormatFree),
	formatKey("cards.task", core.FormatJobStory, core.FormatUserStory, core.FormatFree),
	formatKey("cards.bug", core.Format29119, core.FormatFree),
	formatKey("cards.subtask", core.FormatFree),
	formatKey("cards.criteria", core.FormatGherkin, core.FormatFree),
	formatKey("cards.tests", core.FormatGherkin, core.FormatFree),
}

// TUIKeys lists the tui.* keys in display order.
var TUIKeys = []ConfigKey{
	{"tui.start_view", []string{"board", "tree", "activity"}},
	{"tui.tree_collapsed", []string{"done", "none", "all"}},
}

// sectionKeys returns the keys of a section.
func sectionKeys(section string) []ConfigKey {
	if section == sectionTUI {
		return TUIKeys
	}
	return CardsKeys
}

func keyByName(keys []ConfigKey, name string) (ConfigKey, bool) {
	for _, k := range keys {
		if k.Name == name {
			return k, true
		}
	}
	return ConfigKey{}, false
}

// CardsKeyByName returns the cards key with that full name.
func CardsKeyByName(name string) (ConfigKey, bool) { return keyByName(CardsKeys, name) }

// TUIKeyByName returns the tui key with that full name.
func TUIKeyByName(name string) (ConfigKey, bool) { return keyByName(TUIKeys, name) }

// Default is the value used when no file sets the key.
func (k ConfigKey) Default() string { return k.Allowed[0] }

// Validate checks a value for the key.
func (k ConfigKey) Validate(v string) error {
	for _, a := range k.Allowed {
		if a == v {
			return nil
		}
	}
	return fmt.Errorf("invalid %s %q: use %s", k.Name, v, strings.Join(k.Allowed, ", "))
}

// ConfigValue is the effective value of a [cards] or [tui] key and the level
// it comes from: "project", "global" or "default".
type ConfigValue struct {
	Value  string
	Source string
}

// parseSection validates the decoded table of a section ("cards" or "tui")
// of the file at path and returns the values it sets, keyed by full name.
func parseSection(path, section string, raw any) (map[string]string, error) {
	if raw == nil {
		return nil, nil
	}
	table, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: %s must be a table ([%s])", path, section, section)
	}
	keys := sectionKeys(section)
	out := map[string]string{}
	for name, v := range table {
		full := section + "." + name
		key, known := keyByName(keys, full)
		if !known {
			return nil, fmt.Errorf("%s: unknown key %s", path, full)
		}
		s, isStr := v.(string)
		if !isStr {
			return nil, fmt.Errorf("%s: invalid %s %#v: use %s", path, full, v, strings.Join(key.Allowed, ", "))
		}
		if err := key.Validate(s); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		out[full] = s
	}
	return out, nil
}

// loadUserSection reads one section of the user config. A missing or
// unparsable file reads as empty, as for the other preferences; an invalid
// value is an error.
func loadUserSection(section string) (map[string]string, error) {
	path, err := userConfigPath()
	if err != nil {
		return nil, nil
	}
	var raw map[string]any
	if _, err := toml.DecodeFile(path, &raw); err != nil {
		return nil, nil
	}
	return parseSection(path, section, raw[section])
}

// resolveSection returns the effective value and source of every key of a
// section: the project values win, then the user config, then the default.
// A key missing in a file defers to the next level. The user file is
// validated on every call, even when the project wins.
func resolveSection(section string, project map[string]string) (map[string]ConfigValue, error) {
	user, err := loadUserSection(section)
	if err != nil {
		return nil, err
	}
	keys := sectionKeys(section)
	out := make(map[string]ConfigValue, len(keys))
	for _, k := range keys {
		switch {
		case project[k.Name] != "":
			out[k.Name] = ConfigValue{project[k.Name], "project"}
		case user[k.Name] != "":
			out[k.Name] = ConfigValue{user[k.Name], "global"}
		default:
			out[k.Name] = ConfigValue{k.Default(), "default"}
		}
	}
	return out, nil
}

// ResolveCards returns the effective value and source of every cards key.
func ResolveCards(project Config) (map[string]ConfigValue, error) {
	return resolveSection(sectionCards, project.Cards)
}

// ResolveTUI returns the effective value and source of every tui key.
func ResolveTUI(project Config) (map[string]ConfigValue, error) {
	return resolveSection(sectionTUI, project.TUI)
}

var anyHeaderLine = regexp.MustCompile(`^\s*\[`)

// sectionHeaderLine matches the header line of a section, e.g. [cards].
func sectionHeaderLine(section string) *regexp.Regexp {
	return regexp.MustCompile(`^\s*\[` + regexp.QuoteMeta(section) + `\]\s*(#.*)?$`)
}

// keyLine matches an assignment of key; groups: prefix, value, rest.
func keyLine(short string) *regexp.Regexp {
	return regexp.MustCompile(`^(\s*` + regexp.QuoteMeta(short) + `\s*=\s*)("[^"]*"|[^\s#]*)(.*)$`)
}

// findSection returns the line range [start, end) of the body of a section
// in lines, or ok=false when there is no such section.
func findSection(lines []string, section string) (start, end int, ok bool) {
	header := sectionHeaderLine(section)
	for i, l := range lines {
		if header.MatchString(strings.TrimSuffix(l, "\r")) {
			start = i + 1
			end = len(lines)
			for j := start; j < len(lines); j++ {
				if anyHeaderLine.MatchString(lines[j]) {
					end = j
					break
				}
			}
			return start, end, true
		}
	}
	return 0, 0, false
}

// SetProjectConfigKey sets a [cards] or [tui] key (full name, e.g.
// "cards.language" or "tui.start_view") in the project config at path,
// editing the text line by line so comments and other keys survive. An
// existing line is changed in place, otherwise the key is added at the end of
// its section, which is created if missing. A missing file is created.
func SetProjectConfigKey(path, name, value string) error {
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	text := string(data)
	eol := "\n"
	if strings.Contains(text, "\r\n") {
		eol = "\r\n"
	}
	lines := strings.Split(text, "\n")
	section, short, _ := strings.Cut(name, ".")
	assign := short + " = " + fmt.Sprintf("%q", value)

	start, end, ok := findSection(lines, section)
	if !ok {
		out := text
		if out != "" && !strings.HasSuffix(out, "\n") {
			out += eol
		}
		if out != "" {
			out += eol
		}
		out += "[" + section + "]" + eol + assign + eol
		return writeFilePreservingMode(path, out)
	}
	re := keyLine(short)
	for i := start; i < end; i++ {
		cr := strings.HasSuffix(lines[i], "\r")
		m := re.FindStringSubmatch(strings.TrimSuffix(lines[i], "\r"))
		if m == nil {
			continue
		}
		repl := m[1] + fmt.Sprintf("%q", value) + m[3]
		if repl == strings.TrimSuffix(lines[i], "\r") {
			return nil
		}
		lines[i] = repl
		if cr {
			lines[i] += "\r"
		}
		return writeFilePreservingMode(path, strings.Join(lines, "\n"))
	}
	// Insert after the last non-blank line of the section body.
	at := end
	for at > start && strings.TrimSpace(lines[at-1]) == "" {
		at--
	}
	ins := assign
	if eol == "\r\n" {
		ins += "\r"
	}
	lines = append(lines[:at], append([]string{ins}, lines[at:]...)...)
	return writeFilePreservingMode(path, strings.Join(lines, "\n"))
}

// UnsetProjectConfigKey removes a [cards] or [tui] key from the project
// config at path, leaving everything else as it is. The file is untouched
// when the key or the file is absent.
func UnsetProjectConfigKey(path, name string) error {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	lines := strings.Split(string(data), "\n")
	section, short, _ := strings.Cut(name, ".")
	start, end, ok := findSection(lines, section)
	if !ok {
		return nil
	}
	re := keyLine(short)
	for i := start; i < end; i++ {
		if re.MatchString(strings.TrimSuffix(lines[i], "\r")) {
			lines = append(lines[:i], lines[i+1:]...)
			return writeFilePreservingMode(path, strings.Join(lines, "\n"))
		}
	}
	return nil
}

// userSection returns the user preferences map that holds the section of a
// key, allocating it when needed.
func userSection(p *UserPrefs, name string) map[string]string {
	if strings.HasPrefix(name, "tui.") {
		if p.TUI == nil {
			p.TUI = map[string]string{}
		}
		return p.TUI
	}
	if p.Cards == nil {
		p.Cards = map[string]string{}
	}
	return p.Cards
}

// SetUserConfigKey sets a [cards] or [tui] key in the user config, keeping
// the other preferences. It does not validate the value.
func SetUserConfigKey(name, value string) error {
	p := LoadUserPrefs()
	section := userSection(&p, name)
	if v, ok := section[name]; ok && v == value {
		return nil
	}
	section[name] = value
	return SaveUserPrefs(p)
}

// UnsetUserConfigKey removes a [cards] or [tui] key from the user config,
// keeping the other preferences. The file is untouched when the key is
// absent.
func UnsetUserConfigKey(name string) error {
	p := LoadUserPrefs()
	section := userSection(&p, name)
	if _, ok := section[name]; !ok {
		return nil
	}
	delete(section, name)
	return SaveUserPrefs(p)
}
