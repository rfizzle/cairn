package cli

import (
	"context"
	"flag"
	"fmt"
	"slices"
	"strings"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/rfizzle/cairn/internal/bar"
	"github.com/rfizzle/cairn/internal/finding"
	"github.com/rfizzle/cairn/internal/state"
)

// runAdopt is `cairn adopt <glob>... [--bar B]`: for every tracked document
// a glob matches, it attests the bar (the lowest by default), tolerating the
// document's current findings by "adoption" for "legacy". A document that has
// met the bar already is left alone. Globs are matched against root-relative
// paths. Untracked documents are never matched: discovery by pattern uses
// tracked files only.
//
// Pinning the document's edges at adoption arrives with the drift model.
//
// See docs/architecture.md#tolerances-the-count-baseline-per-document.
func runAdopt(args []string, env Env) int {
	fs := flag.NewFlagSet("adopt", flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	barName := fs.String("bar", "", "the bar to attest (default: the lowest bar of the model)")
	globs, err := parseArgs(fs, args)
	if err != nil {
		return ExitUsage
	}
	if len(globs) == 0 {
		fmt.Fprintln(env.Stderr, "cairn adopt: name at least one path or glob")
		return ExitUsage
	}
	for _, g := range globs {
		if !doublestar.ValidatePattern(g) {
			fmt.Fprintf(env.Stderr, "cairn adopt: %q is not a valid glob\n", g)
			return ExitUsage
		}
	}
	ctx := context.Background()
	ws, err := openWorkspace(ctx, env, nil)
	if err != nil {
		fmt.Fprintln(env.Stderr, "cairn adopt:", err)
		return ExitUsage
	}
	bars := ws.barNames()
	if len(bars) == 0 {
		fmt.Fprintln(env.Stderr, "cairn adopt: the model defines no bar")
		return ExitUsage
	}
	b := *barName
	if b == "" {
		b = bars[0]
	}
	if !slices.Contains(bars, b) {
		fmt.Fprintf(env.Stderr, "cairn adopt: %q is not a bar of the model: %s\n", b, strings.Join(bars, ", "))
		return ExitUsage
	}
	var docs []string
	for _, p := range ws.corpus.Paths {
		if matchAny(globs, p) {
			docs = append(docs, p)
		}
	}
	if len(docs) == 0 {
		fmt.Fprintf(env.Stderr, "cairn adopt: %s matches no tracked document\n", strings.Join(globs, " "))
		return ExitUsage
	}

	date := env.Now().Format("2006-01-02")
	code := ExitOK
	var adopted, skipped, refused int
	for _, p := range docs {
		d := ws.corpus.Index.Doc(p)
		st, err := loadState(ws.root, p)
		if err != nil {
			fmt.Fprintln(env.Stderr, "cairn adopt:", err)
			code = max(code, ExitUsage)
			continue
		}
		if st != nil && slices.Index(bars, st.Bars.Met) >= slices.Index(bars, b) {
			fmt.Fprintf(env.Stdout, "skipped  %s   already met %s\n", p, st.Bars.Met)
			skipped++
			continue
		}
		findings, err := ws.rules.Check(ctx, d, ws.corpus.Index, b)
		if err != nil {
			fmt.Fprintln(env.Stderr, "cairn adopt:", err)
			return ExitUsage
		}
		items := ws.items(d)
		grades := gradesOf(st, d, items)
		out, err := bar.Adopt(st, bar.Request{
			Input:       bar.Input{Doc: p, Bars: bars, Bar: b, Findings: findings, Items: items, Grades: grades},
			ContentHash: d.ContentHash,
			Date:        date,
		})
		if err != nil {
			fmt.Fprintf(env.Stderr, "cairn adopt: %s: %v\n", p, err)
			code = max(code, ExitUsage)
			continue
		}
		if !out.Attested {
			fmt.Fprintf(env.Stdout, "refused  %s   %s: %s\n", p, b, plural(len(out.Failing), "finding")+" that cannot be tolerated")
			if err := finding.Render(env.Stdout, finding.FormatText, out.Failing, finding.Summary{}); err != nil {
				fmt.Fprintln(env.Stderr, "cairn adopt:", err)
				return ExitUsage
			}
			for _, r := range out.Refusals {
				fmt.Fprintln(env.Stdout, "  refused: "+r)
			}
			for _, n := range naNotes(out.NotApplicable, grades) {
				fmt.Fprintln(env.Stdout, "  "+n)
			}
			refused++
			code = max(code, ExitFail)
			continue
		}
		if err := state.Save(ws.root, p, out.Doc); err != nil {
			fmt.Fprintln(env.Stderr, "cairn adopt:", err)
			return ExitUsage
		}
		fmt.Fprintf(env.Stdout, "adopted  %s   %s; tolerated: %s\n", p, b, tolerated(out.Doc.Bars.Level[b].Tolerated))
		for _, n := range naNotes(out.NotApplicable, grades) {
			fmt.Fprintln(env.Stdout, "  "+n)
		}
		adopted++
	}
	fmt.Fprintf(env.Stdout, "\nadopt: %d adopted, %d skipped, %d refused\n", adopted, skipped, refused)
	return code
}

func matchAny(globs []string, p string) bool {
	for _, g := range globs {
		if ok, _ := doublestar.Match(g, p); ok {
			return true
		}
	}
	return false
}
