package export

import (
	"encoding/csv"
	"strings"
	"testing"
	"unicode"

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
	out := CSV(snap, items, Options{})
	rows, err := csv.NewReader(strings.NewReader(out)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || strings.Join(rows[0], "|") != "Issue Id|Issue Type|Summary|Status|Priority|Parent Id|Story Points|Description" {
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
	rows, err := csv.NewReader(strings.NewReader(CSV(snap, cards, Options{}))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, r := range rows[1:] {
		got[r[0]] = r[1] + "/" + r[5]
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

// table exports cards and returns the header and the rows by Issue Id.
func table(t *testing.T, snap *core.Snapshot, cards []*core.Item) ([]string, map[string][]string) {
	t.Helper()
	rows, err := csv.NewReader(strings.NewReader(CSV(snap, cards, Options{}))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	by := map[string][]string{}
	for _, r := range rows[1:] {
		by[r[0]] = r
	}
	return rows[0], by
}

// cols returns the values of every column called name, in order.
func cols(header, row []string, name string) []string {
	var out []string
	for i, h := range header {
		if h == name {
			out = append(out, row[i])
		}
	}
	return out
}

func TestCSVStatusAndPriorityUseBoardLabels(t *testing.T) {
	items := []*core.Item{{ID: "A", Type: core.TypeTask, Status: core.StatusDoing, Priority: core.PriorityHigh, Title: "a"}}
	h, rows := table(t, core.NewSnapshot(items, nil), items)
	if g := cols(h, rows["A"], "Status"); len(g) != 1 || g[0] != "In progress" {
		t.Fatalf("status = %q", g)
	}
	if g := cols(h, rows["A"], "Priority"); len(g) != 1 || g[0] != "High" {
		t.Fatalf("priority = %q", g)
	}
}

func TestCSVStoryPointsAreOnlyTheCardsOwn(t *testing.T) {
	items := []*core.Item{
		{ID: "S", Type: core.TypeStory, Title: "s"},
		{ID: "T1", Type: core.TypeTask, Title: "t1", Parent: "S", Points: 3},
		{ID: "T2", Type: core.TypeTask, Title: "t2"},
	}
	h, rows := table(t, core.NewSnapshot(items, nil), items)
	if g := cols(h, rows["S"], "Story Points"); len(g) != 1 || g[0] != "" {
		t.Fatalf("story = %q", g)
	}
	if g := cols(h, rows["T2"], "Story Points"); len(g) != 1 || g[0] != "" {
		t.Fatalf("task = %q", g)
	}
	if g := cols(h, rows["T1"], "Story Points"); len(g) != 1 || g[0] != "3" {
		t.Fatalf("pointed task = %q", g)
	}
}

func TestCSVLabelsRepeatAsManyTimesAsTheRichestRow(t *testing.T) {
	items := []*core.Item{
		{ID: "A", Type: core.TypeTask, Title: "a", Tags: []string{"front end", "api"}},
		{ID: "B", Type: core.TypeTask, Title: "b", Tags: []string{"api"}},
	}
	h, rows := table(t, core.NewSnapshot(items, nil), items)
	if g := cols(h, rows["A"], "Labels"); strings.Join(g, "|") != "front-end|api" {
		t.Fatalf("A = %q", g)
	}
	if g := cols(h, rows["B"], "Labels"); strings.Join(g, "|") != "api|" {
		t.Fatalf("B = %q", g)
	}
}

func TestCSVBlocksRepeatsOnePerBlockedCard(t *testing.T) {
	items := []*core.Item{
		{ID: "A", Type: core.TypeTask, Title: "a"},
		{ID: "B", Type: core.TypeTask, Title: "b"},
		{ID: "C", Type: core.TypeTask, Title: "c"},
	}
	rels := []core.Relation{{From: "A", To: "B", Kind: core.RelBlocks}, {From: "A", To: "C", Kind: core.RelBlocks}}
	h, rows := table(t, core.NewSnapshot(items, rels), items)
	if g := cols(h, rows["A"], "Link Blocks"); strings.Join(g, "|") != "B|C" {
		t.Fatalf("A = %q", g)
	}
	if g := cols(h, rows["B"], "Link Blocks"); strings.Join(g, "|") != "|" {
		t.Fatalf("B = %q", g)
	}
}

func TestCSVBugRelatesToItsStory(t *testing.T) {
	items := []*core.Item{
		{ID: "S", Type: core.TypeStory, Title: "s"},
		{ID: "B", Type: core.TypeBug, Title: "b", Parent: "S"},
	}
	snap := core.NewSnapshot(items, nil)
	h, rows := table(t, snap, items)
	if g := cols(h, rows["B"], "Link Relates"); len(g) != 1 || g[0] != "S" {
		t.Fatalf("bug = %q", g)
	}
	if g := cols(h, rows["S"], "Link Relates"); len(g) != 1 || g[0] != "" {
		t.Fatalf("story = %q", g)
	}
	h, rows = table(t, snap, items[1:])
	if g := cols(h, rows["B"], "Link Relates"); len(g) != 0 {
		t.Fatalf("story outside the export: %q", g)
	}
}

func TestCSVLinksOutsideTheExportAreOmitted(t *testing.T) {
	items := []*core.Item{
		{ID: "A", Type: core.TypeTask, Status: core.StatusTodo, Title: "a"},
		{ID: "B", Type: core.TypeTask, Status: core.StatusDone, Title: "b"},
	}
	snap := core.NewSnapshot(items, []core.Relation{{From: "A", To: "B", Kind: core.RelBlocks}})
	h, rows := table(t, snap, items[:1])
	if g := cols(h, rows["A"], "Link Blocks"); len(g) != 0 {
		t.Fatalf("blocks = %q", g)
	}
}

// description returns the Description cell of the card with the given ID.
func description(t *testing.T, items []*core.Item, id string, lang string) string {
	t.Helper()
	snap := core.NewSnapshot(items, nil)
	rows, err := csv.NewReader(strings.NewReader(CSV(snap, items, Options{Language: lang}))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	col := -1
	for i, h := range rows[0] {
		if h == "Description" {
			col = i
		}
	}
	if col < 0 {
		t.Fatalf("no Description column: %q", rows[0])
	}
	for _, r := range rows[1:] {
		if r[0] == id {
			return r[col]
		}
	}
	t.Fatalf("no row for %s", id)
	return ""
}

func TestDescriptionListsDoneAndTodoCriteria(t *testing.T) {
	items := []*core.Item{{ID: "S", Type: core.TypeStory, Title: "S", Description: "Text *as is*",
		Acceptance: []core.Criterion{{Text: "one", Done: true}, {Text: "two"}}}}
	want := "Text *as is*\n\nh3. Criteri di accettazione\n* (/) one\n* (x) two"
	if got := description(t, items, "S", "it"); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestDescriptionListsTestsWithState(t *testing.T) {
	items := []*core.Item{{ID: "T", Type: core.TypeTask, Title: "T",
		Tests: []core.Test{{Name: "rejects", State: core.TestFailing}, {Name: "ok", State: core.TestPassing}, {Name: "later"}}}}
	want := "h3. Test\n* rejects: failing\n* ok: passing\n* later: pending"
	if got := description(t, items, "T", "it"); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestDescriptionOfSubTaskListsItsSubtasks(t *testing.T) {
	items := []*core.Item{
		{ID: "S", Type: core.TypeStory, Title: "S"},
		{ID: "T", Type: core.TypeTask, Title: "T", Parent: "S"},
		{ID: "A", Type: core.TypeSubtask, Title: "First", Parent: "T", Status: core.StatusDone},
		{ID: "B", Type: core.TypeSubtask, Title: "Second", Parent: "T", Status: core.StatusTodo},
	}
	want := "h3. Subtask\n* First: " + core.StatusDone.Label() + "\n* Second: " + core.StatusTodo.Label()
	if got := description(t, items, "T", "it"); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestDescriptionOfStorylessTaskListsItsSubtasks(t *testing.T) {
	items := []*core.Item{
		{ID: "T", Type: core.TypeTask, Title: "T"},
		{ID: "A", Type: core.TypeSubtask, Title: "First", Parent: "T"},
	}
	if got := description(t, items, "T", "it"); !strings.Contains(got, "h3. Subtask\n* First: ") {
		t.Fatalf("got %q", got)
	}
}

func TestDescriptionListsSpecAndLinks(t *testing.T) {
	items := []*core.Item{{ID: "T", Type: core.TypeTask, Title: "T", Spec: "SPEC.md", Links: []string{"https://x.y"}}}
	want := "h3. Riferimenti\n* SPEC.md\n* https://x.y"
	if got := description(t, items, "T", "it"); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestDescriptionWithoutSectionsIsTheCardText(t *testing.T) {
	items := []*core.Item{{ID: "T", Type: core.TypeTask, Title: "T", Description: "Just text"}}
	if got := description(t, items, "T", "it"); got != "Just text" {
		t.Fatalf("got %q", got)
	}
}

func TestDescriptionHeadingsFollowTheLanguage(t *testing.T) {
	items := []*core.Item{
		{ID: "T", Type: core.TypeTask, Title: "T", Spec: "s", Acceptance: []core.Criterion{{Text: "c"}},
			Tests: []core.Test{{Name: "t"}}},
		{ID: "A", Type: core.TypeSubtask, Title: "A", Parent: "T"},
	}
	got := description(t, items, "T", "en")
	for _, h := range []string{"h3. Acceptance criteria", "h3. Tests", "h3. Subtasks", "h3. References"} {
		if !strings.Contains(got, h) {
			t.Fatalf("missing %q in %q", h, got)
		}
	}
}

func TestCSVHeadersHaveNoPunctuation(t *testing.T) {
	items := []*core.Item{
		{ID: "S", Type: core.TypeStory, Title: "s", Tags: []string{"x"}},
		{ID: "B", Type: core.TypeBug, Title: "b", Parent: "S"},
		{ID: "A", Type: core.TypeTask, Title: "a"},
	}
	rels := []core.Relation{{From: "A", To: "B", Kind: core.RelBlocks}}
	h, _ := table(t, core.NewSnapshot(items, rels), items)
	seen := map[string]bool{}
	for _, name := range h {
		seen[name] = true
		for _, r := range name {
			if !unicode.IsLetter(r) && r != ' ' {
				t.Fatalf("header %q has punctuation", name)
			}
		}
	}
	if !seen["Link Blocks"] || !seen["Link Relates"] {
		t.Fatalf("header = %q", h)
	}
}

// ids returns the Issue Id column in file order.
func ids(t *testing.T, snap *core.Snapshot, cards []*core.Item) []string {
	t.Helper()
	rows, err := csv.NewReader(strings.NewReader(CSV(snap, cards, Options{}))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range rows[1:] {
		out = append(out, r[0])
	}
	return out
}

func TestCSVParentRowPrecedesItsChildren(t *testing.T) {
	// T was reparented under S, which comes later on the board.
	items := []*core.Item{
		{ID: "X", Type: core.TypeTask, Title: "x"},
		{ID: "T", Type: core.TypeTask, Title: "t", Parent: "S"},
		{ID: "Y", Type: core.TypeTask, Title: "y"},
		{ID: "S", Type: core.TypeStory, Title: "s"},
	}
	got := strings.Join(ids(t, core.NewSnapshot(items, nil), items), ",")
	if got != "X,S,T,Y" && got != "X,Y,S,T" {
		t.Fatalf("order = %s", got)
	}
}

func TestCSVKeepsBoardOrderWhenAlreadyHierarchical(t *testing.T) {
	items := []*core.Item{
		{ID: "Y", Type: core.TypeTask, Title: "y"},
		{ID: "S", Type: core.TypeStory, Title: "s"},
		{ID: "X", Type: core.TypeTask, Title: "x"},
		{ID: "T", Type: core.TypeTask, Title: "t", Parent: "S"},
	}
	got := strings.Join(ids(t, core.NewSnapshot(items, nil), items), ",")
	if got != "Y,S,X,T" {
		t.Fatalf("order = %s", got)
	}
}
