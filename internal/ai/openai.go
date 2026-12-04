package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"sumit/internal/git"
)

// OpenAI and OpenRouter both speak the OpenAI Chat Completions format.

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	Choices []struct {
		Message      chatMessage `json:"message"`
		FinishReason string      `json:"finish_reason"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// compatEffort maps sumit's effort levels onto the low/medium/high these APIs accept.
func compatEffort(e string) string {
	switch e {
	case "xhigh", "max":
		return "high"
	}
	return e
}

func generateOpenAICompat(ctx context.Context, p *Provider, cfg *Config, sd *git.StagedDiff, style Style, userContext string) (string, error) {
	body := map[string]any{
		"model": cfg.Model(),
		"messages": []chatMessage{
			{Role: "system", Content: systemPromptFor(style)},
			{Role: "user", Content: buildUserPrompt(sd, style, userContext)},
		},
	}
	effort := compatEffort(cfg.EffortLevel())
	if p.ID == "openrouter" {
		body["max_tokens"] = 4000
		// OpenRouter normalizes this across models and ignores it where unsupported.
		body["reasoning"] = map[string]string{"effort": effort}
	} else {
		body["max_completion_tokens"] = 4000
		body["reasoning_effort"] = effort
	}

	text, status, err := postChat(ctx, p, cfg.APIKey(), body)
	// Non-reasoning OpenAI models (e.g. gpt-4o) reject reasoning_effort: retry without it.
	if err != nil && status == 400 && strings.Contains(err.Error(), "reasoning_effort") {
		delete(body, "reasoning_effort")
		text, status, err = postChat(ctx, p, cfg.APIKey(), body)
	}
	if err != nil {
		switch status {
		case 401:
			return "", fmt.Errorf("invalid %s API key (run `sumit key` to set a new one)", p.Label)
		case 429:
			return "", errors.New("rate limited by the API, try again in a moment")
		}
		return "", err
	}
	return text, nil
}

func postChat(ctx context.Context, p *Provider, key string, body map[string]any) (string, int, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return "", 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.BaseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	if p.ID == "openrouter" {
		req.Header.Set("X-Title", "sumit")
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", resp.StatusCode, err
	}

	var cr chatResponse
	jsonErr := json.Unmarshal(raw, &cr)
	if resp.StatusCode != http.StatusOK || (cr.Error != nil && cr.Error.Message != "") {
		msg := strings.TrimSpace(string(raw))
		if jsonErr == nil && cr.Error != nil && cr.Error.Message != "" {
			msg = cr.Error.Message
		}
		return "", resp.StatusCode, fmt.Errorf("%s API error (%d): %s", p.Label, resp.StatusCode, msg)
	}
	if jsonErr != nil {
		return "", resp.StatusCode, fmt.Errorf("unexpected response from %s: %w", p.Label, jsonErr)
	}
	if len(cr.Choices) == 0 {
		return "", resp.StatusCode, fmt.Errorf("%s returned no choices", p.Label)
	}
	return cr.Choices[0].Message.Content, resp.StatusCode, nil
}
