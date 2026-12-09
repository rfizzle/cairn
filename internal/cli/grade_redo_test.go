package cli

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/bar"
	"github.com/rfizzle/cairn/internal/state"
)

// eventsOf lists doc's history as "event criterion replaced".
func eventsOf(t *testing.T, root, doc string) []string {
	t.Helper()
	st, err := state.Load(root, doc)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range st.History {
		out = append(out, strings.TrimSpace(e.Event+" "+e.Criterion+" "+e.Replaced))
	}
	return out
}

// A stored unknown run graded --redo ends as one pass, numbered after it,
// with a redo event that names what it replaced before the grade event.
func TestGradeRedoReplacesTheStoredRuns(t *testing.T) {
	root := handbook(t, true)
	calls := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, "byrun", calls, "unknown,pass")
	args := []string{codeReview, "--criterion", "single-purpose"}
	if code, out, errOut := grade(t, root, nil, args...); code != ExitFail {
		t.Fatalf("first run: exit %d\n%s%s", code, out, errOut)
	}
	code, out, errOut := grade(t, root, nil, append(args, "--redo")...)
	if code != ExitOK {
		t.Fatalf("redo: exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "grade/redo-run.txt", []byte(out))
	golden(t, "grade/redo.state.json", readState(t, root, codeReview))
	if got := storedRunKeys(t, root, "single-purpose"); got != "2" {
		t.Errorf("stored runs %q, want only run 2", got)
	}
	if got := runsOf(t, calls, "single-purpose"); got != "1,2" {
		t.Errorf("asked runs %q, want 1,2", got)
	}
	if got, want := eventsOf(t, root, codeReview), []string{"grade single-purpose", "redo single-purpose unknown", "grade single-purpose"}; !slices.Equal(got, want) {
		t.Errorf("history %q, want %q", got, want)
	}
	st, err := state.Load(root, codeReview)
	if err != nil {
		t.Fatal(err)
	}
	// The redo's grade event carries the usage of its new run.
	if e := st.History[2]; e.Judge != "fake-judge@1" || e.PromptTokens != 1000 || e.CostUSD != "0.0025" {
		t.Errorf("grade event %+v", e)
	}
	if e := st.History[1]; e.By != "Platform Team" || e.Judge != "fake-judge@1" || e.Reason != "" {
		t.Errorf("redo event %+v", e)
	}
	// check reads the pass alone.
	if code, out, _ := run(t, root, "check", codeReview, "--bar", "structure"); code == ExitUsage || strings.Contains(out, "single-purpose   graded") {
		t.Errorf("check after redo: exit %d\n%s", code, out)
	}

	// --runs 2 asks two new runs, numbered on; a reason is recorded.
	code, out, _ = grade(t, root, nil, append(args, "--redo", "--runs", "2", "--reason", "the rule changed")...)
	if code == ExitUsage || !strings.Contains(out, "replacing 1 stored run of 1 criterion") || !strings.Contains(out, "note:   replaced 1 run (pass)") {
		t.Errorf("--runs 2: exit %d\n%s", code, out)
	}
	if got := storedRunKeys(t, root, "single-purpose"); got != "3,4" {
		t.Errorf("stored runs %q, want 3,4", got)
	}
	if st, _ := state.Load(root, codeReview); st.History[3].Reason != "the rule changed" || st.History[3].Event != state.EventRedo {
		t.Errorf("redo event %+v", st.History[3])
	}
}

// A dry run says what would be replaced and runs nothing.
func TestGradeRedoDryRun(t *testing.T) {
	root := handbook(t, true)
	calls := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, "byrun", calls, "fail,unknown")
	args := []string{codeReview, "--criterion", "single-purpose"}
	grade(t, root, nil, append(args, "--runs", "2")...)
	before := readState(t, root, codeReview)
	code, out, errOut := grade(t, root, nil, append(args, "--redo", "--dry-run")...)
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "grade/redo-dry-run.txt", []byte(out))
	if !strings.Contains(out, "redo     single-purpose   replaces 2 runs (fail, unknown); whole document") || !strings.Contains(out, ", run 3\n") {
		t.Errorf("dry run:\n%s", out)
	}
	if got := runsOf(t, calls, "single-purpose"); got != "1,2" || string(readState(t, root, codeReview)) != string(before) {
		t.Errorf("a dry run asked %q or wrote the state", got)
	}
}

// A rejected run leaves the runs stored as they were: nothing is discarded,
// and no run of the criterion is stored, unless every new run is.
func TestGradeRedoRejectedLeavesTheRunsStored(t *testing.T) {
	for name, c := range map[string]struct {
		verdicts string
		runs     string
	}{
		"its one run":      {"unknown,bad", "1"},
		"one run of two":   {"unknown,pass,bad", "2"},
		"the first of two": {"unknown,bad,pass", "2"},
	} {
		t.Run(name, func(t *testing.T) {
			root := handbook(t, true)
			calls := filepath.Join(t.TempDir(), "calls")
			withJudge(t, root, nil, "byrun", calls, c.verdicts)
			args := []string{codeReview, "--criterion", "single-purpose"}
			grade(t, root, nil, args...)
			before := readState(t, root, codeReview)
			code, out, errOut := grade(t, root, nil, append(args, "--redo", "--runs", c.runs)...)
			if code != ExitUsage || !strings.Contains(errOut, "judge response rejected") {
				t.Fatalf("exit %d\n%s%s", code, out, errOut)
			}
			if string(readState(t, root, codeReview)) != string(before) {
				t.Errorf("a rejected redo wrote the state:\n%s", readState(t, root, codeReview))
			}
			if !strings.Contains(out, "note:   a run was rejected, so nothing was replaced or stored: the runs stored stand") ||
				!strings.Contains(out, "UNKNOWN  single-purpose") {
				t.Errorf("output:\n%s", out)
			}
			if name == "its one run" {
				golden(t, "grade/redo-rejected.txt", []byte(out))
			}
		})
	}
}

// A redo whose new runs --budget cuts short discards nothing either.
func TestGradeRedoCutShortByTheBudgetLeavesTheRunsStored(t *testing.T) {
	root := handbook(t, true)
	calls := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, "byrun", calls, "unknown,pass,pass")
	args := []string{codeReview, "--criterion", "single-purpose"}
	grade(t, root, nil, args...)
	before := readState(t, root, codeReview)
	// Each call reports $0.0025, so the budget is reached after the first.
	code, out, errOut := grade(t, root, nil, append(args, "--redo", "--runs", "2", "--budget", "0.0025")...)
	if code != ExitFail {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	if string(readState(t, root, codeReview)) != string(before) {
		t.Errorf("a redo cut short wrote the state:\n%s", readState(t, root, codeReview))
	}
	for _, want := range []string{"note:   1 run not asked: budget reached", "note:   not every new run was asked, so nothing was replaced or stored: the runs stored stand"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

// An overridden criterion and one that does not apply are not asked, and the
// line says why; a criterion with nothing stored is asked with no redo event.
func TestGradeRedoAsksNothingForAnOverrideOrNA(t *testing.T) {
	root := naRoot(t)
	calls := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, "byrun", calls, "pass")
	if code, out, errOut := grade(t, root, nil, codeReview, "--override", "reusable=pass", "--reason", "reviewed"); code != ExitOK {
		t.Fatalf("override: exit %d\n%s%s", code, out, errOut)
	}
	code, out, errOut := grade(t, root, nil, codeReview, "--redo", "--criterion", "reusable", "--criterion", "citation-form", "--criterion", "single-purpose")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	for _, want := range []string{
		"replacing 0 stored runs of 0 criteria\n",
		"skip     reusable   overridden by Platform Team: --redo replaces no runs while an override for the content decides\n",
		"n/a      citation-form   " + citationWhy + "; --redo asks nothing for it\n",
		"pass     single-purpose\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if got := runsOf(t, calls, "reusable") + runsOf(t, calls, "citation-form"); got != "" {
		t.Errorf("asked %q", got)
	}
	if got := eventsOf(t, root, codeReview); slices.Contains(got, "redo single-purpose") {
		t.Errorf("a redo of nothing wrote a redo event: %q", got)
	}
}

func TestGradeRedoUsageErrors(t *testing.T) {
	root := handbook(t, true)
	withJudge(t, root, nil, "pass", purposeQuote)
	sp := []string{"--criterion", "single-purpose"}
	cases := []struct {
		args []string
		want string
	}{
		{[]string{codeReview, "--redo"}, "--redo replaces the runs of the criteria named: give --criterion"},
		{append([]string{codeReview, "--redo", "--fresh"}, sp...), "--redo replaces the stored runs and --fresh adds one beside them: give one of them"},
		{append([]string{codeReview, "--redo", "--request", t.TempDir()}, sp...), "--redo replaces runs through the exec judge; it takes no --request or --accept"},
		{[]string{codeReview, "response.json", "--redo", "--accept", "--criterion", "single-purpose"}, "--redo replaces runs through the exec judge; it takes no --request or --accept"},
		{[]string{codeReview, "--override", "single-purpose=pass", "--reason", "r", "--redo"}, "--override runs no judge; it takes no --redo"},
		{append([]string{codeReview, "--reason", "r"}, sp...), "--reason goes with --override"},
	}
	for _, c := range cases {
		code, out, errOut := grade(t, root, nil, c.args...)
		if code != ExitUsage || !strings.Contains(errOut, c.want) || out != "" {
			t.Errorf("%v: exit %d, stdout %q, stderr %q, want %q", c.args, code, out, errOut, c.want)
		}
	}
	// It needs the pin, as --fresh does.
	b := readFile(t, filepath.Join(root, ".cairn", "cairn.toml"))
	if err := write(root, ".cairn/cairn.toml", strings.Replace(b, "model = \"fake-judge@1\"\n", "", 1)); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := grade(t, root, nil, append([]string{codeReview, "--redo", "--dry-run"}, sp...)...); code != ExitUsage || !strings.Contains(errOut, "--redo needs judge.exec.model") {
		t.Errorf("unpinned: exit %d\n%s", code, errOut)
	}
	noState(t, root, codeReview)
}

// dropEvent removes the last history entry of doc's state of kind: the hand
// edit that leaves a record without that event.
func (c *ciRepo) dropEvent(doc, kind string) {
	c.t.Helper()
	st, err := state.Load(c.root, doc)
	if err != nil {
		c.t.Fatal(err)
	}
	for i := len(st.History) - 1; i >= 0; i-- {
		if st.History[i].Event == kind {
			st.History = slices.Delete(st.History, i, i+1)
			break
		}
	}
	if err := state.Save(c.root, doc, st); err != nil {
		c.t.Fatal(err)
	}
}

// redoRepo is a ci repository whose Testing has single-purpose stored as
// unknown at the base, then graded --redo to a pass in the change.
func redoRepo(t *testing.T) *ciRepo {
	t.Helper()
	c := newCIRepo(t)
	withJudge(t, c.root, nil, "text", filepath.Join(t.TempDir(), "calls"), testingQuote+"=unknown,pass")
	c.cairn("attest", testing_, "--bar", "structure")
	if code, out, errOut := run(t, c.root, "grade", testing_, "--criterion", "single-purpose"); code != ExitFail {
		t.Fatalf("grade: exit %d\n%s%s", code, out, errOut)
	}
	c.commit()
	c.cairn("grade", testing_, "--criterion", "single-purpose", "--redo")
	return c
}

// ci lists a redo with what it replaced and allows it; the same state with
// the redo event deleted, or with a replaced that is not what the change
// removed, blocks as a hand edit.
func TestCIListsARedoAndChecksWhatItReplaced(t *testing.T) {
	c := redoRepo(t)
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitOK,
		"grade-redone   single-purpose: runs replaced by Platform Team on 2026-12-09: unknown; 1 new run by fake-judge@1 in the change   [advisory]   [none]",
		"grade-recorded   single-purpose: pass by fake-judge@1 on 2026-12-09, run 2 (exec)")
	if strings.Contains(out, "[block]") {
		t.Errorf("a recorded redo blocks:\n%s", out)
	}
	golden(t, "ci/grade-redone.txt", []byte(out))

	c = redoRepo(t)
	c.dropEvent(testing_, state.EventRedo)
	code, out, errOut = c.ci(nil)
	wantCode(t, code, out, errOut, ExitFail,
		"grade-unrecorded   run 1 of single-purpose removed while runs of the same prompt and judge remain, with no new redo event: the state file was edited by hand   [block]",
		`fix: restore .cairn/docs/Standards/Testing.md.json from the base, then replace the runs on record: cairn grade "Standards/Testing.md" --criterion single-purpose --redo`)
	golden(t, "ci/grade-redo-unrecorded.txt", []byte(out))

	c = redoRepo(t)
	c.editEvent(testing_, state.EventRedo, func(e *state.Event) { e.Replaced = "unknown, fail" })
	code, out, errOut = c.ci(nil)
	wantCode(t, code, out, errOut, ExitFail,
		"the redo event of single-purpose says it replaced unknown, fail, but the change removed unknown: the state file was edited by hand   [block]")

	c = redoRepo(t)
	c.dropEvent(testing_, state.EventGrade)
	code, out, errOut = c.ci(nil)
	wantCode(t, code, out, errOut, ExitFail, "a redo event of single-purpose with no grade event after it", "[block]")
}

// editEvent changes the last history entry of doc's state of kind.
func (c *ciRepo) editEvent(doc, kind string, edit func(*state.Event)) {
	c.t.Helper()
	st, err := state.Load(c.root, doc)
	if err != nil {
		c.t.Fatal(err)
	}
	for i := len(st.History) - 1; i >= 0; i-- {
		if st.History[i].Event == kind {
			edit(&st.History[i])
			break
		}
	}
	if err := state.Save(c.root, doc, st); err != nil {
		c.t.Fatal(err)
	}
}

// The gap a redo would have widened: a failing run deleted by hand beside a
// legitimate --fresh run blocks, though the fresh run's grade event names the
// criterion.
func TestCIBlocksARunDeletedBesideAFreshRun(t *testing.T) {
	c := newCIRepo(t)
	withJudge(t, c.root, nil, "text", filepath.Join(t.TempDir(), "calls"), testingQuote+"=pass,fail,pass")
	c.cairn("attest", testing_, "--bar", "structure")
	run(t, c.root, "grade", testing_, "--criterion", "single-purpose", "--runs", "2")
	c.commit()
	c.cairn("grade", testing_, "--criterion", "single-purpose", "--fresh")
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitOK, "grade-recorded   single-purpose: pass by fake-judge@1 on 2026-12-09, run 3 (exec)")

	content, items := criteria(t, c.root, testing_)
	st, err := state.Load(c.root, testing_)
	if err != nil {
		t.Fatal(err)
	}
	delete(st.Grades["single-purpose"], content+"/"+items["single-purpose"].Hash+"/"+promptHashOf(t, st, "single-purpose")+"/fake-judge@1/2")
	if len(st.Grades["single-purpose"]) != 2 {
		t.Fatalf("grades %v", st.Grades["single-purpose"])
	}
	if err := state.Save(c.root, testing_, st); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = c.ci(nil)
	wantCode(t, code, out, errOut, ExitFail,
		"grade-unrecorded   run 2 of single-purpose removed while runs of the same prompt and judge remain, with no new redo event: the state file was edited by hand   [block]")
}

// promptHashOf is the prompt hash of id's first stored key.
func promptHashOf(t *testing.T, st *state.Doc, id string) string {
	t.Helper()
	for k := range st.Grades[id] {
		return strings.Split(k, "/")[2]
	}
	t.Fatalf("%s has no grade", id)
	return ""
}

// A judge pin change drops the old judge's runs; its grade event alone still
// records that, as before a redo existed.
func TestCIPassesARegradeUnderANewPin(t *testing.T) {
	c := newCIRepo(t)
	withJudge(t, c.root, nil, "text", filepath.Join(t.TempDir(), "calls"), testingQuote+"=fail")
	c.cairn("attest", testing_, "--bar", "structure")
	run(t, c.root, "grade", testing_, "--criterion", "single-purpose")
	c.commit()
	// The helper now names itself other-judge@1, and the pin follows it.
	b := c.read(".cairn/cairn.toml")
	b = strings.Replace(b, `"--", "text"`, `"--", "impostor"`, 1)
	c.write(".cairn/cairn.toml", strings.Replace(b, `model = "fake-judge@1"`, `model = "other-judge@1"`, 1))
	if code, out, errOut := run(t, c.root, "grade", testing_, "--criterion", "single-purpose", "--uncalibrated"); code == ExitUsage {
		t.Fatalf("grade: exit %d\n%s%s", code, out, errOut)
	}
	st, err := state.Load(c.root, testing_)
	if err != nil {
		t.Fatal(err)
	}
	for k := range st.Grades["single-purpose"] {
		if strings.Contains(k, "fake-judge@1") {
			t.Fatalf("the old judge's run was kept: %s", k)
		}
	}
	// The model file changed too; the state check is what this test is about.
	code, out, errOut := c.ci(nil)
	if code == ExitUsage || strings.Contains(out, bar.RuleGradeUnrecorded) || strings.Contains(out, bar.RuleGradeRedone) {
		t.Errorf("a regrade under a new pin trips the tripwire: exit %d\n%s%s", code, out, errOut)
	}
	// Its quote is not in Testing, so the pass was stored as unknown.
	if !strings.Contains(out, "grade-recorded   single-purpose: unknown by other-judge@1") {
		t.Errorf("output:\n%s", out)
	}
}
