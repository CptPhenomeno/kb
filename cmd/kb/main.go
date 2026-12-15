// Command kb is a terminal kanban board for developers and coding agents.
package main

import (
	"context"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/CptPhenomeno/kb/internal/cli"
	"github.com/CptPhenomeno/kb/internal/core"
	"github.com/CptPhenomeno/kb/internal/store"
	"github.com/CptPhenomeno/kb/internal/tui"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	app := cli.DefaultApp()
	app.LaunchTUI = func(ctx context.Context, s *cli.Session) error {
		prefs := store.LoadUserPrefs()
		theme := tui.ResolveTheme(os.Getenv("KB_THEME"), prefs.Theme, s.Config.Theme)
		tuiKeys, err := tuiPrefs(s.Config)
		if err != nil {
			return err
		}
		return tui.Run(ctx, tui.NewBackend(s.Service, s.DB), tui.Options{
			Project: filepath.Base(s.Root), Root: s.Root, Actor: s.Actor, Now: s.Service.Now, Theme: theme,
			SaveTheme: store.SaveUserTheme, ShowParents: prefs.ShowParents, SaveShowParents: store.SaveUserShowParents,
			BoardSort: prefs.BoardSort, SaveBoardSort: store.SaveUserBoardSort,
			CommandBar: prefs.CommandBar, SaveCommandBar: store.SaveUserCommandBar,
			BoardCounter: prefs.Counter(), SaveBoardCounter: store.SaveUserBoardCounter,
			Cards: func() tui.CardsConfig { return cardsConfig(s.Config) },
			TUI:   tuiKeys, SaveTUIKey: store.SetUserConfigKey,
		})
	}
	code := cli.Run(ctx, os.Args[1:], app)
	stop()
	os.Exit(code)
}

// tuiPrefs resolves the tui.* keys with their sources for the TUI.
func tuiPrefs(cfg store.Config) (map[string]tui.TUIPref, error) {
	resolved, err := store.ResolveTUI(cfg)
	if err != nil {
		return nil, err
	}
	out := make(map[string]tui.TUIPref, len(resolved))
	for k, v := range resolved {
		out[k] = tui.TUIPref{Value: v.Value, Source: v.Source}
	}
	return out, nil
}

// cardsConfig reads the card language and the format of each type, which the
// create form asks for; an unreadable configuration leaves the free text.
func cardsConfig(cfg store.Config) tui.CardsConfig {
	cards, err := store.ResolveCards(cfg)
	if err != nil {
		return tui.CardsConfig{}
	}
	out := tui.CardsConfig{Language: cards["cards.language"].Value, Formats: map[core.Type]string{}}
	out.Criteria, out.Tests = cards["cards.criteria"].Value, cards["cards.tests"].Value
	for _, t := range core.Types() {
		out.Formats[t] = cards["cards."+t.String()].Value
	}
	return out
}
