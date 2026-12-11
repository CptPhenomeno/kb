package core_test

import (
	"strings"
	"testing"

	"github.com/CptPhenomeno/kb/internal/core"
)

func flowSetup() core.CardSetup {
	return core.CardSetup{
		Language: core.LangIT,
		Formats: map[core.Type]string{
			core.TypeEpic: "epic-brief", core.TypeStory: "user-story", core.TypeTask: "job-story",
			core.TypeBug: "29119", core.TypeSubtask: "free",
		},
		Criteria: "gherkin", Tests: "gherkin",
		Items: []core.CardItem{
			{ID: "KB-1", Type: core.TypeEpic, Title: "Auth"},
			{ID: "KB-2", Type: core.TypeStory, Title: "Login"},
			{ID: "KB-3", Type: core.TypeTask, Title: "Token", Ref: "token"},
		},
		Tags: []string{"api"},
	}
}

func next(t *testing.T, a map[string]string) core.CardStep {
	t.Helper()
	st, err := core.NextCardStep(flowSetup(), a)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestFlowAsksInOrderForATask(t *testing.T) {
	a := map[string]string{}
	var ids []string
	answers := map[string]string{
		"type": "task", "parent": "KB-2", "title": "Validate",
		"field.situation": "arriva un token", "field.motivation": "verificarlo", "field.outcome": "rifiutare i scaduti",
		"field.notes": "", "tests.1.context": "un token scaduto", "tests.1.action": "lo presento",
		"tests.1.outcome": "ricevo 401", "tests.1.and": "", "tests.1.but": "", "tests.2.context": "",
		"points": "3", "priority": "", "tags": "api, new", "spec": "", "blocks": "",
	}
	for i := 0; i < 40; i++ {
		st := next(t, a)
		if st.Question == nil {
			d := st.Draft
			if d == nil {
				t.Fatal("neither question nor draft")
			}
			if d.Item.Description != "Quando arriva un token, voglio verificarlo, così da rifiutare i scaduti." {
				t.Fatalf("description = %q", d.Item.Description)
			}
			if len(d.Item.Tests) != 1 || d.Item.Tests[0].Name != "Dato un token scaduto, quando lo presento, allora ricevo 401" {
				t.Fatalf("tests = %+v", d.Item.Tests)
			}
			if d.Item.Parent != "KB-2" || d.Item.Points != 3 || strings.Join(d.Item.Tags, ",") != "api,new" {
				t.Fatalf("item = %+v", d.Item)
			}
			want := "type parent title field.situation field.motivation field.outcome field.notes tests.1.context tests.1.action tests.1.outcome tests.1.and tests.1.but tests.2.context points priority tags spec blocks"
			if strings.Join(ids, " ") != want {
				t.Fatalf("order:\n%s\nwant:\n%s", strings.Join(ids, " "), want)
			}
			return
		}
		ids = append(ids, st.Question.ID)
		v, ok := answers[st.Question.ID]
		if !ok {
			t.Fatalf("unexpected question %q", st.Question.ID)
		}
		a[st.Question.ID] = v
	}
	t.Fatal("no preview")
}

func TestFlowRepeatsAnInvalidAnswerWithTheReason(t *testing.T) {
	a := map[string]string{"type": "task", "parent": "", "title": "x"}
	for _, id := range []string{"field.situation", "field.motivation", "field.outcome", "field.notes"} {
		a[id] = "v"
	}
	a["tests.1.context"] = ""
	a["points"] = "4"
	q := next(t, a).Question
	if q == nil || q.ID != "points" || !strings.Contains(q.Error, "1, 2, 3, 5, 8, 13") {
		t.Fatalf("question = %+v", q)
	}
}

func TestFlowStoryParentOptionsAreOnlyEpics(t *testing.T) {
	q := next(t, map[string]string{"type": "story"}).Question
	if q == nil || q.ID != "parent" || len(q.Options) != 1 || q.Options[0].Value != "KB-1" {
		t.Fatalf("question = %+v", q)
	}
}

func TestFlowSkipsParentForEpicAndRequiresItForSubtask(t *testing.T) {
	if q := next(t, map[string]string{"type": "epic"}).Question; q == nil || q.ID != "title" {
		t.Fatalf("epic: %+v", q)
	}
	q := next(t, map[string]string{"type": "subtask", "parent": "KB-2"}).Question
	if q == nil || q.ID != "parent" || !strings.Contains(q.Error, "task or bug") {
		t.Fatalf("subtask: %+v", q)
	}
}

func TestFlowFreeFormatAsksOneDescription(t *testing.T) {
	q := next(t, map[string]string{"type": "subtask", "parent": "KB-3", "title": "x"}).Question
	if q == nil || q.ID != "field.text" {
		t.Fatalf("question = %+v", q)
	}
}

func TestFlowSameAnswersSameDraft(t *testing.T) {
	a := map[string]string{"type": "subtask", "parent": "KB-3", "title": "x", "field.text": "hi",
		"tests.1.context": "", "priority": "high", "tags": "", "spec": "", "blocks": ""}
	d1, d2 := next(t, a).Draft, next(t, a).Draft
	if d1 == nil || d1.Item.Description != "hi" || d1.Item.Priority != core.PriorityHigh || d2.Item.Description != d1.Item.Description {
		t.Fatalf("draft = %+v", d1)
	}
}

func TestSeverityQuestionDefaultsToMedium(t *testing.T) {
	for lang, want := range map[string]string{core.LangIT: "media", core.LangEN: "medium"} {
		setup := flowSetup()
		setup.Language = lang
		a := map[string]string{"type": "bug", "parent": "", "title": "Crash", "field.summary": "s",
			"field.environment": "e", "field.steps": "one", "field.expected": "x", "field.actual": "y"}
		st, err := core.NextCardStep(setup, a)
		if err != nil || st.Question == nil || st.Question.ID != "field.severity" {
			t.Fatalf("%s: step %+v, %v", lang, st, err)
		}
		if st.Question.Default != want {
			t.Fatalf("%s: default = %q, want %q", lang, st.Question.Default, want)
		}
		a["field.severity"] = ""
		st, err = core.NextCardStep(setup, a)
		if err != nil || (st.Question != nil && st.Question.ID == "field.severity") {
			t.Fatalf("%s: an empty answer must take the default: %+v, %v", lang, st, err)
		}
	}
}
