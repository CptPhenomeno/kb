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

func TestSetAutoMoveToDoneReplacesExistingLine(t *testing.T) {
	body := "prefix = \"KB\"\nauto_move_to_done = true # keep\nclaim_ttl = \"15m\"\n"
	path := projectFile(t, body)
	if err := SetProjectAutoMoveToDone(path, false); err != nil {
		t.Fatal(err)
	}
	want := "prefix = \"KB\"\nauto_move_to_done = false # keep\nclaim_ttl = \"15m\"\n"
	if got := readFileString(t, path); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	cfg, err := LoadConfig(path)
	if err != nil || !cfg.AutoMoveToDoneSet || cfg.AutoMoveToDone {
		t.Fatalf("cfg %+v err %v", cfg, err)
	}
}

func TestSetAutoMoveToDoneAppendsWhenMissing(t *testing.T) {
	path := projectFile(t, "prefix = \"KB\"\n")
	if err := SetProjectAutoMoveToDone(path, true); err != nil {
		t.Fatal(err)
	}
	if got, want := readFileString(t, path), "prefix = \"KB\"\nauto_move_to_done = true\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	// A file without a trailing newline still gets the line on its own row.
	path = projectFile(t, "prefix = \"KB\"")
	if err := SetProjectAutoMoveToDone(path, false); err != nil {
		t.Fatal(err)
	}
	if got, want := readFileString(t, path), "prefix = \"KB\"\nauto_move_to_done = false\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestSetAutoMoveToDoneKeepsCommentsOrderAndOtherKeys(t *testing.T) {
	path := projectFile(t, commentedConfig)
	if err := SetProjectAutoMoveToDone(path, false); err != nil {
		t.Fatal(err)
	}
	if got, want := readFileString(t, path), commentedConfig+"auto_move_to_done = false\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if err := SetProjectAutoMoveToDone(path, true); err != nil {
		t.Fatal(err)
	}
	if got, want := readFileString(t, path), commentedConfig+"auto_move_to_done = true\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	cfg, err := LoadConfig(path)
	if err != nil || cfg.Prefix != "KB" || cfg.ClaimTTL != 15*time.Minute || cfg.Theme != "nord" {
		t.Fatalf("cfg %+v err %v", cfg, err)
	}
}

func TestUnsetAutoMoveToDoneRemovesOnlyItsLine(t *testing.T) {
	path := projectFile(t, "# top\nprefix = \"KB\"\n  auto_move_to_done=false\n# tail auto_move_to_done = true\ntheme = \"nord\"\n")
	if err := UnsetProjectAutoMoveToDone(path); err != nil {
		t.Fatal(err)
	}
	want := "# top\nprefix = \"KB\"\n# tail auto_move_to_done = true\ntheme = \"nord\"\n"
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

func TestSetAutoMoveToDoneSameValueDoesNotRewrite(t *testing.T) {
	body := commentedConfig + "auto_move_to_done = false\n"
	path := projectFile(t, body)
	old := pastMtime(t, path)
	if err := SetProjectAutoMoveToDone(path, false); err != nil {
		t.Fatal(err)
	}
	assertUntouched(t, path, body, old)
}

func TestUnsetAutoMoveToDoneMissingDoesNotRewrite(t *testing.T) {
	path := projectFile(t, commentedConfig)
	old := pastMtime(t, path)
	if err := UnsetProjectAutoMoveToDone(path); err != nil {
		t.Fatal(err)
	}
	assertUntouched(t, path, commentedConfig, old)
}

func TestGlobalSetCreatesFileAndDirectory(t *testing.T) {
	dir := automoveEnv(t)
	if err := SetUserAutoMoveToDone(false); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "kb", "config.toml")
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	v, ok, err := loadUserAutoMoveToDone()
	if err != nil || !ok || v {
		t.Fatalf("v=%v ok=%v err=%v", v, ok, err)
	}
}

func TestGlobalSetKeepsOtherPreferences(t *testing.T) {
	dir := automoveEnv(t)
	writeGlobal(t, dir, "theme = \"nord\"\nshow_parents = false\nboard_sort = \"manual\"\ncommand_bar = \"full\"\nboard_counter = \"points\"\n")
	if err := SetUserAutoMoveToDone(true); err != nil {
		t.Fatal(err)
	}
	p := LoadUserPrefs()
	if p.Theme != "nord" || p.ShowParents == nil || *p.ShowParents || p.BoardSort != "manual" ||
		p.CommandBar != "full" || p.BoardCounter != "points" {
		t.Fatalf("prefs lost: %+v", p)
	}
	if v, ok, err := loadUserAutoMoveToDone(); err != nil || !ok || !v {
		t.Fatalf("v=%v ok=%v err=%v", v, ok, err)
	}
	// Other preference savers keep the auto-move-to-done option too.
	if err := SaveUserTheme("dracula"); err != nil {
		t.Fatal(err)
	}
	if v, ok, _ := loadUserAutoMoveToDone(); !ok || !v {
		t.Fatal("SaveUserTheme dropped the auto-move-to-done option")
	}
}

func TestGlobalUnsetRemovesOnlyAutoMoveToDone(t *testing.T) {
	dir := automoveEnv(t)
	path := writeGlobal(t, dir, "theme = \"nord\"\nauto_move_forward = false\n")
	if err := UnsetUserAutoMoveToDone(); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := loadUserAutoMoveToDone(); ok {
		t.Fatal("key still present")
	}
	if p := LoadUserPrefs(); p.Theme != "nord" {
		t.Fatalf("theme lost: %+v", p)
	}
	// Unsetting an absent key leaves the file alone.
	old := pastMtime(t, path)
	body := readFileString(t, path)
	if err := UnsetUserAutoMoveToDone(); err != nil {
		t.Fatal(err)
	}
	assertUntouched(t, path, body, old)
}

func TestGlobalSetAndUnsetRepairInvalidAutoMoveToDone(t *testing.T) {
	dir := automoveEnv(t)
	body := "theme = \"nord\"\nboard_counter = \"points\"\nauto_move_forward = \"no\"\n"
	path := writeGlobal(t, dir, body)

	if p := LoadUserPrefs(); p.Theme != "nord" || p.BoardCounter != "points" || p.AutoMoveToDone != nil {
		t.Fatalf("LoadUserPrefs on invalid key: %+v", p)
	}
	if _, _, err := ResolveAutoMoveToDone(DefaultConfig()); err == nil {
		t.Fatal("ResolveAutoMoveToDone must still report the invalid value")
	}

	if err := SetUserAutoMoveToDone(true); err != nil {
		t.Fatal(err)
	}
	p := LoadUserPrefs()
	if p.Theme != "nord" || p.BoardCounter != "points" || p.AutoMoveToDone == nil || !*p.AutoMoveToDone {
		t.Fatalf("after set: %+v", p)
	}

	writeFile(t, path, body)
	if err := UnsetUserAutoMoveToDone(); err != nil {
		t.Fatal(err)
	}
	p = LoadUserPrefs()
	if p.Theme != "nord" || p.BoardCounter != "points" || p.AutoMoveToDone != nil {
		t.Fatalf("after unset: %+v", p)
	}
	if _, ok, err := loadUserAutoMoveToDone(); err != nil || ok {
		t.Fatalf("key still present: ok=%v err=%v", ok, err)
	}
}
