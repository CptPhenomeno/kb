package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/CptPhenomeno/kb/internal/core"
	"github.com/CptPhenomeno/kb/internal/store"
)

type cardFlags struct {
	typ, parent, title, prio, spec, ref string
	points                              int
	tags, blocks                        []string
	yaml, formats                       bool
	answers                             string
}

func (c *cli) cardCmd() *cobra.Command {
	var f cardFlags
	cmd := &cobra.Command{
		Use:   "card",
		Short: "Create an item by answering guided questions",
		Long: "Ask for the type, parent, title, the fields of the text format of that type,\n" +
			"criteria or tests (one at a time, by parts, until an answer is empty), points,\n" +
			"priority, tags, spec and blocks, one question at a time. Every question shows\n" +
			"the allowed values and the default; an invalid answer repeats the question with\n" +
			"the reason. Priority takes high, medium, low or h, m, l; a bug is asked as plain\n" +
			"questions and its severity defaults to medium. The flags answer their questions in advance and those are skipped.\n" +
			"At the end kb shows a preview and asks for confirmation: nothing is written\n" +
			"before. The item is then created exactly as kb add does.\n\n" +
			"The language and the formats come from kb config (the cards.* keys).\n" +
			"kb add and kb import still accept any free text. --formats prints the prompts.\n" +
			"With --yaml the confirmed item is printed in the plan format of kb import\n" +
			"instead of being created. Questions and the preview go to stderr, so the\n" +
			"output can be piped. kb card needs an interactive terminal.\n\n" +
			"With --json there are no prompts and no terminal is needed: the protocol is\n" +
			"stateless. Pass the answers given so far as a JSON object on stdin or in\n" +
			"--answers FILE; kb prints the next question as {\"question\": {...}}, or the\n" +
			"preview when the answers are complete (nothing is written). With\n" +
			"\"confirm\": true in the answers the item is created and printed as kb add\n" +
			"--json does. kb card --formats --json prints the formats of the active\n" +
			"configuration. See docs/cli-json.md.",
		Args: args(0, 0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if f.formats {
				return c.with(func(s *Session) error { return c.cardFormats(s) })
			}
			if c.g.json {
				return c.with(func(s *Session) error { return c.runCardJSON(cmd, s, &f) })
			}
			if f.answers != "" {
				return &usageError{msg: "--answers needs --json", usage: cmd.UseLine()}
			}
			if c.app.Interactive == nil || !c.app.Interactive() {
				return &usageError{msg: "kb card asks questions and needs an interactive terminal", usage: cmd.UseLine()}
			}
			return c.with(func(s *Session) error { return c.runCard(cmd, s, &f) })
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&f.typ, "type", "", "type: epic, story, task, subtask or bug")
	fl.StringVar(&f.parent, "parent", "", "parent item ID or ref")
	fl.StringVar(&f.title, "title", "", "title")
	fl.IntVar(&f.points, "points", 0, "story points: 1, 2, 3, 5, 8 or 13")
	fl.StringVar(&f.prio, "prio", "", "priority: high, medium or low")
	fl.StringArrayVar(&f.tags, "tag", nil, "tag name, created if missing (repeatable)")
	fl.StringVar(&f.spec, "spec", "", "reference to the specification, e.g. SPEC.md#auth")
	fl.StringArrayVar(&f.blocks, "blocks", nil, "ID or ref of an item this one blocks (repeatable)")
	fl.StringVar(&f.ref, "ref", "", "stable symbolic key, unique in the board")
	fl.StringVar(&f.answers, "answers", "", "with --json, read the answers from this JSON file instead of stdin")
	fl.BoolVar(&f.formats, "formats", false, "print the text formats and keywords of the active configuration")
	fl.BoolVar(&f.yaml, "yaml", false, "print the item as a plan.yaml entry instead of creating it")
	return cmd
}

// cardSetup describes the board and the configured formats to the flow.
func (c *cli) cardSetup(s *Session) (core.CardSetup, error) {
	cards, err := store.ResolveCards(s.Config)
	if err != nil {
		return core.CardSetup{}, err
	}
	setup := core.CardSetup{
		Language: cards["cards.language"].Value,
		Formats:  map[core.Type]string{},
		Criteria: cards["cards.criteria"].Value,
		Tests:    cards["cards.tests"].Value,
	}
	for _, t := range core.Types() {
		setup.Formats[t] = cards["cards."+t.String()].Value
	}
	snap, err := s.Service.Board(c.ctx)
	if err != nil {
		return setup, err
	}
	for _, it := range snap.Items() {
		setup.Items = append(setup.Items, core.CardItem{ID: it.ID, Ref: it.Ref, Type: it.Type, Title: it.Title})
	}
	tags, err := s.Service.Tags(c.ctx)
	if err != nil {
		return setup, err
	}
	for _, t := range tags {
		setup.Tags = append(setup.Tags, t.Name)
	}
	return setup, nil
}

// prefill turns the flags into answers.
func (c *cli) prefill(cmd *cobra.Command, s *Session, f *cardFlags) (map[string]string, error) {
	a := map[string]string{}
	fl := cmd.Flags()
	if fl.Changed("type") {
		a["type"] = f.typ
	}
	if fl.Changed("parent") {
		id, err := resolveID(s, c, f.parent)
		if err != nil {
			return nil, err
		}
		a["parent"] = id
	}
	if fl.Changed("title") {
		a["title"] = f.title
	}
	if fl.Changed("points") {
		a["points"] = strconv.Itoa(f.points)
	}
	if fl.Changed("prio") {
		a["priority"] = f.prio
	}
	if fl.Changed("tag") {
		a["tags"] = strings.Join(f.tags, ",")
	}
	if fl.Changed("spec") {
		a["spec"] = f.spec
	}
	if fl.Changed("blocks") {
		a["blocks"] = strings.Join(f.blocks, ",")
	}
	return a, nil
}

func (c *cli) runCard(cmd *cobra.Command, s *Session, f *cardFlags) error {
	setup, err := c.cardSetup(s)
	if err != nil {
		return err
	}
	answers, err := c.prefill(cmd, s, f)
	if err != nil {
		return err
	}
	in := bufio.NewReader(c.app.Stdin)
	out := c.app.Stderr
	var draft *core.CardDraft
	for draft == nil {
		step, err := core.NextCardStep(setup, answers)
		if err != nil {
			return err
		}
		if step.Question == nil {
			draft = step.Draft
			break
		}
		answer, err := askTerminal(in, out, step.Question)
		if err != nil {
			return err
		}
		answers[step.Question.ID] = answer
	}
	it := draft.Item
	it.Ref = f.ref
	writePreview(out, it, draft.Blocks)
	ok, err := confirmTerminal(in, out)
	if err != nil {
		return err
	}
	if !ok {
		fmt.Fprintln(out, "nothing written")
		return nil
	}
	if f.yaml {
		return c.printCardYAML(it, draft.Blocks)
	}
	return c.createCard(s, it, draft.Blocks)
}

var errInputEnded = errors.New("input ended before the card was complete")

func readLine(in *bufio.Reader) (string, error) {
	line, err := in.ReadString('\n')
	if err != nil && (err != io.EOF || line == "") {
		if err == io.EOF {
			return "", errInputEnded
		}
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// askTerminal shows a question and reads its answer.
func askTerminal(in *bufio.Reader, out io.Writer, q *core.CardQuestion) (string, error) {
	if q.Error != "" {
		fmt.Fprintf(out, "  ✗ %s\n", q.Error)
	}
	listed := false
	for _, o := range q.Options {
		if o.Label != o.Value {
			listed = true
		}
	}
	if listed {
		fmt.Fprintf(out, "%s:\n", strings.TrimSuffix(q.Text, ":"))
		for _, o := range q.Options {
			fmt.Fprintf(out, "  %s\n", o.Label)
		}
	}
	// A card word such as "Quando:" carries its colon; hints go before it.
	prompt := strings.TrimSuffix(q.Text, ":")
	if listed {
		prompt = "  " + strings.ToLower(q.ID)
	} else if len(q.Options) > 0 && q.Kind == core.CardChoice {
		prompt += " (" + strings.Join(optionValues(q.Options), ", ") + ")"
	}
	if q.Default != "" {
		prompt += " [" + q.Default + "]"
	}
	switch {
	case q.EndsList:
		prompt += " (empty to finish)"
	case q.Optional && q.Default == "":
		prompt += " (optional)"
	}
	if q.Kind == core.CardList {
		fmt.Fprintf(out, "%s, one per line, an empty line to finish:\n", prompt)
		var lines []string
		for {
			line, err := readLine(in)
			if err != nil {
				return "", err
			}
			if strings.TrimSpace(line) == "" {
				return strings.Join(lines, "\n"), nil
			}
			lines = append(lines, line)
		}
	}
	fmt.Fprintf(out, "%s: ", prompt)
	return readLine(in)
}

func optionValues(opts []core.CardOption) []string {
	vals := make([]string, len(opts))
	for i, o := range opts {
		vals[i] = o.Value
	}
	return vals
}

func confirmTerminal(in *bufio.Reader, out io.Writer) (bool, error) {
	for {
		fmt.Fprint(out, "Create this item? [Y/n]: ")
		line, err := readLine(in)
		if err != nil {
			return false, err
		}
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "", "y", "yes":
			return true, nil
		case "n", "no":
			return false, nil
		}
		fmt.Fprintln(out, "  ✗ answer y or n")
	}
}

func writePreview(w io.Writer, it core.Item, blocks []string) {
	fmt.Fprintf(w, "\n%s: %s\n", it.Type, it.Title)
	if it.Parent != "" {
		fmt.Fprintf(w, "parent    %s\n", it.Parent)
	}
	fmt.Fprintf(w, "priority  %s\n", it.Priority)
	if it.Points != 0 {
		fmt.Fprintf(w, "points    %d\n", it.Points)
	}
	if it.Spec != "" {
		fmt.Fprintf(w, "spec      %s\n", it.Spec)
	}
	if len(it.Tags) > 0 {
		fmt.Fprintf(w, "tags      %s\n", strings.Join(it.Tags, ", "))
	}
	if len(blocks) > 0 {
		fmt.Fprintf(w, "blocks    %s\n", strings.Join(blocks, ", "))
	}
	if it.Description != "" {
		fmt.Fprintf(w, "\n%s\n", it.Description)
	}
	for i, a := range it.Acceptance {
		fmt.Fprintf(w, "\ncriterion %d: %s", i+1, a.Text)
	}
	for i, t := range it.Tests {
		fmt.Fprintf(w, "\ntest %d: %s", i+1, t.Name)
	}
	fmt.Fprint(w, "\n\n")
}

// planEntry is one item of plan.yaml as kb import reads it.
type planEntry struct {
	Ref         string   `yaml:"ref"`
	Type        string   `yaml:"type"`
	Title       string   `yaml:"title"`
	Description string   `yaml:"description,omitempty"`
	Priority    string   `yaml:"priority"`
	Points      int      `yaml:"points,omitempty"`
	Spec        string   `yaml:"spec,omitempty"`
	Parent      string   `yaml:"parent,omitempty"`
	Tags        []string `yaml:"tags,omitempty"`
	Acceptance  []string `yaml:"acceptance,omitempty"`
	Tests       []string `yaml:"tests,omitempty"`
	Blocks      []string `yaml:"blocks,omitempty"`
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// slugRef derives a ref from a title.
func slugRef(title string) string {
	s := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(title), "-"), "-")
	if s == "" {
		return "item"
	}
	return s
}

func (c *cli) printCardYAML(it core.Item, blocks []string) error {
	e := planEntry{Ref: it.Ref, Type: it.Type.String(), Title: it.Title, Description: it.Description,
		Priority: it.Priority.String(), Points: it.Points, Spec: it.Spec, Parent: it.Parent,
		Tags: it.Tags, Blocks: blocks}
	if e.Ref == "" {
		e.Ref = slugRef(it.Title)
	}
	for _, a := range it.Acceptance {
		e.Acceptance = append(e.Acceptance, a.Text)
	}
	for _, t := range it.Tests {
		e.Tests = append(e.Tests, t.Name)
	}
	b, err := yaml.Marshal(map[string]any{"items": []planEntry{e}})
	if err != nil {
		return err
	}
	_, err = c.app.Stdout.Write(b)
	return err
}
