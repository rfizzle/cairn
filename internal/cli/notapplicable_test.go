package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/bar"
	"github.com/rfizzle/cairn/internal/judge"
	"github.com/rfizzle/cairn/internal/state"
)

// citationCriterion is a criterion added to the standard contract in a
// test's copy of the handbook: it applies only to a document that names a
// framework, and no document of the fixture does. The fixture contract itself
// has no applies_when, so no other golden changes.
const citationCriterion = `
[[criterion]]
id           = "citation-form"
question     = "Does every framework citation use the required form?"
evidence     = "Quote one citation."
pass_anchor  = "Cites PCI DSS 4.0: 8.6.3 and NIST 800-53 r5: AC-6."
fail_anchor  = "Cites PCI-DSS section 8.6.3 and NIST AC-6."
bar          = "substance"
applies_when = { find = '(?i)\b(PCI[ -]DSS|NIST)\b' }
`

// citationWhy is what every command says of citation-form on Code Review.
const citationWhy = `not applicable: nothing in the body matches (?i)\b(PCI[ -]DSS|NIST)\b`

// withContract appends extra to the standard contract in root.
func withContract(t *testing.T, root, extra string) {
	t.Helper()
	p := filepath.Join(root, ".cairn", "contracts", "standard.toml")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, append(b, extra...), 0o644); err != nil {
		t.Fatal(err)
	}
}

// citationRoot is a copy of the handbook with citationCriterion, and a pass
// stored for every other criterion of Code Review.
func citationRoot(t *testing.T) string {
	t.Helper()
	root := handbook(t, true)
	withContract(t, root, citationCriterion)
	storeGrades(t, root, codeReview, reviewQuote, allPass)
	return root
}

// editDoc replaces the one occurrence of old in doc under root.
func editDoc(t *testing.T, root, doc, old, new string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(doc)))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(b), old) != 1 {
		t.Fatalf("%s holds %q %d times", doc, old, strings.Count(string(b), old))
	}
	if err := write(root, doc, strings.Replace(string(b), old, new, 1)); err != nil {
		t.Fatal(err)
	}
}

// noNAInState fails when doc's state file under root holds a grade, an
// override or an event of citation-form, or the word n/a: n/a is derived,
// never stored. An attestation records the criterion's item hash, as for any
// criterion at its bar.
func noNAInState(t *testing.T, root, doc string) {
	t.Helper()
	st, err := state.Load(root, doc)
	if err != nil {
		t.Fatal(err)
	}
	_, graded := st.Grades["citation-form"]
	_, overridden := st.Overrides["citation-form"]
	for _, e := range st.History {
		graded = graded || e.Criterion == "citation-form"
	}
	if b := readState(t, root, doc); graded || overridden || strings.Contains(string(b), bar.GradeNA) {
		t.Errorf("the state file records the criterion that does not apply:\n%s", b)
	}
}

// One fixture, every command that reads a grade: each reads citation-form as
// not applicable, for the same reason, and each meets the bar with it.
func TestEveryCommandReadsACriterionThatDoesNotApplyAlike(t *testing.T) {
	root := citationRoot(t)

	code, out, errOut := run(t, root, "check", codeReview, "--bar", "substance")
	if code != ExitOK {
		t.Fatalf("check: exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "check/not-applicable.txt", []byte(out))
	for _, want := range []string{"  n/a    citation-form   " + citationWhy + "\n", "substance: PASS (1 advisory, 1 not applicable)"} {
		if !strings.Contains(out, want) {
			t.Errorf("check lacks %q:\n%s", want, out)
		}
	}

	code, out, errOut = run(t, root, "report", "--format", "json", codeReview)
	if code != ExitOK {
		t.Fatalf("report: exit %d\n%s", code, errOut)
	}
	var rep struct {
		Bars []struct {
			Bar  string `json:"bar"`
			Pass bool   `json:"pass"`
		} `json:"bars"`
		NotGraded []struct{ ID string } `json:"not_graded"`
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Bars) != 2 || !rep.Bars[1].Pass || len(rep.NotGraded) != 0 {
		t.Errorf("report: bars %+v, not graded %+v; want substance met and nothing not graded", rep.Bars, rep.NotGraded)
	}

	adopted := citationRoot(t)
	code, out, errOut = run(t, adopted, "adopt", codeReview, "--bar", "substance")
	if code != ExitOK || !strings.Contains(out, "adopted  "+codeReview+"   substance") || !strings.Contains(out, "  note: citation-form is "+citationWhy+"\n") {
		t.Errorf("adopt: exit %d\n%s%s", code, out, errOut)
	}
	noNAInState(t, adopted, codeReview)

	code, out, errOut = run(t, root, "attest", codeReview, "--bar", "substance")
	if code != ExitOK || !strings.Contains(out, "note: citation-form is "+citationWhy+"\nsubstance: PASS, attested by") {
		t.Fatalf("attest: exit %d\n%s%s", code, out, errOut)
	}
	st, err := state.Load(root, codeReview)
	if err != nil {
		t.Fatal(err)
	}
	if st.Bars.Met != "substance" || st.Bars.Level["substance"].ContractItems["criterion:citation-form"] == "" {
		t.Errorf("state after attest: met %q, substance %+v", st.Bars.Met, st.Bars.Level["substance"])
	}
	noNAInState(t, root, codeReview)

	// grade asks nothing for it and stores nothing for it.
	calls := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, "count", calls)
	code, out, errOut = grade(t, root, nil, codeReview, "--fresh")
	if code == ExitUsage || !strings.Contains(out, "  n/a      citation-form   "+citationWhy+"\n") {
		t.Errorf("grade: exit %d\n%s%s", code, out, errOut)
	}
	if asked := readFile(t, calls); strings.Contains(asked, "citation-form") || strings.Count(asked, "\n") != 4 {
		t.Errorf("grade asked %q, want the four other criteria", asked)
	}
	noNAInState(t, root, codeReview)
}

// grade --criterion names it: still nothing is asked.
func TestGradeAsksNothingForACriterionThatDoesNotApply(t *testing.T) {
	root := citationRoot(t)
	marker := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, "count", marker)
	code, out, errOut := grade(t, root, nil, codeReview, "--criterion", "citation-form")
	if code == ExitUsage || !strings.Contains(out, "citation-form   "+citationWhy) {
		t.Fatalf("grade: exit %d\n%s%s", code, out, errOut)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Errorf("the judge ran: %v", err)
	}
	noNAInState(t, root, codeReview)
}

// The subject must be visible: in a comment it does not make the criterion
// apply, in a code fence it does, and then the criterion is not graded until
// grade answers it.
func TestACriterionAppliesWhenItsSubjectIsVisible(t *testing.T) {
	const at = "## Exceptions\n"
	cases := []struct {
		name, insert, want string
		code               int
	}{
		{"in a comment", "<!-- PCI DSS 4.0: 8.6.3 -->\n\n", "substance: PASS (1 advisory, 1 not applicable)", ExitOK},
		{"in a code fence", "```\nPCI DSS 4.0: 8.6.3\n```\n\n", "FAIL   citation-form   not graded", ExitFail},
		{"in the text", "Cites PCI DSS 4.0: 8.6.3.\n\n", "FAIL   citation-form   not graded", ExitFail},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := citationRoot(t)
			editDoc(t, root, codeReview, at, c.insert+at)
			storeGrades(t, root, codeReview, reviewQuote, allPass)
			code, out, _ := run(t, root, "check", codeReview, "--bar", "substance")
			if code != c.code || !strings.Contains(out, c.want) {
				t.Errorf("exit %d, want %d and %q:\n%s", code, c.code, c.want, out)
			}
		})
	}
}

// An override for the content now beats the test; a grade record written by
// hand with the verdict n/a reads as unknown.
func TestNotApplicableYieldsToAnOverrideAndIsNeverStored(t *testing.T) {
	root := citationRoot(t)
	code, out, errOut := run(t, root, "grade", codeReview, "--override", "citation-form=fail", "--reason", "the controls are cited by number")
	if code != ExitOK {
		t.Fatalf("grade --override: exit %d\n%s%s", code, out, errOut)
	}
	code, out, _ = run(t, root, "check", codeReview, "--bar", "substance")
	if code != ExitFail || !strings.Contains(out, "FAIL   citation-form   overridden by Platform Team on 2026-12-09: the controls are cited by number") {
		t.Errorf("check after the override: exit %d\n%s", code, out)
	}

	root = citationRoot(t)
	editDoc(t, root, codeReview, "## Exceptions\n", "Cites PCI DSS 4.0: 8.6.3.\n\n## Exceptions\n")
	verdicts := map[string][]string{"citation-form": {bar.GradeNA}}
	for id, v := range allPass {
		verdicts[id] = v
	}
	storeGrades(t, root, codeReview, reviewQuote, verdicts)
	code, out, _ = run(t, root, "check", codeReview, "--bar", "substance")
	if code != ExitFail || !strings.Contains(out, "FAIL   citation-form   graded unknown by fake-judge@1 on 2026-12-08") {
		t.Errorf("check with an n/a record: exit %d\n%s", code, out)
	}
}

// A section test reads n/a when the document lacks the section; the same
// criterion without it is not graded, as before.
func TestASectionTestReadsNotApplicableWithoutTheSection(t *testing.T) {
	const criteria = `
[[section]]
id            = "waivers"
match         = "Waivers"
required      = false
authoritative = false
bar           = "structure"

[[criterion]]
id           = "waiver-owner"
question     = "Does every waiver name its owner?"
evidence     = "Quote one waiver and its owner."
pass_anchor  = "Each waiver names the team that owns it."
fail_anchor  = "Waivers are listed with no owner."
bar          = "substance"
section      = "waivers"
applies_when = { section = "waivers" }

[[criterion]]
id          = "waiver-expiry"
question    = "Does every waiver name the date it ends?"
evidence    = "Quote one waiver and its end date."
pass_anchor = "Each waiver names the day it ends."
fail_anchor = "Waivers are listed with no end date."
bar         = "substance"
section     = "waivers"
`
	root := handbook(t, true)
	withContract(t, root, criteria)
	setCalibratedWith(t, root, "fake-judge@1 "+judge.PromptHash()+" "+judge.SectionPromptHash())
	storeGrades(t, root, codeReview, reviewQuote, allPass)
	code, out, _ := run(t, root, "check", codeReview, "--bar", "substance")
	for _, want := range []string{
		`  n/a    waiver-owner   not applicable: no section "waivers"` + "\n",
		"  FAIL   waiver-expiry   not graded\n",
		"substance: FAIL (1 criterion)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("check lacks %q (exit %d):\n%s", want, code, out)
		}
	}
}

// ci reads a criterion that does not apply as met on a met bar, with no
// warning; once an edit makes it apply it is not graded, which warns.
func TestCIMeetsACriterionThatDoesNotApplyUntilItDoes(t *testing.T) {
	c := newCIRepo(t)
	withContract(t, c.root, citationCriterion)
	all := map[string]string{"reusable": bar.GradePass}
	for id, v := range passing {
		all[id] = v
	}
	c.cairn("attest", testing_, "--bar", "structure")
	c.substance(testing_, all)
	c.commit()
	c.edit(testing_, "It does not cover manual exploratory testing.", "It does not cover manual testing.")
	c.substance(testing_, all)
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitOK)
	if strings.Contains(out, "citation-form") || strings.Contains(out, "[warn]") || strings.Contains(out, "[block]") {
		t.Errorf("ci reports the criterion that does not apply:\n%s", out)
	}

	c.edit(testing_, "It does not cover manual testing.", "It does not cover manual testing. Suites that hold card data follow PCI DSS.")
	c.substance(testing_, all)
	code, out, errOut = c.ci(nil)
	wantCode(t, code, out, errOut, ExitOK, "citation-form", "substance not re-attested for this revision", "[warn]")
}
