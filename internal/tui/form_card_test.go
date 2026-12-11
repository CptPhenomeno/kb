package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/CptPhenomeno/kb/internal/core"
)

// defaultCards is the shipped configuration: Italian, job stories for tasks,
// user stories for stories, a brief for epics and the 29119 template for bugs.
func defaultCards() CardsConfig {
	return CardsConfig{Language: core.LangIT, Formats: map[core.Type]string{
		core.TypeTask: core.FormatJobStory, core.TypeStory: core.FormatUserStory,
		core.TypeEpic: core.FormatEpicBrief, core.TypeBug: core.Format29119,
		core.TypeSubtask: core.FormatFree,
	}}
}

func withCards(c CardsConfig) func(*Options) {
	return func(o *Options) { o.Cards = func() CardsConfig { return c } }
}

func cardModel80(t *testing.T) *Model {
	t.Helper()
	m := newModelWith(t, sampleBoard(), 80, 24, withCards(defaultCards()))
	press(t, m, "n")
	if m.form == nil {
		t.Fatal("form did not open")
	}
	return m
}

// focusCard moves the focus to the card field with that ID.
func focusCard(t *testing.T, m *Model, id string) {
	t.Helper()
	i := m.form.cardIndex(id)
	if i < 0 {
		t.Fatalf("no card field %q:\n%s", id, screen(m))
	}
	m.form.focus = i
}

func answer(t *testing.T, m *Model, id, text string) {
	t.Helper()
	focusCard(t, m, id)
	typeText(t, m, text)
}

func TestDetailsTabShowsTheFormatFieldsPreviewAndNotes(t *testing.T) {
	m := newModelWith(t, sampleBoard(), 160, 48, withCards(defaultCards()))
	press(t, m, "n")
	s := screen(m)
	for _, want := range []string{"Quando:", "voglio:", "così da:", "Note:", "preview"} {
		if !strings.Contains(s, want) {
			t.Fatalf("%q missing:\n%s", want, s)
		}
	}
	if strings.Contains(s, "description") {
		t.Fatalf("free description shown next to the format fields:\n%s", s)
	}
	for _, bad := range []string{"situazione", "motivazione", "risultato"} {
		if strings.Contains(s, bad) {
			t.Fatalf("composition label %q shown as a field:\n%s", bad, s)
		}
	}
	answer(t, m, "situation", "the build fails")
	answer(t, m, "motivation", "see why")
	answer(t, m, "outcome", "fix it")
	if s := screen(m); !strings.Contains(s, "Quando the build fails, voglio see why, così da fix it.") {
		t.Fatalf("preview does not follow the answers:\n%s", s)
	}
	golden(t, "form_card_task_160x48", screen(m))
}

func TestTaskDetailsAt80x24ShowTheFieldsAndThePreview(t *testing.T) {
	m := cardModel80(t)
	m.form.fields[fTitle].value = "Fix build"
	answer(t, m, "situation", "the build fails")
	answer(t, m, "motivation", "see why")
	answer(t, m, "outcome", "fix it")
	assertReads(t, m)
	s := screen(m)
	for _, want := range []string{"Quando: the build fails", "così da: fix it▌", "preview", "Quando the build fails, voglio see why"} {
		if !strings.Contains(s, want) {
			t.Fatalf("%q missing:\n%s", want, s)
		}
	}
	golden(t, "form_card_task_80x24", s)
}

func TestPreviewMarksTheMissingAnswers(t *testing.T) {
	m := newModelWith(t, sampleBoard(), 160, 48, withCards(defaultCards()))
	press(t, m, "n")
	if s := screen(m); !strings.Contains(s, "Quando …, voglio …, così da ….") {
		t.Fatalf("empty preview:\n%s", s)
	}
}

func TestChangingTheTypeSwapsTheFieldsAndKeepsCommonAnswers(t *testing.T) {
	m := newModelWith(t, sampleBoard(), 160, 48, withCards(defaultCards()))
	press(t, m, "n")
	answer(t, m, "notes", "see the ticket")
	answer(t, m, "situation", "the build fails")
	m.form.focus = fType
	press(t, m, "right", "right") // task -> bug -> story
	s := screen(m)
	for _, want := range []string{"Come:", "voglio:", "così che:", "Note:", "see the ticket"} {
		if !strings.Contains(s, want) {
			t.Fatalf("%q missing after the switch:\n%s", want, s)
		}
	}
	if strings.Contains(s, "Quando:") || strings.Contains(s, "così da:") {
		t.Fatalf("task fields still shown:\n%s", s)
	}
	press(t, m, "left", "left") // back to task: its own answers come back
	s = screen(m)
	if !strings.Contains(s, "the build fails") || !strings.Contains(s, "see the ticket") {
		t.Fatalf("answers lost on the way back:\n%s", s)
	}
}

func TestBugFieldsAreAskedAsQuestions(t *testing.T) {
	m := cardModel80(t)
	m.form.focus = fType
	press(t, m, "right")
	focusCard(t, m, "summary")
	s := screen(m)
	if !strings.Contains(s, "Qual è il problema?") {
		t.Fatalf("bug question missing:\n%s", s)
	}
	golden(t, "form_card_bug_80x24", s)
	focusCard(t, m, "severity")
	if s := screen(m); !strings.Contains(s, "‹ media ›") {
		t.Fatalf("severity choice not offered with a middle default:\n%s", s)
	}
	press(t, m, "right")
	if m.form.fields[m.form.cardIndex("severity")].value != "bassa" {
		t.Fatalf("right did not change the choice")
	}
}

func TestFreeFormatKeepsTheFreeDescription(t *testing.T) {
	cfg := defaultCards()
	cfg.Formats[core.TypeTask] = core.FormatFree
	m := newModelWith(t, sampleBoard(), 160, 48, withCards(cfg))
	press(t, m, "n")
	s := screen(m)
	if !strings.Contains(s, "description") || strings.Contains(s, "Quando:") || strings.Contains(s, "preview") {
		t.Fatalf("free format must show only the description:\n%s", s)
	}
}

func TestWithoutCardsConfigTheDescriptionStaysFree(t *testing.T) {
	m := newModel(t, sampleBoard(), 160, 48)
	press(t, m, "n")
	if s := screen(m); !strings.Contains(s, "description") || strings.Contains(s, "preview") {
		t.Fatalf("no config must mean free:\n%s", s)
	}
}

func TestEpicFieldsScrollAt80x24WithoutBeingCut(t *testing.T) {
	m := cardModel80(t)
	m.form.focus = fType
	press(t, m, "right", "right", "right") // task -> bug -> story -> epic
	if got := m.form.fields[fType].value; got != "epic" {
		t.Fatalf("type = %s", got)
	}
	for _, id := range []string{"problem", "goal", "outcomes", "notes"} {
		focusCard(t, m, id)
		assertReads(t, m)
		s := screen(m)
		prompt := m.form.fields[m.form.focus].label
		if !strings.Contains(s, prompt) {
			t.Fatalf("focused field %q not visible:\n%s", prompt, s)
		}
		if !strings.Contains(s, "▌") {
			t.Fatalf("cursor of %q not visible:\n%s", id, s)
		}
	}
	golden(t, "form_card_epic_notes_80x24", screen(m))
}

func TestListFieldTakesOneEntryPerLine(t *testing.T) {
	m, svc := newLiveModelWith(t, withCards(defaultCards()))
	press(t, m, "n")
	typeText(t, m, "Brief")
	m.form.focus = fType
	press(t, m, "right", "right", "right")
	answer(t, m, "problem", "slow")
	answer(t, m, "goal", "fast")
	answer(t, m, "outcomes", "one")
	press(t, m, "enter") // a new entry, not a save
	if m.form == nil {
		t.Fatal("enter on a list field must add an entry, not save")
	}
	typeText(t, m, "two")
	press(t, m, "ctrl+s")
	it, err := svc.Get(context.Background(), "KB-4")
	if err != nil {
		t.Fatalf("not created: %v\n%s", err, screen(m))
	}
	if !strings.Contains(it.Description, "- one\n- two") {
		t.Fatalf("description = %q", it.Description)
	}
}

func TestSaveComposesTheDescription(t *testing.T) {
	m, svc := newLiveModelWith(t, withCards(defaultCards()))
	press(t, m, "n")
	typeText(t, m, "Fix build")
	answer(t, m, "situation", "the build fails")
	answer(t, m, "motivation", "see why")
	answer(t, m, "outcome", "fix it")
	answer(t, m, "notes", "ticket 12")
	press(t, m, "enter")
	it, err := svc.Get(context.Background(), "KB-4")
	if err != nil {
		t.Fatalf("not created: %v\n%s", err, screen(m))
	}
	want, _ := core.ComposeCard(core.FormatJobStory, core.LangIT, map[string]string{
		"situation": "the build fails", "motivation": "see why", "outcome": "fix it", "notes": "ticket 12"})
	if it.Description != want {
		t.Fatalf("description = %q, want %q", it.Description, want)
	}
}

func TestSaveWithMissingAnswersShowsThemInTheForm(t *testing.T) {
	m, svc := newLiveModelWith(t, withCards(defaultCards()))
	before := boardSize(t, svc)
	press(t, m, "n")
	typeText(t, m, "Fix build")
	answer(t, m, "situation", "the build fails")
	press(t, m, "ctrl+s")
	if m.form == nil || boardSize(t, svc) != before {
		t.Fatal("an incomplete card was created")
	}
	s := screen(m)
	if !strings.Contains(s, "✗") || !strings.Contains(s, "required") {
		t.Fatalf("missing answers not reported:\n%s", s)
	}
	if m.form.focus != m.form.cardIndex("motivation") {
		t.Fatalf("focus not on the first missing answer: %d", m.form.focus)
	}
}

func TestEditFormKeepsTheFreeDescription(t *testing.T) {
	m := newModelWith(t, sampleBoard(), 160, 48, withCards(defaultCards()))
	selectID(t, m, "KB-4")
	press(t, m, "e")
	s := screen(m)
	if !strings.Contains(s, "description") || !strings.Contains(s, "Exchange a valid refresh token") ||
		strings.Contains(s, "Quando:") || strings.Contains(s, "preview") {
		t.Fatalf("edit form changed:\n%s", s)
	}
}

func TestEditorHintOnlyWhereCtrlEWorks(t *testing.T) {
	bar := func(m *Model) string {
		lines := strings.Split(screen(m), "\n")
		return strings.Join(lines[len(lines)-3:], "\n")
	}
	m := newModelWith(t, sampleBoard(), 160, 48, withCards(defaultCards()))
	press(t, m, "n")
	if strings.Contains(bar(m), "ctrl+e") {
		t.Fatalf("ctrl+e hint shown with a card format:\n%s", bar(m))
	}
	m.form.focus = fType
	press(t, m, "right", "right", "right", "right") // subtask: free
	if !strings.Contains(bar(m), "ctrl+e") {
		t.Fatalf("ctrl+e hint missing for the free format:\n%s", bar(m))
	}
	press(t, m, "esc")
	selectID(t, m, "KB-4")
	press(t, m, "e")
	if !strings.Contains(bar(m), "ctrl+e") {
		t.Fatalf("ctrl+e hint missing in the edit form:\n%s", bar(m))
	}
}

func TestGuidedFormHidesTheEditorFromTheEnterLineAndTheHelp(t *testing.T) {
	enterLine := func(m *Model) string {
		lines := strings.Split(screen(m), "\n")
		return strings.Join(lines[len(lines)-3:], "\n")
	}
	m := newModelWith(t, sampleBoard(), 160, 48, withCards(defaultCards()))
	press(t, m, "n")
	if s := enterLine(m); strings.Contains(s, "$EDITOR") || !strings.Contains(s, "enter save · add") {
		t.Fatalf("guided enter line:\n%s", s)
	}
	m.openHelp()
	m.setHelpTab(3) // the form tab; "?" is typed text while a form is open
	if s := screen(m); !strings.Contains(s, "Create and edit form") || strings.Contains(s, "$EDITOR") || strings.Contains(s, "ctrl+e") {
		t.Fatalf("guided help mentions the editor:\n%s", s)
	}
	golden(t, "help_form_guided_160x48", screen(m))
	m.help = false
	m.form.focus = fType
	press(t, m, "right", "right", "right", "right") // subtask: free
	if s := enterLine(m); !strings.Contains(s, "enter save · $EDITOR · add") {
		t.Fatalf("free enter line:\n%s", s)
	}
	m.openHelp()
	m.setHelpTab(3) // the form tab; "?" is typed text while a form is open
	if s := screen(m); !strings.Contains(s, "ctrl+e") || !strings.Contains(s, "$EDITOR") {
		t.Fatalf("free help lost the editor:\n%s", s)
	}
}
