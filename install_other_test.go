//go:build !windows

package main

import (
	"strings"
	"testing"
)

func TestShellRC(t *testing.T) {
	for _, tt := range []struct{ shell, goos, file string }{
		{"/bin/zsh", "darwin", "/h/.zshrc"},
		{"/bin/bash", "darwin", "/h/.bash_profile"},
		{"/usr/bin/bash", "linux", "/h/.bashrc"},
		{"/usr/bin/fish", "linux", "/h/.config/fish/config.fish"},
	} {
		file, _, ok := shellRC("/h", tt.shell, tt.goos)
		if !ok || file != tt.file {
			t.Errorf("shellRC(%s, %s) = %q, %v", tt.shell, tt.goos, file, ok)
		}
	}
	if _, _, ok := shellRC("/h", "/bin/tcsh", "linux"); ok {
		t.Error("unknown shell should not be ok")
	}
}

func TestRCAddRemove(t *testing.T) {
	const line = `export PATH="$HOME/.local/bin:$PATH"`
	for _, orig := range []string{"", "alias ll='ls -l'\n", "alias ll='ls -l'"} {
		added, changed := rcAdd(orig, line)
		if !changed || !strings.Contains(added, rcMarker+"\n"+line+"\n") {
			t.Fatalf("rcAdd(%q) = %q", orig, added)
		}
		if again, changed := rcAdd(added, line); changed || again != added {
			t.Errorf("second rcAdd changed the file: %q", again)
		}
		removed, found := rcRemove(added)
		want := orig
		if want != "" && !strings.HasSuffix(want, "\n") {
			want += "\n"
		}
		if !found || removed != want {
			t.Errorf("rcRemove(rcAdd(%q)) = %q, want %q", orig, removed, want)
		}
	}
	// user lines after ours survive
	content := "a\n\n" + rcMarker + "\n" + line + "\nb\n"
	if got, _ := rcRemove(content); got != "a\nb\n" {
		t.Errorf("rcRemove kept %q", got)
	}
}
