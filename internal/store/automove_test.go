package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// automoveEnv isolates the user config dir and returns it.
func automoveEnv(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	return dir
}

func writeGlobal(t *testing.T, dir, body string) string {
	t.Helper()
	path := filepath.Join(dir, "kb", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, body)
	return path
}

func projectConfig(t *testing.T, body string) Config {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, path, body)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestAutoMoveDefaultsToTrueFromDefault(t *testing.T) {
	automoveEnv(t)
	v, src, err := ResolveAutoMove(projectConfig(t, "prefix = \"KB\"\n"))
	if err != nil || !v || src != AutoMoveDefault {
		t.Fatalf("got %v, %q, %v; want true, default", v, src, err)
	}
}

func TestAutoMoveGlobalFalseAppliesWhenProjectIsSilent(t *testing.T) {
	dir := automoveEnv(t)
	writeGlobal(t, dir, "auto_move = false\n")
	v, src, err := ResolveAutoMove(projectConfig(t, "prefix = \"KB\"\n"))
	if err != nil || v || src != AutoMoveGlobal {
		t.Fatalf("got %v, %q, %v; want false, global", v, src, err)
	}
}

func TestAutoMoveProjectWinsOverGlobal(t *testing.T) {
	dir := automoveEnv(t)
	writeGlobal(t, dir, "auto_move = false\n")
	v, src, err := ResolveAutoMove(projectConfig(t, "auto_move = true\n"))
	if err != nil || !v || src != AutoMoveProject {
		t.Fatalf("got %v, %q, %v; want true, project", v, src, err)
	}
	dir = automoveEnv(t)
	writeGlobal(t, dir, "auto_move = true\n")
	v, src, err = ResolveAutoMove(projectConfig(t, "auto_move = false\n"))
	if err != nil || v || src != AutoMoveProject {
		t.Fatalf("got %v, %q, %v; want false, project", v, src, err)
	}
}

func TestAutoMoveSourceIsProjectGlobalOrDefault(t *testing.T) {
	if AutoMoveProject != "project" || AutoMoveGlobal != "global" || AutoMoveDefault != "default" {
		t.Fatalf("sources = %q, %q, %q", AutoMoveProject, AutoMoveGlobal, AutoMoveDefault)
	}
	dir := automoveEnv(t)
	writeGlobal(t, dir, "theme = \"x\"\n") // key missing in the global file defers
	if _, src, _ := ResolveAutoMove(projectConfig(t, "")); src != AutoMoveDefault {
		t.Fatalf("source = %q, want default", src)
	}
}

func TestAutoMoveNonBooleanInGlobalConfigIsAnError(t *testing.T) {
	dir := automoveEnv(t)
	path := writeGlobal(t, dir, "auto_move = \"no\"\n")
	_, _, err := ResolveAutoMove(projectConfig(t, ""))
	if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "no") {
		t.Fatalf("err = %v, want it to name the file and the value", err)
	}
	// The project value decides, but an invalid global value still fails.
	_, _, err = ResolveAutoMove(projectConfig(t, "auto_move = false\n"))
	if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "no") {
		t.Fatalf("project set: err = %v, want it to name the global file and value", err)
	}
}

func TestInvalidThemeInGlobalConfigIsStillIgnored(t *testing.T) {
	dir := automoveEnv(t)
	writeGlobal(t, dir, "theme = 42\nauto_move = false\nshow_parents = \"x\"\n")
	v, src, err := ResolveAutoMove(projectConfig(t, ""))
	if err != nil || v || src != AutoMoveGlobal {
		t.Fatalf("got %v, %q, %v; want false, global", v, src, err)
	}
	// Other prefs keep their lenient reading: no panic, no error.
	_ = LoadUserPrefs()
}
