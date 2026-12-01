package cli

import (
	"context"
	"strings"
	"testing"
)

func wantLegacyError(t *testing.T, stderr, path string) {
	t.Helper()
	want := path + ": auto_move_forward was replaced by auto_move_to_done (parents now stop before done, not before any advance): rename the key"
	if !strings.Contains(stderr, want) {
		t.Fatalf("stderr = %q, want it to contain %q", stderr, want)
	}
}

func TestE2EListFailsWithTheRenameHintWhenProjectHasTheOldKey(t *testing.T) {
	e := newEnv(t)
	setProjectAutoMoveToDone(t, e, "auto_move_forward = false")
	_, errOut := e.fail(1, "list")
	wantLegacyError(t, errOut, projectConfigPath(e))
}

func TestE2EListFailsWithTheRenameHintWhenGlobalHasTheOldKey(t *testing.T) {
	e := newEnv(t)
	setProjectAutoMoveToDone(t, e, "auto_move_to_done = true")
	setGlobalAutoMoveToDone(t, "auto_move_forward = true")
	_, errOut := e.fail(1, "list")
	wantLegacyError(t, errOut, globalConfigPath())
}

func TestE2EConfigReadFailsWithTheRenameHint(t *testing.T) {
	e := newEnv(t)
	setProjectAutoMoveToDone(t, e, "auto_move_forward = false")
	_, errOut := e.fail(1, "config")
	wantLegacyError(t, errOut, projectConfigPath(e))
}

func TestE2ETUIStartFailsWithTheRenameHint(t *testing.T) {
	e := newEnv(t)
	setProjectAutoMoveToDone(t, e, "auto_move_forward = false")
	launched := false
	e.tui = func(context.Context, *Session) error { launched = true; return nil }
	_, errOut := e.fail(1)
	wantLegacyError(t, errOut, projectConfigPath(e))
	if launched {
		t.Fatal("the TUI was launched")
	}
}

func TestE2EConfigSetAndUnsetDoNotCheckTheOldKey(t *testing.T) {
	e := newEnv(t)
	setProjectAutoMoveToDone(t, e, "auto_move_forward = false")
	setGlobalAutoMoveToDone(t, "auto_move_forward = false")
	e.ok("config", "set", "auto_move_to_done", "true")
	e.ok("config", "set", "auto_move_to_done", "true", "--global")
	e.ok("config", "unset", "auto_move_to_done")
	e.ok("config", "unset", "auto_move_to_done", "--global")
}
