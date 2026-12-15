package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CptPhenomeno/kb/internal/store"
)

// configKeys are the keys kb config set and unset accept.
var configKeys = func() []string {
	keys := []string{"auto_move_to_done"}
	for _, k := range allSectionKeys() {
		keys = append(keys, k.Name)
	}
	return keys
}()

// allSectionKeys lists the cards.* keys, then the tui.* keys.
func allSectionKeys() []store.ConfigKey {
	return append(append([]store.ConfigKey{}, store.CardsKeys...), store.TUIKeys...)
}

// sectionKeyByName returns the cards or tui key with that full name.
func sectionKeyByName(name string) (store.ConfigKey, bool) {
	for _, k := range allSectionKeys() {
		if k.Name == name {
			return k, true
		}
	}
	return store.ConfigKey{}, false
}

var configKeysHint = "allowed keys: " + strings.Join(configKeys, ", ")

func (c *cli) configCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Show the effective settings (auto_move_to_done, cards.*, tui.*) and where they come from; set or unset them",
		Long: "Without arguments, print each effective setting and its source: project\n" +
			"(.kanban/config.toml), global (the user config) or default. The cards.* keys\n" +
			"choose the language and the text format of new items; their values are the\n" +
			"[cards] section of the config files. The tui.* keys (tui.start_view,\n" +
			"tui.tree_collapsed) are the [tui] section and resolve the same way. Outside a board the\n" +
			"project level is simply absent. set and unset need a board unless --global is given.\n" +
			"Allowed values:\n" + sectionValuesHelp() + "\n" +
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
	v, src, err := store.ResolveAutoMoveToDone(cfg)
	if err != nil {
		return err
	}
	cards, err := store.ResolveCards(cfg)
	if err != nil {
		return err
	}
	tui, err := store.ResolveTUI(cfg)
	if err != nil {
		return err
	}
	values := map[string]store.ConfigValue{}
	for k, v := range cards {
		values[k] = v
	}
	for k, v := range tui {
		values[k] = v
	}
	if c.g.json {
		out := map[string]any{
			"auto_move_to_done": map[string]any{"value": v, "source": string(src)},
		}
		for _, k := range allSectionKeys() {
			out[k.Name] = map[string]any{"value": values[k.Name].Value, "source": values[k.Name].Source}
		}
		return printJSON(c.app.Stdout, out)
	}
	if c.g.quiet {
		return nil
	}
	if _, err = fmt.Fprintf(c.app.Stdout, "auto_move_to_done = %t (%s)\n", v, src); err != nil {
		return err
	}
	for _, k := range allSectionKeys() {
		if _, err = fmt.Fprintf(c.app.Stdout, "%s = %s (%s)\n", k.Name, values[k.Name].Value, values[k.Name].Source); err != nil {
			return err
		}
	}
	return nil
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
		Use:   "set <key> <value> [--global]",
		Short: "Set a key in the project config, or in the user config with --global",
		Long: "Set auto_move_to_done (true or false), or a cards.* or tui.* key (one of its allowed values:\n" +
			sectionValuesHelp() + ").\n" + configKeysHint + ".",
		Args: args(2, 2),
		RunE: func(cmd *cobra.Command, a []string) error {
			if err := checkConfigKey(cmd, a[0]); err != nil {
				return err
			}
			if key, ok := sectionKeyByName(a[0]); ok {
				if err := key.Validate(a[1]); err != nil {
					return &usageError{msg: err.Error(), usage: cmd.UseLine()}
				}
				var err error
				if global {
					err = store.SetUserConfigKey(a[0], a[1])
				} else {
					var path string
					if path, err = c.projectConfigPath(); err == nil {
						err = store.SetProjectConfigKey(path, a[0], a[1])
					}
				}
				if err != nil {
					return err
				}
				return c.configChangedValue(a[0], a[1], global)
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
				if err := store.SetUserAutoMoveToDone(value); err != nil {
					return err
				}
			} else {
				path, err := c.projectConfigPath()
				if err != nil {
					return err
				}
				if err := store.SetProjectAutoMoveToDone(path, value); err != nil {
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
		Use:   "unset <key> [--global]",
		Short: "Remove a key from the project config, or from the user config with --global",
		Args:  args(1, 1),
		RunE: func(cmd *cobra.Command, a []string) error {
			if err := checkConfigKey(cmd, a[0]); err != nil {
				return err
			}
			if _, ok := sectionKeyByName(a[0]); ok {
				var err error
				if global {
					err = store.UnsetUserConfigKey(a[0])
				} else {
					var path string
					if path, err = c.projectConfigPath(); err == nil {
						err = store.UnsetProjectConfigKey(path, a[0])
					}
				}
				if err != nil {
					return err
				}
				return c.configChangedValue(a[0], nil, global)
			}
			if global {
				if err := store.UnsetUserAutoMoveToDone(); err != nil {
					return err
				}
			} else {
				path, err := c.projectConfigPath()
				if err != nil {
					return err
				}
				if err := store.UnsetProjectAutoMoveToDone(path); err != nil {
					return err
				}
			}
			return c.configChanged(a[0], "", global)
		},
	}
	cmd.Flags().BoolVar(&global, "global", false, "use the user config instead of the project config")
	return cmd
}

// sectionValuesHelp lists the allowed values of every cards and tui key.
func sectionValuesHelp() string {
	var parts []string
	for _, k := range allSectionKeys() {
		parts = append(parts, k.Name+": "+strings.Join(k.Allowed, ", ")+" (default "+k.Default()+")")
	}
	return strings.Join(parts, "\n")
}

// configChanged reports a set (value != "") or unset of a boolean key.
func (c *cli) configChanged(key, value string, global bool) error {
	if value == "" {
		return c.configChangedValue(key, nil, global)
	}
	return c.configChangedValue(key, value == "true", global)
}

// configChangedValue reports a set (value != nil) or unset.
func (c *cli) configChangedValue(key string, value any, global bool) error {
	level := "project"
	if global {
		level = "global"
	}
	if c.g.json {
		return printJSON(c.app.Stdout, map[string]any{"key": key, "level": level, "value": value})
	}
	if c.g.quiet {
		return nil
	}
	if value == nil {
		_, err := fmt.Fprintf(c.app.Stdout, "✓ %s unset (%s)\n", key, level)
		return err
	}
	_, err := fmt.Fprintf(c.app.Stdout, "✓ %s = %v (%s)\n", key, value, level)
	return err
}
