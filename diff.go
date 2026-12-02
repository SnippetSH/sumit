package main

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

// parseExts turns "rs,py" / ".rs .py" into lowercase ".rs", ".py".
func parseExts(spec string) []string {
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

func git(args ...string) (string, error) {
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

type StagedDiff struct {
	Included []string // files whose diff is sent
	Skipped  []string // staged files filtered out
	Diff     string
}

var errNothingStaged = errors.New("nothing staged")

// unstagedChanges lists modified/untracked files as `git status --short` lines.
func unstagedChanges() ([]string, error) {
	out, err := git("-c", "core.quotepath=false", "status", "--porcelain", "--untracked-files=all")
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

// collectStagedDiff gathers the staged diff. If onlyExts is non-empty, only
// files with those extensions have their diff sent; the rest are listed as skipped.
func collectStagedDiff(extraIgnore, onlyExts []string) (*StagedDiff, error) {
	if _, err := git("rev-parse", "--is-inside-work-tree"); err != nil {
		return nil, errors.New("not inside a git repository")
	}
	names, err := git("-c", "core.quotepath=false", "diff", "--staged", "--name-only")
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
		if isIgnored(f, patterns) || (len(onlyExts) > 0 && !hasExt(f, onlyExts)) {
			sd.Skipped = append(sd.Skipped, f)
		} else {
			sd.Included = append(sd.Included, f)
		}
	}
	if len(sd.Included) == 0 && len(sd.Skipped) == 0 {
		return nil, errNothingStaged
	}
	if len(sd.Included) == 0 {
		return sd, nil
	}

	args := []string{"-c", "core.quotepath=false", "diff", "--staged",
		"--no-color", "--no-ext-diff", "--unified=3", "--"}
	args = append(args, sd.Included...)
	diff, err := git(args...)
	if err != nil {
		return nil, err
	}
	if len(diff) > maxDiffBytes {
		diff = diff[:maxDiffBytes] + "\n\n[diff truncated: too large, summarize based on what is shown and the file list]\n"
	}
	sd.Diff = diff
	return sd, nil
}
