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

const (
	defaultModel  = "claude-opus-5-5"
	defaultEffort = "low"
)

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
	APIKey string `json:"api_key"`
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort,omitempty"`
	// Extra glob patterns to exclude from the diff, on top of the built-in list.
	Ignore []string `json:"ignore,omitempty"`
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
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("config file %s is corrupted: %w", p, err)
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

// promptAPIKey asks for the key on the terminal (input hidden when possible).
func promptAPIKey() (string, error) {
	fmt.Fprint(os.Stderr, "Anthropic API key (sk-ant-...): ")
	var key string
	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return "", err
		}
		key = string(b)
	} else {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			return "", err
		}
		key = line
	}
	return parseAPIKey(key)
}

// parseAPIKey trims and sanity-checks a key typed or passed by the user.
func parseAPIKey(key string) (string, error) {
	key = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(key), "\uFEFF"))
	if key == "" {
		return "", errors.New("no API key entered")
	}
	if !strings.HasPrefix(key, "sk-ant-") {
		return "", errors.New("that doesn't look like an Anthropic API key (expected it to start with sk-ant-)")
	}
	return key, nil
}

// maskKey shows just enough of a key to recognize it.
func maskKey(key string) string {
	if len(key) <= 14 {
		return "sk-ant-****"
	}
	return key[:10] + "****" + key[len(key)-4:]
}

// ensureAPIKey returns a config with an API key, asking for one on first run.
func ensureAPIKey(cfg *Config) error {
	if cfg.APIKey != "" {
		return nil
	}
	fmt.Fprintln(os.Stderr, "No API key saved yet. Get one at https://platform.claude.com/settings/keys")
	key, err := promptAPIKey()
	if err != nil {
		return err
	}
	cfg.APIKey = key
	if err := saveConfig(cfg); err != nil {
		return fmt.Errorf("saving config: %w", err)
	}
	p, _ := configPath()
	fmt.Fprintf(os.Stderr, "Saved to %s\n", p)
	return nil
}
