package core

import (
	"fmt"
	"slices"
	"strings"
)

// FieldKind tells how a format field is answered.
type FieldKind string

const (
	// FieldText is a single-line (or free) text answer.
	FieldText FieldKind = "text"
	// FieldList is an answer with one entry per line.
	FieldList FieldKind = "list"
	// FieldChoice is an answer taken from Options.
	FieldChoice FieldKind = "choice"
)

// Field is one answer a format asks for, in a given language.
type Field struct {
	ID       string    // Stable key of the answer, same in every language.
	Label    string    // Keyword or heading shown in the composed text.
	Prompt   string    // The card's own word that precedes the field, such as "Quando:".
	Kind     FieldKind // How the answer is given.
	Required bool      // False for optional parts such as notes.
	Options  []string  // Allowed values for FieldChoice, in the language.
}

// Card languages.
const (
	LangIT = "it"
	LangEN = "en"
)

// Card format names: the single definition of the formats. The cards.* keys
// of the configuration only choose among these.
const (
	FormatUserStory      = "user-story"
	FormatJobStory       = "job-story"
	FormatEpicHypothesis = "epic-hypothesis"
	Format29119          = "29119"
	FormatGherkin        = "gherkin"
	FormatFree           = "free" // Its single field is used as is.
)

// CardLanguages returns the card languages, the default first.
func CardLanguages() []string { return []string{LangIT, LangEN} }

type fieldDef struct {
	id       string
	kind     FieldKind
	required bool
	label    map[string]string
	options  map[string][]string
}

type formatDef struct {
	fields []fieldDef
	// compose builds the text from trimmed answers.
	compose func(lang string, a map[string]string, labels map[string]string) string
}

func l(it, en string) map[string]string { return map[string]string{LangIT: it, LangEN: en} }

var notesField = fieldDef{"notes", FieldText, false, l("Note", "Notes"), nil}

func sentence(pattern map[string]string, ids ...string) func(string, map[string]string, map[string]string) string {
	return func(lang string, a map[string]string, _ map[string]string) string {
		args := make([]any, len(ids))
		for i, id := range ids {
			args[i] = a[id]
		}
		return fmt.Sprintf(pattern[lang], args...)
	}
}

func numbered(lines []string) string {
	out := make([]string, len(lines))
	for i, s := range lines {
		out[i] = fmt.Sprintf("%d. %s", i+1, s)
	}
	return strings.Join(out, "\n")
}

func bulleted(lines []string) string {
	out := make([]string, len(lines))
	for i, s := range lines {
		out[i] = "- " + s
	}
	return strings.Join(out, "\n")
}

func entries(s string) []string {
	var out []string
	for _, ln := range strings.Split(s, "\n") {
		if ln = strings.TrimSpace(ln); ln != "" {
			out = append(out, ln)
		}
	}
	return out
}

var cardFormats = map[string]formatDef{
	FormatUserStory: {
		fields: []fieldDef{
			{"role", FieldText, true, l("ruolo", "role"), nil},
			{"goal", FieldText, true, l("obiettivo", "goal"), nil},
			{"benefit", FieldText, true, l("beneficio", "benefit"), nil},
		},
		compose: sentence(l("Come %s, voglio %s, così che %s.", "As a %s, I want %s, so that %s."), "role", "goal", "benefit"),
	},
	FormatJobStory: {
		fields: []fieldDef{
			{"situation", FieldText, true, l("situazione", "situation"), nil},
			{"motivation", FieldText, true, l("motivazione", "motivation"), nil},
			{"outcome", FieldText, true, l("risultato", "outcome"), nil},
		},
		compose: sentence(l("Quando %s, voglio %s, così da %s.", "When %s, I want to %s, so I can %s."), "situation", "motivation", "outcome"),
	},
	FormatEpicHypothesis: {
		fields: []fieldDef{
			{"customers", FieldText, true, l("destinatari", "customers"), nil},
			{"need", FieldText, true, l("bisogno", "need"), nil},
			{"solution", FieldText, true, l("soluzione", "solution"), nil},
			{"what", FieldText, true, l("cosa", "what"), nil},
			{"value", FieldText, true, l("valore", "value"), nil},
			{"alternative", FieldText, true, l("alternativa", "alternative"), nil},
			{"difference", FieldText, true, l("differenza", "difference"), nil},
			{"outcomes", FieldList, true, l("Risultati attesi", "Business outcomes"), nil},
			{"indicators", FieldList, true, l("Indicatori", "Leading indicators"), nil},
		},
		compose: func(lang string, a map[string]string, labels map[string]string) string {
			head := sentence(l(
				"Per %s che %s, %s è %s che %s. A differenza di %s, %s.",
				"For %s who %s, the %s is a %s that %s. Unlike %s, our solution %s.",
			), "customers", "need", "solution", "what", "value", "alternative", "difference")(lang, a, nil)
			return head + "\n\n" + labels["outcomes"] + "\n" + bulleted(entries(a["outcomes"])) +
				"\n\n" + labels["indicators"] + "\n" + bulleted(entries(a["indicators"]))
		},
	},
	Format29119: {
		fields: []fieldDef{
			{"summary", FieldText, true, l("Sommario", "Summary"), nil},
			{"environment", FieldText, true, l("Ambiente", "Environment"), nil},
			{"steps", FieldList, true, l("Passi per riprodurre", "Steps to reproduce"), nil},
			{"expected", FieldText, true, l("Risultato atteso", "Expected result"), nil},
			{"actual", FieldText, true, l("Risultato effettivo", "Actual result"), nil},
			{"severity", FieldChoice, true, l("Gravità", "Severity"), map[string][]string{
				LangIT: {"critica", "alta", "media", "bassa"},
				LangEN: {"critical", "high", "medium", "low"},
			}},
		},
		compose: func(_ string, a map[string]string, labels map[string]string) string {
			var parts []string
			for _, id := range []string{"summary", "environment", "steps", "expected", "actual", "severity"} {
				body := a[id]
				if id == "steps" {
					body = numbered(entries(body))
				}
				parts = append(parts, labels[id]+"\n"+body)
			}
			return strings.Join(parts, "\n\n")
		},
	},
	FormatGherkin: {
		fields: []fieldDef{
			{"context", FieldText, true, l("Dato", "Given"), nil},
			{"action", FieldText, true, l("quando", "when"), nil},
			{"outcome", FieldText, true, l("allora", "then"), nil},
			{"and", FieldText, false, l("e", "and"), nil},
			{"but", FieldText, false, l("ma", "but"), nil},
		},
		compose: func(_ string, a map[string]string, labels map[string]string) string {
			s := labels["context"] + " " + a["context"] + ", " + labels["action"] + " " + a["action"] +
				", " + labels["outcome"] + " " + a["outcome"]
			for _, id := range []string{"and", "but"} {
				if a[id] != "" {
					s += ", " + labels[id] + " " + a[id]
				}
			}
			return s
		},
	},
	FormatFree: {
		fields: []fieldDef{{"text", FieldText, false, l("Testo", "Text"), nil}},
	},
}

// CardFormats returns the names of the known formats.
func CardFormats() []string {
	names := make([]string, 0, len(cardFormats))
	for n := range cardFormats {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

func cardFormat(format, lang string) (formatDef, error) {
	f, ok := cardFormats[format]
	if !ok {
		return f, fmt.Errorf("unknown card format %q", format)
	}
	if lang != LangIT && lang != LangEN {
		return f, fmt.Errorf("unknown card language %q: use %s, %s", lang, LangIT, LangEN)
	}
	return f, nil
}

// CardFields returns the fields of a format in a language, in asking order.
// The optional notes field comes last, except for the free format, which has
// only its text. Gherkin entries have no notes.
func CardFields(format, lang string) ([]Field, error) {
	f, err := cardFormat(format, lang)
	if err != nil {
		return nil, err
	}
	defs := f.fields
	if format != FormatFree && format != FormatGherkin {
		defs = append(slices.Clone(defs), notesField)
	}
	out := make([]Field, len(defs))
	for i, d := range defs {
		out[i] = Field{ID: d.id, Label: d.label[lang], Kind: d.kind, Required: d.required, Options: d.options[lang],
			Prompt: fieldPrompt(format, lang, d)}
	}
	return out, nil
}

// ComposeCard builds the text of a card from the answers keyed by field ID.
// List answers hold one entry per line. A non-empty "notes" answer follows
// the text after a blank line, under the "Note"/"Notes" heading. The free
// format returns its "text" answer unchanged. Missing required answers and
// choices outside the allowed options are errors.
func ComposeCard(format, lang string, answers map[string]string) (string, error) {
	f, err := cardFormat(format, lang)
	if err != nil {
		return "", err
	}
	if format == FormatFree {
		return answers["text"], nil
	}
	fields, _ := CardFields(format, lang)
	a := map[string]string{}
	labels := map[string]string{}
	for _, fd := range fields {
		v := strings.TrimSpace(answers[fd.ID])
		if fd.Required && v == "" {
			return "", fmt.Errorf("missing answer %q (%s)", fd.ID, fd.Label)
		}
		if fd.Kind == FieldChoice && !slices.Contains(fd.Options, v) {
			return "", fmt.Errorf("invalid %s %q: use %s", fd.ID, v, strings.Join(fd.Options, ", "))
		}
		if fd.Kind == FieldList && fd.Required && len(entries(v)) == 0 {
			return "", fmt.Errorf("missing answer %q (%s)", fd.ID, fd.Label)
		}
		a[fd.ID] = v
		labels[fd.ID] = fd.Label
	}
	text := f.compose(lang, a, labels)
	if a["notes"] != "" {
		text += "\n\n" + labels["notes"] + "\n" + a["notes"]
	}
	return text, nil
}

// keywords holds, by "format/id", the word of the card that precedes a field
// where it differs from the label. Other text fields use their label, and
// lists and choices keep their heading.
var keywords = map[string]map[string]string{
	"user-story/role":    l("Come:", "As a:"),
	"user-story/goal":    l("voglio:", "I want:"),
	"user-story/benefit": l("così che:", "so that:"),

	"job-story/situation":  l("Quando:", "When:"),
	"job-story/motivation": l("voglio:", "I want to:"),
	"job-story/outcome":    l("così da:", "so I can:"),

	"epic-hypothesis/customers":   l("Per:", "For:"),
	"epic-hypothesis/need":        l("che:", "who:"),
	"epic-hypothesis/solution":    l("la soluzione:", "the solution:"),
	"epic-hypothesis/what":        l("è:", "is a:"),
	"epic-hypothesis/value":       l("che:", "that:"),
	"epic-hypothesis/alternative": l("A differenza di:", "Unlike:"),
	"epic-hypothesis/difference":  l("la nostra soluzione:", "our solution:"),
}

// fieldPrompt returns what is shown before the user types a field.
func fieldPrompt(format, lang string, d fieldDef) string {
	if k, ok := keywords[format+"/"+d.id]; ok {
		return k[lang]
	}
	if d.kind != FieldText || format == FormatFree {
		return d.label[lang]
	}
	return d.label[lang] + ":"
}
