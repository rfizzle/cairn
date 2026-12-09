package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/calibration"
	"github.com/rfizzle/cairn/internal/judge"
)

// anchorRules answer each anchor of the four criteria of a standard as it is
// written: the pass anchor pass, the fail anchor fail.
var anchorRules = []string{
	"names the one question=pass", "covers several topics=fail",
	"Terms are defined or linked=pass", "assumes a team, a tool=fail",
	"Each rule names the value=pass", "Values are listed without links=fail",
	"Requirement levels are explicit=pass", "without parameters=fail",
}

// exampleRules answer the examples of the fixture's labelled set: three as
// labelled, and the single-purpose text example pass though it is labelled
// fail.
var exampleRules = []string{
	purposeQuote + "=pass", "New behaviour MUST have a test=pass",
	"Ask the usual reviewers=fail", "This page collects notes=pass",
}

// withTextJudge configures the helper in text mode, logging each call to a
// file it returns, with the rules given.
func withTextJudge(t *testing.T, root string, rules ...string) string {
	t.Helper()
	calls := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, append([]string{"text", calls}, rules...)...)
	return calls
}

// treeContent is every file under root with its content.
func treeContent(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		out[p] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func sameTree(t *testing.T, before, after map[string]string) {
	t.Helper()
	for p, b := range before {
		if a, ok := after[p]; !ok || a != b {
			t.Errorf("calibrate changed or removed %s", p)
		}
	}
	for p := range after {
		if _, ok := before[p]; !ok {
			t.Errorf("calibrate wrote %s", p)
		}
	}
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	return lines[len(lines)-1]
}

// calibrate runs the anchor check and the labelled set, prints the counts per
// criterion, lists the stale label, writes nothing, and ends with the value
// to paste: the one the fixture holds.
func TestCalibrateReportsTheAnchorsAndTheLabelledSet(t *testing.T) {
	root := handbook(t, true)
	calls := withTextJudge(t, root, append(anchorRules, exampleRules...)...)
	before := treeContent(t, root)
	code, out, errOut := run(t, root, "calibrate", "standard")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "calibrate/standard.txt", []byte(out))
	sameTree(t, before, treeContent(t, root))

	want := "calibrated_with = \"fake-judge@1 " + judge.PromptHash() + "\""
	if got := lastLine(out); got != want {
		t.Errorf("last line %q, want %q", got, want)
	}
	// The fixture holds what the fake judge calibrates to, so grade runs on a
	// standard. When the prompt changes, paste the new value into
	// testdata/handbook/.cairn/calibration/standard.toml.
	set, _, err := calibration.Load(os.DirFS(filepath.Join("..", "..", "testdata", "handbook")), "standard")
	if err != nil || "calibrated_with = "+tomlString(set.CalibratedWith) != want {
		t.Errorf("the fixture's calibrated_with is %q (%v); the prompt changed: set it to the last line above", set.CalibratedWith, err)
	}
	// The stale example is never sent; the rest are, once each.
	log := readFile(t, calls)
	if strings.Contains(log, "Release Process") {
		t.Errorf("a stale example was graded:\n%s", log)
	}
	if n := strings.Count(log, "\n"); n != 8+4 {
		t.Errorf("%d calls, want 8 anchors and 4 examples:\n%s", n, log)
	}
}

// A judge that passes a fail anchor fails the check, which names the
// criterion and withholds the value to paste.
func TestCalibrateFailsWhenAFailAnchorPasses(t *testing.T) {
	root := handbook(t, true)
	rules := append([]string{}, anchorRules...)
	rules[3] = "assumes a team, a tool=pass"
	withTextJudge(t, root, append(rules, exampleRules...)...)
	code, out, errOut := run(t, root, "calibrate", "standard")
	if code != ExitFail {
		t.Fatalf("exit %d, want %d\n%s%s", code, ExitFail, out, errOut)
	}
	golden(t, "calibrate/anchor-failed.txt", []byte(out))
	for _, want := range []string{
		"FAIL     reusable                 pass anchor: pass   fail anchor: pass",
		"anchor check: FAIL: the fail anchor of reusable was graded pass",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q", want)
		}
	}
	if got := lastLine(out); strings.HasPrefix(got, "calibrated_with =") {
		t.Errorf("a failed check printed the value to paste: %q", got)
	}
}

// A pass anchor graded fail is reported, and does not fail the check.
func TestCalibrateReportsAPassAnchorGradedFail(t *testing.T) {
	root := handbook(t, true)
	rules := append([]string{}, anchorRules...)
	rules[0] = "names the one question=fail"
	withTextJudge(t, root, append(rules, exampleRules...)...)
	code, out, errOut := run(t, root, "calibrate", "standard", "--criterion", "single-purpose")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	if !strings.Contains(out, "note     single-purpose   pass anchor: fail   fail anchor: fail") ||
		!strings.Contains(out, "why:    the pass anchor was not graded pass") || !strings.Contains(out, "anchor check: PASS") {
		t.Errorf("output:\n%s", out)
	}
}

// Five or more examples in a class give a rate; fewer give the count and
// say why there is no rate.
func TestCalibrateStatesARateFromFiveExamples(t *testing.T) {
	root := handbook(t, true)
	var b strings.Builder
	b.WriteString("[calibration]\ntype = \"standard\"\n")
	example := func(text, expect string) {
		b.WriteString("\n[[example]]\ncriterion = \"reusable\"\ntext = \"" + text + "\"\nexpect = \"" + expect + "\"\nby = \"Platform Team\"\n")
	}
	for _, n := range []string{"one", "two", "three", "four"} {
		example("Clear passage number "+n+" of the set.", "pass")
	}
	example("Odd passage that the judge reads otherwise.", "pass")
	example("Vague passage number one of the set.", "fail")
	example("Vague passage number two of the set.", "fail")
	if err := write(root, calibration.File("standard"), b.String()); err != nil {
		t.Fatal(err)
	}
	withTextJudge(t, root, append(anchorRules, "Clear passage number=pass", "Odd passage that the judge=fail", "Vague passage number=fail")...)
	code, out, errOut := run(t, root, "calibrate", "standard", "--criterion", "reusable")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	if !strings.Contains(out, "reusable    5, 2                  4 of 5, 80%     2 of 2, too few to state a rate   0         -") {
		t.Errorf("output:\n%s", out)
	}
}

// --runs 2 asks each case twice and counts the examples whose runs disagree.
func TestCalibrateRunsTwiceFillsTheFlips(t *testing.T) {
	root := handbook(t, true)
	rules := append([]string{}, anchorRules...)
	rules = append(rules, purposeQuote+"=pass", "New behaviour MUST have a test=pass", "Ask the usual reviewers=fail,pass", "This page collects notes=fail")
	calls := withTextJudge(t, root, rules...)
	code, out, errOut := run(t, root, "calibrate", "standard", "--runs", "2")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "calibrate/runs.txt", []byte(out))
	if !strings.Contains(out, "unknown (runs: fail, pass)") {
		t.Errorf("the split example is not shown with its runs:\n%s", out)
	}
	if n := strings.Count(readFile(t, calls), "\n"); n != 2*(8+4) {
		t.Errorf("%d calls, want two for each of 12 cases", n)
	}
}

// An example whose document changed is listed as stale and never graded
// against the new text.
func TestCalibrateSkipsAStaleExample(t *testing.T) {
	root := handbook(t, true)
	calls := withTextJudge(t, root, append(anchorRules, exampleRules...)...)
	b := readFile(t, filepath.Join(root, "Standards", "Code Review.md"))
	if err := write(root, codeReview, strings.Replace(b, "It does not cover experiments", "It does not cover drafts", 1)); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := run(t, root, "calibrate", "standard")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	if !strings.Contains(out, ".cairn/calibration/standard.toml:9   single-purpose   Standards/Code Review.md: the content changed since it was labelled; label it again") {
		t.Errorf("the changed document is not listed as stale:\n%s", out)
	}
	if strings.Contains(readFile(t, calls), codeReview) {
		t.Error("a stale example was sent to the judge")
	}
}

// calibrate lists an override on the current content that no example
// records, and not one an example does.
func TestCalibrateListsOverridesWithNoExample(t *testing.T) {
	root := handbook(t, true)
	withTextJudge(t, root, append(anchorRules, exampleRules...)...)
	for _, args := range [][]string{
		{testing_, "--override", "single-purpose=pass", "--reason", "states its scope"},
		{codeReview, "--override", "single-purpose=pass", "--reason", "labelled already"},
	} {
		if code, out, errOut := grade(t, root, nil, args...); code != ExitOK {
			t.Fatalf("override: exit %d\n%s%s", code, out, errOut)
		}
	}
	before := treeContent(t, root)
	code, out, errOut := run(t, root, "calibrate", "standard")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	if !strings.Contains(out, "  Standards/Testing.md   single-purpose   pass by Platform Team on 2026-12-09") {
		t.Errorf("the unlabelled override is not listed:\n%s", out)
	}
	if strings.Contains(out, "Standards/Code Review.md   single-purpose   pass by") {
		t.Errorf("an override an example records is listed:\n%s", out)
	}
	sameTree(t, before, treeContent(t, root))
}

// The examples go to the judge as a document does: the quote must be in the
// text sent, and the pin holds.
func TestCalibrateAppliesTheQuoteRuleAndThePin(t *testing.T) {
	root := handbook(t, true)
	// Every answer quotes a passage of Code Review: found in that example,
	// not in any anchor, so each anchor reads unknown.
	withJudge(t, root, nil, "pass", purposeQuote)
	code, out, errOut := run(t, root, "calibrate", "standard", "--criterion", "single-purpose")
	if code != ExitOK || !strings.Contains(out, "note     single-purpose   pass anchor: unknown   fail anchor: unknown") ||
		!strings.Contains(out, "single-purpose   1, 1                  1 of 1, too few to state a rate") {
		t.Errorf("exit %d\n%s%s", code, out, errOut)
	}

	root = handbook(t, true)
	withJudge(t, root, nil, "impostor")
	code, out, errOut = run(t, root, "calibrate", "standard", "--criterion", "single-purpose")
	if code != ExitUsage || !strings.Contains(errOut, "judge response rejected (pin)") || !strings.Contains(out, "calibrated_with: withheld") {
		t.Errorf("impostor: exit %d\n%s%s", code, out, errOut)
	}
}

// A criterion that names a section is calibrated as grade asks it: its
// anchors under the section prompt, and the value to paste names both
// prompt hashes.
func TestCalibrateSendsASectionCriterionAsItsSection(t *testing.T) {
	root := handbook(t, true)
	addSectionCriterion(t, root)
	calls := withTextJudge(t, root, append(anchorRules, "Each scope names its owner=pass", "The scope is implied=fail")...)
	code, out, errOut := run(t, root, "calibrate", "standard", "--criterion", "scope-owner")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	log := readFile(t, calls)
	if strings.Count(log, judge.SectionPromptHash()) != 2 || strings.Contains(log, judge.PromptHash()) {
		t.Errorf("the section criterion was not asked under the section prompt:\n%s", log)
	}
	// The run was limited, so it states no value; the whole type does.
	if got := lastLine(out); !strings.HasPrefix(got, "calibrated_with: withheld") {
		t.Errorf("last line %q, want the value withheld", got)
	}
	code, out, errOut = run(t, root, "calibrate", "standard")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	want := "calibrated_with = \"fake-judge@1 " + judge.PromptHash() + " " + judge.SectionPromptHash() + "\""
	if got := lastLine(out); got != want {
		t.Errorf("last line %q, want %q", got, want)
	}
}

// A run limited with --criterion prints its counts and, in place of the value
// to paste, says why there is none; naming every criterion is a whole run.
func TestCalibrateWithholdsTheValueOnAFilteredRun(t *testing.T) {
	root := handbook(t, true)
	withTextJudge(t, root, append(anchorRules, exampleRules...)...)
	code, out, errOut := run(t, root, "calibrate", "standard", "--criterion", "single-purpose")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "calibrate/filtered.txt", []byte(out))
	for _, want := range []string{
		"calibrated 1 criterion: 2 anchors, 2 examples, 0 stale; 4 calls, 0 rejected",
		"anchor check: PASS",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "calibrated_with =") || !strings.Contains(lastLine(out), "calibrated_with: withheld: this run covered 1 of 4 criteria of standard") {
		t.Errorf("last line %q", lastLine(out))
	}

	all := []string{"--criterion", "single-purpose", "--criterion", "reusable", "--criterion", "value-derivation", "--criterion", "prescriptive-precision"}
	code, out, errOut = run(t, root, append([]string{"calibrate", "standard"}, all...)...)
	if code != ExitOK || !strings.HasPrefix(lastLine(out), "calibrated_with = ") {
		t.Errorf("every criterion named: exit %d, last line %q\n%s", code, lastLine(out), errOut)
	}
}

// --dry-run lists every anchor and example it would send and the stale ones,
// asks the judge nothing, writes nothing, states no value and exits 0.
func TestCalibrateDryRunListsWhatItWouldSend(t *testing.T) {
	root := handbook(t, true)
	calls := withTextJudge(t, root, append(anchorRules, exampleRules...)...)
	before := treeContent(t, root)
	code, out, errOut := run(t, root, "calibrate", "standard", "--dry-run", "--runs", "2")
	if code != ExitOK || errOut != "" {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "calibrate/dry-run.txt", []byte(out))
	if _, err := os.Stat(calls); err == nil {
		t.Errorf("a dry run called the judge:\n%s", readFile(t, calls))
	}
	sameTree(t, before, treeContent(t, root))
	if strings.Contains(out, "calibrated_with") {
		t.Errorf("a dry run printed a value:\n%s", out)
	}
	for _, want := range []string{
		"single-purpose           pass anchor   text   2 runs",
		"reusable                 .cairn/calibration/standard.toml:18   document Standards/Testing.md   2 runs",
		"Release Process.md: the content changed since it was labelled",
		"would calibrate 4 criteria: 8 anchors, 4 examples, 1 stale; 24 calls",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

// A dry run of a section criterion says that it sends the section.
func TestCalibrateDryRunNamesTheSectionSent(t *testing.T) {
	root := handbook(t, true)
	addSectionCriterion(t, root)
	calls := withTextJudge(t, root, anchorRules...)
	code, out, errOut := run(t, root, "calibrate", "standard", "--dry-run", "--criterion", "scope-owner")
	if code != ExitOK || !strings.Contains(out, `pass anchor   section "Purpose and Scope" of the text   1 run`) {
		t.Errorf("exit %d\n%s%s", code, out, errOut)
	}
	if _, err := os.Stat(calls); err == nil {
		t.Error("a dry run called the judge")
	}
}

// addSectionCriterion adds to the standard contract a criterion that names
// the scope section.
func addSectionCriterion(t *testing.T, root string) {
	t.Helper()
	b := readFile(t, filepath.Join(root, ".cairn", "contracts", "standard.toml"))
	b += "\n[[criterion]]\nid          = \"scope-owner\"\nsection     = \"scope\"\nquestion    = \"Does the scope name who owns what it covers?\"\nevidence    = \"Quote the owner.\"\npass_anchor = \"Each scope names its owner and the teams it binds.\"\nfail_anchor = \"The scope is implied by the title alone.\"\nbar         = \"substance\"\n"
	if err := write(root, ".cairn/contracts/standard.toml", b); err != nil {
		t.Fatal(err)
	}
}

func TestCalibrateUsageErrors(t *testing.T) {
	root := handbook(t, true)
	withJudge(t, root, nil, "pass", purposeQuote)
	cases := []struct {
		args []string
		want string
	}{
		{nil, "name one type: cairn calibrate <type>"},
		{[]string{"standard", "value"}, "name one type"},
		{[]string{"nope"}, `"nope" is not a type of .cairn/cairn.toml`},
		{[]string{"standard", "--runs", "0"}, "--runs 0: want a number from 1 to 5"},
		{[]string{"standard", "--criterion", "nope"}, "--criterion nope: not a criterion of the contract of standard"},
	}
	for _, c := range cases {
		code, out, errOut := run(t, root, append([]string{"calibrate"}, c.args...)...)
		if code != ExitUsage || !strings.Contains(errOut, c.want) || out != "" {
			t.Errorf("%v: exit %d, stdout %q, stderr %q, want %q", c.args, code, out, errOut, c.want)
		}
	}
	// A judge with no pin cannot be named in calibrated_with.
	b := readFile(t, filepath.Join(root, ".cairn", "cairn.toml"))
	if err := write(root, ".cairn/cairn.toml", strings.Replace(b, `model = "fake-judge@1"`+"\n", "", 1)); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := run(t, root, "calibrate", "standard"); code != ExitUsage || !strings.Contains(errOut, "judge.exec.model is not set") {
		t.Errorf("no pin: exit %d\n%s", code, errOut)
	}
}
