package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cardJSON runs kb card --json with the answers as the JSON object on stdin.
func (e *env) cardJSON(answers string, args ...string) (map[string]any, string, int) {
	e.t.Helper()
	out, errOut, code := e.run(answers, append([]string{"card", "--json"}, args...)...)
	var m map[string]any
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		e.t.Fatalf("not JSON (exit %d): %q\n%s", code, out, errOut)
	}
	return m, errOut, code
}

func questionOf(t *testing.T, m map[string]any) map[string]any {
	t.Helper()
	q, ok := m["question"].(map[string]any)
	if !ok {
		t.Fatalf("no question in %v", m)
	}
	return q
}

func TestCardJSONWithoutAnswersReturnsTheFirstQuestion(t *testing.T) {
	e := cardEnv(t)
	m, _, code := e.cardJSON("")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	q := questionOf(t, m)
	for _, k := range []string{"id", "text", "kind", "options", "default", "error"} {
		if _, ok := q[k]; !ok {
			t.Errorf("missing key %q in %v", k, q)
		}
	}
	if q["id"] != "type" || q["kind"] != "choice" {
		t.Fatalf("question = %v", q)
	}
	opts := q["options"].([]any)
	if len(opts) == 0 || opts[0].(map[string]any)["value"] == nil {
		t.Fatalf("options = %v", opts)
	}
}

func TestCardJSONInvalidAnswerRepeatsTheQuestionWithError(t *testing.T) {
	e := cardEnv(t)
	m, _, code := e.cardJSON(`{"type":"wizard"}`)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	q := questionOf(t, m)
	if q["id"] != "type" || q["error"] == "" {
		t.Fatalf("question = %v", q)
	}
}

// completeAnswers answer every question of a task in the default setup.
const completeAnswers = `{"type":"task","parent":"KB-2","title":"Validate token",` +
	`"field.situation":"arriva un token","field.motivation":"verificarlo","field.outcome":"rifiutare gli scaduti","field.notes":"",` +
	`"tests.1.context":"un token scaduto","tests.1.action":"lo presento","tests.1.outcome":"ricevo 401","tests.1.and":"","tests.1.but":"",` +
	`"tests.2.context":"","points":"3","priority":"","tags":"","spec":"","blocks":""}`

func TestCardJSONCompleteAnswersGiveThePreviewAndWriteNothing(t *testing.T) {
	e := cardEnv(t)
	m, _, code := e.cardJSON(completeAnswers)
	if code != 0 {
		t.Fatalf("exit %d: %v", code, m)
	}
	if m["type"] != "task" || m["title"] != "Validate token" || m["parent"] != "KB-2" {
		t.Fatalf("preview = %v", m)
	}
	if !strings.Contains(m["description"].(string), "Quando arriva un token, voglio verificarlo") {
		t.Fatalf("description = %v", m["description"])
	}
	for _, k := range []string{"acceptance", "tests", "blocks", "tags", "status", "priority"} {
		if _, ok := m[k]; !ok {
			t.Errorf("preview lacks %q", k)
		}
	}
	e.fail(2, "show", "KB-3")
}

func TestCardJSONConfirmCreatesTheItemAndPrintsKbAddJSON(t *testing.T) {
	e := cardEnv(t)
	ans := strings.TrimSuffix(completeAnswers, "}") + `,"confirm":true}`
	m, _, code := e.cardJSON(ans)
	if code != 0 {
		t.Fatalf("exit %d: %v", code, m)
	}
	if m["id"] != "KB-3" || m["status"] != "backlog" {
		t.Fatalf("created = %v", m)
	}
	shown := e.jsonOf("show", "KB-3")
	if shown["description"] != m["description"] {
		t.Fatalf("description differs:\n%v\n%v", shown["description"], m["description"])
	}
}

func TestCardJSONAnswersFileAndYAML(t *testing.T) {
	e := cardEnv(t)
	f := filepath.Join(t.TempDir(), "a.json")
	ans := strings.TrimSuffix(completeAnswers, "}") + `,"confirm":true}`
	if err := os.WriteFile(f, []byte(ans), 0o600); err != nil {
		t.Fatal(err)
	}
	out, errOut, code := e.run("", "card", "--json", "--answers", f, "--yaml")
	if code != 0 || !strings.Contains(out, "items:") || !strings.Contains(out, "title: Validate token") {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	e.fail(2, "show", "KB-3")
}

func TestCardJSONFlagsPreAnswerQuestions(t *testing.T) {
	e := cardEnv(t)
	m, _, _ := e.cardJSON("", "--type", "task", "--parent", "KB-2")
	if q := questionOf(t, m); q["id"] != "title" {
		t.Fatalf("question = %v", q)
	}
}

func TestCardFormatsJSONPrintsTemplatesAndKeywords(t *testing.T) {
	e := cardEnv(t)
	out := e.ok("card", "--formats", "--json")
	var m struct {
		Language string `json:"language"`
		Types    map[string]struct {
			Format string           `json:"format"`
			Fields []map[string]any `json:"fields"`
		} `json:"types"`
		Criteria struct {
			Format string           `json:"format"`
			Fields []map[string]any `json:"fields"`
		} `json:"criteria"`
		Tests struct {
			Format string           `json:"format"`
			Fields []map[string]any `json:"fields"`
		} `json:"tests"`
	}
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if m.Language != "it" || m.Types["task"].Format != "job-story" || m.Types["epic"].Format != "epic-brief" {
		t.Fatalf("formats = %+v", m)
	}
	if m.Tests.Format != "gherkin" || len(m.Tests.Fields) == 0 || m.Tests.Fields[0]["label"] != "Dato" {
		t.Fatalf("tests = %+v", m.Tests)
	}
	if len(m.Types["task"].Fields) == 0 {
		t.Fatal("no task fields")
	}
}

// The same answers, one at a time through --json, compose the same card as
// the terminal.
func TestCardJSONOneAtATimeMatchesTheTerminal(t *testing.T) {
	term := cardEnv(t)
	in := answers("task", "KB-2", "Validate token",
		"arriva un token", "verificarlo", "rifiutare gli scaduti", "",
		"un token scaduto", "lo presento", "ricevo 401", "", "",
		"", "3", "", "", "", "", "y")
	if _, errOut, code := term.card(in); code != 0 {
		t.Fatalf("terminal exit %d\n%s", code, errOut)
	}
	want := term.jsonOf("show", "KB-3")

	agent := cardEnv(t)
	given := map[string]any{}
	for i := 0; ; i++ {
		if i > 60 {
			t.Fatal("the flow does not end")
		}
		raw, _ := json.Marshal(given)
		m, _, code := agent.cardJSON(string(raw))
		if code != 0 {
			t.Fatalf("exit %d: %v", code, m)
		}
		if _, ok := m["question"]; !ok {
			break
		}
		q := questionOf(t, m)
		id := q["id"].(string)
		if q["error"] != "" {
			t.Fatalf("unexpected error on %s: %v", id, q["error"])
		}
		given[id] = scripted[id]
	}
	given["confirm"] = true
	raw, _ := json.Marshal(given)
	if _, _, code := agent.cardJSON(string(raw)); code != 0 {
		t.Fatal("create failed")
	}
	got := agent.jsonOf("show", "KB-3")
	for _, k := range []string{"description", "acceptance", "tests", "points", "priority", "title", "parent"} {
		a, _ := json.Marshal(want[k])
		b, _ := json.Marshal(got[k])
		if string(a) != string(b) {
			t.Errorf("%s differs:\n%s\n%s", k, a, b)
		}
	}
}

var scripted = map[string]string{
	"type": "task", "parent": "KB-2", "title": "Validate token",
	"field.situation": "arriva un token", "field.motivation": "verificarlo", "field.outcome": "rifiutare gli scaduti",
	"tests.1.context": "un token scaduto", "tests.1.action": "lo presento", "tests.1.outcome": "ricevo 401",
	"points": "3",
}

func TestCardFormatsTextListsPromptsNotLabels(t *testing.T) {
	e := cardEnv(t)
	out := e.ok("card", "--formats")
	for _, want := range []string{
		"Qual è il problema?", "Dove l'hai rilevato?", "Come si riproduce?",
		"Cosa ti aspettavi?", "Cosa è successo invece?", "Quanto è grave?",
		"Come:", "voglio:", "così che:", "Quando:", "così da:",
		"Problema:", "Obiettivo:", "Risultati attesi", "Dato:", "quando:",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing prompt %q in\n%s", want, out)
		}
	}
	for _, bad := range []string{"Sommario", "ruolo", "situazione", "beneficio"} {
		if strings.Contains(out, bad) {
			t.Errorf("label %q still listed in\n%s", bad, out)
		}
	}
}

func TestCardFormatsTextFollowsEnglishLanguage(t *testing.T) {
	e := cardEnv(t)
	e.ok("config", "set", "cards.language", "en")
	out := e.ok("card", "--formats")
	if !strings.Contains(out, "language  en") || strings.Contains(out, "Quando:") || strings.Contains(out, "Qual è") {
		t.Fatalf("not english:\n%s", out)
	}
	if !strings.Contains(out, "When:") {
		t.Fatalf("no english prompt:\n%s", out)
	}
}
