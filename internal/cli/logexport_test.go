package cli

import (
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLogJSONLines(t *testing.T) {
	e := sampleBoard(t)
	out := e.ok("--json", "log", "KB-3")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 7 {
		t.Fatalf("got %d lines, want 7 events of KB-3:\n%s", len(lines), out)
	}
	for _, l := range lines {
		var ev map[string]any
		if err := json.Unmarshal([]byte(l), &ev); err != nil {
			t.Fatalf("line is not a JSON object: %q", l)
		}
		if ev["item"] != "KB-3" {
			t.Fatalf("event of another item: %v", ev)
		}
	}
}

func TestLogText(t *testing.T) {
	e := sampleBoard(t)
	out := e.ok("log", "--limit", "2")
	want := "2026-11-09 14:02  agent-auth  KB-3  test \"rejects expired token\" → failing\n" +
		"2026-11-09 14:02  agent-auth  KB-3  note: validation moved into the middleware\n"
	if out != want {
		t.Fatalf("log =\n%s\nwant\n%s", out, want)
	}
	if got := e.ok("--quiet", "log", "--since", "1m"); strings.Count(got, "\n") != 3 {
		t.Fatalf("log --since 1m:\n%s", got)
	}
	if got := e.ok("--quiet", "log", "--since", "2026-11-09T14:01:00Z"); strings.Count(got, "\n") != 3 {
		t.Fatalf("log --since <time>:\n%s", got)
	}
	e.fail(1, "log", "--since", "yesterday")
}

func TestExportGolden(t *testing.T) {
	e := sampleBoard(t)
	e.ok("add", "bug", "CORS headers missing on 404", "--status", "todo")
	out := e.ok("export")
	if !strings.Contains(out, "board.md") {
		t.Fatalf("export output = %q", out)
	}
	body, err := os.ReadFile(filepath.Join(e.dir, ".kanban", "board.md"))
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "export_md", string(body))
	if stdout := e.ok("export", "--out", "-"); stdout != string(body) {
		t.Fatal("export --out - differs from the file")
	}
}

func TestExportCSVStdoutHasHeaderAndOneRowPerCard(t *testing.T) {
	e := sampleBoard(t)
	rows, err := csv.NewReader(strings.NewReader(e.ok("export", "--csv"))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	n := len(e.jsonList(t))
	if len(rows) != n+1 || rows[0][0] != "Issue Id" {
		t.Fatalf("rows = %d, cards = %d", len(rows), n)
	}
}

func TestExportCSVQuotesAwkwardTitles(t *testing.T) {
	e := newEnv(t)
	e.ok("add", "task", "a, \"b\"\nc")
	rows, err := csv.NewReader(strings.NewReader(e.ok("export", "--csv", "--out", "-"))).ReadAll()
	if err != nil || len(rows) != 2 || rows[1][2] != "a, \"b\"\nc" {
		t.Fatalf("rows = %q err = %v", rows, err)
	}
}

func TestExportCSVToFileReportsThePath(t *testing.T) {
	e := sampleBoard(t)
	path := filepath.Join(e.dir, "board.csv")
	out := e.ok("export", "--csv", "--out", path)
	if !strings.Contains(out, path) {
		t.Fatalf("output = %q", out)
	}
	body, err := os.ReadFile(path)
	if err != nil || !strings.HasPrefix(string(body), "Issue Id,") {
		t.Fatalf("file = %q err = %v", body, err)
	}
}

func TestExportMdAndCsvAreMutuallyExclusive(t *testing.T) {
	e := sampleBoard(t)
	e.fail(1, "export", "--md", "--csv")
}

func TestExportMdFlagWritesTheSameBoardFile(t *testing.T) {
	e := sampleBoard(t)
	e.ok("add", "bug", "CORS headers missing on 404", "--status", "todo")
	path := filepath.Join(e.dir, ".kanban", "board.md")
	e.ok("export")
	first, _ := os.ReadFile(path)
	golden(t, "export_md", string(first))
	os.Remove(path)
	e.ok("export", "--md")
	second, _ := os.ReadFile(path)
	if string(first) != string(second) {
		t.Fatal("export --md differs from export")
	}
}

func TestExportShowsTags(t *testing.T) {
	e := sampleBoard(t)
	e.ok("edit", "KB-3", "--tag", "api", "--tag", "Auth")
	out := e.ok("export", "--out", "-")
	if !strings.Contains(out, "tests 0/2, tags: api, Auth") {
		t.Fatalf("export:\n%s", out)
	}
}

func TestExportDeterministic(t *testing.T) {
	e := sampleBoard(t)
	first := e.ok("export", "--out", "-")
	e.now = e.now.Add(48 * time.Hour)
	if second := e.ok("export", "--out", "-"); second != first {
		t.Fatal("export changed without board changes")
	}
}

func TestGuideMentionsAllAgentCommands(t *testing.T) {
	e := newEnv(t)
	out := e.ok("guide")
	for _, want := range []string{"KB_ACTOR", "kb next --claim", "kb phase", "kb test", "kb accept",
		"kb note", "kb move", "kb release", "kb touch", "kb import", "--json", "exit code",
		"description", "Done when"} {
		if !strings.Contains(out, want) {
			t.Errorf("guide does not mention %q", want)
		}
	}
	for code := 0; code <= 5; code++ {
		if !strings.Contains(out, "- "+string(rune('0'+code))+" ") {
			t.Errorf("guide does not explain exit code %d", code)
		}
	}
}

func TestLogShowsCriterionEditsAndRemovals(t *testing.T) {
	e := newEnv(t)
	e.ok("add", "task", "t", "--accept", "old", "--accept", "extra")
	e.ok("accept", "KB-1", "edit", "1", "new text")
	e.ok("accept", "KB-1", "rm", "2")
	out := e.ok("log", "KB-1")
	for _, want := range []string{
		`criterion edited: "old" → "new text"`,
		`criterion removed: "extra"`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("log lacks %q:\n%s", want, out)
		}
	}
}

func (e *env) jsonList(t *testing.T) []any {
	t.Helper()
	var out []any
	if err := json.Unmarshal([]byte(e.ok("--json", "list")), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func exportedIDs(t *testing.T, out string) []string {
	rows, err := csv.NewReader(strings.NewReader(out)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, r := range rows[1:] {
		ids = append(ids, r[0])
	}
	return ids
}

func TestExportWithIDsKeepsOnlyTheirSubtrees(t *testing.T) {
	e := sampleBoard(t)
	e.ok("add", "epic", "Billing")
	e.ok("add", "epic", "Search")
	got := exportedIDs(t, e.ok("export", "KB-1", "KB-6", "--csv"))
	if strings.Join(got, ",") != "KB-1,KB-2,KB-3,KB-4,KB-6" {
		t.Fatalf("ids = %v", got)
	}
}

func TestExportWithOverlappingIDsListsEachCardOnce(t *testing.T) {
	e := sampleBoard(t)
	got := exportedIDs(t, e.ok("export", "KB-2", "KB-1", "--csv"))
	if strings.Join(got, ",") != "KB-1,KB-2,KB-3,KB-4" {
		t.Fatalf("ids = %v", got)
	}
}

func TestExportWithARefWritesOnlyThatSubtree(t *testing.T) {
	e := sampleBoard(t)
	e.ok("add", "story", "Sessions", "--parent", "KB-1")
	e.ok("export", "KB-2")
	body, err := os.ReadFile(filepath.Join(e.dir, ".kanban", "board.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"KB-2", "KB-3", "KB-4"} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("missing %s:\n%s", want, body)
		}
	}
	for _, not := range []string{"KB-1 ", "KB-5"} {
		if strings.Contains(string(body), not) {
			t.Fatalf("unexpected %q:\n%s", not, body)
		}
	}
	e.ok("export", "auth", "--out", "-") // a ref is accepted
}

func TestExportWithAnUnknownIDFailsLikeShow(t *testing.T) {
	e := sampleBoard(t)
	_, showErr := e.fail(2, "show", "KB-999")
	_, exportErr := e.fail(2, "export", "KB-999")
	if exportErr != showErr {
		t.Fatalf("export: %q, show: %q", exportErr, showErr)
	}
}

func TestExportMdColumnsListOnlyTheExportedCards(t *testing.T) {
	e := sampleBoard(t)
	out := e.ok("export", "KB-3", "--out", "-")
	cols := out[strings.Index(out, "## Columns"):]
	if !strings.Contains(cols, "KB-3") || strings.Contains(cols, "KB-4") || strings.Contains(cols, "KB-1") {
		t.Fatalf("columns:\n%s", cols)
	}
}

func TestExportStatusDropsDoneCardsThatAreNotAncestors(t *testing.T) {
	e := sampleBoard(t)
	e.ok("add", "epic", "Billing", "--status", "done")
	got := exportedIDs(t, e.ok("export", "--csv", "--status", "backlog,todo,doing,review"))
	if strings.Join(got, ",") != "KB-1,KB-2,KB-3,KB-4" {
		t.Fatalf("ids = %v", got)
	}
}

func TestExportStatusPipeEqualsRepeatedFlag(t *testing.T) {
	e := sampleBoard(t)
	a := e.ok("export", "--csv", "--status", "todo|doing")
	b := e.ok("export", "--csv", "--status", "todo", "--status", "doing")
	if a != b {
		t.Fatalf("pipe:\n%s\nrepeated:\n%s", a, b)
	}
}

func TestExportStatusUnknownIsAUsageError(t *testing.T) {
	e := sampleBoard(t)
	_, errOut := e.fail(1, "export", "--csv", "--status", "todo,chiuso")
	if !strings.Contains(errOut, "chiuso") || !strings.Contains(errOut, "backlog, todo, doing, review, done") {
		t.Fatalf("stderr: %s", errOut)
	}
}

func TestExportStatusKeepsAncestorsWithTheirStatus(t *testing.T) {
	e := sampleBoard(t)
	rows := e.ok("export", "--csv", "--status", "todo")
	if got := exportedIDs(t, rows); strings.Join(got, ",") != "KB-1,KB-2,KB-4" {
		t.Fatalf("ids = %v\n%s", got, rows)
	}
}

func TestExportStatusWithIDDoesNotClimbAboveIt(t *testing.T) {
	e := sampleBoard(t)
	got := exportedIDs(t, e.ok("export", "KB-2", "--csv", "--status", "todo"))
	if strings.Join(got, ",") != "KB-2,KB-4" {
		t.Fatalf("ids = %v", got)
	}
}

func TestExportMdStatusShowsOnlyMatchingCardsAndAncestors(t *testing.T) {
	e := sampleBoard(t)
	out := e.ok("export", "--status", "todo", "--out", "-")
	if strings.Contains(out, "KB-3") || !strings.Contains(out, "KB-4") || !strings.Contains(out, "KB-1") {
		t.Fatalf("md:\n%s", out)
	}
}

func TestExportStatusEmptyListIsAUsageError(t *testing.T) {
	e := sampleBoard(t)
	for _, v := range []string{"", ",", " | "} {
		_, errOut := e.fail(1, "export", "--csv", "--status", v)
		if !strings.Contains(errOut, "at least one status") {
			t.Fatalf("%q: stderr: %s", v, errOut)
		}
	}
}

func TestExportCSVParentIdWhenTheParentIsOutside(t *testing.T) {
	e := sampleBoard(t)
	e.ok("add", "epic", "Billing")
	e.ok("add", "story", "Invoices", "--parent", "KB-5")
	e.ok("add", "task", "Render", "--parent", "KB-6")
	e.ok("add", "subtask", "Margins", "--parent", "KB-7")
	cell := func(args ...string) [][]string {
		rows, err := csv.NewReader(strings.NewReader(e.ok(args...))).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	if r := cell("export", "KB-6", "--csv"); r[1][0] != "KB-6" || r[1][1] != "Story" || r[1][5] != "" || r[2][1] != "Sub-task" || r[2][5] != "KB-6" {
		t.Fatalf("story export: %q", r)
	}
	if r := cell("export", "KB-7", "--csv"); len(r) != 2 || r[1][1] != "Task" || r[1][5] != "" {
		t.Fatalf("task export: %q", r)
	}
	if r := cell("export", "KB-8", "--csv"); len(r) != 1 {
		t.Fatalf("subtask export: %q", r)
	}
}
