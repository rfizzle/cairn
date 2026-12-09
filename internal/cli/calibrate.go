package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/rfizzle/cairn/internal/bar"
	"github.com/rfizzle/cairn/internal/calibration"
	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/hash"
	"github.com/rfizzle/cairn/internal/judge"
	"github.com/rfizzle/cairn/internal/judge/execjudge"
	"github.com/rfizzle/cairn/internal/model"
	"github.com/rfizzle/cairn/internal/rule"
	"github.com/rfizzle/cairn/internal/state"
)

// The two anchor cases of a criterion.
const (
	passAnchor = "pass anchor"
	failAnchor = "fail anchor"
)

// calCase is one thing calibrate grades: an anchor of a criterion, or an
// example of the labelled set, with the verdict a person expects; then, once
// asked, what each run gave.
type calCase struct {
	item   contract.Item
	label  string // passAnchor, failAnchor, or the example's file:line
	anchor bool
	doc    string // the document an example names, "" for text
	sent   string // what is sent: the text, a document, or a section of either
	expect string // pass or fail
	reqs   []judge.Request
	got    []string // the verdict of each run accepted, in run order
	errs   []string // why each run rejected was
}

// verdict is the majority of the runs accepted; "" when none was.
func (c calCase) verdict() string {
	if len(c.got) == 0 {
		return ""
	}
	return calibration.Majority(c.got)
}

// shown is the verdict as a column prints it: the majority, with each run
// when there are several.
func (c calCase) shown() string {
	switch {
	case len(c.got) == 0:
		return "rejected"
	case len(c.got) == 1:
		return c.got[0]
	}
	return c.verdict() + " (runs: " + strings.Join(c.got, ", ") + ")"
}

// staleExample is an example skipped: its document is gone or changed.
type staleExample struct {
	label, criterion, why string
}

// naExample is an example a criterion does not apply to: listed, never sent,
// and in no count or rate.
type naExample struct {
	label, criterion, why string
}

// runCalibrate is `cairn calibrate <type> [--criterion ID]... [--runs N]`,
// which grades both anchors of every criterion of the type and every example
// of its labelled set through the configured judge, and prints the anchor
// check, the agreement with the labels, the stale labels, the overrides no
// example records, and last the calibrated_with value to paste. It writes
// nothing. Exit 0 when the anchor check passes, 1 when a fail anchor was
// graded pass, 2 for a usage or configuration error or a rejected call. With
// --criterion the calibrated_with line is withheld, since the value is of the
// whole type; with --dry-run it lists what would be sent and sends nothing.
// calibrate is, with grade, the only command that runs a judge.
//
// See docs/architecture.md#calibration.
func runCalibrate(args []string, env Env) int {
	fs := flag.NewFlagSet("calibrate", flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	var criteria listFlag
	fs.Var(&criteria, "criterion", "calibrate only this criterion `id`; repeatable")
	runs := fs.Int("runs", 1, fmt.Sprintf("grade each anchor and example `n` times, 1 to %d, and count the examples whose runs disagree", maxRuns))
	dryRun := fs.Bool("dry-run", false, "list the anchors and examples that would be sent, and the stale ones; send nothing and write nothing")
	usage := func(format string, args ...any) int {
		for _, line := range strings.Split(fmt.Sprintf(format, args...), "\n") {
			fmt.Fprintln(env.Stderr, "cairn calibrate: "+line)
		}
		return ExitUsage
	}
	pos, err := parseArgs(fs, args)
	switch {
	case err != nil:
		return ExitUsage
	case len(pos) != 1:
		return usage("name one type: cairn calibrate <type>")
	case *runs < 1 || *runs > maxRuns:
		return usage("--runs %d: want a number from 1 to %d", *runs, maxRuns)
	}
	typ := pos[0]

	ctx := context.Background()
	ws, err := openWorkspace(ctx, env, nil)
	if err != nil {
		return usage("%v", err)
	}
	if !slices.Contains(ws.contracts.Types(), typ) {
		return usage("%q is not a type of %s; the types are %s", typ, model.File, strings.Join(ws.contracts.Types(), ", "))
	}
	e := ws.model.Judge.Exec
	switch {
	case e == nil:
		return usage("no judge is configured: add a [judge.exec] table to %s (see docs/reference/cairn-toml.md)", model.File)
	case e.Model == "":
		// A calibration measures one named judge, and grade compares the name.
		return usage("judge.exec.model is not set: a calibration is of one named judge, so pin it as name@version")
	case !validPin(e.Model):
		return usage("judge.exec.model %q is not name@version, the form a judge names itself in: no response could match it", e.Model)
	}
	set, labelled, err := calibration.Load(os.DirFS(ws.root), typ)
	if err != nil {
		return usage("%v\nrun cairn validate", err)
	}

	items := ws.contracts.For(typ).Of(contract.KindCriterion)
	byID := map[string]contract.Item{}
	for _, it := range items {
		byID[it.ID] = it
	}
	for _, id := range criteria {
		if _, ok := byID[id]; !ok {
			return usage("--criterion %s: not a criterion of the contract of %s", id, typ)
		}
	}
	total := len(items)
	if len(criteria) > 0 {
		items = slices.DeleteFunc(items, func(it contract.Item) bool { return !slices.Contains(criteria, it.ID) })
	}
	for _, ex := range set.Examples {
		if _, ok := byID[ex.Criterion]; !ok {
			return usage("%s:%d: example.criterion: %q is not a criterion of the contract of type %q\nrun cairn validate", set.File, ex.Line, ex.Criterion, typ)
		}
	}

	cases, stale, na, err := calibrationCases(ws, set, ws.contracts.For(typ), items, *runs)
	if err != nil {
		return usage("%v", err)
	}
	if *dryRun {
		r := calibrationReport{typ: typ, labelled: labelled, pin: e.Model, runs: *runs, items: items, cases: cases, stale: stale, na: na}
		if _, err := io.WriteString(env.Stdout, r.dryRunString()); err != nil {
			return ExitUsage
		}
		return ExitOK
	}
	// State is read before any call, so a state file that cannot be read
	// costs no call.
	unlabelled, err := unlabelledOverrides(ws, typ, set, items)
	if err != nil {
		return usage("%v", err)
	}
	getenv := env.Getenv
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	cfg := *e
	if cfg.Timeout <= 0 {
		cfg.Timeout = model.DefaultJudgeTimeout
	}
	j, err := execjudge.New(execjudge.Config{
		Argv: cfg.Command, Dir: ws.root, Env: execjudge.Environ(cfg.Env, getenv), Timeout: cfg.Timeout,
	})
	if err != nil {
		return usage("%v", err)
	}
	// The cases' calls run through the pool grade uses; their answers come
	// back in case and run order, so the report reads as a sequential run's.
	var reqs []judge.Request
	for _, c := range cases {
		reqs = append(reqs, c.reqs...)
	}
	answers := askAll(ctx, j, reqs, cfg.Parallel, nil, nil)
	rejected := 0
	for i := range cases {
		c := &cases[i]
		for _, req := range c.reqs {
			a := answers[0]
			answers = answers[1:]
			resp, err := a.resp, a.err
			var res judge.Result
			if err == nil {
				res, err = judge.Validate(req, resp, cfg.Model)
			}
			if err != nil {
				rejected++
				why := fmt.Sprintf("%s, %s (run %d): %s", c.item.ID, c.label, req.Run, printable(err.Error()))
				c.errs = append(c.errs, why)
				fmt.Fprintln(env.Stderr, "cairn calibrate: "+why)
				continue
			}
			c.got = append(c.got, string(res.Verdict))
		}
	}

	r := calibrationReport{typ: typ, set: set, labelled: labelled, pin: cfg.Model, stamp: calibrationStamp(ws, typ, cfg.Model), runs: *runs,
		items: items, cases: cases, stale: stale, na: na, unlabelled: unlabelled, rejected: rejected, criteriaTotal: total}
	failed := r.anchorFailures()
	if _, err := io.WriteString(env.Stdout, r.String()); err != nil {
		return ExitUsage
	}
	switch {
	case rejected > 0:
		return ExitUsage
	case len(failed) > 0:
		return ExitFail
	}
	return ExitOK
}

// calibrationCases are the anchors of each criterion, then the examples of
// the set for those criteria in file order, each with its requests: through
// judge.NewRequest, as a document's, so the prompt, the quote rule and the
// pin are the ones grade uses. An example whose document is gone, or whose
// content is not the one labelled, is returned as stale and never asked.
//
// A criterion that names a section is asked as grade asks it: an anchor or a
// text example is sent as the body of that section, under the first heading
// the section matches, through the section request; a document example is
// graded on that section of the document, and is stale when it lacks it.
//
// A criterion with applies_when is asked as check reads it: an example it does
// not apply to (rule.Applies for a document, rule.AppliesToText for a passage)
// is returned as not applicable and never asked. The anchors always apply:
// validate requires a find pattern to match both.
func calibrationCases(ws *workspace, set calibration.Set, ct contract.Contract, items []contract.Item, runs int) ([]calCase, []staleExample, []naExample, error) {
	var cases []calCase
	var stale []staleExample
	var na []naExample
	// add asks the text, or the section of heading whose body is text when
	// heading is set.
	add := func(c calCase, doc judge.Doc, heading, text string) error {
		c.sent = "text"
		if c.doc != "" {
			c.sent = "document " + c.doc
		}
		if heading != "" {
			c.sent = "section " + strconv.Quote(heading) + " of the " + c.sent
		}
		for n := 1; n <= runs; n++ {
			var req judge.Request
			var err error
			if heading != "" {
				req, err = judge.NewSectionRequest(doc, heading, text, judgeCriterion(c.item), n)
			} else {
				req, err = judge.NewRequest(doc, text, judgeCriterion(c.item), n)
			}
			if err != nil {
				return fmt.Errorf("%s, %s: %w", c.item.ID, c.label, err)
			}
			c.reqs = append(c.reqs, req)
		}
		cases = append(cases, c)
		return nil
	}
	// heading is the heading a passage of the criterion is sent under: ""
	// for a criterion that names no section.
	heading := func(it contract.Item) string {
		id, _ := it.Fields["section"].(string)
		if id == "" {
			return ""
		}
		if hs, _ := ct.SectionHeadings(id); len(hs) > 0 {
			return hs[0]
		}
		return id
	}
	byID := map[string]contract.Item{}
	for _, it := range items {
		byID[it.ID] = it
		for _, a := range []struct{ label, key, expect string }{
			{passAnchor, "pass_anchor", bar.GradePass}, {failAnchor, "fail_anchor", bar.GradeFail},
		} {
			text, _ := it.Fields[a.key].(string)
			doc := judge.Doc{Path: it.File, ContentHash: hash.Content([]byte(text))}
			if err := add(calCase{item: it, label: a.label, anchor: true, expect: a.expect}, doc, heading(it), text); err != nil {
				return nil, nil, nil, err
			}
		}
	}
	for _, ex := range set.Examples {
		it, ok := byID[ex.Criterion]
		if !ok {
			continue // a criterion not asked for
		}
		label := fmt.Sprintf("%s:%d", set.File, ex.Line)
		c := calCase{item: it, label: label, expect: ex.Expect, doc: ex.Path}
		if ex.Path == "" {
			if ok, why := rule.AppliesToText(it, ex.Text); !ok {
				na = append(na, naExample{label, ex.Criterion, "text: " + why})
				continue
			}
			doc := judge.Doc{Path: set.File, ContentHash: hash.Content([]byte(ex.Text))}
			if err := add(c, doc, heading(it), ex.Text); err != nil {
				return nil, nil, nil, err
			}
			continue
		}
		d := ws.corpus.Index.Doc(ex.Path)
		switch {
		case d == nil:
			stale = append(stale, staleExample{label, ex.Criterion, ex.Path + ": " + ws.rejection(ex.Path)})
			continue
		case d.ContentHash != ex.ContentHash:
			stale = append(stale, staleExample{label, ex.Criterion, ex.Path + ": the content changed since it was labelled; label it again"})
			continue
		}
		if ok, why := rule.Applies(d, it); !ok {
			na = append(na, naExample{label, ex.Criterion, ex.Path + ": " + why})
			continue
		}
		doc := judge.Doc{Path: d.Path, ContentHash: d.ContentHash}
		var err error
		if id, _ := it.Fields["section"].(string); id == "" {
			err = add(c, doc, "", d.Text)
		} else if sec := sectionOf(d, id); sec == nil {
			stale = append(stale, staleExample{label, ex.Criterion, ex.Path + ": section " + id + " not present; not graded"})
		} else {
			err = add(c, doc, sec.Heading, sec.Body)
		}
		if err != nil {
			return nil, nil, nil, err
		}
	}
	return cases, stale, na, nil
}

// calibrationStamp is the calibrated_with value of type typ under the judge
// pin now: the judge, the whole-document prompt hash, and the section prompt
// hash when a criterion of the type names a section, since grade asks such a
// criterion under that prompt. A change to either hash changes it.
//
// See docs/architecture.md#calibration.
func calibrationStamp(ws *workspace, typ, pin string) string {
	hashes := []string{judge.PromptHash()}
	for _, it := range ws.contracts.For(typ).Of(contract.KindCriterion) {
		if id, _ := it.Fields["section"].(string); id != "" {
			hashes = append(hashes, judge.SectionPromptHash())
			break
		}
	}
	return calibration.Stamp(pin, hashes...)
}

// judgeCriterion is a contract criterion as the prompt needs it.
func judgeCriterion(it contract.Item) judge.Criterion {
	field := func(k string) string {
		s, _ := it.Fields[k].(string)
		return s
	}
	return judge.Criterion{
		ID: it.ID, ItemHash: it.Hash, Question: field("question"), Evidence: field("evidence"),
		PassAnchor: field("pass_anchor"), FailAnchor: field("fail_anchor"),
	}
}

// unlabelledOverride is an override in state that no example records.
type unlabelledOverride struct {
	path, criterion string
	o               state.Override
}

// unlabelledOverrides are the overrides of pass or fail on the current
// content of the type's live documents, for the criteria asked, that no
// example names by path, criterion and content hash: the labels a person has
// given and not yet put in the set.
func unlabelledOverrides(ws *workspace, typ string, set calibration.Set, items []contract.Item) ([]unlabelledOverride, error) {
	known := map[string]bool{}
	for _, ex := range set.Examples {
		known[ex.Path+"\x00"+ex.Criterion+"\x00"+ex.ContentHash] = true
	}
	var out []unlabelledOverride
	for _, d := range ws.corpus.Index.Documents() {
		if d.Type != typ || d.Retired {
			continue
		}
		st, err := loadState(ws.root, d.Path)
		if err != nil {
			return nil, err
		}
		if st == nil {
			continue
		}
		for _, it := range items {
			o, ok := st.Overrides[it.ID]
			if !ok || o.ContentHash != d.ContentHash || (o.Verdict != bar.GradePass && o.Verdict != bar.GradeFail) {
				continue
			}
			if !known[d.Path+"\x00"+it.ID+"\x00"+o.ContentHash] {
				out = append(out, unlabelledOverride{path: d.Path, criterion: it.ID, o: o})
			}
		}
	}
	return out, nil
}

// calibrationReport is what calibrate prints.
type calibrationReport struct {
	typ        string
	set        calibration.Set
	labelled   bool // the type has a calibration file
	pin        string
	stamp      string // the calibrated_with value of the type now
	runs       int
	items      []contract.Item
	cases      []calCase
	stale      []staleExample
	na         []naExample
	unlabelled []unlabelledOverride
	rejected   int
	// criteriaTotal is the number of criteria of the type; items holds fewer
	// when --criterion limited the run.
	criteriaTotal int
}

// partial is true when the run did not cover every criterion of the type.
func (r calibrationReport) partial() bool { return len(r.items) < r.criteriaTotal }

// dryRunString is the plan of a dry run: every anchor and example that would
// be sent, with what is sent of it and how many runs, then the stale labels.
// It prints no calibrated_with value, since nothing was measured.
func (r calibrationReport) dryRunString() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%-10s %s\n", "Type", r.typ)
	fmt.Fprintf(&b, "%-10s %s (%s), prompt %s\n", "Judge", r.pin, execjudge.Transport, shortHash(judge.PromptHash()))
	fmt.Fprintf(&b, "%-10s %d for each anchor and example\n", "Runs", r.runs)
	b.WriteString("\ndry run: nothing is sent and nothing is written\n\nwould send:\n")
	width := 0
	for _, c := range r.cases {
		width = max(width, len(c.item.ID))
	}
	calls, examples := 0, 0
	for _, c := range r.cases {
		calls += len(c.reqs)
		if !c.anchor {
			examples++
		}
		fmt.Fprintf(&b, "  %-*s   %s   %s   %s\n", width, c.item.ID, c.label, c.sent, counted(len(c.reqs), "run", "runs"))
	}
	if r.labelled {
		b.WriteString("\nstale labels: skipped, never graded against text nobody labelled\n")
		if len(r.stale) == 0 {
			b.WriteString("  none\n")
		}
		for _, s := range r.stale {
			fmt.Fprintf(&b, "  %s   %s   %s\n", s.label, s.criterion, s.why)
		}
	}
	r.writeNotApplicable(&b)
	fmt.Fprintf(&b, "\nwould calibrate %s: %s, %s, %d stale%s; %s\n",
		counted(len(r.items), "criterion", "criteria"), plural(2*len(r.items), "anchor"), plural(examples, "example"), len(r.stale), r.naCount(), plural(calls, "call"))
	return b.String()
}

// writeNotApplicable lists the examples a criterion does not apply to, with
// file, line and reason. It prints nothing when there are none.
func (r calibrationReport) writeNotApplicable(b *strings.Builder) {
	if len(r.na) == 0 {
		return
	}
	b.WriteString("\nnot applicable (not sent): the criterion does not apply, so the judge is never asked; left out of every count and rate\n")
	for _, n := range r.na {
		fmt.Fprintf(b, "  %s   %s   %s\n", n.label, n.criterion, n.why)
	}
}

// naCount is the ", N not applicable" a summary line adds; "" for none.
func (r calibrationReport) naCount() string {
	if len(r.na) == 0 {
		return ""
	}
	return fmt.Sprintf(", %d not applicable", len(r.na))
}

// anchorFailures are the criteria whose fail anchor was graded pass in any
// run: a judge that passes one is broken, whatever the majority says.
func (r calibrationReport) anchorFailures() []string {
	var out []string
	for _, c := range r.cases {
		if c.anchor && c.expect == bar.GradeFail && slices.Contains(c.got, bar.GradePass) {
			out = append(out, c.item.ID)
		}
	}
	return out
}

// anchor is the case of the criterion id with label.
func (r calibrationReport) anchor(id, label string) calCase {
	for _, c := range r.cases {
		if c.anchor && c.item.ID == id && c.label == label {
			return c
		}
	}
	return calCase{}
}

func (r calibrationReport) String() string {
	var b strings.Builder
	file := "labelled set " + calibration.File(r.typ)
	if !r.labelled {
		file = "no labelled set: " + calibration.File(r.typ) + " does not exist, so the anchor check runs alone"
	}
	fmt.Fprintf(&b, "%-10s %s   (%s)\n", "Type", r.typ, file)
	judgeLine := fmt.Sprintf("%-10s %s (%s), prompt %s", "Judge", r.pin, execjudge.Transport, shortHash(judge.PromptHash()))
	if strings.Count(r.stamp, " ") > 1 {
		judgeLine += ", section prompt " + shortHash(judge.SectionPromptHash())
	}
	b.WriteString(judgeLine + "\n")
	fmt.Fprintf(&b, "%-10s %d for each anchor and example\n", "Runs", r.runs)

	r.writeAnchors(&b)
	if r.labelled {
		r.writeAgreement(&b)
		b.WriteString("\nstale labels: skipped, never graded against text nobody labelled\n")
		if len(r.stale) == 0 {
			b.WriteString("  none\n")
		}
		for _, s := range r.stale {
			fmt.Fprintf(&b, "  %s   %s   %s\n", s.label, s.criterion, s.why)
		}
	}
	r.writeNotApplicable(&b)
	b.WriteString("\noverrides with no example: paste the block cairn grade --override printed into the labelled set\n")
	if len(r.unlabelled) == 0 {
		b.WriteString("  none\n")
	}
	for _, u := range r.unlabelled {
		fmt.Fprintf(&b, "  %s   %s   %s by %s on %s, content %s\n", u.path, u.criterion, u.o.Verdict, printable(u.o.By), printable(u.o.Date), shortHash(u.o.ContentHash))
	}

	calls, examples := 0, 0
	for _, c := range r.cases {
		calls += len(c.reqs)
		if !c.anchor {
			examples++
		}
	}
	fmt.Fprintf(&b, "\ncalibrated %s: %s, %s, %d stale%s; %s, %d rejected\n",
		counted(len(r.items), "criterion", "criteria"), plural(2*len(r.items), "anchor"), plural(examples, "example"), len(r.stale), r.naCount(), plural(calls, "call"), r.rejected)
	failed := r.anchorFailures()
	switch {
	case len(failed) > 0:
		fmt.Fprintf(&b, "anchor check: FAIL: the fail anchor of %s was graded pass\n", strings.Join(failed, ", "))
	case r.rejected > 0:
		b.WriteString("anchor check: not complete: a call was rejected\n")
	default:
		b.WriteString("anchor check: PASS\n")
	}
	if len(failed) > 0 || r.rejected > 0 {
		b.WriteString("calibrated_with: withheld until the anchor check passes with no call rejected\n")
	} else if r.partial() {
		fmt.Fprintf(&b, "calibrated_with: withheld: this run covered %d of %d criteria of %s, and the value is of the whole type; run without --criterion\n",
			len(r.items), r.criteriaTotal, r.typ)
	} else {
		fmt.Fprintf(&b, "calibrated_with = %s\n", tomlString(r.stamp))
	}
	return b.String()
}

// writeAnchors prints the anchor check: one line per criterion, with a why
// for an anchor the judge did not grade as written.
func (r calibrationReport) writeAnchors(b *strings.Builder) {
	b.WriteString("\nanchor check: both anchors of each criterion, graded as text\n")
	b.WriteString("  The anchors are in the prompt, so passing shows the judge and its wrapper follow the rubric; it does not measure accuracy on documents.\n")
	width := 0
	for _, it := range r.items {
		width = max(width, len(it.ID))
	}
	for _, it := range r.items {
		p, f := r.anchor(it.ID, passAnchor), r.anchor(it.ID, failAnchor)
		var why []string
		label := labelPass
		if slices.Contains(f.got, bar.GradePass) {
			label = labelFail
			why = append(why, "the fail anchor was graded pass: a judge that passes a fail anchor is broken; check the wrapper and its model before grading")
		}
		if v := p.verdict(); v != "" && v != bar.GradePass {
			if label == labelPass {
				label = "note"
			}
			why = append(why, "the pass anchor was not graded pass: the judge reads the criterion more strictly than its anchor")
		}
		if len(p.errs)+len(f.errs) > 0 && label == labelPass {
			label = labelRejected
		}
		fmt.Fprintf(b, "  %-8s %-*s   pass anchor: %s   fail anchor: %s\n", label, width, it.ID, p.shown(), f.shown())
		for _, w := range why {
			fmt.Fprintf(b, "%swhy:    %s\n", detailIndent, w)
		}
		for _, e := range append(append([]string{}, p.errs...), f.errs...) {
			fmt.Fprintf(b, "%srejected: %s\n", detailIndent, e)
		}
	}
}

// writeAgreement prints, per criterion, the labelled counts, the agreement
// in each class, the unknown answers and the flips, then each example the
// judge did not agree with.
func (r calibrationReport) writeAgreement(b *strings.Builder) {
	b.WriteString("\nlabelled set: how often the judge agreed with the labels\n")
	fmt.Fprintf(b, "  A rate needs %d examples in a class; a useful set holds 30 to 100 for each type. An unknown answer is in its class but is not an agreement.\n", calibration.MinForRate)
	rows := [][]string{{"criterion", "labelled pass, fail", "true positive", "true negative", "unknown", "flips"}}
	var disagreed []calCase
	for _, it := range r.items {
		var pass, fail, tp, tn, unknown, flips int
		for _, c := range r.cases {
			if c.anchor || c.item.ID != it.ID || len(c.got) == 0 {
				continue
			}
			v := c.verdict()
			switch c.expect {
			case bar.GradePass:
				pass++
				if v == bar.GradePass {
					tp++
				}
			default:
				fail++
				if v == bar.GradeFail {
					tn++
				}
			}
			if v == bar.GradeUnknown {
				unknown++
			}
			if calibration.Flipped(c.got) {
				flips++
			}
			if v != c.expect {
				disagreed = append(disagreed, c)
			}
		}
		flipCol := "-"
		if r.runs > 1 {
			flipCol = fmt.Sprint(flips)
		}
		rows = append(rows, []string{it.ID, fmt.Sprintf("%d, %d", pass, fail),
			calibration.Agreement(tp, pass), calibration.Agreement(tn, fail), fmt.Sprint(unknown), flipCol})
	}
	widths := make([]int, len(rows[0]))
	for _, row := range rows {
		for i, cell := range row {
			widths[i] = max(widths[i], len(cell))
		}
	}
	for _, row := range rows {
		var cells []string
		for i, cell := range row {
			if i == len(row)-1 {
				cells = append(cells, cell)
				continue
			}
			cells = append(cells, fmt.Sprintf("%-*s", widths[i], cell))
		}
		b.WriteString("  " + strings.Join(cells, "   ") + "\n")
	}
	if len(disagreed) > 0 {
		b.WriteString("  disagreements:\n")
		for _, c := range disagreed {
			where := ""
			if c.doc != "" {
				where = "   (" + c.doc + ")"
			}
			fmt.Fprintf(b, "    %s   %s   labelled %s, graded %s%s\n", c.label, c.item.ID, c.expect, c.shown(), where)
		}
	}
}
