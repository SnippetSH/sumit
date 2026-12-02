package main

import "testing"

func TestResolveModel(t *testing.T) {
	ok := []struct {
		provider, in, want string
		warn               bool
	}{
		{"claude", "opus", "claude-opus-5-5", false},
		{"claude", "OPUS", "claude-opus-5-5", false},
		{"claude", "Fable", "claude-fable-5-2", false},
		{"claude", "sonnet", "claude-sonnet-5-5", false},
		{"claude", "haiku", "claude-haiku-5-5", false},
		{"claude", "opus 5.5", "claude-opus-5-5", false},
		{"claude", "claude-sonnet-5-5", "claude-sonnet-5-5", false},
		{"claude", "opus 4.8", "claude-opus-5-5", true},
		{"claude", "Sonnet5", "claude-sonnet-5-5", true},
		{"claude", "haiku-4-5", "claude-haiku-5-5", true},
		{"openai", "astra", "gpt-6.2-astra", false},
		{"openai", "SOL", "gpt-6.2-sol", false},
		{"openai", "terra", "gpt-6.1-terra", false},
		{"openai", "luna", "gpt-6-luna", false},
		{"openai", "gpt-6.2-sol", "gpt-6.2-sol", false},
		{"openai", "astra 6.1", "gpt-6.2-astra", true},
		{"openai", "gpt-5-luna", "gpt-6-luna", true},
		{"openrouter", "openai/gpt-6.2-sol", "openai/gpt-6.2-sol", false},
		{"claude", "claude", "claude-sonnet-5-5", false},
		{"claude", " Claude ", "claude-sonnet-5-5", false},
		{"openai", "gpt", "gpt-6.2-sol", false},
		{"openai", "GPT", "gpt-6.2-sol", false},
	}
	for _, c := range ok {
		got, warning, err := resolveModel(c.provider, c.in)
		if err != nil || got != c.want || (warning != "") != c.warn {
			t.Errorf("resolveModel(%s, %q) = %q, warn=%q, %v; want %q, warn=%v",
				c.provider, c.in, got, warning, err, c.want, c.warn)
		}
	}

	bad := []struct{ provider, in string }{
		{"claude", "mythos"},     // not offered
		{"claude", "gpt"},        // other provider's vendor word
		{"claude", "claude 5.5"}, // vendor + version, no model name
		{"claude", "5.5"},        // version alone
		{"claude", "astra"},      // other provider's name
		{"openai", "claude"},     // other provider's vendor word
		{"openai", "6.2"},        // version alone
		{"openai", "gpt-5-mini"}, // unknown name
		{"openai", "opus"},       // other provider's name
		{"openai", "astra sol"},  // two names
	}
	for _, c := range bad {
		if got, _, err := resolveModel(c.provider, c.in); err == nil {
			t.Errorf("resolveModel(%s, %q) = %q; want error", c.provider, c.in, got)
		}
	}
}

func TestStaleModelFallsBack(t *testing.T) {
	cfg := &Config{Provider: "openai", Models: map[string]string{"openai": "gpt-5"}}
	if cfg.model() != "gpt-6.2-astra" || cfg.staleModel() != "gpt-5" {
		t.Errorf("model=%q stale=%q", cfg.model(), cfg.staleModel())
	}
}
