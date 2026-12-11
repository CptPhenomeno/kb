package core_test

import (
	"strings"
	"testing"

	"github.com/CptPhenomeno/kb/internal/core"
)

func jobStoryAnswers(upTo string) map[string]string {
	a := map[string]string{"type": "task", "parent": "", "title": "x"}
	for _, id := range []string{"situation", "motivation", "outcome"} {
		if id == upTo {
			break
		}
		a["field."+id] = "v"
	}
	return a
}

func TestPromptJobStoryItalianShowsTemplateAndQuestion(t *testing.T) {
	want := map[string][2]string{
		"situation":  {"Quando ___, voglio …, così da ….", "In quale situazione ti trovi quando ti serve?"},
		"motivation": {"Quando …, voglio ___, così da ….", "Cosa vuoi poter fare in quella situazione?"},
		"outcome":    {"Quando …, voglio …, così da ___.", "Quale risultato vuoi ottenere?"},
	}
	for id, w := range want {
		q := next(t, jobStoryAnswers(id)).Question
		if q == nil || q.ID != "field."+id {
			t.Fatalf("%s: question = %+v", id, q)
		}
		if !strings.Contains(q.Text, w[0]) || !strings.Contains(q.Text, w[1]) {
			t.Errorf("%s: text = %q, want %q and %q", id, q.Text, w[0], w[1])
		}
	}
}

func TestPromptUserStoryEnglish(t *testing.T) {
	s := flowSetup()
	s.Language = core.LangEN
	s.Formats[core.TypeTask] = "user-story"
	st, err := core.NextCardStep(s, map[string]string{"type": "task", "parent": "", "title": "x"})
	if err != nil {
		t.Fatal(err)
	}
	q := st.Question
	if !strings.Contains(q.Text, "As a ___, I want …, so that ….") || strings.Contains(q.Text, "Come") {
		t.Errorf("text = %q", q.Text)
	}
}

func TestPromptEveryFieldHasAGuideInBothLanguages(t *testing.T) {
	for _, format := range core.CardFormats() {
		if format == core.FormatFree {
			continue
		}
		for _, lang := range core.CardLanguages() {
			fields, _ := core.CardFields(format, lang)
			for _, f := range fields {
				if len(strings.Fields(f.Prompt)) < 3 || f.Prompt == f.Label {
					t.Errorf("%s/%s/%s: prompt %q", format, lang, f.ID, f.Prompt)
				}
			}
		}
	}
}

func TestPromptGherkinEntriesAreNumberedAndNatural(t *testing.T) {
	a := jobStoryAnswers("")
	for _, id := range []string{"situation", "motivation", "outcome", "notes"} {
		a["field."+id] = "v"
	}
	q := next(t, a).Question
	if q.ID != "tests.1.context" || !strings.Contains(q.Text, "Test 1") ||
		!strings.Contains(q.Text, "Dato ___, quando …, allora ….") || !strings.Contains(q.Text, "contesto") {
		t.Errorf("text = %q", q.Text)
	}
	if strings.Contains(q.Text, "(empty") || strings.Contains(q.Text, "optional") {
		t.Errorf("hint left in text: %q", q.Text)
	}
}

func priorityAnswers(ans string) map[string]string {
	a := jobStoryAnswers("")
	for _, id := range []string{"situation", "motivation", "outcome", "notes"} {
		a["field."+id] = "v"
	}
	a["tests.1.context"] = ""
	a["points"] = ""
	a["priority"] = ans
	return a
}

func TestPriorityAcceptsInitials(t *testing.T) {
	for in, want := range map[string]core.Priority{"h": core.PriorityHigh, "M": core.PriorityMedium, "l": core.PriorityLow, "High": core.PriorityHigh} {
		a := priorityAnswers(in)
		a["tags"], a["spec"], a["blocks"] = "", "", ""
		st := next(t, a)
		if st.Draft == nil || st.Draft.Item.Priority != want {
			t.Fatalf("%q: step = %+v", in, st)
		}
	}
}

func TestPriorityWrongInitialAsksAgain(t *testing.T) {
	q := next(t, priorityAnswers("x")).Question
	if q == nil || q.ID != "priority" || !strings.Contains(q.Error, "h, m, l") {
		t.Fatalf("question = %+v", q)
	}
}
