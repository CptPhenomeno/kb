package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

// unsyncedBoard returns a board where the story KB-1 waits in review for its
// done task KB-2: with auto_move_to_done = false only kb sync takes it to done.
func unsyncedBoard(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	setProjectAutoMoveToDone(t, e, "auto_move_to_done = false")
	storyWithTask(e)
	e.ok("move", "KB-2", "doing")
	e.ok("move", "KB-2", "review")
	e.ok("move", "KB-2", "done")
	return e
}

func TestE2ESyncPrintsOneLinePerMove(t *testing.T) {
	e := unsyncedBoard(t)
	if got := e.ok("sync"); got != "KB-1 review → done\n" {
		t.Fatalf("sync = %q", got)
	}
	if got := e.jsonOf("show", "KB-1")["status"]; got != "done" {
		t.Fatalf("story status = %v", got)
	}
}

func TestE2ESyncAcceptsARefAndScopesToIt(t *testing.T) {
	e := unsyncedBoard(t)
	e.ok("edit", "KB-2", "--ref", "validate")
	if got := e.ok("sync", "validate"); got != "KB-1 review → done\n" {
		t.Fatalf("sync by ref = %q", got)
	}
}

func TestE2ESyncPrintsNothingToSyncOnAnAlignedBoard(t *testing.T) {
	e := newEnv(t)
	storyWithTask(e)
	if got := e.ok("sync"); got != "nothing to sync\n" {
		t.Fatalf("sync = %q", got)
	}
}

func TestE2ESyncJSONHasDryRunAndMoves(t *testing.T) {
	e := unsyncedBoard(t)
	v := e.jsonOf("sync")
	if v["dry_run"] != false {
		t.Fatalf("json = %#v", v)
	}
	moves, ok := v["moves"].([]any)
	if !ok || len(moves) != 1 {
		t.Fatalf("moves = %#v", v["moves"])
	}
	m := moves[0].(map[string]any)
	if m["id"] != "KB-1" || m["from"] != "review" || m["to"] != "done" {
		t.Fatalf("move = %#v", m)
	}
}

func TestE2ESyncJSONMovesIsAnEmptyArrayWhenNothingMoves(t *testing.T) {
	e := newEnv(t)
	storyWithTask(e)
	out := e.ok("--json", "sync")
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &raw); err != nil {
		t.Fatal(err)
	}
	if string(raw["moves"]) != "[]" || string(raw["dry_run"]) != "false" {
		t.Fatalf("json = %s", out)
	}
}

func TestE2ESyncDryRunLeavesTheBoardUnchanged(t *testing.T) {
	e := unsyncedBoard(t)
	if got := e.ok("sync", "--dry-run"); got != "KB-1 review → done\n" {
		t.Fatalf("dry run = %q", got)
	}
	if got := e.jsonOf("show", "KB-1")["status"]; got != "review" {
		t.Fatalf("story status = %v, dry run must not write", got)
	}
	if v := e.jsonOf("sync", "--dry-run"); v["dry_run"] != true {
		t.Fatalf("json = %#v", v)
	}
	if got := e.ok("sync"); got != "KB-1 review → done\n" {
		t.Fatalf("real sync after dry run = %q", got)
	}
}

func TestE2ESyncUnknownIDExitsTwo(t *testing.T) {
	e := newEnv(t)
	e.fail(2, "sync", "KB-99")
}

func TestE2ESyncRejectsIfVersion(t *testing.T) {
	e := newEnv(t)
	_, errOut := e.fail(1, "sync", "--if-version", "1")
	if !strings.Contains(errOut, "if-version") {
		t.Fatalf("stderr = %q", errOut)
	}
}

func TestE2ESyncQuietPrintsTheMovedIDs(t *testing.T) {
	e := unsyncedBoard(t)
	if got := e.ok("-q", "sync"); got != "KB-1\n" {
		t.Fatalf("sync -q = %q", got)
	}
	if got := e.ok("-q", "sync"); got != "" {
		t.Fatalf("sync -q with nothing to move = %q", got)
	}
}
