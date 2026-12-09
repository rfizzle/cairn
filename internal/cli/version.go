package cli

import (
	"flag"
	"fmt"
	"io"
	"runtime/debug"

	"github.com/rfizzle/cairn/internal/hash"
)

func runVersion(args []string, env Env) int {
	fs := flag.NewFlagSet("version", flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(env.Stderr, "cairn version: takes no arguments")
		return ExitUsage
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		info = &debug.BuildInfo{}
	}
	writeVersion(env.Stdout, info)
	return ExitOK
}

// writeVersion prints one line from the build information the toolchain
// stamps into the binary. There are no linker flags and no version variable:
// a tagged `go install` carries the tag, and a tree build says "(devel)".
func writeVersion(w io.Writer, info *debug.BuildInfo) {
	version := info.Main.Version
	if version == "" {
		version = "(devel)"
	}
	revision, modified := "unknown", "false"
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			revision = s.Value
		case "vcs.modified":
			modified = s.Value
		}
	}
	goVersion := info.GoVersion
	if goVersion == "" {
		goVersion = "unknown"
	}
	fmt.Fprintf(w, "cairn %s revision %s modified %s %s hash_version %d\n",
		version, revision, modified, goVersion, hash.HashVersion)
}
