package main

type Provider struct {
	ID           string
	Label        string
	Aliases      []string
	KeyPrefix    string
	KeyURL       string
	DefaultModel string
	BaseURL      string // OpenAI-compatible chat completions base (empty for Claude)
}

// The first entry is the default.
var providers = []Provider{
	{
		ID:           "claude",
		Label:        "Claude (Anthropic)",
		Aliases:      []string{"anthropic"},
		KeyPrefix:    "sk-ant-",
		KeyURL:       "https://platform.claude.com/settings/keys",
		DefaultModel: "claude-sonnet-5-5",
	},
	{
		ID:           "openai",
		Label:        "OpenAI (ChatGPT)",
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
}

func findProvider(id string) *Provider {
	for i := range providers {
		if providers[i].ID == id {
			return &providers[i]
		}
	}
	return nil
}
