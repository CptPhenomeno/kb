package tui

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/CptPhenomeno/kb/internal/core"
)

// formField is one row of the create/edit form: a text input or a choice.
type formField struct {
	label   string
	value   string   // text value, or the current choice
	choices []string // nil for text fields
	locked  bool     // shown but not editable (the type of an existing item)

	// Set on the fields of the card format (the create form only).
	id       string         // stable ID of the answer, e.g. "situation"
	kind     core.FieldKind // how the answer is given
	required bool
}

// formState is the open create or edit form.
type formState struct {
	editID   string // "" for a new item
	version  int
	fields   []formField
	focus    int
	errs     map[int]string // validation errors by field
	general  string         // an error not tied to a field
	info     string         // a confirmation, e.g. after the editor
	saving   bool
	criteria []string // criteria added so far in the create form
	tests    []string // tests added so far in the create form
	tab      formTab  // active tab of the create form
	tags     []string // tags chosen for the card, in the order they were added
	picker   *tagPicker
	newTags  []pendingTag // tags created in the picker, stored when the form is saved

	cards   CardsConfig       // formats by type; zero means free text
	format  string            // format of the chosen type; "" or free means the free description
	answers map[string]string // answers to the format fields by ID, kept across type changes

	// parts are the fields of an entry of the Criteria tab ([0]) and of the
	// Tests tab ([1]), when that tab asks its entries by parts.
	parts    [2][]formField
	part     int // focused part of the active guided tab, or -1 for focus
	partErrs [2]map[int]string
}

// partCount is the number of parts of a gherkin entry.
const partCount = 5

// current is the field the keys type into: the focused part on a guided
// tab, else the focused field.
func (f *formState) current() *formField {
	if f.part >= 0 && f.guidedTab(f.tab) {
		return &f.parts[listOfTab(f.tab)][f.part]
	}
	return &f.fields[f.focus]
}

// inParts reports whether the focus is on a part of the active guided tab.
func (f *formState) inParts() bool { return f.part >= 0 && f.guidedTab(f.tab) }

// listOfTab is 0 for the Criteria tab and 1 for the Tests tab.
func listOfTab(t formTab) int { return int(t - formCriteria) }

// guidedTab reports whether the tab asks its entries by parts.
func (f *formState) guidedTab(t formTab) bool {
	return (t == formCriteria || t == formTests) && f.parts[listOfTab(t)] != nil
}

// syncEntries builds the parts of the tabs whose format is gherkin.
func (f *formState) syncEntries() {
	f.parts, f.part = [2][]formField{}, -1
	if f.editID != "" {
		return
	}
	for n, format := range []string{f.cards.Criteria, f.cards.Tests} {
		if format != core.FormatGherkin {
			continue
		}
		fields, err := core.CardFields(format, f.cardLanguage())
		if err != nil {
			continue
		}
		for _, fd := range fields {
			f.parts[n] = append(f.parts[n], formField{label: fd.Prompt, id: fd.ID, kind: fd.Kind, required: fd.Required})
		}
	}
}

// partAnswers are the answers typed in the parts of the tab.
func (f *formState) partAnswers(t formTab) map[string]string {
	a := map[string]string{}
	for _, p := range f.parts[listOfTab(t)] {
		a[p.id] = strings.TrimSpace(p.value)
	}
	return a
}

// partsBlank reports whether no part of the tab has text.
func (f *formState) partsBlank(t formTab) bool {
	for _, v := range f.partAnswers(t) {
		if v != "" {
			return false
		}
	}
	return true
}

// partsPreview is the line the parts compose, with … for the required parts
// not given yet.
func (f *formState) partsPreview(t formTab) string {
	a := f.partAnswers(t)
	for _, p := range f.parts[listOfTab(t)] {
		if p.required && a[p.id] == "" {
			a[p.id] = "…"
		}
	}
	text, _ := core.ComposeCard(core.FormatGherkin, f.cardLanguage(), a)
	return text
}

// addPart composes the entry typed in the parts of the tab and adds it to
// the list. A blank entry is ignored; missing required parts are marked and
// the focus goes to the first of them. It reports whether the entry is fine.
func (f *formState) addPart(t formTab) bool {
	if f.partsBlank(t) {
		return true
	}
	n := listOfTab(t)
	errs := map[int]string{}
	for i, p := range f.parts[n] {
		if p.required && strings.TrimSpace(p.value) == "" {
			errs[i] = "required"
		}
	}
	if len(errs) > 0 {
		f.showPartErrs(t, errs)
		return false
	}
	text, err := core.ComposeCard(core.FormatGherkin, f.cardLanguage(), f.partAnswers(t))
	if err != nil {
		f.showPartErrs(t, map[int]string{0: err.Error()})
		return false
	}
	list := f.listOf(t.fields()[0])
	*list = append(*list, text)
	for i := range f.parts[n] {
		f.parts[n][i].value = ""
	}
	f.partErrs[n], f.part = nil, 0
	return true
}

// showPartErrs marks the parts in error on the tab and focuses the first.
func (f *formState) showPartErrs(t formTab, errs map[int]string) {
	f.partErrs[listOfTab(t)] = errs
	if t != f.tab {
		f.show(t)
	}
	f.part = slices.Min(slices.Collect(maps.Keys(errs)))
}

// formTab is a tab of the create form; the edit form has no tabs.
type formTab int

const (
	formDetails formTab = iota
	formCriteria
	formTests
)

var formTabLabels = []string{"Details", "Criteria", "Tests"}

// fTests is the tests input of the create form.
const fTests = fAcceptance + 1

// tabFields lists the field indexes the tab moves among.
func (t formTab) fields() []int {
	switch t {
	case formCriteria:
		return []int{fAcceptance}
	case formTests:
		return []int{fTests}
	}
	return []int{fTitle, fType, fParent, fPriority, fPoints, fTags, fSpec, fDescription}
}

// fCardBase is the index of the first field of the card format; the fields
// of the format follow it, replacing the free description on the Details tab.
const fCardBase = fTests + 1

// cardMode reports whether the Details tab asks the format fields.
func (f *formState) cardMode() bool { return f.format != "" && f.format != core.FormatFree }

// cardLanguage is the language of the format fields.
func (f *formState) cardLanguage() string {
	if f.cards.Language == "" {
		return core.LangIT
	}
	return f.cards.Language
}

// cardIndex is the field index of the format field with that ID, or -1.
func (f *formState) cardIndex(id string) int {
	for i := fCardBase; i < len(f.fields); i++ {
		if f.fields[i].id == id {
			return i
		}
	}
	return -1
}

// syncCard builds the format fields for the chosen type. Answers are kept by
// field ID, so a field shared by two formats (such as the notes) keeps its
// text when the type changes, and returning to a format finds its answers.
func (f *formState) syncCard() {
	for i := fCardBase; i < len(f.fields); i++ {
		f.answers[f.fields[i].id] = f.fields[i].value
		delete(f.errs, i)
	}
	if len(f.fields) > fCardBase {
		f.fields = f.fields[:fCardBase]
	}
	f.format = core.FormatFree
	if f.editID != "" {
		return
	}
	typ, err := core.ParseType(f.fields[fType].value)
	if err != nil || f.cards.Formats[typ] == "" {
		return
	}
	fields, err := core.CardFields(f.cards.Formats[typ], f.cardLanguage())
	if err != nil {
		return
	}
	f.format = f.cards.Formats[typ]
	for _, fd := range fields {
		ff := formField{label: fd.Prompt, id: fd.ID, kind: fd.Kind, required: fd.Required, value: f.answers[fd.ID]}
		if fd.Kind == core.FieldChoice {
			ff.choices = fd.Options
			if !slices.Contains(fd.Options, ff.value) {
				ff.value = fd.Default
			}
		}
		f.fields = append(f.fields, ff)
	}
	if f.focus >= len(f.fields) {
		f.focus = fType
	}
}

// answersByID is the current answer of every format field.
func (f *formState) answersByID() map[string]string {
	a := map[string]string{}
	for i := fCardBase; i < len(f.fields); i++ {
		a[f.fields[i].id] = f.fields[i].value
	}
	return a
}

// preview is the text the format fields compose, with … in place of the
// required answers not given yet.
func (f *formState) preview() string {
	a := f.answersByID()
	for i := fCardBase; i < len(f.fields); i++ {
		if fld := f.fields[i]; fld.required && strings.TrimSpace(fld.value) == "" {
			a[fld.id] = "…"
		}
	}
	text, err := core.ComposeCard(f.format, f.cardLanguage(), a)
	if err != nil {
		return ""
	}
	return text
}

// tabFields lists the field indexes the tab moves among: on Details, the
// format fields stand in for the free description.
func (f *formState) tabFields(t formTab) []int {
	fs := t.fields()
	if t != formDetails || !f.cardMode() {
		return fs
	}
	out := slices.Clone(fs[:len(fs)-1])
	for i := fCardBase; i < len(f.fields); i++ {
		out = append(out, i)
	}
	return out
}

// show makes tab t active and focuses its first field.
func (f *formState) show(t formTab) {
	f.tab = t
	f.focus = f.tabFields(t)[0]
	f.part = -1
	if f.guidedTab(t) {
		f.part = 0
	}
}

// tabOf is the tab a field lives on.
func tabOf(field int) formTab {
	switch {
	case field == fAcceptance:
		return formCriteria
	case field == fTests:
		return formTests
	}
	return formDetails
}

// step moves the focus by delta among the fields of the active tab.
func (f *formState) step(delta int) {
	if f.inParts() {
		n := len(f.parts[listOfTab(f.tab)])
		f.part = (f.part + delta + n) % n
		return
	}
	fs := f.tabFields(f.tab)
	i := slices.Index(fs, f.focus)
	f.focus = fs[(i+delta+len(fs))%len(fs)]
}

// Field indexes.
const (
	fTitle = iota
	fType
	fParent
	fPriority
	fPoints
	fTags
	fSpec
	fDescription
	fAcceptance // create form only
)

var (
	formTypes      = []string{"task", "bug", "story", "epic", "subtask"}
	formPriorities = []string{"low", "medium", "high"}
	formPoints     = []string{"-", "1", "2", "3", "5", "8", "13"}
)

// syncPointsLock locks the points field to "-" for the types that carry no
// own points (everything but task and bug) and unlocks it for the others.
func (f *formState) syncPointsLock() {
	pts := &f.fields[fPoints]
	typ, err := core.ParseType(f.fields[fType].value)
	pts.locked = err == nil && typ != core.TypeTask && typ != core.TypeBug
	if pts.locked {
		pts.value = "-"
	}
}

// newForm opens the create form (it is nil) with the formats configured for
// the cards, or the edit form of it.
func (m *Model) newForm(it *core.Item) *formState {
	f := newForm(it)
	if it == nil && m.opts.Cards != nil {
		f.cards = m.opts.Cards()
	}
	f.syncCard()
	f.syncEntries()
	return f
}

func newForm(it *core.Item) *formState {
	f := &formState{errs: map[int]string{}, answers: map[string]string{}, fields: []formField{
		{label: "title"},
		{label: "type", value: "task", choices: formTypes},
		{label: "parent"},
		{label: "priority", value: "medium", choices: formPriorities},
		{label: "points", value: "-", choices: formPoints},
		{label: "tags"},
		{label: "spec"},
		{label: "description"},
	}}
	if it == nil {
		f.fields = append(f.fields, formField{label: "acceptance"}, formField{label: "tests"})
	} else {
		f.editID, f.version = it.ID, it.Version
		f.fields[fTitle].value = it.Title
		f.fields[fType].value, f.fields[fType].locked = it.Type.String(), true
		f.fields[fParent].value = it.Parent
		f.fields[fPriority].value = it.Priority.String()
		if it.Points != 0 {
			f.fields[fPoints].value = strconv.Itoa(it.Points)
		}
		f.syncPointsLock()
		f.tags = slices.Clone(it.Tags)
		f.fields[fTags].value = strings.Join(f.tags, ", ")
		f.fields[fSpec].value = it.Spec
		f.fields[fDescription].value = it.Description
	}
	return f
}

// formDoneMsg reports the outcome of a form submission.
type formDoneMsg struct {
	id      string
	errs    map[int]string
	general string
}

// editorDoneMsg returns the description edited in $EDITOR. target is the
// item edited from the board, or "" for the open form.
type editorDoneMsg struct {
	target  string
	version int
	text    string
	err     error
}

func (m *Model) formKey(key, text string) tea.Cmd {
	f := m.form
	if f.saving {
		return nil
	}
	if f.picker != nil {
		m.tagPickerKey(key, text)
		return nil
	}
	switch key {
	case "esc":
		m.form = nil
		return nil
	case "ctrl+s":
		f.saving = true
		return m.submitForm()
	case "ctrl+right", "ctrl+left":
		if f.editID == "" {
			d := 1
			if key == "ctrl+left" {
				d = len(formTabLabels) - 1
			}
			f.show((f.tab + formTab(d)) % formTab(len(formTabLabels)))
		}
		return nil
	case "tab", "down":
		f.step(1)
		return nil
	case "shift+tab", "up":
		f.step(-1)
		return nil
	}
	fld := f.current()
	switch key {
	case "left", "right":
		if fld.choices != nil && !fld.locked {
			i := slices.Index(fld.choices, fld.value)
			if key == "right" {
				i = (i + 1) % len(fld.choices)
			} else {
				i = (i + len(fld.choices) - 1) % len(fld.choices)
			}
			fld.value = fld.choices[i]
			if f.focus == fType {
				f.syncPointsLock()
				f.syncCard()
			}
		}
	case "backspace":
		if f.inParts() {
			t := f.tab
			if list := f.listOf(t.fields()[0]); fld.value == "" && f.partsBlank(t) && len(*list) > 0 {
				*list = (*list)[:len(*list)-1]
			} else if r := []rune(fld.value); len(r) > 0 {
				fld.value = string(r[:len(r)-1])
			}
		} else if list := f.listOf(f.focus); list != nil && fld.value == "" {
			if n := len(*list); n > 0 {
				*list = (*list)[:n-1]
			}
		} else if fld.choices == nil && f.focus != fTags {
			if r := []rune(fld.value); len(r) > 0 {
				fld.value = string(r[:len(r)-1])
			}
		}
	case "ctrl+e":
		if f.cardMode() {
			return nil
		}
		return m.editDescription(f.fields[fDescription].value, "", 0)
	case "enter":
		if f.inParts() {
			f.addPart(f.tab)
			return nil
		}
		if f.focus >= fCardBase && fld.kind == core.FieldList {
			if fld.value != "" && !strings.HasSuffix(fld.value, "\n") {
				fld.value += "\n"
			}
			return nil
		}
		switch f.focus {
		case fDescription:
			return m.editDescription(fld.value, "", 0)
		case fAcceptance, fTests:
			f.addPending(f.focus)
			return nil
		case fTags:
			f.picker = &tagPicker{}
			f.picker.last, _ = m.be.LastTagColor(m.ctx)
			return nil
		}
		f.saving = true
		return m.submitForm()
	default:
		if fld.choices == nil && text != "" && f.focus != fTags {
			fld.value += text
		}
	}
	return nil
}

// listOf is the list an input of the create form adds to, or nil for the
// other fields.
func (f *formState) listOf(field int) *[]string {
	switch field {
	case fAcceptance:
		return &f.criteria
	case fTests:
		return &f.tests
	}
	return nil
}

// addPending moves the text typed in a list input, if not blank, to its list.
func (f *formState) addPending(field int) {
	list := f.listOf(field)
	if list == nil || len(f.fields) <= field {
		return
	}
	in := &f.fields[field]
	if text := strings.TrimSpace(in.value); text != "" {
		*list = append(*list, text)
		in.value = ""
	}
}

// editDescription opens a description in $VISUAL or $EDITOR; target and
// version identify the item when editing from the board.
func (m *Model) editDescription(initial, target string, version int) tea.Cmd {
	tmp, err := os.CreateTemp("", "kb-description-*.md")
	if err != nil {
		return nil
	}
	_, _ = tmp.WriteString(initial)
	tmp.Close()
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		editor = "vi"
	}
	cmd := exec.Command("sh", "-c", editor+` "$1"`, "kb-edit", tmp.Name())
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		defer os.Remove(tmp.Name())
		b, rerr := os.ReadFile(tmp.Name())
		if err == nil {
			err = rerr
		}
		return editorDoneMsg{target: target, version: version, text: strings.TrimRight(string(b), "\n"), err: err}
	})
}

// submitForm creates or edits the item through the core; rule errors come
// back next to the field they concern.
func (m *Model) submitForm() tea.Cmd {
	f := m.form
	f.addPending(fAcceptance)
	f.addPending(fTests)
	for _, t := range []formTab{formCriteria, formTests} {
		if f.guidedTab(t) {
			if !f.addPart(t) {
				return func() tea.Msg { return formDoneMsg{} }
			}
		}
	}
	val := func(i int) string { return strings.TrimSpace(f.fields[i].value) }
	prio, _ := core.ParsePriority(val(fPriority))
	points, _ := strconv.Atoi(val(fPoints))
	labels := slices.Clone(f.tags)
	actor, editID, version := m.opts.Actor, f.editID, f.version
	desc := f.fields[fDescription].value
	if editID == "" && f.cardMode() {
		errs := map[int]string{}
		for i := fCardBase; i < len(f.fields); i++ {
			if fld := f.fields[i]; fld.required && strings.TrimSpace(fld.value) == "" {
				errs[i] = "required"
			}
		}
		if len(errs) > 0 {
			return func() tea.Msg { return formDoneMsg{errs: errs} }
		}
		text, err := core.ComposeCard(f.format, f.cardLanguage(), f.answersByID())
		if err != nil {
			return func() tea.Msg { return formDoneMsg{general: err.Error()} }
		}
		desc = text
	}
	var pending []pendingTag
	for _, t := range f.newTags {
		if f.chosenIndex(t.name) >= 0 {
			pending = append(pending, t)
		}
	}
	if editID == "" {
		typ, _ := core.ParseType(val(fType))
		it := core.Item{Type: typ, Title: val(fTitle), Parent: val(fParent), Priority: prio, Points: points,
			Tags: labels, Spec: val(fSpec), Description: desc}
		for _, text := range f.criteria {
			it.Acceptance = append(it.Acceptance, core.Criterion{Text: text})
		}
		for _, name := range f.tests {
			it.Tests = append(it.Tests, core.Test{Name: name})
		}
		return func() tea.Msg {
			made, err := m.createPendingTags(actor, pending)
			if err != nil {
				return formError(err)
			}
			created, err := m.be.Create(m.ctx, actor, it)
			if err != nil {
				m.dropPendingTags(actor, made)
				return formError(err)
			}
			return formDoneMsg{id: created.ID}
		}
	}
	title, parent, spec := val(fTitle), val(fParent), val(fSpec)
	p := core.Patch{Title: &title, Description: &desc, Parent: &parent, Priority: &prio, Points: &points,
		Spec: &spec, Tags: &labels}
	return func() tea.Msg {
		made, err := m.createPendingTags(actor, pending)
		if err != nil {
			return formError(err)
		}
		if _, err := m.be.Edit(m.ctx, actor, editID, p, version); err != nil {
			m.dropPendingTags(actor, made)
			if errors.Is(err, core.ErrConflict) {
				return formDoneMsg{general: "the item changed meanwhile: close the form (esc) and edit it again"}
			}
			return formError(err)
		}
		return formDoneMsg{id: editID}
	}
}

// createPendingTags writes the tags created in the form's selector, each with
// its chosen color, just before the card is saved so that the card finds them
// and does not create them with a rotation color. It returns the names it
// created; a tag that exists meanwhile is left as it is. On an error the
// tags created so far are dropped again.
func (m *Model) createPendingTags(actor string, pending []pendingTag) ([]string, error) {
	var made []string
	for _, t := range pending {
		if _, err := m.be.AddTag(m.ctx, actor, t.name, string(t.color)); err != nil {
			if errors.Is(err, core.ErrConflict) {
				continue
			}
			m.dropPendingTags(actor, made)
			return nil, err
		}
		made = append(made, t.name)
	}
	return made, nil
}

// dropPendingTags removes tags written by createPendingTags when the card
// could not be saved, so a failed save leaves no stray tag. They are not on
// any card yet, so nothing else changes.
func (m *Model) dropPendingTags(actor string, names []string) {
	for _, n := range names {
		_, _ = m.be.DeleteTag(m.ctx, actor, n)
	}
}

// formError places an error next to the field it is about.
func formError(err error) formDoneMsg {
	msg := err.Error()
	var re *core.RuleError
	if errors.As(err, &re) {
		msg = re.Error()
	}
	lower := strings.ToLower(msg)
	field := -1
	switch {
	case strings.Contains(lower, "title"):
		field = fTitle
	case strings.Contains(lower, "parent"), strings.Contains(lower, "placed under"):
		field = fParent
	case strings.Contains(lower, "points"):
		field = fPoints
	case strings.Contains(lower, "acceptance criterion"):
		field = fAcceptance
	case strings.HasPrefix(lower, "test "):
		field = fTests
	case strings.Contains(lower, "tdd phase"), strings.Contains(lower, "tests are not allowed"):
		field = fType
	}
	if field < 0 {
		return formDoneMsg{general: msg}
	}
	return formDoneMsg{errs: map[int]string{field: msg}}
}

func (m *Model) renderForm() string {
	f := m.form
	width := min(76, m.width-4)
	iw := width - 6
	title := "New item"
	if f.editID != "" {
		title = "Edit " + f.editID
	}
	head := []string{spread(m.th.bright.Render(title), m.th.muted.Render("esc cancel"), iw)}
	if f.editID == "" {
		head = append(head, spread(m.renderFormTabs(), m.th.muted.Render("ctrl+← → switch tab"), iw))
	}
	head = append(head, "")
	var foot []string
	if f.general != "" {
		foot = append(foot, "", m.th.warn.Render("✗ ")+m.th.warn.Render(f.general))
	}
	if f.info != "" {
		foot = append(foot, "", m.th.fg(m.th.p.Green).Render("✓ "+f.info))
	}
	if f.picker != nil {
		return m.renderTagPicker(head, foot, width, iw)
	}
	status := "enter or ctrl+s saves · tab or ↑ ↓ move · ← → change a choice"
	switch {
	case f.saving:
		status = "saving… · tab or ↑ ↓ move · ← → change a choice"
	case f.focus == fDescription:
		status = "enter $EDITOR · ctrl+s saves · tab or ↑ ↓ move"
	case f.inParts():
		status = "enter adds · ctrl+s saves · backspace removes last · tab moves"
	case f.focus >= fCardBase && f.fields[f.focus].kind == core.FieldList:
		status = "enter adds an entry · ctrl+s saves · tab or ↑ ↓ move"
	case f.focus >= fCardBase && f.fields[f.focus].choices != nil:
		status = "enter or ctrl+s saves · tab or ↑ ↓ move · ← → change the choice"
	case f.focus >= fCardBase:
		status = "enter or ctrl+s saves · tab or ↑ ↓ move"
	case f.focus == fTags:
		status = "enter picks tags · ctrl+s saves · tab or ↑ ↓ move"
	case f.focus == fAcceptance || f.focus == fTests:
		status = "enter adds · ctrl+s saves · backspace removes last · tab moves"
	}
	foot = append(foot, "", m.th.muted.Render(status))
	// The popup never grows past the screen: the box takes four rows and the
	// body scrolls in what the header and the bottom bar leave.
	avail := max(3, m.bodyHeight()-4-len(head)-len(foot))
	body := m.formBody(iw, avail)
	lines := append(append(head, body...), foot...)
	return m.popupBox(lines, width, m.th.fg(m.th.p.Accent))
}

// formBody renders the fields of the active tab in at most avail lines. A
// list tab keeps its input at the top and shows the end of the list; the
// Details tab scrolls to keep the focused field visible.
func (m *Model) formBody(iw, avail int) []string {
	f := m.form
	if f.guidedTab(f.tab) {
		return m.partsBody(iw, avail)
	}
	var lines, items []string
	lo, hi := 0, 0
	previewDone := !f.cardMode()
	cardStart := -1 // first line of the format fields
	for i, fld := range f.fields {
		if f.editID == "" && tabOf(i) != f.tab {
			continue
		}
		if i == fDescription && f.cardMode() {
			continue
		}
		if !previewDone && fld.id == "notes" {
			lines = append(lines, m.renderPreview(iw)...)
			previewDone = true
		}
		if i >= fCardBase {
			start := len(lines)
			if cardStart < 0 {
				cardStart = start
			}
			lines = append(lines, m.renderCardField(i, iw)...)
			if i == f.focus {
				lo, hi = start, len(lines)-1
			}
			if e, ok := f.errs[i]; ok {
				lines = append(lines, hang(strings.Repeat(" ", 4)+m.th.warn.Render("✗ "), 6, e, m.th.warn, iw, 6)...)
			}
			continue
		}
		label := m.th.muted.Render(fmt.Sprintf("%-12s", fld.label))
		value := fld.value
		focused := i == f.focus
		typeStyle := m.th.text
		if i == fType {
			if typ, err := core.ParseType(fld.value); err == nil {
				typeStyle = m.th.fg(m.th.typeColor[typ])
			}
		}
		switch {
		case i == fType && fld.locked:
			value = typeStyle.Render(value) + m.th.muted.Render(" (fixed)")
		case i == fType && focused:
			value = m.th.fg(m.th.p.Accent).Render("‹ ") + typeStyle.Bold(true).Render(value) + m.th.fg(m.th.p.Accent).Render(" ›")
		case i == fType:
			value = typeStyle.Render(value)
		case fld.choices != nil && fld.locked:
			value = m.th.muted.Render(value + " (fixed)")
		case fld.choices != nil && focused:
			value = m.th.fg(m.th.p.Accent).Render("‹ ") + m.th.bright.Render(value) + m.th.fg(m.th.p.Accent).Render(" ›")
		case fld.choices != nil:
			value = m.th.text.Render(value)
		case i == fTags && len(f.tags) > 0:
			value = m.tagsValue(f.tags)
			if focused {
				value += m.th.fg(m.th.p.Accent).Render("▌")
			}
		case focused:
			value = m.th.bright.Render(value) + m.th.fg(m.th.p.Accent).Render("▌")
		default:
			value = m.th.text.Render(value)
		}
		marker := "  "
		if focused {
			marker = m.th.fg(m.th.p.Accent).Render("› ")
		}
		start := len(lines)
		if i == fTitle || i == fDescription || i == fAcceptance || i == fTests {
			lines = append(lines, m.renderWrappedField(marker+label, fld.value, i == fDescription, focused, iw)...)
		} else {
			lines = append(lines, truncate(marker+label+value, iw))
		}
		if focused {
			lo, hi = start, len(lines)-1
		}
		if e, ok := f.errs[i]; ok {
			lines = append(lines, hang(strings.Repeat(" ", 14)+m.th.warn.Render("✗ "), 16, e, m.th.warn, iw, 16)...)
		}
		if list := f.listOf(i); list != nil {
			for _, c := range *list {
				items = append(items, hang(strings.Repeat(" ", 14)+m.th.muted.Render("• "), 16, c, m.th.text, iw, 16)...)
			}
		}
	}
	if !previewDone {
		lines = append(lines, m.renderPreview(iw)...)
	}
	// On a format field the window shows the fields and the preview together
	// when they fit, so the composed text is in view while typing.
	if cardStart >= 0 && f.focus >= fCardBase && len(lines)-cardStart <= max(1, avail-2) {
		lo, hi = cardStart, len(lines)-1
	}
	if f.editID == "" && f.tab != formDetails {
		return tailWindow(lines, items, avail, m.th.muted)
	}
	return scrollWindow(lines, lo, hi, avail, m.th.muted)
}

// partsBody renders a tab that asks its entries by parts: the parts and the
// line they compose, then the entries added so far, the last ones in view.
func (m *Model) partsBody(iw, avail int) []string {
	f := m.form
	n := listOfTab(f.tab)
	var fixed, items []string
	for i := range f.parts[n] {
		fixed = append(fixed, m.renderPart(i, iw)...)
		if e, ok := f.partErrs[n][i]; ok {
			fixed = append(fixed, hang(strings.Repeat(" ", 4)+m.th.warn.Render("✗ "), 6, e, m.th.warn, iw, 6)...)
		}
	}
	fixed = append(fixed, "  "+m.th.muted.Render("preview"))
	for _, w := range wrapParagraph(f.partsPreview(f.tab), iw-4) {
		fixed = append(fixed, "    "+m.th.fg(m.th.p.Green).Render(w))
	}
	for _, c := range *f.listOf(f.tab.fields()[0]) {
		items = append(items, hang("  "+m.th.muted.Render("• "), 4, c, m.th.text, iw, 4)...)
	}
	// The entries come first; when they do not fit the last ones show.
	room := avail - len(fixed)
	if room < 1 {
		return fixed
	}
	if len(items) > room {
		hidden := len(items) - (room - 1)
		items = append([]string{m.th.muted.Render(fmt.Sprintf("  ↑ %d earlier", hidden))}, items[hidden:]...)
	}
	return append(items, fixed...)
}

// renderPart shows part i of the active guided tab.
func (m *Model) renderPart(i, iw int) []string {
	f := m.form
	return m.renderCardLine(&f.parts[listOfTab(f.tab)][i], f.part == i, iw)
}

// renderCardField shows a format field: its prompt, the card's own word or
// question, followed by the answer.
func (m *Model) renderCardField(i, iw int) []string {
	f := m.form
	return m.renderCardLine(&f.fields[i], i == f.focus && !f.inParts(), iw)
}

// renderCardLine shows a field of the card format or of an entry by parts.
func (m *Model) renderCardLine(fld *formField, focused bool, iw int) []string {
	marker := "  "
	if focused {
		marker = m.th.fg(m.th.p.Accent).Render("› ")
	}
	head := marker + m.th.muted.Render(fld.label) + " "
	if fld.choices != nil {
		v := m.th.text.Render(fld.value)
		if focused {
			v = m.th.fg(m.th.p.Accent).Render("‹ ") + m.th.bright.Render(fld.value) + m.th.fg(m.th.p.Accent).Render(" ›")
		}
		return []string{truncate(head+v, iw)}
	}
	// The answer follows the prompt on its line and wraps under itself.
	indent := displayWidth(head)
	lines := m.wrapIndented(fld.value, indent, true, focused, iw)
	lines[0] = head + strings.TrimPrefix(lines[0], strings.Repeat(" ", indent))
	return lines
}

// renderPreview shows the text the format fields compose.
func (m *Model) renderPreview(iw int) []string {
	text := m.form.preview()
	if text == "" {
		return nil
	}
	lines := []string{"  " + m.th.muted.Render("preview")}
	for _, ln := range strings.Split(text, "\n") {
		for _, w := range wrapParagraph(ln, iw-4) {
			lines = append(lines, "    "+m.th.fg(m.th.p.Green).Render(w))
		}
	}
	return lines
}

// tailWindow shows head then the last of items, in at most avail lines; a
// first line says how many item lines are hidden above.
func tailWindow(head, items []string, avail int, style lipgloss.Style) []string {
	room := avail - len(head)
	if len(items) <= room {
		return append(head, items...)
	}
	room = max(room, 1)
	hidden := len(items) - (room - 1)
	out := append(head, style.Render(strings.Repeat(" ", 14)+fmt.Sprintf("↑ %d earlier", hidden)))
	return append(out, items[hidden:]...)
}

// scrollWindow cuts lines to avail, keeping lines lo..hi visible, with "more"
// markers where lines are hidden.
func scrollWindow(lines []string, lo, hi, avail int, style lipgloss.Style) []string {
	if len(lines) <= avail {
		return lines
	}
	inner := max(1, avail-2)
	start := max(0, min(hi+1-inner, len(lines)-inner))
	start = min(start, lo)
	end := min(len(lines), start+inner)
	if start == 0 {
		end = min(len(lines), end+1)
	}
	if end == len(lines) && start > 0 {
		start--
	}
	var out []string
	if start > 0 {
		out = append(out, style.Render(strings.Repeat(" ", 14)+fmt.Sprintf("↑ %d more", start)))
	}
	out = append(out, lines[start:end]...)
	if end < len(lines) {
		out = append(out, style.Render(strings.Repeat(" ", 14)+fmt.Sprintf("↓ %d more", len(lines)-end)))
	}
	return out
}

// renderFormTabs shows the tab labels, the active one highlighted.
func (m *Model) renderFormTabs() string {
	out := make([]string, len(formTabLabels))
	for i, l := range formTabLabels {
		if formTab(i) == m.form.tab {
			out[i] = m.th.fg(m.th.p.Accent).Bold(true).Render("[" + l + "]")
		} else {
			out[i] = m.th.muted.Render(" " + l + " ")
		}
	}
	return strings.Join(out, " ")
}

// descriptionLines is the most lines of the description the form shows.
const descriptionLines = 6

// renderWrappedField shows a long text field (title or description) wrapped
// in the value column, which starts after head. The description is capped at
// descriptionLines: when longer, the last lines show, led by "…". The cursor
// follows the last line when the field has the focus.
func (m *Model) renderWrappedField(head, value string, capped, focused bool, iw int) []string {
	lines := m.wrapIndented(value, 14, capped, focused, iw)
	lines[0] = head + strings.TrimPrefix(lines[0], strings.Repeat(" ", 14))
	return lines
}

// wrapIndented shows a text answer wrapped in the columns after indent.
func (m *Model) wrapIndented(value string, indent int, capped, focused bool, iw int) []string {
	limit := 0
	if capped {
		limit = descriptionLines
	}
	in := wrapInput(value, iw-indent, limit)
	if !focused && len(in) > 1 && in[len(in)-1] == "" {
		in = in[:len(in)-1]
	}
	style := m.th.text
	if focused {
		style = m.th.bright
	}
	lines := make([]string, len(in))
	for i, l := range in {
		lines[i] = strings.Repeat(" ", indent) + style.Render(l)
	}
	if focused {
		lines[len(lines)-1] += m.th.fg(m.th.p.Accent).Render("▌")
	}
	return lines
}

// tagSelectorKeys are the keys of the tag selector the tags field opens.
var tagSelectorKeys = []keyHint{
	{"type", "filter", "filter the tags by name; a new name offers to create it", false},
	{"↑ ↓", "move", "choose a tag or the row that creates the typed name", false},
	{"space", "toggle · create", "add or remove the tag on the item, or create the typed tag", false},
	{"← →", "color", "on the create row, choose the color of the new tag", false},
	{"esc", "back", "return to the form (the tags stay chosen)", false},
}

var formKeys = []keyHint{
	{"↑ ↓", "field", "move between fields (also tab)", false},
	{"← →", "choice", "change a choice field", false},
	{"ctrl+e", "editor", "edit the free description in $EDITOR (a card format asks its fields instead)", false},
	{"ctrl+← ctrl+→", "tab", "switch between the Details, Criteria and Tests tabs (create form)", false},
	{"ctrl+s", "save", "create or save the item from any field", false},
	{"enter", "save · $EDITOR · add", "save the item, or open $EDITOR on the description, add a line on a list answer, add a criterion on acceptance, or open the tag selector on tags", false},
	{"esc", "cancel", "close without saving", false},
}

// editorDone takes back a description from the editor: into the form, or
// saved at once for an item edited from the board.
func (m *Model) editorDone(msg editorDoneMsg) tea.Cmd {
	if msg.target == "" {
		if m.form == nil {
			return nil
		}
		if msg.err != nil {
			m.form.general = "editor failed: " + msg.err.Error()
			return nil
		}
		m.form.fields[fDescription].value = msg.text
		m.form.info = fmt.Sprintf("description updated (%s) · ctrl+s saves", plural(len(strings.Split(msg.text, "\n")), "line", "lines"))
		return nil
	}
	m.editing = ""
	it := m.snap.Get(msg.target)
	switch {
	case it == nil:
		return nil
	case msg.err != nil:
		m.alert = &alertState{title: "EDITOR FAILED", headline: it.ID + " " + it.Title, detail: msg.err.Error(),
			footer: "The description was not changed."}
		return nil
	case msg.text == it.Description:
		m.notice = it.ID + " description unchanged"
		return nil
	}
	item, text, actor := *it, msg.text, m.opts.Actor
	item.Version = msg.version
	return func() tea.Msg {
		if _, err := m.be.Edit(m.ctx, actor, item.ID, core.Patch{Description: &text}, item.Version); err != nil {
			return writeMsg{alert: m.failure(item, "SAVE FAILED", err)}
		}
		return writeMsg{notice: item.ID + " description saved"}
	}
}

// tagsValue is the comma list of the tags field with each name in its tag
// color, a pending tag in the color chosen in the selector.
func (m *Model) tagsValue(tags []string) string {
	parts := make([]string, len(tags))
	for i, n := range tags {
		parts[i] = m.th.fg(m.tagColor(n)).Render(n)
	}
	return strings.Join(parts, m.th.muted.Render(", "))
}
