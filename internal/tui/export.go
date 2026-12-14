package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/CptPhenomeno/kb/internal/core"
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
	rowScope
	rowStates
	rowFile
	exportRows
)

// exportState is the open export popup.
type exportState struct {
	format exportFormat
	path   string // as typed; relative paths start from the project root
	edited bool   // the user changed the path: it stops following the format
	row    exportRow
	scope  exportScope
	states [5]bool // the statuses to export, pre-filled from the view filter
	box    int     // the status box the cursor is on
}

type exportScope int

const (
	scopeMarked exportScope = iota
	scopeBoard
)

// exportCards selects the cards to write. Marked cards (those the view
// shows) bring their subtrees, cut to the chosen statuses; the visible board
// applies the chosen statuses plus the search, blocked and stale filters but
// not the type filter. Either way the ancestors of a kept card stay, through
// the same core selection kb export uses.
func (m *Model) exportCards() []*core.Item {
	e := m.export
	want := make(map[core.Status]bool)
	var statuses []core.Status
	for i, st := range core.Statuses() {
		if e.states[i] {
			want[st] = true
			statuses = append(statuses, st)
		}
	}
	if e.scope == scopeMarked {
		if ids := m.visibleMarked(); len(ids) > 0 {
			return m.snap.FilterByStatus(m.snap.Subtrees(ids...), statuses)
		}
	}
	return m.snap.FilterWithAncestors(m.snap.Items(), func(it *core.Item) bool {
		return want[it.Status] && m.board.matchesExceptTypeAndStatus(m, it)
	})
}

func (m *Model) openExport() {
	e := &exportState{path: exportDefaultPath(exportMarkdown), scope: scopeBoard}
	if len(m.visibleMarked()) > 0 {
		e.scope = scopeMarked
	}
	for i := range core.Statuses() {
		e.states[i] = !m.board.hiddenStatus[i]
	}
	m.export = e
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
	case "space":
		if e.row == rowStates {
			e.states[e.box] = !e.states[e.box]
		} else if e.row == rowFile {
			e.path, e.edited = e.path+" ", true
		}
	case "left", "right":
		if e.row == rowStates {
			n := len(e.states)
			if key == "left" {
				e.box = (e.box + n - 1) % n
			} else {
				e.box = (e.box + 1) % n
			}
		} else if e.row == rowScope {
			if len(m.visibleMarked()) > 0 {
				e.scope = 1 - e.scope
			}
		} else if e.row == rowFormat {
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

// runExport writes the selected cards with the shared renderers.
func (m *Model) runExport() {
	e := m.export
	if strings.TrimSpace(e.path) == "" {
		m.alert = &alertState{title: "EXPORT FAILED", headline: "no file", detail: "Type a file name.", footer: "Nothing was written."}
		return
	}
	cards := m.exportCards()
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
	marked := len(m.visibleMarked())
	opt := func(on bool, text string) string {
		if on {
			return m.th.fg(m.th.p.Green).Render("● ") + m.th.bright.Render(text)
		}
		return m.th.muted.Render("○ " + text)
	}
	scope := opt(true, "Visible board")
	if marked > 0 {
		scope = opt(e.scope == scopeMarked, fmt.Sprintf("%d marked cards", marked)) + "   " + opt(e.scope == scopeBoard, "Visible board")
	}
	var boxes []string
	for i, st := range core.Statuses() {
		box := "☐ "
		if e.states[i] {
			box = "☑ "
		}
		text := box + st.Label()
		switch {
		case e.row == rowStates && e.box == i:
			boxes = append(boxes, m.th.fg(m.th.p.Accent).Render(text))
		case e.states[i]:
			boxes = append(boxes, m.th.bright.Render(text))
		default:
			boxes = append(boxes, m.th.muted.Render(text))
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
		pointer(rowScope) + label("Scope") + scope,
		pointer(rowStates) + label("States") + strings.Join(boxes, " "),
		pointer(rowFile) + label("File") + file,
		"",
	}
	lines = append(lines, hang("", 0, "The states start from the view filter and change only this export. A relative file starts from the project root.", m.th.muted, iw, 0)...)
	return m.popupBox(lines, width, m.th.fg(m.th.p.Accent))
}

// exportHints are the keys of the row the cursor is on.
func exportHints(r exportRow) []keyHint {
	var row []keyHint
	switch r {
	case rowFormat:
		row = []keyHint{{"← →", "format", "switch between Markdown and CSV", false}}
	case rowScope:
		row = []keyHint{{"← →", "scope", "switch between the marked cards and the visible board", false}}
	case rowStates:
		row = []keyHint{
			{"← →", "state", "move between the status boxes", false},
			{"space", "toggle", "turn the status on or off for this export only", false},
		}
	case rowFile:
		row = []keyHint{{"type", "file", "edit the file name", false}}
	}
	out := []keyHint{{"↑ ↓", "row", "move between Format, Scope, States and File", false}}
	out = append(out, row...)
	return append(out,
		keyHint{"enter", "export", "write the file", false},
		keyHint{"esc", "cancel", "close without writing", false})
}
