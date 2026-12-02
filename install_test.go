package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPathList(t *testing.T) {
	sep := rune(os.PathListSeparator)
	S := string(sep)
	a := filepath.Join(string(filepath.Separator)+"opt", "a")
	b := filepath.Join(string(filepath.Separator)+"opt", "b")
	dir := filepath.Join(string(filepath.Separator)+"home", "u", "sumit")

	if got := pathListAdd("", dir, sep, nil); got != dir {
		t.Errorf("add to empty = %q", got)
	}
	if got := pathListAdd(a+S+b+S, dir, sep, nil); got != a+S+b+S+dir {
		t.Errorf("add = %q", got)
	}
	// already there (trailing separator, quotes) -> unchanged
	for _, list := range []string{a + S + dir + string(filepath.Separator), `"` + dir + `"` + S + a} {
		if got := pathListAdd(list, dir, sep, nil); got != list {
			t.Errorf("add to %q = %q, want unchanged", list, got)
		}
	}
	// an entry using a variable matches once expanded
	expand := func(p string) string {
		if p == "%SUMIT_DIR%" {
			return dir
		}
		return p
	}
	if !pathListHas(a+S+"%SUMIT_DIR%", dir, sep, expand) {
		t.Error("expanded entry not found")
	}

	got, found := pathListRemove(a+S+dir+S+b+S+dir, dir, sep, nil)
	if !found || got != a+S+b {
		t.Errorf("remove = %q, %v", got, found)
	}
	if _, found := pathListRemove(a+S+dir+"2", dir, sep, nil); found {
		t.Error("removed a different dir")
	}
}

func TestCopyExecutableReplaces(t *testing.T) {
	d := t.TempDir()
	src, dest := filepath.Join(d, "src"), filepath.Join(d, "bin", "sumit")
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{"v1", "v2"} {
		if err := os.WriteFile(src, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := copyExecutable(src, dest); err != nil {
			t.Fatalf("copy %s: %v", body, err)
		}
		if b, _ := os.ReadFile(dest); string(b) != body {
			t.Fatalf("dest = %q, want %q", b, body)
		}
	}
	for _, leftover := range []string{dest + ".new", dest + ".old"} {
		if _, err := os.Stat(leftover); err == nil {
			t.Errorf("%s left behind", leftover)
		}
	}
}
