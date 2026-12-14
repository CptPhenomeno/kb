package tui

import (
	"strings"
	"testing"

	"github.com/CptPhenomeno/kb/internal/core"
)

// markCards selects each card on the Board and presses space on it.
func markCards(t *testing.T, m *Model, ids ...string) {
	t.Helper()
	for _, id := range ids {
		m.board.restore(m, id)
		press(t, m, "space")
	}
}

func TestSpaceMarksTheSelectedCardAndTheStatusLineCountsIt(t *testing.T) {
	m := newModel(t, sampleBoard(), 80, 24)
	markCards(t, m, "KB-4")
	if got := m.visibleMarked(); len(got) != 1 || got[0] != "KB-4" {
		t.Fatalf("marked = %v, want [KB-4]", got)
	}
	s := screen(m)
	if !strings.Contains(s, "1 marked") {
		t.Fatalf("status line lacks the count:\n%s", s)
	}
	if !strings.Contains(s, "✓KB-4") {
		t.Fatalf("card shows no mark:\n%s", s)
	}
}

func TestSpaceAgainUnmarks(t *testing.T) {
	m := newModel(t, sampleBoard(), 80, 24)
	markCards(t, m, "KB-4")
	if len(m.visibleMarked()) != 1 {
		t.Fatal("space did not mark")
	}
	markCards(t, m, "KB-4")
	if got := m.visibleMarked(); len(got) != 0 {
		t.Fatalf("marked = %v, want none", got)
	}
	if strings.Contains(screen(m), "marked") {
		t.Fatalf("status line still counts:\n%s", screen(m))
	}
}

func TestMarkIsShownInTheTree(t *testing.T) {
	m := newModel(t, sampleBoard(), 80, 24)
	markCards(t, m, "KB-4")
	press(t, m, "tab")
	s := screen(m)
	if !strings.Contains(s, "1 marked") {
		t.Fatalf("tree status line lacks the count:\n%s", s)
	}
	n := 0
	for _, l := range strings.Split(s, "\n") {
		if strings.Contains(l, "✓") && !strings.Contains(l, "marked") {
			n++
			if !strings.Contains(l, "KB-4") {
				t.Fatalf("mark on the wrong row: %q", l)
			}
		}
	}
	if n != 1 {
		t.Fatalf("%d marked rows, want 1:\n%s", n, s)
	}
	// Space marks in the Tree too.
	m.tree.restore(m, "KB-5")
	press(t, m, "space")
	if got := m.visibleMarked(); len(got) != 2 {
		t.Fatalf("marked = %v, want 2", got)
	}
}

func TestEscOutsidePopupsClearsAllMarks(t *testing.T) {
	m := newModel(t, sampleBoard(), 80, 24)
	markCards(t, m, "KB-3", "KB-4", "KB-5")
	if len(m.visibleMarked()) != 3 {
		t.Fatal("space did not mark three cards")
	}
	press(t, m, "esc")
	if got := m.visibleMarked(); len(got) != 0 {
		t.Fatalf("marked = %v after esc", got)
	}
}

func TestEscInAPopupKeepsTheMarks(t *testing.T) {
	m := newModel(t, sampleBoard(), 80, 24)
	markCards(t, m, "KB-3")
	press(t, m, "f", "esc")
	if len(m.visibleMarked()) != 1 {
		t.Fatal("esc closing the filter popup cleared the marks")
	}
}

func TestSpaceInSearchTypesASpace(t *testing.T) {
	m := newModel(t, sampleBoard(), 80, 24)
	press(t, m, "/", "a", "space", "b")
	if m.board.query != "a b" {
		t.Fatalf("query = %q", m.board.query)
	}
	if len(m.visibleMarked()) != 0 {
		t.Fatal("space in the search input marked a card")
	}
}

func TestDeletedCardLosesItsMark(t *testing.T) {
	be := sampleBoard()
	m := newModel(t, be, 80, 24)
	markCards(t, m, "KB-4", "KB-5")
	var items []*core.Item
	for _, it := range be.snap.Items() {
		if it.ID != "KB-5" {
			items = append(items, it)
		}
	}
	be.snap = core.NewSnapshot(items, nil)
	be.version++
	reload(t, m)
	if got := m.visibleMarked(); len(got) != 1 {
		t.Fatalf("marked = %v, want 1", got)
	}
	if !strings.Contains(screen(m), "1 marked") {
		t.Fatalf("count did not drop:\n%s", screen(m))
	}
	if m.marks["KB-5"] {
		t.Fatal("deleted card keeps its mark")
	}
}

func TestMarkHiddenByFilterDoesNotCount(t *testing.T) {
	m := newModel(t, sampleBoard(), 80, 24)
	markCards(t, m, "KB-17", "KB-4")
	toggleStatusRow(t, m, core.StatusDone)
	if got := m.visibleMarked(); len(got) != 1 || got[0] != "KB-4" {
		t.Fatalf("marked = %v, want [KB-4]", got)
	}
	if !strings.Contains(screen(m), "1 marked") {
		t.Fatalf("count should be 1:\n%s", screen(m))
	}
	toggleStatusRow(t, m, core.StatusDone)
	if len(m.visibleMarked()) != 2 || !strings.Contains(screen(m), "2 marked") {
		t.Fatalf("count should be back to 2:\n%s", screen(m))
	}
}

func TestHelpListsSpaceAndEsc(t *testing.T) {
	for _, v := range []viewKind{viewBoard, viewTree} {
		var space, esc bool
		for _, h := range viewKeys[v] {
			space = space || h.key == "space"
			esc = esc || h.key == "esc"
		}
		if !space || !esc {
			t.Errorf("view %v help lacks space (%v) or esc (%v)", v, space, esc)
		}
	}
}

func TestMarkedGoldens(t *testing.T) {
	m := newModel(t, sampleBoard(), 80, 24)
	markCards(t, m, "KB-4", "KB-12")
	golden(t, "board_marked_80x24", screen(m))
	press(t, m, "tab")
	golden(t, "tree_marked_80x24", screen(m))
}
