package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/corpus"
)

// The fix of an ungraded criterion names n/a among the override words.
func TestGradeFixNamesNotApplicable(t *testing.T) {
	var b strings.Builder
	writeFix(&b, &corpus.Document{Path: "A.md"}, "reusable", "unknown")
	if !strings.Contains(b.String(), "--override reusable=<pass|fail|n/a>") {
		t.Errorf("fix = %q", b.String())
	}
}

// naRoot is a handbook whose Code Review has one criterion that does not
// apply to it (citation-form) and the four criteria of the fixture, none
// graded yet.
func naRoot(t *testing.T) string {
	t.Helper()
	root := handbook(t, true)
	withContract(t, root, citationCriterion)
	return root
}

// --dry-run prints a criterion that does not apply as n/a, with why, and
// leaves it out of the calls.
func TestGradeDryRunShowsACriterionThatDoesNotApply(t *testing.T) {
	root := naRoot(t)
	marker := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, "count", marker)
	code, out, errOut := grade(t, root, nil, codeReview, "--dry-run")
	if code != ExitOK || errOut != "" {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "grade/na-dry-run.txt", []byte(out))
	for _, want := range []string{"  n/a      citation-form   " + citationWhy + "\n", "would make 4 calls, 0 reused, 1 not applicable; a dry run"} {
		if !strings.Contains(out, want) {
			t.Errorf("dry run lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "reuse    citation-form") || strings.Contains(out, "ask      citation-form") {
		t.Errorf("the criterion is planned as asked or reused:\n%s", out)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Errorf("the judge ran: %v", err)
	}
}

// A run prints it, counts it, never calls the judge for it, and exits 0 when
// every other criterion passes.
func TestGradeRunCountsACriterionThatDoesNotApply(t *testing.T) {
	root := naRoot(t)
	withJudge(t, root, nil, "pass", purposeQuote)
	code, out, errOut := grade(t, root, nil, codeReview)
	if code != ExitOK {
		t.Fatalf("exit %d, want 0 when only n/a is not a pass\n%s%s", code, out, errOut)
	}
	golden(t, "grade/na-run.txt", []byte(out))
	if !strings.Contains(out, "graded 4 criteria: 4 pass, 0 fail, 0 unknown; 4 calls, 0 reused, 1 not applicable") {
		t.Errorf("summary:\n%s", out)
	}
	noNAInState(t, root, codeReview)
}

// --fresh, --runs and --criterion asking for it ask nothing, and say why.
func TestGradeAsksNothingForACriterionThatDoesNotApplyWhateverTheFlags(t *testing.T) {
	cases := map[string][]string{
		"fresh": {"--fresh", "--criterion", "citation-form"},
		"runs":  {"--runs", "3", "--criterion", "citation-form"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			root := naRoot(t)
			marker := filepath.Join(t.TempDir(), "calls")
			withJudge(t, root, nil, "count", marker)
			code, out, errOut := grade(t, root, nil, append([]string{codeReview}, args...)...)
			if code != ExitOK || errOut != "" {
				t.Fatalf("exit %d\n%s%s", code, out, errOut)
			}
			if !strings.Contains(out, "  n/a      citation-form   "+citationWhy+"\n") || !strings.Contains(out, "0 calls, 0 reused, 1 not applicable") {
				t.Errorf("output:\n%s", out)
			}
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Errorf("the judge ran: %v", err)
			}
			noState(t, root, codeReview)
		})
	}
}

// --request writes no file for it and counts it among the criteria not asked.
func TestGradeRequestWritesNoFileForACriterionThatDoesNotApply(t *testing.T) {
	root := naRoot(t)
	withJudge(t, root, nil, "count", filepath.Join(t.TempDir(), "calls"))
	dir := filepath.Join(t.TempDir(), "requests")
	code, out, errOut := grade(t, root, nil, codeReview, "--request", dir, "--by", "")
	if code != ExitOK || errOut != "" {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "grade/na-request.txt", []byte(withoutDir(out, dir)))
	names, _ := requestFiles(t, dir)
	if len(names) != 4 || strings.Contains(strings.Join(names, " "), "citation-form") {
		t.Errorf("files %v, want the four others", names)
	}
	if !strings.Contains(out, "(0 reused, 0 skipped, 1 not applicable)") {
		t.Errorf("the count of criteria not asked:\n%s", out)
	}

	// Asked for it alone, nothing is written and the directory is not made.
	empty := filepath.Join(t.TempDir(), "none")
	code, out, _ = grade(t, root, nil, codeReview, "--request", empty, "--criterion", "citation-form")
	if code != ExitOK || !strings.Contains(out, "nothing to ask: 0 reused, 0 skipped, 1 not applicable; no request written") {
		t.Errorf("exit %d\n%s", code, out)
	}
	if _, err := os.Stat(empty); !os.IsNotExist(err) {
		t.Errorf("the directory was made (stat: %v)", err)
	}
}

// --accept refuses a response file for it, as a criterion that does not apply
// to the document, and stores nothing for it.
func TestGradeAcceptRefusesAResponseForACriterionThatDoesNotApply(t *testing.T) {
	root := naRoot(t)
	withJudge(t, root, nil, "count", filepath.Join(t.TempDir(), "calls"))
	dir := filepath.Join(t.TempDir(), "requests")
	if code, out, errOut := grade(t, root, nil, codeReview, "--request", dir); code != ExitOK {
		t.Fatalf("request: exit %d\n%s%s", code, out, errOut)
	}
	_, reqs := requestFiles(t, dir)
	resp, err := passFake().Grade(context.Background(), reqs[0])
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	forged := responseFile(t, out, "citation.json", reqs[0], resp, func(m map[string]any) { m["criterion"] = "citation-form" })
	code, stdout, errOut := grade(t, root, nil, codeReview, "--accept", forged)
	if code != ExitUsage {
		t.Fatalf("exit %d\n%s%s", code, stdout, errOut)
	}
	if !strings.Contains(errOut, "refused, nothing stored: citation-form does not apply to the document") {
		t.Errorf("stderr:\n%s", errOut)
	}
	noState(t, root, codeReview)

	// The other responses are stored; the one for it is refused.
	files := append(answerAll(t, dir, passFake()), forged)
	code, stdout, errOut = grade(t, root, nil, append([]string{codeReview, "--accept"}, files...)...)
	if code != ExitUsage || strings.Count(errOut, "refused, nothing stored") != 1 || !strings.Contains(stdout, "1 not applicable") {
		t.Errorf("exit %d\n%s%s", code, stdout, errOut)
	}
	noNAInState(t, root, codeReview)
}
