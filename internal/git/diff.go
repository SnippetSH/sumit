// Package git reads and changes the repository through the git command: the
// staged diff sumit sends to the AI, staging helpers, and the commit itself.
package git

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"path"
	"strings"
)

// Files that are generated, vendored or binary: they add noise and tokens
// but say nothing about what the developer actually changed.
var defaultIgnore = []string{
	// lock files
	"package-lock.json", "npm-shrinkwrap.json", "yarn.lock", "pnpm-lock.yaml",
	"bun.lockb", "bun.lock", "go.sum", "Cargo.lock", "poetry.lock", "Pipfile.lock",
	"uv.lock", "composer.lock", "Gemfile.lock", "Podfile.lock", "pubspec.lock",
	"mix.lock", "flake.lock", "packages.lock.json", "gradle.lockfile", "*.lock",
	// build output / dependencies
	"node_modules/", "dist/", "build/", "out/", ".next/", ".nuxt/", "coverage/",
	"vendor/", "bin/", "obj/", "target/", "__pycache__/", ".turbo/", ".cache/",
	// minified / generated
	"*.min.js", "*.min.css", "*.map", "*.pb.go", "*_pb2.py", "*.g.dart",
	"*.generated.*", "*_generated.*", "*.snap",
	// binaries & media
	"*.png", "*.jpg", "*.jpeg", "*.gif", "*.ico", "*.webp", "*.bmp", "*.pdf",
	"*.woff", "*.woff2", "*.ttf", "*.otf", "*.eot", "*.mp3", "*.mp4", "*.wav",
	"*.zip", "*.tar", "*.gz", "*.7z", "*.exe", "*.dll", "*.so", "*.dylib",
	"*.jar", "*.class", "*.pyc", "*.wasm",
	// OS junk
	".DS_Store", "Thumbs.db",
}

// Files that usually hold secrets. They are never sent to the AI, and sumit
// asks before committing them (or refuses when it cannot ask).
var defaultSensitive = []string{
	// environment files
	".env", ".env.*",
	// private keys & certificates
	"*.pem", "*.key", "*.p12", "*.pfx", "*.jks", "*.keystore",
	"id_rsa", "id_dsa", "id_ecdsa", "id_ed25519",
	// credentials
	"credentials.json", "service-account*.json", ".netrc", "_netrc",
	".npmrc", ".pypirc", "*.tfvars",
}

// Templates that match the patterns above but hold no real secrets.
var safeEnvNames = []string{
	".env.example", ".env.sample", ".env.template", ".env.dist", ".env.defaults",
}

// isSensitive reports whether file looks like it holds secrets.
func isSensitive(file string, extra []string) bool {
	base := path.Base(strings.ReplaceAll(file, "\\", "/"))
	for _, s := range safeEnvNames {
		if strings.EqualFold(base, s) {
			return false
		}
	}
	return isIgnored(file, defaultSensitive) || isIgnored(file, extra)
}

// SensitiveOf returns the files in list that look like they hold secrets.
func SensitiveOf(files, extra []string) []string {
	var out []string
	for _, f := range files {
		if isSensitive(f, extra) {
			out = append(out, f)
		}
	}
	return out
}

// isIgnored reports whether a repo-relative path matches any pattern.
// "dir/" matches that directory anywhere in the path; other patterns are
// matched against the file's base name, or the full path if they contain "/".
func isIgnored(file string, patterns []string) bool {
	file = strings.ReplaceAll(file, "\\", "/")
	base := path.Base(file)
	for _, p := range patterns {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if strings.HasSuffix(p, "/") {
			dir := strings.TrimSuffix(p, "/")
			if strings.HasPrefix(file, dir+"/") || strings.Contains(file, "/"+dir+"/") {
				return true
			}
			continue
		}
		target := base
		if strings.Contains(p, "/") {
			target = file
		}
		if ok, _ := path.Match(p, target); ok {
			return true
		}
	}
	return false
}

// ParseExts turns "rs,py" / ".rs .py" into lowercase ".rs", ".py".
func ParseExts(spec string) []string {
	var exts []string
	for _, e := range strings.FieldsFunc(spec, func(r rune) bool { return r == ',' || r == ' ' }) {
		e = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(e), "."))
		if e != "" {
			exts = append(exts, "."+e)
		}
	}
	return exts
}

// hasExt reports whether file ends in one of exts (case-insensitive).
func hasExt(file string, exts []string) bool {
	ext := strings.ToLower(path.Ext(strings.ReplaceAll(file, "\\", "/")))
	for _, e := range exts {
		if ext == e {
			return true
		}
	}
	return false
}

// Run runs git with args and returns its output. On failure the error
// carries what git printed.
func Run(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), msg)
	}
	return out.String(), nil
}

// StagedDiff is what is staged, split into what is sent to the AI and what
// is only named.
type StagedDiff struct {
	Included  []string // files whose diff is sent
	Skipped   []string // staged files filtered out (sent by name only)
	Sensitive []string // staged files that look like secrets (also in Skipped)
	Diff      string

	// SensitiveOK is set once the user agreed to commit Sensitive files,
	// so they are not asked twice.
	SensitiveOK bool
}

// ErrNothingStaged is returned by CollectStagedDiff when the index is empty.
var ErrNothingStaged = errors.New("nothing staged")

// splitNUL splits `git ... -z` output into names.
func splitNUL(out string) []string {
	var names []string
	for _, n := range strings.Split(out, "\x00") {
		if n != "" {
			names = append(names, n)
		}
	}
	return names
}

// FilesToStage lists the files `git add -A` would add or modify in the index:
// untracked files not covered by .gitignore, plus modified tracked files.
// Deletions are left out: removing a secret file from the repo is fine.
func FilesToStage() ([]string, error) {
	untracked, err := Run("ls-files", "-z", "--full-name", "--others", "--exclude-standard", ":/")
	if err != nil {
		return nil, err
	}
	modified, err := Run("diff", "-z", "--name-only", "--diff-filter=d")
	if err != nil {
		return nil, err
	}
	return append(splitNUL(untracked), splitNUL(modified)...), nil
}

// Unstage removes files (repo-root relative) from the index, keeping the
// working-tree copies. Works on a branch with no commits yet, too.
func Unstage(files []string) error {
	_, err := Run(append([]string{"reset", "-q", "--"}, topPathspecs(files)...)...)
	return err
}

// topPathspecs turns repo-root-relative paths (as `git diff --name-only`
// prints them) into pathspecs that mean the same file from any subdirectory.
// Plain paths would be read relative to the current directory instead.
func topPathspecs(files []string) []string {
	specs := make([]string, len(files))
	for i, f := range files {
		specs[i] = ":(top,literal)" + f // literal: no glob in names like "a[1].go"
	}
	return specs
}

// UnstagedChanges lists modified/untracked files as `git status --short` lines.
func UnstagedChanges() ([]string, error) {
	out, err := Run("-c", "core.quotepath=false", "status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		if strings.TrimSpace(l) != "" {
			lines = append(lines, l)
		}
	}
	return lines, nil
}

// maxDiffBytes caps what we send so a huge refactor doesn't blow up cost.
const maxDiffBytes = 120_000

// CollectStagedDiff gathers the staged diff. If onlyExts is non-empty, only
// files with those extensions have their diff sent; the rest are listed as skipped.
func CollectStagedDiff(extraIgnore, extraSensitive, onlyExts []string) (*StagedDiff, error) {
	if _, err := Run("rev-parse", "--is-inside-work-tree"); err != nil {
		return nil, errors.New("not inside a git repository")
	}
	names, err := Run("-c", "core.quotepath=false", "diff", "--staged", "--name-only")
	if err != nil {
		return nil, err
	}
	patterns := append(append([]string{}, defaultIgnore...), extraIgnore...)

	sd := &StagedDiff{}
	for _, f := range strings.Split(strings.TrimSpace(names), "\n") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if isSensitive(f, extraSensitive) {
			// never send secrets to the AI, whatever the user decides later
			sd.Sensitive = append(sd.Sensitive, f)
			sd.Skipped = append(sd.Skipped, f)
		} else if isIgnored(f, patterns) || (len(onlyExts) > 0 && !hasExt(f, onlyExts)) {
			sd.Skipped = append(sd.Skipped, f)
		} else {
			sd.Included = append(sd.Included, f)
		}
	}
	if len(sd.Included) == 0 && len(sd.Skipped) == 0 {
		return nil, ErrNothingStaged
	}
	if len(sd.Included) == 0 {
		return sd, nil
	}

	args := []string{"-c", "core.quotepath=false", "diff", "--staged",
		"--no-color", "--no-ext-diff", "--unified=3", "--"}
	args = append(args, topPathspecs(sd.Included)...)
	diff, err := Run(args...)
	if err != nil {
		return nil, err
	}
	if len(diff) > maxDiffBytes {
		diff = diff[:maxDiffBytes] + "\n\n[diff truncated: too large, summarize based on what is shown and the file list]\n"
	}
	sd.Diff = diff
	return sd, nil
}
