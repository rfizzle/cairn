package cli

import (
	"context"
	"flag"
	"fmt"
	"sort"

	"github.com/rfizzle/cairn/internal/bar"
	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/corpus"
	"github.com/rfizzle/cairn/internal/finding"
	"github.com/rfizzle/cairn/internal/hash"
	"github.com/rfizzle/cairn/internal/library"
	"github.com/rfizzle/cairn/internal/report"
	"github.com/rfizzle/cairn/internal/state"
)

// runReport is `cairn report [path] [--format text|markdown|json]
// [--untracked]`: the whole standing of one document, from the same
// assessment `check` renders, or with no path of the library. It exits 0 whenever a report is printed, and 2
// for a usage or configuration error or a path that is not a document; a
// finding never makes it exit 1. It reads documents and state, writes nothing
// and never calls a model.
//
// See docs/architecture.md#10-agent-surface.
func runReport(args []string, env Env) int {
	fl := flag.NewFlagSet("report", flag.ContinueOnError)
	fl.SetOutput(env.Stderr)
	format := fl.String("format", report.FormatText, "output `format`: text, markdown or json")
	untracked := fl.Bool("untracked", false, "count files git does not track as documents")
	fl.Usage = func() {
		fmt.Fprintln(env.Stderr, "usage: cairn report [path] [--format text|markdown|json] [--untracked]")
		fl.PrintDefaults()
	}
	paths, err := parseArgs(fl, args)
	if err != nil {
		return ExitUsage
	}
	switch *format {
	case report.FormatText, report.FormatMarkdown, report.FormatJSON:
	default:
		fmt.Fprintf(env.Stderr, "cairn report: --format %q: use text, markdown or json\n", *format)
		return ExitUsage
	}
	if len(paths) > 1 {
		fmt.Fprintln(env.Stderr, "cairn report: name one document; use cairn check for a list")
		return ExitUsage
	}

	ctx := context.Background()
	if len(paths) == 0 {
		return runLibraryReport(ctx, env, *format, *untracked)
	}
	root, _, err := repoRoot(ctx, env)
	if err != nil {
		return configError(env, "report", err)
	}
	named, err := rootRelative(env, root, paths[0])
	if err != nil {
		return configError(env, "report", err)
	}
	if isDir(root, named) {
		fmt.Fprintf(env.Stderr, "cairn report: %s: is a directory, not a document; name one document, or run cairn check %s for every document under it\n", named, named)
		return ExitUsage
	}
	w, err := openWorkspaceWith(ctx, env, openOptions{named: []string{named}, untracked: *untracked})
	if err != nil {
		return configError(env, "report", err)
	}
	d := w.corpus.Index.Doc(named)
	if d == nil {
		fmt.Fprintf(env.Stderr, "cairn report: %s: not a document: %s\n", named, w.rejection(named))
		return ExitUsage
	}
	a, err := w.assess(ctx, d)
	if err != nil {
		return configError(env, "report", err)
	}
	doc, err := w.documentReport(a, env.Now().Format("2006-01-02"))
	if err != nil {
		return configError(env, "report", err)
	}
	if err := report.Render(env.Stdout, *format, doc); err != nil {
		fmt.Fprintf(env.Stderr, "cairn report: %v\n", err)
		return ExitUsage
	}
	return ExitOK
}

// runLibraryReport is `cairn report` with no path: every document is assessed
// once, as check assesses it, and the library report is built from the
// document reports, so the two forms use the same numbers. Nothing is stored.
func runLibraryReport(ctx context.Context, env Env, format string, untracked bool) int {
	w, err := openWorkspaceWith(ctx, env, openOptions{untracked: untracked})
	if err != nil {
		return configError(env, "report", err)
	}
	date := env.Now().Format("2006-01-02")
	in := report.LibraryInput{Date: date, Name: w.model.Corpus.Name}
	for _, t := range w.model.Types {
		in.Types = append(in.Types, report.TypeInfo{Name: t.Name, Tier: t.Tier, Target: t.Target})
	}
	for _, d := range w.corpus.Index.Documents() {
		a, err := w.assess(ctx, d)
		if err != nil {
			return configError(env, "report", err)
		}
		doc, err := w.documentReport(a, date)
		if err != nil {
			return configError(env, "report", err)
		}
		in.Docs = append(in.Docs, doc)
	}
	counts, _, _ := libraryCounts(w)
	failed := map[string]finding.Finding{}
	for _, f := range library.Check(w.model, counts) {
		failed[f.Region.Section] = f
	}
	for i, r := range w.model.Require {
		paths := append([]string(nil), counts[r.Type]...)
		sort.Strings(paths)
		f, bad := failed[fmt.Sprintf("require[%d]", i)]
		row := report.RequiredRow{Pass: !bad, Type: r.Type, Count: requireRange(len(paths), r), Documents: paths, Fix: f.Fix}
		if bad {
			in.Required.Fail++
		} else {
			in.Required.Pass++
		}
		in.Required.Rows = append(in.Required.Rows, row)
	}
	if err := report.RenderLibrary(env.Stdout, format, report.NewLibrary(in)); err != nil {
		fmt.Fprintf(env.Stderr, "cairn report: %v\n", err)
		return ExitUsage
	}
	return ExitOK
}

// documentReport turns an assessment into the data of a document report: the
// verdict of every bar from bar.Verdict, as check decides it.
func (w *workspace) documentReport(a assessment, date string) (report.Document, error) {
	d, st := a.doc, a.state
	typ, _ := modelType(w.model, d.Type)
	doc := report.Document{
		Date: date,
		Identity: report.Identity{
			Path: d.Path, Type: d.Type, Tier: d.Tier, Matched: d.Match.String(),
			Orthogonal: d.Orthogonal, Tracked: !d.Untracked, Retired: d.Retired,
		},
		Bar:     report.Standing{Met: bar.None, Target: typ.Target},
		Cites:   []report.Citation{},
		CitedBy: []report.Citation{},
	}
	for _, e := range d.Edges(d.Contract) {
		doc.Cites = append(doc.Cites, report.Citation{Path: e.To, Kind: string(e.Kind), Sections: sections(e.Links)})
	}
	for _, c := range w.corpus.Index.CitedBy(d.Path) {
		doc.CitedBy = append(doc.CitedBy, report.Citation{Path: c.From, Kind: string(c.Kind), Sections: sections(c.Links)})
	}
	if st != nil {
		if st.Bars.Met != "" && !d.Untracked {
			doc.Bar.Met = st.Bars.Met
		}
		for _, b := range a.bars {
			at, ok := st.Bars.Level[b]
			if !ok {
				continue
			}
			doc.Bar.Attestations = append(doc.Bar.Attestations, report.Attestation{
				Bar: b, Date: at.Date, By: at.By,
				Current: at.ContentHash == d.ContentHash && st.HashVersion == hash.HashVersion,
			})
			doc.Tolerances = append(doc.Tolerances, tolerances(st.History, b, at.Tolerated, at.By, at.Date)...)
		}
		for _, e := range st.History {
			doc.History = append(doc.History, report.Event{Date: e.Date, Event: e.Event, Bar: e.Bar, By: e.By, Reason: e.Reason})
		}
	}
	if typ.Target != "" {
		doc.Bar.Position = string(bar.Standing(a.bars, typ.Target, doc.Bar.Met))
	}
	if d.Retired {
		return doc, nil
	}

	top := len(a.bars) - 1
	limit := top
	for i, b := range a.bars {
		if b == typ.Target {
			limit = i
		}
	}
	var atTarget bar.Result
	for i, b := range a.bars {
		res, err := a.verdict(b, i)
		if err != nil {
			return report.Document{}, err
		}
		bf := report.BarFindings{Bar: b, Pass: res.Pass}
		for _, f := range res.Failing {
			if f.Bar == b {
				bf.Findings = append(bf.Findings, f)
			}
		}
		for _, f := range res.Tolerated {
			if f.Bar == b {
				bf.Tolerated = append(bf.Tolerated, f)
			}
		}
		doc.Bars = append(doc.Bars, bf)
		if i == limit {
			atTarget = res
		}
		if i == top {
			doc.Advisory = res.Advisory
		}
	}

	items := make([]report.Item, 0, len(a.items))
	grades := map[string]string{}
	for _, it := range a.items {
		crit := it.Kind == contract.KindCriterion
		items = append(items, report.Item{ID: it.ID, Layer: it.Layer, Bar: it.Bar, Criterion: crit})
		if !crit {
			continue
		}
		g, graded := a.grades[it.ID]
		if graded {
			grades[it.ID] = g.Verdict
		}
		if !atOrBelow(a.bars, it.Bar, limit) {
			continue
		}
		c, na, listed := unsettled(it, g, graded)
		switch {
		case na:
			doc.NotApplicable = append(doc.NotApplicable, c)
		case listed:
			doc.NotGraded = append(doc.NotGraded, c)
		}
	}
	if typ.Target != "" {
		s := report.NewScore(report.ScoreInput{
			Bars: a.bars, Target: typ.Target, Items: items,
			Failing:   append(append([]finding.Finding(nil), atTarget.Failing...), atTarget.Advisory...),
			Tolerated: atTarget.Tolerated,
			Grades:    grades,
		})
		doc.Score = &s
	}
	return doc, nil
}

// unsettled says how a criterion at or below the target stands in the
// report. A pass or a fail is graded and listed nowhere. n/a is listed as not
// applicable with its reason as the status; unknown, or no grade, as not
// graded.
func unsettled(it contract.Item, g bar.Grade, graded bool) (c report.Criterion, notApplicable, notGraded bool) {
	q, _ := it.Fields["question"].(string)
	c = report.Criterion{ID: it.ID, Layer: it.Layer, Bar: it.Bar, Question: q}
	switch {
	case graded && g.Verdict == bar.GradeNA:
		c.Status = g.Note
		return c, true, false
	case graded && g.Verdict != bar.GradeUnknown:
		return c, false, false
	case graded:
		c.Status = "graded " + bar.GradeUnknown
	default:
		c.Status = bar.NotGraded
	}
	return c, false, true
}

// atOrBelow says whether name is a bar of the model at index limit or lower.
func atOrBelow(bars []string, name string, limit int) bool {
	for i, b := range bars {
		if b == name {
			return i <= limit
		}
	}
	return false
}

// sections are the headings of the sections holding the links, in document
// order, each once.
func sections(links []corpus.Link) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, l := range links {
		if l.Section != "" && !seen[l.Section] {
			seen[l.Section] = true
			out = append(out, l.Section)
		}
	}
	return out
}

// tolerances are the findings accepted at one bar, each with the reason of
// the last attestation event at that bar.
func tolerances(history []state.Event, b string, accepted map[string]int, by, date string) []report.Tolerance {
	reason := ""
	for _, e := range history {
		if e.Event == bar.EventAttest && e.Bar == b {
			reason = e.Reason
		}
	}
	var rules []string
	for r, n := range accepted {
		if n > 0 {
			rules = append(rules, r)
		}
	}
	sort.Strings(rules)
	var out []report.Tolerance
	for _, r := range rules {
		out = append(out, report.Tolerance{Bar: b, Rule: r, Count: accepted[r], Reason: reason, By: by, Date: date})
	}
	return out
}
