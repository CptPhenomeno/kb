package tui

import "testing"

func startViewOpts(v string) func(*Options) {
	return func(o *Options) {
		o.TUI = map[string]TUIPref{"tui.start_view": {Value: v, Source: "project"}}
	}
}

func TestStartsOnBoardWithoutConfiguration(t *testing.T) {
	m := newModel(t, sampleBoard(), 100, 30)
	if m.view != viewBoard {
		t.Fatalf("view = %v, want Board", m.view)
	}
}

func TestStartsOnConfiguredView(t *testing.T) {
	for v, want := range map[string]viewKind{"board": viewBoard, "tree": viewTree, "activity": viewActivity} {
		m := newModelWith(t, sampleBoard(), 100, 30, startViewOpts(v))
		if m.view != want {
			t.Errorf("start_view %q: view = %v, want %v", v, m.view, want)
		}
	}
}

func TestStartViewTabCyclesFromTree(t *testing.T) {
	m := newModelWith(t, sampleBoard(), 100, 30, startViewOpts("tree"))
	press(t, m, "tab")
	if m.view != viewActivity {
		t.Fatalf("after tab: %v, want Activity", m.view)
	}
	press(t, m, "shift+tab", "shift+tab")
	if m.view != viewBoard {
		t.Fatalf("after shift+tab from Tree: %v, want Board", m.view)
	}
}

func TestPendingSelectionOnStartView(t *testing.T) {
	m := newModelWith(t, sampleBoard(), 100, 30, startViewOpts("tree"))
	m.pendingSel = "KB-4"
	send(t, m, m.load()())
	if got := m.tree.selectedID(m); got != "KB-4" {
		t.Fatalf("tree selection = %q, want KB-4", got)
	}
	m = newModelWith(t, sampleBoard(), 100, 30, startViewOpts("activity"))
	m.pendingSel = "KB-4"
	send(t, m, m.load()())
	if m.pendingSel != "" {
		t.Fatalf("pendingSel not consumed")
	}
}
