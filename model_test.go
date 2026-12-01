package main

import "testing"

func TestResolveModel(t *testing.T) {
	cases := map[string]string{
		"opus 5.5":          "claude-opus-5-5",
		"Opus5.5":           "claude-opus-5-5",
		"sonnet 5.5":        "claude-sonnet-5-5",
		"sonnet-5.5":        "claude-sonnet-5-5",
		"haiku":             "claude-haiku-5-5",
		"claude opus 4.8":   "claude-opus-4-8",
		"fable":             "claude-fable-5-2",
		"sonnet 5":          "claude-sonnet-5",
		"claude-opus-5-5":   "claude-opus-5-5",
		"  HAIKU 4.5 ":      "claude-haiku-4-5",
		"claude-sonnet-4-6": "claude-sonnet-4-6",
	}
	for in, want := range cases {
		got, known, err := resolveModel(in)
		if err != nil || got != want || !known {
			t.Errorf("resolveModel(%q) = %q, %v, %v; want %q", in, got, known, err, want)
		}
	}
	if _, _, err := resolveModel("gpt 5"); err == nil {
		t.Error("expected error for unknown family")
	}
	if id, known, _ := resolveModel("opus 9.9"); id != "claude-opus-9-9" || known {
		t.Errorf("opus 9.9 -> %q known=%v", id, known)
	}
}
