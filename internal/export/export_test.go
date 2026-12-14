package export

import (
	"encoding/csv"
	"strings"
	"testing"

	"github.com/CptPhenomeno/kb/internal/core"
)

func sample() (*core.Snapshot, []*core.Item) {
	items := []*core.Item{
		{ID: "KB-1", Type: core.TypeEpic, Status: core.StatusTodo, Title: "Plain"},
		{ID: "KB-2", Type: core.TypeTask, Status: core.StatusDoing, Title: "Needs, \"quotes\"\nand a newline", Parent: "KB-1"},
	}
	return core.NewSnapshot(items, nil), items
}

func TestCSVRoundTripsThroughRFC4180Reader(t *testing.T) {
	snap, items := sample()
	out := CSV(snap, items)
	rows, err := csv.NewReader(strings.NewReader(out)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || strings.Join(rows[0], "|") != "Issue Id|Issue Type|Summary|Status|Parent Id" {
		t.Fatalf("rows = %q", rows)
	}
	if rows[2][2] != "Needs, \"quotes\"\nand a newline" || rows[2][0] != "KB-2" {
		t.Fatalf("row = %q", rows[2])
	}
	if !strings.Contains(out, "\"Needs, \"\"quotes\"\"\r\nand a newline\"") {
		t.Fatalf("not quoted: %q", out)
	}
}

func TestMarkdownOfASubsetRootsAtTheTopmostSelectedCard(t *testing.T) {
	snap, items := sample()
	out := Markdown(snap, items[1:])
	if !strings.Contains(out, "\n- **KB-2**") || strings.Contains(out, "KB-1") {
		t.Fatalf("out:\n%s", out)
	}
}

func hierarchy() (*core.Snapshot, []*core.Item) {
	items := []*core.Item{
		{ID: "E", Type: core.TypeEpic, Title: "Epic"},
		{ID: "S", Type: core.TypeStory, Title: "Story", Parent: "E"},
		{ID: "T", Type: core.TypeTask, Title: "Task", Parent: "S"},
		{ID: "TS1", Type: core.TypeSubtask, Title: "Task sub 1", Parent: "T"},
		{ID: "TS2", Type: core.TypeSubtask, Title: "Task sub 2", Parent: "T"},
		{ID: "B", Type: core.TypeBug, Title: "Bug", Parent: "S"},
		{ID: "BS", Type: core.TypeSubtask, Title: "Bug sub", Parent: "B"},
		{ID: "LT", Type: core.TypeTask, Title: "Lone task"},
		{ID: "S2", Type: core.TypeStory, Title: "Epicless story"},
		{ID: "B2", Type: core.TypeBug, Title: "Epicless bug", Parent: "S2"},
	}
	return core.NewSnapshot(items, nil), items
}

// placement returns "Issue Type/Parent Id" by card ID.
func placement(t *testing.T, snap *core.Snapshot, cards []*core.Item) map[string]string {
	t.Helper()
	rows, err := csv.NewReader(strings.NewReader(CSV(snap, cards))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, r := range rows[1:] {
		got[r[0]] = r[1] + "/" + r[4]
	}
	return got
}

func TestCSVFollowsTheThreeLevelJiraHierarchy(t *testing.T) {
	snap, items := hierarchy()
	got := placement(t, snap, items)
	want := map[string]string{
		"E": "Epic/", "S": "Story/E", "T": "Sub-task/S", "B": "Bug/E",
		"BS": "Sub-task/B", "LT": "Task/", "S2": "Story/", "B2": "Bug/",
	}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("%s = %q, want %q", id, got[id], w)
		}
	}
}

func TestCSVParentsOutsideTheExportAreOmitted(t *testing.T) {
	snap, _ := hierarchy()
	got := placement(t, snap, snap.Subtrees("S"))
	if got["S"] != "Story/" || got["T"] != "Sub-task/S" {
		t.Fatalf("got %v", got)
	}
	got = placement(t, snap, []*core.Item{snap.Get("T")})
	if len(got) != 1 || got["T"] != "Task/" {
		t.Fatalf("got %v", got)
	}
	got = placement(t, snap, []*core.Item{snap.Get("B")})
	if got["B"] != "Bug/" {
		t.Fatalf("got %v", got)
	}
	got = placement(t, snap, []*core.Item{snap.Get("BS")})
	if got["BS"] != "Task/" {
		t.Fatalf("got %v", got)
	}
	if got = placement(t, snap, []*core.Item{snap.Get("TS1")}); len(got) != 0 {
		t.Fatalf("lone task subtask: %v", got)
	}
}

func TestCSVNeverWritesAParentlessSubTask(t *testing.T) {
	snap, items := hierarchy()
	for _, cards := range [][]*core.Item{items, {snap.Get("BS")}, {snap.Get("T")}, snap.Subtrees("S"), snap.Subtrees("B")} {
		for id, p := range placement(t, snap, cards) {
			if strings.HasPrefix(p, "Sub-task/") && p == "Sub-task/" {
				t.Errorf("%s is a Sub-task without a parent", id)
			}
		}
	}
}
