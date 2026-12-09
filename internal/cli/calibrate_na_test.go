package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/calibration"
)

// naExamples are labelled cases for citation-form, appended to the standard's
// labelled set in a test's copy of the handbook: a document and a passage the
// criterion does not apply to, and a passage it does.
const naExamples = `
[[example]]
criterion    = "citation-form"
path         = "Standards/Code Review.md"
content_hash = "sha256:2a25a3f0ec222b5dfa0cbc62571904539d59f28e0635e9cfea9f1a52ab731790"
expect       = "pass"
by           = "Platform Team"
date         = "2026-12-09"

[[example]]
criterion = "citation-form"
text      = "Follow the checklist and ask the usual reviewers."
expect    = "fail"
by        = "Platform Team"
date      = "2026-12-09"

[[example]]
criterion = "citation-form"
text      = "Every control cites NIST 800-53 r5: AC-6 in the form."
expect    = "pass"
by        = "Platform Team"
date      = "2026-12-09"
`

// citationRules answer the anchors and the one example of citation-form that
// is sent.
var citationRules = []string{
	"Cites PCI DSS 4.0: 8.6.3 and NIST 800-53 r5: AC-6.=pass",
	"Cites PCI-DSS section 8.6.3 and NIST AC-6.=fail",
	"Every control cites NIST 800-53 r5: AC-6 in the form.=pass",
}

// calibrateNARoot is a copy of the handbook with citation-form and naExamples.
func calibrateNARoot(t *testing.T) string {
	t.Helper()
	root := handbook(t, true)
	withContract(t, root, citationCriterion)
	file := filepath.Join(root, filepath.FromSlash(calibration.File("standard")))
	if err := os.WriteFile(file, []byte(readFile(t, file)+naExamples), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// citationCalls are the lines of the calls log that name citation-form.
func citationCalls(log string) int {
	n := 0
	for _, l := range strings.Split(log, "\n") {
		if strings.Contains(l, "\tcitation-form\t") {
			n++
		}
	}
	return n
}

// An example the criterion does not apply to is listed with file, line and
// reason, makes no call, and is in no count: the judge is asked the two
// anchors and the one passage that matches.
func TestCalibrateListsTheCasesACriterionDoesNotApplyTo(t *testing.T) {
	root := calibrateNARoot(t)
	calls := withTextJudge(t, root, append(append(append([]string{}, anchorRules...), exampleRules...), citationRules...)...)
	code, out, errOut := run(t, root, "calibrate", "standard")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "calibrate/not-applicable.txt", []byte(out))
	for _, want := range []string{
		"not applicable (not sent)",
		`.cairn/calibration/standard.toml:50   citation-form   Standards/Code Review.md: not applicable: nothing in the body matches (?i)\b(PCI[ -]DSS|NIST)\b`,
		`.cairn/calibration/standard.toml:58   citation-form   text: not applicable: nothing in the passage matches (?i)\b(PCI[ -]DSS|NIST)\b`,
		// Only the passage that applies is counted, and the judge agreed.
		"citation-form            1, 0                  1 of 1, too few to state a rate   none",
		"calibrated 5 criteria: 10 anchors, 5 examples, 1 stale, 2 not applicable; 15 calls, 0 rejected",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q", want)
		}
	}
	if strings.Contains(out, "standard.toml:65   citation-form   text: not applicable") || strings.Contains(out, "citation-form   labelled") {
		t.Errorf("a passage that matches was listed as not applicable, or a case disagreed:\n%s", out)
	}
	// Two anchors and the one matching passage are sent, nothing else.
	if n := citationCalls(readFile(t, calls)); n != 3 {
		t.Errorf("%d calls for citation-form, want 2 anchors and 1 example:\n%s", n, readFile(t, calls))
	}
	// The value to paste is the type's, as without the key.
	if got := lastLine(out); !strings.HasPrefix(got, "calibrated_with = \"fake-judge@1 ") {
		t.Errorf("last line %q", got)
	}
}

// --dry-run shows the same block and calls nothing.
func TestCalibrateDryRunListsTheCasesACriterionDoesNotApplyTo(t *testing.T) {
	root := calibrateNARoot(t)
	calls := withTextJudge(t, root, anchorRules...)
	before := treeContent(t, root)
	code, out, errOut := run(t, root, "calibrate", "standard", "--dry-run")
	if code != ExitOK || errOut != "" {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "calibrate/not-applicable-dry-run.txt", []byte(out))
	if _, err := os.Stat(calls); err == nil {
		t.Errorf("a dry run called the judge:\n%s", readFile(t, calls))
	}
	sameTree(t, before, treeContent(t, root))
	for _, want := range []string{
		"not applicable (not sent)",
		"standard.toml:50   citation-form   Standards/Code Review.md: not applicable:",
		"standard.toml:58   citation-form   text: not applicable:",
		"would calibrate 5 criteria: 10 anchors, 5 examples, 1 stale, 2 not applicable; 15 calls",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	// The listed examples are not among those that would be sent.
	if strings.Contains(out, "standard.toml:50   document") || strings.Contains(out, "standard.toml:58   text") {
		t.Errorf("a case that does not apply would be sent:\n%s", out)
	}
}

// The anchors of a criterion always apply: a criterion whose pattern the
// examples miss is still sent both anchors.
func TestCalibrateAlwaysSendsTheAnchorsOfACriterionWithApplies(t *testing.T) {
	root := calibrateNARoot(t)
	calls := withTextJudge(t, root, append(append([]string{}, anchorRules...), citationRules...)...)
	code, out, errOut := run(t, root, "calibrate", "standard", "--criterion", "citation-form")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	if !strings.Contains(out, "anchor check: PASS") || citationCalls(readFile(t, calls)) != 3 {
		t.Errorf("the anchors were not both sent:\n%s\n%s", out, readFile(t, calls))
	}
}

// expect = "n/a" is a validate error with file and line: calibration measures
// the judge and the pattern is tested by validate.
func TestValidateRefusesExpectNA(t *testing.T) {
	root := calibrateNARoot(t)
	file := filepath.Join(root, filepath.FromSlash(calibration.File("standard")))
	b := strings.Replace(readFile(t, file), "expect       = \"pass\"\nby           = \"Platform Team\"\ndate         = \"2026-12-09\"\n\n[[example]]\ncriterion = \"citation-form\"\ntext      = \"Follow",
		"expect       = \"n/a\"\nby           = \"Platform Team\"\ndate         = \"2026-12-09\"\n\n[[example]]\ncriterion = \"citation-form\"\ntext      = \"Follow", 1)
	if err := os.WriteFile(file, []byte(b), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ := run(t, root, "validate")
	if code != ExitUsage {
		t.Errorf("exit %d, want %d\n%s", code, ExitUsage, out)
	}
	want := `.cairn/calibration/standard.toml:54: example.expect: "n/a" is not accepted: the words are pass and fail. Calibration measures the judge, which never answers n/a, and a criterion's applies_when pattern is tested by validate`
	if !strings.Contains(out, want) {
		t.Errorf("validate lacks %q:\n%s", want, out)
	}
}
