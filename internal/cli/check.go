package cli

import (
	"context"
	"flag"
	"fmt"
	"sort"
	"strings"

	"github.com/rfizzle/cairn/internal/bar"
	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/corpus"
	"github.com/rfizzle/cairn/internal/finding"
	"github.com/rfizzle/cairn/internal/hash"
	"github.com/rfizzle/cairn/internal/model"
	"github.com/rfizzle/cairn/internal/rule"
	"github.com/rfizzle/cairn/internal/state"
)

// runCheck is `cairn check <path>... [--bar B] [--type T] [--untracked]
// [--explain] [--format text|json|sarif]` and `cairn check --library
// [--untracked] [--format ...]`, which checks the library against the
// model's [[require]] entries and is in check_library.go. It runs the rules of each named
// document at the bar and below, reads the criteria at those bars, and prints
// the verdict, which bar.Verdict decides, as attest does. It never calls a
// model and never writes a file.
//
// See docs/architecture.md#bar-verdict and docs/architecture.md#worked-example.
func runCheck(args []string, env Env) int {
	fl := flag.NewFlagSet("check", flag.ContinueOnError)
	fl.SetOutput(env.Stderr)
	barName := fl.String("bar", "", "the `bar` to check: everything at it and below runs (default: the lowest bar of the model)")
	typ := fl.String("type", "", "check the named documents as this `type`, for this run only")
	untracked := fl.Bool("untracked", false, "count files git does not track as documents")
	explain := fl.Bool("explain", false, "say where each contract item came from")
	format := fl.String("format", finding.FormatText, "output `format`: text, json or sarif")
	lib := fl.Bool("library", false, "check the library against the [[require]] entries of the model, not a document; takes no path")
	fl.Usage = func() {
		fmt.Fprintln(env.Stderr, "usage: cairn check <path>... [--bar B] [--type T] [--untracked] [--explain] [--format text|json|sarif]")
		fmt.Fprintln(env.Stderr, "       cairn check --library [--untracked] [--format text|json|sarif]")
		fl.PrintDefaults()
	}
	paths, err := parseArgs(fl, args)
	if err != nil {
		return ExitUsage
	}
	switch *format {
	case finding.FormatText, finding.FormatJSON, finding.FormatSARIF:
	default:
		fmt.Fprintf(env.Stderr, "cairn check: --format %q: use text, json or sarif\n", *format)
		return ExitUsage
	}
	if *lib {
		if len(paths) > 0 || *barName != "" || *typ != "" || *explain {
			fmt.Fprintln(env.Stderr, "cairn check: --library takes no path and no --bar, --type or --explain")
			return ExitUsage
		}
		return checkLibrary(env, *untracked, *format)
	}
	if len(paths) == 0 {
		fl.Usage()
		return ExitUsage
	}

	ctx := context.Background()
	root, _, err := repoRoot(ctx, env)
	if err != nil {
		return configError(env, "check", err)
	}
	named := make([]string, len(paths))
	for i, p := range paths {
		if named[i], err = rootRelative(env, root, p); err != nil {
			return configError(env, "check", err)
		}
	}
	ws, err := openWorkspaceWith(ctx, env, openOptions{named: named, untracked: *untracked, typ: *typ})
	if err != nil {
		return configError(env, "check", err)
	}
	bars, err := barsUpTo(ws.model, *barName)
	if err != nil {
		return configError(env, "check", err)
	}

	code := ExitOK
	var reports []report
	seen := map[string]bool{}
	for _, p := range named {
		d := ws.corpus.Index.Doc(p)
		if d == nil || seen[p] {
			continue
		}
		seen[p] = true
		r, err := ws.check(ctx, d, bars, *explain)
		if err != nil {
			return configError(env, "check", err)
		}
		reports = append(reports, r)
		if r.failed {
			code = ExitFail
		}
	}
	// A named file that is not a document is reported with the reason, not
	// checked. See docs/architecture.md#corpus-model-cairncairntoml.
	for _, r := range ws.corpus.Rejected {
		fmt.Fprintf(env.Stderr, "cairn check: %s: not a document: %s\n", r.Path, r.Reason)
		code = ExitUsage
	}

	if err := render(env, *format, reports, bars); err != nil {
		fmt.Fprintf(env.Stderr, "cairn check: %v\n", err)
		return ExitUsage
	}
	return code
}

// configError prints a usage or configuration error, one line per joined
// problem, and returns ExitUsage.
func configError(env Env, name string, err error) int {
	for _, line := range strings.Split(err.Error(), "\n") {
		fmt.Fprintf(env.Stderr, "cairn %s: %s\n", name, line)
	}
	return ExitUsage
}

// report is the check of one document.
type report struct {
	findings []finding.Finding
	summary  finding.Summary
	failed   bool // the bar asked for failed
	verdicts []verdictPart
}

// render writes the reports. Text gives each document its own report; JSON
// and SARIF are one document of all findings, so a tool reads one value.
func render(env Env, format string, reports []report, bars []string) error {
	if format == finding.FormatText {
		for i, r := range reports {
			if i > 0 {
				fmt.Fprintln(env.Stdout)
			}
			if err := finding.Render(env.Stdout, format, r.findings, r.summary); err != nil {
				return err
			}
		}
		return nil
	}
	if len(reports) == 1 {
		return finding.Render(env.Stdout, format, reports[0].findings, reports[0].summary)
	}
	var all []finding.Finding
	sum := make([]verdictPart, len(bars))
	for _, r := range reports {
		all = append(all, r.findings...)
		for i, v := range r.verdicts {
			sum[i].add(v)
		}
	}
	s := finding.Summary{Bar: bars[len(bars)-1], Includes: bars[:len(bars)-1], Verdict: verdictLine(bars, sum)}
	return finding.Render(env.Stdout, format, all, s)
}

// barsUpTo returns the bars of the model from the lowest to name. An empty
// name is the lowest bar: the deterministic bar an editor hook wants on every
// save, and the one that needs no grade. The architecture names no default.
func barsUpTo(m model.Model, name string) ([]string, error) {
	if len(m.Bars) == 0 {
		return nil, fmt.Errorf("%s: bars.order: the model defines no bar", model.File)
	}
	if name == "" {
		name = m.Bars[0].Name
	}
	var out []string
	for _, b := range m.Bars {
		out = append(out, b.Name)
		if b.Name == name {
			return out, nil
		}
	}
	return nil, fmt.Errorf("--bar %q: not a bar of %s; the bars are %s", name, model.File, strings.Join(out, ", "))
}

// check runs one document at the last of bars.
func (w *workspace) check(ctx context.Context, d *corpus.Document, bars []string, explain bool) (report, error) {
	if d.Retired {
		return retiredReport(d), nil
	}
	rank := map[string]int{}
	for i, b := range w.barNames() {
		rank[b] = i
	}
	limit := len(bars) - 1
	byLayer := map[string][]finding.Finding{}
	passed := map[string][]contract.Item{}
	var ruleFindings []finding.Finding
	// The rules run one at a time, with the bar filter rule.Set.Check
	// applies, so each finding is known to come from its item and a rule
	// with none passed.
	for _, p := range w.rules.Rules(d.Type) {
		if p.Item.Bar != "none" && rank[p.Item.Bar] > limit {
			continue
		}
		got := p.Rule.Check(ctx, d, w.corpus.Index)
		if len(got) == 0 {
			passed[p.Item.Layer] = append(passed[p.Item.Layer], p.Item)
		}
		for _, f := range got {
			byLayer[f.Layer] = append(byLayer[f.Layer], f)
		}
		ruleFindings = append(ruleFindings, got...)
	}

	st, err := loadState(w.root, d.Path)
	if err != nil {
		return report{}, err
	}
	// The verdict of each bar comes from bar.Verdict, so check and attest
	// cannot disagree. No grade is read yet: every criterion at the bar is
	// "not graded" and fails it. See docs/architecture.md#bar-verdict.
	parts := make([]verdictPart, len(bars))
	var failed bool
	for i, b := range bars {
		in := bar.Input{Doc: d.Path, Bars: w.barNames(), Bar: b, Findings: ruleFindings, Items: w.items(d)}
		if st != nil {
			in.Tolerated = st.Bars.Level[b].Tolerated
		}
		res, err := bar.Verdict(in)
		if err != nil {
			return report{}, err
		}
		parts[i] = partOf(res)
		failed = !res.Pass
		if i == limit {
			for _, f := range res.Failing {
				if f.Source == bar.SourceJudge {
					byLayer[f.Layer] = append(byLayer[f.Layer], f)
				}
			}
		}
	}

	var fs []finding.Finding
	var layers []finding.Layer
	listed := map[string]bool{}
	for _, l := range w.layers(d) {
		listed[l] = true
		fs = append(fs, byLayer[l]...)
		layers = append(layers, finding.Layer{Name: l, Pass: w.passText(d, l, passed[l])})
	}
	var extra []string
	for l := range byLayer {
		if !listed[l] {
			extra = append(extra, l)
		}
	}
	sort.Strings(extra)
	for _, l := range extra {
		fs = append(fs, byLayer[l]...)
	}

	s := finding.Summary{
		Document: d.Path,
		Type:     d.Type,
		Matched:  d.Match.String(),
		Tier:     d.Tier,
		Bar:      bars[limit],
		Includes: bars[:limit],
		Attested: attestedLine(st, d, bars),
		Layers:   layers,
		Verdict:  verdictLine(bars, parts),
	}
	if explain {
		s.Explain = w.provenance(d)
	}
	return report{findings: fs, summary: s, failed: failed, verdicts: parts}, nil
}

// retiredVerdict is what check and attest say of a retired document: it is
// named, no rule runs on it, and it never fails.
const retiredVerdict = "retired, skipped"

// retiredReport is the check of a retired document.
//
// See docs/architecture.md#6-one-lifecycle-fact-retired.
func retiredReport(d *corpus.Document) report {
	return report{summary: finding.Summary{
		Document: d.Path,
		Type:     d.Type,
		Matched:  d.Match.String(),
		Tier:     d.Tier,
		Verdict:  retiredVerdict,
	}}
}

// layers are the layers of d's contract in the order the check prints them:
// universal, each pack, the tier, the type, then relationships, which the
// fallback type does not have. See docs/architecture.md#worked-example.
func (w *workspace) layers(d *corpus.Document) []string {
	out := []string{contract.LayerUniversal}
	for _, p := range w.model.Corpus.Packs {
		out = append(out, contract.LayerPack+":"+p)
	}
	if d.Tier != "" {
		out = append(out, contract.LayerTier+":"+d.Tier)
	}
	out = append(out, contract.LayerType+":"+d.Type)
	if _, ok := modelType(w.model, d.Type); ok {
		out = append(out, rule.LayerRelationships)
	}
	return out
}

func modelType(m model.Model, name string) (model.Type, bool) {
	for _, t := range m.Types {
		if t.Name == name {
			return t, true
		}
	}
	return model.Type{}, false
}

// passText words what passed in one layer as the worked example does: rules
// by id, then "metadata (a, b)" and "sections a, b"; in the relationships
// layer, "14 links resolve; tier direction; must-reference value (2 derives
// edges)". See docs/architecture.md#worked-example.
func (w *workspace) passText(d *corpus.Document, layer string, items []contract.Item) string {
	if layer == rule.LayerRelationships {
		return w.relationshipsText(d, items)
	}
	var ids, meta, sections []string
	for _, it := range items {
		switch it.Kind {
		case contract.KindMetadata:
			meta = append(meta, it.ID)
		case contract.KindSection:
			sections = append(sections, it.ID)
		default:
			ids = append(ids, it.ID)
		}
	}
	parts := ids
	if len(meta) > 0 {
		parts = append(parts, "metadata ("+strings.Join(meta, ", ")+")")
	}
	if len(sections) > 0 {
		parts = append(parts, "sections "+strings.Join(sections, ", "))
	}
	return strings.Join(parts, ", ")
}

func (w *workspace) relationshipsText(d *corpus.Document, items []contract.Item) string {
	ok := map[string]bool{}
	for _, it := range items {
		ok[it.ID] = true
	}
	var parts []string
	switch {
	case ok[rule.CheckBroken] && ok[rule.CheckAmbiguous]:
		n := 0
		for _, ln := range d.Links {
			if ln.Status == corpus.LinkResolved {
				n++
			}
		}
		parts = append(parts, counted(n, "link resolves", "links resolve"))
	case ok[rule.CheckBroken]:
		parts = append(parts, rule.CheckBroken)
	case ok[rule.CheckAmbiguous]:
		parts = append(parts, rule.CheckAmbiguous)
	}
	if ok[rule.CheckHierarchy] {
		parts = append(parts, "tier direction")
	}
	typ, _ := modelType(w.model, d.Type)
	if ok[rule.CheckDerivation] && len(typ.MustReference) > 0 {
		want := map[string]bool{}
		var alts []string
		for _, alt := range typ.MustReference {
			alts = append(alts, strings.Join(alt, " | "))
			for _, t := range alt {
				want[t] = true
			}
		}
		n := 0
		for _, e := range d.Edges(d.Contract) {
			if t := w.corpus.Index.Doc(e.To); e.Kind == corpus.Derives && t != nil && want[t.Type] {
				n++
			}
		}
		parts = append(parts, fmt.Sprintf("must-reference %s (%s)", strings.Join(alts, ", "), counted(n, "derives edge", "derives edges")))
	}
	return strings.Join(parts, "; ")
}

// counted is "1 one" or "n many", for words whose plural is not one plus s.
func counted(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// verdictPart counts what decided one bar.
type verdictPart struct {
	rules, criteria, tolerated, advisory int
}

func partOf(res bar.Result) verdictPart {
	v := verdictPart{tolerated: len(res.Tolerated), advisory: len(res.Advisory)}
	for _, f := range res.Failing {
		if f.Source == bar.SourceJudge {
			v.criteria++
		} else {
			v.rules++
		}
	}
	return v
}

func (v *verdictPart) add(o verdictPart) {
	v.rules += o.rules
	v.criteria += o.criteria
	v.tolerated += o.tolerated
	v.advisory += o.advisory
}

// verdictLine is the last line: each bar up to the one asked for, PASS or
// FAIL with what failed it, as the worked example prints it. A passing bar
// names its advisory and tolerated findings.
//
// See docs/architecture.md#worked-example.
func verdictLine(bars []string, parts []verdictPart) string {
	out := make([]string, len(bars))
	for i, b := range bars {
		v := parts[i]
		var why []string
		if v.rules > 0 {
			why = append(why, plural(v.rules, "finding"))
		}
		if v.criteria > 0 {
			why = append(why, counted(v.criteria, "criterion", "criteria"))
		}
		if len(why) > 0 {
			out[i] = b + ": FAIL (" + strings.Join(why, ", ") + ")"
			continue
		}
		if v.tolerated > 0 {
			why = append(why, fmt.Sprintf("%d tolerated", v.tolerated))
		}
		if v.advisory > 0 {
			why = append(why, fmt.Sprintf("%d advisory", v.advisory))
		}
		out[i] = b + ": PASS"
		if len(why) > 0 {
			out[i] += " (" + strings.Join(why, ", ") + ")"
		}
	}
	return strings.Join(out, "      ")
}

// attestedLine says, for each bar checked, whether the state records an
// attestation and whether it was made on the current content. An untracked
// document is never attested.
//
// See docs/architecture.md#attestation.
func attestedLine(st *state.Doc, d *corpus.Document, bars []string) string {
	if d.Untracked {
		return "never (untracked)"
	}
	parts := make([]string, 0, len(bars))
	for _, b := range bars {
		var a state.Attestation
		ok := false
		if st != nil {
			a, ok = st.Bars.Level[b]
		}
		if !ok {
			parts = append(parts, b+" never")
			continue
		}
		// An older hash version makes every stored hash unknown.
		rev := "earlier revision"
		if a.ContentHash == d.ContentHash && st.HashVersion == hash.HashVersion {
			rev = "current content"
		}
		parts = append(parts, fmt.Sprintf("%s at %s (%s)", b, a.Date, rev))
	}
	return strings.Join(parts, ", ")
}
