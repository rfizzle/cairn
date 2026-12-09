package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/bar"
	"github.com/rfizzle/cairn/internal/judge"
	"github.com/rfizzle/cairn/internal/state"
)

func TestGradeOverrideRecordsAndRemoves(t *testing.T) {
	root := handbook(t, true)
	storeGrades(t, root, codeReview, reviewQuote, map[string][]string{
		"reusable": {bar.GradePass}, "value-derivation": {bar.GradePass}, "prescriptive-precision": {bar.GradePass},
	})
	code, before, _ := run(t, root, "check", codeReview, "--bar", "substance")
	if code != ExitFail || !strings.Contains(before, "FAIL   single-purpose   not graded") {
		t.Fatalf("before the override: exit %d\n%s", code, before)
	}
	golden(t, "grade/override-check-before.txt", []byte(before))

	code, out, errOut := run(t, root, "grade", codeReview, "--override", "single-purpose=pass",
		"--reason", "A standard's\n scope is its purpose.", "--by", "Docs Guild")
	if code != ExitOK {
		t.Fatalf("grade: exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "grade/override-pass.txt", []byte(out))
	golden(t, "grade/override-pass.state.json", readState(t, root, codeReview))
	st, err := state.Load(root, codeReview)
	if err != nil {
		t.Fatal(err)
	}
	content, _ := criteria(t, root, codeReview)
	o := st.Overrides["single-purpose"]
	want := state.Override{Verdict: bar.GradePass, By: "Docs Guild", Date: "2026-12-09", Note: "A standard's scope is its purpose.", ContentHash: content}
	if o != want {
		t.Errorf("override = %+v, want %+v", o, want)
	}
	last := st.History[len(st.History)-1]
	if wantE := (state.Event{Date: "2026-12-09", Event: state.EventOverride, Criterion: "single-purpose", By: "Docs Guild", Reason: "A standard's scope is its purpose."}); last != wantE {
		t.Errorf("history ends with %+v, want %+v", last, wantE)
	}

	code, after, _ := run(t, root, "check", codeReview, "--bar", "substance")
	if code != ExitOK {
		t.Fatalf("after the override: exit %d\n%s", code, after)
	}
	golden(t, "grade/override-check-after.txt", []byte(after))

	code, out, errOut = run(t, root, "grade", codeReview, "--override", "single-purpose=none", "--reason", "regrade with a judge", "--by", "Docs Guild")
	if code != ExitOK {
		t.Fatalf("grade none: exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "grade/override-none.txt", []byte(out))
	st, err = state.Load(root, codeReview)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := st.Overrides["single-purpose"]; ok || len(st.Overrides) != 0 {
		t.Errorf("overrides after none = %v", st.Overrides)
	}
	if last := st.History[len(st.History)-1]; last.Event != state.EventOverride || last.Criterion != "single-purpose" || last.Reason != "regrade with a judge" {
		t.Errorf("history ends with %+v", last)
	}
	if code, _, _ := run(t, root, "check", codeReview, "--bar", "substance"); code != ExitFail {
		t.Errorf("check after none: exit %d, want %d", code, ExitFail)
	}
}

func TestGradeOverrideFailPrintsTheExampleAndFailsTheBar(t *testing.T) {
	root := handbook(t, true)
	storeGrades(t, root, codeReview, reviewQuote, allPass)
	code, out, errOut := run(t, root, "grade", codeReview, "--override", "value-derivation=fail", "--reason", "the values are named, not derived")
	if code != ExitOK || !strings.Contains(out, `expect       = "fail"`) || !strings.Contains(out, `by           = "Platform Team"`) {
		t.Fatalf("grade: exit %d\n%s%s", code, out, errOut)
	}
	code, out, _ = run(t, root, "check", codeReview, "--bar", "substance")
	if code != ExitFail || !strings.Contains(out, "FAIL   value-derivation   overridden by Platform Team on 2026-12-09: the values are named, not derived") {
		t.Errorf("exit %d:\n%s", code, out)
	}
}

// An override counts for the content it was made on: after an edit the
// criterion is not graded again.
func TestGradeOverrideIsIgnoredAfterAnEdit(t *testing.T) {
	root := handbook(t, true)
	storeGrades(t, root, codeReview, reviewQuote, map[string][]string{
		"reusable": {bar.GradePass}, "value-derivation": {bar.GradePass}, "prescriptive-precision": {bar.GradePass},
	})
	if code, out, errOut := run(t, root, "grade", codeReview, "--override", "single-purpose=pass", "--reason", "fine"); code != ExitOK {
		t.Fatalf("grade: exit %d\n%s%s", code, out, errOut)
	}
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(codeReview)))
	if err != nil {
		t.Fatal(err)
	}
	if err := write(root, codeReview, string(b)+"\nOne more line.\n"); err != nil {
		t.Fatal(err)
	}
	code, out, _ := run(t, root, "check", codeReview, "--bar", "substance")
	if code != ExitFail || !strings.Contains(out, "FAIL   single-purpose   not graded") {
		t.Errorf("exit %d:\n%s", code, out)
	}
}

func TestGradeOverrideCutsTheStoredReason(t *testing.T) {
	root := handbook(t, true)
	long := strings.Repeat("why ", 100)
	code, out, errOut := run(t, root, "grade", codeReview, "--override", "single-purpose=pass", "--reason", long)
	if code != ExitOK {
		t.Fatalf("grade: exit %d\n%s%s", code, out, errOut)
	}
	if !strings.Contains(out, strings.TrimSpace(long)) {
		t.Errorf("the whole reason is not printed:\n%s", out)
	}
	st, err := state.Load(root, codeReview)
	if err != nil {
		t.Fatal(err)
	}
	if n := len([]rune(st.Overrides["single-purpose"].Note)); n != judge.MaxReason {
		t.Errorf("stored reason has %d characters, want %d", n, judge.MaxReason)
	}
	if n := len([]rune(st.History[len(st.History)-1].Reason)); n != judge.MaxReason {
		t.Errorf("event reason has %d characters, want %d", n, judge.MaxReason)
	}
}

func TestGradeUsageErrors(t *testing.T) {
	root := handbook(t, true)
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"grade", codeReview}, "no judge is configured: add a [judge.exec] table to .cairn/cairn.toml"},
		{[]string{"grade", codeReview, "--override", "single-purpose=pass", "--reason", "r", "--dry-run"}, "--override takes no --bar, --criterion, --dry-run or --show-prompt"},
		{[]string{"grade"}, "name at least one document"},
		{[]string{"grade", codeReview, "--show-prompt"}, "--show-prompt needs --dry-run"},
		{[]string{"grade", codeReview, "--reason", "r"}, "--reason goes with --override"},
		{[]string{"grade", codeReview, "--override", "single-purpose=pass"}, "--override needs --reason"},
		{[]string{"grade", codeReview, "--override", "single-purpose=maybe", "--reason", "r"}, "the verdict is pass, fail, unknown, n/a or none"},
		{[]string{"grade", codeReview, "--override", "single-purpose", "--reason", "r"}, "want criterion=pass|fail|unknown|n/a|none"},
		{[]string{"grade", "--override", "single-purpose=pass", "--reason", "r"}, "--override names one document"},
		{[]string{"grade", codeReview, testing_, "--override", "single-purpose=pass", "--reason", "r"}, "--override names one document"},
		{[]string{"grade", codeReview, "--override", "placeholder=pass", "--reason", "r"}, `"placeholder" is not a criterion of the contract of standard`},
		{[]string{"grade", codeReview, "--override", "single-purpose=none", "--reason", "r"}, "single-purpose has no override to remove"},
		{[]string{"grade", "README.md", "--override", "single-purpose=pass", "--reason", "r"}, "README.md"},
	}
	for _, c := range cases {
		code, out, errOut := run(t, root, c.args...)
		if code != ExitUsage || !strings.Contains(errOut, c.want) {
			t.Errorf("%v: exit %d, stderr %q, want %d and %q", c.args, code, errOut, ExitUsage, c.want)
		}
		if out != "" {
			t.Errorf("%v: printed %q", c.args, out)
		}
	}
	noState(t, root, codeReview)
}

func TestGradeOverrideRefusesAnUntrackedDocument(t *testing.T) {
	root := handbook(t, true)
	env, _, errOut := repoEnv(t, root)
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(codeReview)))
	if err != nil {
		t.Fatal(err)
	}
	const draft = "Standards/Draft Standard.md"
	if err := write(root, draft, string(b)); err != nil {
		t.Fatal(err)
	}
	if code := Run([]string{"grade", draft, "--override", "single-purpose=pass", "--reason", "r"}, env); code != ExitUsage {
		t.Fatalf("exit %d, want %d", code, ExitUsage)
	}
	if !strings.Contains(errOut.String(), "an untracked document is never graded") {
		t.Errorf("stderr = %s", errOut)
	}
	noState(t, root, draft)
}
