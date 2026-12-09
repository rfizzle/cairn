// Package cli turns command-line arguments into calls and calls into output.
//
// It is the only package that assembles the others, and nothing imports it
// but cmd/cairn. Run takes everything it touches from Env, so a test supplies
// buffers and a fixed clock instead of the process's own.
package cli

import (
	"fmt"
	"io"
	"time"

	"github.com/rfizzle/cairn/internal/gitx"
)

// Exit codes. A failing check is 1; a mistake in how Cairn was called or
// configured is 2, so a script can tell "the document is not good enough"
// from "the gate could not run".
const (
	ExitOK    = 0
	ExitFail  = 1
	ExitUsage = 2
)

// Env is everything a command reads from the process.
type Env struct {
	Stdout io.Writer
	Stderr io.Writer
	Now    func() time.Time
	Getenv func(string) string
	// Dir is the working directory: relative paths on the command line are
	// read from it, and the repository root is the one holding it.
	Dir string
	// Git answers the git questions; nil means no repository.
	Git gitx.Git
	// User returns the name a writing command records when --by is not
	// given, "" when there is none. Nil means there is none.
	User func() string
}

// command is one subcommand: its name, a one-line summary and its handler.
type command struct {
	name    string
	summary string
	run     func(args []string, env Env) int
}

func commands() []command {
	return []command{
		{name: "adopt", summary: "attest the lowest bar for matching documents, tolerating their findings", run: runAdopt},
		{name: "attest", summary: "check a document at a bar and record it, or lower a bar met", run: runAttest},
		{name: "check", summary: "check documents against a bar and print the findings", run: runCheck},
		{name: "ci", summary: "block a change that takes a document below a bar it has met", run: runCI},
		{name: "grade", summary: "grade a document's criteria with the configured judge, or record a named verdict with --override", run: runGrade},
		{name: "calibrate", summary: "grade a type's anchors and labelled examples with the configured judge and print the agreement", run: runCalibrate},
		{name: "types", summary: "list documents with their type and the key that matched", run: runTypes},
		{name: "brief", summary: "print the merged contract of a type, or of a document's type, for an author", run: runBrief},
		{name: "impact", summary: "list the documents that cite a document, by section and line", run: runImpact},
		{name: "report", summary: "print the whole standing of one document, with its score and how to raise it", run: runReport},
		{name: "validate", summary: "check the whole of .cairn/ and report every problem", run: runValidate},
		{name: "version", summary: "print the version, revision and hash version", run: runVersion},
	}
}

// Run dispatches on the first argument and returns the process exit code.
func Run(args []string, env Env) int {
	if len(args) == 0 {
		usage(env.Stderr)
		return ExitUsage
	}
	switch args[0] {
	case "help", "-h", "-help", "--help":
		usage(env.Stdout)
		return ExitOK
	}
	for _, c := range commands() {
		if c.name == args[0] {
			return c.run(args[1:], env)
		}
	}
	fmt.Fprintf(env.Stderr, "cairn: unknown command %q\n\n", args[0])
	usage(env.Stderr)
	return ExitUsage
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "usage: cairn <command> [arguments]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "commands:")
	for _, c := range commands() {
		fmt.Fprintf(w, "  %-10s%s\n", c.name, c.summary)
	}
}
