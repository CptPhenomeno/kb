package tui

import (
	"fmt"

	"github.com/CptPhenomeno/kb/internal/core"
)

// Marks are the cards the user picked with space, to act on together (the
// export, for one). They live in Model.marks until the TUI closes, are
// shared by the Board and the Tree, and only count while the card is visible.

// visibleMarked returns the IDs of the marked cards that the current view
// shows, in board order. A card a filter hides does not count until it is
// shown again; a card that no longer exists never does.
func (m *Model) visibleMarked() []string {
	if len(m.marks) == 0 || m.snap == nil {
		return nil
	}
	var out []string
	for _, it := range m.snap.Items() {
		if m.marks[it.ID] && m.markVisible(it) {
			out = append(out, it.ID)
		}
	}
	return out
}

// markVisible reports whether the current view shows the card on its own
// merits: the Board applies the type filter too, the Tree shows every type.
func (m *Model) markVisible(it *core.Item) bool {
	if m.view == viewTree {
		return m.board.matchesExceptType(m, it)
	}
	return m.board.matches(m, it)
}

// toggleMark marks the card, or unmarks it when it is marked.
func (m *Model) toggleMark(id string) {
	if m.marks[id] {
		delete(m.marks, id)
		return
	}
	if m.marks == nil {
		m.marks = map[string]bool{}
	}
	m.marks[id] = true
}

// clearMarks removes every mark.
func (m *Model) clearMarks() { m.marks = nil }

// pruneMarks drops the marks of cards that are no longer on the board.
func (m *Model) pruneMarks() {
	for id := range m.marks {
		if m.snap.Get(id) == nil {
			delete(m.marks, id)
		}
	}
}

// isMarked reports whether the card carries a mark.
func (m *Model) isMarked(id string) bool { return m.marks[id] }

// markedLabel is the status line text for the marks, empty when none count.
func (m *Model) markedLabel() string {
	if n := len(m.visibleMarked()); n > 0 {
		return fmt.Sprintf("%d marked", n)
	}
	return ""
}
