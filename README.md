# kb

<p align="center">
  <img src="docs/images/board-tokyo-night.png" width="49%" alt="kb board view with the tokyo-night theme">
  <img src="docs/images/board-gruvbox-light.png" width="49%" alt="kb board view with the gruvbox-light theme">
</p>

A kanban board in the terminal for following agentic development. Coding
agents update the board through a CLI; the developer watches and steers the
work from a TUI that refreshes live.

- **One board per project**, stored in SQLite under `.kanban/` at the root
  of the main worktree, so every git worktree and every agent shares it.
- **Rules, not conventions**: an item moves to a column only when the
  column's requirements are met (tests passing, children finished, blockers
  done, acceptance criteria checked), and parents follow their children.
- **Colored tags**: a tag has a name and one of eight colors, is created once
  and shared by the whole board, and is managed from the CLI (`kb tag`) or
  the TUI.
- **Points that add up**: tasks and bugs carry story points; stories and
  epics show the sum of their tasks and bugs.
- **Built for agents**: atomic `kb next --claim`, claims that expire,
  optimistic versions, stable `--json` output and meaningful exit codes.

## Install

kb needs Go 1.26 or newer and no C toolchain.

```sh
go install github.com/CptPhenomeno/kb/cmd/kb@latest
```

Or from a clone:

```sh
make build        # static binary in bin/kb, version from git describe
make cross        # dist/kb-<os>-<arch> for linux and darwin, amd64 and arm64
```

## Quick start

```sh
cd your-project
kb init                                  # creates .kanban/ (kb.db is git-ignored)
kb add epic "Authentication"
kb add story "Token login" --parent KB-1
kb add task "Validate token in middleware" --parent KB-2 --points 3 \
  --test "rejects expired token" --status todo   # ready for kb next
kb                                       # open the TUI
```

New items start in Backlog; `kb next` picks from To do, Doing and Review.
`kb init --prefix API` chooses the ID prefix. `kb export` writes a readable
`.kanban/board.md` that you can commit next to the code.

## Exporting

`kb export` writes the board in two formats:

- `--md` (the default) writes a readable view to `.kanban/board.md`.
- `--csv` prints a CSV file on stdout, ready for Jira (see
  [Importing into Jira](docs/jira-import.md)).

`--out FILE` writes to another file and `--out -` prints on stdout. Pass one or
more IDs to export only those cards and their descendants, and `--status` to
keep only some statuses, as a list separated by commas or pipes
(`--status todo,doing`); the ancestors of the kept cards stay so the hierarchy
holds. `kb list --status` takes the same list.

In the TUI, `space` marks cards and `esc` clears the marks; `f` filters the
board by status. `ctrl+p` › **Export** asks for the format, the scope (the
marked cards or the visible board), the statuses and the file.

## Working with agents

Paste the agent guide into the instructions your agents read:

```sh
kb guide >> CLAUDE.md                    # or AGENTS.md
```

Each agent names itself with `KB_ACTOR` and loops on one task at a time:

```sh
export KB_ACTOR=agent-auth
kb next --claim --json                   # take the best available task or bug
kb phase KB-3 red                        # failing tests first
kb test KB-3 fail 1
kb phase KB-3 green
kb test KB-3 pass 1
kb note KB-3 "validated the token in the middleware"
kb move KB-3 review                      # refused, with the reasons, until every test passes
```

`kb next` shows the best item that is available: in To do, Doing or Review,
not blocked, and (for tasks and bugs) without a valid claim, even your own.
Review comes first, then Doing, then To do; ties go to the higher priority, then to the item that unblocks the
heaviest chain of story points, then to the one with more points, its
position and its id. `--type` takes `epic`, `story`, `task` or `bug`
(default task and bug); `subtask` exits 3. `--claim` only claims tasks and
bugs, ignoring stories and epics (exit 3 if `--type` leaves neither), and a
task in review stays in review. Exit 2 means nothing is available.

Tags label cards and are shared by the board. `--tag` is repeatable on `kb
add` and `kb edit` (edit replaces the tags) and filters `kb list` and `kb next`;
the tags are created on first use. `kb tag` manages them:

```sh
kb tag list                              # name, color and card count, by name
kb tag add api --color blue              # red, orange, yellow, green, cyan, blue, purple or pink
kb tag color api green                   # recolor it on every card
kb tag rename api backend                # rename it on every card
kb tag delete backend                    # delete it and remove it from every card
```

A name has at most 24 characters and no comma, and is compared ignoring case.
Every `kb tag` command takes `--json` and `-q`. `--label` and the `labels`
field of a plan still work as deprecated aliases of `--tag` and `tags`.

A parent moves with its children: it advances when they start or finish and
goes back when one of them regresses. With `auto_move_to_done = false` (see
[Configuration](#configuration)) parents still follow their children
up to review but never enter done on their own, while regression stays
automatic; `kb sync` takes them to done on demand:

```sh
kb sync --dry-run                        # print the moves without applying them
kb sync                                  # realign every parent of the board
kb sync KB-2                             # only the subtree of KB-2 and then its ancestors
```

`kb sync` applies both advance and regression whatever the option says, in
one transaction, and prints `nothing to sync` when every parent is aligned.

Points belong to tasks and bugs only: an epic, a story or a subtask refuses
them. The points of a story or an epic are derived, the sum of its tasks and
bugs, and show in `kb show` and `kb tree` but are not a field of the item.

A planning agent turns `SPEC.md` into a YAML plan and imports it in one
transaction: `kb import plan.yaml --dry-run` validates it, `kb import
plan.yaml` creates it and `kb import plan.yaml --update` applies a revised
plan by `ref`. The format is in `kb guide`.

Scripts and agents should read `--json` output: its shape is documented in
[docs/cli-json.md](docs/cli-json.md). Exit codes: `0` ok, `1` error, `2` not
found, `3` requirements not met, `4` version conflict, `5` claimed by another
actor.

## The TUI

`kb` with no arguments opens three views, switched with `tab`:

- **Board**: five columns (Backlog, To do, In progress, Review, Done) with a
  detail popup on `enter`. `shift+←/→` moves a card when its requirements
  are met, otherwise an alert lists what is missing; `shift+↑/↓` reorders;
  `s` sorts the columns by date, ID or story points; `#` switches the lane
  counters and the total in the header between cards and points. In points
  only tasks and bugs count, so nothing is counted twice.
- **Tree**: the hierarchy with progress bars and points; `←/→` collapse and
  expand, `n` adds a child.
- **Activity**: each actor with its item, TDD phase and last write, beside
  the event stream; stale claims stand out and `a` releases them.

`space` marks cards to act on together and `esc` clears the marks.
Arrows navigate everywhere (no vim keys). `n` creates, `e` edits (`ctrl+e`
opens `$EDITOR`), `d` deletes, `c` checks acceptance criteria, `a` claims or
releases, `l` manages links, `/` searches, `f` filters, `t` picks a theme,
`ctrl+p` opens the command palette and `?` lists every key.

Tags show as colored `⟨name⟩`, on the cards, in the detail and in the form.
In the form the tags field opens a selector: type to filter, `space` toggles a
tag, and typing a new name offers to create it (choose its color with `←/→`).
`ctrl+p` › **Manage tags** opens a popup to recolor, rename, create and delete
tags. Points of stories and epics are derived from their tasks and bugs and are
drawn in the color of the type, to tell them from the own points of a task.

`/` searches ID, title, tag and assignee (case-insensitive, words in AND) and
suggests tags, types and cards as you type: `↑/↓` choose, `enter` turns a tag or
type into an exact filter (`tag:api`, `type:bug`) and selects a card. You can
type the filters by hand; quote a value with spaces, as in `tag:"a b"`.

## Cards

Every item type has a text format, so cards read the same whoever writes them:
an epic is a brief (problem, goal, expected outcomes), a story a user story, a
task a job story, a bug a report in the ISO 29119 style (what, where, how to
reproduce, expected, actual, severity), and the acceptance criteria and tests
are Gherkin lines (given, when, then, optionally and, but). The prompts are the
words of the card itself (`When:`, `I want to:`), in Italian by default or in
English.

| Key | Values (the first is the default) |
| --- | --- |
| `cards.language` | `it`, `en` |
| `cards.epic` | `epic-brief`, `free` |
| `cards.story` | `user-story`, `job-story`, `free` |
| `cards.task` | `job-story`, `user-story`, `free` |
| `cards.bug` | `29119`, `free` |
| `cards.subtask` | `free` |
| `cards.criteria`, `cards.tests` | `gherkin`, `free` |

They live in the `[cards]` section of the config files. The project file
(`.kanban/config.toml`) wins over your user file, which wins over the default;
`kb config` shows each value and its level.

```sh
kb config                                # every setting and where it comes from
kb config set cards.language en          # for this project
kb config set cards.task user-story --global   # for you, in every project
kb config unset cards.task --global      # back to the next level
```

Create a card with guided questions:

```sh
kb card                                  # in a terminal: one question at a time
kb card --type bug --title "Crash on save"   # flags answer their questions in advance
kb card --yaml                           # print the plan entry for kb import, create nothing
kb card --formats                        # the prompts of each format, in the configured language
```

Each question shows the allowed values and the default; a wrong answer asks
again with the reason. Criteria and tests are asked one at a time, by parts,
until an answer is empty. A bug asks plain questions, and its severity
defaults to medium. Priority takes `high`, `medium`, `low` or the initial
`h`, `m`, `l`. At the end kb shows the preview and asks to confirm; nothing is
written before. Agents use `kb card --json`, a stateless protocol described in
[docs/cli-json.md](docs/cli-json.md#card).

In the TUI, `n` opens a create form that asks the fields of the format of the
chosen type on the Details tab, with a live preview of the composed text. The
Criteria and Tests tabs (`ctrl+←/→`) ask the Gherkin parts of each entry.

Free text stays valid: `kb add` and `kb import` take any description, and
the formats only apply to `kb card` and the create form. Choose `free` for a
type to get a plain description there too.

## Configuration

| Where | What |
| ----- | ---- |
| `.kanban/config.toml` | `prefix`, `claim_ttl` (default `15m`), the project's default `theme`, `auto_move_to_done` the `[cards]` section (see [Cards](#cards)) and the `[tui]` section (see [Start view and Tree](#start-view-and-tree)); versioned with the project. |
| `$XDG_CONFIG_HOME/kb/config.toml` | Your own preferences, saved by the TUI: `theme`, `show_parents`, `board_sort`, `board_counter` (`cards` or `points`, switched with `#`), `command_bar` (`compact` or `full`, chosen from the palette; the default is compact). `auto_move_to_done` and the `[cards]` section are not saved by the TUI: set them with `kb config set <key> <value> --global`. The `[tui]` keys `tui.start_view` and `tui.tree_collapsed` are saved by the palette entries `Start view…` and `Tree at start…`, or set the same way. |
| `KB_ACTOR` | Who you are; defaults to `@<git user>`. Names starting with `@` are people, any other name is an agent. |
| `KB_THEME` | Theme for this run, over the saved one. The default is `kb-neon-rain`. Dark: `kb-neon-rain`, `kb-synth-sunset`, `tokyo-night`, `catppuccin-mocha`, `gruvbox-dark`, `dracula`, `nord`, `solarized-dark`, `rose-pine`. Light: `kb-chrome-haze`, `kb-holo-dawn`, `catppuccin-latte`, `gruvbox-light`, `solarized-light`, `tokyo-night-day`, `dracula-alucard`, `rose-pine-dawn`, `nord-light`. |
| `KB_DIR` | Use the board in this directory instead of looking for the project root. |

### Start view and Tree

| Key | Values (the first is the default except where noted) |
| --- | --- |
| `tui.start_view` | `board` (default), `tree`, `activity`: the view the TUI opens on |
| `tui.tree_collapsed` | `done` (default), `none`, `all`: which Tree branches start closed: those of finished cards, none, or all |

They live in the `[tui]` section of the config files and resolve like
`[cards]`: the project file wins over your user file, which wins over the
default. `kb config` shows each value and its level, and `kb config set
tui.start_view tree --global` or `kb config unset tui.start_view` change it
from the shell.

In the TUI, `ctrl+p` offers two entries for the same choices:

- **Start view…** opens a popup to pick the view kb opens on next time. The
  view you are on does not change.
- **Tree at start…** opens a popup to pick `Expand all`, `Collapse done` or
  `Collapse all`. It applies to the Tree at once and is also the choice for
  the next start.

Both save to your user config. If the project file sets the same key, the
project wins: the popup says so before you choose, and the notice after the
choice says it was saved globally while the project value still applies.

### auto_move_to_done

`auto_move_to_done` (default `true`) decides whether a parent enters `done` on
its own when its children finish. With `false` parents still follow their
children up to `review`: the most advanced status they can reach alone is
`review`, so moving the last child to `done` leaves the story in `review`, and
no trigger takes a parent to `done` by itself, `kb import` included. A parent
goes to `done` by hand or with `kb sync`. Regression stays automatic, and
`kb claim` and `kb release` are unchanged. The project file wins over the user
file, which wins over the default. `kb config` shows the effective value and
where it comes from (`project`, `global` or `default`); `set` and `unset`
change one file and keep its comments:

```sh
kb config                                # auto_move_to_done = true (default)
kb config set auto_move_to_done false    # in .kanban/config.toml
kb config set auto_move_to_done true --global   # in your user config
kb config unset auto_move_to_done        # back to the next level (add --global for your file)
```

Without a board only `--global` works. With the option off, take the parents
to done with `kb sync`.

#### Migrating from `auto_move_forward`

Version 1.4.0 had `auto_move_forward`, which stopped every advance of the
parents. It is replaced by `auto_move_to_done` and is no longer read: if it is
still in `.kanban/config.toml` or in your user config, every command fails
with exit 1:

```
<file>: auto_move_forward was replaced by auto_move_to_done (parents now stop before done, not before any advance): rename the key
```

One command repairs it: `kb config set auto_move_to_done <true|false>` (or
`unset`; add `--global` for your user config) writes the new key and removes
the old line from the same file. Pick the value you want, since the old
`false` blocked more than the new one does.

## Development

```sh
make check        # gofmt, go vet, staticcheck, go test -race
```

Changes between versions are listed in [CHANGELOG.md](CHANGELOG.md).
