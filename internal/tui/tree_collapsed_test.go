package tui

import (
	"strings"
	"testing"

	"github.com/CptPhenomeno/kb/internal/core"
)

func treeCollapsedOpts(v string) func(*Options) {
	return func(o *Options) {
		o.TUI = map[string]TUIPref{"tui.tree_collapsed": {Value: v, Source: "project"}}
	}
}

func collapsedTreeModel(t *testing.T, mode string) *Model {
	t.Helper()
	m := newModelWith(t, doneBoard(), 160, 48, treeCollapsedOpts(mode))
	press(t, m, "tab")
	return m
}

func TestTreeCollapsedDoneClosesOnlyDoneBranches(t *testing.T) {
	m := collapsedTreeModel(t, "done")
	got := rowIDs(m)
	if strings.Contains(got, "KB-21") || !strings.Contains(got, "KB-1 KB-2 KB-3") {
		t.Fatalf("rows = %s", got)
	}
}

func TestTreeCollapsedUnknownMeansDone(t *testing.T) {
	m := collapsedTreeModel(t, "bogus")
	if got := rowIDs(m); strings.Contains(got, "KB-21") || !strings.Contains(got, "KB-1 KB-2 KB-3") {
		t.Fatalf("rows = %s", got)
	}
}

func TestTreeCollapsedNoneOpensEverything(t *testing.T) {
	m := collapsedTreeModel(t, "none")
	if got := rowIDs(m); !strings.Contains(got, "KB-21 KB-22") || len(m.tree.collapsed) != 0 {
		t.Fatalf("rows = %s, collapsed = %v", got, m.tree.collapsed)
	}
}

func assertOnlyTopLevel(t *testing.T, m *Model) {
	t.Helper()
	rows := m.tree.rows(m)
	if len(rows) == 0 {
		t.Fatal("no rows")
	}
	for _, r := range rows {
		if r.depth != 0 {
			t.Fatalf("row %s at depth %d, want top level only: %s", r.it.ID, r.depth, rowIDs(m))
		}
	}
}

func TestTreeCollapsedAllShowsTopLevelOnly(t *testing.T) {
	assertOnlyTopLevel(t, collapsedTreeModel(t, "all"))
}

func TestTreeCollapsedAllWhenOpeningOnBoard(t *testing.T) {
	m := newModelWith(t, doneBoard(), 160, 48, treeCollapsedOpts("all"))
	if m.view != viewBoard {
		t.Fatalf("view = %v, want Board", m.view)
	}
	press(t, m, "tab")
	assertOnlyTopLevel(t, m)
}

func TestTreeCollapsedNoneKeepsHandClosedBranchOnRefresh(t *testing.T) {
	m := collapsedTreeModel(t, "none")
	for i, r := range m.tree.rows(m) {
		if r.it.ID == "KB-20" {
			m.tree.cursor = i
		}
	}
	press(t, m, "left")
	if strings.Contains(rowIDs(m), "KB-21") {
		t.Fatalf("left did not close KB-20: %s", rowIDs(m))
	}
	refreshTree(t, m)
	if strings.Contains(rowIDs(m), "KB-21") {
		t.Fatalf("refresh reopened the branch: %s", rowIDs(m))
	}
}

func TestTreeCollapsedDoneItemBecomingDoneStaysOpen(t *testing.T) {
	m := collapsedTreeModel(t, "done")
	be := m.be.(*fakeBackend)
	var items []*core.Item
	for _, it := range be.snap.Items() {
		c := *it
		if c.ID == "KB-6" || c.ID == "KB-7" || c.ID == "KB-8" {
			c.Status = core.StatusDone
		}
		items = append(items, &c)
	}
	be.snap = core.NewSnapshot(items, nil)
	refreshTree(t, m)
	if got := rowIDs(m); !strings.Contains(got, "KB-6 KB-7 KB-8") {
		t.Fatalf("rows = %s", got)
	}
}
