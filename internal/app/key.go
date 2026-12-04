package app

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"sumit/internal/ai"
)

// maskKey shows just enough of a key to recognize it.
func maskKey(key string) string {
	if len(key) <= 14 {
		return "****"
	}
	return key[:10] + "****" + key[len(key)-4:]
}

// chooseProvider shows the provider menu and returns the picked one.
func chooseProvider(cfg *ai.Config) (*ai.Provider, error) {
	current := cfg.ActiveProvider()
	fmt.Fprintln(os.Stderr, "Select an AI provider:")
	for i := range ai.Providers {
		p := &ai.Providers[i]
		mark := ""
		if p.CLIPath() != "" {
			mark += "  " + highlight("(detected)")
		}
		if p.ID == current.ID {
			mark += "  (current)"
		}
		if cfg.Keys[p.ID] != "" {
			mark += "  [key saved]"
		}
		fmt.Fprintf(os.Stderr, "  %d. %s%s\n", i+1, p.MenuText(), mark)
	}
	def := 1
	for i, p := range ai.Providers {
		if p.ID == current.ID {
			def = i + 1
		}
	}
	fmt.Fprintf(os.Stderr, "Choice [%d]: ", def)
	ans := strings.ToLower(readLine())
	if ans == "" {
		return &ai.Providers[def-1], nil
	}
	for i := range ai.Providers {
		p := &ai.Providers[i]
		if ans == fmt.Sprint(i+1) || ans == p.ID || slices.Contains(p.Aliases, ans) {
			return p, nil
		}
	}
	return nil, fmt.Errorf("invalid choice %q", ans)
}

// setupKey runs the interactive `sumit key` flow: pick a provider, enter
// (or keep) its key, and make it the active provider.
func setupKey(cfg *ai.Config) error {
	p, err := chooseProvider(cfg)
	if err != nil {
		return err
	}
	if p.IsCLI() {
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
	if err := ai.SaveConfig(cfg); err != nil {
		return fmt.Errorf("saving config: %w", err)
	}
	fmt.Fprintf(os.Stderr, "Using %s (model: %s). Saved.\n", p.Label, cfg.Model())
	return nil
}

// useCLI makes an installed AI CLI the active provider. It signs in with the
// CLI's own login, so there is no key to ask for.
func useCLI(cfg *ai.Config, p *ai.Provider) error {
	path := p.CLIPath()
	if path == "" {
		return fmt.Errorf("%s (`%s`) was not found on PATH: %s", p.Label, p.CLI, p.InstallHint)
	}
	cfg.Provider = p.ID
	if err := ai.SaveConfig(cfg); err != nil {
		return fmt.Errorf("saving config: %w", err)
	}
	fmt.Fprintf(os.Stderr, "\nUsing %s at %s (model: %s). Saved.\n", p.Label, path, cfg.ModelLabel())
	fmt.Fprintf(os.Stderr, "No API key needed: it uses the login of `%s` itself.\n", p.CLI)
	return nil
}

// ensureAPIKey asks for a key on first run (or when the active provider has none).
func ensureAPIKey(cfg *ai.Config) error {
	if p := cfg.ActiveProvider(); p.IsCLI() {
		if p.CLIPath() == "" {
			return fmt.Errorf("%s (`%s`) was not found on PATH: %s, or run `sumit key` to pick another provider", p.Label, p.CLI, p.InstallHint)
		}
		return nil
	}
	if cfg.APIKey() != "" {
		return nil
	}
	fmt.Fprintln(os.Stderr, "No API key saved yet.")
	return setupKey(cfg)
}
