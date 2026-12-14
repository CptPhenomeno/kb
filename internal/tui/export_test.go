package tui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/CptPhenomeno/kb/internal/core"
	"github.com/CptPhenomeno/kb/internal/export"
)

// exportModel opens the board in a temp project root.
func exportModel(t *testing.T, w, h int) (*Model, string) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".kanban"), 0o755); err != nil {
		t.Fatal(err)
	}
	m := newModelWith(t, sampleBoard(), w, h, func(o *Options) { o.Root = root })
	return m, root
}

func openExport(t *testing.T, m *Model) {
	t.Helper()
	press(t, m, "ctrl+p", "e", "x", "p", "o", "enter")
}

func TestPaletteExportOpensPopupInBoardAndTree(t *testing.T) {
	m, _ := exportModel(t, 100, 30)
	press(t, m, "ctrl+p", "e", "x", "p", "o")
	if got := m.palette.matches(m); len(got) == 0 || got[0].name != "Export" {
		t.Fatalf("Export not first in the Board palette: %v", names(got))
	}
	press(t, m, "enter")
	if m.export == nil || !strings.Contains(screen(m), "Export") {
		t.Fatal("the entry did not open the popup")
	}
	press(t, m, "esc", "tab")
	openExport(t, m)
	if m.export == nil {
		t.Fatal("Tree view: the entry did not open the popup")
	}
}

func TestExportMarkdownWritesBoardAndMessage(t *testing.T) {
	m, root := exportModel(t, 100, 30)
	openExport(t, m)
	press(t, m, "enter")
	got, err := os.ReadFile(filepath.Join(root, ".kanban", "board.md"))
	if err != nil {
		t.Fatal(err)
	}
	if want := export.Markdown(m.snap, m.snap.Items()); string(got) != want {
		t.Fatal("board.md differs from the shared renderer")
	}
	if m.export != nil {
		t.Fatal("popup still open")
	}
	n := len(m.snap.Items())
	if !strings.Contains(m.notice, filepath.Join(root, ".kanban", "board.md")) || !strings.Contains(m.notice, strconv.Itoa(n)+" cards") {
		t.Fatalf("message %q lacks path or card count", m.notice)
	}
}

func TestExportCSVProposesRootFile(t *testing.T) {
	m, root := exportModel(t, 100, 30)
	openExport(t, m)
	press(t, m, "right")
	if m.export.format != exportCSV || m.export.path != "kb-export.csv" {
		t.Fatalf("format %d path %q", m.export.format, m.export.path)
	}
	press(t, m, "enter")
	got, err := os.ReadFile(filepath.Join(root, "kb-export.csv"))
	if err != nil || string(got) != export.CSV(m.snap, m.snap.Items(), export.Options{}) {
		t.Fatalf("csv not written as the renderer: %v", err)
	}
}

func TestExportEditedPathStopsFollowingFormat(t *testing.T) {
	m, root := exportModel(t, 100, 30)
	openExport(t, m)
	press(t, m, "down", "down", "down")
	for range ".kanban/board.md" {
		press(t, m, "backspace")
	}
	press(t, m, "o", "u", "t", ".", "m", "d", "up", "up", "up", "right")
	if m.export.path != "out.md" {
		t.Fatalf("edited path changed with the format: %q", m.export.path)
	}
	press(t, m, "enter")
	if _, err := os.Stat(filepath.Join(root, "out.md")); err != nil {
		t.Fatalf("relative path not from the project root: %v", err)
	}
}

func TestExportWriteErrorShownAndPopupStaysOpen(t *testing.T) {
	m, root := exportModel(t, 100, 30)
	openExport(t, m)
	press(t, m, "down", "down", "down")
	for range ".kanban/board.md" {
		press(t, m, "backspace")
	}
	press(t, m, "n", "o", "/", "x", ".", "m", "d", "enter")
	if m.alert == nil || m.export == nil {
		t.Fatal("expected an alert and the popup still open")
	}
	press(t, m, "enter")
	if m.alert != nil || m.export == nil {
		t.Fatal("alert should close, popup stay")
	}
	if _, err := os.Stat(filepath.Join(root, "no")); err == nil {
		t.Fatal("directory created")
	}
}

func TestExportEscWritesNothing(t *testing.T) {
	m, root := exportModel(t, 100, 30)
	openExport(t, m)
	press(t, m, "esc")
	if m.export != nil {
		t.Fatal("popup open")
	}
	if _, err := os.Stat(filepath.Join(root, ".kanban", "board.md")); err == nil {
		t.Fatal("file written")
	}
}

func TestExportPopupGolden80x24(t *testing.T) {
	m, _ := exportModel(t, 80, 24)
	openExport(t, m)
	golden(t, "export_80x24", screen(m))
}

func TestExportScopeOnlyVisibleBoardWithoutMarks(t *testing.T) {
	m, _ := exportModel(t, 100, 30)
	openExport(t, m)
	s := screen(m)
	if !strings.Contains(s, "Visible board") || strings.Contains(s, "Marked") {
		t.Fatalf("scope row wrong without marks:\n%s", s)
	}
}

func TestExportScopeOffersMarkedFirst(t *testing.T) {
	m, _ := exportModel(t, 100, 30)
	markCards(t, m, "KB-5", "KB-7")
	openExport(t, m)
	if m.export.scope != scopeMarked {
		t.Fatal("marked cards are not proposed first")
	}
	if s := screen(m); !strings.Contains(s, "2 marked cards") {
		t.Fatalf("scope row lacks the marked count:\n%s", s)
	}
}

func TestExportStatesPrefilledFromFilter(t *testing.T) {
	m, _ := exportModel(t, 100, 30)
	m.board.hiddenStatus[core.StatusDone] = true
	openExport(t, m)
	want := [5]bool{true, true, true, true, false}
	if m.export.states != want {
		t.Fatalf("states = %v, want %v", m.export.states, want)
	}
}

func TestExportStateChangeLeavesFilterAlone(t *testing.T) {
	m, _ := exportModel(t, 100, 30)
	m.board.hiddenStatus[core.StatusDone] = true
	openExport(t, m)
	press(t, m, "down", "down", "space", "right", "space")
	if m.export.states[0] {
		t.Fatal("space did not turn the Backlog box off")
	}
	press(t, m, "esc")
	if got := m.board.hiddenStatuses(); len(got) != 1 || got[0] != "Done" {
		t.Fatalf("view filter changed: %v", got)
	}
}

func TestExportVisibleBoardIgnoresTypeFilterAppliesSearch(t *testing.T) {
	m, _ := exportModel(t, 100, 30)
	for _, ty := range core.Types() {
		m.board.types[ty] = ty == core.TypeTask
	}
	m.board.query = "bounded"
	openExport(t, m)
	var ids []string
	for _, it := range m.exportCards() {
		ids = append(ids, it.ID)
	}
	if strings.Join(ids, ",") != "KB-12,KB-13" {
		t.Fatalf("cards = %v, want KB-12,KB-13 (subtask with its ancestor)", ids)
	}
}

func TestExportVisibleBoardOnlyBlocked(t *testing.T) {
	m, _ := exportModel(t, 100, 30)
	m.board.onlyBlocked = true
	openExport(t, m)
	var ids []string
	for _, it := range m.exportCards() {
		ids = append(ids, it.ID)
	}
	if strings.Join(ids, ",") != "KB-6,KB-8" {
		t.Fatalf("cards = %v, want KB-6,KB-8 (blocked card and its ancestor)", ids)
	}
}

func TestExportMarkedCSVEqualsCLIWithSameIDsAndStates(t *testing.T) {
	m, root := exportModel(t, 100, 30)
	m.board.hiddenStatus[core.StatusDone] = true
	markCards(t, m, "KB-2", "KB-6")
	openExport(t, m)
	press(t, m, "right") // Format row: CSV
	press(t, m, "enter")
	got, err := os.ReadFile(filepath.Join(root, "kb-export.csv"))
	if err != nil {
		t.Fatal(err)
	}
	want, _ := core.ParseStatusList([]string{"backlog,todo,doing,review"})
	cards := m.snap.FilterByStatus(m.snap.Subtrees("KB-2", "KB-6"), want)
	if string(got) != export.CSV(m.snap, cards, export.Options{}) {
		t.Fatal("marked export differs from the kb export selection")
	}
}

func TestExportMarkedSkipsMarkedCardsHiddenByView(t *testing.T) {
	m, _ := exportModel(t, 100, 30)
	markCards(t, m, "KB-5", "KB-7", "KB-17")
	m.board.hiddenStatus[core.StatusDone] = true
	openExport(t, m)
	var ids []string
	for _, it := range m.exportCards() {
		ids = append(ids, it.ID)
	}
	if strings.Join(ids, ",") != "KB-5,KB-7" {
		t.Fatalf("cards = %v, want the two visible subtrees", ids)
	}
}

func TestExportPopupWithMarksGolden80x24(t *testing.T) {
	m, _ := exportModel(t, 80, 24)
	markCards(t, m, "KB-5", "KB-7")
	m.board.hiddenStatus[core.StatusDone] = true
	openExport(t, m)
	golden(t, "export_marks_80x24", screen(m))
}
