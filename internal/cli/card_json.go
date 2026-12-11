package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CptPhenomeno/kb/internal/core"
	"github.com/CptPhenomeno/kb/internal/store"
)

// questionView is the next question as agents read it.
type questionView struct {
	ID       string       `json:"id"`
	Text     string       `json:"text"`
	Kind     string       `json:"kind"`
	Options  []optionView `json:"options"`
	Default  string       `json:"default"`
	Error    string       `json:"error"`
	Optional bool         `json:"optional"`
	EndsList bool         `json:"ends_list"`
}

type optionView struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

func newQuestionView(q *core.CardQuestion) questionView {
	v := questionView{ID: q.ID, Text: q.Text, Kind: string(q.Kind), Options: []optionView{},
		Default: q.Default, Error: q.Error, Optional: q.Optional, EndsList: q.EndsList}
	for _, o := range q.Options {
		v.Options = append(v.Options, optionView(o))
	}
	return v
}

// readCardAnswers parses the JSON object of the answers given so far. Values
// are strings (numbers are accepted and kept as written); "confirm" is a
// boolean and is not an answer.
func readCardAnswers(r io.Reader) (map[string]string, bool, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, false, err
	}
	answers := map[string]string{}
	if strings.TrimSpace(string(data)) == "" {
		return answers, false, nil
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, false, fmt.Errorf("answers must be a JSON object: %w", err)
	}
	confirm := false
	for k, v := range raw {
		if k == "confirm" {
			if err := json.Unmarshal(v, &confirm); err != nil {
				return nil, false, fmt.Errorf("answer %q must be true or false", k)
			}
			continue
		}
		var str string
		if err := json.Unmarshal(v, &str); err == nil {
			answers[k] = str
			continue
		}
		var num json.Number
		if err := json.Unmarshal(v, &num); err == nil {
			answers[k] = num.String()
			continue
		}
		return nil, false, fmt.Errorf("answer %q must be a string", k)
	}
	return answers, confirm, nil
}

func (c *cli) runCardJSON(cmd *cobra.Command, s *Session, f *cardFlags) error {
	setup, err := c.cardSetup(s)
	if err != nil {
		return err
	}
	answers, err := c.prefill(cmd, s, f)
	if err != nil {
		return err
	}
	var src io.Reader = c.app.Stdin
	switch {
	case f.answers != "":
		file, err := os.Open(f.answers)
		if err != nil {
			return err
		}
		defer file.Close()
		src = file
	case c.app.Interactive != nil && c.app.Interactive():
		src = strings.NewReader("") // Do not wait on a terminal.
	}
	given, confirm, err := readCardAnswers(src)
	if err != nil {
		return err
	}
	for k, v := range given {
		answers[k] = v
	}
	step, err := core.NextCardStep(setup, answers)
	if err != nil {
		return err
	}
	if step.Question != nil {
		return printJSON(c.app.Stdout, map[string]questionView{"question": newQuestionView(step.Question)})
	}
	it := step.Draft.Item
	it.Ref = f.ref
	if !confirm {
		snap, err := s.Service.Board(c.ctx)
		if err != nil {
			return err
		}
		it.Status = core.StatusBacklog // Where Create puts a new item.
		v := newItemView(snap, &it, c.app.Now())
		v.Blocks = nonNil(step.Draft.Blocks)
		return printJSON(c.app.Stdout, v)
	}
	if f.yaml {
		return c.printCardYAML(it, step.Draft.Blocks)
	}
	return c.createCard(s, it, step.Draft.Blocks)
}

// createCard creates the item and the links it blocks, as kb add does.
func (c *cli) createCard(s *Session, it core.Item, blocks []string) error {
	created, err := s.Service.Create(c.ctx, s.Actor, it)
	if err != nil {
		return err
	}
	for _, to := range blocks {
		r := core.Relation{Kind: core.RelBlocks, From: created.ID, To: to}
		if err := s.Service.Link(c.ctx, s.Actor, r); err != nil {
			return err
		}
	}
	return c.printItem(s, created, fmt.Sprintf("created %s (%s) in %s", created.ID, created.Type, created.Status))
}

type fieldView struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Prompt   string   `json:"prompt"`
	Kind     string   `json:"kind"`
	Required bool     `json:"required"`
	Options  []string `json:"options"`
}

type formatView struct {
	Format string      `json:"format"`
	Fields []fieldView `json:"fields"`
}

type formatsView struct {
	Language string                `json:"language"`
	Types    map[string]formatView `json:"types"`
	Criteria formatView            `json:"criteria"`
	Tests    formatView            `json:"tests"`
}

func newFormatView(format, lang string) (formatView, error) {
	fields, err := core.CardFields(format, lang)
	if err != nil {
		return formatView{}, err
	}
	v := formatView{Format: format, Fields: []fieldView{}}
	for _, f := range fields {
		v.Fields = append(v.Fields, fieldView{ID: f.ID, Label: f.Label, Prompt: f.Prompt,
			Kind: string(f.Kind), Required: f.Required, Options: nonNil(f.Options)})
	}
	return v, nil
}

// cardFormats prints the formats and keywords of the active configuration.
func (c *cli) cardFormats(s *Session) error {
	cards, err := store.ResolveCards(s.Config)
	if err != nil {
		return err
	}
	lang := cards["cards.language"].Value
	out := formatsView{Language: lang, Types: map[string]formatView{}}
	for _, t := range core.Types() {
		if out.Types[t.String()], err = newFormatView(cards["cards."+t.String()].Value, lang); err != nil {
			return err
		}
	}
	if out.Criteria, err = newFormatView(cards["cards.criteria"].Value, lang); err != nil {
		return err
	}
	if out.Tests, err = newFormatView(cards["cards.tests"].Value, lang); err != nil {
		return err
	}
	if c.g.json {
		return printJSON(c.app.Stdout, out)
	}
	w := c.app.Stdout
	fmt.Fprintf(w, "language  %s\n", lang)
	for _, t := range core.Types() {
		writeFormat(w, t.String(), out.Types[t.String()])
	}
	writeFormat(w, "criteria", out.Criteria)
	writeFormat(w, "tests", out.Tests)
	return nil
}

// writeFormat lists the prompts kb card shows, separated by " · " because the
// prompts contain spaces and question marks. Optional fields are in brackets.
func writeFormat(w io.Writer, name string, v formatView) {
	prompts := make([]string, len(v.Fields))
	for i, f := range v.Fields {
		prompts[i] = f.Prompt
		if !f.Required {
			prompts[i] = "[" + f.Prompt + "]"
		}
	}
	fmt.Fprintf(w, "%-9s %s: %s\n", name, v.Format, strings.Join(prompts, " · "))
}
