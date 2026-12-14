package tui

import (
	"strings"
	"testing"

	"github.com/CptPhenomeno/kb/internal/core"
)

// toggleStatusRow opens the filter popup, moves to the row of a status and
// toggles it.
func toggleStatusRow(t *testing.T, m *Model, st core.Status) {
	t.Helper()
	press(t, m, "f")
	m.board.filterCursor = 5 + int(st)
	press(t, m, "space", "esc")
}

func statusBoard() *fakeBackend {
	be := sampleBoard()
	items := append(be.snap.Items(),
		item("KB-20", core.TypeEpic, core.StatusDone, "", "Shipped epic"),
		item("KB-21", core.TypeTask, core.StatusDone, "KB-20", "Finished child"),
		item("KB-22", core.TypeTask, core.StatusTodo, "KB-20", "Late child"),
	)
	be.snap = core.NewSnapshot(items, nil)
	return be
}

func TestFilterPopupListsStatusRowsAllOn(t *testing.T) {
	m := newModel(t, sampleBoard(), 80, 24)
	press(t, m, "f")
	s := screen(m)
	last := -1
	for _, want := range []string{"[ ] subtask", "[x] Backlog", "[x] To do", "[x] In progress", "[x] Review", "[x] Done", "only blocked"} {
		i := strings.Index(s, want)
		if i < 0 || i < last {
			t.Fatalf("popup lacks %q in order:\n%s", want, s)
		}
		last = i
	}
	golden(t, "filter_statuses_80x24", s)
}

func TestBoardHidesColumnOfHiddenStatus(t *testing.T) {
	m := newModel(t, sampleBoard(), 80, 24)
	toggleStatusRow(t, m, core.StatusDone)
	s := screen(m)
	if strings.Contains(s, "Done") && strings.Contains(strings.Split(s, "\n")[1], "Done") {
		t.Fatalf("Done column still shown:\n%s", s)
	}
	if strings.Contains(s, "Health check") {
		t.Fatalf("Done card still shown:\n%s", s)
	}
	g := m.board.geometry(m)
	total := 0
	for i := range g.colW {
		total += g.colW[i]
	}
	if g.colW[core.StatusDone] != 0 || total+3*colGap != 80 {
		t.Fatalf("remaining columns do not fill the width: %v", g.colW)
	}
	golden(t, "board_done_hidden_80x24", s)
	golden(t, "board_done_hidden_160x48", screenAt(t, 160, 48))
}

func screenAt(t *testing.T, w, h int) string {
	m := newModel(t, sampleBoard(), w, h)
	toggleStatusRow(t, m, core.StatusDone)
	return screen(m)
}

func TestHidingSelectedColumnMovesCursor(t *testing.T) {
	m := newModel(t, sampleBoard(), 80, 24)
	m.board.col = int(core.StatusReview)
	toggleStatusRow(t, m, core.StatusReview)
	if !m.board.hiddenStatus[core.StatusReview] {
		t.Fatal("Review is not hidden")
	}
	if c := m.board.col; c == int(core.StatusReview) || m.board.hiddenStatus[c] {
		t.Fatalf("cursor on column %d, want a visible one", c)
	}
	press(t, m, "left", "right", "right", "right")
	if m.board.hiddenStatus[m.board.col] {
		t.Fatal("arrows reached a hidden column")
	}
}

func TestTreeHiddenStatusKeepsAncestors(t *testing.T) {
	m := newModel(t, statusBoard(), 160, 48)
	press(t, m, "tab")
	toggleStatusRow(t, m, core.StatusDone)
	s := screen(m)
	for _, want := range []string{"Shipped epic", "Late child"} {
		if !strings.Contains(s, want) {
			t.Errorf("tree lacks %q:\n%s", want, s)
		}
	}
	for _, no := range []string{"Finished child", "Health check"} {
		if strings.Contains(s, no) {
			t.Errorf("tree still shows %q:\n%s", no, s)
		}
	}
	golden(t, "tree_done_hidden_80x24", screenTree(t))
}

func screenTree(t *testing.T) string {
	m := newModel(t, statusBoard(), 80, 24)
	press(t, m, "tab")
	toggleStatusRow(t, m, core.StatusDone)
	return screen(m)
}

func TestFilterLabelListsHiddenStatuses(t *testing.T) {
	m := newModel(t, sampleBoard(), 160, 48)
	toggleStatusRow(t, m, core.StatusBacklog)
	toggleStatusRow(t, m, core.StatusDone)
	header := strings.Split(screen(m), "\n")[0]
	if !strings.Contains(header, "hiding Backlog, Done") {
		t.Fatalf("header does not list the hidden statuses: %s", header)
	}
}

func TestFilterHelpAndTreeLabelMentionStatuses(t *testing.T) {
	for _, keys := range [][]keyHint{viewKeys[viewBoard], viewKeys[viewTree]} {
		found := false
		for _, k := range keys {
			if k.key == "f" {
				found = true
				if !strings.Contains(k.help, "statuses") {
					t.Errorf("f help does not mention statuses: %q", k.help)
				}
			}
		}
		if !found {
			t.Error("no f help line")
		}
	}
	m := newModel(t, statusBoard(), 160, 48)
	press(t, m, "tab")
	toggleStatusRow(t, m, core.StatusDone)
	header := strings.Split(screen(m), "\n")[0]
	if !strings.Contains(header, "hiding Done, with their ancestors") || strings.Contains(header, "not in") {
		t.Fatalf("tree label: %s", header)
	}
}

func TestTreeLabelCombinesFiltersAndHiddenStatuses(t *testing.T) {
	m := newModel(t, statusBoard(), 160, 48)
	press(t, m, "tab")
	toggleStatusRow(t, m, core.StatusDone)
	press(t, m, "f")
	m.board.filterCursor = len(filterRows) - 2 // only blocked
	press(t, m, "space", "esc")
	header := strings.Split(screen(m), "\n")[0]
	if !strings.Contains(header, "showing blocked, with their ancestors · hiding Done") {
		t.Fatalf("tree label: %s", header)
	}
}
