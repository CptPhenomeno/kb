package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

func listStatusBoard(t *testing.T) *env {
	e := newEnv(t)
	for _, st := range []string{"todo", "doing", "review", "done", "backlog"} {
		e.ok("add", "task", st+" card", "--status", st)
	}
	return e
}

func TestCLIListStatusAcceptsCommaList(t *testing.T) {
	e := listStatusBoard(t)
	if got := e.ok("--quiet", "list", "--status", "todo,doing"); got != "KB-1\nKB-2\n" {
		t.Fatalf("list = %q", got)
	}
}

func TestCLIListStatusRepeatableWithPipeInJSON(t *testing.T) {
	e := listStatusBoard(t)
	var items []struct{ Status string }
	out := e.ok("--json", "list", "--status", "todo", "--status", "review|done")
	if err := json.Unmarshal([]byte(out), &items); err != nil {
		t.Fatal(err)
	}
	got := ""
	for _, it := range items {
		got += it.Status + " "
	}
	if got != "todo review done " {
		t.Fatalf("statuses = %q", got)
	}
}

func TestCLIListStatusSingleStatusUnchanged(t *testing.T) {
	e := listStatusBoard(t)
	if got := e.ok("--quiet", "list", "--status", "todo"); got != "KB-1\n" {
		t.Fatalf("list = %q", got)
	}
}

func TestCLIListStatusUnknownIsUsageError(t *testing.T) {
	e := listStatusBoard(t)
	_, errOut := e.fail(1, "list", "--status", "chiuso")
	if !strings.Contains(errOut, "chiuso") || !strings.Contains(errOut, "todo") {
		t.Fatalf("stderr = %q", errOut)
	}
}
