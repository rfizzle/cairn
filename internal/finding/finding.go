// Package finding holds the one shape every check produces, its fingerprint
// and its three renderings: text, JSON and SARIF 2.1.0.
//
// A Finding is data. This package decides nothing about what a finding means:
// the rule runner makes them, the bar verdict counts them, and the command
// layer picks a format. It imports nothing from the module but hash, so every
// other package may import it.
//
// See docs/architecture.md#finding-format.
package finding

import "github.com/rfizzle/cairn/internal/hash"

// Formats Render accepts.
const (
	FormatText  = "text"
	FormatJSON  = "json"
	FormatSARIF = "sarif"
)

// Region says where in a document a finding applies. Both fields are optional;
// Line is 1-based and zero means unknown. Line is for the reader and never
// enters the fingerprint.
type Region struct {
	Section string `json:"section,omitempty"`
	Line    int    `json:"line,omitempty"`
}

// Finding is one thing a check found in one document.
type Finding struct {
	Rule        string `json:"rule"`
	Layer       string `json:"layer"`
	Bar         string `json:"bar,omitempty"`   // empty: advisory
	Level       string `json:"level,omitempty"` // error, warning or note; presentation only
	Doc         string `json:"doc"`
	Region      Region `json:"region"`
	Message     string `json:"message"`
	Fix         string `json:"fix,omitempty"`
	Fingerprint string `json:"fingerprint"`
	Ratchet     string `json:"ratchet,omitempty"` // block, warn or none; filled only in CI mode
	Source      string `json:"source,omitempty"`  // deterministic or judge
}

// Summary is what a rendering says around the findings. Every field is
// optional; an empty one is left out.
type Summary struct {
	Document string `json:"document,omitempty"`
	Type     string `json:"type,omitempty"`
	Tier     string `json:"tier,omitempty"`
	Bar      string `json:"bar,omitempty"`
	Attested string `json:"attested,omitempty"`
	Verdict  string `json:"verdict,omitempty"` // the last line: the answer to the question asked
}

// Fingerprint is the identity of a finding: the document path, the rule id,
// the section id or heading ("" when there is none) and the matched text,
// which the caller has already passed through markdown.Normalize. It holds no
// line number, so a finding keeps its fingerprint when text above it moves.
//
// See docs/architecture.md#finding-format.
func Fingerprint(doc, rule, section, text string) string {
	return hash.Fingerprint(doc, rule, section, text)
}
