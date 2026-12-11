package core

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// The card question flow is a stateless engine: given the answers so far it
// returns the next question, or the draft of the item once every question is
// answered. The terminal loop of `kb card` and any other front end drive the
// same function, so questions, order and composed text never differ.
//
// Answers are a flat map from question ID to the text answered:
//
//	type, parent, title
//	field.<id>            fields of the format of the type ("field.text" for free)
//	criteria.<n>.<id>     entry n of the acceptance criteria (stories, epics)
//	tests.<n>.<id>        entry n of the tests (leaf types)
//	points, priority, tags, spec, blocks
//
// An entry part of the format is "context" and the rest for Gherkin, "text"
// for free. An empty first part of entry n ends the list. Lists (tags,
// blocks) are comma separated; list fields have one entry per line. A key
// present with an empty value is an answer: it takes the default, or leaves
// an optional question empty.

// CardKind tells how a question is answered.
type CardKind string

// Question kinds.
const (
	CardText    CardKind = "text"
	CardChoice  CardKind = "choice"
	CardMulti   CardKind = "multi"
	CardList    CardKind = "list"
	CardConfirm CardKind = "confirm" // Asked by the front end after the preview.
)

// CardOption is one allowed value of a choice or multi question.
type CardOption struct {
	Value string
	Label string
}

// CardQuestion is the next thing to ask.
type CardQuestion struct {
	ID       string
	Text     string
	Kind     CardKind
	Options  []CardOption
	Default  string
	Optional bool   // An empty answer is accepted.
	EndsList bool   // An empty answer ends the entries asked so far.
	Error    string // Why the previous answer to this question was refused.
}

// CardItem is an item of the board as the flow needs to know it.
type CardItem struct {
	ID    string
	Ref   string
	Type  Type
	Title string
}

// CardSetup is everything besides the answers that shapes the questions.
type CardSetup struct {
	Language string
	Formats  map[Type]string // Format of the description by type.
	Criteria string          // Format of the acceptance criteria.
	Tests    string          // Format of the tests.
	Items    []CardItem      // The items of the board, for parent and blocks.
	Tags     []string        // The tags of the board.
}

// CardDraft is the item the answers describe, ready to preview or create.
type CardDraft struct {
	Item   Item     // No ID, status or timestamps yet.
	Blocks []string // IDs of the items it blocks.
}

// CardStep is the result of one call: a question, or the draft.
type CardStep struct {
	Question *CardQuestion
	Draft    *CardDraft
}

// NextCardStep returns the first question the answers leave open or refuse,
// or the draft when none is left. The error reports a setup problem or a
// board that cannot hold the item (for example a subtask with no task).
func NextCardStep(s CardSetup, a map[string]string) (CardStep, error) {
	f := &cardFlow{s: s, a: a}
	if q := f.run(); q != nil {
		return CardStep{Question: q}, f.err
	}
	if f.err != nil {
		return CardStep{}, f.err
	}
	return CardStep{Draft: &f.draft}, nil
}

type cardFlow struct {
	s     CardSetup
	a     map[string]string
	draft CardDraft
	err   error
}

// ask evaluates question q against its answer. It returns true, with q
// completed, when the question must be shown; otherwise it returns the
// normalized answer.
func (f *cardFlow) ask(q *CardQuestion, check func(string) error) (string, bool) {
	raw, ok := f.a[q.ID]
	if !ok {
		return "", true
	}
	v := strings.TrimSpace(raw)
	if q.Kind == CardList {
		v = strings.Join(entries(raw), "\n")
	}
	if v == "" {
		v = q.Default
	}
	if v == "" {
		if q.Optional {
			return "", false
		}
		q.Error = "an answer is required"
		return "", true
	}
	if q.Kind == CardChoice && check == nil && !hasOption(q.Options, v) {
		q.Error = "use one of: " + optionValues(q.Options)
		return "", true
	}
	if check != nil {
		if err := check(v); err != nil {
			q.Error = err.Error()
			return "", true
		}
	}
	return v, false
}

func hasOption(opts []CardOption, v string) bool {
	return slices.ContainsFunc(opts, func(o CardOption) bool { return o.Value == v })
}

func optionValues(opts []CardOption) string {
	vals := make([]string, len(opts))
	for i, o := range opts {
		vals[i] = o.Value
	}
	return strings.Join(vals, ", ")
}

func (f *cardFlow) run() *CardQuestion {
	s := f.s

	// Type.
	var typeOpts []CardOption
	for _, t := range Types() {
		typeOpts = append(typeOpts, CardOption{Value: t.String(), Label: t.String()})
	}
	q := CardQuestion{ID: "type", Text: "Type", Kind: CardChoice, Options: typeOpts}
	v, show := f.ask(&q, nil)
	if show {
		return &q
	}
	typ, _ := ParseType(v)
	it := &f.draft.Item
	it.Type = typ

	// Parent.
	if parents := AllowedParents(typ); len(parents) > 0 {
		var opts []CardOption
		for _, c := range s.Items {
			if slices.Contains(parents, c.Type) {
				opts = append(opts, CardOption{Value: c.ID, Label: c.ID + " " + c.Title})
			}
		}
		optional := RootAllowed(typ)
		switch {
		case len(opts) == 0 && !optional:
			f.err = NewRuleError(fmt.Sprintf("%s needs a parent (%s) and the board has none", WithArticle(typ), joinTypes(parents)))
			return nil
		case len(opts) > 0:
			q := CardQuestion{ID: "parent", Text: "Parent", Kind: CardChoice, Options: opts, Optional: optional}
			v, show := f.ask(&q, func(v string) error {
				if !hasOption(opts, v) {
					return fmt.Errorf("a %s can only sit under %s: use one of %s", typ, joinTypes(parents), optionValues(opts))
				}
				return nil
			})
			if show {
				return &q
			}
			it.Parent = v
		}
	}

	// Title.
	q = CardQuestion{ID: "title", Text: "Title", Kind: CardText}
	if v, show = f.ask(&q, nil); show {
		return &q
	}
	it.Title = v

	// Fields of the format of the type.
	format := s.Formats[typ]
	if format == "" {
		format = FormatFree
	}
	fields, err := CardFields(format, s.Language)
	if err != nil {
		f.err = err
		return nil
	}
	fa := map[string]string{}
	for _, fd := range fields {
		q := fieldQuestion("field."+fd.ID, fd, "")
		if format == FormatFree {
			q.Text = "Description"
		}
		v, show := f.ask(&q, nil)
		if show {
			return &q
		}
		fa[fd.ID] = v
	}
	if it.Description, f.err = ComposeCard(format, s.Language, fa); f.err != nil {
		return nil
	}

	// Criteria for containers, tests for leaves.
	if typ.IsParentType() {
		texts, q := f.entries("criteria", l("Criterio", "Criterion")[s.Language], s.Criteria)
		if q != nil {
			return q
		}
		for _, t := range texts {
			it.Acceptance = append(it.Acceptance, Criterion{Text: t})
		}
	} else {
		texts, q := f.entries("tests", "Test", s.Tests)
		if q != nil {
			return q
		}
		for _, t := range texts {
			it.Tests = append(it.Tests, Test{Name: t})
		}
	}

	// Points.
	if typ == TypeTask || typ == TypeBug {
		var opts []CardOption
		for _, p := range AllowedPoints() {
			opts = append(opts, CardOption{Value: strconv.Itoa(p), Label: strconv.Itoa(p)})
		}
		q := CardQuestion{ID: "points", Text: "Points", Kind: CardChoice, Options: opts, Optional: true}
		v, show := f.ask(&q, nil)
		if show {
			return &q
		}
		it.Points, _ = strconv.Atoi(v)
	}

	// Priority.
	// The initials h, m, l are accepted here, not in ParsePriority.
	q = CardQuestion{ID: "priority", Text: "Priority", Kind: CardChoice, Default: PriorityMedium.String(),
		Options: []CardOption{{"high", "high"}, {"medium", "medium"}, {"low", "low"}}}
	if v, show = f.ask(&q, func(v string) error {
		if _, ok := priorityByInitial(v); !ok {
			return fmt.Errorf("use one of: high, medium, low (or h, m, l)")
		}
		return nil
	}); show {
		return &q
	}
	it.Priority, _ = priorityByInitial(v)

	// Tags.
	var tagOpts []CardOption
	for _, t := range s.Tags {
		tagOpts = append(tagOpts, CardOption{Value: t, Label: t})
	}
	q = CardQuestion{ID: "tags", Text: "Tags (comma separated, existing or new)", Kind: CardMulti, Options: tagOpts, Optional: true}
	if v, show = f.ask(&q, nil); show {
		return &q
	}
	it.Tags = splitList(v)

	// Spec.
	q = CardQuestion{ID: "spec", Text: "Spec reference, e.g. SPEC.md#auth", Kind: CardText, Optional: true}
	if v, show = f.ask(&q, nil); show {
		return &q
	}
	it.Spec = v

	// Blocks.
	var blockOpts []CardOption
	for _, c := range s.Items {
		blockOpts = append(blockOpts, CardOption{Value: c.ID, Label: c.ID + " " + c.Title})
	}
	q = CardQuestion{ID: "blocks", Text: "Blocks (items this one blocks, comma separated)", Kind: CardMulti, Options: blockOpts, Optional: true}
	if v, show = f.ask(&q, func(v string) error {
		for _, r := range splitList(v) {
			if f.resolveItem(r) == "" {
				return fmt.Errorf("no item %q on the board", r)
			}
		}
		return nil
	}); show {
		return &q
	}
	for _, r := range splitList(v) {
		id := f.resolveItem(r)
		if !slices.Contains(f.draft.Blocks, id) {
			f.draft.Blocks = append(f.draft.Blocks, id)
		}
	}
	return nil
}

// resolveItem maps an ID or ref of the board to the ID, or "".
func (f *cardFlow) resolveItem(idOrRef string) string {
	for _, c := range f.s.Items {
		if c.ID == idOrRef {
			return c.ID
		}
	}
	for _, c := range f.s.Items {
		if c.Ref != "" && c.Ref == idOrRef {
			return c.ID
		}
	}
	return ""
}

func joinTypes(ts []Type) string {
	names := make([]string, len(ts))
	for i, t := range ts {
		names[i] = t.String()
	}
	return strings.Join(names, " or ")
}

func splitList(v string) []string {
	var out []string
	for _, p := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == '\n' }) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// fieldQuestion builds the question of a format field: the card's own word
// that precedes it. The prefix names the entry of a list, such as
// "Test 1 \u2014 ".
func fieldQuestion(id string, fd Field, prefix string) CardQuestion {
	q := CardQuestion{ID: id, Text: prefix + fd.Prompt, Kind: CardText, Optional: !fd.Required, Default: fd.Default}
	switch fd.Kind {
	case FieldList:
		q.Kind = CardList
	case FieldChoice:
		q.Kind = CardChoice
		for _, o := range fd.Options {
			q.Options = append(q.Options, CardOption{Value: o, Label: o})
		}
	}
	return q
}

// entries asks the entries of a list of criteria or tests, one at a time and
// by the parts of the format, until the first part of an entry is empty. It
// returns the composed entries, or the question to show.
func (f *cardFlow) entries(prefix, noun, format string) ([]string, *CardQuestion) {
	if format == "" {
		format = FormatFree
	}
	fields, err := CardFields(format, f.s.Language)
	if err != nil {
		f.err = err
		return nil, nil
	}
	var out []string
	for n := 1; ; n++ {
		parts := map[string]string{}
		for i, fd := range fields {
			q := fieldQuestion(fmt.Sprintf("%s.%d.%s", prefix, n, fd.ID), fd, entryPrefix(noun, n, i))
			if format == FormatFree {
				q.Text = fmt.Sprintf("%s %d", noun, n)
			}
			if i == 0 {
				// The first part is the only one that may end the list.
				q.Optional = true
				q.EndsList = true
			}
			v, show := f.ask(&q, nil)
			if show {
				return nil, &q
			}
			if i == 0 && v == "" {
				return out, nil
			}
			parts[fd.ID] = v
		}
		text, err := ComposeCard(format, f.s.Language, parts)
		if err != nil {
			f.err = err
			return nil, nil
		}
		out = append(out, text)
	}
}

// priorityByInitial parses a priority name or its initial, ignoring case.
func priorityByInitial(v string) (Priority, bool) {
	v = strings.ToLower(v)
	for _, name := range []string{"high", "medium", "low"} {
		if v == name || v == name[:1] {
			p, err := ParsePriority(name)
			return p, err == nil
		}
	}
	return 0, false
}

// entryPrefix names an entry of a list in front of its first part only.
func entryPrefix(noun string, n, part int) string {
	if part > 0 {
		return ""
	}
	return fmt.Sprintf("%s %d \u2014 ", noun, n)
}
