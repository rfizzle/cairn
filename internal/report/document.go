package report

import "github.com/rfizzle/cairn/internal/finding"

// Version is the report_version of the JSON a report writes. It changes when
// a field is renamed or removed, never when one is added.
const Version = 1

// The formats Render accepts.
const (
	FormatText     = "text"
	FormatMarkdown = "markdown"
	FormatJSON     = "json"
)

// Document is the whole standing of one document: what it is, which bar it
// has met, what stands at every bar, what was tolerated and why, what it
// cites and what cites it, and its history. It is data only; Render turns it
// into text, Markdown or JSON, and the command layer fills it from the same
// assessment `check` renders. Nothing here is stored.
//
// See docs/architecture.md#10-agent-surface.
type Document struct {
	// Date is the day of the report, from the clock the command was given.
	Date     string   `json:"date"`
	Identity Identity `json:"identity"`
	Bar      Standing `json:"bar"`
	// Bars hold what stands at each bar of the model, lowest first.
	Bars []BarFindings `json:"bars"`
	// Advisory are the findings of rules with no bar, once.
	Advisory   []finding.Finding `json:"advisory"`
	Tolerances []Tolerance       `json:"tolerances"`
	// NotGraded are the criteria at or below the target bar (the top bar
	// when there is none) that have no grade.
	NotGraded []Criterion `json:"not_graded"`
	// NotApplicable are the criteria at or below the target bar that do not
	// apply to the document, each with the reason as its Status. They are
	// left out of the score. The field is left out of the JSON while empty.
	NotApplicable []Criterion `json:"not_applicable,omitempty"`
	Cites         []Citation  `json:"cites"`
	CitedBy       []Citation  `json:"cited_by"`
	History       []Event     `json:"history"`
	// Score is nil for a type with no target; Identity.Target is then empty.
	Score *Score `json:"score"`
}

// Identity says what the document is.
type Identity struct {
	Path       string `json:"path"`
	Type       string `json:"type"`
	Tier       string `json:"tier"`
	Matched    string `json:"matched"`
	Orthogonal bool   `json:"orthogonal"`
	Tracked    bool   `json:"tracked"`
	Retired    bool   `json:"retired"`
}

// Standing is the bar a document has met and where that sits against the
// target of its type.
type Standing struct {
	// Met is the highest bar met, "none" when there is none.
	Met string `json:"met"`
	// Attestations are the bars attested, lowest first.
	Attestations []Attestation `json:"attestations"`
	// Target is the bar the type aims for, "" for none.
	Target string `json:"target"`
	// Position is bar.Standing's word: none, below, met or above. Empty when
	// the type has no target.
	Position string `json:"position"`
}

// Attestation is one recorded bar.
type Attestation struct {
	Bar  string `json:"bar"`
	Date string `json:"date"`
	By   string `json:"by"`
	// Current says the attestation was made on the content the document has
	// now.
	Current bool `json:"current_content"`
}

// BarFindings is what stands at one bar. Pass is the verdict for the bar and
// all the bars below it, so a bar can fail on a finding listed at a lower
// one; Findings and Tolerated are the findings of this bar alone, criteria
// not graded included.
type BarFindings struct {
	Bar       string            `json:"bar"`
	Pass      bool              `json:"pass"`
	Findings  []finding.Finding `json:"findings"`
	Tolerated []finding.Finding `json:"tolerated"`
}

// Tolerance is a count of findings of one rule accepted at one bar.
type Tolerance struct {
	Bar    string `json:"bar"`
	Rule   string `json:"rule"`
	Count  int    `json:"count"`
	Reason string `json:"reason"`
	By     string `json:"by"`
	Date   string `json:"date"`
}

// Criterion is a criterion of the contract with its question and its state.
type Criterion struct {
	ID       string `json:"id"`
	Layer    string `json:"layer"`
	Bar      string `json:"bar"`
	Question string `json:"question"`
	Status   string `json:"status"`
}

// Citation is one document on the far side of an edge: a document this one
// cites, or one that cites it.
type Citation struct {
	Path string `json:"path"`
	Kind string `json:"kind"`
	// Sections are the headings of the section holding the link, in
	// document order; for a citation of this document, the headings of the
	// citing document.
	Sections []string `json:"sections"`
}

// Event is one entry of the document's history.
type Event struct {
	Date   string `json:"date"`
	Event  string `json:"event"`
	Bar    string `json:"bar"`
	By     string `json:"by"`
	Reason string `json:"reason"`
}
