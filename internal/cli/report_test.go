package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/finding"
	"github.com/rfizzle/cairn/internal/report"
)

const reviewRota = "Proposals/Introduce a Review Rota.md"

// toleratedHandbook is a copy of the handbook where Testing holds two
// placeholders the structure bar tolerates, so its state has a tolerance and
// a reason.
func toleratedHandbook(t *testing.T) string {
	t.Helper()
	root := handbook(t, true)
	withPlaceholders(t, root, 2)
	code, _, errOut := run(t, root, "attest", testing_, "--bar", "structure", "--tolerate", "placeholder=2", "--reason", "owners named next quarter")
	if code != ExitOK {
		t.Fatalf("attest: exit %d, stderr %s", code, errOut)
	}
	return root
}

func TestReportGolden(t *testing.T) {
	cases := []struct {
		golden string
		args   []string
	}{
		{"report/code-review.txt", []string{codeReview}},
		{"report/code-review.md", []string{"--format", "markdown", codeReview}},
		{"report/code-review.json", []string{"--format", "json", codeReview}},
		{"report/review-rota.txt", []string{reviewRota}}, // a type with no target
		{"report/review-rota.json", []string{"--format", "json", reviewRota}},
	}
	for _, c := range cases {
		t.Run(c.golden, func(t *testing.T) {
			code, out, errOut := run(t, handbookDir(t), append([]string{"report"}, c.args...)...)
			if code != ExitOK || errOut != "" {
				t.Fatalf("exit %d, stderr %q", code, errOut)
			}
			golden(t, c.golden, []byte(out))
		})
	}
}

// A document with one criterion that does not apply lists it under Not
// applicable in every format, with the reason, and scores the rest.
func TestReportListsACriterionThatDoesNotApply(t *testing.T) {
	root := citationRoot(t)
	var jsonOut string
	for _, f := range []struct{ ext, flag string }{{"txt", "text"}, {"md", "markdown"}, {"json", "json"}} {
		code, out, errOut := run(t, root, "report", "--format", f.flag, codeReview)
		if code != ExitOK || errOut != "" {
			t.Fatalf("%s: exit %d, stderr %q", f.flag, code, errOut)
		}
		golden(t, "report/not-applicable."+f.ext, []byte(out))
		if !strings.Contains(out, "citation-form") || !strings.Contains(out, "nothing in the body matches") {
			t.Errorf("%s lacks the criterion and its reason:\n%s", f.flag, out)
		}
		if f.flag == "text" && !strings.Contains(out, "1 criterion not applicable, left out of the share") {
			t.Errorf("text lacks the score line:\n%s", out)
		}
		if f.flag == "json" {
			jsonOut = out
		}
	}
	var rep struct {
		Version       int `json:"report_version"`
		NotGraded     []report.Criterion
		NotApplicable []report.Criterion `json:"not_applicable"`
		Score         report.Score       `json:"score"`
	}
	if err := json.Unmarshal([]byte(jsonOut), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Version != 1 || len(rep.NotGraded) != 0 || len(rep.NotApplicable) != 1 || rep.NotApplicable[0].ID != "citation-form" {
		t.Errorf("version %d, not graded %v, not applicable %v", rep.Version, rep.NotGraded, rep.NotApplicable)
	}
	if rep.Score.NotApplicable != 1 || rep.Score.NotGraded != 0 || !rep.Score.BlockingMet {
		t.Errorf("score %+v", rep.Score)
	}
	for _, f := range rep.Score.Fixes {
		if f.Rule == "citation-form" {
			t.Errorf("to raise it lists a criterion that does not apply: %+v", f)
		}
	}
}

func TestReportGoldenWithState(t *testing.T) {
	root := toleratedHandbook(t)
	for _, f := range []struct{ ext, flag string }{{"txt", "text"}, {"md", "markdown"}, {"json", "json"}} {
		code, out, errOut := run(t, root, "report", "--format", f.flag, testing_)
		if code != ExitOK || errOut != "" {
			t.Fatalf("%s: exit %d, stderr %q", f.flag, code, errOut)
		}
		golden(t, "report/testing-tolerated."+f.ext, []byte(out))
	}
}

func TestReportWritesNothing(t *testing.T) {
	root := toleratedHandbook(t)
	before := snapshot(t, root)
	run(t, root, "report", testing_)
	run(t, root, "report", codeReview)
	if after := snapshot(t, root); after != before {
		t.Errorf("report changed the tree:\nbefore %s\nafter  %s", before, after)
	}
}

// snapshot is every file under root with its size and modification time.
func snapshot(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	for _, p := range filesOf(t, root) {
		fi, err := os.Stat(filepath.Join(root, filepath.FromSlash(p)))
		if err != nil {
			t.Fatal(err)
		}
		b.WriteString(p + " " + fi.ModTime().String() + "\n")
	}
	return b.String()
}

func TestReportExitsZeroWhateverItSays(t *testing.T) {
	root := handbook(t, false) // the exec rule cannot run: a finding no tolerance covers
	code, out, errOut := run(t, root, "report", codeReview)
	if code != ExitOK || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, "every blocking item met: no") {
		t.Errorf("output:\n%s", out)
	}
}

func TestReportUsage(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"two paths", []string{"report", codeReview, testing_}, "name one document"},
		{"bad format", []string{"report", "--format", "sarif", codeReview}, `--format "sarif"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out, errOut := run(t, handbookDir(t), c.args...)
			if code != ExitUsage || out != "" || !strings.Contains(errOut, c.want) {
				t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
			}
		})
	}
}

func TestReportNotADocument(t *testing.T) {
	code, out, errOut := run(t, handbookDir(t), "report", "Drafts/Untitled Idea.md")
	if code != ExitUsage || out != "" {
		t.Errorf("exit %d, stdout %q", code, out)
	}
	golden(t, "report/not-a-document.txt", []byte(errOut))
}

func TestReportNamesARetiredDocumentAndRunsNothing(t *testing.T) {
	root := handbook(t, true)
	b, err := os.ReadFile(filepath.Join(root, "Standards", "Testing.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(string(b), "last_updated: 2026-09-18\n", "last_updated: 2026-09-18\narchived: true\n", 1)
	if err := write(root, testing_, text); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := run(t, root, "report", testing_)
	if code != ExitOK || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	for _, want := range []string{"Retired    yes", "none: the document is retired"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

// findingKeys is what identifies a finding in a list, in order.
func findingKeys(fs []finding.Finding) []string {
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = f.Rule + "|" + f.Layer + "|" + f.Fingerprint + "|" + f.Message
	}
	sort.Strings(out)
	return out
}

// The findings report shows for a document at a bar are the findings check
// shows for it at that bar: they come from one assessment.
func TestReportShowsTheFindingsCheckShowsAtEachBar(t *testing.T) {
	plain := handbook(t, true)
	withPlaceholders(t, plain, 2)
	cases := []struct {
		name string
		root string
		doc  string
	}{
		{"findings, no state", plain, testing_},
		{"tolerated findings", toleratedHandbook(t), testing_},
		{"criteria not graded", plain, codeReview},
		{"no target", plain, reviewRota},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, out, errOut := run(t, c.root, "report", "--format", "json", c.doc)
			if errOut != "" {
				t.Fatalf("stderr %q", errOut)
			}
			var rep report.Document
			if err := json.Unmarshal([]byte(out), &rep); err != nil {
				t.Fatal(err)
			}
			for i, b := range rep.Bars {
				_, out, _ := run(t, c.root, "check", "--format", "json", "--bar", b.Bar, c.doc)
				var chk struct {
					Findings []finding.Finding `json:"findings"`
				}
				if err := json.Unmarshal([]byte(out), &chk); err != nil {
					t.Fatal(err)
				}
				var want []finding.Finding
				for _, lower := range rep.Bars[:i+1] {
					want = append(want, lower.Findings...)
					want = append(want, lower.Tolerated...)
				}
				want = append(want, rep.Advisory...)
				got, exp := findingKeys(chk.Findings), findingKeys(want)
				if strings.Join(got, "\n") != strings.Join(exp, "\n") {
					t.Errorf("at %s check shows\n%s\nreport shows\n%s", b.Bar, strings.Join(got, "\n"), strings.Join(exp, "\n"))
				}
			}
		})
	}
}
