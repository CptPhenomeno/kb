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
	_, items := sample()
	out := CSV(items)
	rows, err := csv.NewReader(strings.NewReader(out)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || strings.Join(rows[0], "|") != "Issue Id|Issue Type|Summary|Status" {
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
