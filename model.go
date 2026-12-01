package main

import (
	"fmt"
	"regexp"
	"strings"
)

// Latest model per family, used when only the family name is given ("sonnet").
var latestModel = map[string]string{
	"opus":   "claude-opus-5-5",
	"sonnet": "claude-sonnet-5-5",
	"haiku":  "claude-haiku-5-5",
	"fable":  "claude-fable-5-2",
	"mythos": "claude-mythos-5-2",
}

// Known model IDs, for a warning when a typo produces an unknown ID.
var knownModels = map[string]bool{
	"claude-fable-5-2": true, "claude-fable-5-1": true, "claude-fable-5": true,
	"claude-mythos-5-2": true, "claude-mythos-5-1": true,
	"claude-opus-5-5": true, "claude-opus-5": true, "claude-opus-4-8": true,
	"claude-opus-4-7": true, "claude-opus-4-6": true,
	"claude-sonnet-5-5": true, "claude-sonnet-5": true, "claude-sonnet-4-6": true,
	"claude-haiku-5-5": true, "claude-haiku-4-5": true,
}

var aliasRe = regexp.MustCompile(`^(?:claude)?[\s\-_]*(opus|sonnet|haiku|fable|mythos)[\s\-_]*(\d+(?:[.\-_]\d+)?)?$`)

// resolveModel turns loose input like "opus 5.5", "Sonnet5.5", "haiku",
// "claude opus 4.8" into an API model ID. Full IDs pass through unchanged.
func resolveModel(input string) (id string, known bool, err error) {
	s := strings.ToLower(strings.TrimSpace(input))
	if s == "" {
		return "", false, fmt.Errorf("empty model name")
	}
	m := aliasRe.FindStringSubmatch(s)
	if m == nil {
		if strings.HasPrefix(s, "claude-") {
			return s, knownModels[s], nil
		}
		return "", false, fmt.Errorf("unrecognized model %q (try: opus 5.5, sonnet 5.5, haiku 5.5, fable 5.2)", input)
	}
	family, version := m[1], m[2]
	if version == "" {
		id = latestModel[family]
	} else {
		version = strings.NewReplacer(".", "-", "_", "-").Replace(version)
		id = "claude-" + family + "-" + version
	}
	return id, knownModels[id], nil
}
