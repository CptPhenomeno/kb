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

// CardsKey describes one key of the [cards] section.
type CardsKey struct {
	Name    string   // Full name, e.g. "cards.language".
	Allowed []string // Allowed values; the first one is the default.
}

// formatKey builds a key that allows the given formats, the first being the
// default. The format names are defined by core alone: naming one it does
// not define is a programming error, caught when the package loads.
func formatKey(name string, formats ...string) CardsKey {
	known := core.CardFormats()
	for _, f := range formats {
		if !slices.Contains(known, f) {
			panic(fmt.Sprintf("%s allows %q, which core does not define as a card format", name, f))
		}
	}
	return CardsKey{Name: name, Allowed: formats}
}

// CardsKeys lists the cards.* keys in display order. Formats and languages
// come from core; each key only states which of them it allows.
var CardsKeys = []CardsKey{
	{"cards.language", core.CardLanguages()},
	formatKey("cards.epic", core.FormatEpicHypothesis, core.FormatFree),
	formatKey("cards.story", core.FormatUserStory, core.FormatJobStory, core.FormatFree),
	formatKey("cards.task", core.FormatJobStory, core.FormatUserStory, core.FormatFree),
	formatKey("cards.bug", core.Format29119, core.FormatFree),
	formatKey("cards.subtask", core.FormatFree),
	formatKey("cards.criteria", core.FormatGherkin, core.FormatFree),
	formatKey("cards.tests", core.FormatGherkin, core.FormatFree),
}

// CardsKeyByName returns the cards key with that full name.
func CardsKeyByName(name string) (CardsKey, bool) {
	for _, k := range CardsKeys {
		if k.Name == name {
			return k, true
		}
	}
	return CardsKey{}, false
}

// Default is the value used when no file sets the key.
func (k CardsKey) Default() string { return k.Allowed[0] }

// Validate checks a value for the key.
func (k CardsKey) Validate(v string) error {
	for _, a := range k.Allowed {
		if a == v {
			return nil
		}
	}
	return fmt.Errorf("invalid %s %q: use %s", k.Name, v, strings.Join(k.Allowed, ", "))
}

// CardsValue is the effective value of a cards key and the level it comes
// from: "project", "global" or "default".
type CardsValue struct {
	Value  string
	Source string
}

// parseCardsSection validates the decoded [cards] table of the file at path
// and returns the values it sets, keyed by full name.
func parseCardsSection(path string, raw any) (map[string]string, error) {
	if raw == nil {
		return nil, nil
	}
	table, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: cards must be a table ([cards])", path)
	}
	out := map[string]string{}
	for name, v := range table {
		full := "cards." + name
		key, known := CardsKeyByName(full)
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

// loadUserCards reads the [cards] section of the user config. A missing or
// unparsable file reads as empty, as for the other preferences; an invalid
// value is an error.
func loadUserCards() (map[string]string, error) {
	path, err := userConfigPath()
	if err != nil {
		return nil, nil
	}
	var raw struct {
		Cards any `toml:"cards"`
	}
	if _, err := toml.DecodeFile(path, &raw); err != nil {
		return nil, nil
	}
	return parseCardsSection(path, raw.Cards)
}

// ResolveCards returns the effective value and source of every cards key:
// the project config wins, then the user config, then the default. A key
// missing in a file defers to the next level. The user file is validated on
// every call, even when the project wins.
func ResolveCards(project Config) (map[string]CardsValue, error) {
	user, err := loadUserCards()
	if err != nil {
		return nil, err
	}
	out := make(map[string]CardsValue, len(CardsKeys))
	for _, k := range CardsKeys {
		switch {
		case project.Cards[k.Name] != "":
			out[k.Name] = CardsValue{project.Cards[k.Name], "project"}
		case user[k.Name] != "":
			out[k.Name] = CardsValue{user[k.Name], "global"}
		default:
			out[k.Name] = CardsValue{k.Default(), "default"}
		}
	}
	return out, nil
}

func cardsShortName(full string) string { return strings.TrimPrefix(full, "cards.") }

var (
	cardsHeaderLine = regexp.MustCompile(`^\s*\[cards\]\s*(#.*)?$`)
	anyHeaderLine   = regexp.MustCompile(`^\s*\[`)
)

// cardsKeyLine matches an assignment of key; groups: prefix, value, rest.
func cardsKeyLine(short string) *regexp.Regexp {
	return regexp.MustCompile(`^(\s*` + regexp.QuoteMeta(short) + `\s*=\s*)("[^"]*"|[^\s#]*)(.*)$`)
}

// cardsSection returns the line range [start, end) of the [cards] section
// body in lines, or ok=false when there is no such section.
func cardsSection(lines []string) (start, end int, ok bool) {
	for i, l := range lines {
		if cardsHeaderLine.MatchString(strings.TrimSuffix(l, "\r")) {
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

// SetProjectCardsKey sets a cards key (full name, e.g. "cards.language") in
// the project config at path, editing the text line by line so comments and
// other keys survive. An existing line is changed in place, otherwise the
// key is added at the end of the [cards] section, which is created if
// missing. A missing file is created.
func SetProjectCardsKey(path, name, value string) error {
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
	short := cardsShortName(name)
	assign := short + " = " + fmt.Sprintf("%q", value)

	start, end, ok := cardsSection(lines)
	if !ok {
		out := text
		if out != "" && !strings.HasSuffix(out, "\n") {
			out += eol
		}
		if out != "" {
			out += eol
		}
		out += "[cards]" + eol + assign + eol
		return writeFilePreservingMode(path, out)
	}
	re := cardsKeyLine(short)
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

// UnsetProjectCardsKey removes a cards key from the project config at path,
// leaving everything else as it is. The file is untouched when the key or
// the file is absent.
func UnsetProjectCardsKey(path, name string) error {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	lines := strings.Split(string(data), "\n")
	start, end, ok := cardsSection(lines)
	if !ok {
		return nil
	}
	re := cardsKeyLine(cardsShortName(name))
	for i := start; i < end; i++ {
		if re.MatchString(strings.TrimSuffix(lines[i], "\r")) {
			lines = append(lines[:i], lines[i+1:]...)
			return writeFilePreservingMode(path, strings.Join(lines, "\n"))
		}
	}
	return nil
}

// SetUserCardsKey sets a cards key in the user config, keeping the other
// preferences.
func SetUserCardsKey(name, value string) error {
	p := LoadUserPrefs()
	if p.Cards[name] == value {
		return nil
	}
	if p.Cards == nil {
		p.Cards = map[string]string{}
	}
	p.Cards[name] = value
	return SaveUserPrefs(p)
}

// UnsetUserCardsKey removes a cards key from the user config, keeping the
// other preferences. The file is untouched when the key is absent.
func UnsetUserCardsKey(name string) error {
	p := LoadUserPrefs()
	if _, ok := p.Cards[name]; !ok {
		return nil
	}
	delete(p.Cards, name)
	return SaveUserPrefs(p)
}
