package ai

import "os/exec"

// Provider is one way to reach a model: an API, or an installed AI CLI.
type Provider struct {
	ID           string
	Label        string
	MenuLabel    string // shown in the `sumit key` menu (Label when empty)
	Aliases      []string
	KeyPrefix    string
	KeyURL       string
	DefaultModel string // empty for CLIs: the CLI's own default is used
	BaseURL      string // OpenAI-compatible chat completions base (empty for Claude)

	// CLI is the command of a locally installed AI CLI that sumit runs
	// instead of calling an API. It uses the CLI's own login, so no key.
	CLI string
	// Models resolve like this provider's (Claude CLI takes Claude's names).
	ModelsLike string
	// InstallHint says how to get the CLI when it isn't found.
	InstallHint string
}

// IsCLI reports whether sumit runs a local CLI for this provider.
func (p *Provider) IsCLI() bool { return p.CLI != "" }

// MenuText is the provider's line in the `sumit key` menu.
func (p *Provider) MenuText() string {
	if p.MenuLabel != "" {
		return p.MenuLabel
	}
	return p.Label
}

// Providers lists every provider. The first entry is the default.
var Providers = []Provider{
	{
		ID:           "claude",
		Label:        "Claude (Anthropic)",
		MenuLabel:    "Claude (Anthropic) API",
		Aliases:      []string{"anthropic"},
		KeyPrefix:    "sk-ant-",
		KeyURL:       "https://platform.claude.com/settings/keys",
		DefaultModel: "claude-sonnet-5-5",
	},
	{
		ID:           "openai",
		Label:        "ChatGPT (OpenAI)",
		MenuLabel:    "ChatGPT (OpenAI) API",
		Aliases:      []string{"gpt", "chatgpt"},
		KeyPrefix:    "sk-",
		KeyURL:       "https://platform.openai.com/api-keys",
		DefaultModel: "gpt-6.2-sol",
		BaseURL:      "https://api.openai.com/v1",
	},
	{
		ID:           "openrouter",
		Label:        "OpenRouter",
		Aliases:      []string{"or"},
		KeyPrefix:    "sk-or-",
		KeyURL:       "https://openrouter.ai/settings/keys",
		DefaultModel: "anthropic/claude-sonnet-4.5",
		BaseURL:      "https://openrouter.ai/api/v1",
	},
	{
		ID:          "claude-cli",
		Label:       "Claude CLI",
		Aliases:     []string{"claude-code", "claudecode", "cc"},
		CLI:         "claude",
		ModelsLike:  "claude",
		InstallHint: "install Claude Code (https://claude.com/claude-code), then run `claude` once to log in",
	},
	{
		ID:          "codex-cli",
		Label:       "Codex CLI",
		Aliases:     []string{"codex"},
		CLI:         "codex",
		InstallHint: "install it with `npm install -g @openai/codex`, then run `codex login`",
	},
}

func findProvider(id string) *Provider {
	for i := range Providers {
		if Providers[i].ID == id {
			return &Providers[i]
		}
	}
	return nil
}

// LookPath finds a command on PATH; a variable so tests can fake it.
var LookPath = exec.LookPath

// CLIPath returns the full path of the provider's CLI, or "" when it is not
// installed (or the provider is not a CLI).
func (p *Provider) CLIPath() string {
	if !p.IsCLI() {
		return ""
	}
	path, err := LookPath(p.CLI)
	if err != nil {
		return ""
	}
	return path
}
