package app

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"sumit/internal/ai"
)

// `sumit install` copies the running binary into a per-user bin folder and
// puts that folder on PATH; `sumit uninstall` undoes both. Neither needs
// admin rights. The OS-specific parts (where the folder is, how PATH is
// changed) live in install_windows.go and install_other.go.

// executablePath is the full path of the running sumit, with symlinks
// resolved so it names the real file.
func executablePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return exe, nil
}

func runInstall() error {
	exe, err := executablePath()
	if err != nil {
		return err
	}
	dir, err := installDir()
	if err != nil {
		return err
	}
	dest := filepath.Join(dir, exeName())

	if samePath(exe, dest) {
		fmt.Fprintf(os.Stderr, "sumit is already installed at %s\n", dest)
	} else {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if err := copyExecutable(exe, dest); err != nil {
			return fmt.Errorf("copy to %s: %w", dest, err)
		}
		fmt.Fprintf(os.Stderr, "Copied sumit to %s\n", dest)
	}

	added, err := addToPath(dir)
	if err != nil {
		return err
	}
	if added {
		fmt.Fprintln(os.Stderr, "Open a new terminal, then run `sumit version` to check.")
	}
	return nil
}

func runUninstall() error {
	dir, err := installDir()
	if err != nil {
		return err
	}
	dest := filepath.Join(dir, exeName())

	_, statErr := os.Stat(dest)
	switch {
	case statErr == nil:
		if err := removeExecutable(dest); err != nil {
			return fmt.Errorf("remove %s: %w", dest, err)
		}
		fmt.Fprintf(os.Stderr, "Removed %s\n", dest)
	case errors.Is(statErr, os.ErrNotExist):
		fmt.Fprintf(os.Stderr, "sumit is not installed at %s\n", dest)
	default:
		return statErr
	}
	_ = os.Remove(dest + ".old") // leftover from an earlier update, if any

	if err := removeFromPath(dir); err != nil {
		return err
	}
	// Say what is left behind, and where.
	keysInStore := false
	what := "settings are"
	if cfg, err := ai.LoadConfig(); err == nil && len(cfg.SavedKeyProviders()) > 0 {
		if cfg.KeysInFile() {
			what = "settings and API keys are"
		} else {
			keysInStore = true
		}
	}
	if p, err := ai.ConfigPath(); err == nil {
		if _, err := os.Stat(p); err == nil {
			fmt.Fprintf(os.Stderr, "Your %s kept in %s; delete it to remove them too.\n", what, p)
		}
	}
	if keysInStore {
		fmt.Fprintln(os.Stderr, "Your API keys are still in the OS credential store (under \"sumit\"); `sumit key delete` removes them.")
	}
	return nil
}

// copyExecutable copies src to dest so that a running copy at dest is never
// half-written: write a temp file, move any existing dest aside, then rename.
// Moving aside (instead of overwriting) is what lets Windows replace a
// running .exe.
func copyExecutable(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp := dest + ".new"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}

	old := dest + ".old"
	_ = os.Remove(old)
	if _, err := os.Stat(dest); err == nil {
		if err := os.Rename(dest, old); err != nil {
			os.Remove(tmp)
			return err
		}
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Rename(old, dest) // put the previous version back
		os.Remove(tmp)
		return err
	}
	_ = os.Remove(old) // fails while the old version is running on Windows; cleaned up next time
	return nil
}

// askYes asks a [Y/n] question. Enter means yes; a closed stdin means no,
// so nothing on the system changes without someone answering.
func askYes(question string) bool {
	fmt.Fprintf(os.Stderr, "%s [Y/n]: ", question)
	ans, ok := readAnswer()
	if !ok {
		fmt.Fprintln(os.Stderr)
		return false
	}
	switch strings.ToLower(ans) {
	case "", "y", "yes":
		return true
	}
	return false
}

// samePath compares two file paths after cleaning (case-insensitively on
// Windows and macOS, whose file systems usually are).
func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if caseInsensitiveFS {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// pathListHas reports whether the PATH-style list contains dir. expand turns
// an entry into a real path (e.g. expanding %LOCALAPPDATA%); nil means as is.
func pathListHas(list, dir string, sep rune, expand func(string) string) bool {
	_, found := pathListRemove(list, dir, sep, expand)
	return found
}

// pathListAdd appends dir to the list unless it is already there.
func pathListAdd(list, dir string, sep rune, expand func(string) string) string {
	if pathListHas(list, dir, sep, expand) {
		return list
	}
	list = strings.TrimRight(list, string(sep))
	if list == "" {
		return dir
	}
	return list + string(sep) + dir
}

// pathListRemove drops every entry equal to dir and reports whether any was.
func pathListRemove(list, dir string, sep rune, expand func(string) string) (string, bool) {
	norm := func(p string) string {
		p = strings.TrimSpace(strings.Trim(strings.TrimSpace(p), `"`))
		if expand != nil {
			p = expand(p)
		}
		return strings.TrimRight(filepath.ToSlash(p), "/")
	}
	want := norm(dir)
	var kept []string
	found := false
	for _, e := range strings.Split(list, string(sep)) {
		n := norm(e)
		if n != "" && (n == want || (caseInsensitiveFS && strings.EqualFold(n, want))) {
			found = true
			continue
		}
		if e != "" {
			kept = append(kept, e)
		}
	}
	return strings.Join(kept, string(sep)), found
}
