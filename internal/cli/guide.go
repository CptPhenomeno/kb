package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// agentGuide is printed by `kb guide`, to be pasted into CLAUDE.md or
// AGENTS.md so that coding agents use the board correctly.
const agentGuide = `# Working with the kb board

This project tracks its work on a kb kanban board. Use the kb CLI for every
change to the board; never edit .kanban/ files by hand.

## Identity

Every sub agent sets its own name before running kb:

    export KB_ACTOR=agent-<topic>      # e.g. agent-auth

## Planning (after SPEC.md is written)

Write the plan as YAML and import it in one shot, all or nothing:

    kb import plan.yaml --dry-run      # validate and preview
    kb import plan.yaml                # create epics, stories, tasks, tests
    kb import plan.yaml --update       # re-import after the spec changes

## Plan format

Children nest under their parent: epic > story > task or bug > subtask.
Refs are stable keys: links may point to refs defined later in the file,
and --update matches items by ref.

    spec: SPEC.md                      # default spec of every item
    status: todo                       # default initial status
    items:
      - ref: auth
        type: epic
        title: Authentication
        children:
          - ref: auth-login
            type: story
            title: Token login
            description: |
              Users sign in with a token instead of a password.
              Done when a valid token opens a session.
            acceptance:
              - expired token -> 401
            children:
              - ref: auth-validate
                type: task
                title: Validate token in middleware
                priority: high
                points: 3                # 1, 2, 3, 5, 8 or 13
                tags: [api, security]  # created on import if missing
                tests:
                  - rejects expired token
                blocks: [auth-refresh]
              - ref: auth-refresh
                type: task
                title: Token refresh
                points: 2

Points go only on tasks and bugs: on an epic, a story or a subtask they are
an error (exit 3). A story or an epic shows derived points instead, the sum of
the points of its tasks and bugs; they are not a field of the item (its
points stay null in the JSON). Tags are plain names shared by the whole board;
the old field name labels still imports, as a deprecated alias of tags, with a
warning on stderr (an item with both is an error).

## Writing items

Every item needs a description that a teammate can act on without reading
the spec. Write it in three parts:

    <why it exists: the context or the problem>
    <what changes: the scope, in concrete terms>
    Done when <how anyone can verify it is finished>.

Titles name the outcome ("Token refresh"), not the activity ("Work on
tokens"). Test names describe observable behavior ("rejects expired token").

## Cards

Items have a text format by type: epic-brief (epic), user-story (story),
job-story (task), 29119 (bug), gherkin (criteria and tests); subtasks are free
text. Choose them with kb config, the cards.* keys: cards.language (it or en),
cards.epic, cards.story, cards.task, cards.bug, cards.subtask, cards.criteria,
cards.tests. The project value wins over the global one, which wins over the
default; "free" turns a format off.

    kb config set cards.language en            # --global for your user config
    kb config unset cards.language             # back to the next level
    kb card                                    # guided questions on a terminal
    kb card --yaml                             # print the plan entry, create nothing
    kb card --formats --json                   # the fields and keywords to write in

kb card asks one question at a time and shows a preview before creating. Bugs
are asked as questions and severity defaults to medium; priority takes
high, medium, low or h, m, l. Agents use the stateless protocol:

    echo '{"type":"task","title":"Token refresh"}' | kb card --json
    # prints {"question": {...}} until the answers are complete, then the
    # preview; add "confirm": true to the answers to create the item

Report each question to the person and never write the card text yourself: kb
composes it. Free text stays valid: kb add and kb import accept any
description. See docs/cli-json.md.

## Working loop (one task at a time)

    kb next --claim --json             # take the best available task or bug
    kb phase <id> red                  # write the failing tests first
    kb test <id> fail <n|name>         # record test outcomes
    kb phase <id> green                # make them pass
    kb test <id> pass <n|name>...
    kb phase <id> refactor
    kb accept <id> check <n>           # check acceptance criteria
    kb note <id> "what changed and why"
    kb move <id> review                # only allowed when every test passes

kb next shows the best available item without claiming it. Available means
in To do, Doing or Review, not blocked, and (for tasks and bugs) without a
valid claim, even your own. The order is: review first, then doing, then to do; then
priority; then the item that unblocks the heaviest chain of story points;
then its own points, its position and its id. --type takes epic, story,
task or bug (default task and bug); subtask exits 3. --claim only claims
tasks and bugs: stories and epics are ignored, exit 3 if --type leaves
neither, and a task in review stays in review.

Other commands:

    kb show <id>                       # the item with its history
    kb list --json                     # filters: --status a,b|c --type --tag --blocked --stale
    kb list --stale                    # items in progress whose claim expired
    kb tree                            # the hierarchy with progress and points
    kb export --csv KB-3 --status todo,doing   # CSV for Jira on stdout; --md writes .kanban/board.md; --out FILE
    kb add task "<title>" --tag api    # --tag is repeatable; edit --tag replaces the tags
    kb next --tag api                  # --tag also filters kb next
    kb tag list                        # tags with color and card count, by name
    kb tag add <name> [--color <c>]    # colors: red, orange, yellow, green, cyan, blue, purple, pink
    kb tag color <name> <color>        # recolor a tag on every card
    kb tag rename <old> <new>          # rename a tag on every card
    kb tag delete <name>               # delete a tag and remove it from every card
    kb test <id> edit <n> "<name>"     # rename a test; it is pending again
    kb test <id> rm <n>                # remove a test; later ones shift up
    kb accept <id> edit <n> "<text>"   # replace a criterion's text; it is unchecked again
    kb accept <id> rm <n>              # remove a criterion; later ones shift up
    kb touch <id>                      # renew your claim during long work
    kb release <id>                    # give a task back
    kb add subtask "<title>" --parent <id>
    kb log --follow --json             # stream the events as JSON Lines
    kb config                          # the effective settings and their source
    kb config set auto_move_to_done false   # --global for your user config; kb config unset removes it
    kb sync [<id>] [--dry-run]         # realign parents with their children

Tags are created on first use by --tag and in plans, or with kb tag add. A name
has at most 24 characters and no comma, and is compared ignoring case. kb tag
takes --json and -q like every command. --label still works as a deprecated
alias of --tag, with a warning on stderr.

## Parents

A parent moves with its children: it advances when they start or finish and
goes back when one of them regresses. With auto_move_to_done = false in
.kanban/config.toml (or in the user config; the project wins, the default is
true) parents still follow their children up to review but never enter done on
their own, so moving the last child to done leaves the story in review. They
reach done by hand (kb move) or with kb sync (--dry-run prints the moves
without applying them), which works whatever the option says. Regression stays
automatic. kb config shows and changes the option. kb move --json lists in
derived only the moves that were applied.

## Rules

- A move is refused unless the target column's requirements are met; the
  error lists every unmet requirement. Fix them, do not work around them.
- Claims expire after a period without writes: write often or kb touch.
- Use --json for anything you parse: the format is stable.

## Exit codes

Every command sets an exit code you can branch on:

- 0 ok
- 1 error or wrong usage
- 2 not found (also: kb next found nothing available)
- 3 requirements or rules not met
- 4 version conflict (re-read the item, then retry)
- 5 claimed by another actor
`

func (c *cli) guideCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "guide",
		Short: "Print the usage guide for coding agents (paste it into CLAUDE.md or AGENTS.md)",
		Args:  args(0, 0),
		RunE: func(*cobra.Command, []string) error {
			_, err := fmt.Fprint(c.app.Stdout, agentGuide)
			return err
		},
	}
}
