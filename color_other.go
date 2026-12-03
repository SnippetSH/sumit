//go:build !windows

package main

import (
	"os"

	"golang.org/x/term"
)

func enableANSI(f *os.File) bool { return term.IsTerminal(int(f.Fd())) }
