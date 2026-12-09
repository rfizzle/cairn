package report

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/finding"
)

func sample() Document {
	f := finding.Finding{Rule: "placeholder", Layer: "universal", Bar: "structure", Region: finding.Region{Section: "Scope", Line: 9},
		Message: `placeholder text "TODO"`, Fix: "remove or rewrite the matched text"}
	s := NewScore(ScoreInput{
		Bars: bars, Target: "structure",
		Items:   []Item{{ID: "placeholder", Layer: "universal", Bar: "structure"}, {ID: "owner", Layer: "pack:x", Bar: "structure"}},
		Failing: []finding.Finding{f},
	})
	return Document{
		Date:     "2026-12-09",
		Identity: Identity{Path: "Standards/A.md", Type: "standard", Tier: "canonical", Matched: `directory "Standards"`, Tracked: true},
		Bar:      Standing{Met: "none", Target: "structure", Position: "none"},
		Bars:     []BarFindings{{Bar: "structure", Findings: []finding.Finding{f}}, {Bar: "substance"}},
		Score:    &s,
	}
}

func TestRenderTextNamesTheScoreAndItsDirection(t *testing.T) {
	var b bytes.Buffer
	if err := Render(&b, FormatText, sample()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Document   Standards/A.md",
		"every blocking item met: no (1 failing)",
		"1. placeholder [universal]   weight 3, 1 finding   fix: remove or rewrite the matched text",
		"Tolerances   none",
		"History      none",
	} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("text lacks %q:\n%s", want, b.String())
		}
	}
}

// A document with criteria not graded leads with their count, then the share.
func TestRenderHeadlineLeadsWithWhatIsNotGraded(t *testing.T) {
	d := sample()
	d.Score.NotGraded = 2
	for _, format := range []string{FormatText, FormatMarkdown} {
		var b bytes.Buffer
		if err := Render(&b, format, d); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(b.String(), "2 criteria not graded; 50% of the graded weight met") {
			t.Errorf("%s:\n%s", format, b.String())
		}
	}
}

func TestRenderSaysATypeWithNoTargetHasNoScore(t *testing.T) {
	d := sample()
	d.Score = nil
	d.Bar.Target, d.Bar.Position = "", ""
	for _, format := range []string{FormatText, FormatMarkdown} {
		var b bytes.Buffer
		if err := Render(&b, format, d); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(b.String(), "none: type standard has no target bar") {
			t.Errorf("%s lacks the no-score line:\n%s", format, b.String())
		}
	}
}

func TestRenderJSONCarriesTheVersionAndNoNulls(t *testing.T) {
	var b bytes.Buffer
	if err := Render(&b, FormatJSON, Document{Identity: Identity{Path: "a.md"}}); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(b.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["report_version"] != float64(Version) {
		t.Errorf("report_version = %v", got["report_version"])
	}
	for _, k := range []string{"bars", "advisory", "tolerances", "not_graded", "cites", "cited_by", "history"} {
		if _, ok := got[k].([]any); !ok {
			t.Errorf("%s = %v, want a list", k, got[k])
		}
	}
	if v, ok := got["score"]; !ok || v != nil {
		t.Errorf("score = %v, want null with no target", v)
	}
}

func TestRenderRefusesAnUnknownFormat(t *testing.T) {
	if err := Render(&bytes.Buffer{}, "xml", sample()); err == nil {
		t.Error("Render accepted xml")
	}
}

func TestRenderMarkdownHasAHeadingPerSection(t *testing.T) {
	var b bytes.Buffer
	if err := Render(&b, FormatMarkdown, sample()); err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"# Report: Standards/A.md", "## Identity", "## Bar", "## Score", "## Findings at every bar", "## Tolerances", "## Criteria not graded", "## Cites", "## Cited by", "## History"} {
		if !strings.Contains(b.String(), h+"\n") {
			t.Errorf("markdown lacks %q", h)
		}
	}
}
