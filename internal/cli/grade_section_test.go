package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/bar"
	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/judge"
	"github.com/rfizzle/cairn/internal/markdown"
	"github.com/rfizzle/cairn/internal/state"
)

// requirementsQuote is a passage of the Requirements section of Code Review.
const requirementsQuote = "A change MUST be approved by one reviewer who is not its author before it merges"

// sectionCriteria are criteria added to the type's contract in a test's copy
// of the handbook: one that names the Requirements section, and one that names
// a section Code Review does not have. The fixture contract itself has none.
const sectionCriteria = `
[[section]]
id            = "appendix"
match         = "Appendix"
required      = false
authoritative = false
bar           = "structure"

[[criterion]]
id          = "requirement-parameters"
question    = "Does each requirement name a parameter?"
evidence    = "Quote the requirement that names the least concrete parameter."
pass_anchor = "Every requirement row has a parameter that can be counted."
fail_anchor = "Requirements say 'ensure' with no number."
bar         = "substance"
section     = "requirements"

[[criterion]]
id          = "appendix-sources"
question    = "Does the appendix name its sources?"
evidence    = "Quote one source."
pass_anchor = "Each entry links its source."
fail_anchor = "Entries have no source."
bar         = "substance"
section     = "appendix"
`

// withSectionCriteria adds sectionCriteria to the standard contract in root,
// and the section prompt hash to the type's calibrated_with, as a
// recalibration with a section criterion would.
func withSectionCriteria(t *testing.T, root string) {
	t.Helper()
	p := filepath.Join(root, ".cairn", "contracts", "standard.toml")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, append(b, sectionCriteria...), 0o644); err != nil {
		t.Fatal(err)
	}
	setCalibratedWith(t, root, "fake-judge@1 "+judge.PromptHash()+" "+judge.SectionPromptHash())
}

// A criterion that names a section sends that section's heading and body and
// nothing else of the document, says which section it is, and stores its
// verdict under the section prompt hash.
func TestGradeSectionSendsOnlyTheSection(t *testing.T) {
	root := handbook(t, true)
	withSectionCriteria(t, root)
	saved := filepath.Join(t.TempDir(), "prompt")
	withJudge(t, root, nil, "save", saved, requirementsQuote)
	code, out, errOut := grade(t, root, nil, codeReview, "--criterion", "requirement-parameters")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "grade/section-run.txt", []byte(out))

	prompt := readFile(t, saved)
	for _, want := range []string{
		`the section "Requirements"`,
		"\n## Requirements\n\nThe requirements in this section use MUST and SHOULD",
		requirementsQuote,
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt does not hold %q", want)
		}
	}
	// Comments are removed, and the other sections are not sent: not the
	// scope, the values, the section before nor the one after.
	for _, not := range []string{
		"It does not cover experiments", "Review exists to keep changes small", "### Escalation", "## Exceptions", "An owner may waive R2", "id: 2001",
	} {
		if strings.Contains(prompt, not) {
			t.Errorf("the prompt holds %q, which is outside the section", not)
		}
	}

	st, err := state.Load(root, codeReview)
	if err != nil {
		t.Fatal(err)
	}
	content, items := criteria(t, root, codeReview)
	key := content + "/" + items["requirement-parameters"].Hash + "/" + judge.SectionPromptHash() + "/fake-judge@1/1"
	if v, ok := st.Grades["requirement-parameters"][key]; !ok || v.Verdict != bar.GradePass || v.Evidence != requirementsQuote {
		t.Errorf("grades %v, want a pass under %s", st.Grades["requirement-parameters"], key)
	}
	// check reads the verdict with the whole normalised document.
	code, out, _ = run(t, root, "check", codeReview, "--bar", "substance")
	if !strings.Contains(out, "requirement-parameters") || strings.Contains(out, "requirement-parameters   not graded") {
		t.Errorf("check after grade: exit %d\n%s", code, out)
	}
	if g, ok := readGrade(t, root, "requirement-parameters"); !ok || g.Verdict != bar.GradePass {
		t.Errorf("the bar reads %+v, %v", g, ok)
	}
}

// readGrade is what the bar reads for criterion id of Code Review.
func readGrade(t *testing.T, root, id string) (bar.Grade, bool) {
	t.Helper()
	st, err := state.Load(root, codeReview)
	if errors.Is(err, fs.ErrNotExist) {
		return bar.Grade{}, false // nothing was ever stored
	}
	if err != nil {
		t.Fatal(err)
	}
	content, items := criteria(t, root, codeReview)
	text, err := os.ReadFile(filepath.Join(root, codeReview))
	if err != nil {
		t.Fatal(err)
	}
	g, ok := bar.Grades(st, content, markdown.Normalize(string(text)), []contract.Item{items[id]})[id]
	return g, ok
}

// A quote from outside the section cannot support the verdict: it reads
// unknown, and no quote is stored.
func TestGradeSectionQuoteFromElsewhereReadsUnknown(t *testing.T) {
	root := handbook(t, true)
	withSectionCriteria(t, root)
	withJudge(t, root, nil, "pass", purposeQuote) // a sentence of the Values section
	code, out, errOut := grade(t, root, nil, codeReview, "--criterion", "requirement-parameters")
	if code != ExitFail {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	if !strings.Contains(out, "UNKNOWN  requirement-parameters") || !strings.Contains(out, "answered pass, read as unknown: the quote is not in the document") {
		t.Errorf("output\n%s", out)
	}
	if g, ok := readGrade(t, root, "requirement-parameters"); !ok || g.Verdict != bar.GradeUnknown {
		t.Errorf("the bar reads %+v, %v", g, ok)
	}
	// The same quote is accepted for a criterion on the whole document.
	if code, out, errOut := grade(t, root, nil, codeReview, "--criterion", "single-purpose"); code != ExitOK {
		t.Errorf("whole document: exit %d\n%s%s", code, out, errOut)
	}
}

// A document without the section prints one line, asks nothing, stores
// nothing, and the bar reads the criterion as not graded.
func TestGradeSectionAbsentIsNotGraded(t *testing.T) {
	root := handbook(t, true)
	withSectionCriteria(t, root)
	calls := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, "count", calls)
	code, out, errOut := grade(t, root, nil, codeReview, "--criterion", "appendix-sources")
	if code != ExitFail {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "grade/section-absent.txt", []byte(out))
	if !strings.Contains(out, "section appendix not present; not graded") {
		t.Errorf("output\n%s", out)
	}
	if _, err := os.Stat(calls); !os.IsNotExist(err) {
		t.Errorf("the judge was called (stat: %v)", err)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(state.File(codeReview)))); !os.IsNotExist(err) {
		t.Errorf("a state file was written (stat: %v)", err)
	}
	if g, ok := readGrade(t, root, "appendix-sources"); ok {
		t.Errorf("the bar reads %+v for a criterion that was not graded", g)
	}
	code, out, _ = run(t, root, "check", codeReview, "--bar", "substance")
	if !strings.Contains(out, "appendix-sources") || !strings.Contains(out, "not graded") {
		t.Errorf("check: exit %d\n%s", code, out)
	}
}

// A dry run says "section <id>" where it said "whole document", and a
// criterion whose section the document lacks is named as not graded.
func TestGradeSectionDryRun(t *testing.T) {
	root := handbook(t, true)
	withSectionCriteria(t, root)
	calls := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, "count", calls)
	stateBefore := ""
	if b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(state.File(codeReview)))); err == nil {
		stateBefore = string(b)
	}
	code, out, errOut := grade(t, root, nil, codeReview, "--dry-run")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "grade/section-dry-run.txt", []byte(out))
	for _, want := range []string{"requirement-parameters   section requirements, a prompt of ", "single-purpose   whole document, a prompt of ", "appendix-sources   section appendix not present; not graded", ", 1 not graded;"} {
		if !strings.Contains(out, want) {
			t.Errorf("the dry run does not say %q\n%s", want, out)
		}
	}
	if _, err := os.Stat(calls); !os.IsNotExist(err) {
		t.Errorf("a dry run ran the judge (stat: %v)", err)
	}
	if after, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(state.File(codeReview)))); (err == nil) != (stateBefore != "") || (err == nil && string(after) != stateBefore) {
		t.Error("a dry run wrote the state")
	}
	code, out, _ = grade(t, root, nil, codeReview, "--dry-run", "--show-prompt", "--criterion", "requirement-parameters")
	if code != ExitOK || !strings.Contains(out, "the prompt for requirement-parameters of Standards/Code Review.md:") || !strings.Contains(out, `the section "Requirements"`) {
		t.Errorf("--show-prompt: exit %d\n%s", code, out)
	}
}

// A second run reuses the section verdict, keyed on the section prompt.
func TestGradeSectionReuses(t *testing.T) {
	root := handbook(t, true)
	withSectionCriteria(t, root)
	saved := filepath.Join(t.TempDir(), "prompt")
	withJudge(t, root, nil, "save", saved, requirementsQuote)
	if code, out, errOut := grade(t, root, nil, codeReview, "--criterion", "requirement-parameters"); code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	if err := os.Remove(saved); err != nil {
		t.Fatal(err)
	}
	code, out, _ := grade(t, root, nil, codeReview, "--criterion", "requirement-parameters")
	if _, err := os.Stat(saved); code != ExitOK || !strings.Contains(out, "(reused: graded on 2026-12-09 by fake-judge@1)") || !os.IsNotExist(err) {
		t.Errorf("second run: exit %d (stat %v)\n%s", code, err, out)
	}
}

// A section id no contract defines is a validate error that names the file
// and the line of the key.
func TestValidateRefusesACriterionSectionNoContractDefines(t *testing.T) {
	root := handbook(t, true)
	withSectionCriteria(t, root)
	p := filepath.Join(root, ".cairn", "contracts", "standard.toml")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(string(b), `section     = "appendix"`, `section     = "apendix"`, 1)
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	// The error names the line the criterion starts on.
	line := 1 + strings.Count(text[:strings.LastIndex(text[:strings.Index(text, `section     = "apendix"`)], "[[criterion]]")], "\n")
	code, out, errOut := run(t, root, "validate")
	want := ".cairn/contracts/standard.toml:" + strconv.Itoa(line) + `: criterion.section: "apendix" names no [[section]] id of any contract`
	if code == ExitOK || !strings.Contains(out+errOut, want) {
		t.Errorf("exit %d, want %q in\n%s%s", code, want, out, errOut)
	}
}
