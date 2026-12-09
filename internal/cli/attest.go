package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/rfizzle/cairn/internal/bar"
	"github.com/rfizzle/cairn/internal/corpus"
	"github.com/rfizzle/cairn/internal/finding"
	"github.com/rfizzle/cairn/internal/state"
)

// attestArgs are the parsed flags of attest.
type attestArgs struct {
	bar, lowerTo, reason, by string
	tolerate                 tolerateFlag
}

// runAttest is `cairn attest <path>... --bar B [--tolerate rule=n ...
// --reason R] [--by NAME]` and `cairn attest <path>... --lower-to B|none
// --reason R [--by NAME]`. It runs the same check as `cairn check`, never
// calls a judge, and writes the state file only when the bar is met or
// lowered.
//
// See docs/architecture.md#attestation and docs/architecture.md#lowering-a-bar.
func runAttest(args []string, env Env) int {
	fs := flag.NewFlagSet("attest", flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	a := attestArgs{tolerate: tolerateFlag{}}
	fs.StringVar(&a.bar, "bar", "", "the bar to `attest`")
	fs.StringVar(&a.lowerTo, "lower-to", "", "lower the bar met to this `bar`, or none")
	fs.StringVar(&a.reason, "reason", "", "why: required with --tolerate and --lower-to")
	fs.StringVar(&a.by, "by", "", "the `name` to record (default: the git user name)")
	fs.Var(a.tolerate, "tolerate", "accept up to n findings of a rule: `rule=n`; repeatable")
	paths, err := parseArgs(fs, args)
	if err != nil {
		return ExitUsage
	}
	if msg := a.check(paths); msg != "" {
		fmt.Fprintln(env.Stderr, "cairn attest: "+msg)
		return ExitUsage
	}
	if a.by == "" && env.User != nil {
		a.by = env.User()
	}
	if a.by == "" {
		fmt.Fprintln(env.Stderr, "cairn attest: no name to record: give --by")
		return ExitUsage
	}

	ctx := context.Background()
	root, _, err := repoRoot(ctx, env)
	if err != nil {
		fmt.Fprintln(env.Stderr, "cairn attest:", err)
		return ExitUsage
	}
	rels := make([]string, len(paths))
	for i, p := range paths {
		if rels[i], err = rootRelative(env, root, p); err != nil {
			fmt.Fprintln(env.Stderr, "cairn attest:", err)
			return ExitUsage
		}
	}
	ws, err := openWorkspace(ctx, env, rels)
	if err != nil {
		fmt.Fprintln(env.Stderr, "cairn attest:", err)
		return ExitUsage
	}
	if a.bar != "" && !slices.Contains(ws.barNames(), a.bar) {
		fmt.Fprintf(env.Stderr, "cairn attest: %q is not a bar of the model: %s\n", a.bar, strings.Join(ws.barNames(), ", "))
		return ExitUsage
	}
	date := env.Now().Format("2006-01-02")
	code := ExitOK
	for i, p := range rels {
		if i > 0 {
			fmt.Fprintln(env.Stdout)
		}
		var c int
		if a.lowerTo != "" {
			c = lowerOne(env, ws, p, a, date)
		} else {
			c = attestOne(ctx, env, ws, p, a, date)
		}
		code = max(code, c)
	}
	return code
}

// check returns what is wrong with how attest was called, "" when nothing.
func (a attestArgs) check(paths []string) string {
	switch {
	case len(paths) == 0:
		return "name at least one document"
	case a.lowerTo != "" && (a.bar != "" || len(a.tolerate) > 0):
		return "--lower-to takes no --bar or --tolerate"
	case a.lowerTo == "" && a.bar == "":
		return "give --bar, or --lower-to to lower a bar met"
	case a.lowerTo != "" && a.reason == "":
		// See docs/architecture.md#lowering-a-bar.
		return "--lower-to needs --reason"
	case len(a.tolerate) > 0 && a.reason == "":
		// See docs/architecture.md#tolerances-the-count-baseline-per-document.
		return "--tolerate needs --reason"
	}
	return ""
}

// attestOne checks one document at the bar and records the attestation when
// it passes.
func attestOne(ctx context.Context, env Env, ws *workspace, p string, a attestArgs, date string) int {
	d := ws.corpus.Index.Doc(p)
	if d == nil {
		fmt.Fprintf(env.Stderr, "cairn attest: %s: %s\n", p, ws.rejection(p))
		return ExitUsage
	}
	// A retired document is named and skipped: nothing is checked or written.
	// See docs/architecture.md#6-one-lifecycle-fact-retired.
	if d.Retired {
		if err := finding.Render(env.Stdout, finding.FormatText, nil, retiredReport(d).summary); err != nil {
			fmt.Fprintln(env.Stderr, "cairn attest:", err)
			return ExitUsage
		}
		return ExitOK
	}
	// See docs/architecture.md#corpus-model-cairncairntoml.
	if d.Untracked {
		fmt.Fprintf(env.Stderr, "cairn attest: %s: git does not track it, and an untracked document is never attested: git add it first\n", p)
		return ExitUsage
	}
	st, err := loadState(ws.root, p)
	if err != nil {
		fmt.Fprintln(env.Stderr, "cairn attest:", err)
		return ExitUsage
	}
	findings, err := ws.rules.Check(ctx, d, ws.corpus.Index, a.bar)
	if err != nil {
		fmt.Fprintln(env.Stderr, "cairn attest:", err)
		return ExitUsage
	}
	out, err := bar.Attest(st, bar.Request{
		Input: bar.Input{
			Doc: p, Bars: ws.barNames(), Bar: a.bar, Findings: findings, Items: ws.items(d),
			// No grade is read yet: every criterion is not graded until
			// grades are stored. See docs/architecture.md#bar-verdict.
			Grades: nil,
		},
		ContentHash: d.ContentHash,
		Tolerate:    a.tolerate,
		Reason:      a.reason,
		By:          a.by,
		Date:        date,
	})
	if err != nil {
		fmt.Fprintf(env.Stderr, "cairn attest: %s: %v\n", p, err)
		return ExitUsage
	}
	if err := writeAttest(env.Stdout, d, out); err != nil {
		fmt.Fprintln(env.Stderr, "cairn attest:", err)
		return ExitUsage
	}
	if !out.Attested {
		return ExitFail
	}
	if err := state.Save(ws.root, p, out.Doc); err != nil {
		fmt.Fprintln(env.Stderr, "cairn attest:", err)
		return ExitUsage
	}
	return ExitOK
}

// writeAttest prints the findings that fail the bar and the advisory ones,
// grouped by layer, then why a tolerance was refused, then the answer.
func writeAttest(w io.Writer, d *corpus.Document, out bar.Outcome) error {
	var lines []string
	for _, r := range out.Refusals {
		lines = append(lines, "refused: "+r)
	}
	if out.Attested {
		at := out.Doc.Bars.Level[out.Bar]
		lines = append(lines, fmt.Sprintf("%s: PASS, attested by %s on %s; tolerated: %s",
			out.Bar, at.By, at.Date, tolerated(at.Tolerated)))
	} else {
		lines = append(lines, fmt.Sprintf("%s: FAIL (%s): not attested", out.Bar, plural(len(out.Failing), "finding")))
	}
	fs := append(append([]finding.Finding{}, out.Failing...), out.Advisory...)
	return finding.Render(w, finding.FormatText, fs, finding.Summary{
		Document: d.Path, Type: d.Type, Tier: d.Tier, Bar: out.Bar,
		Verdict: strings.Join(lines, "\n"),
	})
}

// tolerated lists tolerances as "rule n", in rule order, or "none".
func tolerated(t map[string]int) string {
	if len(t) == 0 {
		return "none"
	}
	keys := make([]string, 0, len(t))
	for k := range t {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s %d", k, t[k])
	}
	return strings.Join(parts, ", ")
}

func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// lowerOne lowers the bar a document has met and records who and why.
func lowerOne(env Env, ws *workspace, p string, a attestArgs, date string) int {
	st, err := loadState(ws.root, p)
	if err != nil {
		fmt.Fprintln(env.Stderr, "cairn attest:", err)
		return ExitUsage
	}
	d, err := bar.Lower(st, bar.Lowering{Bars: ws.barNames(), To: a.lowerTo, By: a.by, Reason: a.reason, Date: date})
	if err != nil {
		fmt.Fprintf(env.Stderr, "cairn attest: %s: %v\n", p, err)
		return ExitUsage
	}
	if err := state.Save(ws.root, p, d); err != nil {
		fmt.Fprintln(env.Stderr, "cairn attest:", err)
		return ExitUsage
	}
	fmt.Fprintf(env.Stdout, "%s: lowered from %s to %s by %s on %s: %s\n", p, st.Bars.Met, a.lowerTo, a.by, date, a.reason)
	return ExitOK
}
