// Command sumit generates a commit message from staged changes with AI.
package main

import (
	"os"
	"runtime/debug"

	"sumit/internal/app"
)

// version is set by the release build (-ldflags "-X main.version=..."). A
// plain `go build` / `go install` leaves it as "dev", and init then takes the
// version the go command derives from the git tag (v0.3.0, or a pseudo-version
// such as v0.3.1-0.<date>-<commit> past the tag, "+dirty" if uncommitted).
var version = "dev"

func init() {
	if version != "dev" {
		return
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		version = bi.Main.Version
	}
}

func main() {
	os.Exit(app.Main(os.Args[1:], version))
}
