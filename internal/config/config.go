// Package config loads and saves ~/.config/microsoft-todo-cli/config.toml.
// Environment variables override file values.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/BurntSushi/toml"
)

const appName = "microsoft-todo-cli"

// DefaultClientID is the project's own Azure app registration ("microsoft-todo-cli",
// personal Microsoft accounts only, public client). It is a public identifier, not a
// secret. Override it with client_id in the config file or TODO_CLIENT_ID to use your
// own registration; forks can blank it to require one.
const DefaultClientID = "08a14920-f14c-4e2d-a37c-b11ba2049038"

// Config is the persisted configuration.
type Config struct {
	ClientID    string `toml:"client_id"`
	DefaultList string `toml:"default_list"`
}

// Keys maps settable config keys to their env override and field accessor.
var Keys = map[string]struct {
	Env string
	Ptr func(*Config) *string
}{
	"client_id":    {"TODO_CLIENT_ID", func(c *Config) *string { return &c.ClientID }},
	"default_list": {"TODO_LIST", func(c *Config) *string { return &c.DefaultList }},
}

// KeyNames returns the settable keys, sorted.
func KeyNames() []string {
	names := make([]string, 0, len(Keys))
	for k := range Keys {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// Dir returns the config directory. TODO_CONFIG_DIR overrides it (handy for tests).
func Dir() (string, error) {
	if d := os.Getenv("TODO_CONFIG_DIR"); d != "" {
		return d, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, appName), nil
}

// Path returns the config file path.
func Path() (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "config.toml"), nil
}

// LoadFile reads the config file only, without env overrides. A missing file is not an error.
func LoadFile() (*Config, error) {
	p, err := Path()
	if err != nil {
		return nil, err
	}
	c := &Config{}
	if _, err := toml.DecodeFile(p, c); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("reading %s: %w", p, err)
	}
	return c, nil
}

// Load reads the config file and applies env overrides.
func Load() (*Config, error) {
	c, err := LoadFile()
	if err != nil {
		return nil, err
	}
	for _, k := range Keys {
		if v := os.Getenv(k.Env); v != "" {
			*k.Ptr(c) = v
		}
	}
	if c.ClientID == "" {
		c.ClientID = DefaultClientID
	}
	return c, nil
}

// Save writes the config file atomically.
func Save(c *Config) error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".config-*.toml")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := toml.NewEncoder(tmp).Encode(c); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), p)
}
