package main

import (
	"os"
	"sync"
)

var (
	colorOnce sync.Once
	colorOK   bool
)

// stderrColor reports whether ANSI styling can be written to stderr: it must
// be a terminal that understands escape codes, and NO_COLOR must be unset.
func stderrColor() bool {
	colorOnce.Do(func() {
		colorOK = os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb" && enableANSI(os.Stderr)
	})
	return colorOK
}

// highlight makes s bold green on a color terminal; elsewhere it is left plain.
func highlight(s string) string {
	if !stderrColor() {
		return s
	}
	return "\x1b[1;32m" + s + "\x1b[0m"
}
