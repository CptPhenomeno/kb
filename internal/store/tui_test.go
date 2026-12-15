package store

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestTUIProjectWinsOverGlobal(t *testing.T) {
	dir := automoveEnv(t)
	writeGlobal(t, dir, "[tui]\nstart_view = \"activity\"\n")
	got, err := ResolveTUI(projectConfig(t, "[tui]\nstart_view = \"tree\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if v := got["tui.start_view"]; v.Value != "tree" || v.Source != "project" {
		t.Fatalf("start_view = %+v", v)
	}
}

func TestTUIGlobalOnly(t *testing.T) {
	dir := automoveEnv(t)
	writeGlobal(t, dir, "[tui]\nstart_view = \"activity\"\n")
	got, err := ResolveTUI(projectConfig(t, "prefix = \"KB\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if v := got["tui.start_view"]; v.Value != "activity" || v.Source != "global" {
		t.Fatalf("start_view = %+v", v)
	}
}

func TestTUIDefaultsWithoutSection(t *testing.T) {
	automoveEnv(t)
	got, err := ResolveTUI(projectConfig(t, "prefix = \"KB\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d keys", len(got))
	}
	if v := got["tui.start_view"]; v.Value != "board" || v.Source != "default" {
		t.Fatalf("start_view = %+v", v)
	}
	if v := got["tui.tree_collapsed"]; v.Value != "done" || v.Source != "default" {
		t.Fatalf("tree_collapsed = %+v", v)
	}
}

func TestTUIEachKeyHasItsOwnSource(t *testing.T) {
	dir := automoveEnv(t)
	writeGlobal(t, dir, "[tui]\nstart_view = \"tree\"\n")
	got, err := ResolveTUI(projectConfig(t, "[tui]\ntree_collapsed = \"all\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if v := got["tui.start_view"]; v.Value != "tree" || v.Source != "global" {
		t.Fatalf("start_view = %+v", v)
	}
	if v := got["tui.tree_collapsed"]; v.Value != "all" || v.Source != "project" {
		t.Fatalf("tree_collapsed = %+v", v)
	}
}

func TestTUIInvalidProjectValueNamesFileAndKey(t *testing.T) {
	automoveEnv(t)
	path := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, path, "[tui]\nstart_view = \"list\"\n")
	_, err := LoadConfig(path)
	if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "tui.start_view") {
		t.Fatalf("err = %v", err)
	}
}

func TestTUIUnknownProjectKeyNamesFileAndKey(t *testing.T) {
	automoveEnv(t)
	path := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, path, "[tui]\ncolors = \"red\"\n")
	_, err := LoadConfig(path)
	if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "tui.colors") {
		t.Fatalf("err = %v", err)
	}
}

func TestTUIInvalidGlobalValueIsAnErrorEvenWhenProjectWins(t *testing.T) {
	dir := automoveEnv(t)
	path := writeGlobal(t, dir, "[tui]\ntree_collapsed = \"half\"\n")
	_, err := ResolveTUI(projectConfig(t, "[tui]\ntree_collapsed = \"all\"\n"))
	if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "tui.tree_collapsed") {
		t.Fatalf("err = %v", err)
	}
}

func TestTUIUnknownGlobalKeyNamesFileAndKey(t *testing.T) {
	dir := automoveEnv(t)
	path := writeGlobal(t, dir, "[tui]\ncolors = \"red\"\n")
	_, err := ResolveTUI(projectConfig(t, "prefix = \"KB\"\n"))
	if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "tui.colors") {
		t.Fatalf("err = %v", err)
	}
}

func TestSaveUserPrefsKeepsTheTUISection(t *testing.T) {
	dir := automoveEnv(t)
	writeGlobal(t, dir, "[tui]\nstart_view = \"tree\"\n")
	if err := SaveUserTheme("nord"); err != nil {
		t.Fatal(err)
	}
	got, err := ResolveTUI(projectConfig(t, "prefix = \"KB\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if v := got["tui.start_view"]; v.Value != "tree" || v.Source != "global" {
		t.Fatalf("start_view = %+v", v)
	}
}
