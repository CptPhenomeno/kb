package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/CptPhenomeno/kb/internal/core"
)

func gherkinCards() CardsConfig {
	c := defaultCards()
	c.Criteria, c.Tests = core.FormatGherkin, core.FormatGherkin
	return c
}

// focusPart moves the focus to the part of the entry being added in the
// active tab, by its field ID.
func focusPart(t *testing.T, m *Model, id string) {
	t.Helper()
	for _, i := range m.form.tabFields(m.form.tab) {
		if m.form.fieldAt(i).id == id {
			m.form.focus = i
			return
		}
	}
	t.Fatalf("no part %q on the tab:\n%s", id, screen(m))
}

func fillPart(t *testing.T, m *Model, id, text string) {
	t.Helper()
	focusPart(t, m, id)
	typeText(t, m, text)
}

func gherkinModel80(t *testing.T) *Model {
	t.Helper()
	m := newModelWith(t, sampleBoard(), 80, 24, withCards(gherkinCards()))
	press(t, m, "n")
	press(t, m, "ctrl+right")
	return m
}

func TestCriteriaTabAsksTheGherkinPartsAndSavesTheComposedLine(t *testing.T) {
	m, svc := newLiveModelWith(t, withCards(gherkinCards()))
	press(t, m, "n")
	typeText(t, m, "Fix build")
	answer(t, m, "situation", "s")
	answer(t, m, "motivation", "m")
	answer(t, m, "outcome", "o")
	press(t, m, "ctrl+right")
	s := screen(m)
	for _, want := range []string{"Dato:", "quando:", "allora:", "e:", "ma:"} {
		if !strings.Contains(s, want) {
			t.Fatalf("%q missing:\n%s", want, s)
		}
	}
	fillPart(t, m, "context", "a token")
	fillPart(t, m, "action", "it expires")
	fillPart(t, m, "outcome", "401")
	press(t, m, "enter")
	want, _ := core.ComposeCard(core.FormatGherkin, core.LangIT,
		map[string]string{"context": "a token", "action": "it expires", "outcome": "401"})
	if len(m.form.criteria) != 1 || m.form.criteria[0] != want {
		t.Fatalf("criteria = %q, want %q", m.form.criteria, want)
	}
	if m.form.fieldAt(m.form.focus).id != "context" || m.form.fieldAt(m.form.focus).value != "" {
		t.Fatalf("parts not cleared, focus on the first:\n%s", screen(m))
	}
	// A part left half-typed is composed when saving, with the tests tab too.
	press(t, m, "ctrl+right")
	fillPart(t, m, "context", "x")
	fillPart(t, m, "action", "y")
	fillPart(t, m, "outcome", "z")
	press(t, m, "ctrl+s")
	it, err := svc.Get(context.Background(), "KB-4")
	if err != nil {
		t.Fatalf("not created: %v\n%s", err, screen(m))
	}
	if len(it.Acceptance) != 1 || it.Acceptance[0].Text != want {
		t.Fatalf("acceptance = %+v", it.Acceptance)
	}
	if len(it.Tests) != 1 || it.Tests[0].Name != "Dato x, quando y, allora z" {
		t.Fatalf("tests = %+v", it.Tests)
	}
}

func TestEmptyOptionalPartsAreLeftOut(t *testing.T) {
	m := gherkinModel80(t)
	fillPart(t, m, "context", "a")
	fillPart(t, m, "action", "b")
	fillPart(t, m, "outcome", "c")
	fillPart(t, m, "but", "d")
	press(t, m, "enter")
	got := m.form.criteria[0]
	if got != "Dato a, quando b, allora c, ma d" || strings.Contains(got, ", e ") {
		t.Fatalf("line = %q", got)
	}
}

func TestMissingRequiredPartShowsRequiredAndFocusesIt(t *testing.T) {
	m := gherkinModel80(t)
	fillPart(t, m, "context", "a")
	fillPart(t, m, "outcome", "c")
	press(t, m, "enter")
	if len(m.form.criteria) != 0 {
		t.Fatalf("incomplete entry added: %q", m.form.criteria)
	}
	if m.form.fieldAt(m.form.focus).id != "action" || !strings.Contains(screen(m), "required") {
		t.Fatalf("no error on the missing part:\n%s", screen(m))
	}
	// Saving from another tab with a half-typed entry reports it as well.
	press(t, m, "ctrl+left")
	press(t, m, "ctrl+s")
	if m.form.tab != formCriteria || m.form.fieldAt(m.form.focus).id != "action" {
		t.Fatalf("save did not lead to the missing part:\n%s", screen(m))
	}
}

func TestBackspaceRemovesTheLastEntryWhenThePartsAreEmpty(t *testing.T) {
	m := gherkinModel80(t)
	for _, v := range []string{"1", "2"} {
		fillPart(t, m, "context", v)
		fillPart(t, m, "action", v)
		fillPart(t, m, "outcome", v)
		press(t, m, "enter")
	}
	focusPart(t, m, "context")
	press(t, m, "backspace")
	if len(m.form.criteria) != 1 {
		t.Fatalf("criteria = %q", m.form.criteria)
	}
	typeText(t, m, "x")
	focusPart(t, m, "action")
	press(t, m, "backspace")
	if len(m.form.criteria) != 1 {
		t.Fatalf("entry removed while typing: %q", m.form.criteria)
	}
}

func TestFreeCriteriaKeepTheSingleTextField(t *testing.T) {
	c := gherkinCards()
	c.Criteria, c.Tests = core.FormatFree, core.FormatFree
	m := newModelWith(t, sampleBoard(), 80, 24, withCards(c))
	press(t, m, "n", "ctrl+right")
	s := screen(m)
	if !strings.Contains(s, "acceptance") || strings.Contains(s, "Dato:") {
		t.Fatalf("free tab changed:\n%s", s)
	}
	if m.form.focus != fAcceptance {
		t.Fatalf("focus = %d", m.form.focus)
	}
}

func TestEditFormKeepsFreeCriteriaWhenGherkinIsConfigured(t *testing.T) {
	m := newModelWith(t, sampleBoard(), 160, 48, withCards(gherkinCards()))
	selectID(t, m, "KB-4")
	press(t, m, "e")
	if m.form == nil || strings.Contains(screen(m), "Dato:") {
		t.Fatalf("edit form changed:\n%s", screen(m))
	}
}

func TestGherkinEntryAt80x24(t *testing.T) {
	m := gherkinModel80(t)
	m.form.fields[fTitle].value = "Fix build"
	fillPart(t, m, "context", "a token")
	fillPart(t, m, "action", "it expires")
	fillPart(t, m, "outcome", "401")
	press(t, m, "enter")
	fillPart(t, m, "context", "a valid token")
	fillPart(t, m, "action", "it is used")
	if s := screen(m); strings.Contains(s, "$EDITOR") || !strings.Contains(s, "Dato a valid token, quando it is used, allora …") {
		t.Fatalf("bar or preview wrong:\n%s", s)
	}
	golden(t, "form_gherkin_criteria_80x24", screen(m))
}
