// Package app holds the shared CLI context: global flags, loaded config, and a
// factory for the HTTP client used by every command.
package app

import (
	"os"

	"github.com/Romeraaa/eci-cli/internal/client"
	"github.com/Romeraaa/eci-cli/internal/config"
)

// App is the shared context threaded into every subcommand.
type App struct {
	Cfg     *config.Config
	JSON    bool
	Lang    string
	Limit   int
	Verbose bool
}

// New loads config and returns an App seeded with defaults.
func New() (*App, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	return &App{
		Cfg:   cfg,
		Lang:  cfg.Defaults.Lang,
		Limit: 20,
	}, nil
}

// Client builds an HTTP client from the current config and flags. The session
// cookie (if any) is attached for authenticated routes.
func (a *App) Client() (*client.Client, error) {
	c, err := client.New(client.Options{
		Lang:    a.Lang,
		Cookie:  a.Cfg.Auth.Cookie,
		Verbose: a.Verbose,
	})
	if err != nil {
		return nil, err
	}
	if a.Verbose {
		c.SetVerboseLogger(os.Stderr)
	}
	return c, nil
}
