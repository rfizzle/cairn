package cli

import (
	"fmt"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/bar"
	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/hash"
	"github.com/rfizzle/cairn/internal/judge"
	"github.com/rfizzle/cairn/internal/state"
)

// A quote the judge cut to the limit is what is stored, and bar, which reads
// every later check from the state file, finds it in the document; a quote
// longer than the limit written by hand is read as before, whole.
func TestBarReadsAStoredCutQuoteAsFound(t *testing.T) {
	words := make([]string, 120)
	for i := range words {
		words[i] = fmt.Sprintf("w%04d", i+1)
	}
	text := strings.Join(words, " ")
	long := strings.Join(words[:110], " ")
	crit := judge.Criterion{ID: "c1", ItemHash: "sha256:item", Question: "q", Evidence: "e", PassAnchor: "p", FailAnchor: "f"}
	req, err := judge.NewRequest(judge.Doc{Path: "A.md", ContentHash: "sha256:content"}, "# T\n\n"+text+"\n", crit, 1)
	if err != nil {
		t.Fatal(err)
	}
	resp := judge.Response{
		Schema: judge.ResponseSchema, Criterion: "c1", ContentHash: "sha256:content", Transport: "exec",
		Judge:  judge.Identity{Name: "fake-judge", Version: "1"},
		Answer: fmt.Sprintf(`{"quote": %q, "reason": "r", "verdict": "pass"}`, long),
	}
	res, err := judge.Validate(req, resp, "")
	if err != nil {
		t.Fatal(err)
	}
	if res.Verdict != judge.Pass || res.Cut == 0 || len(res.Quote) >= len(long) {
		t.Fatalf("setup: verdict %s, cut %d, stored %d characters", res.Verdict, res.Cut, len(res.Quote))
	}

	items := []contract.Item{{ID: "c1", Kind: contract.KindCriterion, Hash: "sha256:item"}}
	for name, evidence := range map[string]string{"the cut quote the judge stored": res.Quote, "a long quote written by hand": long} {
		st := &state.Doc{HashVersion: hash.HashVersion, Grades: map[string]map[string]state.Verdict{"c1": {
			"sha256:content/sha256:item/sha256:prompt/fake-judge@1/1": {Date: "2026-12-09", Evidence: evidence, Verdict: bar.GradePass},
		}}}
		g := bar.Grades(st, "sha256:content", req.Quotable, items, nil)["c1"]
		if g.Verdict != bar.GradePass {
			t.Errorf("%s: read as %q, want pass", name, g.Verdict)
		}
	}
}
