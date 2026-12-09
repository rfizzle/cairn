package ruletest

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/corpus"
	"github.com/rfizzle/cairn/internal/finding"
)

// lineRule reports the line holding "x". With lineInPrint it puts the line
// number into the fingerprint, which the suite must catch; with noFix it
// leaves the fix out.
type lineRule struct {
	lineInPrint, noFix bool
}

func (r lineRule) ID() string { return "x" }

func (r lineRule) Check(_ context.Context, d *corpus.Document, _ *corpus.Index) []finding.Finding {
	var out []finding.Finding
	for i, l := range strings.Split(d.Text, "\n") {
		if l != "x" {
			continue
		}
		text := "x"
		if r.lineInPrint {
			text = fmt.Sprint(i + 1)
		}
		f := finding.Finding{Rule: "x", Layer: "universal", Doc: d.Path, Region: finding.Region{Line: i + 1},
			Message: "x found", Fix: "remove x", Fingerprint: finding.Fingerprint(d.Path, "x", "", text), Source: "deterministic"}
		if r.noFix {
			f.Fix = ""
		}
		out = append(out, f)
	}
	return out
}

func fixture() Fixture {
	return Fixture{
		Files: map[string]string{"A.md": "# A\n\nText.\n\nx\n"},
		Doc:   "A.md", Layer: "universal", Bar: "",
	}
}

func broken(clauses []clause) map[string]string {
	out := map[string]string{}
	for _, c := range clauses {
		if len(c.problems) > 0 {
			out[c.name] = strings.Join(c.problems, "; ")
		}
	}
	return out
}

func TestSuitePassesAGoodRule(t *testing.T) {
	if got := broken(verify(lineRule{}, fixture())); len(got) != 0 {
		t.Fatalf("broken clauses: %v", got)
	}
}

func TestSuiteFailsABadRule(t *testing.T) {
	cases := []struct {
		name   string
		r      lineRule
		fx     func(Fixture) Fixture
		clause string
		want   string
	}{
		{"line in fingerprint", lineRule{lineInPrint: true}, nil, "Fingerprint/BlankLineAbove", "a blank line at line 5 changed the fingerprints"},
		{"no fix", lineRule{noFix: true}, nil, "Finding/Fields", "has no fix"},
		{"bar not copied", lineRule{}, func(f Fixture) Fixture { f.Bar = "structure"; return f }, "Finding/Bar", `bar "", want "structure"`},
		{"wrong layer", lineRule{}, func(f Fixture) Fixture { f.Layer = "type:x"; return f }, "Finding/Layer", `layer "universal", want "type:x"`},
		{"finds nothing", lineRule{}, func(f Fixture) Fixture { f.Files = map[string]string{"A.md": "# A\n"}; return f }, "Check/Finds", "found nothing in A.md"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fx := fixture()
			if c.fx != nil {
				fx = c.fx(fx)
			}
			got := broken(verify(c.r, fx))
			if !strings.Contains(got[c.clause], c.want) {
				t.Fatalf("clause %s = %q, want it to contain %q (all: %v)", c.clause, got[c.clause], c.want, got)
			}
		})
	}
}
