package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// difference is one place where the worked example in the architecture and
// the structure-bar golden are known to differ, with the reason. The example
// lines must occur in the example exactly once, in order, and are replaced by
// the golden lines before the two are compared.
type difference struct {
	reason  string
	example []string
	golden  []string
}

// knownDifferences are what the architecture's worked example shows that a
// structure-bar check of the fixture cannot, or shows differently. When the
// example or the output changes so that one no longer applies, the test fails
// and the entry goes.
var knownDifferences = []difference{
	{
		reason:  "the example asks for the substance bar; until grading exists the golden checks the structure bar",
		example: []string{"Bar        substance   (includes structure)"},
		golden:  []string{"Bar        structure"},
	},
	{
		reason:  "the fixture has no state file for the document, so nothing is attested",
		example: []string{"Attested   structure at 2026-11-27 (current content), substance never"},
		golden:  []string{"Attested   structure never"},
	},
	{
		reason:  "the fixture's standard contract replaces version and last_updated, so they pass in the type layer, not the universal one",
		example: []string{"  pass   placeholder, empty-section, metadata (version, last_updated)"},
		golden:  []string{"  pass   placeholder, empty-section"},
	},
	{
		reason:  "a finding prints its place on the first line and the rule's message and fix below it; the example abridges the message to \"112 words\" and shows no fix",
		example: []string{`  note   paragraph-length   "Review Turnaround", line 58, 112 words   [advisory]`},
		golden: []string{
			`  note   paragraph-length   "Review Turnaround", line 58   [advisory]`,
			"         Split a paragraph of more than 100 words. The paragraph has 112 words, over 100.",
			"         fix: split the paragraph",
		},
	},
	{
		reason:  "the fixture uses the handbook pack, whose rules form their own layer; the example's model has no pack",
		example: []string{"tier: canonical"},
		golden: []string{
			"pack: handbook",
			"  pass   id-header-format, owner-required, title-link-syntax, banned-terms",
			"",
			"tier: canonical",
		},
	},
	{
		reason:  "the fixture's standard contract also has requirement-level-case and the two metadata fields, which pass; the example lists sections only",
		example: []string{"  pass   sections scope, values, requirements"},
		golden:  []string{"  pass   requirement-level-case, metadata (version, last_updated), sections scope, values, requirements"},
	},
	{
		reason: "criteria belong to the substance bar and grading is not built yet",
		example: []string{
			"  FAIL   prescriptive-precision   criterion, graded 2026-12-09, judge example-model-1 (fresh subagent)",
			`         evidence: "Teams should consider reviewing changes promptly."   "Requirements", line 112`,
			`         fix: state the requirement level and the parameter, then: cairn grade "<path>"`,
		},
		golden: nil,
	},
}

// TestWorkedExample compares the worked example in docs/architecture.md with
// the structure-bar golden of the same document, from the header through the
// relationships layer. Drift and the substance verdict come in later
// increments, so the lines after relationships are not compared.
func TestWorkedExample(t *testing.T) {
	example := workedExample(t)
	got, err := os.ReadFile(filepath.Join("..", "..", "testdata", "golden", "check", "code-review-structure.txt"))
	if err != nil {
		t.Fatal(err)
	}
	want := throughRelationships(t, "golden", strings.Split(string(got), "\n"))
	have := throughRelationships(t, "example", example)

	for _, d := range knownDifferences {
		at, n := -1, 0
		for i := range have {
			if i+len(d.example) <= len(have) && strings.Join(have[i:i+len(d.example)], "\n") == strings.Join(d.example, "\n") {
				at, n = i, n+1
			}
		}
		if n != 1 {
			t.Errorf("known difference %q: the example has its lines %d times, want once; remove or correct it", d.reason, n)
			continue
		}
		have = append(append(append([]string(nil), have[:at]...), d.golden...), have[at+len(d.example):]...)
	}
	if strings.Join(have, "\n") != strings.Join(want, "\n") {
		t.Errorf("the worked example, with the known differences applied, differs from the golden:\n--- example\n%s\n--- golden\n%s",
			strings.Join(have, "\n"), strings.Join(want, "\n"))
	}
}

// workedExample returns the lines of the fenced block after "### Worked
// example" in the architecture, without the command line and the blank line
// after it.
func workedExample(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "architecture.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(b), "\n### Worked example\n")
	if !ok {
		t.Fatal(`docs/architecture.md has no "### Worked example" heading`)
	}
	_, rest, ok = strings.Cut(rest, "```\n")
	if !ok {
		t.Fatal("no fenced block after the worked example heading")
	}
	block, _, ok := strings.Cut(rest, "```\n")
	if !ok {
		t.Fatal("the worked example's fenced block is not closed")
	}
	lines := strings.Split(block, "\n")
	if len(lines) < 2 || !strings.HasPrefix(lines[0], "$ cairn check ") || lines[1] != "" {
		t.Fatalf("the worked example does not start with the command and a blank line: %q", lines[:min(2, len(lines))])
	}
	return lines[2:]
}

// throughRelationships cuts lines after the relationships layer: the
// "relationships" heading and the lines up to the next blank line.
func throughRelationships(t *testing.T, what string, lines []string) []string {
	t.Helper()
	for i, l := range lines {
		if l != "relationships" {
			continue
		}
		j := i + 1
		for j < len(lines) && lines[j] != "" {
			j++
		}
		return lines[:j]
	}
	t.Fatalf("the %s has no relationships layer", what)
	return nil
}
