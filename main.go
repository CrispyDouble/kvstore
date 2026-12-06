// Command kvstore is a small persistent key-value store.
//
// It reads commands from STDIN, one per line, and writes replies to STDOUT.
// All writes are appended to data.db in the current directory and replayed on
// startup. Run it and type Redis-style commands such as:
//
//	SET name alice
//	GET name
//	EXIT
package main

import (
	"fmt"
	"os"

	"kvstore/internal/cli"
	"kvstore/internal/db"
)

// dataFile is the append-only log, created in the working directory.
const dataFile = "data.db"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "kvstore:", err)
		os.Exit(1)
	}
}

func run() error {
	d, err := db.Open(dataFile, nil)
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }()

	// Only show a prompt when a person is typing at a terminal; when input
	// is piped in (automated tests), print nothing but the replies.
	prompt := ""
	if isTerminal(os.Stdin) {
		prompt = "> "
	}
	return cli.NewSession(d).Run(os.Stdin, os.Stdout, prompt)
}

// isTerminal reports whether f is an interactive character device.
func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
