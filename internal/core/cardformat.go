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
	Prompt   string    // Plain-words question that says what to write.
	Template string    // The format with this part marked "___", empty if none.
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
			Prompt: prompts[format+"/"+d.id][lang], Template: template(format, lang, d.id)}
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

// templates holds, per format, the sentence the composed text follows and
// the field IDs filling its placeholders in order.
var templates = map[string]struct {
	pattern map[string]string
	ids     []string
}{
	FormatUserStory: {l("Come %s, voglio %s, così che %s.", "As a %s, I want %s, so that %s."), []string{"role", "goal", "benefit"}},
	FormatJobStory:  {l("Quando %s, voglio %s, così da %s.", "When %s, I want to %s, so I can %s."), []string{"situation", "motivation", "outcome"}},
	FormatEpicHypothesis: {l(
		"Per %s che %s, %s è %s che %s. A differenza di %s, %s.",
		"For %s who %s, the %s is a %s that %s. Unlike %s, our solution %s.",
	), []string{"customers", "need", "solution", "what", "value", "alternative", "difference"}},
	FormatGherkin: {l("Dato %s, quando %s, allora %s.", "Given %s, when %s, then %s."), []string{"context", "action", "outcome"}},
}

// gherkinExtra is the clause an optional gherkin part adds to the sentence.
var gherkinExtra = map[string]map[string]string{
	"and": l("e", "and"),
	"but": l("ma", "but"),
}

// template shows the sentence of a format with the part id marked "___" and
// the others as "…". It is empty when the format has no sentence or the part
// is not in it.
func template(format, lang, id string) string {
	t, ok := templates[format]
	if !ok {
		return ""
	}
	args := make([]any, len(t.ids))
	found := false
	for i, x := range t.ids {
		args[i] = "…"
		if x == id {
			args[i] = "___"
			found = true
		}
	}
	text := fmt.Sprintf(t.pattern[lang], args...)
	if extra, ok := gherkinExtra[id]; ok && format == FormatGherkin {
		return strings.TrimSuffix(text, ".") + ", " + extra[lang] + " ___."
	}
	if !found {
		return ""
	}
	return text
}

// prompts holds the guiding question of every field, by "format/id". The
// answer is written in the card language, so the question is too.
var prompts = map[string]map[string]string{
	"user-story/role":    l("Chi ha questo bisogno? (completa \"Come …\")", "Who needs this? (complete \"As a …\")"),
	"user-story/goal":    l("Cosa vuole ottenere o fare questa persona? (completa \"voglio …\")", "What does this person want to do or get? (complete \"I want …\")"),
	"user-story/benefit": l("Perché le serve? Quale vantaggio ne ricava? (completa \"così che …\")", "Why does it matter to them? What do they gain? (complete \"so that …\")"),
	"user-story/notes":   l("Hai altre note da aggiungere? (facoltativo)", "Anything else worth noting? (optional)"),

	"job-story/situation":  l("In quale situazione ti trovi quando ti serve? (completa \"Quando …\")", "In what situation do you need this? (complete \"When …\")"),
	"job-story/motivation": l("Cosa vuoi poter fare in quella situazione? (completa \"voglio …\")", "What do you want to be able to do in that situation? (complete \"I want to …\")"),
	"job-story/outcome":    l("Quale risultato vuoi ottenere? (completa \"così da …\")", "What result do you want to get? (complete \"so I can …\")"),
	"job-story/notes":      l("Hai altre note da aggiungere? (facoltativo)", "Anything else worth noting? (optional)"),

	"epic-hypothesis/customers":   l("Per quali persone o clienti è pensata? (completa \"Per …\")", "Which people or customers is it for? (complete \"For …\")"),
	"epic-hypothesis/need":        l("Quale problema o bisogno hanno? (completa \"che …\")", "What problem or need do they have? (complete \"who …\")"),
	"epic-hypothesis/solution":    l("Come si chiama la soluzione proposta?", "What is the proposed solution called?"),
	"epic-hypothesis/what":        l("Che tipo di cosa è? (es. un servizio, una funzione, un report)", "What kind of thing is it? (e.g. a service, a feature, a report)"),
	"epic-hypothesis/value":       l("Quale beneficio principale offre? (completa \"che …\")", "What main benefit does it give? (complete \"that …\")"),
	"epic-hypothesis/alternative": l("Cosa usano oggi al suo posto? (completa \"A differenza di …\")", "What do they use today instead? (complete \"Unlike …\")"),
	"epic-hypothesis/difference":  l("In cosa è diversa e migliore la soluzione proposta?", "How is the proposed solution different and better?"),
	"epic-hypothesis/outcomes":    l("Quali risultati di business ti aspetti se funziona?", "Which business results do you expect if it works?"),
	"epic-hypothesis/indicators":  l("Quali segnali anticipati mostreranno che sta funzionando?", "Which early signals will show that it is working?"),
	"epic-hypothesis/notes":       l("Hai altre note da aggiungere? (facoltativo)", "Anything else worth noting? (optional)"),

	"29119/summary":     l("Riassumi il problema in una frase.", "Summarize the problem in one sentence."),
	"29119/environment": l("In quale ambiente si verifica? (es. versione, sistema, browser)", "In what environment does it happen? (e.g. version, system, browser)"),
	"29119/steps":       l("Quali passi servono per riprodurlo?", "Which steps reproduce it?"),
	"29119/expected":    l("Cosa dovrebbe succedere?", "What should happen?"),
	"29119/actual":      l("Cosa succede invece?", "What happens instead?"),
	"29119/severity":    l("Quanto è grave il problema?", "How serious is the problem?"),
	"29119/notes":       l("Hai altre note da aggiungere? (facoltativo)", "Anything else worth noting? (optional)"),

	"gherkin/context": l("Qual è il contesto di partenza? (completa \"Dato …\")", "What is the starting context? (complete \"Given …\")"),
	"gherkin/action":  l("Quale azione avviene? (completa \"quando …\")", "What action happens? (complete \"when …\")"),
	"gherkin/outcome": l("Quale risultato ti aspetti? (completa \"allora …\")", "What result do you expect? (complete \"then …\")"),
	"gherkin/and":     l("Vuoi aggiungere un altro risultato o condizione? (completa \"e …\")", "Anything to add to the result? (complete \"and …\")"),
	"gherkin/but":     l("C'è un'eccezione o un risultato escluso? (completa \"ma …\")", "Is there an exception or an excluded result? (complete \"but …\")"),
}
