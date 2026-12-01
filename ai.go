package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

const systemPrompt = `You write git commit messages from a staged diff.

Output exactly ONE line, nothing else: no quotes, no markdown, no explanation.

Format: <type>: <summary>
Types (pick the single best one):
- feat: a new user-facing feature or capability
- new: a new file, module, component, or endpoint added
- upd: a modification or improvement to existing behavior
- fix: a bug fix
- refactor: restructuring code without changing behavior
- del: removal of code, files, or features

Rules:
- English, imperative mood, lowercase start after the colon.
- Keep it as short as possible: ideally under 60 characters, one sentence (at most 1.5 if truly needed).
- Describe WHAT changed at a high level, not line-by-line details.
- Small tweaks get small messages. Example: a minor change to the server API that fetches user data -> "upd: update user data fetch API".`

func buildUserPrompt(sd *StagedDiff) string {
	var b strings.Builder
	b.WriteString("Changed files:\n")
	for _, f := range sd.Included {
		b.WriteString("- " + f + "\n")
	}
	if len(sd.Skipped) > 0 {
		b.WriteString("\nAlso changed (generated/lock/binary files, content omitted; mention only if they are the whole change):\n")
		for _, f := range sd.Skipped {
			b.WriteString("- " + f + "\n")
		}
	}
	if sd.Diff != "" {
		b.WriteString("\n<diff>\n")
		b.WriteString(sd.Diff)
		b.WriteString("\n</diff>\n")
	}
	b.WriteString("\nWrite the commit message line.")
	return b.String()
}

func generateMessage(ctx context.Context, cfg *Config, sd *StagedDiff) (string, error) {
	model := cfg.Model
	if model == "" {
		model = defaultModel
	}
	effort := cfg.Effort
	if effort == "" {
		effort = defaultEffort
	}
	client := anthropic.NewClient(option.WithAPIKey(cfg.APIKey))

	resp, err := client.Beta.Messages.New(ctx, anthropic.BetaMessageNewParams{
		Model:     anthropic.Model(model),
		MaxTokens: 4000,
		System:    []anthropic.BetaTextBlockParam{{Text: systemPrompt}},
		Messages: []anthropic.BetaMessageParam{
			anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(buildUserPrompt(sd))),
		},
		OutputConfig: anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffort(effort)},
		// If a safety classifier declines, let the API retry on a fallback model.
		Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
		Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
	})
	if err != nil {
		var apiErr *anthropic.Error
		if errors.As(err, &apiErr) {
			switch apiErr.StatusCode {
			case 401:
				return "", errors.New("invalid API key (run `sumit key` to set a new one)")
			case 429:
				return "", errors.New("rate limited by the API, try again in a moment")
			}
		}
		return "", err
	}
	if resp.StopReason == anthropic.BetaStopReasonRefusal {
		return "", errors.New("the model declined to answer for this diff")
	}

	var text string
	for _, block := range resp.Content {
		if t, ok := block.AsAny().(anthropic.BetaTextBlock); ok {
			text += t.Text
		}
	}
	msg := cleanMessage(text)
	if msg == "" {
		return "", fmt.Errorf("empty response from model (stop reason: %s)", resp.StopReason)
	}
	return msg, nil
}

// cleanMessage keeps the first non-empty line and strips stray quoting.
func cleanMessage(s string) string {
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		line = strings.Trim(line, "`\"'")
		line = strings.TrimSpace(line)
		if line != "" {
			return line
		}
	}
	return ""
}
