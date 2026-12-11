package core_test

import (
	"slices"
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

func TestPromptJobStoryItalianUsesCardWords(t *testing.T) {
	for id, want := range map[string]string{"situation": "Quando:", "motivation": "voglio:", "outcome": "così da:"} {
		q := next(t, jobStoryAnswers(id)).Question
		if q == nil || q.ID != "field."+id || q.Text != want {
			t.Errorf("%s: question = %+v, want text %q", id, q, want)
		}
	}
}

func TestPromptUserStoryEnglish(t *testing.T) {
	s := flowSetup()
	s.Language = core.LangEN
	s.Formats[core.TypeTask] = "user-story"
	a := map[string]string{"type": "task", "parent": "", "title": "x"}
	for _, w := range [][2]string{{"role", "As a:"}, {"goal", "I want:"}, {"benefit", "so that:"}} {
		st, err := core.NextCardStep(s, a)
		if err != nil {
			t.Fatal(err)
		}
		if st.Question.ID != "field."+w[0] || st.Question.Text != w[1] {
			t.Fatalf("question = %+v, want %q", st.Question, w[1])
		}
		a["field."+w[0]] = "v"
	}
}

func TestPromptsAreTheWordsBeforeEachField(t *testing.T) {
	want := map[string]map[string][]string{
		"user-story":      {"it": {"Come:", "voglio:", "così che:", "Note:"}, "en": {"As a:", "I want:", "so that:", "Notes:"}},
		"job-story":       {"it": {"Quando:", "voglio:", "così da:", "Note:"}, "en": {"When:", "I want to:", "so I can:", "Notes:"}},
		"epic-hypothesis": {"it": {"Per:", "che:", "la soluzione:", "è:", "che:", "A differenza di:", "la nostra soluzione:", "Risultati attesi", "Indicatori", "Note:"}, "en": {"For:", "who:", "the solution:", "is a:", "that:", "Unlike:", "our solution:", "Business outcomes", "Leading indicators", "Notes:"}},
		"29119":           {"it": {"Sommario:", "Ambiente:", "Passi per riprodurre", "Risultato atteso:", "Risultato effettivo:", "Gravità", "Note:"}, "en": {"Summary:", "Environment:", "Steps to reproduce", "Expected result:", "Actual result:", "Severity", "Notes:"}},
		"gherkin":         {"it": {"Dato:", "quando:", "allora:", "e:", "ma:"}, "en": {"Given:", "when:", "then:", "and:", "but:"}},
	}
	for format, byLang := range want {
		for lang, prompts := range byLang {
			fields, _ := core.CardFields(format, lang)
			var got []string
			for _, f := range fields {
				got = append(got, f.Prompt)
			}
			if !slices.Equal(got, prompts) {
				t.Errorf("%s/%s: prompts = %q, want %q", format, lang, got, prompts)
			}
		}
	}
}

func TestPromptGherkinEntryNumberPrecedesFirstPart(t *testing.T) {
	a := jobStoryAnswers("")
	for _, id := range []string{"situation", "motivation", "outcome", "notes"} {
		a["field."+id] = "v"
	}
	q := next(t, a).Question
	if q.ID != "tests.1.context" || q.Text != "Test 1 \u2014 Dato:" || !q.EndsList {
		t.Errorf("question = %+v", q)
	}
	a["tests.1.context"] = "c"
	if q = next(t, a).Question; q.Text != "quando:" {
		t.Errorf("second part = %q", q.Text)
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
