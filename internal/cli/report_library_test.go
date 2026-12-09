package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/report"
)

func TestLibraryReportGolden(t *testing.T) {
	formats := []struct{ ext, flag string }{{"txt", "text"}, {"md", "markdown"}, {"json", "json"}}
	t.Run("without state", func(t *testing.T) {
		for _, f := range formats {
			code, out, errOut := run(t, handbookDir(t), "report", "--format", f.flag)
			if code != ExitOK || errOut != "" {
				t.Fatalf("%s: exit %d, stderr %q", f.flag, code, errOut)
			}
			golden(t, "report/library."+f.ext, []byte(out))
		}
	})
	t.Run("with state", func(t *testing.T) {
		root := toleratedHandbook(t)
		if code, _, errOut := run(t, root, "attest", codeReview, "--bar", "structure"); code != ExitOK {
			t.Fatalf("attest: exit %d, stderr %s", code, errOut)
		}
		for _, f := range formats {
			code, out, errOut := run(t, root, "report", "--format", f.flag)
			if code != ExitOK || errOut != "" {
				t.Fatalf("%s: exit %d, stderr %q", f.flag, code, errOut)
			}
			golden(t, "report/library-with-state."+f.ext, []byte(out))
		}
	})
}

func TestLibraryReportWritesNothing(t *testing.T) {
	root := toleratedHandbook(t)
	before := snapshot(t, root)
	run(t, root, "report")
	if after := snapshot(t, root); after != before {
		t.Errorf("report changed the tree:\nbefore %s\nafter  %s", before, after)
	}
}

// The library's summed weight is the sum of the document reports' weights for
// the documents whose type has a target, so the two forms cannot disagree.
func TestLibraryWeightIsTheSumOfTheDocumentReports(t *testing.T) {
	for name, root := range map[string]string{"no state": handbookDir(t), "state": toleratedHandbook(t)} {
		t.Run(name, func(t *testing.T) {
			_, out, _ := run(t, root, "report", "--format", "json")
			var lib report.Library
			if err := json.Unmarshal([]byte(out), &lib); err != nil {
				t.Fatal(err)
			}
			var met, total, notGraded, blocking, docs int
			for _, p := range filesOf(t, root) {
				if !strings.HasSuffix(p, ".md") || strings.HasPrefix(p, ".cairn/") || strings.HasPrefix(p, "Drafts/") || p == "README.md" {
					continue
				}
				code, out, _ := run(t, root, "report", "--format", "json", p)
				if code != ExitOK {
					continue // not a document
				}
				var d report.Document
				if err := json.Unmarshal([]byte(out), &d); err != nil {
					t.Fatal(err)
				}
				if d.Score == nil {
					continue
				}
				docs++
				met += d.Score.MetWeight
				total += d.Score.TotalWeight
				notGraded += d.Score.NotGraded
				if d.Score.BlockingMet {
					blocking++
				}
			}
			s := lib.Score
			if s.MetWeight != met || s.Weight != total || s.NotGraded != notGraded || s.BlockingMet != blocking || s.WithTarget != docs {
				t.Errorf("library %+v, document reports: met %d of %d, %d not graded, %d blocking met, %d documents", s, met, total, notGraded, blocking, docs)
			}
			if total == 0 || len(lib.Suspect) != 0 {
				t.Errorf("weight %d, suspect %v", total, lib.Suspect)
			}
		})
	}
}

// `report` and `check --library` count the same documents, types and retired
// documents for one tree.
func TestLibraryReportCountsAsCheckLibraryDoes(t *testing.T) {
	c := newCIRepo(t)
	c.retire(testing_)
	root := c.root
	_, out, _ := run(t, root, "report", "--format", "json")
	var lib report.Library
	if err := json.Unmarshal([]byte(out), &lib); err != nil {
		t.Fatal(err)
	}
	if lib.Retired != 1 {
		t.Fatalf("retired = %d, want 1", lib.Retired)
	}
	_, text, _ := run(t, root, "check", "--library")
	want := fmt.Sprintf("%d documents, %d types (%d retired, not counted)", lib.Documents, lib.Types, lib.Retired)
	if !strings.Contains(text, want) {
		t.Errorf("check --library does not say %q:\n%s", want, text)
	}
}

func TestLibraryReportSaysGradedWeightWhileCriteriaAreNotGraded(t *testing.T) {
	_, out, _ := run(t, handbookDir(t), "report")
	if !strings.Contains(out, "of the graded weight met") || !strings.Contains(out, "criteria not graded") {
		t.Errorf("output:\n%s", out)
	}
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "Score") && !strings.Contains(lines[i+1], "every blocking item met") {
			t.Errorf("the blocking line is not directly under the score:\n%s", out)
		}
	}
}
