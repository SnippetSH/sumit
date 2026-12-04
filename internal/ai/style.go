package ai

import (
	"errors"
	"fmt"
	"strings"
)

// Message modes.
const (
	ModeSimple       = "simple"       // sumit's own one-line `upd: ...` style
	ModeConventional = "conventional" // Conventional Commits: type(scope): subject
)

const defaultMode = ModeSimple

// Style is what kind of message to ask the model for.
type Style struct {
	mode string // ModeSimple or ModeConventional
	body bool   // add a body under the header (conventional only)
}

// ResolveMode accepts simple/conventional and short forms.
func ResolveMode(input string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(input)) {
	case "s", "simple", "default":
		return ModeSimple, nil
	case "c", "cc", "conv", "conventional":
		return ModeConventional, nil
	}
	return "", fmt.Errorf("unrecognized mode %q (use simple or conventional, or s/c)", input)
}

// ResolveOnOff accepts on/off and the usual yes/no spellings.
func ResolveOnOff(input string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(input)) {
	case "on", "true", "yes", "y", "1":
		return true, nil
	case "off", "false", "no", "n", "0":
		return false, nil
	}
	return false, fmt.Errorf("expected on or off, got %q", input)
}

// ResolveStyle combines the saved settings with this run's flags.
// mode is "" when -m was not given; body/noBody are -b / --no-body.
func ResolveStyle(cfg *Config, mode string, body, noBody bool) (Style, error) {
	s := Style{mode: cfg.MessageMode()}
	if mode != "" {
		s.mode = mode
	}
	if body && noBody {
		return s, errors.New("--body and --no-body cannot be used together")
	}
	if body && s.mode != ModeConventional {
		return s, errors.New("--body only works in conventional mode (add -m conventional, or run `sumit mode conventional`)")
	}
	// The saved "always body" setting only applies in conventional mode.
	s.body = s.mode == ModeConventional && (body || (cfg.Body && !noBody))
	return s, nil
}

// String is the style as shown to the user: "conventional + body".
func (s Style) String() string {
	if s.body {
		return s.mode + " + body"
	}
	return s.mode
}

const simplePrompt = `You write git commit messages from a staged diff.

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

const conventionalHeaderRules = `Header format (Conventional Commits 1.0.0): <type>(<scope>): <subject>
Types (pick the single best one):
- feat: a new feature for the user
- fix: a bug fix
- docs: documentation only
- style: formatting, whitespace, missing semicolons; no code meaning changes
- refactor: code change that neither fixes a bug nor adds a feature
- perf: a performance improvement
- test: adding or fixing tests
- build: build system, packaging, or dependencies
- ci: CI configuration and scripts
- chore: other maintenance that doesn't touch src or tests
- revert: reverts a previous commit

Header rules:
- The scope is optional: a short lowercase noun for the area touched (e.g. "auth", "parser", "api"). Omit it when the change spans the whole project or no single area fits.
- Add "!" before the colon (e.g. "feat(api)!: ...") only for a breaking change.
- English, imperative mood, lowercase start after the colon, no trailing period.
- Keep the whole header under 72 characters, ideally under 60.
- Describe WHAT changed at a high level, not line-by-line details.`

const conventionalPrompt = `You write git commit messages from a staged diff, following Conventional Commits.

Output exactly ONE line, the header, nothing else: no body, no quotes, no markdown, no explanation.

` + conventionalHeaderRules

const conventionalBodyPrompt = `You write git commit messages from a staged diff, following Conventional Commits.

Output the commit message only: no quotes, no code fences, no explanation around it.

Structure:
<header>
<blank line>
<body>
[<blank line>
<footer>]

` + conventionalHeaderRules + `

Body rules:
- Explain what changed and why, for a reviewer reading the log later. Do not restate the diff line by line.
- Use short "- " bullet points (one per logical change, usually 2-5), or one short paragraph for a single focused change.
- Wrap lines at 72 characters. Plain text, no markdown headings or bold.
- Small changes get a small body: one or two bullets is fine.

Footer (only when it applies, otherwise leave it out):
- "BREAKING CHANGE: <what breaks and how to migrate>" for a breaking change (also mark the header with "!").`

func systemPromptFor(s Style) string {
	switch {
	case s.mode == ModeConventional && s.body:
		return conventionalBodyPrompt
	case s.mode == ModeConventional:
		return conventionalPrompt
	}
	return simplePrompt
}

// finalInstruction is the last line of the user prompt.
func finalInstruction(s Style) string {
	switch {
	case s.mode == ModeConventional && s.body:
		return "Write the commit message (header, blank line, body)."
	case s.mode == ModeConventional:
		return "Write the commit message header line."
	}
	return "Write the commit message line."
}
