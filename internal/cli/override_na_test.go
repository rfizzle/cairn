package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/bar"
	"github.com/rfizzle/cairn/internal/state"
)

// naOverrideWhy is what every command says of single-purpose after the override.
const naOverrideWhy = "not applicable: overridden by Docs Guild on 2026-12-09: this standard has no single purpose to state"

// overrideNARoot is the handbook with a pass stored for every criterion of
// Code Review but single-purpose, which has no applies_when test, and an n/a
// override of single-purpose.
func overrideNARoot(t *testing.T) string {
	t.Helper()
	root := handbook(t, true)
	storeGrades(t, root, codeReview, reviewQuote, map[string][]string{
		"reusable": {bar.GradePass}, "value-derivation": {bar.GradePass}, "prescriptive-precision": {bar.GradePass},
	})
	code, out, errOut := run(t, root, "grade", codeReview, "--override", "single-purpose=n/a",
		"--reason", "this standard has no single purpose to state", "--by", "Docs Guild")
	if code != ExitOK {
		t.Fatalf("grade --override: exit %d\n%s%s", code, out, errOut)
	}
	return root
}

// An n/a override on any criterion is recorded with its event and no
// calibration example, and every command reads it as not applicable and met.
func TestGradeOverrideNARecordsAndEveryCommandReadsIt(t *testing.T) {
	root := handbook(t, true)
	storeGrades(t, root, codeReview, reviewQuote, map[string][]string{
		"reusable": {bar.GradePass}, "value-derivation": {bar.GradePass}, "prescriptive-precision": {bar.GradePass},
	})
	code, out, errOut := run(t, root, "grade", codeReview, "--override", "single-purpose=n/a",
		"--reason", "this standard has no single purpose to state", "--by", "Docs Guild")
	if code != ExitOK || strings.Contains(out, "[[example]]") {
		t.Fatalf("grade --override: exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "grade/override-na.txt", []byte(out))
	golden(t, "grade/override-na.state.json", readState(t, root, codeReview))
	st, err := state.Load(root, codeReview)
	if err != nil {
		t.Fatal(err)
	}
	content, _ := criteria(t, root, codeReview)
	want := state.Override{Verdict: bar.GradeNA, By: "Docs Guild", Date: "2026-12-09", Note: "this standard has no single purpose to state", ContentHash: content}
	if o := st.Overrides["single-purpose"]; o != want {
		t.Errorf("override = %+v, want %+v", o, want)
	}
	wantEvent := state.Event{Date: "2026-12-09", Event: state.EventOverride, Criterion: "single-purpose", By: "Docs Guild", Reason: "this standard has no single purpose to state"}
	if last := st.History[len(st.History)-1]; last != wantEvent {
		t.Errorf("history ends with %+v, want %+v", last, wantEvent)
	}

	code, out, errOut = run(t, root, "check", codeReview, "--bar", "substance")
	if code != ExitOK || !strings.Contains(out, "  n/a    single-purpose   "+naOverrideWhy+"\n") || !strings.Contains(out, "substance: PASS (1 advisory, 1 not applicable)") {
		t.Errorf("check: exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "grade/override-na-check.txt", []byte(out))

	code, out, errOut = run(t, root, "report", "--format", "json", codeReview)
	if code != ExitOK {
		t.Fatalf("report: exit %d\n%s", code, errOut)
	}
	var rep struct {
		NotApplicable []struct{ ID, Status string } `json:"not_applicable"`
		NotGraded     []struct{ ID string }         `json:"not_graded"`
		Score         struct {
			NotApplicable int `json:"not_applicable"`
		} `json:"score"`
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.NotApplicable) != 1 || rep.NotApplicable[0].ID != "single-purpose" || rep.NotApplicable[0].Status != naOverrideWhy ||
		len(rep.NotGraded) != 0 || rep.Score.NotApplicable != 1 {
		t.Errorf("report: not applicable %+v, not graded %+v, score n/a %d", rep.NotApplicable, rep.NotGraded, rep.Score.NotApplicable)
	}

	// grade asks nothing for it, whatever the flags, and prints the same line.
	calls := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, "count", calls)
	for _, args := range [][]string{{"--dry-run"}, {"--fresh", "--criterion", "single-purpose"}, {"--request", t.TempDir()}} {
		code, out, errOut = grade(t, root, nil, append([]string{codeReview}, args...)...)
		if code == ExitUsage {
			t.Fatalf("grade %v: exit %d\n%s%s", args, code, out, errOut)
		}
		if args[0] != "--request" && !strings.Contains(out, "  n/a      single-purpose   "+naOverrideWhy+"\n") {
			t.Errorf("grade %v lacks the n/a line:\n%s", args, out)
		}
	}
	if _, err := os.Stat(calls); !os.IsNotExist(err) {
		t.Errorf("the judge ran: %v", err)
	}
}

// After an edit the override no longer counts and the criterion is not graded.
func TestGradeOverrideNAIsIgnoredAfterAnEdit(t *testing.T) {
	root := overrideNARoot(t)
	editDoc(t, root, codeReview, "## Exceptions\n", "One more line.\n\n## Exceptions\n")
	code, out, _ := run(t, root, "check", codeReview, "--bar", "substance")
	if code != ExitFail || !strings.Contains(out, "FAIL   single-purpose   not graded") {
		t.Errorf("exit %d:\n%s", code, out)
	}
}

// An override of fail beats a test that says n/a, and grade prints the
// override, not the test's line, even with --fresh.
func TestGradePrintsTheOverrideNotTheTestWhenBothSayNA(t *testing.T) {
	root := citationRoot(t)
	if code, out, errOut := run(t, root, "grade", codeReview, "--override", "citation-form=fail", "--reason", "cited by number"); code != ExitOK {
		t.Fatalf("override: exit %d\n%s%s", code, out, errOut)
	}
	calls := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, "count", calls)
	for _, args := range [][]string{{"--fresh", "--dry-run"}, {"--fresh", "--criterion", "citation-form"}} {
		code, out, _ := grade(t, root, nil, append([]string{codeReview}, args...)...)
		if !strings.Contains(out, "skip     citation-form   overridden by Platform Team: reads fail; the test of the criterion says n/a") || strings.Contains(out, "n/a      citation-form") {
			t.Errorf("grade %v: exit %d\n%s", args, code, out)
		}
		if args[1] == "--criterion" && code != ExitFail {
			t.Errorf("grade %v: exit %d, want the override's fail", args, code)
		}
	}
}

// ci lists an n/a override with its event, and blocks the same one written
// by hand; its removal is listed.
func TestCIListsAnNAOverrideAndBlocksOneWithNoEvent(t *testing.T) {
	c := newCIRepo(t)
	c.cairn("attest", testing_, "--bar", "structure")
	c.substance(testing_, passing)
	c.commit()
	c.cairn("grade", testing_, "--override", "reusable=n/a", "--reason", "no reuse here", "--by", "Docs Guild")
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitOK, "override-recorded   reusable: overridden n/a by Docs Guild on 2026-12-09: no reuse here")
	c.dropLastEvent(testing_)
	code, out, errOut = c.ci(nil)
	wantCode(t, code, out, errOut, ExitFail, "override-unrecorded   the override of reusable added with no new override event naming who and why", "[block]")
}

func TestCIListsAnNAOverrideRemovedWithItsEvent(t *testing.T) {
	c := newCIRepo(t)
	c.cairn("attest", testing_, "--bar", "structure")
	c.substance(testing_, passing)
	c.cairn("grade", testing_, "--override", "reusable=n/a", "--reason", "no reuse here", "--by", "Docs Guild")
	c.commit()
	c.cairn("grade", testing_, "--override", "reusable=none", "--reason", "it applies", "--by", "Docs Guild")
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitOK, "override-removed   reusable: override n/a removed by Docs Guild on 2026-12-09: it applies")
}

// calibrate does not list an n/a override as unlabelled: it feeds no label.
func TestCalibrateDoesNotListAnNAOverride(t *testing.T) {
	root := handbook(t, true)
	withTextJudge(t, root, append(anchorRules, exampleRules...)...)
	if code, out, errOut := grade(t, root, nil, testing_, "--override", "single-purpose=n/a", "--reason", "no purpose"); code != ExitOK || strings.Contains(out, "[[example]]") {
		t.Fatalf("override: exit %d\n%s%s", code, out, errOut)
	}
	code, out, errOut := run(t, root, "calibrate", "standard")
	if code != ExitOK || strings.Contains(out, "Standards/Testing.md   single-purpose") {
		t.Errorf("exit %d\n%s%s", code, out, errOut)
	}
}
