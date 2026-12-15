package cli

import (
	"context"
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
	if got := e.ok("config"); !strings.HasPrefix(got, "auto_move_to_done = true (default)\n") {
		t.Fatalf("default: %q", got)
	}
	setGlobalAutoMoveToDone(t, "auto_move_to_done = false")
	if got := e.ok("config"); !strings.HasPrefix(got, "auto_move_to_done = false (global)\n") {
		t.Fatalf("global: %q", got)
	}
	setProjectAutoMoveToDone(t, e, "auto_move_to_done = true")
	if got := e.ok("config"); !strings.HasPrefix(got, "auto_move_to_done = true (project)\n") {
		t.Fatalf("project: %q", got)
	}
}

func TestE2EConfigJSONHasValueAndSource(t *testing.T) {
	e := newEnv(t)
	setProjectAutoMoveToDone(t, e, "auto_move_to_done = false")
	v := e.jsonOf("config")
	got, ok := v["auto_move_to_done"].(map[string]any)
	if !ok || got["value"] != false || got["source"] != "project" {
		t.Fatalf("json = %#v", v)
	}
}

func TestE2EConfigSetJSONConfirmsTheNewKey(t *testing.T) {
	e := newEnv(t)
	v := e.jsonOf("config", "set", "auto_move_to_done", "false")
	if v["key"] != "auto_move_to_done" || v["level"] != "project" || v["value"] != false {
		t.Fatalf("set json = %#v", v)
	}
	v = e.jsonOf("config", "unset", "auto_move_to_done", "--global")
	if v["key"] != "auto_move_to_done" || v["level"] != "global" || v["value"] != nil {
		t.Fatalf("unset json = %#v", v)
	}
}

const oldKeyProject = "# board config\nprefix = \"KB\" # ids\nauto_move_forward = false\ntheme = \"nord\"\n"

func TestE2EConfigSetRepairsAProjectFileWithTheOldKey(t *testing.T) {
	e := newEnv(t)
	setProjectAutoMoveToDone(t, e, strings.TrimSuffix(oldKeyProject, "\n"))
	e.fail(1, "list")
	e.fail(1, "config")
	e.ok("config", "set", "auto_move_to_done", "false")
	got := readFile(t, projectConfigPath(e))
	if strings.Contains(got, "auto_move_forward") || !strings.Contains(got, "auto_move_to_done = false") ||
		!strings.Contains(got, "# board config") || !strings.Contains(got, "# ids") || !strings.Contains(got, `theme = "nord"`) {
		t.Fatalf("file after set:\n%s", got)
	}
	e.ok("list")
	if out := e.ok("config"); !strings.HasPrefix(out, "auto_move_to_done = false (project)\n") {
		t.Fatalf("config: %q", out)
	}
}

func TestE2EConfigUnsetRepairsAProjectFileWithTheOldKey(t *testing.T) {
	e := newEnv(t)
	setProjectAutoMoveToDone(t, e, strings.TrimSuffix(oldKeyProject, "\n"))
	e.ok("config", "unset", "auto_move_to_done")
	if got := readFile(t, projectConfigPath(e)); strings.Contains(got, "auto_move_forward") || !strings.Contains(got, "# board config") {
		t.Fatalf("file after unset:\n%s", got)
	}
	e.ok("list")
}

func TestE2EConfigSetGlobalRepairsAGlobalFileWithTheOldKey(t *testing.T) {
	e := newEnv(t)
	setGlobalAutoMoveToDone(t, "auto_move_forward = false")
	e.fail(1, "list")
	e.ok("config", "set", "auto_move_to_done", "true", "--global")
	if got := readFile(t, globalConfigPath()); strings.Contains(got, "auto_move_forward") || !strings.Contains(got, "auto_move_to_done = true") {
		t.Fatalf("global file:\n%s", got)
	}
	e.ok("list")
}

func TestE2EConfigProjectSetLeavesAnOldKeyInTheGlobalFileAlone(t *testing.T) {
	e := newEnv(t)
	setGlobalAutoMoveToDone(t, "auto_move_forward = false")
	before := readFile(t, globalConfigPath())
	e.ok("config", "set", "auto_move_to_done", "true")
	if readFile(t, globalConfigPath()) != before {
		t.Fatal("global file must not change")
	}
}

func TestE2EConfigRejectsTheOldKeyAsUnknown(t *testing.T) {
	e := newEnv(t)
	for _, a := range [][]string{{"set", "auto_move_forward", "true"}, {"unset", "auto_move_forward"}} {
		_, errOut := e.fail(1, append([]string{"config"}, a...)...)
		if !strings.Contains(errOut, "unknown config key") || !strings.Contains(errOut, "allowed keys: auto_move_to_done") {
			t.Fatalf("stderr: %q", errOut)
		}
	}
}

func TestE2EConfigSetWritesTheProjectFile(t *testing.T) {
	e := newEnv(t)
	e.ok("config", "set", "auto_move_to_done", "false")
	if got := e.ok("config"); !strings.HasPrefix(got, "auto_move_to_done = false (project)\n") {
		t.Fatalf("config: %q", got)
	}
	if !strings.Contains(readFile(t, projectConfigPath(e)), "auto_move_to_done = false") {
		t.Fatal("project file lacks the line")
	}
	if _, err := os.Stat(globalConfigPath()); err == nil {
		t.Fatal("global file must not be written")
	}
}

func TestE2EConfigSetGlobalWritesTheGlobalFile(t *testing.T) {
	e := newEnv(t)
	e.ok("config", "set", "auto_move_to_done", "false", "--global")
	if !strings.Contains(readFile(t, globalConfigPath()), "auto_move_to_done = false") {
		t.Fatal("global file lacks the line")
	}
	if got := e.ok("config"); !strings.HasPrefix(got, "auto_move_to_done = false (global)\n") {
		t.Fatalf("config: %q", got)
	}
}

func TestE2EConfigUnsetLetsTheNextLevelDecide(t *testing.T) {
	e := newEnv(t)
	setGlobalAutoMoveToDone(t, "auto_move_to_done = false")
	e.ok("config", "set", "auto_move_to_done", "true")
	e.ok("config", "unset", "auto_move_to_done")
	if got := e.ok("config"); !strings.HasPrefix(got, "auto_move_to_done = false (global)\n") {
		t.Fatalf("after project unset: %q", got)
	}
	e.ok("config", "unset", "auto_move_to_done", "--global")
	if got := e.ok("config"); !strings.HasPrefix(got, "auto_move_to_done = true (default)\n") {
		t.Fatalf("after global unset: %q", got)
	}
	e.ok("config", "unset", "auto_move_to_done") // already absent: still fine
}

func TestE2EConfigUnknownKeyExitsOneListingAllowedKeys(t *testing.T) {
	e := newEnv(t)
	for _, a := range [][]string{{"set", "theme", "dark"}, {"unset", "theme"}} {
		_, errOut := e.fail(1, append([]string{"config"}, a...)...)
		if !strings.Contains(errOut, "auto_move_to_done") {
			t.Fatalf("stderr does not list the allowed keys: %q", errOut)
		}
	}
}

func TestE2EConfigInvalidValueExitsOne(t *testing.T) {
	e := newEnv(t)
	_, errOut := e.fail(1, "config", "set", "auto_move_to_done", "yes")
	if !strings.Contains(errOut, "true") || !strings.Contains(errOut, "false") {
		t.Fatalf("stderr: %q", errOut)
	}
	if _, err := os.Stat(globalConfigPath()); err == nil {
		t.Fatal("nothing must be written")
	}
}

func TestE2EConfigWithoutBoardAndWithoutGlobalExitsOneWithAHint(t *testing.T) {
	e := noBoard(t)
	for _, a := range [][]string{{"set", "auto_move_to_done", "true"}, {"unset", "auto_move_to_done"}} {
		_, errOut := e.fail(1, append([]string{"config"}, a...)...)
		if !strings.Contains(errOut, "kb init") || !strings.Contains(errOut, "--global") {
			t.Fatalf("stderr: %q", errOut)
		}
	}
}

func TestE2EConfigGlobalWorksOutsideABoard(t *testing.T) {
	e := noBoard(t)
	e.ok("config", "set", "auto_move_to_done", "false", "--global")
	// reading also works: the project level is simply absent
	if got := e.ok("config"); !strings.HasPrefix(got, "auto_move_to_done = false (global)\n") {
		t.Fatalf("config: %q", got)
	}
	e.ok("config", "unset", "auto_move_to_done", "--global")
	if got := e.ok("config"); !strings.HasPrefix(got, "auto_move_to_done = true (default)\n") {
		t.Fatalf("config: %q", got)
	}
}

func TestE2EConfigWritesNoBoardEvents(t *testing.T) {
	e := newEnv(t)
	e.ok("add", "task", "One")
	before := e.ok("log", "--json")
	e.ok("config", "set", "auto_move_to_done", "false")
	e.ok("config", "set", "auto_move_to_done", "true", "--global")
	e.ok("config", "unset", "auto_move_to_done")
	if after := e.ok("log", "--json"); after != before {
		t.Fatalf("events changed:\n%s\n%s", before, after)
	}
}

func TestE2ECardsConfigListFailsOnInvalidValueNamingFileAndKey(t *testing.T) {
	e := newEnv(t)
	e.ok("config", "set", "cards.language", "en")
	if err := os.WriteFile(projectConfigPath(e), []byte("[cards]\ntask = \"storia\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, out := e.fail(1, "list")
	if !strings.Contains(out, "config.toml") || !strings.Contains(out, "cards.task") {
		t.Fatalf("error = %q", out)
	}
}

func TestE2ECardsConfigSetGlobalKeepsProjectFileIntact(t *testing.T) {
	e := newEnv(t)
	body := "# board\nprefix = \"KB\" # ids\n\n[cards]\ntask = \"free\"\n"
	if err := os.WriteFile(projectConfigPath(e), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	e.ok("config", "set", "cards.language", "en", "--global")
	if got := readFile(t, projectConfigPath(e)); got != body {
		t.Fatalf("project changed: %q", got)
	}
	if got := readFile(t, globalConfigPath()); !strings.Contains(got, "language = \"en\"") {
		t.Fatalf("global = %q", got)
	}
	e.ok("config", "set", "cards.epic", "free")
	got := readFile(t, projectConfigPath(e))
	if !strings.Contains(got, "# board\n") || !strings.Contains(got, "# ids") || !strings.Contains(got, "epic = \"free\"") {
		t.Fatalf("project = %q", got)
	}
	e.ok("config", "unset", "cards.epic")
	if got := readFile(t, projectConfigPath(e)); strings.Contains(got, "epic") {
		t.Fatalf("not unset: %q", got)
	}
	e.fail(1, "config", "set", "cards.task", "bogus")
	e.fail(1, "config", "set", "cards.nope", "free")
}

func TestE2ECardsConfigJSONHasValueAndSourceForEveryKey(t *testing.T) {
	e := newEnv(t)
	e.ok("config", "set", "cards.language", "en", "--global")
	e.ok("config", "set", "cards.bug", "free")
	v := e.jsonOf("config")
	for _, k := range []string{"cards.language", "cards.epic", "cards.story", "cards.task", "cards.bug", "cards.subtask", "cards.criteria", "cards.tests"} {
		m, ok := v[k].(map[string]any)
		if !ok || m["value"] == nil || m["source"] == nil {
			t.Fatalf("%s = %#v", k, v[k])
		}
	}
	if m := v["cards.language"].(map[string]any); m["value"] != "en" || m["source"] != "global" {
		t.Fatalf("language = %#v", m)
	}
	if m := v["cards.bug"].(map[string]any); m["value"] != "free" || m["source"] != "project" {
		t.Fatalf("bug = %#v", m)
	}
	if got := e.ok("config"); !strings.Contains(got, "cards.language = en (global)") {
		t.Fatalf("text = %q", got)
	}
}

func TestE2ETUIConfigPrintsKeysAfterTheCardsKeys(t *testing.T) {
	e := newEnv(t)
	if err := os.WriteFile(projectConfigPath(e), []byte("[tui]\nstart_view = \"tree\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := e.ok("config")
	if !strings.Contains(got, "tui.start_view = tree (project)\n") || !strings.Contains(got, "tui.tree_collapsed = done (default)\n") {
		t.Fatalf("text = %q", got)
	}
	if strings.Index(got, "cards.tests") > strings.Index(got, "tui.start_view") {
		t.Fatalf("tui keys must follow the cards keys: %q", got)
	}
}

func TestE2ETUIConfigJSONDefaults(t *testing.T) {
	e := newEnv(t)
	v := e.jsonOf("config")
	for k, want := range map[string]string{"tui.start_view": "board", "tui.tree_collapsed": "done"} {
		m, ok := v[k].(map[string]any)
		if !ok || m["value"] != want || m["source"] != "default" {
			t.Fatalf("%s = %#v", k, v[k])
		}
	}
}

func TestE2ETUIConfigListFailsOnInvalidProjectValue(t *testing.T) {
	e := newEnv(t)
	if err := os.WriteFile(projectConfigPath(e), []byte("[tui]\nstart_view = \"list\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, out := e.fail(1, "list")
	if !strings.Contains(out, "config.toml") || !strings.Contains(out, "tui.start_view") {
		t.Fatalf("error = %q", out)
	}
}

func TestE2ETUIConfigListFailsOnInvalidGlobalValue(t *testing.T) {
	e := newEnv(t)
	setGlobalAutoMoveToDone(t, "[tui]\ntree_collapsed = \"half\"")
	_, out := e.fail(1, "list")
	if !strings.Contains(out, globalConfigPath()) || !strings.Contains(out, "tui.tree_collapsed") {
		t.Fatalf("error = %q", out)
	}
}

func TestE2ETUIConfigListFailsOnUnknownKeyInEitherFile(t *testing.T) {
	e := newEnv(t)
	setGlobalAutoMoveToDone(t, "[tui]\ncolors = \"red\"")
	_, out := e.fail(1, "list")
	if !strings.Contains(out, globalConfigPath()) || !strings.Contains(out, "tui.colors") {
		t.Fatalf("global error = %q", out)
	}
	setGlobalAutoMoveToDone(t, "")
	if err := os.WriteFile(projectConfigPath(e), []byte("[tui]\ncolors = \"red\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, out = e.fail(1, "list")
	if !strings.Contains(out, "config.toml") || !strings.Contains(out, "tui.colors") {
		t.Fatalf("project error = %q", out)
	}
}

func TestE2ETUIConfigSetAndUnsetInTheProjectKeepTheRest(t *testing.T) {
	e := newEnv(t)
	body := "# board\nprefix = \"KB\" # ids\n\n[cards]\ntask = \"free\"\n"
	if err := os.WriteFile(projectConfigPath(e), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	e.ok("config", "set", "tui.start_view", "tree")
	got := readFile(t, projectConfigPath(e))
	if got != body+"\n[tui]\nstart_view = \"tree\"\n" {
		t.Fatalf("project = %q", got)
	}
	if out := e.ok("config"); !strings.Contains(out, "tui.start_view = tree (project)\n") {
		t.Fatalf("config = %q", out)
	}
	e.ok("config", "unset", "tui.start_view")
	if got := readFile(t, projectConfigPath(e)); strings.Contains(got, "start_view") || !strings.Contains(got, "# ids") || !strings.Contains(got, "task = \"free\"") {
		t.Fatalf("project = %q", got)
	}
}

func TestE2ETUIConfigSetAndUnsetGlobalKeepOtherPreferences(t *testing.T) {
	e := newEnv(t)
	setGlobalAutoMoveToDone(t, "theme = \"nord\"\n\n[cards]\nlanguage = \"en\"")
	e.ok("config", "set", "tui.tree_collapsed", "all", "--global")
	got := readFile(t, globalConfigPath())
	if !strings.Contains(got, "tree_collapsed = \"all\"") || !strings.Contains(got, "theme = \"nord\"") || !strings.Contains(got, "language = \"en\"") {
		t.Fatalf("global = %q", got)
	}
	e.ok("config", "unset", "tui.tree_collapsed", "--global")
	got = readFile(t, globalConfigPath())
	if strings.Contains(got, "tree_collapsed") || !strings.Contains(got, "theme = \"nord\"") || !strings.Contains(got, "language = \"en\"") {
		t.Fatalf("global = %q", got)
	}
}

func TestE2ETUIConfigSetRejectsAValueNotAllowed(t *testing.T) {
	e := newEnv(t)
	_, out := e.fail(1, "config", "set", "tui.start_view", "list")
	for _, w := range []string{"board", "tree", "activity"} {
		if !strings.Contains(out, w) {
			t.Fatalf("error = %q", out)
		}
	}
	if strings.Contains(readFile(t, projectConfigPath(e)), "[tui]") {
		t.Fatal("project written")
	}
}

func TestE2EBareKbRefusesInvalidStartViewBeforeOpeningTUI(t *testing.T) {
	e := newEnv(t)
	if err := os.WriteFile(projectConfigPath(e), []byte("[tui]\nstart_view = \"list\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	launched := false
	e.tui = func(context.Context, *Session) error { launched = true; return nil }
	_, out := e.fail(1)
	if launched {
		t.Fatal("the TUI was opened")
	}
	if !strings.Contains(out, "config.toml") || !strings.Contains(out, "tui.start_view") {
		t.Fatalf("error = %q", out)
	}
}
