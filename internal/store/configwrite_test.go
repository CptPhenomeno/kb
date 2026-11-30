package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

const commentedConfig = `# kb board configuration (versioned with the project).
prefix    = "KB"   # item ids

# how long a claim lasts
claim_ttl = "15m"
theme = "nord"
`

func projectFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func readFileString(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSetAutoMoveForwardReplacesExistingLine(t *testing.T) {
	body := "prefix = \"KB\"\nauto_move_forward = true # keep\nclaim_ttl = \"15m\"\n"
	path := projectFile(t, body)
	if err := SetProjectAutoMoveForward(path, false); err != nil {
		t.Fatal(err)
	}
	want := "prefix = \"KB\"\nauto_move_forward = false # keep\nclaim_ttl = \"15m\"\n"
	if got := readFileString(t, path); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	cfg, err := LoadConfig(path)
	if err != nil || !cfg.AutoMoveForwardSet || cfg.AutoMoveForward {
		t.Fatalf("cfg %+v err %v", cfg, err)
	}
}

func TestSetAutoMoveForwardAppendsWhenMissing(t *testing.T) {
	path := projectFile(t, "prefix = \"KB\"\n")
	if err := SetProjectAutoMoveForward(path, true); err != nil {
		t.Fatal(err)
	}
	if got, want := readFileString(t, path), "prefix = \"KB\"\nauto_move_forward = true\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	// A file without a trailing newline still gets the line on its own row.
	path = projectFile(t, "prefix = \"KB\"")
	if err := SetProjectAutoMoveForward(path, false); err != nil {
		t.Fatal(err)
	}
	if got, want := readFileString(t, path), "prefix = \"KB\"\nauto_move_forward = false\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestSetAutoMoveForwardKeepsCommentsOrderAndOtherKeys(t *testing.T) {
	path := projectFile(t, commentedConfig)
	if err := SetProjectAutoMoveForward(path, false); err != nil {
		t.Fatal(err)
	}
	if got, want := readFileString(t, path), commentedConfig+"auto_move_forward = false\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if err := SetProjectAutoMoveForward(path, true); err != nil {
		t.Fatal(err)
	}
	if got, want := readFileString(t, path), commentedConfig+"auto_move_forward = true\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	cfg, err := LoadConfig(path)
	if err != nil || cfg.Prefix != "KB" || cfg.ClaimTTL != 15*time.Minute || cfg.Theme != "nord" {
		t.Fatalf("cfg %+v err %v", cfg, err)
	}
}

func TestUnsetAutoMoveForwardRemovesOnlyItsLine(t *testing.T) {
	path := projectFile(t, "# top\nprefix = \"KB\"\n  auto_move_forward=false\n# tail auto_move_forward = true\ntheme = \"nord\"\n")
	if err := UnsetProjectAutoMoveForward(path); err != nil {
		t.Fatal(err)
	}
	want := "# top\nprefix = \"KB\"\n# tail auto_move_forward = true\ntheme = \"nord\"\n"
	if got := readFileString(t, path); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func assertUntouched(t *testing.T, path, body string, mtime time.Time) {
	t.Helper()
	if got := readFileString(t, path); got != body {
		t.Fatalf("bytes changed: %q", got)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !fi.ModTime().Equal(mtime) {
		t.Fatalf("mtime changed: %v -> %v", mtime, fi.ModTime())
	}
}

func pastMtime(t *testing.T, path string) time.Time {
	t.Helper()
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	return old
}

func TestSetAutoMoveForwardSameValueDoesNotRewrite(t *testing.T) {
	body := commentedConfig + "auto_move_forward = false\n"
	path := projectFile(t, body)
	old := pastMtime(t, path)
	if err := SetProjectAutoMoveForward(path, false); err != nil {
		t.Fatal(err)
	}
	assertUntouched(t, path, body, old)
}

func TestUnsetAutoMoveForwardMissingDoesNotRewrite(t *testing.T) {
	path := projectFile(t, commentedConfig)
	old := pastMtime(t, path)
	if err := UnsetProjectAutoMoveForward(path); err != nil {
		t.Fatal(err)
	}
	assertUntouched(t, path, commentedConfig, old)
}

func TestGlobalSetCreatesFileAndDirectory(t *testing.T) {
	dir := automoveEnv(t)
	if err := SetUserAutoMoveForward(false); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "kb", "config.toml")
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	v, ok, err := loadUserAutoMoveForward()
	if err != nil || !ok || v {
		t.Fatalf("v=%v ok=%v err=%v", v, ok, err)
	}
}

func TestGlobalSetKeepsOtherPreferences(t *testing.T) {
	dir := automoveEnv(t)
	writeGlobal(t, dir, "theme = \"nord\"\nshow_parents = false\nboard_sort = \"manual\"\ncommand_bar = \"full\"\nboard_counter = \"points\"\n")
	if err := SetUserAutoMoveForward(true); err != nil {
		t.Fatal(err)
	}
	p := LoadUserPrefs()
	if p.Theme != "nord" || p.ShowParents == nil || *p.ShowParents || p.BoardSort != "manual" ||
		p.CommandBar != "full" || p.BoardCounter != "points" {
		t.Fatalf("prefs lost: %+v", p)
	}
	if v, ok, err := loadUserAutoMoveForward(); err != nil || !ok || !v {
		t.Fatalf("v=%v ok=%v err=%v", v, ok, err)
	}
	// Other preference savers keep auto_move_forward too.
	if err := SaveUserTheme("dracula"); err != nil {
		t.Fatal(err)
	}
	if v, ok, _ := loadUserAutoMoveForward(); !ok || !v {
		t.Fatal("SaveUserTheme dropped auto_move_forward")
	}
}

func TestGlobalUnsetRemovesOnlyAutoMoveForward(t *testing.T) {
	dir := automoveEnv(t)
	path := writeGlobal(t, dir, "theme = \"nord\"\nauto_move_forward = false\n")
	if err := UnsetUserAutoMoveForward(); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := loadUserAutoMoveForward(); ok {
		t.Fatal("key still present")
	}
	if p := LoadUserPrefs(); p.Theme != "nord" {
		t.Fatalf("theme lost: %+v", p)
	}
	// Unsetting an absent key leaves the file alone.
	old := pastMtime(t, path)
	body := readFileString(t, path)
	if err := UnsetUserAutoMoveForward(); err != nil {
		t.Fatal(err)
	}
	assertUntouched(t, path, body, old)
}

func TestGlobalSetAndUnsetRepairInvalidAutoMoveForward(t *testing.T) {
	dir := automoveEnv(t)
	body := "theme = \"nord\"\nboard_counter = \"points\"\nauto_move_forward = \"no\"\n"
	path := writeGlobal(t, dir, body)

	if p := LoadUserPrefs(); p.Theme != "nord" || p.BoardCounter != "points" || p.AutoMoveForward != nil {
		t.Fatalf("LoadUserPrefs on invalid key: %+v", p)
	}
	if _, _, err := ResolveAutoMoveForward(DefaultConfig()); err == nil {
		t.Fatal("ResolveAutoMoveForward must still report the invalid value")
	}

	if err := SetUserAutoMoveForward(true); err != nil {
		t.Fatal(err)
	}
	p := LoadUserPrefs()
	if p.Theme != "nord" || p.BoardCounter != "points" || p.AutoMoveForward == nil || !*p.AutoMoveForward {
		t.Fatalf("after set: %+v", p)
	}

	writeFile(t, path, body)
	if err := UnsetUserAutoMoveForward(); err != nil {
		t.Fatal(err)
	}
	p = LoadUserPrefs()
	if p.Theme != "nord" || p.BoardCounter != "points" || p.AutoMoveForward != nil {
		t.Fatalf("after unset: %+v", p)
	}
	if _, ok, err := loadUserAutoMoveForward(); err != nil || ok {
		t.Fatalf("key still present: ok=%v err=%v", ok, err)
	}
}
