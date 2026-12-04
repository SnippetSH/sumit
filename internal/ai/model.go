package ai

import (
	"fmt"
	"regexp"
	"strings"
)

// ModelInfo is one supported model.
type ModelInfo struct {
	ID      string
	Name    string // family / codename used in short names: "opus", "astra"
	Version string // "5.5", "6.2"
}

// Supported models per provider. The first entry is the provider default.
// OpenRouter and the Codex CLI have no list: any model ID is accepted as-is.
var supportedModels = map[string][]ModelInfo{
	"claude": {
		{ID: "claude-sonnet-5-5", Name: "sonnet", Version: "5.5"},
		{ID: "claude-opus-5-5", Name: "opus", Version: "5.5"},
		{ID: "claude-fable-5-2", Name: "fable", Version: "5.2"},
		{ID: "claude-haiku-5-5", Name: "haiku", Version: "5.5"},
	},
	"openai": {
		{ID: "gpt-6.2-sol", Name: "sol", Version: "6.2"},
		{ID: "gpt-6.2-astra", Name: "astra", Version: "6.2"},
		{ID: "gpt-6.1-terra", Name: "terra", Version: "6.1"},
		{ID: "gpt-6-luna", Name: "luna", Version: "6"},
	},
}

// Words that only say which vendor, not which model.
var vendorWords = map[string]bool{"claude": true, "anthropic": true, "gpt": true, "openai": true, "chatgpt": true}

// Model picked when the input is just the vendor name.
var vendorOnly = map[string]map[string]string{
	"claude": {"claude": "sonnet"},
	"openai": {"gpt": "sol"},
}

var tokenRe = regexp.MustCompile(`[a-z]+|\d+(?:[.\-_]\d+)?`)

// modelCatalog is the provider whose model list applies: the Claude CLI
// takes the same names as the Claude API.
func modelCatalog(provider string) string {
	if p := findProvider(provider); p != nil && p.ModelsLike != "" {
		return p.ModelsLike
	}
	return provider
}

func isSupportedModel(provider, id string) bool {
	provider = modelCatalog(provider)
	list, ok := supportedModels[provider]
	if !ok {
		return true // free-form provider (OpenRouter)
	}
	for _, m := range list {
		if m.ID == id {
			return true
		}
	}
	return false
}

// ResolveModel turns input into a supported model ID for the provider.
// The model is picked by name only (case-insensitive):
//
//	claude: opus, fable, sonnet, haiku
//	openai: astra, sol, terra, luna
//
// A version may follow the name ("opus 4.8", "gpt-6-sol"). If it differs from
// the supported one, the supported version is used and warning explains it.
// A vendor word ("claude", "gpt") is allowed, so full IDs work too.
// Just "claude" means sonnet; just "gpt" means sol.
// OpenRouter IDs pass through unchanged.
func ResolveModel(provider, input string) (id, warning string, err error) {
	provider = modelCatalog(provider)
	s := strings.ToLower(strings.TrimSpace(input))
	if s == "" {
		return "", "", fmt.Errorf("empty model name")
	}
	list, ok := supportedModels[provider]
	if !ok {
		return strings.TrimSpace(input), "", nil
	}
	if n, ok := vendorOnly[provider][s]; ok {
		s = n // just "claude" -> sonnet, just "gpt" -> sol
	}

	var name, version string
	for _, tok := range tokenRe.FindAllString(s, -1) {
		switch {
		case tok[0] >= '0' && tok[0] <= '9':
			if version != "" {
				return "", "", unsupportedErr(provider, input)
			}
			version = strings.NewReplacer("-", ".", "_", ".").Replace(tok)
		case vendorWords[tok]:
			// ignore
		default:
			if name != "" {
				return "", "", unsupportedErr(provider, input)
			}
			name = tok
		}
	}

	for _, m := range list {
		if m.Name != name {
			continue
		}
		if version != "" && version != m.Version {
			warning = fmt.Sprintf("%s %s is not supported; saved as %s (version %s)", name, version, m.ID, m.Version)
		}
		return m.ID, warning, nil
	}
	return "", "", unsupportedErr(provider, input)
}

// SupportedNames lists the model names the provider takes, comma-separated
// ("" for providers that take any model ID).
func SupportedNames(provider string) string {
	provider = modelCatalog(provider)
	var names []string
	for _, m := range supportedModels[provider] {
		names = append(names, m.Name)
	}
	return strings.Join(names, ", ")
}

func unsupportedErr(provider, input string) error {
	return fmt.Errorf("%q is not a supported model; use one of: %s", input, SupportedNames(provider))
}
