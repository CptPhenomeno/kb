package store

import (
	"os"
	"path/filepath"
	"testing"
)

const legacyHint = "auto_move_forward was replaced by auto_move_to_done (parents now stop before done, not before any advance): rename the key"

func writeProject(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLegacyKeyInProjectConfigIsAnError(t *testing.T) {
	automoveEnv(t)
	path := writeProject(t, "auto_move_forward = false\n")
	_, err := LoadConfig(path)
	if err == nil || err.Error() != path+": "+legacyHint {
		t.Fatalf("err = %v", err)
	}
}

func TestLegacyKeyWithNonBooleanValueIsTheSameError(t *testing.T) {
	automoveEnv(t)
	path := writeProject(t, "auto_move_forward = \"maybe\"\n")
	_, err := LoadConfig(path)
	if err == nil || err.Error() != path+": "+legacyHint {
		t.Fatalf("err = %v", err)
	}
}

func TestLegacyKeyNextToNewKeyIsStillAnError(t *testing.T) {
	automoveEnv(t)
	path := writeProject(t, "auto_move_to_done = true\nauto_move_forward = true\n")
	_, err := LoadConfig(path)
	if err == nil || err.Error() != path+": "+legacyHint {
		t.Fatalf("err = %v", err)
	}
}

func TestLegacyKeyInGlobalConfigIsAnErrorNamingTheGlobalFile(t *testing.T) {
	dir := automoveEnv(t)
	path := writeGlobal(t, dir, "auto_move_forward = false\n")
	_, _, err := ResolveAutoMoveToDone(projectConfig(t, ""))
	if err == nil || err.Error() != path+": "+legacyHint {
		t.Fatalf("err = %v", err)
	}
	// Same file also sets the new key: the old one still wins.
	writeGlobal(t, dir, "auto_move_to_done = true\nauto_move_forward = false\n")
	_, _, err = ResolveAutoMoveToDone(projectConfig(t, ""))
	if err == nil || err.Error() != path+": "+legacyHint {
		t.Fatalf("with new key: err = %v", err)
	}
}

func TestLegacyKeyInGlobalConfigFailsEvenWhenProjectDecides(t *testing.T) {
	dir := automoveEnv(t)
	path := writeGlobal(t, dir, "auto_move_forward = true\n")
	_, _, err := ResolveAutoMoveToDone(projectConfig(t, "auto_move_to_done = false\n"))
	if err == nil || err.Error() != path+": "+legacyHint {
		t.Fatalf("err = %v", err)
	}
}
