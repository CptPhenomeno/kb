package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/CptPhenomeno/kb/internal/core"
)

// boardState is the selection and scroll state of the Board view.
type boardState struct {
	col, row int
	scroll   [5]int

	types        map[core.Type]bool // types shown on the board
	onlyBlocked  bool
	onlyStale    bool
	hiddenStatus [5]bool     // statuses whose Board column and Tree cards are hidden
	query        string      // search text
	searching    bool        // typing into the search
	sugPick      *suggestion // search suggestion picked with ↑ ↓, nil is none
	filterCursor int         // selected row of the filter popup
	sort         boardSort   // order of the cards in each column
	points       bool        // lane counters show points instead of cards
}

// visiblePoints sums the points of the tasks and bugs in items. Stories and
// epics are left out (their points are derived from their children) and so
// are subtasks; cards without points count 0.
func visiblePoints(items []*core.Item) int {
	sum := 0
	for _, it := range items {
		if it.Type == core.TypeTask || it.Type == core.TypeBug {
			sum += it.Points
		}
	}
	return sum
}

// counter is the text of a lane counter for the visible cards of a column.
func (b *boardState) counter(items []*core.Item) string {
	if b.points {
		return fmt.Sprintf("%dpt", visiblePoints(items))
	}
	return fmt.Sprint(len(items))
}

// toggleCounters switches the counters between cards and points and saves
// the choice for the user. The # key and the palette entry both run it.
func (b *boardState) toggleCounters(m *Model) {
	b.points = !b.points
	mode := "cards"
	if b.points {
		mode = "points"
	}
	m.notice = "counters: " + mode
	if m.opts.SaveBoardCounter != nil {
		if err := m.opts.SaveBoardCounter(mode); err != nil {
			m.notice += " (could not save: " + err.Error() + ")"
		}
	}
}

// columns returns the cards of every column in board order.
func (b *boardState) columns(m *Model) [5][]*core.Item {
	var cols [5][]*core.Item
	if m.snap == nil {
		return cols
	}
	for i, st := range core.Statuses() {
		for _, it := range core.Column(m.snap, st) {
			if b.matches(m, it) {
				cols[i] = append(cols[i], it)
			}
		}
		b.sort.apply(m.snap, cols[i])
	}
	return cols
}

func (b *boardState) selected(m *Model) *core.Item {
	cols := b.columns(m)
	if b.col < len(cols) && b.row < len(cols[b.col]) {
		return cols[b.col][b.row]
	}
	return nil
}

func (b *boardState) selectedID(m *Model) string {
	if it := b.selected(m); it != nil {
		return it.ID
	}
	return ""
}

// restore re-selects prevID after a reload, or keeps the selection inside
// the board when the item is gone.
func (b *boardState) restore(m *Model, prevID string) {
	cols := b.columns(m)
	for c, items := range cols {
		for r, it := range items {
			if it.ID == prevID {
				b.col, b.row = c, r
				b.ensureVisible(m)
				return
			}
		}
	}
	if b.hiddenStatus[b.col] {
		b.col = b.nearestVisibleColumn(b.col)
	} else if prevID == "" || len(cols[b.col]) == 0 {
		b.col = firstNonEmpty(cols, 0, 1)
	}
	b.row = max(0, min(b.row, len(cols[b.col])-1))
	b.ensureVisible(m)
}

// firstNonEmpty returns the first non-empty column from start in direction
// dir, or start if there is none.
func firstNonEmpty(cols [5][]*core.Item, start, dir int) int {
	for c := start; c >= 0 && c < len(cols); c += dir {
		if len(cols[c]) > 0 {
			return c
		}
	}
	return start
}

func (b *boardState) key(m *Model, key string) tea.Cmd {
	cols := b.columns(m)
	switch key {
	case "left", "right":
		dir := 1
		if key == "left" {
			dir = -1
		}
		for c := b.col + dir; c >= 0 && c < len(cols); c += dir {
			if len(cols[c]) > 0 {
				b.col = c
				b.row = min(b.row, len(cols[c])-1)
				break
			}
		}
	case "up":
		b.row = max(0, b.row-1)
	case "down":
		b.row = max(0, min(b.row+1, len(cols[b.col])-1))
	case "shift+right", "shift+left":
		return b.move(m, key == "shift+right")
	case "shift+up", "shift+down":
		return b.reorder(m, key == "shift+up")
	case "s":
		m.openSort()
		return nil
	case "p":
		show := !(b.types[core.TypeEpic] || b.types[core.TypeStory])
		prev := b.selectedID(m)
		b.types[core.TypeEpic], b.types[core.TypeStory] = show, show
		b.restore(m, prev)
		m.notice = "epics and stories hidden"
		if show {
			m.notice = "epics and stories shown"
		}
		if m.opts.SaveShowParents != nil {
			if err := m.opts.SaveShowParents(show); err != nil {
				m.notice += " (could not save: " + err.Error() + ")"
			}
		}
		return nil
	case "#":
		b.toggleCounters(m)
		return nil
	case "n":
		m.form = m.newForm(nil)
		return nil
	case "enter":
		cmd := m.itemKey(key)
		b.ensureVisible(m)
		return cmd
	default:
		return m.itemKey(key)
	}
	b.ensureVisible(m)
	return m.selectionMoved()
}

// move asks the core to move the selected card one column right or left.
// A refused move opens an alert listing the unmet requirements.
func (b *boardState) move(m *Model, right bool) tea.Cmd {
	it := b.selected(m)
	if it == nil {
		return nil
	}
	to := it.Status - 1
	if right {
		to = it.Status + 1
	}
	if to < core.StatusBacklog || to > core.StatusDone {
		return nil
	}
	item, actor := *it, m.opts.Actor
	return func() tea.Msg {
		_, err := m.be.Move(m.ctx, actor, item.ID, to, item.Version)
		if err != nil {
			return writeMsg{alert: m.moveAlert(&item, to, err)}
		}
		return writeMsg{}
	}
}

// reorder swaps the selected card with its neighbor above or below in the
// column, as shown on the board. With a sort active the column is first
// fixed in the order shown (hidden types included), so the reorder starts
// from what is on screen; the board then shows the manual order.
func (b *boardState) reorder(m *Model, up bool) tea.Cmd {
	cols := b.columns(m)
	shown := cols[b.col]
	n := b.row + 1
	if up {
		n = b.row - 1
	}
	if n < 0 || n >= len(shown) {
		return nil
	}
	it, neighbor := shown[b.row], shown[n]
	// The core orders the whole column, hidden types included: aim at the
	// neighbor's index in it.
	full := core.Column(m.snap, it.Status)
	b.sort.apply(m.snap, full)
	index := slices.IndexFunc(full, func(x *core.Item) bool { return x.ID == neighbor.ID })
	item, actor := *it, m.opts.Actor
	if b.sort.manual {
		return func() tea.Msg {
			if _, err := m.be.Reorder(m.ctx, actor, item.ID, index, item.Version); err != nil {
				return writeMsg{alert: m.failure(item, "REORDER FAILED", err)}
			}
			return writeMsg{}
		}
	}
	ids := make([]string, 0, len(full))
	for _, x := range full {
		if x.ID != item.ID {
			ids = append(ids, x.ID)
		}
	}
	ids = slices.Insert(ids, index, item.ID)
	m.setBoardSort(boardSort{manual: true})
	m.notice = "columns: manual order, starting from the order shown (s sorts again)"
	return func() tea.Msg {
		if err := m.be.ArrangeColumn(m.ctx, actor, item.Status, ids); err != nil {
			return writeMsg{alert: m.failure(item, "REORDER FAILED", err)}
		}
		return writeMsg{}
	}
}

// ---- layout ----

// geometry of the board area for the current terminal size.
type geometry struct {
	top    int    // first screen row of the board area
	height int    // rows of the board area
	colX   [5]int // left edge of each column
	colW   [5]int // width of each column, borders included
}

const colGap = 1

func (b *boardState) geometry(m *Model) geometry {
	g := geometry{top: 1, height: m.height - 2 - len(m.commandBar())}
	shown := 0
	for _, h := range b.hiddenStatus {
		if !h {
			shown++
		}
	}
	if shown == 0 {
		return g
	}
	// Hidden columns take no room: the shown ones share the width.
	avail := m.width - (shown-1)*colGap
	base, extra := avail/shown, avail%shown
	x, n := 0, 0
	for i := range 5 {
		if b.hiddenStatus[i] {
			continue
		}
		g.colX[i] = x
		g.colW[i] = base
		if n < extra {
			g.colW[i]++
		}
		n++
		x += g.colW[i] + colGap
	}
	return g
}

// cardHeight is the height of a card of column width w, borders included.
func cardHeight(m *Model, it *core.Item, w int) int { return len(cardLines(m, it, w-6)) + 2 }

// visible returns the whole cards shown in a column (items[scroll:end]), the
// number of rows left under them for the top of the next card cut at the
// bottom edge, and the markers for hidden cards above and below. The cut
// card counts as hidden: below is true whenever end < len(items). cut is 0
// when no card is hidden or no row is left. Even a single row is filled, with
// the top border of the card: an empty row would be worse than a card edge.
func (b *boardState) visible(m *Model, items []*core.Item, scroll, w, avail int) (end, cut int, above, below bool) {
	above = scroll > 0
	used := 0
	if above {
		used++
	}
	end = scroll
	for end < len(items) {
		h := cardHeight(m, items[end], w)
		reserve := 0
		if end+1 < len(items) {
			reserve = 1 // room for the "more below" marker
		}
		if used+h+reserve > avail && end > scroll {
			break
		}
		used += h
		end++
	}
	below = end < len(items)
	if below {
		if left := avail - used - 1; left > 0 { // 1 row for the marker
			cut = min(left, cardHeight(m, items[end], w)-1) // never the whole card
		}
	}
	return end, cut, above, below
}

// cardsArea is the number of rows inside a column available for cards.
func cardsArea(g geometry) int { return g.height - 3 } // borders and title

// ensureVisible scrolls the selected column so the selected card shows.
func (b *boardState) ensureVisible(m *Model) {
	if m.snap == nil || m.height == 0 {
		return
	}
	cols := b.columns(m)
	g := b.geometry(m)
	items := cols[b.col]
	if b.row < b.scroll[b.col] {
		b.scroll[b.col] = b.row
	}
	for b.scroll[b.col] < b.row {
		end, _, _, _ := b.visible(m, items, b.scroll[b.col], g.colW[b.col], cardsArea(g))
		if b.row < end {
			break
		}
		b.scroll[b.col]++
	}
	for c := range cols {
		b.scroll[c] = max(0, min(b.scroll[c], len(cols[c])-1))
	}
}

// ---- rendering ----

func (b *boardState) render(m *Model, height int) string {
	g := b.geometry(m)
	cols := b.columns(m)
	sel := b.selectedID(m)
	parts := make([]string, 0, 10)
	for i, st := range core.Statuses() {
		if b.hiddenStatus[i] {
			continue
		}
		if len(parts) > 0 {
			parts = append(parts, strings.Repeat(" ", colGap))
		}
		parts = append(parts, b.renderColumn(m, st, cols[i], b.scroll[i], g.colW[i], height, sel))
	}
	if len(parts) == 0 {
		return m.th.muted.Render(center("every status is hidden: f opens the filter", m.width))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, parts...)
}

func (b *boardState) renderColumn(m *Model, st core.Status, items []*core.Item, scroll, w, height int, sel string) string {
	inner := w - 4
	title := spread(m.th.fg(m.th.statusColor[st]).Bold(true).Render(st.Label()), m.th.muted.Render(b.counter(items)), inner)
	lines := []string{title}
	avail := height - 3
	end, cut, above, below := b.visible(m, items, scroll, w, avail)
	if above {
		lines = append(lines, m.th.muted.Render(center(fmt.Sprintf("↑ %d more", scroll), inner)))
	}
	for _, it := range items[scroll:end] {
		lines = append(lines, strings.Split(renderCard(m, it, inner, it.ID == sel), "\n")...)
	}
	if cut > 0 {
		card := strings.Split(renderCard(m, items[end], inner, false), "\n")
		lines = append(lines, card[:cut]...)
	}
	if below {
		lines = append(lines, m.th.muted.Render(center(fmt.Sprintf("↓ %d more", len(items)-end), inner)))
	}
	if len(items) == 0 {
		lines = append(lines, m.th.muted.Render(center("empty", inner)))
	}
	border := m.th.p.Overlay
	if m.view == viewBoard && len(items) > 0 && b.col == int(st) {
		border = m.th.p.Muted
	}
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border).Width(w).Padding(0, 1)
	return box.Render(strings.Join(fitLines(strings.Join(lines, "\n"), inner, avail+1), "\n"))
}

// cardLines are the text lines of a card, each at most width wide.
func cardLines(m *Model, it *core.Item, width int) []string {
	now := m.opts.Now()
	// In narrow columns drop, in order, the type, the points and the
	// priority: the ID is never cut.
	id := m.th.muted.Render(it.ID)
	if m.isMarked(it.ID) {
		id = m.th.fg(m.th.p.Accent).Bold(true).Render("✓") + id
	}
	prio := m.th.fg(m.th.prioColor[it.Priority]).Render(prioMarks[it.Priority])
	left, right := id+" "+m.th.fg(m.th.typeColor[it.Type]).Render(it.Type.String()), prio+pointsLabel(m, it)
	for _, opt := range [][2]string{{left, right}, {id, right}, {id, prio}, {id, ""}} {
		left, right = opt[0], opt[1]
		if displayWidth(left)+1+displayWidth(right) <= width {
			break
		}
	}
	lines := []string{spread(left, right, width)}
	for _, l := range wrap(it.Title, width, 2) {
		lines = append(lines, m.th.bright.Render(l))
	}
	var parts []string
	if it.Phase != core.PhaseNone {
		parts = append(parts, m.th.fg(m.th.phaseColor[it.Phase]).Render("● "+strings.ToUpper(it.Phase.String())))
	}
	if it.Type.IsParentType() {
		if done, total := core.Progress(m.snap, it); total > 0 {
			parts = append(parts, m.th.muted.Render(fmt.Sprintf("%d/%d done", done, total)))
		}
	}
	if len(it.Tests) > 0 {
		parts = append(parts, m.th.muted.Render(fmt.Sprintf("%d/%d", it.PassingTests(), len(it.Tests))))
	}
	who := ""
	if it.Assignee != "" {
		who = m.th.actor(it.Assignee).Render(it.Assignee)
	}
	status := strings.Join(parts, " ")
	lines = append(lines, statusRows(m, it, status, who, width)...)
	if blocked, by := core.Blockers(m.snap, it.ID); blocked {
		lines = append(lines, truncate(m.th.badge.Render(" BLOCKED by "+strings.Join(by, ",")+" "), width))
	}
	if core.IsStale(it, now) {
		lines = append(lines, m.th.stale.Render("STALE "+shortDuration(now.Sub(it.Claim.ExpiresAt))))
	}
	return lines
}

// statusRows are the rows under a card's title: the first tag (with +N for
// the others), the status parts and the assignee. The tag leads the status
// row when everything fits on it; otherwise it takes a row of its own and
// the status row stays as for an untagged card.
func statusRows(m *Model, it *core.Item, status, who string, width int) []string {
	if len(it.Tags) == 0 {
		return statusLines(status, who, width)
	}
	first := it.Tags[0]
	label := m.th.tagLabel(m.tagColor(first), first, width)
	if label == "" {
		return statusLines(status, who, width)
	}
	// A narrow column drops +N first; the name is cut only when it alone
	// does not fit (tagLabel).
	if n := len(it.Tags) - 1; n > 0 {
		if full := label + " " + m.th.muted.Render(fmt.Sprintf("+%d", n)); displayWidth(full) <= width {
			label = full
		}
	}
	left := strings.TrimSpace(label + " " + status)
	switch {
	case who == "" && displayWidth(left) <= width:
		return []string{left}
	case who != "" && displayWidth(left)+1+displayWidth(who) <= width:
		return []string{spread(left, who, width)}
	}
	return append([]string{label}, statusLines(status, who, width)...)
}

// statusLines are the lines for the status parts and the assignee under a
// card's title: one line when they fit, two in a narrow column.
func statusLines(status, who string, width int) []string {
	switch {
	case status != "" && who != "" && displayWidth(status)+1+displayWidth(who) > width:
		return []string{status, truncate(who, width)}
	case status != "" || who != "":
		return []string{spread(status, who, width)}
	}
	return nil
}

func renderCard(m *Model, it *core.Item, w int, selected bool) string {
	border := m.th.p.Overlay
	if selected {
		border = m.th.p.Accent
	}
	style := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border).
		BorderBackground(m.th.p.Base).Background(m.th.p.Surface).Width(w).Padding(0, 1)
	return style.Render(paintBlock(cardLines(m, it, w-4), m.th.p.Surface, w-4))
}

// pointsLabel is the points of a card: a task's own points are muted, the
// derived points of a story or an epic take the color of its type. Without
// points it is empty.
func pointsLabel(m *Model, it *core.Item) string {
	if it.Type.IsParentType() {
		if p := core.PointsSum(m.snap, it.ID); p > 0 {
			return m.th.fg(m.th.typeColor[it.Type]).Render(fmt.Sprintf(" %dpt", p))
		}
		return ""
	}
	if it.Points == 0 {
		return ""
	}
	return m.th.muted.Render(fmt.Sprintf(" %dpt", it.Points))
}

// shortDuration renders 22m, 3h or 2d.
func shortDuration(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

// ---- mouse ----

// cardAt returns the column and row of the card at screen cell (x, y).
func (b *boardState) cardAt(m *Model, x, y int) (col, row int, ok bool) {
	g := b.geometry(m)
	cols := b.columns(m)
	for c := range cols {
		if x < g.colX[c] || x >= g.colX[c]+g.colW[c] {
			continue
		}
		cy := g.top + 2 // column border and title
		scroll := b.scroll[c]
		end, _, above, _ := b.visible(m, cols[c], scroll, g.colW[c], cardsArea(g))
		if above {
			cy++
		}
		for r := scroll; r < end; r++ {
			h := cardHeight(m, cols[c][r], g.colW[c])
			if y >= cy && y < cy+h {
				return c, r, true
			}
			cy += h
		}
		return c, 0, false
	}
	return 0, 0, false
}

func (b *boardState) click(m *Model, x, y int) tea.Cmd {
	c, r, ok := b.cardAt(m, x, y)
	if !ok {
		return nil
	}
	b.col, b.row = c, r
	b.ensureVisible(m)
	return m.selectionMoved()
}

// wheel moves the selection up or down in the column under the mouse.
func (b *boardState) wheel(m *Model, x int, up bool) tea.Cmd {
	g := b.geometry(m)
	cols := b.columns(m)
	for c := range cols {
		if x >= g.colX[c] && x < g.colX[c]+g.colW[c] && len(cols[c]) > 0 {
			if c != b.col {
				b.col, b.row = c, min(b.row, len(cols[c])-1)
			}
			break
		}
	}
	if up {
		return b.key(m, "up")
	}
	return b.key(m, "down")
}
