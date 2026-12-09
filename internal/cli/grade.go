package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/rfizzle/cairn/internal/bar"
	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/corpus"
	"github.com/rfizzle/cairn/internal/hash"
	"github.com/rfizzle/cairn/internal/state"
)

// maxReason is the length, in characters, of the reason a state file keeps:
// one line, cut there. The whole reason is printed.
const maxReason = 300

// overrideNone is the verdict of --override that removes an override.
const overrideNone = "none"

// gradeArgs are the parsed flags of grade.
type gradeArgs struct {
	override, reason, by string
}

// runGrade is `cairn grade <path> --override <criterion>=<pass|fail|unknown|none>
// --reason WHY [--by NAME]`: it records, or removes, a named verdict for one
// criterion of the document's content now, with a history event, and prints
// the calibration example to paste. Grading by a judge is not built: without
// --override the command refuses. It never calls a judge.
//
// See docs/architecture.md#unknown-flips-overrides-and-bias.
func runGrade(args []string, env Env) int {
	fs := flag.NewFlagSet("grade", flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	var g gradeArgs
	fs.StringVar(&g.override, "override", "", "record a named verdict for one criterion of the content now: `criterion=verdict`, the verdict pass, fail, unknown, or none to remove it")
	fs.StringVar(&g.reason, "reason", "", "why: required with --override")
	fs.StringVar(&g.by, "by", "", "the `name` to record (default: the git user name)")
	paths, err := parseArgs(fs, args)
	if err != nil {
		return ExitUsage
	}
	if g.override == "" {
		// The judge transports are the seam left here.
		fmt.Fprintln(env.Stderr, "cairn grade: grading by a judge is not built yet; record a named verdict with --override <criterion>=<pass|fail|unknown|none> --reason WHY")
		return ExitUsage
	}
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
	st, err := loadState(ws.root, p)
	if err != nil {
		fmt.Fprintln(env.Stderr, "cairn grade:", err)
		return ExitUsage
	}
	date := env.Now().Format("2006-01-02")
	// The state of a document with none is the one of the path it moved from.
	// See docs/architecture.md#identity.
	from := ""
	if mv, ok := moves[p]; ok && st == nil {
		if st, err = loadState(ws.root, mv.From); err != nil {
			fmt.Fprintln(env.Stderr, "cairn grade:", err)
			return ExitUsage
		}
		st.History = append(st.History, state.Event{Date: date, Event: state.EventMove, By: g.by, Reason: mv.From})
		from = mv.From
	}
	reason := strings.Join(strings.Fields(g.reason), " ")
	st, err = override(st, d.ContentHash, id, verdict, g.by, storedReason(reason), date)
	if err != nil {
		fmt.Fprintf(env.Stderr, "cairn grade: %s: %v\n", p, err)
		return ExitUsage
	}
	if from != "" {
		err = state.Relocate(ws.root, from, p, st)
	} else {
		err = state.Save(ws.root, p, st)
	}
	if err != nil {
		fmt.Fprintln(env.Stderr, "cairn grade:", err)
		return ExitUsage
	}
	if err := writeOverride(env.Stdout, d, id, verdict, g.by, reason, date); err != nil {
		fmt.Fprintln(env.Stderr, "cairn grade:", err)
		return ExitUsage
	}
	return ExitOK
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
	var ids []string
	for _, it := range ws.items(d) {
		if it.Kind != contract.KindCriterion {
			continue
		}
		if it.ID == id {
			return ""
		}
		ids = append(ids, it.ID)
	}
	if len(ids) == 0 {
		return fmt.Sprintf("%q is not a criterion of the contract of %s, which has none", id, d.Type)
	}
	return fmt.Sprintf("%q is not a criterion of the contract of %s: %s", id, d.Type, strings.Join(ids, ", "))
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

// storedReason is the reason as a state file keeps it: one line, at most
// maxReason characters.
func storedReason(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxReason {
		s = string(r[:maxReason])
	}
	return s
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
