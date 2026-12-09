// Command cairn is a quality gate and drift check for a library of typed
// Markdown documents. This file only assembles the process: flags, the clock,
// the streams, the working directory, git and the exit code. Everything else
// is in internal/.
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/rfizzle/cairn/internal/cli"
	"github.com/rfizzle/cairn/internal/gitx"
)

func main() {
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "cairn:", err)
		os.Exit(cli.ExitUsage)
	}
	code := cli.Run(os.Args[1:], cli.Env{
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		Now:    time.Now,
		Getenv: os.Getenv,
		Dir:    dir,
		Git:    gitx.Exec{},
		User:   gitUserName,
	})
	os.Exit(code)
}

// gitUserName is git's user.name, the name a writing command records when
// --by is not given; "" when git has none.
func gitUserName() string {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "config", "user.name")
	cmd.Env = append(os.Environ(), "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=core.fsmonitor", "GIT_CONFIG_VALUE_0=")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
