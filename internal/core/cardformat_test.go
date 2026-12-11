package core_test

import (
	"strings"
	"testing"

	"github.com/CptPhenomeno/kb/internal/core"
)

func TestComposeJobStoryItalian(t *testing.T) {
	got, err := core.ComposeCard("job-story", "it", map[string]string{
		"situation": "ho le risposte", "motivation": "comporre il testo", "outcome": "avere lo stesso testo",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "Quando ho le risposte, voglio comporre il testo, così da avere lo stesso testo."
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestComposeGherkinEnglishWithAnd(t *testing.T) {
	got, err := core.ComposeCard("gherkin", "en", map[string]string{
		"context": "a user", "action": "logs in", "outcome": "a session opens", "and": "an event is logged",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "Given a user, when logs in, then a session opens, and an event is logged"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestCompose29119NumberedSteps(t *testing.T) {
	got, err := core.ComposeCard("29119", "it", map[string]string{
		"summary": "crash", "environment": "linux", "steps": "apri\nclicca\nchiudi",
		"expected": "nessun crash", "actual": "crash", "severity": "alta",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"Sommario", "Ambiente", "Passi per riprodurre", "Risultato atteso", "Risultato effettivo", "Gravità"} {
		if !strings.Contains(got, h+"\n") {
			t.Errorf("missing heading %q in %q", h, got)
		}
	}
	if !strings.Contains(got, "1. apri\n2. clicca\n3. chiudi") {
		t.Errorf("steps not numbered: %q", got)
	}
}

func TestComposeNotesAfterBlankLine(t *testing.T) {
	got, err := core.ComposeCard("user-story", "en", map[string]string{
		"role": "dev", "goal": "x", "benefit": "y", "notes": "see docs",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "As a dev, I want x, so that y.\n\nNotes\nsee docs"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	got, _ = core.ComposeCard("user-story", "it", map[string]string{
		"role": "dev", "goal": "x", "benefit": "y", "notes": "vedi",
	})
	if !strings.HasSuffix(got, "\n\nNote\nvedi") {
		t.Fatalf("got %q", got)
	}
}

func TestComposeFreeAsIs(t *testing.T) {
	got, err := core.ComposeCard("free", "it", map[string]string{"text": "  testo libero\nriga due "})
	if err != nil {
		t.Fatal(err)
	}
	if got != "  testo libero\nriga due " {
		t.Fatalf("got %q", got)
	}
}

func TestComposeEpicBriefItalian(t *testing.T) {
	got, err := core.ComposeCard("epic-brief", "it", map[string]string{
		"problem": "p", "goal": "g", "outcomes": "uno\ndue", "notes": "n",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "Problema\np\n\nObiettivo\ng\n\nRisultati attesi\n- uno\n- due\n\nNote\nn"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestComposeEpicBriefEnglishHeadings(t *testing.T) {
	got, err := core.ComposeCard("epic-brief", "en", map[string]string{"problem": "p", "goal": "g", "outcomes": "a"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "Problem\np\n\nGoal\ng\n\nExpected outcomes\n- a"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
