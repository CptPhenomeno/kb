package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/CptPhenomeno/kb/internal/export"
)

// actionExport is the palette entry that opens the export popup.
const actionExport = "Export"

// exportFormat is the file format chosen in the export popup.
type exportFormat int

const (
	exportMarkdown exportFormat = iota
	exportCSV
)

var exportFormatNames = [...]string{"Markdown", "CSV"}

// exportDefaultPath is the file proposed for a format, relative to the
// project root.
func exportDefaultPath(f exportFormat) string {
	if f == exportCSV {
		return "kb-export.csv"
	}
	return filepath.Join(".kanban", "board.md")
}

// exportRow is a row of the export popup; rows come in order, so more can be
// slotted in before the File row.
type exportRow int

const (
	rowFormat exportRow = iota
	rowFile
	exportRows
)

// exportState is the open export popup.
type exportState struct {
	format exportFormat
	path   string // as typed; relative paths start from the project root
	edited bool   // the user changed the path: it stops following the format
	row    exportRow
}

func (m *Model) openExport() {
	m.export = &exportState{path: exportDefaultPath(exportMarkdown)}
}

func (m *Model) exportKey(key, text string) tea.Cmd {
	e := m.export
	switch key {
	case "esc":
		m.export = nil
	case "enter":
		m.runExport()
	case "up":
		e.row = max(0, e.row-1)
	case "down", "tab":
		e.row = min(exportRows-1, e.row+1)
	case "left", "right":
		if e.row == rowFormat {
			e.format = (e.format + 1) % exportFormat(len(exportFormatNames))
			if !e.edited {
				e.path = exportDefaultPath(e.format)
			}
		}
	case "backspace":
		if r := []rune(e.path); e.row == rowFile && len(r) > 0 {
			e.path, e.edited = string(r[:len(r)-1]), true
		}
	default:
		if e.row == rowFile && text != "" {
			e.path, e.edited = e.path+text, true
		}
	}
	return nil
}

// exportTarget resolves the typed path against the project root.
func (m *Model) exportTarget() string {
	p := strings.TrimSpace(m.export.path)
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(m.opts.Root, p)
}

// runExport writes the whole board with the shared renderers.
func (m *Model) runExport() {
	e := m.export
	if strings.TrimSpace(e.path) == "" {
		m.alert = &alertState{title: "EXPORT FAILED", headline: "no file", detail: "Type a file name.", footer: "Nothing was written."}
		return
	}
	cards := m.snap.Items()
	body := export.Markdown(m.snap, cards)
	if e.format == exportCSV {
		var opts export.Options
		if m.opts.Cards != nil {
			opts.Language = m.opts.Cards().Language
		}
		body = export.CSV(m.snap, cards, opts)
	}
	path := m.exportTarget()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		m.alert = &alertState{title: "EXPORT FAILED", headline: path, detail: err.Error(), footer: "Nothing was written."}
		return
	}
	m.export = nil
	m.notice = fmt.Sprintf("exported %d cards to %s", len(cards), path)
}

func (m *Model) renderExport() string {
	e := m.export
	width := min(64, m.width-4)
	iw := width - 6
	pointer := func(r exportRow) string {
		if e.row == r {
			return m.th.fg(m.th.p.Accent).Render("▸ ")
		}
		return "  "
	}
	label := func(s string) string { return m.th.muted.Render(fmt.Sprintf("%-8s", s)) }
	var formats []string
	for f, n := range exportFormatNames {
		if exportFormat(f) == e.format {
			formats = append(formats, m.th.fg(m.th.p.Green).Render("● ")+m.th.bright.Render(n))
		} else {
			formats = append(formats, m.th.muted.Render("○ "+n))
		}
	}
	cursor := ""
	if e.row == rowFile {
		cursor = m.th.fg(m.th.p.Accent).Render("▌")
	}
	file := m.th.text.Render(e.path) + cursor
	lines := []string{
		spread(m.th.bright.Render("Export"), m.th.muted.Render("esc close"), iw),
		"",
		pointer(rowFormat) + label("Format") + strings.Join(formats, "   "),
		pointer(rowFile) + label("File") + file,
		"",
	}
	lines = append(lines, hang("", 0, "Writes the whole board. A relative file starts from the project root.", m.th.muted, iw, 0)...)
	return m.popupBox(lines, width, m.th.fg(m.th.p.Accent))
}

var exportKeys = []keyHint{
	{"↑ ↓", "row", "move between Format and File", false},
	{"← →", "format", "switch between Markdown and CSV on the Format row", false},
	{"type", "file", "edit the file name on the File row", false},
	{"enter", "export", "write the file", false},
	{"esc", "cancel", "close without writing", false},
}
