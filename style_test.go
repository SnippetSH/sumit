package main

import (
	"strings"
	"testing"
)

func TestResolveStyle(t *testing.T) {
	tests := []struct {
		name         string
		cfg          Config
		mode         string
		body, noBody bool
		want         msgStyle
		wantErr      bool
	}{
		{name: "default", want: msgStyle{mode: modeSimple}},
		{name: "flag conventional", mode: modeConventional, want: msgStyle{mode: modeConventional}},
		{name: "flag body", mode: modeConventional, body: true, want: msgStyle{mode: modeConventional, body: true}},
		{name: "body in simple mode", body: true, wantErr: true},
		{name: "body and no-body", mode: modeConventional, body: true, noBody: true, wantErr: true},
		{name: "saved conventional", cfg: Config{Mode: "conventional"}, want: msgStyle{mode: modeConventional}},
		{name: "saved body", cfg: Config{Mode: "conventional", Body: true}, want: msgStyle{mode: modeConventional, body: true}},
		{name: "saved body, no-body flag", cfg: Config{Mode: "conventional", Body: true}, noBody: true, want: msgStyle{mode: modeConventional}},
		{name: "saved body ignored in simple", cfg: Config{Body: true}, want: msgStyle{mode: modeSimple}},
		{name: "saved body, -m simple", cfg: Config{Mode: "conventional", Body: true}, mode: modeSimple, want: msgStyle{mode: modeSimple}},
		{name: "saved body, -m conventional", cfg: Config{Body: true}, mode: modeConventional, want: msgStyle{mode: modeConventional, body: true}},
		{name: "bad saved mode", cfg: Config{Mode: "weird"}, want: msgStyle{mode: modeSimple}},
	}
	for _, tt := range tests {
		got, err := resolveStyle(&tt.cfg, tt.mode, tt.body, tt.noBody)
		if tt.wantErr {
			if err == nil {
				t.Errorf("%s: expected error, got %+v", tt.name, got)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("%s: got %+v, %v; want %+v", tt.name, got, err, tt.want)
		}
	}
}

func TestResolveMode(t *testing.T) {
	for in, want := range map[string]string{"c": modeConventional, "CC": modeConventional, "conventional": modeConventional, "s": modeSimple, "simple": modeSimple} {
		if got, err := resolveMode(in); err != nil || got != want {
			t.Errorf("resolveMode(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := resolveMode("x"); err == nil {
		t.Error(`resolveMode("x"): expected error`)
	}
}

func TestCleanMessage(t *testing.T) {
	tests := []struct {
		in        string
		multiline bool
		want      string
	}{
		{"\"feat(api): add login\"\n\nextra", false, "feat(api): add login"},
		{"\r\n`fix: x`\r\n", false, "fix: x"},
		{"feat(api): add login\n- add endpoint\n- add tests", true, "feat(api): add login\n\n- add endpoint\n- add tests"},
		{"```\nfeat: a\n\n\n- b  \n\n\n- c\n```\n", true, "feat: a\n\n- b\n\n- c"},
		{"\r\n\r\nfix: x\r\n\r\nbody line\r\n\r\nBREAKING CHANGE: y\r\n", true, "fix: x\n\nbody line\n\nBREAKING CHANGE: y"},
		{"fix: only header", true, "fix: only header"},
	}
	for _, tt := range tests {
		if got := cleanMessage(tt.in, tt.multiline); got != tt.want {
			t.Errorf("cleanMessage(%q, %v) = %q, want %q", tt.in, tt.multiline, got, tt.want)
		}
	}
}

func TestBuildRequestPrompt(t *testing.T) {
	conv := msgStyle{mode: modeConventional}
	body := msgStyle{mode: modeConventional, body: true}
	if got := buildRequestPrompt(conv, ""); got != finalInstruction(conv) {
		t.Errorf("no context: got %q", got)
	}
	got := buildRequestPrompt(body, "  fixes #42  ")
	if !strings.Contains(got, "<context>\nfixes #42\n</context>") || !strings.HasSuffix(got, finalInstruction(body)) {
		t.Errorf("with context: got %q", got)
	}
	sd := &StagedDiff{Included: []string{"a.go"}, Diff: "+x"}
	if full := buildUserPrompt(sd, body, ""); !strings.HasSuffix(full, finalInstruction(body)) {
		t.Errorf("buildUserPrompt does not end with the mode's instruction: %q", full)
	}
}
