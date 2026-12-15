package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// codeIn returns the code of a markdown document: fenced blocks and
// inline code spans.
func codeIn(doc string) []string {
	var out []string
	for _, m := range regexp.MustCompile("(?s)```[a-z]*\n(.*?)```").FindAllStringSubmatch(doc, -1) {
		out = append(out, m[1])
	}
	prose := regexp.MustCompile("(?s)```.*?```").ReplaceAllString(doc, "")
	for _, m := range regexp.MustCompile("`([^`\n]+)`").FindAllStringSubmatch(prose, -1) {
		out = append(out, m[1])
	}
	return out
}

func TestReadmeCommandsExist(t *testing.T) {
	data, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	root := (&cli{app: DefaultApp()}).rootCmd()
	cmdRe := regexp.MustCompile(`(?m)(?:^|[\s$|(])kb ([a-z][a-z-]*)`)
	seen := map[string]bool{}
	for _, code := range codeIn(string(data)) {
		for _, m := range cmdRe.FindAllStringSubmatch(code, -1) {
			name := m[1]
			if seen[name] {
				continue
			}
			seen[name] = true
			if c, _, err := root.Find([]string{name}); err != nil || c == root {
				t.Errorf("README uses `kb %s`, which is not a command", name)
			}
		}
	}
	for _, must := range []string{"init", "guide", "import", "next", "move"} {
		if !seen[must] {
			t.Errorf("README does not show `kb %s`", must)
		}
	}
}

// docs/cli-json.md documents every field of the item JSON.
func TestCLIJSONDocumentsEveryItemField(t *testing.T) {
	data, err := os.ReadFile("../../docs/cli-json.md")
	if err != nil {
		t.Fatal(err)
	}
	e := newEnv(t)
	e.ok("add", "task", "Documented", "--test", "a", "--accept", "b")
	for key := range e.jsonOf("show", "KB-1") {
		if !strings.Contains(string(data), `"`+key+`"`) {
			t.Errorf("docs/cli-json.md does not document the item field %q", key)
		}
	}
}

// The guide is pasted into CLAUDE.md or AGENTS.md: lists must be markdown
// lists, not lines that a renderer joins into one paragraph.
func TestGuideIsPasteableMarkdown(t *testing.T) {
	e := newEnv(t)
	out := e.ok("guide")
	if !strings.HasPrefix(out, "# ") {
		t.Fatal("the guide does not start with a markdown heading")
	}
	for code := 0; code <= 5; code++ {
		if !regexp.MustCompile(`(?m)^- ` + string(rune('0'+code)) + ` `).MatchString(out) {
			t.Errorf("exit code %d is not a markdown list item", code)
		}
	}
	for _, want := range []string{"items:", "children:", "kb list --stale", "kb log --follow"} {
		if !strings.Contains(out, want) {
			t.Errorf("guide does not mention %q", want)
		}
	}
}

// The plan example of the guide imports as it is.
func TestGuidePlanExampleImports(t *testing.T) {
	e := newEnv(t)
	out := e.ok("guide")
	_, rest, ok := strings.Cut(out, "## Plan format")
	if !ok {
		t.Fatal("the guide has no plan format section")
	}
	var plan []string
	for _, l := range strings.Split(rest, "\n") {
		if strings.HasPrefix(l, "## ") {
			break
		}
		if strings.HasPrefix(l, "    ") {
			plan = append(plan, strings.TrimPrefix(l, "    "))
		}
	}
	path := filepath.Join(t.TempDir(), "plan.yaml")
	if err := os.WriteFile(path, []byte(strings.Join(plan, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.ok("import", path)
	if got := e.ok("list", "--quiet"); strings.Count(got, "KB-") != 4 {
		t.Fatalf("the plan example created %q, want 4 items", got)
	}
}

// The guide lists the accept edit and rm commands.
func TestGuideDocumentsAcceptEditAndRm(t *testing.T) {
	e := newEnv(t)
	out := e.ok("guide")
	for _, want := range []string{`kb accept <id> edit <n> "<text>"`, "kb accept <id> rm <n>"} {
		if !strings.Contains(out, want) {
			t.Errorf("guide does not list %q", want)
		}
	}
}

// The accept usage line lists the edit and rm actions.
func TestAcceptUsageListsEditAndRm(t *testing.T) {
	cmd := (&cli{app: DefaultApp()}).acceptCmd()
	for _, want := range []string{"edit <n> <text>", "rm <n>"} {
		if !strings.Contains(cmd.UseLine(), want) {
			t.Errorf("accept usage %q does not list %q", cmd.UseLine(), want)
		}
	}
}

// docs/cli-json.md documents the acceptance event fields and rules.
func TestCLIJSONDocumentsAcceptanceEvents(t *testing.T) {
	data, err := os.ReadFile("../../docs/cli-json.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"edited"`, `"old"`, `"removed"`, `"added"`, "blank", "duplicate"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("docs/cli-json.md does not mention %s in the acceptance event", want)
		}
	}
}

// The guide lists the test edit and rm commands, and docs/cli-json.md the
// test event fields.
func TestGuideAndDocsDocumentTestEditAndRm(t *testing.T) {
	e := newEnv(t)
	out := e.ok("guide")
	for _, want := range []string{`kb test <id> edit <n> "<name>"`, "kb test <id> rm <n>"} {
		if !strings.Contains(out, want) {
			t.Errorf("guide does not list %q", want)
		}
	}
	data, err := os.ReadFile("../../docs/cli-json.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "`test <id> edit`") || !strings.Contains(string(data), "`test <id> rm`") {
		t.Error("docs/cli-json.md does not document the test event fields")
	}
}

// The guide explains which types kb next accepts, the order and --claim.
func TestGuideMentionsStoryAndEpicForNext(t *testing.T) {
	e := newEnv(t)
	out := e.ok("guide")
	for _, want := range []string{"epic", "story", "review first", "heaviest chain", "--claim"} {
		if !strings.Contains(out, want) {
			t.Errorf("guide does not explain kb next: missing %q", want)
		}
	}
}

// The next help lists the admitted types, and the docs describe the rules.
func TestNextHelpListsTypesAndDocsDescribeNext(t *testing.T) {
	cmd := (&cli{app: DefaultApp()}).nextCmd()
	if want := "Show (and optionally claim) the next available item (tasks and bugs by default)"; cmd.Short != want {
		t.Errorf("next short = %q, want %q", cmd.Short, want)
	}
	for _, file := range []string{"../../README.md", "../../docs/cli-json.md"} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), "without a valid claim, even your own") {
			t.Errorf("%s does not say that any valid claim excludes a task or bug", file)
		}
	}
	flag := cmd.Flags().Lookup("type")
	if flag == nil {
		t.Fatal("next has no --type flag")
	}
	for _, want := range []string{"epic", "story", "task", "bug"} {
		if !strings.Contains(flag.Usage, want) {
			t.Errorf("--type help %q does not list %q", flag.Usage, want)
		}
	}
	for _, file := range []string{"../../README.md", "../../docs/cli-json.md"} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"--type", "--claim", "subtask"} {
			if !strings.Contains(string(data), want) {
				t.Errorf("%s does not mention %q", file, want)
			}
		}
	}
}

// The plan format of the guide uses tags, never the deprecated labels.
func TestGuidePlanFormatUsesTags(t *testing.T) {
	e := newEnv(t)
	out := e.ok("guide")
	_, rest, ok := strings.Cut(out, "## Plan format")
	if !ok {
		t.Fatal("the guide has no plan format section")
	}
	plan, _, _ := strings.Cut(rest, "\n## ")
	if !regexp.MustCompile(`(?m)^\s+tags: \[`).MatchString(plan) {
		t.Error("the plan format example does not show the tags field")
	}
	for _, want := range []string{"labels", "deprecated"} {
		if !strings.Contains(plan, want) {
			t.Errorf("the plan format does not say that %q is a deprecated alias", want)
		}
	}
	if strings.Contains(plan, "labels:") {
		t.Error("the plan format example still uses labels:")
	}
}

// The guide explains kb tag, the --tag filters and the points rule.
func TestGuideMentionsTagCommandAndPointsRule(t *testing.T) {
	e := newEnv(t)
	out := e.ok("guide")
	for _, want := range []string{
		"kb tag add", "kb tag list", "kb tag color", "kb tag rename", "kb tag delete",
		"--tag", "only on tasks and bugs", "derived",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("guide does not mention %q", want)
		}
	}
	if strings.Contains(out, "--type --label") {
		t.Error("guide still lists --label among the filters")
	}
}

// docs/cli-json.md documents the tags field of the item, the kb tag outputs
// and the points of stories and epics.
func TestCLIJSONDocumentsTags(t *testing.T) {
	raw, err := os.ReadFile("../../docs/cli-json.md")
	if err != nil {
		t.Fatal(err)
	}
	data := string(raw)
	e := newEnv(t)
	e.ok("add", "task", "Tagged", "--tag", "api")
	item := e.jsonOf("show", "KB-1")
	if _, ok := item["tags"]; !ok {
		t.Fatal("the item JSON has no tags field")
	}
	if _, ok := item["labels"]; ok {
		t.Fatal("the item JSON still has labels")
	}
	for _, want := range []string{
		"`tags`", "kb tag list", "kb tag add", "kb tag color", "kb tag rename", "kb tag delete",
		`"cards"`, `"color"`, "red, orange, yellow, green, cyan, blue, purple, pink",
		"24 characters", "comma", "deprecated", "derived",
	} {
		if !strings.Contains(data, want) {
			t.Errorf("docs/cli-json.md does not mention %q", want)
		}
	}
	if strings.Contains(data, `"labels": [`) || strings.Contains(data, "[--label") {
		t.Error("docs/cli-json.md still shows labels as a current field or flag")
	}
}

// No help text mentions labels, except the usage of the hidden deprecated
// --label alias.
func TestHelpTextsDoNotMentionLabels(t *testing.T) {
	root := (&cli{app: DefaultApp()}).rootCmd()
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		texts := map[string]string{"Short": c.Short, "Long": c.Long, "Use": c.Use, "Example": c.Example}
		c.Flags().VisitAll(func(f *pflag.Flag) {
			if f.Name == "label" && f.Hidden {
				return
			}
			texts["flag --"+f.Name] = f.Usage
		})
		for where, text := range texts {
			if strings.Contains(strings.ToLower(text), "label") {
				t.Errorf("%s: %s mentions labels: %q", c.CommandPath(), where, text)
			}
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)
}

// The guide tells agents that with auto-move-to-done off parents are
// realigned with kb sync, and lists kb config and kb sync.
func TestGuideMentionsAutoMoveToDoneAndSync(t *testing.T) {
	e := newEnv(t)
	out := e.ok("guide")
	for _, want := range []string{"auto_move_to_done", "up to review", "kb sync", "kb config", "--dry-run"} {
		if !strings.Contains(out, want) {
			t.Errorf("guide does not mention %q", want)
		}
	}
	if strings.Contains(out, "auto_move_forward") {
		t.Error("guide still mentions auto_move_forward")
	}
}

// The README documents the key, both files, the precedence and the commands.
func TestReadmeDocumentsAutoMoveToDone(t *testing.T) {
	raw, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"auto_move_to_done", "project", "global", "kb config set", "kb config unset",
		"--global", "kb sync", "--dry-run", "up to review", "was replaced by auto_move_to_done",
		"kb config set auto_move_to_done",
	} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("README does not mention %q", want)
		}
	}
}

// docs/cli-json.md describes the kb config and kb sync outputs.
func TestCLIJSONDocumentsConfigAndSync(t *testing.T) {
	raw, err := os.ReadFile("../../docs/cli-json.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"kb config", "kb sync", `"auto_move_to_done"`, `"source"`, `"level"`,
		`"dry_run"`, `"moves"`, "applied",
	} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("docs/cli-json.md does not mention %q", want)
		}
	}
}

// kb config --help lists the tui.* keys with their allowed values.
func TestConfigHelpListsTUIKeysWithValues(t *testing.T) {
	root := (&cli{app: DefaultApp()}).rootCmd()
	c, _, err := root.Find([]string{"config"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"tui.start_view", "board, tree, activity", "tui.tree_collapsed", "done, none, all",
	} {
		if !strings.Contains(c.Long, want) {
			t.Errorf("kb config --help does not mention %q", want)
		}
	}
}

// The README table and section explain the tui.* keys and the palette entries.
func TestReadmeDocumentsTUIKeysAndPalette(t *testing.T) {
	raw, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"`tui.start_view`", "`tui.tree_collapsed`", "[tui]", "Start view…", "Tree at start…",
	} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("README does not mention %q", want)
		}
	}
}

// docs/cli-json.md shows tui.* keys in the kb config --json example.
func TestCLIJSONDocumentsTUIConfigKeys(t *testing.T) {
	raw, err := os.ReadFile("../../docs/cli-json.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"tui.start_view": {"value": "board", "source": "default"}`, `"tui.tree_collapsed"`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("docs/cli-json.md does not mention %q", want)
		}
	}
}
