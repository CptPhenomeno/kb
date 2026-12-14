package tui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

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
	press(t, m, "down")
	for range ".kanban/board.md" {
		press(t, m, "backspace")
	}
	press(t, m, "o", "u", "t", ".", "m", "d", "up", "right")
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
	press(t, m, "down")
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
