package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/rfizzle/cairn/internal/calibration"
	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/corpus"
	"github.com/rfizzle/cairn/internal/finding"
	"github.com/rfizzle/cairn/internal/model"
	"github.com/rfizzle/cairn/internal/pack"
	"github.com/rfizzle/cairn/internal/rule"
)

// Severities and stages of a problem. The stage is the part of .cairn/ the
// problem was found in.
const (
	severityError   = "error"
	severityWarning = "warning"

	stageModel    = "model"
	stagePack     = "pack"
	stageContract = "contract"
	stageRule     = "rule"
	stageLibrary  = "library"

	stageCalibration = "calibration"
)

// problem is one thing wrong, or doubtful, in .cairn/. Its JSON keys are
// stable: an agent reads them in a loop.
type problem struct {
	Severity string `json:"severity"`
	Stage    string `json:"stage"`
	File     string `json:"file"`
	Line     int    `json:"line"` // 0 when the line is not known
	Key      string `json:"key"`
	Message  string `json:"message"`
}

// text is the problem as a line: file:line: key: message, the same text the
// loaders give their own errors.
func (p problem) text() string {
	var b strings.Builder
	if p.Severity == severityWarning {
		b.WriteString("warning: ")
	}
	b.WriteString(p.File)
	if p.Line > 0 {
		fmt.Fprintf(&b, ":%d", p.Line)
	}
	if p.File != "" {
		b.WriteString(": ")
	}
	if p.Key != "" {
		b.WriteString(p.Key)
		b.WriteString(": ")
	}
	b.WriteString(p.Message)
	return b.String()
}

// validation is the outcome of validating one tree: every problem, sorted,
// and the stages that could not run because an earlier one failed.
type validation struct {
	Problems []problem
	Skipped  []string // stage names: contract, rule

	// What the stages built, for the checks that follow them. Set only when
	// the stage that builds it was clean.
	model     model.Model
	packs     []pack.Pack
	contracts contract.Set
	rules     *rule.Set
	complete  bool // every stage ran and was clean
}

func (v validation) count(severity string) int {
	n := 0
	for _, p := range v.Problems {
		if p.Severity == severity {
			n++
		}
	}
	return n
}

// validateTree checks the whole of .cairn/ in fsys: the model, every pack the
// model lists, then, when those are clean, the contracts and the rules. It
// reads no document and runs no git, so a test can call it on any fs.FS. root
// is where exec rules run; they are not run here.
//
// See docs/architecture.md#10-agent-surface.
func validateTree(fsys fs.FS, root string) validation {
	var v validation

	// A directory with no model file is not a valid configuration. The other
	// commands run on the defaults there; validate exists to say the file an
	// author meant to write is absent.
	if _, err := fs.Stat(fsys, model.File); errors.Is(err, fs.ErrNotExist) {
		v.Problems = []problem{{Severity: severityError, Stage: stageModel, File: model.File,
			Message: "the file does not exist; there is no configuration to validate here"}}
		v.Skipped = []string{stageContract, stageRule}
		v.finish()
		return v
	}

	// Stage 1: the model. A partial model on error still names the packs.
	m, err := model.Load(fsys)
	modelErrs := diagnose(stageModel, err)
	if err == nil {
		if err := checkMinVersion(m.Cairn.MinVersion, binaryVersion(), io.Discard); err != nil {
			msg := strings.TrimPrefix(err.Error(), model.File+": cairn.min_version: ")
			modelErrs = append(modelErrs, problem{Severity: severityError, Stage: stageModel,
				File: model.File, Key: "cairn.min_version", Message: msg})
		}
	}
	v.Problems = append(v.Problems, modelErrs...)

	// Stage 1b: every pack, so one bad pack does not hide another.
	packs, layers, packErrs := loadPacks(fsys, m, false)
	for _, e := range packErrs {
		v.Problems = append(v.Problems, diagnose(stagePack, e)...)
	}
	if len(modelErrs) == 0 {
		v.Problems = append(v.Problems, unlistedPacks(fsys, m)...)
	}

	// Stage 2: contracts need a clean model and every pack loaded.
	if len(modelErrs) > 0 || len(packErrs) > 0 {
		v.Skipped = []string{stageContract, stageRule}
		v.finish()
		return v
	}
	set, err := contract.Load(fsys, m, layers)
	if err != nil {
		v.Problems = append(v.Problems, diagnose(stageContract, err)...)
		v.Skipped = []string{stageRule}
		v.finish()
		return v
	}

	// Stage 2b: calibration files need the contracts, for their criteria.
	v.Problems = append(v.Problems, calibrationProblems(fsys, set)...)

	// Stage 3: rules need clean contracts.
	rules, err := rule.Prepare(set, m, rule.Options{Root: root})
	if err != nil {
		v.Problems = append(v.Problems, diagnose(stageRule, err)...)
		v.finish()
		return v
	}
	v.model, v.packs, v.contracts, v.rules, v.complete = m, packs, set, rules, true
	v.Problems = append(v.Problems, unusedBars(m, set, rules)...)
	v.Problems = append(v.Problems, targetsWithoutContract(m, set, rules)...)
	v.finish()
	return v
}

// finish sorts the problems by file and line; errors come before warnings at
// the same place.
func (v *validation) finish() {
	if v.Problems == nil {
		v.Problems = []problem{}
	}
	if v.Skipped == nil {
		v.Skipped = []string{}
	}
	sort.SliceStable(v.Problems, func(i, j int) bool {
		a, b := v.Problems[i], v.Problems[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Severity == severityError && b.Severity != severityError
	})
}

// diagnose turns the error of a loader into one problem per *Error it joins.
// An error of another kind, such as a file that cannot be read, becomes a
// problem with the message alone.
func diagnose(stage string, err error) []problem {
	if err == nil {
		return nil
	}
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		var out []problem
		for _, e := range j.Unwrap() {
			out = append(out, diagnose(stage, e)...)
		}
		return out
	}
	p := problem{Severity: severityError, Stage: stage}
	var me *model.Error
	var pe *pack.Error
	var ce *contract.Error
	var cal *calibration.Error
	switch {
	case errors.As(err, &cal):
		p.File, p.Line, p.Key, p.Message = cal.File, cal.Line, cal.Key, cal.Msg
	case errors.As(err, &me):
		p.File, p.Line, p.Key, p.Message = me.File, me.Line, me.Key, me.Msg
	case errors.As(err, &pe):
		p.File, p.Line, p.Key, p.Message = pe.File, pe.Line, pe.Key, pe.Msg
	case errors.As(err, &ce):
		p.File, p.Line, p.Key, p.Message = ce.File, ce.Line, ce.Key, ce.Msg
	default:
		p.Message = err.Error()
	}
	return []problem{p}
}

// warning builds a warning problem. The code names the warning and leads the
// message, so a reader can tell which check spoke.
func warning(stage, code, file, key, format string, args ...any) problem {
	return problem{Severity: severityWarning, Stage: stage, File: file, Key: key,
		Message: code + ": " + fmt.Sprintf(format, args...)}
}

// calibrationProblems checks each labelled set under calibration.Dir: the
// file must name a type, parse, and give each example a criterion of that
// type's contract. An example whose path does not exist is a warning: the
// document may be on another branch, and calibrate lists it as stale.
func calibrationProblems(fsys fs.FS, set contract.Set) []problem {
	var out []problem
	for _, typ := range calibration.Types(fsys) {
		file := calibration.File(typ)
		if !slices.Contains(set.Types(), typ) {
			out = append(out, problem{Severity: severityError, Stage: stageCalibration, File: file,
				Message: fmt.Sprintf("%q is not a type of %s, so the file is never read", typ, model.File)})
			continue
		}
		cs, _, err := calibration.Load(fsys, typ)
		out = append(out, diagnose(stageCalibration, err)...)
		var ids []string
		for _, it := range set.For(typ).Of(contract.KindCriterion) {
			ids = append(ids, it.ID)
		}
		for _, ex := range cs.Examples {
			if !slices.Contains(ids, ex.Criterion) {
				out = append(out, problem{Severity: severityError, Stage: stageCalibration, File: file, Line: ex.Line, Key: "example.criterion",
					Message: fmt.Sprintf("%q is not a criterion of the contract of type %q", ex.Criterion, typ)})
			}
			if ex.Path == "" {
				continue
			}
			if _, err := fs.Stat(fsys, ex.Path); err != nil {
				w := warning(stageCalibration, "calibration-path-missing", file, "example.path",
					"%s does not exist, so cairn calibrate lists the example as stale", ex.Path)
				w.Line = ex.Line
				out = append(out, w)
			}
		}
	}
	return out
}

// unlistedPacks warns of a folder under .cairn/packs/ the model does not list:
// it is never read, so nothing in it can take effect.
func unlistedPacks(fsys fs.FS, m model.Model) []problem {
	entries, err := fs.ReadDir(fsys, pack.Dir)
	if err != nil {
		return nil
	}
	listed := map[string]bool{}
	for _, n := range m.Corpus.Packs {
		listed[n] = true
	}
	var out []problem
	for _, e := range entries {
		if e.IsDir() && !listed[e.Name()] {
			out = append(out, warning(stagePack, "pack-unlisted", pack.Dir+"/"+e.Name(), "",
				"the folder is not in corpus.packs, so it is never read"))
		}
	}
	return out
}

// unusedBars warns of a bar no rule, section, header, metadata rule or
// criterion sits at: a bar nothing can fail is not a bar.
func unusedBars(m model.Model, set contract.Set, rules *rule.Set) []problem {
	used := map[string]bool{}
	for _, name := range set.Types() {
		for _, it := range set.For(name).Items {
			used[it.Bar] = true
		}
		for _, p := range rules.Rules(name) {
			used[p.Item.Bar] = true
		}
	}
	var out []problem
	for _, b := range m.Bars {
		if !used[b.Name] {
			out = append(out, warning(stageRule, "bar-unused", model.File, "bars."+b.Name,
				"no rule, section, header, metadata rule or criterion is at bar %q, so nothing can fail it", b.Name))
		}
	}
	return out
}

// targetsWithoutContract warns of a type whose target bar has no contract item
// of that type at it: the type aims at a bar nothing measures. It is a warning
// because some types are not measured; a target never blocks anything.
//
// See docs/architecture.md#library-shape-target-and-require.
func targetsWithoutContract(m model.Model, set contract.Set, rules *rule.Set) []problem {
	var out []problem
	for _, t := range m.Types {
		if t.Target == "" {
			continue
		}
		found := false
		for _, it := range set.For(t.Name).Items {
			found = found || it.Bar == t.Target
		}
		for _, p := range rules.Rules(t.Name) {
			found = found || p.Item.Bar == t.Target
		}
		if !found {
			out = append(out, warning(stageLibrary, "target-without-contract", model.File, "types."+t.Name+".target",
				"type %q aims for bar %q, but no rule, section, header, metadata rule or criterion of the type is at that bar", t.Name, t.Target))
		}
	}
	return out
}

// documentWarnings warns of what the documents say about the model: a type no
// document has and documents that fall back to the fallback type. It runs
// only on a tree whose every stage was clean, and is silent in a tree with no
// document so the first configuration is written without noise.
func documentWarnings(ctx context.Context, root string, fsys fs.FS, v validation) ([]problem, error) {
	if !v.complete {
		return nil, nil
	}
	cfg := corpus.Config{FS: fsys, Model: v.model, Packs: v.packs, Contracts: v.contracts}
	c, err := corpus.Open(ctx, root, nil, cfg)
	if err != nil {
		return nil, err
	}
	docs := c.Index.Documents()
	if len(docs) == 0 {
		return nil, nil
	}
	have := map[string]int{}
	for _, d := range docs {
		have[d.Type]++
	}
	var out []problem
	for _, t := range v.model.Types {
		if have[t.Name] == 0 {
			out = append(out, warning(stageLibrary, "type-matches-nothing", model.File, "types."+t.Name,
				"no document has type %q (an earlier type may match first)", t.Name))
		}
	}
	if n := have[contract.FallbackType]; n > 0 {
		out = append(out, warning(stageLibrary, "fallback-documents", model.File, "types",
			"%s match no type and are checked as the fallback type %q", plural(n, "document"), contract.FallbackType))
	}
	return out, nil
}

// stageNouns maps a skipped stage to the noun the summary line uses.
var stageNouns = map[string]string{stageContract: "contracts", stageRule: "rules"}

// summary is the last line of the text output: the counts and what was not
// checked.
func (v validation) summary() string {
	e, w := v.count(severityError), v.count(severityWarning)
	s := fmt.Sprintf("cairn validate: %s, %s", plural(e, "error"), plural(w, "warning"))
	if len(v.Skipped) > 0 {
		nouns := make([]string, len(v.Skipped))
		for i, st := range v.Skipped {
			nouns[i] = stageNouns[st]
		}
		s += "; " + strings.Join(nouns, " and ") + " not checked (fix the errors above, then run again)"
	}
	return s
}

// runValidate is `cairn validate [dir] [--format text|json]`: it checks the
// whole of .cairn/ and reports every problem it can find. It needs no
// document and no bar, reads nothing outside .cairn/ but the documents the
// two document warnings look at, and writes nothing. Exit 0 when there is no
// error, warnings allowed; 2 when there is one.
//
// See docs/architecture.md#10-agent-surface.
func runValidate(args []string, env Env) int {
	fl := flag.NewFlagSet("validate", flag.ContinueOnError)
	fl.SetOutput(env.Stderr)
	format := fl.String("format", finding.FormatText, "output `format`: text or json")
	fl.Usage = func() {
		fmt.Fprintln(env.Stderr, "usage: cairn validate [dir] [--format text|json]")
		fl.PrintDefaults()
	}
	paths, err := parseArgs(fl, args)
	if err != nil {
		return ExitUsage
	}
	if *format != finding.FormatText && *format != finding.FormatJSON {
		fmt.Fprintf(env.Stderr, "cairn validate: --format %q: use text or json\n", *format)
		return ExitUsage
	}
	if len(paths) > 1 {
		fl.Usage()
		return ExitUsage
	}

	ctx := context.Background()
	var root string
	if len(paths) == 1 {
		// A named directory is the root as it stands: no git lookup, so a
		// draft in a scratch folder can be validated.
		root = paths[0]
		if !filepath.IsAbs(root) {
			root = filepath.Join(env.Dir, root)
		}
		if st, err := os.Stat(root); err != nil || !st.IsDir() {
			return configError(env, "validate", fmt.Errorf("%s is not a directory", paths[0]))
		}
	} else if root, _, err = repoRoot(ctx, env); err != nil {
		return configError(env, "validate", err)
	}

	fsys := os.DirFS(root)
	v := validateTree(fsys, root)
	extra, err := documentWarnings(ctx, root, fsys, v)
	if err != nil {
		extra = []problem{warning(stageLibrary, "documents-not-read", "", "", "the documents could not be read: %v", err)}
	}
	if len(extra) > 0 {
		v.Problems = append(v.Problems, extra...)
		v.finish()
	}

	if *format == finding.FormatJSON {
		out := struct {
			Valid    bool      `json:"valid"`
			Problems []problem `json:"problems"`
			Skipped  []string  `json:"skipped"`
		}{v.count(severityError) == 0, v.Problems, v.Skipped}
		b, err := json.MarshalIndent(out, "", "  ")
		if err != nil {
			return configError(env, "validate", err)
		}
		fmt.Fprintf(env.Stdout, "%s\n", b)
	} else {
		for _, p := range v.Problems {
			fmt.Fprintln(env.Stdout, p.text())
		}
		fmt.Fprintln(env.Stdout, v.summary())
	}
	if v.count(severityError) > 0 {
		return ExitUsage
	}
	return ExitOK
}
