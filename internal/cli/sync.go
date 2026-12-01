package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/CptPhenomeno/kb/internal/core"
)

func (c *cli) syncCmd() *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "sync [id|ref] [--dry-run]",
		Short: "Realign parents with their children, advancing and regressing them",
		Long: "Move every parent to the status its children indicate, applying both advance and\n" +
			"regression as if auto_move_to_done were on; it works whatever the option says, so it\n" +
			"is the explicit way to take parents to done when the option is off. Without an argument the\n" +
			"whole board is realigned; with an id or ref only the subtree of that item and then its\n" +
			"ancestors are. Parents are evaluated deepest first and stop where their requirements\n" +
			"block them. All moves are written in one transaction; with --dry-run they are only\n" +
			"printed.",
		Args: args(0, 1),
		RunE: func(cmd *cobra.Command, a []string) error {
			return c.with(func(s *Session) error {
				id := ""
				if len(a) == 1 {
					var err error
					if id, err = resolveID(s, c, a[0]); err != nil {
						return err
					}
				}
				moves, err := s.Service.Sync(c.ctx, s.Actor, id, dryRun)
				if err != nil {
					return err
				}
				return c.printSync(moves, dryRun)
			})
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print the moves without applying them")
	return cmd
}

func (c *cli) printSync(moves []core.DerivedMove, dryRun bool) error {
	switch {
	case c.g.json:
		out := []map[string]string{}
		for _, m := range moves {
			out = append(out, map[string]string{"id": m.ID, "from": m.From.String(), "to": m.To.String()})
		}
		return printJSON(c.app.Stdout, map[string]any{"dry_run": dryRun, "moves": out})
	case c.g.quiet:
		for _, m := range moves {
			fmt.Fprintln(c.app.Stdout, m.ID)
		}
		return nil
	case len(moves) == 0:
		_, err := fmt.Fprintln(c.app.Stdout, "nothing to sync")
		return err
	}
	for _, m := range moves {
		fmt.Fprintf(c.app.Stdout, "%s %s → %s\n", m.ID, m.From, m.To)
	}
	return nil
}
