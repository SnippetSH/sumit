package main

import (
	"reflect"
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
