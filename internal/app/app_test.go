package app

import (
	"reflect"
	"testing"

	"sumit/internal/ai"
)

func TestParseArgs(t *testing.T) {
	tests := []struct {
		argv []string
		want options
	}{
		{nil, options{}},
		{[]string{"-y", "-v"}, options{yes: true, verbose: true}},
		{[]string{"--print", "--verbose"}, options{printOnly: true, verbose: true}},
		{[]string{"-e", "rs,py"}, options{exts: []string{".rs", ".py"}}},
		{[]string{"-e", "rs, .PY", "-v"}, options{verbose: true, exts: []string{".rs", ".py"}}},
		{[]string{"-e", "rs py"}, options{exts: []string{".rs", ".py"}}},
		{[]string{"-e", "go", "version"}, options{exts: []string{".go"}, args: []string{"version"}}},
		{[]string{"model", "opus", "4.8"}, options{args: []string{"model", "opus", "4.8"}}},
		{[]string{"model", "opus", "-v"}, options{verbose: true, args: []string{"model", "opus"}}},
		{[]string{"-h"}, options{help: true}},
		{[]string{"--version"}, options{version: true}},
		{[]string{"-version"}, options{version: true}},
		{[]string{"--location"}, options{location: true}},
		{[]string{"-m", "c", "-b"}, options{mode: ai.ModeConventional, body: true}},
		{[]string{"--mode", "simple"}, options{mode: ai.ModeSimple}},
		{[]string{"--no-body", "-m", "conventional"}, options{mode: ai.ModeConventional, noBody: true}},
		{[]string{"-c", " fixes #42 ", "-v"}, options{context: "fixes #42", verbose: true}},
		{[]string{"--context", "why: users hit -v by mistake", "model"}, options{context: "why: users hit -v by mistake", args: []string{"model"}}},
		{[]string{"-c", "-fix the login timeout", "-v"}, options{context: "-fix the login timeout", verbose: true}},
		{[]string{"--context=-v is text here"}, options{context: "-v is text here"}},
		{[]string{"-m=c", "-e=go"}, options{mode: ai.ModeConventional, exts: []string{".go"}}},
	}
	for _, tt := range tests {
		got, err := parseArgs(tt.argv)
		if err != nil {
			t.Errorf("parseArgs(%q) error: %v", tt.argv, err)
			continue
		}
		if len(got.args) == 0 {
			got.args = nil
		}
		if !reflect.DeepEqual(*got, tt.want) {
			t.Errorf("parseArgs(%q) = %+v, want %+v", tt.argv, *got, tt.want)
		}
	}
}

func TestParseArgsErrors(t *testing.T) {
	for _, argv := range [][]string{
		{"-x"},              // unknown option
		{"-e"},              // missing value
		{"-e", "", "model"}, // empty value must not swallow the subcommand
		{"-e", "."},         // no usable extension
		{"-m", "nope"},      // unknown mode
		{"-m"},              // missing mode
		{"-c"},              // missing context
		{"-c", "  "},        // blank context
		{"-c", "-v"},        // a known option is not taken as the context
		{"-y=1"},            // flags take no value
	} {
		if o, err := parseArgs(argv); err == nil {
			t.Errorf("parseArgs(%q): expected error, got %+v", argv, *o)
		}
	}
}
