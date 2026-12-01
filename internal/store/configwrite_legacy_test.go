package store

import (
	"os"
	"strings"
	"testing"
)

const legacyProject = "# board config\nprefix = \"KB\" # ids\nauto_move_forward = false # old\nclaim_ttl = \"15m\"\nauto_move_forward = true\ntheme = \"nord\"\n"

func TestProjectSetRemovesOldKeyLine(t *testing.T) {
	path := projectFile(t, legacyProject)
	if err := SetProjectAutoMoveToDone(path, false); err != nil {
		t.Fatal(err)
	}
	got := readFileString(t, path)
	if strings.Contains(got, "auto_move_forward") {
		t.Fatalf("old key still there: %q", got)
	}
	cfg, err := LoadConfig(path)
	if err != nil || !cfg.AutoMoveToDoneSet || cfg.AutoMoveToDone {
		t.Fatalf("cfg %+v err %v", cfg, err)
	}
}

func TestProjectSetWithOldKeyKeepsCommentsOrderAndOtherKeys(t *testing.T) {
	path := projectFile(t, legacyProject)
	if err := SetProjectAutoMoveToDone(path, true); err != nil {
		t.Fatal(err)
	}
	want := "# board config\nprefix = \"KB\" # ids\nclaim_ttl = \"15m\"\ntheme = \"nord\"\nauto_move_to_done = true\n"
	if got := readFileString(t, path); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	// CRLF files keep their line endings.
	path = projectFile(t, "prefix = \"KB\"\r\nauto_move_forward = false\r\ntheme = \"nord\"\r\n")
	if err := SetProjectAutoMoveToDone(path, false); err != nil {
		t.Fatal(err)
	}
	want = "prefix = \"KB\"\r\ntheme = \"nord\"\r\nauto_move_to_done = false\r\n"
	if got := readFileString(t, path); got != want {
		t.Fatalf("crlf: got %q want %q", got, want)
	}
}

func TestProjectSetSameValueRewritesWhenOldKeyPresent(t *testing.T) {
	path := projectFile(t, "auto_move_to_done = false\nauto_move_forward = true\ntheme = \"nord\"\n")
	pastMtime(t, path)
	if err := SetProjectAutoMoveToDone(path, false); err != nil {
		t.Fatal(err)
	}
	if got, want := readFileString(t, path), "auto_move_to_done = false\ntheme = \"nord\"\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestProjectSetSameValueNoOldKeyDoesNotRewrite(t *testing.T) {
	body := commentedConfig + "auto_move_to_done = true\n"
	path := projectFile(t, body)
	old := pastMtime(t, path)
	if err := SetProjectAutoMoveToDone(path, true); err != nil {
		t.Fatal(err)
	}
	assertUntouched(t, path, body, old)
}

func TestProjectUnsetRemovesBothKeyLines(t *testing.T) {
	path := projectFile(t, "# c\nauto_move_to_done = true\nprefix = \"KB\"\nauto_move_forward = false\n")
	if err := UnsetProjectAutoMoveToDone(path); err != nil {
		t.Fatal(err)
	}
	if got, want := readFileString(t, path), "# c\nprefix = \"KB\"\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	// Old key alone is removed too.
	path = projectFile(t, "prefix = \"KB\"\nauto_move_forward = false\n")
	if err := UnsetProjectAutoMoveToDone(path); err != nil {
		t.Fatal(err)
	}
	if got, want := readFileString(t, path), "prefix = \"KB\"\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestProjectUnsetWithNeitherKeyDoesNotRewrite(t *testing.T) {
	path := projectFile(t, commentedConfig)
	old := pastMtime(t, path)
	if err := UnsetProjectAutoMoveToDone(path); err != nil {
		t.Fatal(err)
	}
	assertUntouched(t, path, commentedConfig, old)
}

func TestGlobalSetRemovesOldKeyAndKeepsOtherPrefs(t *testing.T) {
	dir := automoveEnv(t)
	path := writeGlobal(t, dir, "theme = \"nord\"\nauto_move_forward = false\nauto_move_to_done = true\nboard_counter = \"points\"\n")
	if err := SetUserAutoMoveToDone(true); err != nil { // same value, old key present
		t.Fatal(err)
	}
	if got := readFileString(t, path); strings.Contains(got, "auto_move_forward") {
		t.Fatalf("old key still there: %q", got)
	}
	p := LoadUserPrefs()
	if p.Theme != "nord" || p.BoardCounter != "points" || p.AutoMoveToDone == nil || !*p.AutoMoveToDone {
		t.Fatalf("prefs: %+v", p)
	}
	if _, _, err := loadUserAutoMoveToDone(); err != nil {
		t.Fatalf("strict reader still fails: %v", err)
	}
}

func TestGlobalUnsetRemovesOldKey(t *testing.T) {
	dir := automoveEnv(t)
	path := writeGlobal(t, dir, "theme = \"nord\"\nauto_move_forward = true\n")
	if err := UnsetUserAutoMoveToDone(); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if strings.Contains(string(b), "auto_move_forward") {
		t.Fatalf("old key still there: %q", b)
	}
	if p := LoadUserPrefs(); p.Theme != "nord" {
		t.Fatalf("theme lost: %+v", p)
	}
	if _, _, err := loadUserAutoMoveToDone(); err != nil {
		t.Fatal(err)
	}
}
