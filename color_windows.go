package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// enableANSI turns on escape-code handling for a Windows console. It fails
// (and sumit stays plain) when f is not a console or the console is too old.
func enableANSI(f *os.File) bool {
	h := windows.Handle(f.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(h, &mode); err != nil {
		return false
	}
	if mode&windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING != 0 {
		return true
	}
	return windows.SetConsoleMode(h, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) == nil
}
