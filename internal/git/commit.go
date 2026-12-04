package git

import (
	"os"
	"os/exec"
)

// Commit commits the staged changes with msg.
func Commit(msg string) error { return commit("-m", msg) }

// CommitEdit commits with msg filled in to git's editor.
func CommitEdit(msg string) error { return commit("-e", "-m", msg) }

// commit runs `git commit` attached to the terminal, so hooks, the editor and
// git's own output work as usual.
func commit(args ...string) error {
	cmd := exec.Command("git", append([]string{"commit"}, args...)...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	return cmd.Run()
}
