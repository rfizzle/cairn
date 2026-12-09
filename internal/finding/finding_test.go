package finding

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files")

func sample() ([]Finding, Summary) {
	doc := "Standards/Code Review.md"
	fs := []Finding{
		{
			Rule: "paragraph-length", Layer: "universal", Level: "note", Doc: doc,
			Region:      Region{Section: "Review Turnaround", Line: 58},
			Message:     "paragraph has 112 words, over 100",
			Fingerprint: Fingerprint(doc, "paragraph-length", "Review Turnaround", "Reviewers answer within a working day"),
			Source:      "deterministic",
		},
		{
			Rule: "missing-section", Layer: "type", Bar: "structure", Level: "error", Doc: doc,
			Message:     "required section \"Exceptions\" is missing <here> & now",
			Fix:         "add a \"## Exceptions\" section",
			Fingerprint: Fingerprint(doc, "missing-section", "", "exceptions"),
			Source:      "deterministic",
		},
		{
			Rule: "drift-suspect", Layer: "drift", Bar: "substance", Level: "warning", Doc: doc,
			Region:      Region{Section: "Values", Line: 41},
			Message:     "upstream \"Small Reversible Changes\" changed 1.3 -> 1.4",
			Fix:         "cairn confirm \"<path>\" --upstream \"<upstream path>\" --note \"...\"",
			Fingerprint: Fingerprint(doc, "drift-suspect", "Values", "Values/Small Reversible Changes.md"),
			Ratchet:     "warn",
			Source:      "deterministic",
		},
	}
	s := Summary{
		Document: doc, Type: "standard", Tier: "canonical", Bar: "substance",
		Verdict: "structure: FAIL (1 finding)      substance: FAIL (1 finding, 1 drift)",
	}
	return fs, s
}

func golden(t *testing.T, name, format string, fs []Finding, s Summary) {
	t.Helper()
	var buf bytes.Buffer
	if err := Render(&buf, format, fs, s); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("..", "..", "testdata", "golden", "render", name+"."+format)
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/finding/ -update)", err)
	}
	if !bytes.Equal(buf.Bytes(), want) {
		t.Errorf("%s differs from golden:\n--- got\n%s\n--- want\n%s", format, buf.Bytes(), want)
	}
}

func TestRenderGolden(t *testing.T) {
	fs, s := sample()
	for _, format := range []string{FormatText, FormatJSON, FormatSARIF} {
		t.Run("mixed/"+format, func(t *testing.T) { golden(t, "mixed", format, fs, s) })
		t.Run("clean/"+format, func(t *testing.T) {
			golden(t, "clean", format, nil, Summary{Document: s.Document, Verdict: "structure: PASS"})
		})
	}
}

func TestRenderUnknownFormat(t *testing.T) {
	if err := Render(&bytes.Buffer{}, "xml", nil, Summary{}); err == nil {
		t.Fatal("want an error for an unknown format")
	}
}

func TestSARIFCarriesFingerprint(t *testing.T) {
	fs, s := sample()
	var buf bytes.Buffer
	if err := Render(&buf, FormatSARIF, fs, s); err != nil {
		t.Fatal(err)
	}
	var log struct {
		Version string
		Runs    []struct {
			Results []struct {
				PartialFingerprints map[string]string
			}
		}
	}
	if err := json.Unmarshal(buf.Bytes(), &log); err != nil {
		t.Fatal(err)
	}
	if log.Version != "2.1.0" {
		t.Errorf("version = %q", log.Version)
	}
	for i, r := range log.Runs[0].Results {
		got := r.PartialFingerprints["cairn/v1"]
		if got != fs[i].Fingerprint || !strings.HasPrefix(got, "sha256:") {
			t.Errorf("result %d: cairn/v1 = %q, want %q", i, got, fs[i].Fingerprint)
		}
	}
}

// The fingerprint takes no line, so a finding whose text moved down keeps it.
func TestFingerprintIgnoresLine(t *testing.T) {
	doc, text := "Standards/Code Review.md", "Teams should consider reviewing changes promptly."
	before := Finding{Rule: "r", Doc: doc, Region: Region{Section: "Requirements", Line: 10}}
	after := before
	after.Region.Line = 11 // a blank line was inserted above the match
	before.Fingerprint = Fingerprint(before.Doc, before.Rule, before.Region.Section, text)
	after.Fingerprint = Fingerprint(after.Doc, after.Rule, after.Region.Section, text)
	if before.Fingerprint != after.Fingerprint {
		t.Errorf("fingerprint changed with the line: %s, %s", before.Fingerprint, after.Fingerprint)
	}
	if other := Fingerprint(doc, "r", "Requirements", text+"!"); other == before.Fingerprint {
		t.Error("fingerprint ignored the matched text")
	}
}
