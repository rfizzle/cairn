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

// calibrate grades the labelled set alone, prints the counts per criterion,
// lists the stale label, writes nothing, and ends with how many criteria have
// no example and the value to paste: the one the fixture holds.
func TestCalibrateReportsTheLabelledSet(t *testing.T) {
	root := handbook(t, true)
	calls := withTextJudge(t, root, exampleRules...)
	before := treeContent(t, root)
	code, out, errOut := run(t, root, "calibrate", "standard")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "calibrate/standard.txt", []byte(out))
	sameTree(t, before, treeContent(t, root))
	for _, want := range []string{
		"calibrated 4 criteria: 4 examples on 2, 2 with none, 1 stale; 4 calls, 0 rejected\n" +
			"2 of 4 criteria have no example; the value says nothing about them\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "anchor") || strings.Contains(out, "every labelled fail was graded pass") {
		t.Errorf("the report mentions the anchors, or a note that does not hold:\n%s", out)
	}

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
	if n := strings.Count(log, "\n"); n != 4 {
		t.Errorf("%d calls, want 4, one for each example sent and none for an anchor:\n%s", n, log)
	}
}

// withSet replaces the standard's labelled set in root with the examples
// given, under the fixture's calibrated_with.
func withSet(t *testing.T, root, examples string) {
	t.Helper()
	set, _, err := calibration.Load(os.DirFS(root), "standard")
	if err != nil {
		t.Fatal(err)
	}
	b := "[calibration]\ntype            = \"standard\"\ncalibrated_with = " + tomlString(set.CalibratedWith) + "\n" + examples
	if err := write(root, calibration.File("standard"), b); err != nil {
		t.Fatal(err)
	}
}

// A set whose only example sent is labelled pass is below the minimum: the
// table is printed, the value is withheld with the reason, and the exit is 1.
func TestCalibrateWithholdsTheValueOnAOneSidedSet(t *testing.T) {
	root := handbook(t, true)
	withSet(t, root, `
[[example]]
criterion    = "single-purpose"
path         = "Standards/Code Review.md"
content_hash = "sha256:2a25a3f0ec222b5dfa0cbc62571904539d59f28e0635e9cfea9f1a52ab731790"
expect       = "pass"
by           = "Platform Team"
date         = "2026-12-09"
`)
	calls := withTextJudge(t, root, exampleRules...)
	code, out, errOut := run(t, root, "calibrate", "standard")
	if code != ExitFail {
		t.Fatalf("exit %d, want %d\n%s%s", code, ExitFail, out, errOut)
	}
	golden(t, "calibrate/one-sided.txt", []byte(out))
	if got := lastLine(out); !strings.HasPrefix(got, "calibrated_with: withheld: no labelled fail was sent") {
		t.Errorf("last line %q", got)
	}
	if n := strings.Count(readFile(t, calls), "\n"); n != 1 {
		t.Errorf("%d calls, want 1", n)
	}
}

// A set whose every example is stale sends nothing and withholds the value,
// exit 1.
func TestCalibrateWithholdsTheValueWhenNoExampleIsSent(t *testing.T) {
	root := handbook(t, true)
	withSet(t, root, `
[[example]]
criterion    = "value-derivation"
path         = "Standards/Release Process.md"
content_hash = "sha256:0000000000000000000000000000000000000000000000000000000000000000"
expect       = "pass"
by           = "Platform Team"
date         = "2026-11-01"

[[example]]
criterion    = "single-purpose"
path         = "Standards/Code Review.md"
content_hash = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
expect       = "fail"
by           = "Platform Team"
date         = "2026-11-01"
`)
	calls := withTextJudge(t, root, exampleRules...)
	code, out, errOut := run(t, root, "calibrate", "standard")
	if code != ExitFail {
		t.Fatalf("exit %d, want %d\n%s%s", code, ExitFail, out, errOut)
	}
	golden(t, "calibrate/no-examples.txt", []byte(out))
	if got := lastLine(out); !strings.HasPrefix(got, "calibrated_with: withheld: no example was sent") {
		t.Errorf("last line %q", got)
	}
	if _, err := os.Stat(calls); err == nil {
		t.Errorf("the judge was called:\n%s", readFile(t, calls))
	}
}

// A type with no labelled set has nothing to measure: calibrate says so,
// makes no call, and exits 1.
func TestCalibrateWithNoFileMakesNoCall(t *testing.T) {
	root := handbook(t, true)
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(calibration.File("standard")))); err != nil {
		t.Fatal(err)
	}
	calls := withTextJudge(t, root, exampleRules...)
	code, out, errOut := run(t, root, "calibrate", "standard")
	if code != ExitFail {
		t.Fatalf("exit %d, want %d\n%s%s", code, ExitFail, out, errOut)
	}
	if !strings.Contains(out, "no labelled set: .cairn/calibration/standard.toml does not exist; write one (docs/reference/calibration.md) before this type can be calibrated") ||
		!strings.HasPrefix(lastLine(out), "calibrated_with: withheld") {
		t.Errorf("output:\n%s", out)
	}
	if _, err := os.Stat(calls); err == nil {
		t.Errorf("the judge was called:\n%s", readFile(t, calls))
	}
}

// A judge that passes every example is noted under the table, and the value
// is still printed: agreement is for the person to read, never a gate.
func TestCalibrateNotesEveryLabelledFailGradedPass(t *testing.T) {
	root := handbook(t, true)
	withTextJudge(t, root, purposeQuote+"=pass", "New behaviour MUST have a test=pass",
		"Ask the usual reviewers=pass", "This page collects notes=pass")
	code, out, errOut := run(t, root, "calibrate", "standard")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	if !strings.Contains(out, "  every labelled fail was graded pass: check the wrapper and its model before pasting the value\n") ||
		!strings.HasPrefix(lastLine(out), "calibrated_with = ") {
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
	withTextJudge(t, root, "Clear passage number=pass", "Odd passage that the judge=fail", "Vague passage number=fail")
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
	calls := withTextJudge(t, root, purposeQuote+"=pass", "New behaviour MUST have a test=pass", "Ask the usual reviewers=fail,pass", "This page collects notes=fail")
	code, out, errOut := run(t, root, "calibrate", "standard", "--runs", "2")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "calibrate/runs.txt", []byte(out))
	if !strings.Contains(out, "unknown (runs: fail, pass)") {
		t.Errorf("the split example is not shown with its runs:\n%s", out)
	}
	if n := strings.Count(readFile(t, calls), "\n"); n != 2*4 {
		t.Errorf("%d calls, want two for each of 4 examples", n)
	}
}

// An example whose document changed is listed as stale and never graded
// against the new text.
func TestCalibrateSkipsAStaleExample(t *testing.T) {
	root := handbook(t, true)
	calls := withTextJudge(t, root, exampleRules...)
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
	withTextJudge(t, root, exampleRules...)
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
	// not in the text example, which reads unknown.
	withJudge(t, root, nil, "pass", purposeQuote)
	code, out, errOut := run(t, root, "calibrate", "standard", "--criterion", "single-purpose")
	if code != ExitOK ||
		!strings.Contains(out, "single-purpose   1, 1                  1 of 1, too few to state a rate   0 of 1, too few to state a rate   1 ") ||
		!strings.Contains(out, ".cairn/calibration/standard.toml:34   single-purpose   labelled fail, graded unknown") {
		t.Errorf("exit %d\n%s%s", code, out, errOut)
	}

	root = handbook(t, true)
	withJudge(t, root, nil, "impostor")
	code, out, errOut = run(t, root, "calibrate", "standard", "--criterion", "single-purpose")
	if code != ExitUsage || !strings.Contains(errOut, "judge response rejected (pin)") || !strings.Contains(out, "calibrated_with: withheld") {
		t.Errorf("impostor: exit %d\n%s%s", code, out, errOut)
	}
}

// A criterion that names a section is calibrated as grade asks it: its text
// example under the section prompt, and the value to paste names both prompt
// hashes.
func TestCalibrateSendsASectionCriterionAsItsSection(t *testing.T) {
	root := handbook(t, true)
	addSectionCriterion(t, root)
	addSectionExample(t, root)
	calls := withTextJudge(t, root, append([]string{"Each scope names its owner=pass"}, exampleRules...)...)
	code, out, errOut := run(t, root, "calibrate", "standard", "--criterion", "scope-owner")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	log := readFile(t, calls)
	if strings.Count(log, judge.SectionPromptHash()) != 1 || strings.Contains(log, judge.PromptHash()) {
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
	withTextJudge(t, root, exampleRules...)
	code, out, errOut := run(t, root, "calibrate", "standard", "--criterion", "single-purpose")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "calibrate/filtered.txt", []byte(out))
	for _, want := range []string{
		"calibrated 1 criterion: 2 examples on 1, 0 with none, 0 stale; 2 calls, 0 rejected",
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

// --dry-run lists every example it would send and the stale ones, asks the
// judge nothing, writes nothing, states no value and exits 0.
func TestCalibrateDryRunListsWhatItWouldSend(t *testing.T) {
	root := handbook(t, true)
	calls := withTextJudge(t, root, exampleRules...)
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
		"reusable         .cairn/calibration/standard.toml:18   document Standards/Testing.md   2 runs",
		"Release Process.md: the content changed since it was labelled",
		"would calibrate 4 criteria: 4 examples, 1 stale; 8 calls",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "anchor") {
		t.Errorf("a dry run lists an anchor:\n%s", out)
	}
}

// A dry run of a section criterion says that it sends the section.
func TestCalibrateDryRunNamesTheSectionSent(t *testing.T) {
	root := handbook(t, true)
	addSectionCriterion(t, root)
	addSectionExample(t, root)
	calls := withTextJudge(t, root, exampleRules...)
	code, out, errOut := run(t, root, "calibrate", "standard", "--dry-run", "--criterion", "scope-owner")
	if code != ExitOK || !strings.Contains(out, `.cairn/calibration/standard.toml:50   section "Purpose and Scope" of the text   1 run`) {
		t.Errorf("exit %d\n%s%s", code, out, errOut)
	}
	if _, err := os.Stat(calls); err == nil {
		t.Error("a dry run called the judge")
	}
}

// addSectionExample appends to the standard's labelled set a text example for
// scope-owner, the criterion addSectionCriterion adds.
func addSectionExample(t *testing.T, root string) {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(calibration.File("standard")))
	b := readFile(t, file) + "\n[[example]]\ncriterion = \"scope-owner\"\ntext      = \"Each scope names its owner and the teams it binds.\"\nexpect    = \"pass\"\nby        = \"Platform Team\"\n"
	if err := os.WriteFile(file, []byte(b), 0o644); err != nil {
		t.Fatal(err)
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
