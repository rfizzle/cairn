package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"math/big"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rfizzle/cairn/internal/bar"
	"github.com/rfizzle/cairn/internal/calibration"
	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/corpus"
	"github.com/rfizzle/cairn/internal/hash"
	"github.com/rfizzle/cairn/internal/judge"
	"github.com/rfizzle/cairn/internal/judge/execjudge"
	"github.com/rfizzle/cairn/internal/markdown"
	"github.com/rfizzle/cairn/internal/model"
	"github.com/rfizzle/cairn/internal/rule"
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
	runs                      int    // runs a criterion should have, from 1 to maxRuns
	runsSet                   bool   // --runs was given
	fresh                     bool   // add one run beside the stored ones
	redo                      bool   // replace the stored runs of the criteria named
	budget                    string // --budget: the most the judge may report in cost_usd over this invocation, a positive decimal; "" for none
	uncalibrated              bool   // grade a type whose calibration names another judge or prompt
	request                   string // --request: the directory to write request files to
	accept                    bool   // --accept: the positional arguments after the document are response files
}

// file says whether grade runs through the file transport: --request or
// --accept.
func (g gradeArgs) file() bool { return g.request != "" || g.accept }

// longDocument is the length in characters from which a document's shared
// prefix is long enough for a dry run to point at the section key: about 5000
// tokens, where sending the document once per criterion starts to cost.
const longDocument = 20_000

// maxRuns is the most runs --runs asks for: each is a call to a model, and
// a handful settles a majority.
const maxRuns = 5

// runGrade is `cairn grade <path>... [--criterion ID]... [--bar B]
// [--runs N | --fresh | --redo] [--uncalibrated] [--dry-run [--show-prompt]] [--by NAME]`, which grades the criteria of
// each document through the configured judge, and `cairn grade <path>
// --override <criterion>=<pass|fail|unknown|n/a|none> --reason WHY [--by NAME]`,
// which records, or removes, a named verdict with a history event and prints
// the calibration example to paste. `--request <dir>` writes the requests a
// run would send to files instead, for a grader with a fresh context, and
// `cairn grade <path> --accept <file>...` stores that grader's responses.
// grade is, with calibrate, the one command that runs a judge; with
// --override, --dry-run, --request or --accept it runs none.
//
// See docs/architecture.md#8-grader-interface.
func runGrade(args []string, env Env) int {
	fs := flag.NewFlagSet("grade", flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	var g gradeArgs
	fs.StringVar(&g.override, "override", "", "record a named verdict for one criterion of the content now: `criterion=verdict`, the verdict pass, fail, unknown, n/a (it does not apply), or none to remove it")
	fs.StringVar(&g.reason, "reason", "", "why: required with --override")
	fs.StringVar(&g.by, "by", "", "the `name` to record (default: the git user name)")
	fs.StringVar(&g.bar, "bar", "", "grade the criteria at this `bar` and below, advisory ones included (default: the type's target, else the highest bar)")
	fs.Var(&g.criteria, "criterion", "grade only this criterion `id`; repeatable")
	fs.BoolVar(&g.dryRun, "dry-run", false, "print what would be asked and what reused; run nothing and write nothing")
	fs.BoolVar(&g.showPrompt, "show-prompt", false, "with --dry-run, print the first prompt that would be sent")
	fs.IntVar(&g.runs, "runs", 1, fmt.Sprintf("ask the judge until each criterion has this many `n` runs for the content now, 1 to %d; the majority decides", maxRuns))
	fs.BoolVar(&g.fresh, "fresh", false, "add one new run beside the stored ones, even when enough exist, and skip nothing for an override")
	fs.BoolVar(&g.redo, "redo", false, "replace the runs stored for the content, prompt and judge now of each --criterion named with new runs, and record the verdicts replaced")
	fs.StringVar(&g.budget, "budget", "", "stop asking once the cost_usd the judge reported in this run reaches this `amount`, a positive decimal in the unit of cost_usd; the criteria left are printed as not asked")
	fs.BoolVar(&g.uncalibrated, "uncalibrated", false, "grade a type whose calibration names another judge or prompt; each grade event records it")
	fs.StringVar(&g.request, "request", "", "write one request file per criterion and run to this empty or new `dir`, for a grader with a fresh context; run no judge and write no state")
	fs.BoolVar(&g.accept, "accept", false, "store the response files named after the document, each checked against a request built again from the document now")
	paths, err := parseArgs(fs, args)
	if err != nil {
		return ExitUsage
	}
	fs.Visit(func(f *flag.Flag) { g.runsSet = g.runsSet || f.Name == "runs" })
	if g.override == "" {
		return runJudge(paths, g, env)
	}
	if g.bar != "" || len(g.criteria) > 0 || g.dryRun || g.showPrompt {
		fmt.Fprintln(env.Stderr, "cairn grade: --override takes no --bar, --criterion, --dry-run or --show-prompt")
		return ExitUsage
	}
	if g.file() {
		fmt.Fprintln(env.Stderr, "cairn grade: --override runs no judge; it takes no --request or --accept")
		return ExitUsage
	}
	if g.budget != "" {
		fmt.Fprintln(env.Stderr, "cairn grade: --override runs no judge; it takes no --budget")
		return ExitUsage
	}
	if g.runsSet || g.fresh {
		fmt.Fprintln(env.Stderr, "cairn grade: --override takes no --runs or --fresh")
		return ExitUsage
	}
	if g.redo {
		fmt.Fprintln(env.Stderr, "cairn grade: --override runs no judge; it takes no --redo")
		return ExitUsage
	}
	if g.uncalibrated {
		fmt.Fprintln(env.Stderr, "cairn grade: --override runs no judge; it takes no --uncalibrated")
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
		return "", "", fmt.Sprintf("--override %q: want criterion=pass|fail|unknown|n/a|none", g.override)
	}
	switch verdict {
	case bar.GradePass, bar.GradeFail, bar.GradeUnknown, bar.GradeNA, overrideNone:
	default:
		return "", "", fmt.Sprintf("--override %s=%s: the verdict is pass, fail, unknown, n/a or none", id, verdict)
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
	// transport is what carries the requests and responses: "exec", or
	// "file" under --request and --accept.
	transport string
	// uncalibrated is, for each type graded with --uncalibrated past the
	// gate, the reason its grade events record.
	uncalibrated map[string]string
	// budget is --budget, nil when none. spent is the cost the judge
	// reported over this invocation. stop is why no further call is made:
	// "" while calls go on, else stopBudget or stopNoCost.
	budget *big.Rat
	spent  big.Rat
	stop   string
}

// Why a run stops asking before every criterion is asked.
const (
	stopBudget = "budget"
	stopNoCost = "no cost"
)

// parseBudget reads --budget: a positive decimal such as 0.25, nil for "".
// A fraction, an exponent or a sign is refused, so the amount reads the same
// as the cost_usd it is compared with.
func parseBudget(s string) (*big.Rat, error) {
	if s == "" {
		return nil, nil
	}
	whole, frac, dotted := strings.Cut(s, ".")
	digits := func(t string) bool {
		return t != "" && strings.Trim(t, "0123456789") == ""
	}
	if len(s) > maxCost || !digits(whole) || (dotted && !digits(frac)) {
		return nil, fmt.Errorf("--budget %s: want a positive decimal such as 0.25", printable(s))
	}
	v, ok := new(big.Rat).SetString(s)
	if !ok || v.Sign() <= 0 {
		return nil, fmt.Errorf("--budget %s: want a positive decimal such as 0.25", printable(s))
	}
	return v, nil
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

// gradeCall is one criterion of a plan: the runs stored for it that count,
// the runs still to ask; then, after the calls, what came back and the
// verdict check reads from the state. A call with no item id stands for the
// heading of a layer.
type gradeCall struct {
	item     contract.Item
	who      string          // the judge of the runs stored
	have     []haveRun       // runs stored for the content, item, prompt and judge now, by run
	reqs     []judge.Request // the runs to ask
	asked    []askedRun      // one per request, once asked
	override *state.Override // the override for the content now, nil when none
	skipped  bool            // an override stands and --fresh is not given: nothing is asked
	beaten   bool            // the criterion's own test says n/a, and the override decides instead
	section  string          // the section id the criterion names, "" for the whole document
	unasked  int             // runs left unasked because the run stopped under --budget
	stopped  string          // why: stopBudget or stopNoCost; "" when nothing was left unasked
	absent   bool            // the criterion names a section the document lacks: nothing is asked or stored
	na       string          // why the criterion does not apply to the document now: nothing is asked or stored; "" when it applies
	read     bar.Grade       // what check reads for the criterion
	hasRead  bool
	// replace are, under --redo, the runs stored for the content, item,
	// prompt and judge now that the new runs replace; they are dropped only
	// when every new run of the criterion is stored. have is then empty.
	replace []haveRun
	// kept is set when a run of a redo was rejected: nothing of the
	// criterion was stored, and the runs in have stand.
	kept bool
	redo bool // the run was given --redo
}

// haveRun is a run stored in the state.
type haveRun struct {
	n   int
	key string
	v   state.Verdict
}

// askedRun is one call: the response that passed judge.Validate, or why it
// did not.
type askedRun struct {
	res judge.Result
	err error // the call returned no response, or the response was rejected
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
	case g.reason != "" && !g.redo:
		return usage("--reason goes with --override")
	case g.redo && g.fresh:
		return usage("--redo replaces the stored runs and --fresh adds one beside them: give one of them")
	case g.redo && g.file():
		return usage("--redo replaces runs through the exec judge; it takes no --request or --accept")
	case g.redo && len(g.criteria) == 0:
		return usage("--redo replaces the runs of the criteria named: give --criterion")
	case g.runs < 1 || g.runs > maxRuns:
		return usage("--runs %d: want a number from 1 to %d", g.runs, maxRuns)
	case g.fresh && g.runsSet:
		return usage("--fresh adds one run; it takes no --runs")
	case g.request != "" && g.accept:
		return usage("--request writes requests and --accept reads responses: give one of them")
	case g.file() && (g.dryRun || g.showPrompt):
		return usage("--request and --accept take no --dry-run or --show-prompt: --request runs nothing already")
	case g.accept && len(paths) < 2:
		return usage("--accept names the document, then one or more response files")
	case g.budget != "" && (g.dryRun || g.file()):
		return usage("--budget limits the cost of calls to a judge: it takes no --dry-run, --request or --accept, which make none")
	}
	budget, err := parseBudget(g.budget)
	if err != nil {
		return usage("%v", err)
	}
	var files []string
	if g.accept {
		// The document comes first; every other argument is a response file.
		paths, files = paths[:1], paths[1:]
	}
	if !g.dryRun && g.request == "" {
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
	r := &gradeRun{env: env, ws: ws, g: g, prompt: judge.PromptHash(), date: env.Now().Format("2006-01-02"), transport: execjudge.Transport, budget: budget}
	if g.file() {
		r.transport = judge.TransportFile
	}
	if msg := r.configure(); msg != "" {
		return usage("%s", msg)
	}
	var dir string
	if g.request != "" {
		if dir, err = r.requestDir(); err != nil {
			return usage("--request %s: %v", printable(g.request), err)
		}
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
	// The calibration gate refuses here, before any call, a judge or prompt
	// a type was not calibrated with. --request asks nothing yet, so it only
	// warns: --accept applies the gate to its responses as a run does.
	msg, err = r.calibrationGate(plans, g.request != "")
	switch {
	case err != nil:
		return usage("%v", err)
	case msg != "":
		return usage("%s", msg)
	}
	switch {
	case g.request != "":
		if err := r.writeRequests(plans, dir); err != nil {
			return usage("%v", err)
		}
		return ExitOK
	case g.accept:
		return r.accept(ctx, plans[0], files)
	}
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
	if g.redo {
		writeReplacing(env.Stdout, plans)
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

// writeReplacing prints how many stored runs of how many criteria a --redo
// run replaces. It is printed before the first call, so a run cut short has
// said what it set out to discard.
func writeReplacing(w io.Writer, plans []*gradePlan) {
	runs, criteria := 0, 0
	for _, p := range plans {
		for _, c := range p.calls {
			if len(c.replace) > 0 {
				runs += len(c.replace)
				criteria++
			}
		}
	}
	fmt.Fprintf(w, "replacing %s of %s\n\n", plural(runs, "stored run"), counted(criteria, "criterion", "criteria"))
}

// configure reads the judge of the model and the bar asked for; it returns
// what is wrong, "" when nothing.
func (r *gradeRun) configure() string {
	e := r.ws.model.Judge.Exec
	switch {
	case e == nil && !r.g.file():
		return "no judge is configured: add a [judge.exec] table to " + model.File + " (see docs/reference/cairn-toml.md)"
	case e != nil:
		// The file transport runs no command, but takes its pin from here.
		r.cfg = *e
		r.pin = e.Model
	}
	if r.cfg.Timeout <= 0 {
		r.cfg.Timeout = model.DefaultJudgeTimeout
	}
	r.cfg.Parallel = max(r.cfg.Parallel, 1)
	if r.pin != "" && !validPin(r.pin) {
		return fmt.Sprintf("judge.exec.model %q is not name@version, the form a judge names itself in: no response could match it", r.pin)
	}
	if r.pin == "" && (r.g.runs > 1 || r.g.fresh || r.g.redo) {
		// Runs are counted per judge: unpinned, each run may name another
		// judge, and runs by different judges never make one majority. A
		// redo replaces the runs of one judge, so it needs the pin too.
		flag := fmt.Sprintf("--runs %d", r.g.runs)
		switch {
		case r.g.redo:
			flag = "--redo"
		case r.g.fresh:
			flag = "--fresh"
		}
		return flag + " needs judge.exec.model: without a pin each run may come from another judge, and runs by different judges are kept apart, so they make no majority"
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

// calibrationGate is the rerun rule: before any call, for each type the run
// would ask the judge about, the type's calibrated_with is compared with the
// judge pinned and the prompt hashes now (calibrationStamp). A difference
// refuses the run, every such type named in msg, unless --uncalibrated is
// given: then the type is graded, the difference is printed, and
// r.uncalibrated holds the reason its grade events record. A type with no
// calibration file is graded with the warning of noCalibration. With warn,
// for --request, which asks nothing yet, a difference is printed as a warning
// and refuses nothing: --accept applies the gate.
//
// See docs/architecture.md#calibration.
func (r *gradeRun) calibrationGate(plans []*gradePlan, warn bool) (msg string, err error) {
	var refused []string
	seen := map[string]bool{}
	for _, p := range plans {
		typ := p.doc.Type
		asks := false
		for _, c := range p.calls {
			asks = asks || len(c.reqs) > 0
		}
		if !asks || seen[typ] {
			continue
		}
		seen[typ] = true
		set, ok, err := calibration.Load(os.DirFS(r.ws.root), typ)
		if err != nil {
			return "", fmt.Errorf("%w\nrun cairn validate", err)
		}
		if !ok {
			fmt.Fprintln(r.env.Stderr, noCalibration(typ))
			continue
		}
		was := set.CalibratedWith
		if was == "" {
			was = "nothing"
		}
		var why string
		switch now := calibrationStamp(r.ws, typ, r.pin); {
		case r.pin == "":
			// No pin: the judge a run would use is not known before it answers.
			why = fmt.Sprintf("calibrated with %s, but judge.exec.model is not set, so the judge cannot be compared", was)
		case set.CalibratedWith != now:
			why = fmt.Sprintf("calibrated with %s; now %s", was, now)
		default:
			continue
		}
		if warn {
			fmt.Fprintf(r.env.Stderr, "cairn grade: warning: type %s: %s: --accept will refuse its responses until you run cairn calibrate %s and paste its last line into %s, or give --uncalibrated\n", typ, why, typ, set.File)
			continue
		}
		if !r.g.uncalibrated {
			refused = append(refused, fmt.Sprintf("type %s: %s: run cairn calibrate %s and paste its last line into %s, or give --uncalibrated", typ, why, typ, set.File))
			continue
		}
		fmt.Fprintf(r.env.Stderr, "cairn grade: --uncalibrated: type %s: %s; each grade event records it\n", typ, why)
		if r.uncalibrated == nil {
			r.uncalibrated = map[string]string{}
		}
		r.uncalibrated[typ] = "uncalibrated: " + why
	}
	return strings.Join(refused, "\ncairn grade: "), nil
}

// noCalibration is the warning grade prints for a type with no calibration
// file, and then grades: a new library must be able to grade before anyone
// has labelled an example. Creating the file is the moment a type opts into
// the gate, since calibrate states no value below the two-sided minimum.
//
// See docs/decisions.md#d15-does-calibration-grade-the-anchors.
func noCalibration(typ string) string {
	return fmt.Sprintf("cairn grade: warning: type %s has no %s, so its judge is not measured: run cairn calibrate %s", typ, calibration.File(typ), typ)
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
	p.readBack(p.st)
	return p, nil
}

// readBack reads the verdict of each criterion of p from st, as check reads
// it: the override, else the majority of the runs of the latest prompt and
// judge.
func (p *gradePlan) readBack(st *state.Doc) {
	var items []contract.Item
	for _, c := range p.calls {
		items = append(items, c.item)
	}
	grades := gradesOf(st, p.doc, items)
	for i := range p.calls {
		p.calls[i].read, p.calls[i].hasRead = grades[p.calls[i].item.ID]
	}
}

// call is the plan for criterion it of d: the runs stored for the content,
// item, prompt and judge now, and the requests that bring them to the runs
// asked. A criterion with an override for the content now is skipped, unless
// --fresh is given; --redo asks nothing for it, since the override decides.
func (r *gradeRun) call(d *corpus.Document, st *state.Doc, it contract.Item) (gradeCall, error) {
	c := gradeCall{item: it, redo: r.g.redo}
	if st != nil {
		if o, ok := st.Overrides[it.ID]; ok && o.ContentHash == d.ContentHash {
			c.override = &o
			c.skipped = !r.g.fresh
			if o.Verdict == bar.GradeNA {
				// A person decided it does not apply: nothing is asked, even
				// with --fresh, and the line reads as check does.
				c.skipped = false
				c.na = fmt.Sprintf("%soverridden by %s on %s: %s", bar.NotApplicablePrefix, o.By, o.Date, o.Note)
				return c, nil
			}
		}
	}
	if c.skipped {
		return c, nil
	}
	// A criterion that does not apply to the document now is not asked, and
	// nothing is stored for it: check reads it as n/a. An override for the
	// content decides first, so its line is shown, not the test's.
	// See docs/architecture.md#not-applicable.
	if ok, why := rule.Applies(d, it); !ok {
		if c.override != nil {
			c.skipped = true
			c.beaten = true
			return c, nil
		}
		c.na = why
		return c, nil
	}
	// A criterion that names a section is graded on that section alone, under
	// the section prompt; the document without the section is not graded.
	prompt := r.prompt
	var sec *markdown.Section
	if c.section, _ = it.Fields["section"].(string); c.section != "" {
		if sec = sectionOf(d, c.section); sec == nil {
			c.absent = true
			return c, nil
		}
		prompt = judge.SectionPromptHash()
	}
	c.who, c.have = storedRuns(st, it.ID, d.ContentHash, it.Hash, prompt, r.pin)
	runs := nextRuns(c.have, r.g.runs, r.g.fresh, r.g.redo)
	if r.g.redo {
		// The runs stored are replaced, not counted: the new runs alone
		// decide once they are all stored.
		c.replace, c.have = c.have, nil
	}
	if len(runs) == 0 {
		return c, nil
	}
	field := func(k string) string {
		s, _ := it.Fields[k].(string)
		return s
	}
	jc := judge.Criterion{
		ID: it.ID, ItemHash: it.Hash, Question: field("question"), Evidence: field("evidence"),
		PassAnchor: field("pass_anchor"), FailAnchor: field("fail_anchor"),
	}
	doc := judge.Doc{Path: d.Path, ContentHash: d.ContentHash}
	var req judge.Request
	var err error
	if sec != nil {
		req, err = judge.NewSectionRequest(doc, sec.Heading, sec.Body, jc, runs[0])
	} else {
		req, err = judge.NewRequest(doc, d.Text, jc, runs[0])
	}
	if err != nil {
		return gradeCall{}, err
	}
	for _, n := range runs {
		req.Run = n
		c.reqs = append(c.reqs, req)
	}
	return c, nil
}

// sectionOf is the first H2 section of d whose heading is one of the headings
// the [[section]] item id of its contract matches, nil when the contract has
// no such item or the document no such section.
func sectionOf(d *corpus.Document, id string) *markdown.Section {
	aliases, _ := d.Contract.SectionHeadings(id)
	for i, s := range d.Markdown.Sections {
		if s.Heading == "" {
			continue
		}
		for _, a := range aliases {
			if corpus.SameHeading(s.Heading, a) {
				return &d.Markdown.Sections[i]
			}
		}
	}
	return nil
}

// nextRuns are the run numbers to ask for a criterion with the runs have
// stored, always numbered on from the highest stored, so no run number is
// asked twice and the state never rewrites a run: with fresh one, with redo
// want (they replace every run stored), else as many as bring the count to
// want.
//
// See docs/architecture.md#the-ratchet-in-ci.
func nextRuns(have []haveRun, want int, fresh, redo bool) []int {
	top := 0
	for _, h := range have {
		top = max(top, h.n)
	}
	n := want - len(have)
	switch {
	case fresh:
		n = 1
	case redo:
		n = want
	}
	var out []int
	for i := 1; i <= n; i++ {
		out = append(out, top+i)
	}
	return out
}

// storedRuns finds the runs stored for criterion id under the content, item
// and prompt now and the judge pinned, or the first judge in key order when
// none is pinned; the judge, and its runs in order.
//
// See docs/architecture.md#cache.
func storedRuns(st *state.Doc, id, content, item, prompt, pin string) (string, []haveRun) {
	if st == nil {
		return "", nil
	}
	prefix := content + "/" + item + "/" + prompt + "/"
	keys := make([]string, 0, len(st.Grades[id]))
	for k := range st.Grades[id] {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var who string
	var runs []haveRun
	for _, k := range keys {
		rest, ok := strings.CutPrefix(k, prefix)
		if !ok {
			continue
		}
		name, run, ok := strings.Cut(rest, "/")
		n, err := strconv.Atoi(run)
		if !ok || err != nil || n < 1 || strconv.Itoa(n) != run || (pin != "" && name != pin) || (who != "" && name != who) {
			continue
		}
		who = name
		runs = append(runs, haveRun{n: n, key: k, v: st.Grades[id][k]})
	}
	sort.Slice(runs, func(i, j int) bool { return runs[i].n < runs[j].n })
	return who, runs
}

// gradeDoc asks the judge each criterion of p not reused, up to
// judge.exec.parallel calls at once, stores what passes judge.Validate, and
// prints the result. It returns the exit code: 2 when a call was rejected,
// else 1 when a criterion is not a pass, else 0.
func (r *gradeRun) gradeDoc(ctx context.Context, p *gradePlan) int {
	r.ask(ctx, p)
	var accepted []judge.Result
	var redone []gradeCall
	for i := range p.calls {
		c := &p.calls[i]
		var mine []judge.Result
		for _, a := range c.asked {
			if a.err == nil {
				mine = append(mine, a.res)
			}
		}
		if len(c.replace) > 0 && len(mine) < len(c.reqs) {
			// A redo is whole or not at all: with a run rejected, or left
			// unasked by --budget, nothing of the criterion is stored and the
			// runs stored stand, so a failed redo never leaves a criterion
			// emptied or half replaced.
			c.kept, c.have, c.replace = true, c.replace, nil
			continue
		}
		if len(c.replace) > 0 {
			redone = append(redone, *c)
		}
		accepted = append(accepted, mine...)
	}
	if len(accepted) > 0 {
		for _, c := range redone {
			p.st = dropRuns(p.st, c, r.g.by, r.date, r.pin, r.g.reason)
		}
		st := recordGrades(p.st, p.doc.ContentHash, accepted, r.g.by, r.date, r.uncalibrated[p.doc.Type])
		if err := saveState(r.ws.root, p.from, p.doc.Path, st); err != nil {
			fmt.Fprintf(r.env.Stderr, "cairn grade: %s: %v\n", p.doc.Path, err)
			return ExitUsage
		}
		p.st = st
	}
	p.readBack(p.st)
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
		for i, a := range c.asked {
			if a.err != nil {
				fmt.Fprintf(r.env.Stderr, "cairn grade: %s: %s%s: %s\n", p.doc.Path, c.item.ID, c.runLabel(i), printable(a.err.Error()))
				code = ExitUsage
			}
		}
		// A criterion that does not apply is met, as check reads it.
		if (c.hasRead && c.read.Verdict != bar.GradePass && c.read.Verdict != bar.GradeNA) || c.absent {
			code = max(code, ExitFail)
		}
		// A criterion left unasked is not graded, whatever it read before.
		if c.unasked > 0 {
			code = max(code, ExitFail)
		}
	}
	if r.stop == stopNoCost {
		code = max(code, ExitUsage)
	}
	return code
}

// ask sends the requests of every criterion of p to the judge through
// askAll and fills in each criterion's asked runs, in run order, and the runs
// left unasked once --budget stopped the run. The budget is checked before
// each call is sent, so the calls already running when it is reached finish,
// and are counted and kept. Each response is checked by judge.Validate here,
// in contract order.
//
// The runs asked of a criterion are always its first ones: they share one
// prefix, so askAll sends them in order, and once it stops it sends nothing
// more.
func (r *gradeRun) ask(ctx context.Context, p *gradePlan) {
	var reqs []judge.Request
	var of []int // the index in p.calls of each request
	for i, c := range p.calls {
		for _, req := range c.reqs {
			reqs = append(reqs, req)
			of = append(of, i)
		}
	}
	answers := askAll(ctx, r.judge, reqs, r.cfg.Parallel, func() bool { return r.stop == "" }, r.count)
	for k, a := range answers {
		c := &p.calls[of[k]]
		if !a.asked {
			c.unasked++
			c.stopped = r.stop
			continue
		}
		run := askedRun{err: a.err}
		if a.err == nil {
			// The pin is enforced here: a response from any other judge is
			// rejected, and nothing of it is stored.
			run.res, run.err = judge.Validate(reqs[k], a.resp, r.pin)
		}
		c.asked = append(c.asked, run)
	}
}

// answer is what one request of askAll came back with: the response, or the
// error the call returned. asked is false for a request never sent, because
// more said to stop first.
type answer struct {
	resp  judge.Response
	err   error
	asked bool
}

// askAll sends reqs to j, at most limit at once, and returns their answers in
// the order of reqs, whatever order the calls finish in. The first request
// runs alone. After it, the first request of each other shared prefix
// finishes before any other request with that prefix starts, so a provider
// can cache the prefix; the rest go out lowest index first, up to limit at
// once. With limit 1 the requests are sent one after another, in order.
//
// more is asked before each request is sent; once it says false nothing more
// is sent, the calls already running finish, and the requests left are not
// asked. done is told of each call that returned without an error, in the
// order they finish. Both run in the calling goroutine, as does everything
// but the calls themselves. No error stops the others: a rejected or failed
// call is one answer among the rest, and a cancelled ctx ends the running
// commands through j while each request left still goes to j, which answers
// it with ctx's error, as when the requests are sent one by one.
//
// See docs/architecture.md#the-exec-judge.
func askAll(ctx context.Context, j judge.Judge, reqs []judge.Request, limit int, more func() bool, done func(judge.Response)) []answer {
	p := &pool{
		j: j, reqs: reqs, out: make([]answer, len(reqs)), sent: make([]bool, len(reqs)),
		state: map[string]prefixState{}, back: make(chan finished, len(reqs)),
		limit: max(limit, 1), more: more, done: done,
	}
	if len(reqs) == 0 {
		return p.out
	}
	// The first request runs alone and finishes before any other starts.
	if p.send(ctx, 0) {
		p.receive()
	}
	for !p.stopped {
		for p.running < p.limit && !p.stopped {
			i := p.next()
			if i < 0 || !p.send(ctx, i) {
				break
			}
		}
		if p.running == 0 {
			break
		}
		p.receive()
	}
	for p.running > 0 {
		p.receive()
	}
	return p.out
}

// prefixState is how far the first request of a shared prefix has got.
type prefixState int

const (
	prefixNew     prefixState = iota // no request with the prefix has been sent
	prefixPriming                    // its first request is running
	prefixPrimed                     // its first request has returned
)

// finished is a call of askAll that returned, with the index of its request.
type finished struct {
	i    int
	resp judge.Response
	err  error
}

// pool is the state of one askAll. Only the calling goroutine reads or
// writes it; the goroutine of a call sends its result on back and touches
// nothing else.
type pool struct {
	j       judge.Judge
	reqs    []judge.Request
	out     []answer
	sent    []bool
	state   map[string]prefixState // by shared prefix
	back    chan finished
	limit   int
	running int
	stopped bool // more said false: nothing more is sent
	more    func() bool
	done    func(judge.Response)
}

// next is the lowest index not yet sent whose prefix lets it start: its
// prefix's first request has returned, or nothing with its prefix has been
// sent, and it is then the first. -1 when none may start now.
func (p *pool) next() int {
	for i, req := range p.reqs {
		if !p.sent[i] && p.state[req.SharedPrefix] != prefixPriming {
			return i
		}
	}
	return -1
}

// send starts the call of request i, unless more says to stop; it says
// whether it started one.
func (p *pool) send(ctx context.Context, i int) bool {
	if p.more != nil && !p.more() {
		p.stopped = true
		return false
	}
	req := p.reqs[i]
	p.sent[i] = true
	p.out[i].asked = true
	if p.state[req.SharedPrefix] == prefixNew {
		p.state[req.SharedPrefix] = prefixPriming
	}
	p.running++
	j, back := p.j, p.back
	go func() {
		resp, err := j.Grade(ctx, req)
		back <- finished{i: i, resp: resp, err: err}
	}()
	return true
}

// receive waits for one call to return and records its answer.
func (p *pool) receive() {
	f := <-p.back
	p.running--
	p.out[f.i].resp, p.out[f.i].err = f.resp, f.err
	if prefix := p.reqs[f.i].SharedPrefix; p.state[prefix] == prefixPriming {
		p.state[prefix] = prefixPrimed
	}
	if f.err == nil && p.done != nil {
		p.done(f.resp)
	}
}

// count adds the cost a response reports to what this invocation has spent
// and, under --budget, decides whether another call may be made: not once
// the budget is reached, and not at all after a response that reports no
// cost, since the budget could not be kept.
//
// See docs/architecture.md#the-exec-judge.
func (r *gradeRun) count(resp judge.Response) {
	if r.budget == nil || r.stop != "" {
		return
	}
	var cost string
	if resp.Usage != nil {
		cost = boundedUsage(*resp.Usage).CostUSD
	}
	v, ok := new(big.Rat).SetString(cost)
	if !ok || cost == "" {
		r.stop = stopNoCost
		fmt.Fprintln(r.env.Stderr, "cairn grade: the judge reports no cost, so --budget cannot be kept: the judge command must report usage.cost_usd; no further call is made")
		return
	}
	r.spent.Add(&r.spent, v)
	if r.spent.Cmp(r.budget) >= 0 {
		r.stop = stopBudget
	}
}

// runLabel names run i of the requests, " (run 2)", for a call that is not
// the one run 1 of a criterion asked once; "" for that one.
func (c gradeCall) runLabel(i int) string {
	if len(c.reqs) == 1 && c.reqs[0].Run == 1 {
		return ""
	}
	return fmt.Sprintf(" (run %d)", c.reqs[i].Run)
}

// verdict is the verdict check reads for the criterion after the run: the
// override, else the majority of its runs; "" when it has none.
func (c gradeCall) verdict() string {
	if !c.hasRead {
		return ""
	}
	return c.read.Verdict
}

// runView is one run of a criterion as it is printed.
type runView struct {
	n                              int
	verdict                        string
	quote, unfound, reason, demote string
	answered                       string
	cut                            int // the quote's length before it was cut, 0 when it was not
	date                           string
	fresh                          bool // asked now, not stored before
}

// runs are the runs of the criterion that were stored or accepted, by run
// number.
func (c gradeCall) runs() []runView {
	var out []runView
	for _, h := range c.have {
		out = append(out, runView{n: h.n, verdict: h.v.Verdict, quote: h.v.Evidence, reason: h.v.Note, date: h.v.Date})
	}
	for i, a := range c.asked {
		if a.err != nil || c.kept {
			// A run of a redo that was not stored is not shown as a run.
			continue
		}
		res := a.res
		out = append(out, runView{
			n: c.reqs[i].Run, verdict: string(res.Verdict), quote: res.Quote, unfound: res.Unfound, reason: res.Reason, cut: res.Cut,
			demote: res.Demoted, answered: string(res.Answered), fresh: true,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].n < out[j].n })
	return out
}

// dropRuns removes from st the runs c replaces and records a redo event that
// names the criterion, who, the judge pinned, the verdicts replaced in run
// order, and reason when one was given. It is called in the same save as the
// new runs and before their grade event, which ci requires after it.
//
// See docs/architecture.md#the-ratchet-in-ci.
func dropRuns(st *state.Doc, c gradeCall, by, date, pin, reason string) *state.Doc {
	var vs []string
	for _, h := range c.replace {
		delete(st.Grades[c.item.ID], h.key)
		vs = append(vs, replacedVerdict(h.v.Verdict))
	}
	st.History = append(st.History, state.Event{
		Date: date, Event: state.EventRedo, Criterion: c.item.ID, By: by, Reason: reason, Judge: pin,
		Replaced: strings.Join(vs, ", "),
	})
	return st
}

// replacedVerdict is a stored verdict as a redo event records it: pass, fail
// or unknown, any other value reading unknown, as every reader reads it.
func replacedVerdict(v string) string {
	switch v {
	case bar.GradePass, bar.GradeFail:
		return v
	}
	return bar.GradeUnknown
}

// recordGrades adds each result to st, nil when there is none, and returns
// the state to save. Each verdict is stored under its key; each criterion
// gets one grade event that names it, who ran it, the judge and the usage of
// its runs added, and reason, which is "" unless the type was graded past the
// calibration gate with --uncalibrated.
// Before it is stored, the criterion's verdicts for the same content and
// item under another prompt or judge are dropped, and so are its verdicts
// for a content that is neither the content now nor one an attestation was
// made on: the git history of the state file keeps them.
//
// See docs/architecture.md#cache.
func recordGrades(st *state.Doc, content string, results []judge.Result, by, date, reason string) *state.Doc {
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
	}
	// One event per criterion, whatever the runs it was asked: the usage of
	// its runs is summed.
	var order []string
	byID := map[string][]judge.Result{}
	for _, res := range results {
		if _, ok := byID[res.Criterion]; !ok {
			order = append(order, res.Criterion)
		}
		byID[res.Criterion] = append(byID[res.Criterion], res)
	}
	for _, id := range order {
		u := sumUsage(byID[id])
		st.History = append(st.History, state.Event{
			Date: date, Event: state.EventGrade, Criterion: id, By: by, Reason: reason, Judge: byID[id][0].Judge,
			PromptTokens: u.PromptTokens, CompletionTokens: u.CompletionTokens, CachedPromptTokens: u.CachedPromptTokens, CostUSD: u.CostUSD,
		})
	}
	st.ContentHash = content
	return st
}

// sumUsage is the usage of the runs of one criterion added. The cost is the
// sum of the costs when every run reports a decimal one, else it is left
// out, so a sum never understates what was spent.
func sumUsage(results []judge.Result) judge.Usage {
	var sum judge.Usage
	total := new(big.Rat)
	digits := 0
	costed := true
	for _, res := range results {
		u := boundedUsage(res.Usage)
		sum.PromptTokens += u.PromptTokens
		sum.CompletionTokens += u.CompletionTokens
		sum.CachedPromptTokens += u.CachedPromptTokens
		v, ok := new(big.Rat).SetString(u.CostUSD)
		if !ok || u.CostUSD == "" {
			costed = false
			continue
		}
		total.Add(total, v)
		if _, frac, _ := strings.Cut(u.CostUSD, "."); len(frac) > digits {
			digits = len(frac)
		}
	}
	switch {
	case len(results) == 1:
		sum.CostUSD = boundedUsage(results[0].Usage).CostUSD
	case costed:
		sum.CostUSD = total.FloatString(digits)
	}
	return sum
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
	if u.CachedPromptTokens > u.PromptTokens {
		// Over the bound, or the prompt count was left out: no cached count
		// is better than one larger than its whole.
		u.CachedPromptTokens = 0
	}
	if len(u.CostUSD) > maxCost {
		u.CostUSD = ""
	}
	return u
}

// gradeCounts are the totals of one document's report.
type gradeCounts struct {
	pass, fail, unknown, calls, reused, skipped, absent, na, rejected int
	notAsked, unaskedRuns                                             int    // criteria wholly unasked, and runs unasked, after a stop under --budget
	stop                                                              string // how the run stopped under --budget, set when a run was left unasked
	promptTokens, completionTokens, cachedTokens                      int
	cost                                                              *big.Rat // nil when no call reported one
	file                                                              bool     // the calls were response files accepted
}

// add counts one criterion: its verdict, the calls made for it, and the
// usage of those that were accepted. A call rejected counts as a call and as
// rejected, and gives no verdict of its own.
func (n *gradeCounts) add(c gradeCall) {
	if c.na != "" {
		// A criterion that does not apply is neither graded nor reused.
		n.na++
		return
	}
	switch {
	case !c.hasRead:
	case c.verdict() == bar.GradePass:
		n.pass++
	case c.verdict() == bar.GradeFail:
		n.fail++
	default:
		n.unknown++
	}
	n.unaskedRuns += c.unasked
	switch {
	case c.skipped:
		n.skipped++
	case c.absent:
		n.absent++
	case c.unasked > 0 && len(c.asked) == 0:
		n.notAsked++
	case len(c.asked) == 0:
		n.reused++
	}
	for _, a := range c.asked {
		n.calls++
		if a.err != nil {
			n.rejected++
			continue
		}
		u := boundedUsage(a.res.Usage)
		n.promptTokens += u.PromptTokens
		n.completionTokens += u.CompletionTokens
		n.cachedTokens += u.CachedPromptTokens
		if v, ok := new(big.Rat).SetString(u.CostUSD); ok && u.CostUSD != "" {
			if n.cost == nil {
				n.cost = new(big.Rat)
			}
			n.cost.Add(n.cost, v)
		}
	}
}

func (n gradeCounts) String() string {
	calls := plural(n.calls, "call")
	if n.file {
		calls = plural(n.calls, "response file")
	}
	s := fmt.Sprintf("graded %s: %d pass, %d fail, %d unknown; %s, %d reused",
		counted(n.pass+n.fail+n.unknown, "criterion", "criteria"), n.pass, n.fail, n.unknown, calls, n.reused)
	if n.skipped > 0 {
		s += fmt.Sprintf(", %d skipped", n.skipped)
	}
	if n.absent > 0 {
		s += fmt.Sprintf(", %d not graded", n.absent)
	}
	if n.na > 0 {
		s += fmt.Sprintf(", %d not applicable", n.na)
	}
	if n.rejected > 0 {
		s += fmt.Sprintf(", %d rejected", n.rejected)
	}
	if n.notAsked > 0 {
		s += fmt.Sprintf(", %d not asked", n.notAsked)
	}
	if n.promptTokens+n.completionTokens > 0 || n.cost != nil {
		s += fmt.Sprintf("; %d prompt tokens, %d completion tokens", n.promptTokens, n.completionTokens)
		if n.cachedTokens > 0 {
			s += fmt.Sprintf(" (%d of the prompt tokens cached)", n.cachedTokens)
		}
		if n.cost != nil {
			s += ", $" + n.cost.FloatString(4)
		}
	}
	if n.unaskedRuns > 0 {
		s += "; " + n.stop
	}
	return s
}

// report is the text grade prints for one plan: the header, each criterion
// by layer with its verdict, quote and reason, the counts, then the verdict
// of each bar.
func (r *gradeRun) report(p *gradePlan, verdict string) string {
	var b strings.Builder
	r.writeHeader(&b, p)
	n := gradeCounts{file: r.transport == judge.TransportFile}
	switch r.stop {
	case stopBudget:
		n.stop = "stopped at the budget of " + r.g.budget
	case stopNoCost:
		n.stop = "stopped: the judge reports no cost, so --budget cannot be kept"
	}
	r.byLayer(p, func(c gradeCall) {
		writeCall(&b, p.doc, c, r.transport)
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
	line := fmt.Sprintf("%-10s %s (%s), prompt %s", "Judge", who, r.transport, shortHash(r.prompt))
	if slices.ContainsFunc(p.calls, func(c gradeCall) bool { return c.section != "" && !c.absent }) {
		line += ", section prompt " + shortHash(judge.SectionPromptHash())
	}
	b.WriteString(line + "\n")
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
	labelRedo     = "redo"
	labelReuse    = "reuse"
	labelSkip     = "skip"
	labelAbsent   = "absent"
	labelNotAsked = "not asked"
	labelNA       = "n/a"
	detailIndent  = "           "
)

// skipNote is the line of a criterion an override decides. When the
// criterion's own test says n/a, the override's verdict is named beside it.
func (c gradeCall) skipNote() string {
	s := "overridden by " + printable(c.override.By)
	switch {
	case c.beaten:
		s += ": reads " + printable(c.override.Verdict) + "; the test of the criterion says n/a"
	case c.redo:
		s += ": --redo replaces no runs while an override for the content decides"
	}
	return s
}

// stoppedNote says why a criterion was left unasked.
func (c gradeCall) stoppedNote() string {
	if c.stopped == stopNoCost {
		return "the judge reports no cost, so --budget cannot be kept"
	}
	return "budget reached"
}

// naNote is why a criterion does not apply, and under --redo that nothing is
// asked for it.
func (c gradeCall) naNote() string {
	if c.redo {
		return c.na + "; --redo asks nothing for it"
	}
	return c.na
}

// absentNote says why a criterion that names a section is not graded.
func (c gradeCall) absentNote() string {
	return "section " + c.section + " not present; not graded"
}

// writeCall prints one criterion and what was found, or the heading of a
// layer when c names a layer only. Every text that came from the judge is
// passed through printable first. transport names what carried the
// responses, for the fix of a criterion whose every response was rejected.
func writeCall(b *strings.Builder, d *corpus.Document, c gradeCall, transport string) {
	if c.item.ID == "" {
		fmt.Fprintf(b, "\n%s\n", layerHeading(c.item.Layer))
		return
	}
	id := c.item.ID
	if c.skipped {
		fmt.Fprintf(b, "  %-8s %s   %s\n", labelSkip, id, c.skipNote())
		return
	}
	if c.absent {
		fmt.Fprintf(b, "  %-8s %s   %s\n", labelAbsent, id, c.absentNote())
		return
	}
	if c.na != "" {
		fmt.Fprintf(b, "  %-8s %s   %s\n", labelNA, id, c.naNote())
		return
	}
	runs := c.runs()
	if len(runs) == 0 && c.unasked > 0 && len(c.asked) == 0 {
		fmt.Fprintf(b, "  %-8s %s   %s\n", labelNotAsked, id, c.stoppedNote())
		return
	}
	if len(runs) == 0 {
		// Every call was rejected, and nothing was stored before.
		fmt.Fprintf(b, "  %-8s %s\n", labelRejected, id)
		c.writeRejected(b)
		if transport == judge.TransportFile {
			fmt.Fprintf(b, "%sfix:    have a fresh grader answer the request again, then run cairn grade %q --accept with its response; nothing was stored for %s\n", detailIndent, d.Path, id)
			return
		}
		fmt.Fprintf(b, "%sfix:    correct the judge command or its pin, then run cairn grade %q again; nothing was stored for %s\n", detailIndent, d.Path, id)
		return
	}
	line := fmt.Sprintf("  %-8s %s", verdictLabel(c.verdict()), id)
	if len(runs) > 1 {
		var vs []string
		for _, r := range runs {
			vs = append(vs, r.verdict)
		}
		line += "   (runs: " + strings.Join(vs, ", ") + ")"
	}
	if len(c.asked) == 0 {
		last := ""
		for _, r := range runs {
			last = max(last, r.date)
		}
		line += fmt.Sprintf("   (reused: graded on %s by %s)", printable(last), printable(c.who))
	}
	b.WriteString(line + "\n")
	if len(runs) == 1 {
		c.writeRun(b, runs[0], detailIndent)
	} else {
		for _, r := range runs {
			fmt.Fprintf(b, "%srun %d: %s\n", detailIndent, r.n, verdictLabel(r.verdict))
			c.writeRun(b, r, detailIndent+"       ")
		}
	}
	c.writeRejected(b)
	if c.unasked > 0 {
		fmt.Fprintf(b, "%snote:   %s not asked: %s\n", detailIndent, counted(c.unasked, "run", "runs"), c.stoppedNote())
	}
	switch {
	case len(c.replace) > 0:
		fmt.Fprintf(b, "%snote:   replaced %s\n", detailIndent, c.replacedNote())
	case c.kept && c.unasked > 0:
		fmt.Fprintf(b, "%snote:   not every new run was asked, so nothing was replaced or stored: the runs stored stand\n", detailIndent)
	case c.kept:
		fmt.Fprintf(b, "%snote:   a run was rejected, so nothing was replaced or stored: the runs stored stand\n", detailIndent)
	}
	if c.override != nil {
		fmt.Fprintf(b, "%snote:   overridden by %s on %s: this run does not change it\n", detailIndent, printable(c.override.By), printable(c.override.Date))
	}
	writeFix(b, d, id, c.verdict())
}

// replacedNote is "2 runs (fail, unknown)": the runs a redo replaces.
func (c gradeCall) replacedNote() string {
	var vs []string
	for _, h := range c.replace {
		vs = append(vs, replacedVerdict(h.v.Verdict))
	}
	return plural(len(vs), "run") + " (" + strings.Join(vs, ", ") + ")"
}

// runsNote is "   (runs: pass, fail)" for a criterion with more than one run
// stored, "" for one run.
func (c gradeCall) runsNote() string {
	if len(c.have) < 2 {
		return ""
	}
	var vs []string
	for _, h := range c.have {
		vs = append(vs, h.v.Verdict)
	}
	return "   (runs: " + strings.Join(vs, ", ") + ")"
}

// asksNote names the runs a dry run would ask, "" for the run 1 alone.
func (c gradeCall) asksNote() string {
	if len(c.reqs) == 1 && c.reqs[0].Run == 1 {
		return ""
	}
	var ns []string
	for _, q := range c.reqs {
		ns = append(ns, strconv.Itoa(q.Run))
	}
	word := "run"
	if len(ns) > 1 {
		word = "runs"
	}
	return ", " + word + " " + strings.Join(ns, ", ")
}

// writeRejected prints why each call of the criterion that was rejected was.
func (c gradeCall) writeRejected(b *strings.Builder) {
	for i, a := range c.asked {
		if a.err == nil {
			continue
		}
		label := ""
		if l := c.runLabel(i); l != "" {
			label = strings.TrimSpace(l) + ": "
		}
		fmt.Fprintf(b, "%swhy:    %s%s\n", detailIndent, label, printable(a.err.Error()))
	}
}

// writeRun prints the quote, the reason and the notes of one run, under
// indent. A reused run has no notes: they belong to the call that made it.
func (c gradeCall) writeRun(b *strings.Builder, r runView, indent string) {
	switch {
	case r.quote != "":
		fmt.Fprintf(b, "%squote:  \"%s\"\n", indent, printable(r.quote))
	case r.unfound != "":
		fmt.Fprintf(b, "%squote:  \"%s\"   (not counted)\n", indent, printable(r.unfound))
	}
	if r.reason != "" {
		fmt.Fprintf(b, "%sreason: %s\n", indent, printable(r.reason))
	}
	if !r.fresh {
		return
	}
	if r.cut > 0 {
		// The cut quote is what was checked, found or not.
		kept := r.quote
		if kept == "" {
			kept = r.unfound
		}
		fmt.Fprintf(b, "%snote:   quote cut from %d to %d characters\n", indent, r.cut, utf8.RuneCountInString(kept))
	}
	if r.demote != "" {
		fmt.Fprintf(b, "%snote:   answered %s, read as %s: %s\n", indent, r.answered, r.verdict, r.demote)
	}
	if echo := anchorEcho(c.item, r.quote); echo != "" {
		fmt.Fprintf(b, "%snote:   the quote repeats the %s anchor word for word\n", indent, echo)
	}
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
	fmt.Fprintf(b, "%sfix:    edit the document, then run cairn grade %q; or record an override: cairn grade %q --override %s=<pass|fail|n/a> --reason WHY\n", detailIndent, d.Path, d.Path, id)
}

// anchorEcho names the anchor, "pass" or "fail", that quote repeats, "" when
// it repeats neither. The anchor is compared in both forms a quote is stored
// in, after markdown.Quotable and after markdown.Normalize. The verdict
// stands; the note tells a reviewer the passage may have been written to the
// anchor.
//
// See docs/architecture.md#unknown-flips-overrides-and-bias.
func anchorEcho(it contract.Item, quote string) string {
	if quote == "" {
		return ""
	}
	for _, k := range []string{"pass", "fail"} {
		if a, _ := it.Fields[k+"_anchor"].(string); a != "" && (markdown.Quotable(a) == quote || markdown.Normalize(a) == quote) {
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
	var calls, reused, skipped, absent, na int
	var shown *gradeCall
	// chars is every prompt's length; sent counts the requests that share a
	// prefix, so the prefix is counted as repeated for all but the first.
	var chars int
	sent := map[string]int{}
	wholeLong := false
	for i, p := range plans {
		if i > 0 {
			b.WriteString("\n")
		}
		r.writeHeader(&b, p)
		r.byLayer(p, func(c gradeCall) {
			switch {
			case c.item.ID == "":
				fmt.Fprintf(&b, "\n%s\n", layerHeading(c.item.Layer))
			case c.skipped:
				skipped++
				fmt.Fprintf(&b, "  %-8s %s   %s\n", labelSkip, c.item.ID, c.skipNote())
			case c.absent:
				absent++
				fmt.Fprintf(&b, "  %-8s %s   %s\n", labelAbsent, c.item.ID, c.absentNote())
			case c.na != "":
				na++
				fmt.Fprintf(&b, "  %-8s %s   %s\n", labelNA, c.item.ID, c.naNote())
			case len(c.reqs) == 0:
				reused++
				fmt.Fprintf(&b, "  %-8s %s   %s, graded on %s by %s%s\n", labelReuse, c.item.ID, c.read.Verdict, printable(c.read.Date), printable(c.who), c.runsNote())
			default:
				calls += len(c.reqs)
				for _, q := range c.reqs {
					chars += utf8.RuneCountInString(q.Prompt)
					sent[q.SharedPrefix]++
					if c.section == "" && utf8.RuneCountInString(q.SharedPrefix) >= longDocument {
						wholeLong = true
					}
				}
				if shown == nil {
					shown = &c
				}
				scope := "whole document"
				if c.section != "" {
					scope = "section " + c.section
				}
				label, replaces := labelAsk, ""
				if len(c.replace) > 0 {
					label, replaces = labelRedo, "replaces "+c.replacedNote()+"; "
				}
				fmt.Fprintf(&b, "  %-8s %s   %s%s, a prompt of %d characters%s\n", label, c.item.ID, replaces, scope, utf8.RuneCountInString(c.reqs[0].Prompt), c.asksNote())
			}
		})
		if len(p.calls) == 0 {
			fmt.Fprintf(&b, "\nno criterion to grade at %s\n", p.bars[len(p.bars)-1])
		}
	}
	fmt.Fprintf(&b, "\nwould make %s, %d reused", plural(calls, "call"), reused)
	if skipped > 0 {
		fmt.Fprintf(&b, ", %d skipped", skipped)
	}
	if absent > 0 {
		fmt.Fprintf(&b, ", %d not graded", absent)
	}
	if na > 0 {
		fmt.Fprintf(&b, ", %d not applicable", na)
	}
	b.WriteString("; a dry run runs nothing and writes nothing\n")
	if calls > 0 {
		repeated := 0
		for prefix, n := range sent {
			repeated += utf8.RuneCountInString(prefix) * (n - 1)
		}
		fmt.Fprintf(&b, "would send %s in %s; %d of them are the shared prefix of a document repeated, which a provider's prompt cache can serve after the first call\n",
			plural(chars, "character"), plural(calls, "call"), repeated)
		if wholeLong {
			b.WriteString("hint: a criterion that names a section in its contract sends only that section, not the whole document\n")
		}
	}
	if r.g.showPrompt && shown != nil {
		fmt.Fprintf(&b, "\nthe prompt for %s of %s:\n\n", shown.item.ID, shown.reqs[0].Doc.Path)
		for _, line := range strings.Split(strings.TrimSuffix(shown.reqs[0].Prompt, "\n"), "\n") {
			b.WriteString(printable(line) + "\n")
		}
	}
	_, err := io.WriteString(r.env.Stdout, b.String())
	return err
}

// requestDir is the directory --request writes to, absolute: one that is
// empty or does not exist yet. A directory inside the repository is refused
// when it is the state directory's parent .cairn/ or under it, or when a
// document lies in it, under it or beside it, so request files never land
// among the documents or the state they describe. The test is on the path as
// given, symbolic links not resolved.
func (r *gradeRun) requestDir() (string, error) {
	dir := r.g.request
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(r.env.Dir, dir)
	}
	dir = filepath.Clean(dir)
	if rel, ok := inside(r.ws.root, dir); ok {
		cairnDir := path.Dir(model.File)
		if rel == "." || rel == cairnDir || strings.HasPrefix(rel, cairnDir+"/") {
			return "", fmt.Errorf("is the repository root or inside %s/: choose a directory outside the repository", cairnDir)
		}
		for _, d := range r.ws.corpus.Index.Documents() {
			docDir := path.Dir(d.Path)
			if strings.HasPrefix(d.Path, rel+"/") || docDir == "." || rel == docDir || strings.HasPrefix(rel, docDir+"/") {
				return "", fmt.Errorf("is a directory of documents (%s): choose a directory outside the repository", d.Path)
			}
		}
	}
	entries, err := os.ReadDir(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return dir, nil
	case err != nil:
		return "", errors.New("is not a directory that can be read")
	case len(entries) > 0:
		return "", errors.New("is not empty: name an empty or new directory, so no older request is mistaken for one of this run")
	}
	return dir, nil
}

// inside says whether p, absolute and clean, is root or under it, and gives
// it relative to root, slash-separated.
func inside(root, p string) (string, bool) {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return "", false
	}
	rel = filepath.ToSlash(rel)
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return "", false
	}
	return rel, true
}

// writeRequests writes each request of the plans to a file of its own in
// dir, as the exec transport would send it, and prints the files and what the
// grader must be. It runs no judge and writes no state. A plan that asks
// nothing writes nothing, and dir is then not created.
//
// See docs/architecture.md#the-file-transport.
func (r *gradeRun) writeRequests(plans []*gradePlan, dir string) error {
	type written struct {
		name string
		req  judge.Request
	}
	var files []written
	var reused, skipped, absent, na int
	for _, p := range plans {
		for _, c := range p.calls {
			switch {
			case c.skipped:
				skipped++
			case c.absent:
				absent++
			case c.na != "":
				na++
			case len(c.reqs) == 0:
				reused++
			}
			for _, req := range c.reqs {
				// A criterion id is lower case letters, digits, "-" and "_":
				// safe in a file name.
				files = append(files, written{name: fmt.Sprintf("%03d-%s-run%d.json", len(files)+1, req.Criterion.ID, req.Run), req: req})
			}
		}
	}
	var b strings.Builder
	notAsked := fmt.Sprintf("%d reused, %d skipped", reused, skipped)
	if absent > 0 {
		notAsked += fmt.Sprintf(", %d not graded", absent)
	}
	if na > 0 {
		notAsked += fmt.Sprintf(", %d not applicable", na)
	}
	if len(files) == 0 {
		fmt.Fprintf(&b, "nothing to ask: %s; no request written\n", notAsked)
		_, err := io.WriteString(r.env.Stdout, b.String())
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	fmt.Fprintf(&b, "wrote %s to %s (%s):\n", plural(len(files), "request"), printable(r.g.request), notAsked)
	for _, f := range files {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		// The prompt is read by a grader: its markers stay readable.
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(f.req); err != nil {
			return err
		}
		out, err := os.OpenFile(filepath.Join(dir, f.name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return err
		}
		_, err = out.Write(buf.Bytes())
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "  %s   %s: %s, run %d\n", f.name, printable(f.req.Doc.Path), f.req.Criterion.ID, f.req.Run)
	}
	b.WriteString("give each file alone to a grader with a fresh context that did not write the document; the tool cannot check who answers\n")
	fmt.Fprintf(&b, "each response is a %s object whose criterion, content_hash, item_hash, prompt_hash and run are copied from its request; then, for each document: cairn grade <document> --accept <its response files>\n", judge.ResponseSchema)
	_, err := io.WriteString(r.env.Stdout, b.String())
	return err
}

// fileKey names one request: a criterion and a run.
type fileKey struct {
	criterion string
	run       int
}

// fileJudge hands back the response file read for each request. It is the
// judge of --accept: it asks nobody.
type fileJudge map[fileKey]judge.Response

func (f fileJudge) Grade(_ context.Context, req judge.Request) (judge.Response, error) {
	resp, ok := f[fileKey{req.Criterion.ID, req.Run}]
	if !ok {
		return judge.Response{}, errors.New("no response file answers this request")
	}
	return resp, nil
}

// accept stores the response files given for the plan p, the plan a run with
// the same flags would make. Each file is read, matched to a request p holds,
// built again from the document and contract now, by criterion, content
// hash, item hash, prompt hash and run, and passed to judge.Validate with the
// pin, as a response from the exec judge is. A file that does not match is
// refused: it stores nothing, writes no event and leaves the other files as
// they are. Only the criteria answered are printed. The exit code is that of
// a run, and 2 when any file was refused.
//
// See docs/architecture.md#the-file-transport.
func (r *gradeRun) accept(ctx context.Context, p *gradePlan, files []string) int {
	resps := fileJudge{}
	from := map[fileKey]string{}
	refused := false
	refuse := func(f string, err error) {
		fmt.Fprintf(r.env.Stderr, "cairn grade: %s: refused, nothing stored: %s\n", printable(f), printable(err.Error()))
		refused = true
	}
	for _, f := range files {
		req, resp, err := r.readResponse(p, f)
		k := fileKey{req.Criterion.ID, req.Run}
		if err == nil && from[k] != "" {
			// Two files answer one request: the first that passes the checks
			// is kept, so a bad file given first cannot keep a good one out.
			_, oldErr := judge.Validate(req, resps[k], r.pin)
			if _, newErr := judge.Validate(req, resp, r.pin); oldErr != nil && newErr == nil {
				refuse(from[k], fmt.Errorf("run %d of %s is answered by %s, which passes the checks; this one does not: %w", k.run, k.criterion, printable(f), oldErr))
				from[k], resps[k] = f, resp
				continue
			}
			err = fmt.Errorf("run %d of %s is answered by %s already", k.run, k.criterion, printable(from[k]))
		}
		if err != nil {
			refuse(f, err)
			continue
		}
		from[k], resps[k] = f, resp
	}
	// Only the requests a file answers are asked; a criterion none answers
	// is left out of the report.
	var calls []gradeCall
	for _, c := range p.calls {
		var reqs []judge.Request
		for _, req := range c.reqs {
			if _, ok := resps[fileKey{req.Criterion.ID, req.Run}]; ok {
				reqs = append(reqs, req)
			}
		}
		if len(reqs) > 0 {
			c.reqs = reqs
			calls = append(calls, c)
		}
	}
	if len(calls) == 0 {
		fmt.Fprintln(r.env.Stderr, "cairn grade: no response file was accepted; nothing stored")
		return ExitUsage
	}
	p.calls = calls
	r.judge = resps
	code := r.gradeDoc(ctx, p)
	if refused {
		code = ExitUsage
	}
	return code
}

// readResponse reads the response file f and matches it to a request of p,
// which it returns with the response. It never follows a symbolic link at f,
// reads no device or pipe, opens a file inside the repository through an
// os.Root so no link in its path leads out, and reads at most what the exec
// transport reads from a command.
func (r *gradeRun) readResponse(p *gradePlan, f string) (judge.Request, judge.Response, error) {
	abs := f
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(r.env.Dir, abs)
	}
	abs = filepath.Clean(abs)
	fi, err := os.Lstat(abs)
	if err != nil {
		return judge.Request{}, judge.Response{}, errors.New("cannot be read")
	}
	if !fi.Mode().IsRegular() {
		return judge.Request{}, judge.Response{}, errors.New("is not a regular file: a symbolic link, a directory, a device or a pipe is not read")
	}
	var file *os.File
	if rel, ok := inside(r.ws.root, abs); ok {
		file, err = os.OpenInRoot(r.ws.root, filepath.FromSlash(rel))
	} else {
		file, err = os.Open(abs)
	}
	if err != nil {
		return judge.Request{}, judge.Response{}, errors.New("cannot be opened")
	}
	defer file.Close()
	// Checked again on what was opened, in case the name changed since.
	if fi, err := file.Stat(); err != nil || !fi.Mode().IsRegular() {
		return judge.Request{}, judge.Response{}, errors.New("is not a regular file")
	}
	raw, err := io.ReadAll(io.LimitReader(file, execjudge.MaxResponse+1))
	switch {
	case err != nil:
		return judge.Request{}, judge.Response{}, errors.New("cannot be read")
	case len(raw) > execjudge.MaxResponse:
		return judge.Request{}, judge.Response{}, fmt.Errorf("is larger than %d bytes", execjudge.MaxResponse)
	}
	resp, echo, err := judge.DecodeResponseFile(raw)
	if err != nil {
		return judge.Request{}, judge.Response{}, err
	}
	resp.Transport = judge.TransportFile
	req, err := r.match(p, resp, echo)
	return req, resp, err
}

// match finds the request of p that resp answers, or says why none does:
// the criterion is not one of the contract or not asked by this run, or the
// document, the criterion or the prompt changed since the request was
// written, or the run was not asked.
func (r *gradeRun) match(p *gradePlan, resp judge.Response, echo judge.FileEcho) (judge.Request, error) {
	id := resp.Criterion
	for _, c := range p.calls {
		if c.item.ID != id {
			continue
		}
		switch {
		case c.beaten:
			return judge.Request{}, fmt.Errorf("%s does not apply to the document, so no request was written for it; an override for the content now decides it", id)
		case c.skipped:
			return judge.Request{}, fmt.Errorf("an override for the content now decides %s: give --fresh to accept a run anyway", id)
		case c.absent:
			return judge.Request{}, fmt.Errorf("%s: %s", id, c.absentNote())
		case c.na != "":
			return judge.Request{}, fmt.Errorf("%s does not apply to the document, so no request was written for it (%s)", id, c.na)
		case len(c.reqs) == 0:
			return judge.Request{}, fmt.Errorf("%s has the runs asked for the content now; give --runs or --fresh as the request was written with", id)
		}
		req := c.reqs[0]
		switch {
		case resp.ContentHash != req.Doc.ContentHash:
			return judge.Request{}, fmt.Errorf("content hash %s, but the document is now %s: it changed since the request; write the requests again", clipped(resp.ContentHash), req.Doc.ContentHash)
		case echo.ItemHash != req.Criterion.ItemHash:
			return judge.Request{}, fmt.Errorf("item hash %s, but %s is now %s: the criterion changed since the request; write the requests again", clipped(echo.ItemHash), id, req.Criterion.ItemHash)
		case echo.PromptHash != req.PromptHash:
			return judge.Request{}, fmt.Errorf("prompt hash %s, but the prompt is now %s; write the requests again", clipped(echo.PromptHash), req.PromptHash)
		}
		var asked []string
		for _, q := range c.reqs {
			if q.Run == echo.Run {
				return q, nil
			}
			asked = append(asked, strconv.Itoa(q.Run))
		}
		return judge.Request{}, fmt.Errorf("run %d of %s was not asked; this run asks %s: give --runs or --fresh as the request was written with", echo.Run, id, strings.Join(asked, ", "))
	}
	if slices.Contains(criterionIDs(r.ws, p.doc), id) {
		return judge.Request{}, fmt.Errorf("criterion %s is not asked by this run: give --criterion or --bar as the request was written with", id)
	}
	return judge.Request{}, fmt.Errorf("criterion %s is not a criterion of the contract of %s", clipped(id), p.doc.Type)
}

// clipped quotes text read from a file for a message: escaped, and cut at 80
// characters, which holds a whole hash.
func clipped(s string) string {
	if r := []rune(s); len(r) > 80 {
		return strconv.Quote(string(r[:80])) + "…"
	}
	return strconv.Quote(s)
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
