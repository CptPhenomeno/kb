package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/CptPhenomeno/kb/internal/store"
)

// configKeys are the keys kb config can read and write.
var configKeys = []string{"auto_move_forward"}

const configKeysHint = "allowed keys: auto_move_forward"

func (c *cli) configCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Show the effective auto_move_forward and where it comes from; set or unset it",
		Long: "Without arguments, print the effective auto_move_forward and its source: project\n" +
			"(.kanban/config.toml), global (the user config) or default. Outside a board the\n" +
			"project level is simply absent. set and unset need a board unless --global is given.\n" +
			configKeysHint + ".",
		Args: unknownCommand,
		RunE: func(*cobra.Command, []string) error { return c.configShow() },
	}
	cmd.AddCommand(c.configSetCmd(), c.configUnsetCmd())
	return cmd
}

func (c *cli) configShow() error {
	cfg := store.DefaultConfig()
	root, err := c.boardRoot()
	switch {
	case err == nil:
		if cfg, err = store.LoadConfig(filepath.Join(root, ".kanban", "config.toml")); err != nil {
			return err
		}
	case errors.Is(err, store.ErrNoBoard):
	default:
		return err
	}
	v, src, err := store.ResolveAutoMoveForward(cfg)
	if err != nil {
		return err
	}
	if c.g.json {
		return printJSON(c.app.Stdout, map[string]any{
			"auto_move_forward": map[string]any{"value": v, "source": string(src)},
		})
	}
	if c.g.quiet {
		return nil
	}
	_, err = fmt.Fprintf(c.app.Stdout, "auto_move_forward = %t (%s)\n", v, src)
	return err
}

// boardRoot returns the project root only if it holds a board directory.
func (c *cli) boardRoot() (string, error) {
	root, err := store.ResolveRoot(c.app.Cwd, c.app.Getenv)
	if err != nil {
		return "", err
	}
	if info, serr := os.Stat(filepath.Join(root, ".kanban")); serr != nil || !info.IsDir() {
		return "", store.ErrNoBoard
	}
	return root, nil
}

func checkConfigKey(cmd *cobra.Command, key string) error {
	for _, k := range configKeys {
		if k == key {
			return nil
		}
	}
	return &usageError{msg: fmt.Sprintf("unknown config key %q; %s", key, configKeysHint), usage: cmd.UseLine()}
}

// projectConfigPath returns the project config file for a command run
// without --global.
func (c *cli) projectConfigPath() (string, error) {
	root, err := c.boardRoot()
	if errors.Is(err, store.ErrNoBoard) {
		return "", errors.New("no kb board found: run kb init, or use --global")
	}
	if err != nil {
		return "", err
	}
	return filepath.Join(root, ".kanban", "config.toml"), nil
}

func (c *cli) configSetCmd() *cobra.Command {
	var global bool
	cmd := &cobra.Command{
		Use:   "set auto_move_forward true|false [--global]",
		Short: "Set auto_move_forward in the project config, or in the user config with --global",
		Args:  args(2, 2),
		RunE: func(cmd *cobra.Command, a []string) error {
			if err := checkConfigKey(cmd, a[0]); err != nil {
				return err
			}
			var value bool
			switch a[1] {
			case "true":
				value = true
			case "false":
			default:
				return &usageError{msg: fmt.Sprintf("invalid value %q for %s: use true or false", a[1], a[0]), usage: cmd.UseLine()}
			}
			if global {
				if err := store.SetUserAutoMoveForward(value); err != nil {
					return err
				}
			} else {
				path, err := c.projectConfigPath()
				if err != nil {
					return err
				}
				if err := store.SetProjectAutoMoveForward(path, value); err != nil {
					return err
				}
			}
			return c.configChanged(a[0], fmt.Sprintf("%t", value), global)
		},
	}
	cmd.Flags().BoolVar(&global, "global", false, "use the user config instead of the project config")
	return cmd
}

func (c *cli) configUnsetCmd() *cobra.Command {
	var global bool
	cmd := &cobra.Command{
		Use:   "unset auto_move_forward [--global]",
		Short: "Remove auto_move_forward from the project config, or from the user config with --global",
		Args:  args(1, 1),
		RunE: func(cmd *cobra.Command, a []string) error {
			if err := checkConfigKey(cmd, a[0]); err != nil {
				return err
			}
			if global {
				if err := store.UnsetUserAutoMoveForward(); err != nil {
					return err
				}
			} else {
				path, err := c.projectConfigPath()
				if err != nil {
					return err
				}
				if err := store.UnsetProjectAutoMoveForward(path); err != nil {
					return err
				}
			}
			return c.configChanged(a[0], "", global)
		},
	}
	cmd.Flags().BoolVar(&global, "global", false, "use the user config instead of the project config")
	return cmd
}

// configChanged reports a set (value != "") or unset.
func (c *cli) configChanged(key, value string, global bool) error {
	level := "project"
	if global {
		level = "global"
	}
	if c.g.json {
		out := map[string]any{"key": key, "level": level, "value": nil}
		if value != "" {
			out["value"] = value == "true"
		}
		return printJSON(c.app.Stdout, out)
	}
	if c.g.quiet {
		return nil
	}
	if value == "" {
		_, err := fmt.Fprintf(c.app.Stdout, "✓ %s unset (%s)\n", key, level)
		return err
	}
	_, err := fmt.Fprintf(c.app.Stdout, "✓ %s = %s (%s)\n", key, value, level)
	return err
}
