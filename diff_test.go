package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseExts(t *testing.T) {
	got := parseExts("rs, .PY  go,,")
	want := []string{".rs", ".py", ".go"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseExts = %v, want %v", got, want)
	}
	if parseExts(" , ") != nil {
		t.Fatal("empty spec should give no extensions")
	}
}

func TestHasExt(t *testing.T) {
	exts := []string{".rs", ".py"}
	for f, want := range map[string]bool{
		"omok_rules/core/src/lib.rs": true,
		"train/Model.PY":             true,
		"omok_rules/Cargo.toml":      false,
		"train/uv.lock":              false,
		"Makefile":                   false,
	} {
		if hasExt(f, exts) != want {
			t.Errorf("hasExt(%q) = %v, want %v", f, !want, want)
		}
	}
}

func TestIsSensitive(t *testing.T) {
	extra := []string{"secrets/", "*.secret"}
	for f, want := range map[string]bool{
		".env":                          true,
		"app/.env":                      true,
		".env.local":                    true,
		".env.production":               true,
		".env.example":                  false,
		"config/.env.sample":            false,
		".ENV.TEMPLATE":                 false,
		"certs/server.pem":              true,
		"tls.key":                       true,
		"monkey":                        false,
		"keys/id_ed25519":               true,
		"keys/id_ed25519.pub":           false,
		"gcp/service-account-prod.json": true,
		"credentials.json":              true,
		"infra/prod.tfvars":             true,
		".npmrc":                        true,
		"main.go":                       false,
		"README.md":                     false,
		"envelope.go":                   false,
		"secrets/db.txt":                true, // extra: directory
		"api.secret":                    true, // extra: glob
	} {
		if got := isSensitive(f, extra); got != want {
			t.Errorf("isSensitive(%q) = %v, want %v", f, got, want)
		}
	}
}

func TestTopPathspecs(t *testing.T) {
	got := topPathspecs([]string{"main.go", "sub/a[1].go"})
	want := []string{":(top,literal)main.go", ":(top,literal)sub/a[1].go"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("topPathspecs = %q, want %q", got, want)
	}
}

// collectStagedDiff must send the same diff from a subdirectory as from the
// repo root, and must never send the content of secret-looking files.
func TestCollectStagedDiffFromSubdir(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(name, body string) {
		t.Helper()
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q")
	write("main.go", "package main // ROOT_MARKER\n")
	write("sub/util.go", "package sub // SUB_MARKER\n")
	write("sub/.env", "TOKEN=SECRET_MARKER\n")
	run("add", "-A")

	for _, dir := range []string{root, filepath.Join(root, "sub")} {
		t.Chdir(dir)
		sd, err := collectStagedDiff(nil, nil, nil)
		if err != nil {
			t.Fatalf("from %s: %v", dir, err)
		}
		for _, m := range []string{"ROOT_MARKER", "SUB_MARKER"} {
			if !strings.Contains(sd.Diff, m) {
				t.Errorf("from %s: diff is missing %s:\n%s", dir, m, sd.Diff)
			}
		}
		if strings.Contains(sd.Diff, "SECRET_MARKER") {
			t.Errorf("from %s: diff contains the .env content", dir)
		}
		if !reflect.DeepEqual(sd.Sensitive, []string{"sub/.env"}) {
			t.Errorf("from %s: Sensitive = %q, want [sub/.env]", dir, sd.Sensitive)
		}
	}
}
