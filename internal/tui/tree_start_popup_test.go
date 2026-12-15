package tui

import (
	"errors"
	"strings"
	"testing"
)

const treeKey = "tui.tree_collapsed"

func treePopupModel(t *testing.T, pref TUIPref, save func(name, value string) error) *Model {
	t.Helper()
	return newModelWith(t, doneBoard(), 160, 48, func(o *Options) {
		if pref.Value != "" {
			o.TUI = map[string]TUIPref{treeKey: pref}
		}
		o.SaveTUIKey = save
	})
}

func openTreeStart(t *testing.T, m *Model) {
	t.Helper()
	press(t, m, "ctrl+p")
	for _, r := range "tree at start" {
		press(t, m, string(r))
	}
	press(t, m, "enter")
}

func selectTreeRow(t *testing.T, m *Model, id string) {
	t.Helper()
	for i, r := range m.tree.rows(m) {
		if r.it.ID == id {
			m.tree.cursor = i
			return
		}
	}
	t.Fatalf("row %s not visible: %s", id, rowIDs(m))
}

func TestPaletteListsTreeAtStartInEveryView(t *testing.T) {
	for _, v := range []viewKind{viewBoard, viewTree, viewActivity} {
		m := treePopupModel(t, TUIPref{}, nil)
		m.view = v
		press(t, m, "ctrl+p")
		if s := screen(m); !strings.Contains(s, "Tree at start…") {
			t.Errorf("view %v: palette lacks Tree at start…:\n%s", v, s)
		}
	}
}

func TestTreeAtStartExpandAll(t *testing.T) {
	var saves []tuiSave
	m := treePopupModel(t, TUIPref{Value: "done", Source: "global"}, func(n, v string) error {
		saves = append(saves, tuiSave{n, v})
		return nil
	})
	press(t, m, "tab")
	openTreeStart(t, m)
	if m.choice == nil || m.choice.cursor != 1 {
		t.Fatalf("choice = %+v, want cursor on Collapse done", m.choice)
	}
	press(t, m, "up", "enter")
	if len(saves) != 1 || saves[0] != (tuiSave{treeKey, "none"}) {
		t.Fatalf("saves = %+v", saves)
	}
	if got := rowIDs(m); !strings.Contains(got, "KB-21 KB-22") || len(m.tree.collapsed) != 0 {
		t.Fatalf("rows = %s", got)
	}
}

func TestTreeAtStartCollapseAll(t *testing.T) {
	var saves []tuiSave
	m := treePopupModel(t, TUIPref{}, func(n, v string) error {
		saves = append(saves, tuiSave{n, v})
		return nil
	})
	press(t, m, "tab")
	openTreeStart(t, m)
	press(t, m, "down", "enter")
	if len(saves) != 1 || saves[0] != (tuiSave{treeKey, "all"}) {
		t.Fatalf("saves = %+v", saves)
	}
	assertOnlyTopLevel(t, m)
}

func TestTreeAtStartCollapseDone(t *testing.T) {
	m := treePopupModel(t, TUIPref{Value: "none", Source: "global"}, func(string, string) error { return nil })
	press(t, m, "tab")
	// hand-close an open branch; Collapse done must reopen it
	selectTreeRow(t, m, "KB-1")
	press(t, m, "left")
	openTreeStart(t, m)
	press(t, m, "down", "enter")
	got := rowIDs(m)
	if strings.Contains(got, "KB-21") || !strings.Contains(got, "KB-1 KB-2 KB-3") {
		t.Fatalf("rows = %s", got)
	}
	if m.notice != "Tree at start: collapse done" {
		t.Fatalf("notice = %q", m.notice)
	}
}

func TestTreeAtStartMovesCursorToTopLevelAncestor(t *testing.T) {
	m := treePopupModel(t, TUIPref{Value: "none", Source: "global"}, nil)
	press(t, m, "tab")
	selectTreeRow(t, m, "KB-3")
	openTreeStart(t, m)
	press(t, m, "down", "down", "enter")
	if id := m.tree.selectedID(m); id != "KB-1" {
		t.Fatalf("selected = %q, want KB-1", id)
	}
}

func TestTreeAtStartWithSearchMovesCursorToVisibleAncestor(t *testing.T) {
	m := treePopupModel(t, TUIPref{Value: "none", Source: "global"}, nil)
	press(t, m, "tab")
	press(t, m, "/")
	for _, r := range "token" {
		press(t, m, string(r))
	}
	press(t, m, "enter")
	selectTreeRow(t, m, "KB-3")
	openTreeStart(t, m)
	press(t, m, "down", "down", "enter")
	if id := m.tree.selectedID(m); id != "KB-1" {
		t.Fatalf("selected = %q, want KB-1; rows %s", id, rowIDs(m))
	}
}

func TestTreeAtStartAppliesFromAnotherView(t *testing.T) {
	m := treePopupModel(t, TUIPref{Value: "none", Source: "global"}, nil)
	openTreeStart(t, m)
	press(t, m, "down", "down", "enter")
	if m.view != viewBoard {
		t.Fatalf("view changed to %v", m.view)
	}
	assertOnlyTopLevel(t, m)
}

func TestTreeAtStartWarnsWhenProjectSetsKey(t *testing.T) {
	var saves []tuiSave
	m := treePopupModel(t, TUIPref{Value: "done", Source: "project"}, func(n, v string) error {
		saves = append(saves, tuiSave{n, v})
		return nil
	})
	press(t, m, "tab")
	openTreeStart(t, m)
	press(t, m, "up", "enter")
	if len(saves) != 1 || saves[0].value != "none" {
		t.Fatalf("saves = %+v", saves)
	}
	if want := "saved globally; this project sets tui.tree_collapsed = done"; m.notice != want {
		t.Fatalf("notice = %q, want %q", m.notice, want)
	}
	if got := m.opts.TUI[treeKey]; got.Value != "done" || got.Source != "project" {
		t.Fatalf("pref = %+v", got)
	}
	if !strings.Contains(rowIDs(m), "KB-21") {
		t.Fatalf("session not expanded: %s", rowIDs(m))
	}
}

func TestTreeAtStartSaveFailureStillApplies(t *testing.T) {
	m := treePopupModel(t, TUIPref{}, func(string, string) error { return errors.New("disk full") })
	press(t, m, "tab")
	openTreeStart(t, m)
	press(t, m, "down", "enter")
	if !strings.HasPrefix(m.notice, "could not save") {
		t.Fatalf("notice = %q", m.notice)
	}
	assertOnlyTopLevel(t, m)
}

func TestTreeAtStartEscChangesNothing(t *testing.T) {
	called := false
	m := treePopupModel(t, TUIPref{Value: "none", Source: "global"}, func(string, string) error { called = true; return nil })
	press(t, m, "tab")
	before := rowIDs(m)
	openTreeStart(t, m)
	press(t, m, "down", "esc")
	if called || m.choice != nil || rowIDs(m) != before || m.opts.TUI[treeKey].Value != "none" {
		t.Fatalf("called = %v, rows = %s", called, rowIDs(m))
	}
}
