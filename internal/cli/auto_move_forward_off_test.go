package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// setProjectAutoMoveForward writes the project config of the test board.
func setProjectAutoMoveForward(t *testing.T, e *env, line string) {
	t.Helper()
	cfg := filepath.Join(e.dir, ".kanban", "config.toml")
	if err := os.WriteFile(cfg, []byte(line+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// setGlobalAutoMoveForward writes the user config under the temporary XDG dir.
func setGlobalAutoMoveForward(t *testing.T, line string) {
	t.Helper()
	global := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "kb", "config.toml")
	if err := os.MkdirAll(filepath.Dir(global), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(global, []byte(line+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// storyWithTask creates KB-1 (story) with the task KB-2 in todo.
func storyWithTask(e *env) {
	e.ok("add", "story", "Login")
	e.ok("add", "task", "Validate", "--parent", "KB-1", "--status", "todo")
}

func derivedOf(t *testing.T, v map[string]any) []any {
	t.Helper()
	d, ok := v["derived"].([]any)
	if !ok {
		t.Fatalf("derived = %#v, want a JSON array (never null)", v["derived"])
	}
	return d
}

func TestE2EMoveJSONHasEmptyDerivedWhenAutoMoveForwardIsOff(t *testing.T) {
	e := newEnv(t)
	setProjectAutoMoveForward(t, e, "auto_move_forward = false")
	storyWithTask(e)
	moved := e.jsonOf("move", "KB-2", "doing")
	if d := derivedOf(t, moved); len(d) != 0 {
		t.Fatalf("derived = %v, want empty", d)
	}
	if got := e.jsonOf("show", "KB-1")["status"]; got == "doing" {
		t.Fatalf("story status = %v, must not advance", got)
	}
}

func TestE2EMoveJSONListsTheRegressionWhenAutoMoveForwardIsOff(t *testing.T) {
	e := newEnv(t)
	storyWithTask(e)
	e.ok("move", "KB-2", "review") // advances the story while auto_move_forward is on
	if got := e.jsonOf("show", "KB-1")["status"]; got != "review" {
		t.Fatalf("setup: story status = %v, want review", got)
	}
	setProjectAutoMoveForward(t, e, "auto_move_forward = false")
	moved := e.jsonOf("move", "KB-2", "doing")
	d := derivedOf(t, moved)
	if len(d) != 1 {
		t.Fatalf("derived = %v, want the story regression", d)
	}
	m := d[0].(map[string]any)
	if m["id"] != "KB-1" || m["from"] != "review" || m["to"] != "doing" {
		t.Fatalf("derived[0] = %v", m)
	}
	if got := e.jsonOf("show", "KB-1")["status"]; got != "doing" {
		t.Fatalf("story status = %v, want doing", got)
	}
}

func TestE2EStoryStaysAfterAllTasksAreDoneWithProjectAutoMoveForwardFalse(t *testing.T) {
	e := newEnv(t)
	setProjectAutoMoveForward(t, e, "auto_move_forward = false")
	e.ok("add", "story", "Login", "--status", "doing")
	e.ok("add", "task", "A", "--parent", "KB-1", "--status", "todo")
	e.ok("add", "task", "B", "--parent", "KB-1", "--status", "todo")
	for _, id := range []string{"KB-2", "KB-3"} {
		for _, st := range []string{"doing", "review", "done"} {
			if d := derivedOf(t, e.jsonOf("move", id, st)); len(d) != 0 {
				t.Fatalf("move %s %s: derived = %v, want empty", id, st, d)
			}
		}
	}
	if got := e.jsonOf("show", "KB-1")["status"]; got != "doing" {
		t.Fatalf("story status = %v, want doing", got)
	}
}

func TestE2EGlobalAutoMoveForwardFalseStopsTheAdvanceWhenTheProjectIsSilent(t *testing.T) {
	e := newEnv(t)
	setGlobalAutoMoveForward(t, "auto_move_forward = false")
	storyWithTask(e)
	if d := derivedOf(t, e.jsonOf("move", "KB-2", "review")); len(d) != 0 {
		t.Fatalf("derived = %v, want empty", d)
	}
	if got := e.jsonOf("show", "KB-1")["status"]; got == "review" {
		t.Fatalf("story status = %v, must not advance", got)
	}
}

func TestE2EProjectAutoMoveForwardTrueOverridesGlobalFalse(t *testing.T) {
	e := newEnv(t)
	setGlobalAutoMoveForward(t, "auto_move_forward = false")
	setProjectAutoMoveForward(t, e, "auto_move_forward = true")
	storyWithTask(e)
	if d := derivedOf(t, e.jsonOf("move", "KB-2", "review")); len(d) != 1 {
		t.Fatalf("derived = %v, want the story advance", d)
	}
	if got := e.jsonOf("show", "KB-1")["status"]; got != "review" {
		t.Fatalf("story status = %v, want review", got)
	}
}
