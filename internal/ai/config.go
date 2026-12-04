// Package ai holds sumit's settings and everything that talks to an AI: the
// providers and their models, the prompts for each message style, and the
// request that turns a staged diff into a commit message.
package ai

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DefaultEffort is used when no effort is saved.
const DefaultEffort = "low"

// ResolveEffort accepts low/medium/high (or l/m/h), plus xhigh/max.
func ResolveEffort(input string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(input)) {
	case "l", "low":
		return "low", nil
	case "m", "med", "medium":
		return "medium", nil
	case "h", "high":
		return "high", nil
	case "xhigh", "x-high":
		return "xhigh", nil
	case "max":
		return "max", nil
	}
	return "", fmt.Errorf("unrecognized effort %q (use low/medium/high, l/m/h, xhigh or max)", input)
}

// Config is what sumit saves between runs.
type Config struct {
	Provider string            `json:"provider,omitempty"` // claude (default), openai, openrouter, claude-cli, codex-cli
	Models   map[string]string `json:"models,omitempty"`   // provider -> model
	Effort   string            `json:"effort,omitempty"`
	Mode     string            `json:"mode,omitempty"` // simple (default) or conventional
	// Always add a body in conventional mode (as if -b were given).
	Body bool `json:"body,omitempty"`
	// Extra glob patterns to exclude from the diff, on top of the built-in list.
	Ignore []string `json:"ignore,omitempty"`
	// Extra glob patterns for secret-looking files, on top of the built-in list.
	Sensitive []string `json:"sensitive,omitempty"`

	// Keys holds API keys (provider -> key) only where the OS credential
	// store cannot be used; KeyStore is then "file". Otherwise the keys are
	// in that store and both are empty. See keystore.go.
	Keys     map[string]string `json:"keys,omitempty"`
	KeyStore string            `json:"key_store,omitempty"`

	// Old single-provider fields, migrated into Keys/Models on load.
	LegacyAPIKey string `json:"api_key,omitempty"`
	LegacyModel  string `json:"model,omitempty"`

	keyCache map[string]string // keys already looked up in this run
}

// ActiveProvider is the provider in use: the saved one, or the default.
func (c *Config) ActiveProvider() *Provider {
	if p := findProvider(c.Provider); p != nil {
		return p
	}
	return &Providers[0]
}

// Model returns the saved model for the active provider, falling back to the
// provider default when none is saved or the saved one is no longer supported.
func (c *Config) Model() string {
	p := c.ActiveProvider()
	if m := c.Models[p.ID]; m != "" && isSupportedModel(p.ID, m) {
		return m
	}
	return p.DefaultModel
}

// ModelLabel is Model() for display: a CLI with no model set uses its own default.
func (c *Config) ModelLabel() string {
	if m := c.Model(); m != "" {
		return m
	}
	return "CLI default"
}

// StaleModel returns the saved model if it is set but no longer supported.
func (c *Config) StaleModel() string {
	p := c.ActiveProvider()
	if m := c.Models[p.ID]; m != "" && !isSupportedModel(p.ID, m) {
		return m
	}
	return ""
}

// EffortLevel is the saved effort, or the default.
func (c *Config) EffortLevel() string {
	if c.Effort != "" {
		return c.Effort
	}
	return DefaultEffort
}

// MessageMode is the saved message mode, or the default.
func (c *Config) MessageMode() string {
	if m, err := ResolveMode(c.Mode); err == nil {
		return m
	}
	return defaultMode
}

// ConfigPath is where the settings file lives.
func ConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "sumit", "config.json"), nil
}

// LoadConfig reads the settings file; a missing file gives empty settings.
func LoadConfig() (*Config, error) {
	p, err := ConfigPath()
	if err != nil {
		return nil, err
	}
	cfg := &Config{}
	data, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err == nil {
		if err := json.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("config file %s is corrupted: %w", p, err)
		}
	}
	if cfg.Keys == nil {
		cfg.Keys = map[string]string{}
	}
	if cfg.Models == nil {
		cfg.Models = map[string]string{}
	}
	// Migrate configs written before multi-provider support (Claude only).
	if cfg.LegacyAPIKey != "" {
		if cfg.Keys["claude"] == "" {
			cfg.Keys["claude"] = cfg.LegacyAPIKey
		}
		cfg.LegacyAPIKey = ""
	}
	if cfg.LegacyModel != "" {
		if cfg.Models["claude"] == "" {
			cfg.Models["claude"] = cfg.LegacyModel
		}
		cfg.LegacyModel = ""
	}
	for id, key := range cfg.Keys {
		if strings.TrimSpace(key) == "" {
			delete(cfg.Keys, id)
		}
	}
	// Keys written to the file by an older sumit: move them into the OS
	// credential store, once. If the store can't be used they stay in the
	// file, and KeyStore keeps later runs from trying again.
	if len(cfg.Keys) > 0 && cfg.KeyStore != keyStoreFile {
		moveErr := cfg.moveKeysToStore()
		saveErr := SaveConfig(cfg)
		switch {
		case moveErr != nil:
			fmt.Fprintf(os.Stderr, "Note: your API keys stay in %s as plain text; the OS credential store could not be used (%v).\n", p, moveErr)
		case saveErr == nil:
			fmt.Fprintf(os.Stderr, "Moved your API keys out of %s into the OS credential store.\n", p)
		}
	}
	return cfg, nil
}

// SaveConfig writes the settings file, readable by the user only.
func SaveConfig(cfg *Config) error {
	p, err := ConfigPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o600)
}
