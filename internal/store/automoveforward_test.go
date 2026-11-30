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

func TestAutoMoveForwardDefaultsToTrueFromDefault(t *testing.T) {
	automoveEnv(t)
	v, src, err := ResolveAutoMoveForward(projectConfig(t, "prefix = \"KB\"\n"))
	if err != nil || !v || src != AutoMoveForwardDefault {
		t.Fatalf("got %v, %q, %v; want true, default", v, src, err)
	}
}

func TestAutoMoveForwardGlobalFalseAppliesWhenProjectIsSilent(t *testing.T) {
	dir := automoveEnv(t)
	writeGlobal(t, dir, "auto_move_forward = false\n")
	v, src, err := ResolveAutoMoveForward(projectConfig(t, "prefix = \"KB\"\n"))
	if err != nil || v || src != AutoMoveForwardGlobal {
		t.Fatalf("got %v, %q, %v; want false, global", v, src, err)
	}
}

func TestAutoMoveForwardProjectWinsOverGlobal(t *testing.T) {
	dir := automoveEnv(t)
	writeGlobal(t, dir, "auto_move_forward = false\n")
	v, src, err := ResolveAutoMoveForward(projectConfig(t, "auto_move_forward = true\n"))
	if err != nil || !v || src != AutoMoveForwardProject {
		t.Fatalf("got %v, %q, %v; want true, project", v, src, err)
	}
	dir = automoveEnv(t)
	writeGlobal(t, dir, "auto_move_forward = true\n")
	v, src, err = ResolveAutoMoveForward(projectConfig(t, "auto_move_forward = false\n"))
	if err != nil || v || src != AutoMoveForwardProject {
		t.Fatalf("got %v, %q, %v; want false, project", v, src, err)
	}
}

func TestAutoMoveForwardSourceIsProjectGlobalOrDefault(t *testing.T) {
	if AutoMoveForwardProject != "project" || AutoMoveForwardGlobal != "global" || AutoMoveForwardDefault != "default" {
		t.Fatalf("sources = %q, %q, %q", AutoMoveForwardProject, AutoMoveForwardGlobal, AutoMoveForwardDefault)
	}
	dir := automoveEnv(t)
	writeGlobal(t, dir, "theme = \"x\"\n") // key missing in the global file defers
	if _, src, _ := ResolveAutoMoveForward(projectConfig(t, "")); src != AutoMoveForwardDefault {
		t.Fatalf("source = %q, want default", src)
	}
}

func TestAutoMoveForwardNonBooleanInGlobalConfigIsAnError(t *testing.T) {
	dir := automoveEnv(t)
	path := writeGlobal(t, dir, "auto_move_forward = \"no\"\n")
	_, _, err := ResolveAutoMoveForward(projectConfig(t, ""))
	if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "no") {
		t.Fatalf("err = %v, want it to name the file and the value", err)
	}
	// The project value decides, but an invalid global value still fails.
	_, _, err = ResolveAutoMoveForward(projectConfig(t, "auto_move_forward = false\n"))
	if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "no") {
		t.Fatalf("project set: err = %v, want it to name the global file and value", err)
	}
}

func TestInvalidThemeInGlobalConfigIsStillIgnored(t *testing.T) {
	dir := automoveEnv(t)
	writeGlobal(t, dir, "theme = 42\nauto_move_forward = false\nshow_parents = \"x\"\n")
	v, src, err := ResolveAutoMoveForward(projectConfig(t, ""))
	if err != nil || v || src != AutoMoveForwardGlobal {
		t.Fatalf("got %v, %q, %v; want false, global", v, src, err)
	}
	// Other prefs keep their lenient reading: no panic, no error.
	_ = LoadUserPrefs()
}
