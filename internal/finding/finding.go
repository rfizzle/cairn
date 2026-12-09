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
	Region      Region `json:"region,omitzero"` // left out when neither field is known
	Message     string `json:"message"`
	Fix         string `json:"fix,omitempty"`
	Fingerprint string `json:"fingerprint"`
	Ratchet     string `json:"ratchet,omitempty"` // block, warn or none; filled only in CI mode
	Source      string `json:"source,omitempty"`  // deterministic or judge
}

// Summary is what a rendering says around the findings. Every field is
// optional; an empty one is left out.
type Summary struct {
	Document string   `json:"document,omitempty"`
	Type     string   `json:"type,omitempty"`
	Matched  string   `json:"matched,omitempty"` // how the type was chosen, such as directory "Standards"
	Tier     string   `json:"tier,omitempty"`
	Bar      string   `json:"bar,omitempty"`
	Includes []string `json:"includes,omitempty"` // the lower bars Bar includes
	Attested string   `json:"attested,omitempty"`
	// Layers are the layers that were checked, in the order the text prints
	// them, each with what passed in it. A layer here with no finding and no
	// Pass prints that it has no rules. Findings of a layer not listed follow
	// the listed ones.
	Layers []Layer `json:"layers,omitempty"`
	// Explain is where each contract item came from, for --explain.
	Explain []Provenance `json:"explain,omitempty"`
	Verdict string       `json:"verdict,omitempty"` // the last line: the answer to the question asked
}

// Layer is one layer of a check and what passed in it.
type Layer struct {
	// Name is the layer as a Finding names it: universal, pack:<name>,
	// tier:<name>, type:<name>, relationships or drift.
	Name string `json:"layer"`
	// Pass lists, as the caller words it, what ran in the layer and found
	// nothing. Empty when nothing passed.
	Pass string `json:"pass,omitempty"`
	// NotApplicable are the criteria of the layer that do not apply to the
	// document, each with why, as the caller words it.
	NotApplicable []NotApplicable `json:"not_applicable,omitempty"`
}

// NotApplicable is a criterion that does not apply to a document, and why.
type NotApplicable struct {
	ID  string `json:"id"`
	Why string `json:"why"`
}

// Provenance says where one contract item came from and what shadowed it.
type Provenance struct {
	Kind  string `json:"kind"` // metadata, section, rule, criterion or header
	ID    string `json:"id"`
	Bar   string `json:"bar,omitempty"` // empty: advisory
	Layer string `json:"layer"`
	File  string `json:"file,omitempty"`
	Line  int    `json:"line,omitempty"`
	// ReplacedBy or DisabledBy names the later layer that shadowed the item,
	// as "<layer> <file>:<line>"; both are empty for a live item.
	ReplacedBy string `json:"replaced_by,omitempty"`
	DisabledBy string `json:"disabled_by,omitempty"`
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
