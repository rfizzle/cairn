package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"math/big"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rfizzle/cairn/internal/bar"
	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/corpus"
	"github.com/rfizzle/cairn/internal/hash"
	"github.com/rfizzle/cairn/internal/judge"
	"github.com/rfizzle/cairn/internal/judge/execjudge"
	"github.com/rfizzle/cairn/internal/markdown"
	"github.com/rfizzle/cairn/internal/model"
	"github.com/rfizzle/cairn/internal/state"
)

// overrideNone is the verdict of --override that removes an override.
const overrideNone = "none"

// The bounds on the usage a judge reports that grade prints and records. A
// count or a cost past them is not a real call's, and is left out.
const (
	maxTokens = 100_000_000
	maxCost   = 16 // characters of the decimal string
)

// gradeArgs are the parsed flags of grade.
type gradeArgs struct {
	override, reason, by, bar string
	criteria                  listFlag
	dryRun, showPrompt        bool
}

// runGrade is `cairn grade <path>... [--criterion ID]... [--bar B]
// [--dry-run [--show-prompt]] [--by NAME]`, which grades the criteria of
// each document through the configured judge, and `cairn grade <path>
// --override <criterion>=<pass|fail|unknown|none> --reason WHY [--by NAME]`,
// which records, or removes, a named verdict with a history event and prints
// the calibration example to paste. grade is the one command that runs a
// judge; with --override or --dry-run it runs none.
//
// See docs/architecture.md#8-grader-interface.
func runGrade(args []string, env Env) int {
	fs := flag.NewFlagSet("grade", flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	var g gradeArgs
	fs.StringVar(&g.override, "override", "", "record a named verdict for one criterion of the content now: `criterion=verdict`, the verdict pass, fail, unknown, or none to remove it")
	fs.StringVar(&g.reason, "reason", "", "why: required with --override")
	fs.StringVar(&g.by, "by", "", "the `name` to record (default: the git user name)")
	fs.StringVar(&g.bar, "bar", "", "grade the criteria at this `bar` and below, advisory ones included (default: the type's target, else the highest bar)")
	fs.Var(&g.criteria, "criterion", "grade only this criterion `id`; repeatable")
	fs.BoolVar(&g.dryRun, "dry-run", false, "print what would be asked and what reused; run nothing and write nothing")
	fs.BoolVar(&g.showPrompt, "show-prompt", false, "with --dry-run, print the first prompt that would be sent")
	paths, err := parseArgs(fs, args)
	if err != nil {
		return ExitUsage
	}
	if g.override == "" {
		return runJudge(paths, g, env)
	}
	if g.bar != "" || len(g.criteria) > 0 || g.dryRun || g.showPrompt {
		fmt.Fprintln(env.Stderr, "cairn grade: --override takes no --bar, --criterion, --dry-run or --show-prompt")
		return ExitUsage
	}
	return runOverride(paths, g, env)
}

// runOverride records, or removes, the override of one criterion. It never
// calls a judge.
//
// See docs/architecture.md#unknown-flips-overrides-and-bias.
func runOverride(paths []string, g gradeArgs, env Env) int {
	id, verdict, msg := g.check(paths)
	if msg != "" {
		fmt.Fprintln(env.Stderr, "cairn grade: "+msg)
		return ExitUsage
	}
	if g.by == "" && env.User != nil {
		g.by = env.User()
	}
	if g.by = strings.TrimSpace(g.by); g.by == "" {
		fmt.Fprintln(env.Stderr, "cairn grade: no name to record: give --by")
		return ExitUsage
	}

	ctx := context.Background()
	root, _, err := repoRoot(ctx, env)
	if err != nil {
		fmt.Fprintln(env.Stderr, "cairn grade:", err)
		return ExitUsage
	}
	p, err := rootRelative(env, root, paths[0])
	if err != nil {
		fmt.Fprintln(env.Stderr, "cairn grade:", err)
		return ExitUsage
	}
	ws, err := openWorkspace(ctx, env, []string{p})
	if err != nil {
		fmt.Fprintln(env.Stderr, "cairn grade:", err)
		return ExitUsage
	}
	d := ws.corpus.Index.Doc(p)
	if msg := gradable(ws, d, p, id); msg != "" {
		fmt.Fprintf(env.Stderr, "cairn grade: %s: %s\n", p, msg)
		return ExitUsage
	}
	moves, err := followMoves(ctx, env, ws, []string{p}, "grade")
	if err != nil {
		fmt.Fprintln(env.Stderr, "cairn grade:", err)
		return ExitUsage
	}
	date := env.Now().Format("2006-01-02")
	st, from, err := stateFor(ws, p, moves, g.by, date)
	if err != nil {
		fmt.Fprintln(env.Stderr, "cairn grade:", err)
		return ExitUsage
	}
	reason := strings.Join(strings.Fields(g.reason), " ")
	st, err = override(st, d.ContentHash, id, verdict, g.by, judge.Note(reason), date)
	if err != nil {
		fmt.Fprintf(env.Stderr, "cairn grade: %s: %v\n", p, err)
		return ExitUsage
	}
	if err := saveState(ws.root, from, p, st); err != nil {
		fmt.Fprintln(env.Stderr, "cairn grade:", err)
		return ExitUsage
	}
	if err := writeOverride(env.Stdout, d, id, verdict, g.by, reason, date); err != nil {
		fmt.Fprintln(env.Stderr, "cairn grade:", err)
		return ExitUsage
	}
	return ExitOK
}

// stateFor is the state of the document at p, and the path it moved from
// when its state is the one of a document that moved: a document with no
// state of its own takes the state of the path it moved from, with a move
// event. st is nil when there is none.
//
// See docs/architecture.md#identity.
func stateFor(ws *workspace, p string, moves map[string]state.Move, by, date string) (st *state.Doc, from string, err error) {
	if st, err = loadState(ws.root, p); err != nil {
		return nil, "", err
	}
	if mv, ok := moves[p]; ok && st == nil {
		if st, err = loadState(ws.root, mv.From); err != nil {
			return nil, "", err
		}
		if st != nil {
			st.History = append(st.History, state.Event{Date: date, Event: state.EventMove, By: by, Reason: mv.From})
			from = mv.From
		}
	}
	return st, from, nil
}

// saveState writes st for the document at p, moving it from the path from
// when that is set.
func saveState(root, from, p string, st *state.Doc) error {
	if from != "" {
		return state.Relocate(root, from, p, st)
	}
	return state.Save(root, p, st)
}

// check returns the criterion and verdict of --override, or what is wrong
// with how grade was called.
func (g gradeArgs) check(paths []string) (id, verdict, msg string) {
	id, verdict, ok := strings.Cut(g.override, "=")
	switch {
	case len(paths) != 1:
		return "", "", "--override names one document"
	case !ok || id == "":
		return "", "", fmt.Sprintf("--override %q: want criterion=pass|fail|unknown|none", g.override)
	}
	switch verdict {
	case bar.GradePass, bar.GradeFail, bar.GradeUnknown, overrideNone:
	default:
		return "", "", fmt.Sprintf("--override %s=%s: the verdict is pass, fail, unknown or none", id, verdict)
	}
	if strings.TrimSpace(g.reason) == "" {
		return "", "", "--override needs --reason"
	}
	return id, verdict, ""
}

// gradable says why the criterion id of the document at p cannot be graded,
// "" when it can: the document must be a tracked, live document whose
// contract has the criterion.
func gradable(ws *workspace, d *corpus.Document, p, id string) string {
	if msg := gradableDoc(ws, d, p); msg != "" {
		return msg
	}
	ids := criterionIDs(ws, d)
	switch {
	case slices.Contains(ids, id):
		return ""
	case len(ids) == 0:
		return fmt.Sprintf("%q is not a criterion of the contract of %s, which has none", id, d.Type)
	}
	return fmt.Sprintf("%q is not a criterion of the contract of %s: %s", id, d.Type, strings.Join(ids, ", "))
}

// gradableDoc says why the document at p cannot be graded, "" when it can:
// it must be a tracked, live document.
func gradableDoc(ws *workspace, d *corpus.Document, p string) string {
	switch {
	case d == nil:
		return ws.rejection(p)
	case d.Retired:
		// See docs/architecture.md#6-one-lifecycle-fact-retired.
		return "the document is retired, and a retired document is never graded"
	case d.Untracked:
		// See docs/architecture.md#corpus-model-cairncairntoml.
		return "git does not track it, and an untracked document is never graded: git add it first"
	}
	return ""
}

// criterionIDs are the ids of the criteria of d's contract, in order.
func criterionIDs(ws *workspace, d *corpus.Document) []string {
	var ids []string
	for _, it := range ws.items(d) {
		if it.Kind == contract.KindCriterion {
			ids = append(ids, it.ID)
		}
	}
	return ids
}

// override records the override of criterion id for the content, or removes
// it when verdict is none, and adds the override event that names who, when,
// which criterion and why. st is the state now, nil when there is none; the
// state returned is what to save.
//
// See docs/architecture.md#unknown-flips-overrides-and-bias.
func override(st *state.Doc, content, id, verdict, by, reason, date string) (*state.Doc, error) {
	if st == nil {
		st = &state.Doc{HashVersion: hash.HashVersion, History: []state.Event{}}
	}
	if st.HashVersion != hash.HashVersion {
		// Its hashes count as unknown, so an override in it would never be
		// read; attest writes the file again at this version.
		return nil, fmt.Errorf("the state file has hash_version %d; attest the document again before recording an override", st.HashVersion)
	}
	if verdict == overrideNone {
		if _, ok := st.Overrides[id]; !ok {
			return nil, fmt.Errorf("%s has no override to remove", id)
		}
		delete(st.Overrides, id)
	} else {
		if st.Overrides == nil {
			st.Overrides = map[string]state.Override{}
		}
		st.Overrides[id] = state.Override{Verdict: verdict, By: by, Date: date, Note: reason, ContentHash: content}
	}
	st.ContentHash = content
	st.History = append(st.History, state.Event{Date: date, Event: state.EventOverride, Criterion: id, By: by, Reason: reason})
	return st, nil
}

// writeOverride prints what was recorded and, for a pass or a fail, the
// calibration example a person pastes to label the content.
//
// See docs/architecture.md#calibration.
func writeOverride(w io.Writer, d *corpus.Document, id, verdict, by, reason, date string) error {
	if verdict == overrideNone {
		_, err := fmt.Fprintf(w, "%s: the override of %s removed by %s on %s: %s\n", d.Path, id, by, date, reason)
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s overridden %s by %s on %s: %s\n", d.Path, id, verdict, by, date, reason)
	fmt.Fprintf(&b, "  for content %s; an edit to the document makes %s not graded again\n", d.ContentHash, id)
	if verdict == bar.GradePass || verdict == bar.GradeFail {
		fmt.Fprintf(&b, "\nthe calibration example for type %s:\n\n", d.Type)
		fmt.Fprintf(&b, "[[example]]\n")
		fmt.Fprintf(&b, "criterion    = %s\n", tomlString(id))
		fmt.Fprintf(&b, "path         = %s\n", tomlString(d.Path))
		fmt.Fprintf(&b, "content_hash = %s\n", tomlString(d.ContentHash))
		fmt.Fprintf(&b, "expect       = %s\n", tomlString(verdict))
		fmt.Fprintf(&b, "by           = %s\n", tomlString(by))
		fmt.Fprintf(&b, "date         = %s\n", tomlString(date))
		fmt.Fprintf(&b, "note         = %s\n", tomlString(reason))
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// tomlString is s as a TOML basic string.
func tomlString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '\\' || r == '"':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, "\\u%04X", r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// gradeRun is one run of grade through the judge: what it was asked, the
// judge configured, and what it found.
type gradeRun struct {
	env    Env
	ws     *workspace
	g      gradeArgs
	cfg    model.JudgeExec
	pin    string // judge.exec.model, "" when none is set
	prompt string // the prompt hash
	date   string
	judge  judge.Judge
}

// gradePlan is one document to grade: its criteria in contract order, each
// asked of the judge or reused.
type gradePlan struct {
	doc   *corpus.Document
	bars  []string // the bars up to the one graded to
	st    *state.Doc
	from  string // the path its state moved from, "" when none
	calls []gradeCall
}

// gradeCall is one criterion of a plan: the request, or the verdict stored
// for it that is reused; then, after the call, what came back. A call with
// no item id stands for the heading of a layer.
type gradeCall struct {
	item   contract.Item
	req    judge.Request
	reused *reusedVerdict
	asked  bool
	res    judge.Result
	err    error // the call returned no response, or the response was rejected
}

// reusedVerdict is a stored verdict for the content, item, prompt and judge
// now, so the criterion is not asked again.
type reusedVerdict struct {
	judge string
	v     state.Verdict
}

// runJudge grades the criteria of each document named through the judge of
// [judge.exec], one call per criterion, and stores each verdict that passes
// judge.Validate with a grade event of its own. A criterion with a usable
// verdict for the content, item, prompt and judge now is reused, not asked.
// Every document is checked before any call, so a mistake in how grade was
// called runs nothing. A call that is rejected stores nothing; the verdicts
// of the other calls are kept.
//
// See docs/architecture.md#the-exec-judge.
func runJudge(paths []string, g gradeArgs, env Env) int {
	usage := func(format string, args ...any) int {
		fmt.Fprintf(env.Stderr, "cairn grade: "+format+"\n", args...)
		return ExitUsage
	}
	switch {
	case len(paths) == 0:
		return usage("name at least one document")
	case g.showPrompt && !g.dryRun:
		return usage("--show-prompt needs --dry-run")
	case g.reason != "":
		return usage("--reason goes with --override")
	}
	if !g.dryRun {
		if g.by == "" && env.User != nil {
			g.by = env.User()
		}
		if g.by = strings.TrimSpace(g.by); g.by == "" {
			return usage("no name to record: give --by")
		}
	}

	ctx := context.Background()
	root, _, err := repoRoot(ctx, env)
	if err != nil {
		return usage("%v", err)
	}
	var rels []string
	for _, p := range paths {
		rel, err := rootRelative(env, root, p)
		if err != nil {
			return usage("%v", err)
		}
		if !slices.Contains(rels, rel) {
			rels = append(rels, rel)
		}
	}
	ws, err := openWorkspace(ctx, env, rels)
	if err != nil {
		return usage("%v", err)
	}
	r := &gradeRun{env: env, ws: ws, g: g, prompt: judge.PromptHash(), date: env.Now().Format("2006-01-02")}
	if msg := r.configure(); msg != "" {
		return usage("%s", msg)
	}
	plans, msg, err := r.plans(ctx, rels)
	switch {
	case err != nil:
		return usage("%v", err)
	case msg != "":
		return usage("%s", msg)
	}
	if g.dryRun {
		if err := r.writeDryRun(plans); err != nil {
			return usage("%v", err)
		}
		return ExitOK
	}
	// Two seams, not built: the calibration gate would refuse here, before
	// any call, a judge or prompt the type was not calibrated with; and the
	// file transport would write the plans' requests here instead of running
	// a command.
	getenv := env.Getenv
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	r.judge, err = execjudge.New(execjudge.Config{
		Argv: r.cfg.Command, Dir: ws.root, Env: execjudge.Environ(r.cfg.Env, getenv), Timeout: r.cfg.Timeout,
	})
	if err != nil {
		return usage("%v", err)
	}
	code := ExitOK
	for i, p := range plans {
		if i > 0 {
			fmt.Fprintln(env.Stdout)
		}
		code = max(code, r.gradeDoc(ctx, p))
	}
	return code
}

// configure reads the judge of the model and the bar asked for; it returns
// what is wrong, "" when nothing.
func (r *gradeRun) configure() string {
	e := r.ws.model.Judge.Exec
	if e == nil {
		return "no judge is configured: add a [judge.exec] table to " + model.File + " (see docs/reference/cairn-toml.md)"
	}
	r.cfg = *e
	if r.cfg.Timeout <= 0 {
		r.cfg.Timeout = model.DefaultJudgeTimeout
	}
	r.pin = e.Model
	if r.pin != "" && !validPin(r.pin) {
		return fmt.Sprintf("judge.exec.model %q is not name@version, the form a judge names itself in: no response could match it", r.pin)
	}
	if r.g.bar != "" && !slices.Contains(r.ws.barNames(), r.g.bar) {
		return fmt.Sprintf("--bar %q: not a bar of %s; the bars are %s", r.g.bar, model.File, strings.Join(r.ws.barNames(), ", "))
	}
	return ""
}

// validPin says whether pin is name@version, each part without "/", "@",
// whitespace or a control character: the form judge.Validate compares.
func validPin(pin string) bool {
	name, version, ok := strings.Cut(pin, "@")
	bad := func(r rune) bool { return r == '/' || r == '@' || unicode.IsSpace(r) || !unicode.IsPrint(r) }
	return ok && name != "" && version != "" && !strings.ContainsFunc(name, bad) && !strings.ContainsFunc(version, bad)
}

// plans builds the plan of every document named. msg says why the run is
// refused, before any call, when one cannot be graded.
func (r *gradeRun) plans(ctx context.Context, rels []string) (plans []*gradePlan, msg string, err error) {
	known := map[string]bool{}
	for _, p := range rels {
		d := r.ws.corpus.Index.Doc(p)
		if m := gradableDoc(r.ws, d, p); m != "" {
			return nil, p + ": " + m, nil
		}
		for _, id := range criterionIDs(r.ws, d) {
			known[id] = true
		}
	}
	for _, id := range r.g.criteria {
		if !known[id] {
			return nil, fmt.Sprintf("--criterion %s: not a criterion of the contract of any document named", id), nil
		}
	}
	// Moves are followed on a dry run too: following one only reads.
	moves, err := followMoves(ctx, r.env, r.ws, rels, "grade")
	if err != nil {
		return nil, "", err
	}
	for _, p := range rels {
		plan, err := r.plan(r.ws.corpus.Index.Doc(p), moves)
		if err != nil {
			return nil, "", fmt.Errorf("%s: %w", p, err)
		}
		plans = append(plans, plan)
	}
	return plans, "", nil
}

// plan is the plan of d: the bar it is graded to, its state, and one call
// per criterion of its contract at that bar and below (advisory criteria
// included) or, with --criterion, per criterion named.
func (r *gradeRun) plan(d *corpus.Document, moves map[string]state.Move) (*gradePlan, error) {
	barName := r.g.bar
	if barName == "" {
		if t, ok := modelType(r.ws.model, d.Type); ok && t.Target != "" {
			barName = t.Target
		} else if names := r.ws.barNames(); len(names) > 0 {
			barName = names[len(names)-1]
		}
	}
	bars, err := barsUpTo(r.ws.model, barName)
	if err != nil {
		return nil, err
	}
	st, from, err := stateFor(r.ws, d.Path, moves, r.g.by, r.date)
	if err != nil {
		return nil, err
	}
	if st != nil && st.HashVersion != hash.HashVersion {
		// Its hashes count as unknown, so a verdict in it would never be read.
		return nil, fmt.Errorf("the state file has hash_version %d; attest the document again before grading it", st.HashVersion)
	}
	p := &gradePlan{doc: d, bars: bars, st: st, from: from}
	limit := assessment{bars: r.ws.barNames()}
	for _, it := range r.ws.items(d) {
		if it.Kind != contract.KindCriterion {
			continue
		}
		// A criterion named is graded whatever its bar, unless --bar is
		// given too.
		named := slices.Contains(r.g.criteria, it.ID)
		switch {
		case len(r.g.criteria) > 0 && !named:
			continue
		case (!named || r.g.bar != "") && !limit.included(it, len(bars)-1):
			continue
		}
		c, err := r.call(d, st, it)
		if err != nil {
			return nil, err
		}
		p.calls = append(p.calls, c)
	}
	return p, nil
}

// call is the request for criterion it of d, and the verdict it reuses when
// st holds one for the content, item, prompt and judge now.
func (r *gradeRun) call(d *corpus.Document, st *state.Doc, it contract.Item) (gradeCall, error) {
	field := func(k string) string {
		s, _ := it.Fields[k].(string)
		return s
	}
	// Two seams, not built: every criterion is asked once, as run 1 (repeat
	// runs and a fresh run beside a stored one would choose the run here),
	// and the whole document is sent (a criterion that names a section
	// would send that section's text here).
	req, err := judge.NewRequest(judge.Doc{Path: d.Path, ContentHash: d.ContentHash}, d.Text, judge.Criterion{
		ID: it.ID, ItemHash: it.Hash, Question: field("question"), Evidence: field("evidence"),
		PassAnchor: field("pass_anchor"), FailAnchor: field("fail_anchor"),
	}, 1)
	if err != nil {
		return gradeCall{}, err
	}
	c := gradeCall{item: it, req: req}
	if who, v, ok := reusable(st, it.ID, d.ContentHash, it.Hash, r.prompt, r.pin); ok {
		c.reused = &reusedVerdict{judge: who, v: v}
	}
	return c, nil
}

// reusable finds the verdict of run 1 stored for criterion id under the
// content, item and prompt now and the judge pinned, or any judge when none
// is pinned.
//
// See docs/architecture.md#cache.
func reusable(st *state.Doc, id, content, item, prompt, pin string) (string, state.Verdict, bool) {
	if st == nil {
		return "", state.Verdict{}, false
	}
	prefix := content + "/" + item + "/" + prompt + "/"
	keys := make([]string, 0, len(st.Grades[id]))
	for k := range st.Grades[id] {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		rest, ok := strings.CutPrefix(k, prefix)
		if !ok {
			continue
		}
		who, run, ok := strings.Cut(rest, "/")
		if ok && run == "1" && (pin == "" || who == pin) {
			return who, st.Grades[id][k], true
		}
	}
	return "", state.Verdict{}, false
}

// gradeDoc asks the judge each criterion of p not reused, one call at a
// time, stores what passes judge.Validate, and prints the result. It returns
// the exit code: 2 when a call was rejected, else 1 when a criterion is not
// a pass, else 0.
func (r *gradeRun) gradeDoc(ctx context.Context, p *gradePlan) int {
	var accepted []judge.Result
	for i := range p.calls {
		c := &p.calls[i]
		if c.reused != nil {
			continue
		}
		c.asked = true
		resp, err := r.judge.Grade(ctx, c.req)
		if err == nil {
			// The pin is enforced here: a response from any other judge is
			// rejected, and nothing of it is stored.
			c.res, err = judge.Validate(c.req, resp, r.pin)
		}
		if c.err = err; err == nil {
			accepted = append(accepted, c.res)
		}
	}
	if len(accepted) > 0 {
		st := recordGrades(p.st, p.doc.ContentHash, accepted, r.g.by, r.date)
		if err := saveState(r.ws.root, p.from, p.doc.Path, st); err != nil {
			fmt.Fprintf(r.env.Stderr, "cairn grade: %s: %v\n", p.doc.Path, err)
			return ExitUsage
		}
	}
	// The verdict of each bar, read back from the state as check reads it.
	checked, err := r.ws.check(ctx, p.doc, p.bars, false)
	if err != nil {
		fmt.Fprintf(r.env.Stderr, "cairn grade: %s: %v\n", p.doc.Path, err)
		return ExitUsage
	}
	if _, err := io.WriteString(r.env.Stdout, r.report(p, checked.summary.Verdict)); err != nil {
		return ExitUsage
	}
	code := ExitOK
	for _, c := range p.calls {
		switch {
		case c.err != nil:
			fmt.Fprintf(r.env.Stderr, "cairn grade: %s: %s: %s\n", p.doc.Path, c.item.ID, printable(c.err.Error()))
			code = ExitUsage
		case c.verdict() != bar.GradePass:
			code = max(code, ExitFail)
		}
	}
	return code
}

// verdict is the verdict a call stands at: the one reused, or the one stored.
func (c gradeCall) verdict() string {
	if c.reused != nil {
		return c.reused.v.Verdict
	}
	return string(c.res.Verdict)
}

// recordGrades adds each result to st, nil when there is none, and returns
// the state to save. Each verdict is stored under its key with a grade event
// of its own that names the criterion, who ran it, the judge and the usage.
// Before it is stored, the criterion's verdicts for the same content and
// item under another prompt or judge are dropped, and so are its verdicts
// for a content that is neither the content now nor one an attestation was
// made on: the git history of the state file keeps them.
//
// See docs/architecture.md#cache.
func recordGrades(st *state.Doc, content string, results []judge.Result, by, date string) *state.Doc {
	if st == nil {
		st = &state.Doc{HashVersion: hash.HashVersion, History: []state.Event{}}
	}
	if st.Grades == nil {
		st.Grades = map[string]map[string]state.Verdict{}
	}
	attested := map[string]bool{}
	for _, a := range st.Bars.Level {
		attested[a.ContentHash] = true
	}
	for _, res := range results {
		byKey := st.Grades[res.Criterion]
		if byKey == nil {
			byKey = map[string]state.Verdict{}
			st.Grades[res.Criterion] = byKey
		}
		for k := range byKey {
			parts := strings.Split(k, "/")
			if len(parts) != 5 {
				continue // a key of another shape is not touched
			}
			same := parts[0] == res.ContentHash && parts[1] == res.ItemHash
			if (same && (parts[2] != res.PromptHash || parts[3] != res.Judge)) || (parts[0] != content && !attested[parts[0]]) {
				delete(byKey, k)
			}
		}
		byKey[res.Key()] = state.Verdict{Date: date, Evidence: res.Quote, Note: res.Note, Transport: res.Transport, Verdict: string(res.Verdict)}
		u := boundedUsage(res.Usage)
		st.History = append(st.History, state.Event{
			Date: date, Event: state.EventGrade, Criterion: res.Criterion, By: by, Judge: res.Judge,
			PromptTokens: u.PromptTokens, CompletionTokens: u.CompletionTokens, CostUSD: u.CostUSD,
		})
	}
	st.ContentHash = content
	return st
}

// boundedUsage is u with a count over maxTokens and a cost longer than
// maxCost characters left out, so a judge cannot put a long value into a
// state file or onto a terminal.
func boundedUsage(u judge.Usage) judge.Usage {
	if u.PromptTokens > maxTokens {
		u.PromptTokens = 0
	}
	if u.CompletionTokens > maxTokens {
		u.CompletionTokens = 0
	}
	if len(u.CostUSD) > maxCost {
		u.CostUSD = ""
	}
	return u
}

// gradeCounts are the totals of one document's report.
type gradeCounts struct {
	pass, fail, unknown, calls, reused, rejected int
	promptTokens, completionTokens               int
	cost                                         *big.Rat // nil when no call reported one
}

func (n *gradeCounts) add(c gradeCall) {
	switch {
	case c.err != nil:
		n.rejected++
	case c.verdict() == bar.GradePass:
		n.pass++
	case c.verdict() == bar.GradeFail:
		n.fail++
	default:
		n.unknown++
	}
	if !c.asked {
		n.reused++
		return
	}
	n.calls++
	if c.err != nil {
		return
	}
	u := boundedUsage(c.res.Usage)
	n.promptTokens += u.PromptTokens
	n.completionTokens += u.CompletionTokens
	if v, ok := new(big.Rat).SetString(u.CostUSD); ok && u.CostUSD != "" {
		if n.cost == nil {
			n.cost = new(big.Rat)
		}
		n.cost.Add(n.cost, v)
	}
}

func (n gradeCounts) String() string {
	s := fmt.Sprintf("graded %s: %d pass, %d fail, %d unknown; %s, %d reused",
		counted(n.pass+n.fail+n.unknown, "criterion", "criteria"), n.pass, n.fail, n.unknown, plural(n.calls, "call"), n.reused)
	if n.rejected > 0 {
		s += fmt.Sprintf(", %d rejected", n.rejected)
	}
	if n.promptTokens+n.completionTokens > 0 || n.cost != nil {
		s += fmt.Sprintf("; %d prompt tokens, %d completion tokens", n.promptTokens, n.completionTokens)
		if n.cost != nil {
			s += ", $" + n.cost.FloatString(4)
		}
	}
	return s
}

// report is the text grade prints for one plan: the header, each criterion
// by layer with its verdict, quote and reason, the counts, then the verdict
// of each bar.
func (r *gradeRun) report(p *gradePlan, verdict string) string {
	var b strings.Builder
	r.writeHeader(&b, p)
	var n gradeCounts
	r.byLayer(p, func(c gradeCall) {
		writeCall(&b, p.doc, c)
		if c.item.ID != "" {
			n.add(c)
		}
	})
	if len(p.calls) == 0 {
		fmt.Fprintf(&b, "\nno criterion to grade at %s\n", p.bars[len(p.bars)-1])
	}
	fmt.Fprintf(&b, "\n%s\n%s\n", n, verdict)
	return b.String()
}

// writeHeader prints the document, its type and tier, the bar graded to and
// the judge.
func (r *gradeRun) writeHeader(b *strings.Builder, p *gradePlan) {
	d := p.doc
	fmt.Fprintf(b, "%-10s %s\n", "Document", d.Path)
	fmt.Fprintf(b, "%-10s %s   (matched: %s)\n", "Type", d.Type, d.Match.String())
	if d.Tier != "" {
		fmt.Fprintf(b, "%-10s %s\n", "Tier", d.Tier)
	}
	barLine := p.bars[len(p.bars)-1]
	if len(p.bars) > 1 {
		barLine += "   (includes " + strings.Join(p.bars[:len(p.bars)-1], ", ") + ")"
	}
	fmt.Fprintf(b, "%-10s %s\n", "Bar", barLine)
	who := r.pin
	if who == "" {
		who = "not pinned"
	}
	fmt.Fprintf(b, "%-10s %s (%s), prompt %s\n", "Judge", who, execjudge.Transport, shortHash(r.prompt))
}

// shortHash is a hash cut to its first twelve hex digits.
func shortHash(h string) string {
	if algo, hex, ok := strings.Cut(h, ":"); ok && len(hex) > 12 {
		return algo + ":" + hex[:12] + "…"
	}
	return h
}

// byLayer calls f with each call of p, after a call that stands for the
// heading of its contract layer, in the order check prints the layers.
func (r *gradeRun) byLayer(p *gradePlan, f func(gradeCall)) {
	order := r.ws.layers(p.doc)
	for _, c := range p.calls {
		if !slices.Contains(order, c.item.Layer) {
			order = append(order, c.item.Layer)
		}
	}
	for _, l := range order {
		first := true
		for _, c := range p.calls {
			if c.item.Layer != l {
				continue
			}
			if first {
				f(gradeCall{item: contract.Item{Layer: l}})
				first = false
			}
			f(c)
		}
	}
}

// layerHeading is a layer as check heads it: "tier: canonical" for
// "tier:canonical".
func layerHeading(layer string) string {
	if kind, name, ok := strings.Cut(layer, ":"); ok {
		return kind + ": " + name
	}
	return layer
}

// The labels of a criterion's line, in a column eight wide, and the indent
// of the lines under it.
const (
	labelPass     = "pass"
	labelFail     = "FAIL"
	labelUnknown  = "UNKNOWN"
	labelRejected = "REJECTED"
	labelAsk      = "ask"
	labelReuse    = "reuse"
	detailIndent  = "           "
)

// writeCall prints one criterion and what was found, or the heading of a
// layer when c names a layer only. Every text that came from the judge is
// passed through printable first.
func writeCall(b *strings.Builder, d *corpus.Document, c gradeCall) {
	if c.item.ID == "" {
		fmt.Fprintf(b, "\n%s\n", layerHeading(c.item.Layer))
		return
	}
	id := c.item.ID
	switch {
	case c.err != nil:
		fmt.Fprintf(b, "  %-8s %s\n", labelRejected, id)
		fmt.Fprintf(b, "%swhy:    %s\n", detailIndent, printable(c.err.Error()))
		fmt.Fprintf(b, "%sfix:    correct the judge command or its pin, then run cairn grade %q again; nothing was stored for %s\n", detailIndent, d.Path, id)
		return
	case c.reused != nil:
		v := c.reused.v
		fmt.Fprintf(b, "  %-8s %s   (reused: graded on %s by %s)\n", verdictLabel(v.Verdict), id, printable(v.Date), printable(c.reused.judge))
		if v.Evidence != "" {
			fmt.Fprintf(b, "%squote:  \"%s\"\n", detailIndent, printable(v.Evidence))
		}
		if v.Note != "" {
			fmt.Fprintf(b, "%sreason: %s\n", detailIndent, printable(v.Note))
		}
		writeFix(b, d, id, v.Verdict)
		return
	}
	res := c.res
	fmt.Fprintf(b, "  %-8s %s\n", verdictLabel(string(res.Verdict)), id)
	switch {
	case res.Quote != "":
		fmt.Fprintf(b, "%squote:  \"%s\"\n", detailIndent, printable(res.Quote))
	case res.Unfound != "":
		fmt.Fprintf(b, "%squote:  \"%s\"   (not counted)\n", detailIndent, printable(res.Unfound))
	}
	if res.Reason != "" {
		fmt.Fprintf(b, "%sreason: %s\n", detailIndent, printable(res.Reason))
	}
	if res.Demoted != "" {
		fmt.Fprintf(b, "%snote:   answered %s, read as %s: %s\n", detailIndent, res.Answered, res.Verdict, res.Demoted)
	}
	if echo := anchorEcho(c.item, res.Quote); echo != "" {
		fmt.Fprintf(b, "%snote:   the quote repeats the %s anchor word for word\n", detailIndent, echo)
	}
	writeFix(b, d, id, string(res.Verdict))
}

// verdictLabel is the label of a verdict: a pass in lower case, the others
// in capitals, as check prints a failure.
func verdictLabel(v string) string {
	switch v {
	case bar.GradePass:
		return labelPass
	case bar.GradeFail:
		return labelFail
	}
	return labelUnknown
}

// writeFix prints the fix of a criterion that does not pass.
func writeFix(b *strings.Builder, d *corpus.Document, id, verdict string) {
	if verdict == bar.GradePass {
		return
	}
	fmt.Fprintf(b, "%sfix:    edit the document, then run cairn grade %q; or record an override: cairn grade %q --override %s=<pass|fail> --reason WHY\n", detailIndent, d.Path, d.Path, id)
}

// anchorEcho names the anchor, "pass" or "fail", that quote repeats after
// normalising, "" when it repeats neither. The verdict stands; the note
// tells a reviewer the passage may have been written to the anchor.
//
// See docs/architecture.md#unknown-flips-overrides-and-bias.
func anchorEcho(it contract.Item, quote string) string {
	if quote == "" {
		return ""
	}
	for _, k := range []string{"pass", "fail"} {
		if a, _ := it.Fields[k+"_anchor"].(string); a != "" && markdown.Normalize(a) == quote {
			return k
		}
	}
	return ""
}

// writeDryRun prints, per document and criterion, whether it would be asked
// or reused and the size of each prompt, then the calls it would make; with
// --show-prompt, the first prompt it would send. It runs nothing and writes
// nothing.
func (r *gradeRun) writeDryRun(plans []*gradePlan) error {
	var b strings.Builder
	var calls, reused int
	var shown *gradeCall
	for i, p := range plans {
		if i > 0 {
			b.WriteString("\n")
		}
		r.writeHeader(&b, p)
		r.byLayer(p, func(c gradeCall) {
			switch {
			case c.item.ID == "":
				fmt.Fprintf(&b, "\n%s\n", layerHeading(c.item.Layer))
			case c.reused != nil:
				reused++
				fmt.Fprintf(&b, "  %-8s %s   %s, graded on %s by %s\n", labelReuse, c.item.ID, c.reused.v.Verdict, printable(c.reused.v.Date), printable(c.reused.judge))
			default:
				calls++
				if shown == nil {
					shown = &c
				}
				fmt.Fprintf(&b, "  %-8s %s   whole document, a prompt of %d characters\n", labelAsk, c.item.ID, utf8.RuneCountInString(c.req.Prompt))
			}
		})
		if len(p.calls) == 0 {
			fmt.Fprintf(&b, "\nno criterion to grade at %s\n", p.bars[len(p.bars)-1])
		}
	}
	fmt.Fprintf(&b, "\nwould make %s, %d reused; a dry run runs nothing and writes nothing\n", plural(calls, "call"), reused)
	if r.g.showPrompt && shown != nil {
		fmt.Fprintf(&b, "\nthe prompt for %s of %s:\n\n", shown.item.ID, shown.req.Doc.Path)
		for _, line := range strings.Split(strings.TrimSuffix(shown.req.Prompt, "\n"), "\n") {
			b.WriteString(printable(line) + "\n")
		}
	}
	_, err := io.WriteString(r.env.Stdout, b.String())
	return err
}

// printable is untrusted text made safe to print on one line of a terminal:
// each run of whitespace reads as one space, and a control character, a
// format character (bidirectional overrides among them) or a byte that is
// not UTF-8 is written as an escape such as \u001b. No byte of it can move
// the cursor, change a colour, or reorder what follows.
func printable(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	var b strings.Builder
	for i := 0; i < len(s); {
		r, w := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && w <= 1:
			fmt.Fprintf(&b, `\x%02x`, s[i])
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r):
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
		i += w
	}
	return b.String()
}
