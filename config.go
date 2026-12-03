package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/term"
)

const defaultEffort = "low"

// One shared reader for stdin, so buffered input isn't lost between prompts.
var stdin = bufio.NewReader(os.Stdin)

// bom is the byte-order mark PowerShell prepends when input is piped in.
var bom = string(rune(0xFEFF))

// readLine reads one line of user input, trimmed.
func readLine() string {
	s, _ := readAnswer()
	return s
}

// readAnswer is readLine that also reports whether anyone answered: ok is
// false when stdin ended before any input (a hook, a script, </dev/null).
func readAnswer() (answer string, ok bool) {
	s, err := stdin.ReadString('\n')
	if err != nil && s == "" {
		return "", false
	}
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), bom)), true
}

// resolveEffort accepts low/medium/high (or l/m/h), plus xhigh/max.
func resolveEffort(input string) (string, error) {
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

type Config struct {
	Provider string            `json:"provider,omitempty"` // claude (default), openai, openrouter, claude-cli, codex-cli
	Keys     map[string]string `json:"keys,omitempty"`     // provider -> API key
	Models   map[string]string `json:"models,omitempty"`   // provider -> model
	Effort   string            `json:"effort,omitempty"`
	Mode     string            `json:"mode,omitempty"` // simple (default) or conventional
	// Always add a body in conventional mode (as if -b were given).
	Body bool `json:"body,omitempty"`
	// Extra glob patterns to exclude from the diff, on top of the built-in list.
	Ignore []string `json:"ignore,omitempty"`
	// Extra glob patterns for secret-looking files, on top of the built-in list.
	Sensitive []string `json:"sensitive,omitempty"`

	// Old single-provider fields, migrated into Keys/Models on load.
	LegacyAPIKey string `json:"api_key,omitempty"`
	LegacyModel  string `json:"model,omitempty"`
}

func (c *Config) provider() *Provider {
	if p := findProvider(c.Provider); p != nil {
		return p
	}
	return &providers[0]
}

func (c *Config) apiKey() string { return c.Keys[c.provider().ID] }

// model returns the saved model for the active provider, falling back to the
// provider default when none is saved or the saved one is no longer supported.
func (c *Config) model() string {
	p := c.provider()
	if m := c.Models[p.ID]; m != "" && isSupportedModel(p.ID, m) {
		return m
	}
	return p.DefaultModel
}

// modelLabel is model() for display: a CLI with no model set uses its own default.
func (c *Config) modelLabel() string {
	if m := c.model(); m != "" {
		return m
	}
	return "CLI default"
}

// staleModel returns the saved model if it is set but no longer supported.
func (c *Config) staleModel() string {
	p := c.provider()
	if m := c.Models[p.ID]; m != "" && !isSupportedModel(p.ID, m) {
		return m
	}
	return ""
}

func (c *Config) effort() string {
	if c.Effort != "" {
		return c.Effort
	}
	return defaultEffort
}

func (c *Config) mode() string {
	if m, err := resolveMode(c.Mode); err == nil {
		return m
	}
	return defaultMode
}

func configPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "sumit", "config.json"), nil
}

func loadConfig() (*Config, error) {
	p, err := configPath()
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
	return cfg, nil
}

func saveConfig(cfg *Config) error {
	p, err := configPath()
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

// readSecret reads a line with echo turned off when stdin is a terminal.
func readSecret() (string, error) {
	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		return strings.TrimSpace(string(b)), err
	}
	return readLine(), nil
}

// maskKey shows just enough of a key to recognize it.
func maskKey(key string) string {
	if len(key) <= 14 {
		return "****"
	}
	return key[:10] + "****" + key[len(key)-4:]
}

// chooseProvider shows the provider menu and returns the picked one.
func chooseProvider(cfg *Config) (*Provider, error) {
	current := cfg.provider()
	fmt.Fprintln(os.Stderr, "Select an AI provider:")
	for i := range providers {
		p := &providers[i]
		mark := ""
		if p.cliPath() != "" {
			mark += "  " + highlight("(detected)")
		}
		if p.ID == current.ID {
			mark += "  (current)"
		}
		if cfg.Keys[p.ID] != "" {
			mark += "  [key saved]"
		}
		fmt.Fprintf(os.Stderr, "  %d. %s%s\n", i+1, p.menuLabel(), mark)
	}
	def := 1
	for i, p := range providers {
		if p.ID == current.ID {
			def = i + 1
		}
	}
	fmt.Fprintf(os.Stderr, "Choice [%d]: ", def)
	ans := strings.ToLower(readLine())
	if ans == "" {
		return &providers[def-1], nil
	}
	for i := range providers {
		p := &providers[i]
		if ans == fmt.Sprint(i+1) || ans == p.ID || containsStr(p.Aliases, ans) {
			return p, nil
		}
	}
	return nil, fmt.Errorf("invalid choice %q", ans)
}

func containsStr(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// setupKey runs the interactive `sumit key` flow: pick a provider, enter
// (or keep) its key, and make it the active provider.
func setupKey(cfg *Config) error {
	p, err := chooseProvider(cfg)
	if err != nil {
		return err
	}
	if p.isCLI() {
		return useCLI(cfg, p)
	}
	old := cfg.Keys[p.ID]
	fmt.Fprintf(os.Stderr, "\nGet your %s API key at %s\n", p.Label, p.KeyURL)
	if old != "" {
		fmt.Fprintf(os.Stderr, "Current key: %s\n", maskKey(old))
		fmt.Fprintf(os.Stderr, "New %s API key (Enter to keep current): ", p.Label)
	} else {
		fmt.Fprintf(os.Stderr, "%s API key (%s...): ", p.Label, p.KeyPrefix)
	}
	key, err := readSecret()
	if err != nil {
		return err
	}
	key = strings.TrimSpace(strings.TrimPrefix(key, bom))
	switch {
	case key == "" && old != "":
		key = old
	case key == "":
		return errors.New("no API key entered")
	case !strings.HasPrefix(key, p.KeyPrefix):
		return fmt.Errorf("that doesn't look like an API key for %s (expected it to start with %s)", p.Label, p.KeyPrefix)
	}
	cfg.Keys[p.ID] = key
	cfg.Provider = p.ID
	if err := saveConfig(cfg); err != nil {
		return fmt.Errorf("saving config: %w", err)
	}
	fmt.Fprintf(os.Stderr, "Using %s (model: %s). Saved.\n", p.Label, cfg.model())
	return nil
}

// useCLI makes an installed AI CLI the active provider. It signs in with the
// CLI's own login, so there is no key to ask for.
func useCLI(cfg *Config, p *Provider) error {
	path := p.cliPath()
	if path == "" {
		return fmt.Errorf("%s (`%s`) was not found on PATH: %s", p.Label, p.CLI, p.InstallHint)
	}
	cfg.Provider = p.ID
	if err := saveConfig(cfg); err != nil {
		return fmt.Errorf("saving config: %w", err)
	}
	fmt.Fprintf(os.Stderr, "\nUsing %s at %s (model: %s). Saved.\n", p.Label, path, cfg.modelLabel())
	fmt.Fprintf(os.Stderr, "No API key needed: it uses the login of `%s` itself.\n", p.CLI)
	return nil
}

// ensureAPIKey asks for a key on first run (or when the active provider has none).
func ensureAPIKey(cfg *Config) error {
	if p := cfg.provider(); p.isCLI() {
		if p.cliPath() == "" {
			return fmt.Errorf("%s (`%s`) was not found on PATH: %s, or run `sumit key` to pick another provider", p.Label, p.CLI, p.InstallHint)
		}
		return nil
	}
	if cfg.apiKey() != "" {
		return nil
	}
	fmt.Fprintln(os.Stderr, "No API key saved yet.")
	return setupKey(cfg)
}
