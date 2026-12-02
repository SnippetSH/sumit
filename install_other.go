//go:build !windows

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// macOS file systems are case-insensitive by default; Linux ones are not.
var caseInsensitiveFS = runtime.GOOS == "darwin"

func exeName() string { return "sumit" }

// installDir is ~/.local/bin, the per-user bin folder (XDG). No sudo needed.
func installDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "bin"), nil
}

// rcMarker tags the lines sumit adds to a shell startup file, so they can be
// found again and removed by `sumit uninstall`.
const rcMarker = "# added by `sumit install`"

// shellRC picks the startup file of the user's shell and the line that puts
// ~/.local/bin on PATH in it. ok is false for shells we don't know.
func shellRC(home, shell, goos string) (file, line string, ok bool) {
	const exportLine = `export PATH="$HOME/.local/bin:$PATH"`
	switch filepath.Base(shell) {
	case "zsh":
		return filepath.Join(home, ".zshrc"), exportLine, true
	case "bash":
		if goos == "darwin" {
			// Terminal.app starts login shells, which read .bash_profile
			return filepath.Join(home, ".bash_profile"), exportLine, true
		}
		return filepath.Join(home, ".bashrc"), exportLine, true
	case "fish":
		return filepath.Join(home, ".config", "fish", "config.fish"), "fish_add_path $HOME/.local/bin", true
	}
	return "", "", false
}

// rcAdd appends the marked PATH line to a startup file's content, unless a
// previous install already did.
func rcAdd(content, line string) (string, bool) {
	if strings.Contains(content, rcMarker) {
		return content, false
	}
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	return content + "\n" + rcMarker + "\n" + line + "\n", true
}

// rcRemove deletes the marker line and the line after it (what rcAdd wrote).
func rcRemove(content string) (string, bool) {
	lines := strings.SplitAfter(content, "\n")
	for i, l := range lines {
		if strings.TrimRight(l, "\r\n") != rcMarker {
			continue
		}
		end := min(i+2, len(lines))
		start := i
		if start > 0 && strings.TrimSpace(lines[start-1]) == "" {
			start-- // the blank line rcAdd put before the marker
		}
		return strings.Join(append(lines[:start:start], lines[end:]...), ""), true
	}
	return content, false
}

// addToPath makes sure dir is on PATH in new terminals, asking before it
// edits the shell startup file. Reports whether it changed anything.
func addToPath(dir string) (bool, error) {
	if pathListHas(os.Getenv("PATH"), dir, os.PathListSeparator, nil) {
		fmt.Fprintf(os.Stderr, "%s is already on your PATH.\n", dir)
		return false, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return false, err
	}
	rc, line, ok := shellRC(home, os.Getenv("SHELL"), runtime.GOOS)
	if !ok {
		fmt.Fprintf(os.Stderr, "%s is not on your PATH. Add it in your shell's startup file:\n  export PATH=\"%s:$PATH\"\n", dir, dir)
		return false, nil
	}

	data, err := os.ReadFile(rc)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	next, changed := rcAdd(string(data), line)
	if !changed {
		fmt.Fprintf(os.Stderr, "%s already adds %s to PATH; open a new terminal to pick it up.\n", rc, dir)
		return false, nil
	}
	fmt.Fprintf(os.Stderr, "%s is not on your PATH. This line would be added to %s:\n  %s\n", dir, rc, line)
	if !askYes("Add it?") {
		fmt.Fprintf(os.Stderr, "Not changed. To run sumit from anywhere, add this line to %s yourself:\n  %s\n", rc, line)
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(rc), 0o755); err != nil {
		return false, err
	}
	if err := os.WriteFile(rc, []byte(next), 0o644); err != nil {
		return false, err
	}
	fmt.Fprintf(os.Stderr, "Updated %s.\n", rc)
	return true, nil
}

// removeFromPath removes the lines `sumit install` added to the startup
// files of every shell it knows. ~/.local/bin itself stays: other tools use it.
func removeFromPath(dir string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, sh := range []string{"zsh", "bash", "fish"} {
		rc, _, _ := shellRC(home, sh, runtime.GOOS)
		if seen[rc] {
			continue
		}
		seen[rc] = true
		data, err := os.ReadFile(rc)
		if err != nil {
			continue
		}
		next, found := rcRemove(string(data))
		if !found {
			continue
		}
		info, err := os.Stat(rc)
		if err != nil {
			return err
		}
		if err := os.WriteFile(rc, []byte(next), info.Mode().Perm()); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "Removed the PATH line sumit added to %s\n", rc)
	}
	return nil
}

// removeExecutable deletes the installed binary. A running binary can be
// deleted on macOS and Linux, so uninstalling with the installed copy works.
func removeExecutable(dest string) error {
	return os.Remove(dest)
}
