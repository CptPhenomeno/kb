package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/CptPhenomeno/kb/internal/core"
)

// defaultTypes are the types shown on the board when kb starts: subtasks
// are listed in their task's detail instead.
func defaultTypes() map[core.Type]bool {
	return map[core.Type]bool{core.TypeEpic: true, core.TypeStory: true, core.TypeTask: true, core.TypeBug: true}
}

// matches reports whether an item passes the board's filters and search.
func (b *boardState) matches(m *Model, it *core.Item) bool {
	return b.types[it.Type] && b.matchesExceptType(m, it)
}

// matchesExceptType applies every filter but the types (the statuses do apply): the Tree view shows
// all types, so the hierarchy stays whole.
func (b *boardState) matchesExceptType(m *Model, it *core.Item) bool {
	return !b.hiddenStatus[it.Status] && b.matchesExceptTypeAndStatus(m, it)
}

// matchesExceptTypeAndStatus applies the search, the blocked and the stale
// filters only; the export applies its own statuses and ignores the types.
func (b *boardState) matchesExceptTypeAndStatus(m *Model, it *core.Item) bool {
	if b.onlyBlocked {
		if blocked, _ := core.Blockers(m.snap, it.ID); !blocked {
			return false
		}
	}
	if b.onlyStale && !core.IsStale(it, m.opts.Now()) {
		return false
	}
	if !matchSearch(b.query, it) {
		return false
	}
	return true
}

func (b *boardState) filterLabel() string {
	var types []string
	for _, t := range core.Types() {
		if b.types[t] {
			types = append(types, t.String())
		}
	}
	parts := []string{strings.Join(types, " · ")}
	switch {
	case len(types) == len(core.Types()):
		parts[0] = "all types"
	case len(types) == 0:
		parts[0] = "no types"
	}
	if hidden := b.hiddenStatuses(); len(hidden) > 0 {
		parts = append(parts, "hiding "+strings.Join(hidden, ", "))
	}
	if b.onlyBlocked {
		parts = append(parts, "blocked")
	}
	if b.onlyStale {
		parts = append(parts, "stale")
	}
	if b.query != "" {
		parts = append(parts, `"`+b.query+`"`)
	}
	return "showing " + strings.Join(parts, " · ") + " · " + b.sort.label()
}

// filterRow is one row of the filter popup. Rows of the same group are
// listed together; a blank line separates groups.
type filterRow struct {
	label  string
	group  int
	on     func(b *boardState) bool
	toggle func(b *boardState)
}

// filterRows are the rows of the filter popup, in order: one per type, one
// per status, then the blocked and stale switches.
var filterRows = buildFilterRows()

func buildFilterRows() []filterRow {
	var rows []filterRow
	for _, t := range []core.Type{core.TypeEpic, core.TypeStory, core.TypeTask, core.TypeBug, core.TypeSubtask} {
		rows = append(rows, filterRow{
			label:  t.String(),
			group:  0,
			on:     func(b *boardState) bool { return b.types[t] },
			toggle: func(b *boardState) { b.types[t] = !b.types[t] },
		})
	}
	for _, st := range core.Statuses() {
		rows = append(rows, filterRow{
			label:  st.Label(),
			group:  1,
			on:     func(b *boardState) bool { return !b.hiddenStatus[st] },
			toggle: func(b *boardState) { b.hiddenStatus[st] = !b.hiddenStatus[st] },
		})
	}
	return append(rows,
		filterRow{"only blocked", 2, func(b *boardState) bool { return b.onlyBlocked }, func(b *boardState) { b.onlyBlocked = !b.onlyBlocked }},
		filterRow{"only stale", 2, func(b *boardState) bool { return b.onlyStale }, func(b *boardState) { b.onlyStale = !b.onlyStale }},
	)
}

func (b *boardState) rowOn(i int) bool { return filterRows[i].on(b) }

func (b *boardState) toggleRow(i int) { filterRows[i].toggle(b) }

// hiddenStatuses are the labels of the statuses turned off, in board order.
func (b *boardState) hiddenStatuses() []string {
	var out []string
	for _, st := range core.Statuses() {
		if b.hiddenStatus[st] {
			out = append(out, st.Label())
		}
	}
	return out
}

// nearestVisibleColumn is the shown column closest to col, the right one
// when two are equally near; col itself when every column is hidden.
func (b *boardState) nearestVisibleColumn(col int) int {
	for d := 0; d < len(b.hiddenStatus); d++ {
		for _, c := range []int{col + d, col - d} {
			if c >= 0 && c < len(b.hiddenStatus) && !b.hiddenStatus[c] {
				return c
			}
		}
	}
	return col
}

// filterKey handles a key while the filter popup is open. Filters apply
// at once, so the board behind shows the result.
func (m *Model) filterKey(key string) tea.Cmd {
	b := &m.board
	prevBoard, prevTree := b.selectedID(m), m.tree.selectedID(m)
	switch key {
	case "up":
		b.filterCursor = (b.filterCursor + len(filterRows) - 1) % len(filterRows)
	case "down":
		b.filterCursor = (b.filterCursor + 1) % len(filterRows)
	case "space", "enter":
		b.toggleRow(b.filterCursor)
		b.restore(m, prevBoard)
		m.tree.restore(m, prevTree)
	case "esc", "f":
		m.filterOpen = false
	}
	return nil
}

// searchKey handles a key while typing a search.
func (m *Model) searchKey(key, text string) tea.Cmd {
	b := &m.board
	prevBoard, prevTree := b.selectedID(m), m.tree.selectedID(m)
	switch key {
	case "up":
		m.moveSuggestion(-1)
		return nil
	case "down":
		m.moveSuggestion(1)
		return nil
	case "enter":
		if sel := m.selectedSuggestion(); sel != nil {
			return m.acceptSuggestion(*sel)
		}
		b.searching = false
		return nil
	case "esc":
		b.searching, b.query = false, ""
	case "backspace":
		if r := []rune(b.query); len(r) > 0 {
			b.query = string(r[:len(r)-1])
		}
	default:
		if text == "" {
			return nil
		}
		b.query += text
	}
	b.sugPick = nil
	b.restore(m, prevBoard)
	m.tree.restore(m, prevTree)
	return nil
}

func (m *Model) renderFilter() string {
	width := min(44, m.width-4)
	iw := width - 6
	lines := []string{
		spread(m.th.bright.Render("Filter"), m.th.muted.Render("esc close"), iw),
		m.th.muted.Render("the board updates as you toggle"),
		"",
	}
	for i, row := range filterRows {
		if i > 0 && row.group != filterRows[i-1].group {
			lines = append(lines, "")
		}
		box := "[ ]"
		if m.board.rowOn(i) {
			box = "[x]"
		}
		line := box + " " + row.label
		if i == m.board.filterCursor {
			lines = append(lines, m.th.fg(m.th.p.Accent).Render("› ")+m.th.fg(m.th.p.Accent).Bold(true).Render(line))
		} else {
			lines = append(lines, "  "+m.th.text.Render(line))
		}
	}
	lines = append(lines, "", m.th.muted.Render("/ searches ID, title, tag and assignee"))
	return m.popupBox(lines, width, m.th.fg(m.th.p.Accent))
}

var filterKeys = []keyHint{
	{"↑ ↓", "move", "move between filters", false},
	{"space", "toggle", "turn the filter on or off", false},
	{"esc", "close", "close the filter popup", false},
}

var searchKeys = []keyHint{
	{"type", "search", "search by ID, title, tag or assignee", false},
	{"↑ ↓", "suggest", "move among the suggested tags, types and cards", false},
	{"enter", "accept", "on a suggestion: a tag or type becomes a filter, a card is selected; otherwise keep the search", false},
	{"esc", "clear", "clear the search", false},
}

// shownCount is the number of cards on the board after filters.
func (b *boardState) shownCount(m *Model) int {
	n := 0
	for _, col := range b.columns(m) {
		n += len(col)
	}
	return n
}
