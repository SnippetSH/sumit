package app

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"
)

// One shared reader for stdin, so buffered input isn't lost between prompts.
var stdin = bufio.NewReader(os.Stdin)

// bom is the byte-order mark PowerShell prepends when input is piped in.
var bom = string(rune(0xFEFF))

// readLine reads one line of user input, trimmed.
func readLine() string {
	s, _ := readAnswer()
	return s
}

// readAnswer is readLine that also reports whether anyone answered: ok is
// false when stdin ended before any input (a hook, a script, </dev/null).
func readAnswer() (answer string, ok bool) {
	s, err := stdin.ReadString('\n')
	if err != nil && s == "" {
		return "", false
	}
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), bom)), true
}

// readSecret reads a line with echo turned off when stdin is a terminal.
func readSecret() (string, error) {
	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		return strings.TrimSpace(string(b)), err
	}
	return readLine(), nil
}
