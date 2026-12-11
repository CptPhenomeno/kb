package store

import (
	"slices"
	"strings"
	"testing"

	"github.com/CptPhenomeno/kb/internal/core"
)

func TestCardsKeysTakeFormatsAndLanguagesFromCore(t *testing.T) {
	formats := core.CardFormats()
	for _, k := range CardsKeys {
		if k.Name == "cards.language" {
			if !slices.Equal(k.Allowed, core.CardLanguages()) {
				t.Fatalf("language allows %v, core defines %v", k.Allowed, core.CardLanguages())
			}
			continue
		}
		for _, a := range k.Allowed {
			if !slices.Contains(formats, a) {
				t.Fatalf("%s allows %q, which core does not define", k.Name, a)
			}
		}
	}
}

func TestCardsKeysKeepTheSpecSubsets(t *testing.T) {
	want := map[string][]string{
		"cards.epic":     {"epic-hypothesis", "free"},
		"cards.story":    {"user-story", "job-story", "free"},
		"cards.task":     {"job-story", "user-story", "free"},
		"cards.bug":      {"29119", "free"},
		"cards.subtask":  {"free"},
		"cards.criteria": {"gherkin", "free"},
		"cards.tests":    {"gherkin", "free"},
	}
	for name, w := range want {
		k, ok := CardsKeyByName(name)
		if !ok || !slices.Equal(k.Allowed, w) {
			t.Fatalf("%s = %v, want %v", name, k.Allowed, w)
		}
	}
}

func TestCardsKeyCannotAllowAFormatCoreDoesNotDefine(t *testing.T) {
	defer func() {
		r := recover()
		if r == nil || !strings.Contains(r.(string), "nope") {
			t.Fatalf("recover = %v", r)
		}
	}()
	formatKey("cards.x", "free", "nope")
}
