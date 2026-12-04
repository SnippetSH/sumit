package ai

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"sumit/internal/git"
)

// ShowUsage prints token usage per request (set by -v).
var ShowUsage bool

// buildUserPrompt is the whole user message: the diff part, then the request.
func buildUserPrompt(sd *git.StagedDiff, style Style, userContext string) string {
	return buildDiffPrompt(sd) + "\n" + buildRequestPrompt(style, userContext)
}

// buildRequestPrompt is the part of the user message that changes between
// regenerations (the user's context and the final instruction), kept apart
// from the diff so the diff can stay cached.
func buildRequestPrompt(style Style, userContext string) string {
	var b strings.Builder
	if c := strings.TrimSpace(userContext); c != "" {
		b.WriteString("Context from the author (use it for intent, the reason behind the change, and wording; the diff is still the source of truth for what changed):\n<context>\n")
		b.WriteString(c)
		b.WriteString("\n</context>\n\n")
	}
	b.WriteString(finalInstruction(style))
	return b.String()
}

// buildDiffPrompt lists the changed files and the diff.
func buildDiffPrompt(sd *git.StagedDiff) string {
	var b strings.Builder
	b.WriteString("Changed files:\n")
	for _, f := range sd.Included {
		_, _ = b.WriteString("- " + f + "\n")
	}
	if len(sd.Skipped) > 0 {
		b.WriteString("\nAlso changed (content omitted: generated/lock/binary or filtered out; mention only if they are the whole change):\n")
		for _, f := range sd.Skipped {
			_, _ = b.WriteString("- " + f + "\n")
		}
	}
	if sd.Diff != "" {
		b.WriteString("\n<diff>\n")
		b.WriteString(sd.Diff)
		b.WriteString("\n</diff>\n")
	}
	return b.String()
}

// GenerateMessage asks the active provider for a message. userContext is
// optional text from the user (-c, or `c` at the prompt).
func GenerateMessage(ctx context.Context, cfg *Config, sd *git.StagedDiff, style Style, userContext string) (string, error) {
	var text string
	var err error
	switch p := cfg.ActiveProvider(); {
	case p.IsCLI():
		text, err = generateCLI(ctx, p, cfg, sd, style, userContext)
	case p.ID == "claude":
		text, err = generateClaude(ctx, cfg, sd, style, userContext)
	default:
		text, err = generateOpenAICompat(ctx, p, cfg, sd, style, userContext)
	}
	if err != nil {
		return "", err
	}
	msg := cleanMessage(text, style.body)
	if msg == "" {
		return "", errors.New("the model returned an empty response")
	}
	return msg, nil
}

func generateClaude(ctx context.Context, cfg *Config, sd *git.StagedDiff, style Style, userContext string) (string, error) {
	model, effort := cfg.Model(), cfg.EffortLevel()
	client := anthropic.NewClient(option.WithAPIKey(cfg.APIKey()))

	params := anthropic.BetaMessageNewParams{
		Model:     anthropic.Model(model),
		MaxTokens: 4000,
		System:    []anthropic.BetaTextBlockParam{{Text: systemPromptFor(style)}},
		Messages: []anthropic.BetaMessageParam{
			anthropic.NewBetaUserMessage(
				anthropic.BetaContentBlockParamUnion{OfText: &anthropic.BetaTextBlockParam{
					Text: buildDiffPrompt(sd),
					// Cache system prompt + diff, so regenerating (`r`, or `c`
					// with new context) within 5 minutes reads them from cache
					// at a fraction of the price.
					CacheControl: anthropic.NewBetaCacheControlEphemeralParam(),
				}},
				anthropic.BetaContentBlockParamUnion{OfText: &anthropic.BetaTextBlockParam{
					Text: buildRequestPrompt(style, userContext),
				}},
			),
		},
		OutputConfig: anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffort(effort)},
	}
	// If a safety classifier declines, let the API retry on a fallback model.
	// Haiku 5.5 has no server-side fallback, so it's left off there.
	if model != "claude-haiku-5-5" {
		params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
		params.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
	}
	resp, err := client.Beta.Messages.New(ctx, params)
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
	if ShowUsage {
		u := resp.Usage
		fmt.Fprintf(os.Stderr, "  tokens: input %d (cache write %d, cache read %d), output %d\n",
			u.InputTokens, u.CacheCreationInputTokens, u.CacheReadInputTokens, u.OutputTokens)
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
	if strings.TrimSpace(text) == "" {
		return "", fmt.Errorf("empty response from model (stop reason: %s)", resp.StopReason)
	}
	return text, nil
}

// cleanMessage tidies the model's output. For a one-line message it keeps the
// first non-empty line and strips stray quoting. With multiline (a body was
// asked for) it keeps every line, dropping code fences, trailing spaces and
// extra blank lines, and makes sure a blank line follows the header.
func cleanMessage(s string, multiline bool) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if !multiline {
		for _, line := range strings.Split(s, "\n") {
			if line = trimQuotes(line); line != "" {
				return line
			}
		}
		return ""
	}

	var lines []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimRight(line, " \t")
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			continue
		}
		if len(lines) == 0 {
			if line = trimQuotes(line); line == "" {
				continue // leading blank lines
			}
			lines = append(lines, line, "")
			continue
		}
		if line == "" && lines[len(lines)-1] == "" {
			continue // collapse blank runs (and the one after the header)
		}
		lines = append(lines, line)
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

func trimQuotes(line string) string {
	line = strings.TrimSpace(line)
	line = strings.Trim(line, "`\"'")
	return strings.TrimSpace(line)
}
