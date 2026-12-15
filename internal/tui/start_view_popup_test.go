package tui

import (
	"errors"
	"strings"
	"testing"
)

type tuiSave struct{ name, value string }

func startPopupModel(t *testing.T, pref TUIPref, save func(name, value string) error, w, h int) *Model {
	t.Helper()
	return newModelWith(t, sampleBoard(), w, h, func(o *Options) {
		if pref.Value != "" {
			o.TUI = map[string]TUIPref{"tui.start_view": pref}
		}
		o.SaveTUIKey = save
	})
}

func openStartView(t *testing.T, m *Model) {
	t.Helper()
	press(t, m, "ctrl+p")
	for _, r := range "start view" {
		press(t, m, string(r))
	}
	press(t, m, "enter")
}

func TestPaletteListsStartViewInEveryView(t *testing.T) {
	for _, v := range []viewKind{viewBoard, viewTree, viewActivity} {
		m := startPopupModel(t, TUIPref{}, nil, 100, 30)
		m.view = v
		press(t, m, "ctrl+p")
		if s := screen(m); !strings.Contains(s, "Start view…") {
			t.Errorf("view %v: palette lacks Start view…:\n%s", v, s)
		}
	}
}

func TestStartViewPopupCursorOnEffectiveValue(t *testing.T) {
	m := startPopupModel(t, TUIPref{Value: "tree", Source: "global"}, nil, 100, 30)
	openStartView(t, m)
	if m.choice == nil || m.choice.cursor != 1 {
		t.Fatalf("choice = %+v, want cursor on Tree", m.choice)
	}
}

func TestStartViewChoiceSavesGlobally(t *testing.T) {
	var saves []tuiSave
	m := startPopupModel(t, TUIPref{Value: "board", Source: "default"}, func(n, v string) error {
		saves = append(saves, tuiSave{n, v})
		return nil
	}, 100, 30)
	openStartView(t, m)
	press(t, m, "down", "enter")
	if len(saves) != 1 || saves[0] != (tuiSave{"tui.start_view", "tree"}) {
		t.Fatalf("saves = %+v", saves)
	}
	if m.view != viewBoard {
		t.Fatalf("view changed to %v", m.view)
	}
	if m.choice != nil || m.notice != "kb will open on the Tree" {
		t.Fatalf("notice = %q, choice = %v", m.notice, m.choice)
	}
	if got := m.opts.TUI["tui.start_view"]; got.Value != "tree" || got.Source != "global" {
		t.Fatalf("pref = %+v", got)
	}
	openStartView(t, m)
	if m.choice.cursor != 1 {
		t.Fatalf("reopened cursor = %d, want 1", m.choice.cursor)
	}
}

func TestStartViewEscSavesNothing(t *testing.T) {
	called := false
	m := startPopupModel(t, TUIPref{}, func(string, string) error { called = true; return nil }, 100, 30)
	openStartView(t, m)
	press(t, m, "down", "esc")
	if called || m.choice != nil {
		t.Fatalf("called = %v, choice = %v", called, m.choice)
	}
}

func TestStartViewWarnsWhenProjectSetsKey(t *testing.T) {
	var saves []tuiSave
	m := startPopupModel(t, TUIPref{Value: "board", Source: "project"}, func(n, v string) error {
		saves = append(saves, tuiSave{n, v})
		return nil
	}, 100, 30)
	openStartView(t, m)
	press(t, m, "down", "down", "enter")
	if len(saves) != 1 || saves[0].value != "activity" {
		t.Fatalf("saves = %+v", saves)
	}
	want := "saved globally; this project sets tui.start_view = board"
	if m.notice != want {
		t.Fatalf("notice = %q, want %q", m.notice, want)
	}
	if got := m.opts.TUI["tui.start_view"]; got.Value != "board" || got.Source != "project" {
		t.Fatalf("pref = %+v, the project must still win", got)
	}
}

func TestStartViewSaveFailure(t *testing.T) {
	m := startPopupModel(t, TUIPref{}, func(string, string) error { return errors.New("disk full") }, 100, 30)
	openStartView(t, m)
	press(t, m, "down", "enter")
	if !strings.HasPrefix(m.notice, "could not save") || !strings.Contains(m.notice, "disk full") {
		t.Fatalf("notice = %q", m.notice)
	}
}

func TestStartViewPopupFitsSmallTerminal(t *testing.T) {
	m := startPopupModel(t, TUIPref{Value: "board", Source: "project"}, nil, 80, 24)
	openStartView(t, m)
	s := screen(m)
	for _, want := range []string{"Start view", "Board", "Tree", "Activity", "↑ ↓", "enter", "esc"} {
		if !strings.Contains(s, want) {
			t.Errorf("screen lacks %q:\n%s", want, s)
		}
	}
}

func TestStartViewWithoutSaverStillApplies(t *testing.T) {
	m := startPopupModel(t, TUIPref{Value: "board", Source: "default"}, nil, 100, 30)
	openStartView(t, m)
	press(t, m, "down", "enter")
	if m.notice != "kb will open on the Tree" || m.opts.TUI["tui.start_view"].Value != "tree" {
		t.Fatalf("notice = %q, pref = %+v", m.notice, m.opts.TUI["tui.start_view"])
	}
}
