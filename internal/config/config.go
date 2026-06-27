// Package config loads and persists CLI configuration and machine-managed
// session state under ~/.eci (override with ECI_CONFIG_DIR).
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/BurntSushi/toml"
)

// Config mirrors ~/.eci/config.toml.
type Config struct {
	Auth     AuthConfig     `toml:"auth"`
	Defaults DefaultsConfig `toml:"defaults"`
	Limits   LimitsConfig   `toml:"limits"`
}

type AuthConfig struct {
	// RefreshToken is kept for API-parity with mercadona-cli. El Corte Inglés
	// uses cookie-based sessions (see DISCOVERY.md), so Cookie is the field that
	// actually carries credentials.
	RefreshToken string `toml:"refresh_token"`
	Cookie       string `toml:"cookie,omitempty"`
}

type DefaultsConfig struct {
	Lang string `toml:"lang"`
}

type LimitsConfig struct {
	// MaxEUR caps cart mutations. 0 = no limit.
	MaxEUR float64 `toml:"max_eur"`
}

// Dir returns the configuration directory, honoring ECI_CONFIG_DIR.
func Dir() (string, error) {
	if d := os.Getenv("ECI_CONFIG_DIR"); d != "" {
		return d, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".eci"), nil
}

func path() (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "config.toml"), nil
}

// Default returns a config seeded with sensible defaults.
func Default() *Config {
	return &Config{
		Defaults: DefaultsConfig{Lang: "es"},
		Limits:   LimitsConfig{MaxEUR: 0},
	}
}

// Load reads config.toml, returning defaults when the file is absent.
// Environment variables take precedence over file values.
func Load() (*Config, error) {
	cfg := Default()
	p, err := path()
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(p); err == nil {
		if _, err := toml.DecodeFile(p, cfg); err != nil {
			return nil, fmt.Errorf("parse %s: %w", p, err)
		}
	}
	// Environment overrides.
	if v := os.Getenv("ECI_LANG"); v != "" {
		cfg.Defaults.Lang = v
	}
	if v := os.Getenv("ECI_MAX_EUR"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			cfg.Limits.MaxEUR = f
		}
	}
	if cfg.Defaults.Lang == "" {
		cfg.Defaults.Lang = "es"
	}
	return cfg, nil
}

// Save writes config.toml with 0600 permissions, creating the dir as needed.
func (c *Config) Save() error {
	d, err := Dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(d, 0o700); err != nil {
		return err
	}
	p := filepath.Join(d, "config.toml")
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	return toml.NewEncoder(f).Encode(c)
}
