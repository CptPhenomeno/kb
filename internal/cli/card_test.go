package cli

import (
	"strings"
	"testing"
)

// answers joins the lines a person would type.
func answers(lines ...string) string { return strings.Join(lines, "\n") + "\n" }

// card runs kb card on an interactive terminal fed with stdin.
func (e *env) card(stdin string, args ...string) (string, string, int) {
	e.t.Helper()
	e.tty = true
	defer func() { e.tty = false }()
	return e.run(stdin, append([]string{"card"}, args...)...)
}

func cardEnv(t *testing.T) *env {
	e := newEnv(t)
	e.ok("add", "epic", "Auth epic")
	e.ok("add", "story", "Login story", "--parent", "KB-1")
	return e
}

func TestCardTaskComposesJobStoryAndGherkinTests(t *testing.T) {
	e := cardEnv(t)
	in := answers("task", "KB-2", "Validate token",
		"arriva un token", "verificarlo", "rifiutare gli scaduti", "",
		"un token scaduto", "lo presento", "ricevo 401", "", "",
		"", // end of tests
		"3", "", "", "", "", "y")
	out, errOut, code := e.card(in)
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	if !strings.Contains(out, "created KB-3 (task)") {
		t.Fatalf("stdout = %q", out)
	}
	show := e.ok("show", "KB-3")
	for _, want := range []string{
		"Quando arriva un token, voglio verificarlo, così da rifiutare gli scaduti.",
		"Dato un token scaduto, quando lo presento, allora ricevo 401",
	} {
		if !strings.Contains(show, want) {
			t.Fatalf("missing %q in\n%s", want, show)
		}
	}
}

func TestCardInvalidPointsRepeatTheQuestionWithTheReason(t *testing.T) {
	e := cardEnv(t)
	in := answers("a", "b", "c", "", "", "4", "3", "", "", "", "", "y")
	out, errOut, code := e.card(in, "--type", "task", "--parent", "KB-2", "--title", "P")
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	if !strings.Contains(errOut, "1, 2, 3, 5, 8, 13") {
		t.Fatalf("no reason in %q", errOut)
	}
	if got := e.jsonOf("show", "KB-3")["points"]; got != 3.0 {
		t.Fatalf("points = %v", got)
	}
}

func TestCardFlagsSkipTheirQuestions(t *testing.T) {
	e := cardEnv(t)
	_, errOut, _ := e.card("", "--type", "task", "--parent", "KB-2")
	if strings.Contains(errOut, "Type (") || strings.Contains(errOut, "Parent (") {
		t.Fatalf("asked a prefilled question:\n%s", errOut)
	}
	if !strings.Contains(errOut, "Title") {
		t.Fatalf("title not asked:\n%s", errOut)
	}
}

func TestCardStoryParentChoicesAreOnlyEpics(t *testing.T) {
	e := cardEnv(t)
	_, errOut, _ := e.card(answers("story"))
	if !strings.Contains(errOut, "Auth epic") || strings.Contains(errOut, "Login story") {
		t.Fatalf("parent options:\n%s", errOut)
	}
}

func TestCardWritesNothingWithoutConfirmation(t *testing.T) {
	e := cardEnv(t)
	e.ok("config", "set", "cards.epic", "free")
	in := answers("epic", "Billing", "", "", "", "", "", "", "n")
	out, errOut, code := e.card(in)
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	if strings.Contains(e.ok("list"), "Billing") {
		t.Fatalf("item written:\n%s", e.ok("list"))
	}
}

func TestCardYamlPrintsAnItemValidForImportDryRun(t *testing.T) {
	e := cardEnv(t)
	e.ok("config", "set", "cards.task", "free")
	e.ok("config", "set", "cards.tests", "free")
	in := answers("do it", "a test", "", "", "y")
	out, errOut, code := e.card(in, "--type", "task", "--parent", "KB-2", "--title", "Do it", "--points", "2",
		"--prio", "high", "--tag", "api", "--spec", "SPEC.md", "--yaml")
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	if strings.Contains(e.ok("list"), "Do it") {
		t.Fatal("--yaml must not create the item")
	}
	got, errOut, code := e.run(out, "import", "-", "--dry-run")
	if code != 0 {
		t.Fatalf("import --dry-run exit %d\n%s\n%s\nyaml:\n%s", code, got, errOut, out)
	}
	if !strings.Contains(out, "a test") || !strings.Contains(out, "parent: KB-2") {
		t.Fatalf("yaml:\n%s", out)
	}
}

func TestCardWithoutTerminalIsAUsageError(t *testing.T) {
	e := cardEnv(t)
	_, errOut, code := e.run("task\n", "card")
	if code != 1 || !strings.Contains(errOut, "usage: kb card") || !strings.Contains(errOut, "terminal") {
		t.Fatalf("exit %d stderr %q", code, errOut)
	}
}

func TestCardBugSeverityPromptShowsTheMediumDefault(t *testing.T) {
	e := cardEnv(t)
	out, errOut, _ := e.card(answers("bug", "", "Crash", "s", "e", "one", "", "x", "y", ""))
	if out += errOut; !strings.Contains(out, "[media]") {
		t.Fatalf("severity default not shown:\n%s", out)
	}
}
