package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/calibration"
	"github.com/rfizzle/cairn/internal/judge"
	"github.com/rfizzle/cairn/internal/state"
)

// setCalibratedWith rewrites the fixture's calibrated_with in root.
func setCalibratedWith(t *testing.T, root, value string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(calibration.File("standard")))
	b := readFile(t, p)
	i := strings.Index(b, "calibrated_with = ")
	j := i + strings.Index(b[i:], "\n")
	if err := write(root, calibration.File("standard"), b[:i]+"calibrated_with = "+tomlString(value)+b[j:]); err != nil {
		t.Fatal(err)
	}
}

// grade refuses, before any call, a type calibrated with another judge or
// prompt, and says how to recalibrate; --uncalibrated grades it and records
// that on each grade event.
func TestGradeRefusesAJudgeOtherThanCalibrated(t *testing.T) {
	root := handbook(t, true)
	calls := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, "count", calls)
	old := "fake-judge@0 " + judge.PromptHash()
	setCalibratedWith(t, root, old)
	code, out, errOut := grade(t, root, nil, codeReview)
	want := "cairn grade: type standard: calibrated with " + old + "; now fake-judge@1 " + judge.PromptHash() +
		": run cairn calibrate standard and paste its last line into .cairn/calibration/standard.toml, or give --uncalibrated\n"
	if code != ExitUsage || errOut != want || out != "" {
		t.Errorf("exit %d\nstdout %q\nstderr %q\nwant   %q", code, out, errOut, want)
	}
	if _, err := os.Stat(calls); !os.IsNotExist(err) {
		t.Errorf("a refused run called the judge (stat: %v)", err)
	}
	noState(t, root, codeReview)

	code, out, errOut = grade(t, root, nil, codeReview, "--uncalibrated")
	if code != ExitOK || !strings.Contains(errOut, "cairn grade: --uncalibrated: type standard: calibrated with "+old) {
		t.Fatalf("--uncalibrated: exit %d\n%s%s", code, out, errOut)
	}
	st, err := state.Load(root, codeReview)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range st.History {
		if e.Event == state.EventGrade && !strings.HasPrefix(e.Reason, "uncalibrated: calibrated with "+old+"; now ") {
			t.Errorf("event %+v does not record --uncalibrated", e)
		}
	}
	if len(st.History) != 4 {
		t.Errorf("history %+v", st.History)
	}
}

// A prompt hash differing refuses as a judge does, and a type with a
// section criterion needs the section prompt hash too.
func TestGradeRefusesAnotherPromptHash(t *testing.T) {
	root := handbook(t, true)
	withJudge(t, root, nil, "pass", purposeQuote)
	setCalibratedWith(t, root, "fake-judge@1 sha256:"+strings.Repeat("0", 64))
	if code, _, errOut := grade(t, root, nil, codeReview); code != ExitUsage || !strings.Contains(errOut, "run cairn calibrate standard") {
		t.Errorf("another prompt: exit %d\n%s", code, errOut)
	}

	root = handbook(t, true)
	withJudge(t, root, nil, "pass", purposeQuote)
	addSectionCriterion(t, root)
	// The whole-document hash alone no longer covers the type.
	if code, _, errOut := grade(t, root, nil, codeReview); code != ExitUsage || !strings.Contains(errOut, "; now fake-judge@1 "+judge.PromptHash()+" "+judge.SectionPromptHash()) {
		t.Errorf("section criterion, one hash: exit %d\n%s", code, errOut)
	}
	setCalibratedWith(t, root, "fake-judge@1 "+judge.PromptHash()+" "+judge.SectionPromptHash())
	if code, out, errOut := grade(t, root, nil, codeReview); code == ExitUsage {
		t.Errorf("section criterion, both hashes: exit %d\n%s%s", code, out, errOut)
	}
}

// Calibration is opt-in: with no calibration file a type is graded and
// neither stream says a word about calibration, with or without --uncalibrated.
func TestGradeSaysNothingWhenATypeHasNoCalibration(t *testing.T) {
	for _, extra := range [][]string{nil, {"--uncalibrated"}} {
		root := handbook(t, true)
		withJudge(t, root, nil, "pass", purposeQuote)
		if err := os.Remove(filepath.Join(root, filepath.FromSlash(calibration.File("standard")))); err != nil {
			t.Fatal(err)
		}
		code, out, errOut := grade(t, root, nil, append([]string{codeReview}, extra...)...)
		if code != ExitOK || errOut != "" || strings.Contains(strings.ToLower(out+errOut), "calibrat") {
			t.Errorf("%v: exit %d\nstderr %q\n%s", extra, code, errOut, out)
		}
	}
}

func TestGradeOverrideTakesNoUncalibrated(t *testing.T) {
	root := handbook(t, true)
	code, _, errOut := run(t, root, "grade", codeReview, "--override", "single-purpose=pass", "--reason", "r", "--uncalibrated")
	if code != ExitUsage || !strings.Contains(errOut, "it takes no --uncalibrated") {
		t.Errorf("exit %d\n%s", code, errOut)
	}
}
