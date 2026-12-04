package ai

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"sumit/internal/git"
)

// Claude CLI and Codex CLI: sumit runs the installed CLI once per message,
// with the prompt on stdin, and reads its answer. The CLI signs in with its
// own login (subscription or key), so sumit keeps no key for them.

func generateCLI(ctx context.Context, p *Provider, cfg *Config, sd *git.StagedDiff, style Style, userContext string) (string, error) {
	path := p.CLIPath()
	if path == "" {
		return "", fmt.Errorf("%s (`%s`) was not found on PATH: %s", p.Label, p.CLI, p.InstallHint)
	}
	// Work in an empty temp folder: the CLI gets everything it needs in the
	// prompt, and must not pick up the repo's CLAUDE.md / AGENTS.md or touch
	// its files.
	dir, err := os.MkdirTemp("", "sumit-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)

	var args []string
	var outFile string
	prompt := buildUserPrompt(sd, style, userContext)
	switch p.ID {
	case "claude-cli":
		// The system prompt goes through a file: a .cmd shim (npm install)
		// can't take a multi-line argument safely.
		sysFile := filepath.Join(dir, "system.txt")
		if err := os.WriteFile(sysFile, []byte(systemPromptFor(style)), 0o600); err != nil {
			return "", err
		}
		args = claudeCLIArgs(sysFile, cfg.Model(), cfg.EffortLevel())
	case "codex-cli":
		outFile = filepath.Join(dir, "message.txt")
		args = codexCLIArgs(outFile, cfg.Model(), cfg.EffortLevel())
		// Codex has no system prompt option for exec: put it first.
		prompt = "<instructions>\n" + systemPromptFor(style) + "\n</instructions>\n\n" +
			prompt + "\nAnswer with the message only. Do not run commands or read files: the diff above is all you need."
	default:
		return "", fmt.Errorf("%s is not a CLI provider", p.Label)
	}

	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(prompt)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	// A .cmd shim runs under cmd.exe; if the timeout kills only that, don't
	// wait forever on the child still holding the pipes.
	cmd.WaitDelay = 3 * time.Second

	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("%s timed out", p.Label)
		}
		detail := lastLines(stderr.String(), 6)
		if detail == "" {
			detail = lastLines(stdout.String(), 6)
		}
		if detail == "" {
			detail = err.Error()
		}
		return "", fmt.Errorf("%s failed: %s\n(check that `%s` works and is logged in, or run `sumit key` to pick another provider)", p.Label, detail, p.CLI)
	}

	text := stdout.String()
	if outFile != "" {
		// Codex prints progress too; its last message alone is in outFile.
		if b, err := os.ReadFile(outFile); err == nil && strings.TrimSpace(string(b)) != "" {
			text = string(b)
		}
	}
	if strings.TrimSpace(text) == "" {
		return "", fmt.Errorf("%s returned an empty response", p.Label)
	}
	return text, nil
}

func claudeCLIArgs(systemFile, model, effort string) []string {
	args := []string{
		"-p",
		"--system-prompt-file", systemFile,
		"--tools", "", // no tools: just answer
		"--output-format", "text",
		"--no-session-persistence",
		"--strict-mcp-config", // don't start the user's MCP servers
		"--effort", effort,
	}
	if model != "" {
		args = append(args, "--model", model)
	}
	return args
}

func codexCLIArgs(outFile, model, effort string) []string {
	args := []string{
		"exec",
		"--skip-git-repo-check",
		"--sandbox", "read-only",
		"--color", "never",
		"--output-last-message", outFile,
		"-c", "model_reasoning_effort=" + codexEffort(effort),
	}
	if model != "" {
		args = append(args, "--model", model)
	}
	return append(args, "-") // read the prompt from stdin
}

// codexEffort maps sumit's effort onto Codex's minimal/low/medium/high/xhigh.
func codexEffort(e string) string {
	if e == "max" {
		return "xhigh"
	}
	return e
}

// lastLines returns the last n non-empty lines of s, joined.
func lastLines(s string, n int) string {
	var lines []string
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
