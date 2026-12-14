package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/CptPhenomeno/kb/internal/core"
	"github.com/CptPhenomeno/kb/internal/export"
	"github.com/CptPhenomeno/kb/internal/store"
)

func (c *cli) exportCmd() *cobra.Command {
	var out string
	var md, asCSV bool
	var statuses []string
	cmd := &cobra.Command{
		Use:   "export [ID|ref...]",
		Short: "Export the board as markdown (default) or CSV",
		Long: `Export the board as a readable markdown view (--md, the default, written to
.kanban/board.md) or as a CSV file (--csv, printed on stdout). The CSV follows
RFC 4180 and is UTF-8. --out FILE writes to another file, --out - to stdout.

With one or more IDs or refs, only those cards and all their descendants are
exported, each card once, in board order. Without IDs the whole board is
exported.

--status keeps only the cards in the given statuses, as a list separated by
commas or pipes (--status backlog,todo or --status "todo|doing"); the flag can
be repeated and the values add up. The ancestors of the kept cards are always
exported with their own status, so the hierarchy stays whole, but never above
the given IDs: with IDs they stop at those cards, without IDs they climb to the
epic. In markdown the columns list the exported cards in their real column.

Examples:
  kb export                              # .kanban/board.md
  kb export --csv > board.csv            # the whole board as CSV
  kb export --csv KB-3 KB-9 --out jira.csv
  kb export --csv --status "todo|doing"`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, ids []string) error {
			if md && asCSV {
				return &usageError{msg: "--md and --csv cannot be used together", usage: cmd.UseLine()}
			}
			want, err := core.ParseStatusList(statuses)
			if err != nil {
				return &usageError{msg: err.Error(), usage: cmd.UseLine()}
			}
			return c.with(func(s *Session) error {
				snap, err := s.Service.Board(c.ctx)
				if err != nil {
					return err
				}
				cards := snap.Items()
				if len(ids) > 0 {
					roots := make([]string, len(ids))
					for i, a := range ids {
						if roots[i], err = resolveID(s, c, a); err != nil {
							return err
						}
					}
					cards = snap.Subtrees(roots...)
				}
				if len(statuses) > 0 {
					cards = snap.FilterByStatus(cards, want)
				}
				body := export.Markdown(snap, cards)
				if asCSV {
					cardsCfg, err := store.ResolveCards(s.Config)
					if err != nil {
						return err
					}
					body = export.CSV(snap, cards, export.Options{Language: cardsCfg["cards.language"].Value})
				}
				if out == "-" || (asCSV && out == "") {
					_, err := fmt.Fprint(c.app.Stdout, body)
					return err
				}
				path := out
				if path == "" {
					path = filepath.Join(s.Root, ".kanban", "board.md")
				}
				if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
					return err
				}
				if !c.g.quiet && !c.g.json {
					fmt.Fprintf(c.app.Stdout, "✓ board written to %s\n", path)
				}
				return nil
			})
		},
	}
	cmd.Flags().BoolVar(&md, "md", false, "markdown output (default)")
	cmd.Flags().BoolVar(&asCSV, "csv", false, "CSV output, RFC 4180")
	cmd.Flags().StringArrayVar(&statuses, "status", nil, "keep only cards in these statuses, comma or pipe separated, repeatable (ancestors are kept)")
	cmd.Flags().StringVar(&out, "out", "", "output file (default .kanban/board.md, or stdout for CSV; - for stdout)")
	return cmd
}
