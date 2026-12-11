package store

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CptPhenomeno/kb/internal/core"
)

func TestCardsProjectWinsOverGlobalPerKey(t *testing.T) {
	dir := automoveEnv(t)
	writeGlobal(t, dir, "[cards]\nlanguage = \"en\"\nbug = \"free\"\n")
	cfg := projectConfig(t, "[cards]\nlanguage = \"it\"\n")
	got, err := ResolveCards(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if v := got["cards.language"]; v.Value != "it" || v.Source != "project" {
		t.Fatalf("language = %+v", v)
	}
	if v := got["cards.bug"]; v.Value != "free" || v.Source != "global" {
		t.Fatalf("bug = %+v", v)
	}
}

func TestCardsDefaultsWithoutSection(t *testing.T) {
	automoveEnv(t)
	got, err := ResolveCards(projectConfig(t, "prefix = \"KB\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"cards.language": "it", "cards.epic": "epic-brief", "cards.story": "user-story",
		"cards.task": "job-story", "cards.bug": "29119", "cards.subtask": "free",
		"cards.criteria": "gherkin", "cards.tests": "gherkin",
	}
	if len(got) != len(want) {
		t.Fatalf("got %d keys", len(got))
	}
	for k, w := range want {
		if got[k].Value != w || got[k].Source != "default" {
			t.Fatalf("%s = %+v, want %s default", k, got[k], w)
		}
	}
}

func TestCardsInvalidValueNamesFileAndKey(t *testing.T) {
	automoveEnv(t)
	path := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, path, "[cards]\ntask = \"storia\"\n")
	_, err := LoadConfig(path)
	if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "cards.task") {
		t.Fatalf("err = %v", err)
	}
}

func TestCardsInvalidGlobalValueIsAnErrorEvenWhenProjectWins(t *testing.T) {
	dir := automoveEnv(t)
	path := writeGlobal(t, dir, "[cards]\nlanguage = \"fr\"\n")
	_, err := ResolveCards(projectConfig(t, "[cards]\nlanguage = \"en\"\n"))
	if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "cards.language") {
		t.Fatalf("err = %v", err)
	}
}

func TestSetProjectCardsKeyKeepsCommentsAndOtherKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, path, "# board\nprefix = \"KB\"\n\n[cards] # formats\n# lang\nlanguage = \"it\" # note\ntask = \"free\"\n\n[other]\nlanguage = \"x\"\n")
	if err := SetProjectCardsKey(path, "cards.language", "en"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	want := "# board\nprefix = \"KB\"\n\n[cards] # formats\n# lang\nlanguage = \"en\" # note\ntask = \"free\"\n\n[other]\nlanguage = \"x\"\n"
	if string(b) != want {
		t.Fatalf("got %q", b)
	}
	if err := SetProjectCardsKey(path, "cards.epic", "free"); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(path)
	if !strings.Contains(string(b), "task = \"free\"\nepic = \"free\"\n\n[other]") {
		t.Fatalf("added in section: %q", b)
	}
	if err := UnsetProjectCardsKey(path, "cards.task"); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(path)
	if strings.Contains(string(b), "task") || !strings.Contains(string(b), "# note") {
		t.Fatalf("after unset: %q", b)
	}
}

func TestSetProjectCardsKeyCreatesTheSection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, path, "prefix = \"KB\"\n")
	if err := SetProjectCardsKey(path, "cards.bug", "free"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if string(b) != "prefix = \"KB\"\n\n[cards]\nbug = \"free\"\n" {
		t.Fatalf("got %q", b)
	}
	if _, err := LoadConfig(path); err != nil {
		t.Fatal(err)
	}
}

func TestSetUserCardsKeyKeepsOtherPreferences(t *testing.T) {
	dir := automoveEnv(t)
	writeGlobal(t, dir, "theme = \"nord\"\nauto_move_to_done = false\n")
	if err := SetUserCardsKey("cards.language", "en"); err != nil {
		t.Fatal(err)
	}
	if err := SetUserCardsKey("cards.bug", "free"); err != nil {
		t.Fatal(err)
	}
	if err := UnsetUserCardsKey("cards.bug"); err != nil {
		t.Fatal(err)
	}
	got, err := ResolveCards(projectConfig(t, ""))
	if err != nil || got["cards.language"].Value != "en" || got["cards.bug"].Source != "default" {
		t.Fatalf("got %+v, %v", got, err)
	}
	p := LoadUserPrefs()
	if p.Theme != "nord" || p.AutoMoveToDone == nil || *p.AutoMoveToDone {
		t.Fatalf("prefs lost: %+v", p)
	}
}

func TestCardsEpicHypothesisIsNoLongerAllowed(t *testing.T) {
	automoveEnv(t)
	path := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, path, "[cards]\nepic = \"epic-hypothesis\"\n")
	_, err := LoadConfig(path)
	if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "cards.epic") {
		t.Fatalf("err = %v", err)
	}
	if slices.Contains(core.CardFormats(), "epic-hypothesis") {
		t.Fatal("epic-hypothesis is still a format")
	}
}
