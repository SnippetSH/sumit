package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// When SUMIT_FAKE_CLI is set, the test binary plays the Claude or Codex CLI:
// it checks it got the prompt and answers like the real one would.
func TestMain(m *testing.M) {
	if mode := os.Getenv("SUMIT_FAKE_CLI"); mode != "" {
		os.Exit(fakeCLI(mode))
	}
	os.Exit(m.Run())
}

func fakeCLI(mode string) int {
	in, _ := io.ReadAll(os.Stdin)
	args := os.Args[1:]
	if !strings.Contains(string(in), "<diff>") {
		fmt.Fprintln(os.Stderr, "no diff on stdin")
		return 2
	}
	switch mode {
	case "claude":
		i := slices.Index(args, "--system-prompt-file")
		if i < 0 {
			fmt.Fprintln(os.Stderr, "no system prompt file")
			return 2
		}
		if b, err := os.ReadFile(args[i+1]); err != nil || !strings.Contains(string(b), "commit") {
			fmt.Fprintln(os.Stderr, "bad system prompt file")
			return 2
		}
		fmt.Println("upd: fake claude message")
	case "codex":
		i := slices.Index(args, "--output-last-message")
		if i < 0 || args[len(args)-1] != "-" || !strings.Contains(string(in), "<instructions>") {
			fmt.Fprintln(os.Stderr, "bad codex args")
			return 2
		}
		fmt.Println("progress noise that is not the answer")
		_ = os.WriteFile(args[i+1], []byte("fix: fake codex message\n"), 0o600)
	case "fail":
		fmt.Fprintln(os.Stderr, "Not logged in. Please run /login")
		return 1
	}
	return 0
}

func fakeLookPath(t *testing.T, found ...string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	old := lookPath
	lookPath = func(name string) (string, error) {
		if slices.Contains(found, name) {
			return self, nil
		}
		return "", os.ErrNotExist
	}
	t.Cleanup(func() { lookPath = old })
}

func TestGenerateCLI(t *testing.T) {
	sd := &StagedDiff{Included: []string{"a.go"}, Diff: "+x"}
	style := msgStyle{mode: modeSimple}
	cases := []struct{ provider, fake, want string }{
		{"claude-cli", "claude", "upd: fake claude message"},
		{"codex-cli", "codex", "fix: fake codex message"},
	}
	for _, c := range cases {
		t.Run(c.provider, func(t *testing.T) {
			fakeLookPath(t, "claude", "codex")
			t.Setenv("SUMIT_FAKE_CLI", c.fake)
			cfg := &Config{Provider: c.provider, Models: map[string]string{}}
			got, err := generateMessage(context.Background(), cfg, sd, style, "")
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestGenerateCLIFailure(t *testing.T) {
	fakeLookPath(t, "claude")
	t.Setenv("SUMIT_FAKE_CLI", "fail")
	cfg := &Config{Provider: "claude-cli", Models: map[string]string{}}
	_, err := generateMessage(context.Background(), cfg, &StagedDiff{Diff: "+x"}, msgStyle{mode: modeSimple}, "")
	if err == nil || !strings.Contains(err.Error(), "Not logged in") {
		t.Fatalf("want the CLI's error, got %v", err)
	}
}

func TestEnsureAPIKeyCLI(t *testing.T) {
	fakeLookPath(t, "claude")
	if err := ensureAPIKey(&Config{Provider: "claude-cli"}); err != nil {
		t.Errorf("detected CLI needs no key, got %v", err)
	}
	if err := ensureAPIKey(&Config{Provider: "codex-cli"}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("missing CLI should say so, got %v", err)
	}
}

func TestCLIModels(t *testing.T) {
	id, _, err := resolveModel("claude-cli", "opus")
	if err != nil || id != "claude-opus-5-5" {
		t.Errorf("claude-cli opus = %q, %v", id, err)
	}
	if id, _, _ := resolveModel("codex-cli", "gpt-6.2-sol"); id != "gpt-6.2-sol" {
		t.Errorf("codex-cli takes any model, got %q", id)
	}
	cfg := &Config{Provider: "claude-cli", Models: map[string]string{}}
	if cfg.model() != "" || cfg.modelLabel() != "CLI default" {
		t.Errorf("unset CLI model = %q / %q", cfg.model(), cfg.modelLabel())
	}
	if got := codexCLIArgs(filepath.Join("x", "out"), "", "max"); !slices.Contains(got, "model_reasoning_effort=xhigh") || slices.Contains(got, "--model") {
		t.Errorf("codex args: %v", got)
	}
}
