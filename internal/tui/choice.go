package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// choiceValue is one value of a choice popup: what is saved and what is shown.
type choiceValue struct {
	value string
	label string
	desc  string
}

// choiceState is an open "choose one of N values" popup: a title, the
// values, the effective one marked, and what to do with the pick.
type choiceState struct {
	title     string
	values    []choiceValue
	effective string
	cursor    int
	hint      string // optional muted paragraph under the values
	pick      func(value string)
}

// openChoice opens a choice popup with the cursor on the effective value.
func (m *Model) openChoice(c *choiceState) {
	c.cursor = max(0, slices.IndexFunc(c.values, func(v choiceValue) bool { return v.value == c.effective }))
	m.choice = c
}

func (m *Model) choiceKey(key string) tea.Cmd {
	c := m.choice
	switch key {
	case "up":
		c.cursor = (c.cursor + len(c.values) - 1) % len(c.values)
	case "down":
		c.cursor = (c.cursor + 1) % len(c.values)
	case "enter":
		m.choice = nil
		c.pick(c.values[c.cursor].value)
	case "esc":
		m.choice = nil
	}
	return nil
}

func (m *Model) renderChoice() string {
	c := m.choice
	width := min(58, m.width-4)
	iw := width - 6
	lines := []string{spread(m.th.bright.Render(c.title), m.th.muted.Render("esc close"), iw), ""}
	for i, v := range c.values {
		cursor, style := "  ", m.th.text
		if i == c.cursor {
			cursor, style = m.th.fg(m.th.p.Accent).Render("▸ "), m.th.bright
		}
		radio := m.th.muted.Render("○ ")
		if v.value == c.effective {
			radio = m.th.fg(m.th.p.Green).Render("● ")
		}
		line := cursor + radio + style.Render(v.label)
		if v.desc != "" {
			line += m.th.muted.Render("  " + v.desc)
		}
		lines = append(lines, line)
	}
	if c.hint != "" {
		lines = append(lines, "")
		lines = append(lines, hang("", 0, c.hint, m.th.muted, iw, 0)...)
	}
	return m.popupBox(lines, width, m.th.fg(m.th.p.Accent))
}

var choiceKeys = []keyHint{
	{"↑ ↓", "choose", "choose a value", false},
	{"enter", "save", "save the chosen value", false},
	{"esc", "cancel", "close without saving", false},
}

// ---- Start view… ----

// actionStartView is the palette entry that opens the start view popup.
const actionStartView = "Start view…"

// startViewValues are the views tui.start_view can name.
var startViewValues = []choiceValue{
	{"board", "Board", ""},
	{"tree", "Tree", ""},
	{"activity", "Activity", ""},
}

func (m *Model) openStartView() {
	const key = "tui.start_view"
	pref := m.opts.TUI[key]
	eff := pref.Value
	if !slices.ContainsFunc(startViewValues, func(v choiceValue) bool { return v.value == eff }) {
		eff = "board"
	}
	c := &choiceState{
		title:     "Start view",
		values:    startViewValues,
		effective: eff,
		hint:      "The view kb opens on next time. The current view does not change; saved for your user.",
		pick:      func(v string) { m.saveTUIChoice(key, v, "kb will open on the "+choiceLabel(startViewValues, v)) },
	}
	if p, ok := pref.ProjectValue(); ok {
		c.hint = "This project sets " + key + " = " + p + ", which wins over what you choose here. " + c.hint
	}
	m.openChoice(c)
}

func choiceLabel(values []choiceValue, value string) string {
	for _, v := range values {
		if v.value == value {
			return v.label
		}
	}
	return value
}

// saveTUIChoice stores a tui.* choice in the user config and reports it.
// The in-memory preference follows unless the project sets the key, which
// then keeps winning; the notice says so. The caller gives the success
// notice. A nil SaveTUIKey means nothing is persisted, as for the other
// preferences, and the choice still applies in memory.
func (m *Model) saveTUIChoice(key, value, notice string) {
	if m.opts.SaveTUIKey != nil {
		if err := m.opts.SaveTUIKey(key, value); err != nil {
			m.notice = "could not save: " + err.Error()
			return
		}
	}
	pref := m.opts.TUI[key]
	if p, ok := pref.ProjectValue(); ok {
		m.notice = "saved globally; this project sets " + key + " = " + p
		return
	}
	if m.opts.TUI == nil {
		m.opts.TUI = map[string]TUIPref{}
	}
	m.opts.TUI[key] = TUIPref{Value: value, Source: "global"}
	m.notice = notice
}

// ---- Tree at start… ----

// actionTreeStart is the palette entry that opens the Tree start popup.
const actionTreeStart = "Tree at start…"

// treeStartValues are the modes tui.tree_collapsed can name.
var treeStartValues = []choiceValue{
	{"none", "Expand all", ""},
	{"done", "Collapse done", ""},
	{"all", "Collapse all", ""},
}

func (m *Model) openTreeStart() {
	const key = "tui.tree_collapsed"
	pref := m.opts.TUI[key]
	eff := pref.Value
	if !slices.ContainsFunc(treeStartValues, func(v choiceValue) bool { return v.value == eff }) {
		eff = "done"
	}
	c := &choiceState{
		title:     "Tree at start",
		values:    treeStartValues,
		effective: eff,
		hint:      "How the Tree opens its branches, now and next time; saved for your user.",
		pick:      func(v string) { m.chooseTreeStart(key, v) },
	}
	if p, ok := pref.ProjectValue(); ok {
		c.hint = "This project sets " + key + " = " + p + ", which wins over what you choose here at the next start. " + c.hint
	}
	m.openChoice(c)
}

// chooseTreeStart applies the mode to this session's Tree right away, then
// saves it. The session keeps the effect whatever the save reports.
func (m *Model) chooseTreeStart(key, value string) {
	if m.snap != nil {
		id := m.tree.selectedID(m)
		m.tree.folded = true
		m.tree.applyCollapseMode(m, value)
		m.tree.restoreOrAncestor(m, id)
	}
	m.saveTUIChoice(key, value, "Tree at start: "+strings.ToLower(choiceLabel(treeStartValues, value)))
}
