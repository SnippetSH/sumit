package app

import (
	"os"
	"slices"
	"strings"
	"testing"

	"sumit/internal/ai"
)

// fakeLookPath makes only the named CLIs look installed.
func fakeLookPath(t *testing.T, found ...string) {
	t.Helper()
	old := ai.LookPath
	ai.LookPath = func(name string) (string, error) {
		if slices.Contains(found, name) {
			return name, nil
		}
		return "", os.ErrNotExist
	}
	t.Cleanup(func() { ai.LookPath = old })
}

func TestEnsureAPIKeyCLI(t *testing.T) {
	fakeLookPath(t, "claude")
	if err := ensureAPIKey(&ai.Config{Provider: "claude-cli"}); err != nil {
		t.Errorf("detected CLI needs no key, got %v", err)
	}
	if err := ensureAPIKey(&ai.Config{Provider: "codex-cli"}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("missing CLI should say so, got %v", err)
	}
}
