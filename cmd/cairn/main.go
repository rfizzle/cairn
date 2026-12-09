// Command cairn is a quality gate and drift check for a library of typed
// Markdown documents. This file only assembles the process: flags, the clock,
// the streams and the exit code. Everything else is in internal/.
package main

import (
	"os"
	"time"

	"github.com/rfizzle/cairn/internal/cli"
)

func main() {
	code := cli.Run(os.Args[1:], cli.Env{
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		Now:    time.Now,
		Getenv: os.Getenv,
	})
	os.Exit(code)
}
