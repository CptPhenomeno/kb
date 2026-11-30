package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func projectConfigPath(e *env) string { return filepath.Join(e.dir, ".kanban", "config.toml") }

func globalConfigPath() string {
	return filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "kb", "config.toml")
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// noBoard returns an env whose working directory has no board.
func noBoard(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	e.dir = t.TempDir()
	delete(e.vars, "KB_DIR")
	return e
}

func TestE2EConfigPrintsValueAndSourceForEachLevel(t *testing.T) {
	e := newEnv(t)
	if got := e.ok("config"); got != "auto_move_forward = true (default)\n" {
		t.Fatalf("default: %q", got)
	}
	setGlobalAutoMoveForward(t, "auto_move_forward = false")
	if got := e.ok("config"); got != "auto_move_forward = false (global)\n" {
		t.Fatalf("global: %q", got)
	}
	setProjectAutoMoveForward(t, e, "auto_move_forward = true")
	if got := e.ok("config"); got != "auto_move_forward = true (project)\n" {
		t.Fatalf("project: %q", got)
	}
}

func TestE2EConfigJSONHasValueAndSource(t *testing.T) {
	e := newEnv(t)
	setProjectAutoMoveForward(t, e, "auto_move_forward = false")
	v := e.jsonOf("config")
	got, ok := v["auto_move_forward"].(map[string]any)
	if !ok || got["value"] != false || got["source"] != "project" {
		t.Fatalf("json = %#v", v)
	}
}

func TestE2EConfigSetWritesTheProjectFile(t *testing.T) {
	e := newEnv(t)
	e.ok("config", "set", "auto_move_forward", "false")
	if got := e.ok("config"); got != "auto_move_forward = false (project)\n" {
		t.Fatalf("config: %q", got)
	}
	if !strings.Contains(readFile(t, projectConfigPath(e)), "auto_move_forward = false") {
		t.Fatal("project file lacks the line")
	}
	if _, err := os.Stat(globalConfigPath()); err == nil {
		t.Fatal("global file must not be written")
	}
}

func TestE2EConfigSetGlobalWritesTheGlobalFile(t *testing.T) {
	e := newEnv(t)
	e.ok("config", "set", "auto_move_forward", "false", "--global")
	if !strings.Contains(readFile(t, globalConfigPath()), "auto_move_forward = false") {
		t.Fatal("global file lacks the line")
	}
	if got := e.ok("config"); got != "auto_move_forward = false (global)\n" {
		t.Fatalf("config: %q", got)
	}
}

func TestE2EConfigUnsetLetsTheNextLevelDecide(t *testing.T) {
	e := newEnv(t)
	setGlobalAutoMoveForward(t, "auto_move_forward = false")
	e.ok("config", "set", "auto_move_forward", "true")
	e.ok("config", "unset", "auto_move_forward")
	if got := e.ok("config"); got != "auto_move_forward = false (global)\n" {
		t.Fatalf("after project unset: %q", got)
	}
	e.ok("config", "unset", "auto_move_forward", "--global")
	if got := e.ok("config"); got != "auto_move_forward = true (default)\n" {
		t.Fatalf("after global unset: %q", got)
	}
	e.ok("config", "unset", "auto_move_forward") // already absent: still fine
}

func TestE2EConfigUnknownKeyExitsOneListingAllowedKeys(t *testing.T) {
	e := newEnv(t)
	for _, a := range [][]string{{"set", "theme", "dark"}, {"unset", "theme"}} {
		_, errOut := e.fail(1, append([]string{"config"}, a...)...)
		if !strings.Contains(errOut, "auto_move_forward") {
			t.Fatalf("stderr does not list the allowed keys: %q", errOut)
		}
	}
}

func TestE2EConfigInvalidValueExitsOne(t *testing.T) {
	e := newEnv(t)
	_, errOut := e.fail(1, "config", "set", "auto_move_forward", "yes")
	if !strings.Contains(errOut, "true") || !strings.Contains(errOut, "false") {
		t.Fatalf("stderr: %q", errOut)
	}
	if _, err := os.Stat(globalConfigPath()); err == nil {
		t.Fatal("nothing must be written")
	}
}

func TestE2EConfigWithoutBoardAndWithoutGlobalExitsOneWithAHint(t *testing.T) {
	e := noBoard(t)
	for _, a := range [][]string{{"set", "auto_move_forward", "true"}, {"unset", "auto_move_forward"}} {
		_, errOut := e.fail(1, append([]string{"config"}, a...)...)
		if !strings.Contains(errOut, "kb init") || !strings.Contains(errOut, "--global") {
			t.Fatalf("stderr: %q", errOut)
		}
	}
}

func TestE2EConfigGlobalWorksOutsideABoard(t *testing.T) {
	e := noBoard(t)
	e.ok("config", "set", "auto_move_forward", "false", "--global")
	// reading also works: the project level is simply absent
	if got := e.ok("config"); got != "auto_move_forward = false (global)\n" {
		t.Fatalf("config: %q", got)
	}
	e.ok("config", "unset", "auto_move_forward", "--global")
	if got := e.ok("config"); got != "auto_move_forward = true (default)\n" {
		t.Fatalf("config: %q", got)
	}
}

func TestE2EConfigWritesNoBoardEvents(t *testing.T) {
	e := newEnv(t)
	e.ok("add", "task", "One")
	before := e.ok("log", "--json")
	e.ok("config", "set", "auto_move_forward", "false")
	e.ok("config", "set", "auto_move_forward", "true", "--global")
	e.ok("config", "unset", "auto_move_forward")
	if after := e.ok("log", "--json"); after != before {
		t.Fatalf("events changed:\n%s\n%s", before, after)
	}
}
