package store

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// noEnv is a getenv that sees no variables.
func noEnv(string) string { return "" }

// realPath resolves symlinks so paths compare equal on systems where the
// temporary directory is a symlink.
func realPath(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	base := []string{"-C", dir, "-c", "user.name=kb-test", "-c", "user.email=kb@test",
		"-c", "commit.gpgsign=false", "-c", "init.defaultBranch=main"}
	cmd := exec.Command("git", append(base, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// newRepo creates a git repository with one commit and returns its path.
func newRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := realPath(t, t.TempDir())
	git(t, repo, "init", "-q")
	git(t, repo, "commit", "-q", "--allow-empty", "-m", "init")
	return repo
}

func TestRootFromKBDir(t *testing.T) {
	dir := t.TempDir()
	env := func(k string) string {
		if k == "KB_DIR" {
			return dir
		}
		return ""
	}
	got, err := ResolveRoot(newRepo(t), env)
	if err != nil || got != dir {
		t.Fatalf("ResolveRoot = %q, %v; want %q (KB_DIR wins over git)", got, err, dir)
	}
}

func TestRootFromMainRepo(t *testing.T) {
	repo := newRepo(t)
	sub := filepath.Join(repo, "internal", "pkg")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := ResolveRoot(sub, noEnv)
	if err != nil || got != repo {
		t.Fatalf("ResolveRoot(subdir) = %q, %v; want %q", got, err, repo)
	}
}

func TestRootFromLinkedWorktree(t *testing.T) {
	repo := newRepo(t)
	wt := filepath.Join(realPath(t, t.TempDir()), "wt-auth")
	git(t, repo, "worktree", "add", "-q", "-b", "feature/auth", wt)
	got, err := ResolveRoot(wt, noEnv)
	if err != nil || got != repo {
		t.Fatalf("ResolveRoot(worktree) = %q, %v; want main worktree %q", got, err, repo)
	}
}

func TestRootWalkUpWithoutGit(t *testing.T) {
	root := realPath(t, t.TempDir())
	if err := os.MkdirAll(filepath.Join(root, ".kanban"), 0o755); err != nil {
		t.Fatal(err)
	}
	deep := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := ResolveRoot(deep, noEnv)
	if err != nil || got != root {
		t.Fatalf("ResolveRoot = %q, %v; want %q", got, err, root)
	}
}

func TestRootNotFound(t *testing.T) {
	if _, err := ResolveRoot(t.TempDir(), noEnv); !errors.Is(err, ErrNoBoard) {
		t.Fatalf("err = %v, want ErrNoBoard", err)
	}
}

func TestConfigDefaults(t *testing.T) {
	cfg, err := LoadConfig(filepath.Join(t.TempDir(), "missing.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Prefix != "KB" || cfg.ClaimTTL != 15*time.Minute {
		t.Fatalf("defaults = %+v, want prefix KB and ttl 15m", cfg)
	}
	path := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, path, "prefix = \"API\"\nclaim_ttl = \"30m\"\n")
	cfg, err = LoadConfig(path)
	if err != nil || cfg.Prefix != "API" || cfg.ClaimTTL != 30*time.Minute {
		t.Fatalf("LoadConfig = %+v, %v", cfg, err)
	}
	partial := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, partial, "prefix = \"API\"\n")
	if cfg, err = LoadConfig(partial); err != nil || cfg.ClaimTTL != 15*time.Minute {
		t.Fatalf("missing ttl must default: %+v, %v", cfg, err)
	}
}

func TestConfigTheme(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, path, "theme = \"gruvbox-dark\"\n")
	cfg, err := LoadConfig(path)
	if err != nil || cfg.Theme != "gruvbox-dark" {
		t.Fatalf("LoadConfig = %+v, %v", cfg, err)
	}
	if cfg, _ := LoadConfig(filepath.Join(t.TempDir(), "none.toml")); cfg.Theme != "" {
		t.Fatalf("default theme = %q, want empty (the TUI default)", cfg.Theme)
	}
}

func TestUserConfigThemeRoundTrip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if got := LoadUserTheme(); got != "" {
		t.Fatalf("theme without a user config = %q", got)
	}
	if err := SaveUserTheme("catppuccin-mocha"); err != nil {
		t.Fatal(err)
	}
	if got := LoadUserTheme(); got != "catppuccin-mocha" {
		t.Fatalf("theme after save = %q", got)
	}
	if err := SaveUserTheme("nord"); err != nil {
		t.Fatal(err)
	}
	if got := LoadUserTheme(); got != "nord" {
		t.Fatalf("theme after a second save = %q", got)
	}
}

func TestUserPrefsKeepEachOther(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if LoadUserPrefs().ShowParents != nil {
		t.Fatal("show_parents must be unset without a user config")
	}
	if err := SaveUserShowParents(false); err != nil {
		t.Fatal(err)
	}
	if err := SaveUserTheme("nord"); err != nil {
		t.Fatal(err)
	}
	p := LoadUserPrefs()
	if p.Theme != "nord" || p.ShowParents == nil || *p.ShowParents {
		t.Fatalf("prefs = %+v, want theme nord and show_parents false", p)
	}
	if err := SaveUserShowParents(true); err != nil {
		t.Fatal(err)
	}
	if p := LoadUserPrefs(); p.Theme != "nord" || !*p.ShowParents {
		t.Fatalf("prefs = %+v, want theme kept and show_parents true", p)
	}
}

func TestConfigInvalidTTL(t *testing.T) {
	for _, body := range []string{`claim_ttl = "soon"`, `claim_ttl = "-5m"`, `claim_ttl = "0s"`} {
		path := filepath.Join(t.TempDir(), "config.toml")
		writeFile(t, path, body)
		if _, err := LoadConfig(path); err == nil || !strings.Contains(err.Error(), "claim_ttl") {
			t.Errorf("%s: err = %v, want an error about claim_ttl", body, err)
		}
	}
}

func TestConfigInvalidPrefix(t *testing.T) {
	for _, body := range []string{`prefix = "kb"`, `prefix = "K-B"`, `prefix = ""`, `prefix = "1KB"`} {
		path := filepath.Join(t.TempDir(), "config.toml")
		writeFile(t, path, body)
		if _, err := LoadConfig(path); err == nil || !strings.Contains(err.Error(), "prefix") {
			t.Errorf("%s: err = %v, want an error about prefix", body, err)
		}
	}
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestUserBoardSortSaved(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := SaveUserTheme("nord"); err != nil {
		t.Fatal(err)
	}
	if err := SaveUserBoardSort("manual"); err != nil {
		t.Fatal(err)
	}
	if p := LoadUserPrefs(); p.BoardSort != "manual" || p.Theme != "nord" {
		t.Fatalf("prefs = %+v, want board_sort manual and the theme kept", p)
	}
}

func TestUserCommandBarRoundTrips(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := SaveUserTheme("nord"); err != nil {
		t.Fatal(err)
	}
	if err := SaveUserCommandBar("full"); err != nil {
		t.Fatal(err)
	}
	if p := LoadUserPrefs(); p.CommandBar != "full" || p.Theme != "nord" {
		t.Fatalf("prefs = %+v, want command_bar full and the theme kept", p)
	}
	path, _ := userConfigPath()
	raw, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(raw), `command_bar = "full"`) {
		t.Fatalf("config file = %q, %v; want command_bar = \"full\"", raw, err)
	}
}

func TestBoardCounterPreferenceIsSavedAndReloaded(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := SaveUserTheme("nord"); err != nil {
		t.Fatal(err)
	}
	if err := SaveUserBoardCounter("points"); err != nil {
		t.Fatal(err)
	}
	p := LoadUserPrefs()
	if p.BoardCounter != "points" || p.Theme != "nord" || p.Counter() != "points" {
		t.Fatalf("prefs = %+v, want board_counter points and the theme kept", p)
	}
}

func TestUnknownBoardCounterValueReadsAsCards(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if got := LoadUserPrefs().Counter(); got != "cards" {
		t.Fatalf("missing value reads %q, want cards", got)
	}
	if err := os.MkdirAll(filepath.Join(dir, "kb"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "kb", "config.toml"), "board_counter = \"bananas\"\n")
	if got := LoadUserPrefs().Counter(); got != "cards" {
		t.Fatalf("unknown value reads %q, want cards", got)
	}
}

func TestProjectConfigWithoutAutoMoveToDoneLoadsAsTrue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, path, "prefix = \"API\"\n")
	cfg, err := LoadConfig(path)
	if err != nil || !cfg.AutoMoveToDone {
		t.Fatalf("absent auto_move_to_done: %+v, %v; want true", cfg, err)
	}
	if cfg, _ := LoadConfig(filepath.Join(t.TempDir(), "none.toml")); !cfg.AutoMoveToDone {
		t.Fatal("missing file must default auto_move_to_done to true")
	}
}

func TestProjectConfigWithAutoMoveToDoneFalseLoadsAsFalse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, path, "auto_move_to_done = false\n")
	cfg, err := LoadConfig(path)
	if err != nil || cfg.AutoMoveToDone {
		t.Fatalf("auto_move_to_done = false: %+v, %v", cfg, err)
	}
	writeFile(t, path, "auto_move_to_done = true\n")
	if cfg, err = LoadConfig(path); err != nil || !cfg.AutoMoveToDone {
		t.Fatalf("auto_move_to_done = true: %+v, %v", cfg, err)
	}
}

func TestNonBooleanAutoMoveToDoneInProjectConfigIsAnErrorNamingFileAndValue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, path, "auto_move_to_done = \"no\"\n")
	_, err := LoadConfig(path)
	if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "no") {
		t.Fatalf("err = %v, want it to name the file and the value", err)
	}
}
