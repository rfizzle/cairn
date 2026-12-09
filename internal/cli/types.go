package cli

import (
	"context"
	"flag"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/rfizzle/cairn/internal/corpus"
)

// runTypes is `cairn types [path...] [--untracked]`: every document, or the
// named ones, with its resolved type, its tier and the match key that chose
// the type, so a wrong or missing pattern is easy to see.
//
// See docs/architecture.md#2-type-resolution.
func runTypes(args []string, env Env) int {
	fl := flag.NewFlagSet("types", flag.ContinueOnError)
	fl.SetOutput(env.Stderr)
	untracked := fl.Bool("untracked", false, "count files git does not track as documents")
	fl.Usage = func() {
		fmt.Fprintln(env.Stderr, "usage: cairn types [path...] [--untracked]")
		fl.PrintDefaults()
	}
	paths, err := parseArgs(fl, args)
	if err != nil {
		return ExitUsage
	}
	ctx := context.Background()
	root, _, err := repoRoot(ctx, env)
	if err != nil {
		return configError(env, "types", err)
	}
	named := make([]string, len(paths))
	for i, p := range paths {
		if named[i], err = rootRelative(env, root, p); err != nil {
			return configError(env, "types", err)
		}
	}
	w, err := openWorkspaceWith(ctx, env, openOptions{named: named, untracked: *untracked})
	if err != nil {
		return configError(env, "types", err)
	}
	c := w.corpus

	var docs []*corpus.Document
	if len(named) == 0 {
		docs = c.Index.Documents()
	} else {
		seen := map[string]bool{}
		for _, p := range named {
			if d := c.Index.Doc(p); d != nil && !seen[p] {
				seen[p] = true
				docs = append(docs, d)
			}
		}
	}
	rows := [][]string{{"Document", "Type", "Tier", "Matched"}}
	for _, d := range docs {
		tier := d.Tier
		switch {
		case d.Orthogonal:
			tier = "(orthogonal)"
		case tier == "":
			tier = "-"
		}
		rows = append(rows, []string{d.Path, d.Type, tier, d.Match.String()})
	}
	for _, line := range columns(rows) {
		fmt.Fprintln(env.Stdout, line)
	}
	code := ExitOK
	for _, r := range c.Rejected {
		fmt.Fprintf(env.Stderr, "cairn types: %s: not a document: %s\n", r.Path, r.Reason)
		code = ExitUsage
	}
	return code
}

// columns pads every cell but the last of a row to the widest cell of its
// column, three spaces apart, with nothing at the end of a line.
func columns(rows [][]string) []string {
	var width []int
	for _, r := range rows {
		for i, c := range r {
			if i >= len(width) {
				width = append(width, 0)
			}
			width[i] = max(width[i], utf8.RuneCountInString(c))
		}
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		var b strings.Builder
		for i, c := range r {
			b.WriteString(c)
			if i < len(r)-1 {
				b.WriteString(strings.Repeat(" ", width[i]-utf8.RuneCountInString(c)+3))
			}
		}
		out = append(out, strings.TrimRight(b.String(), " "))
	}
	return out
}
