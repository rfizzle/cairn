package state

import (
	"encoding/json"
	"fmt"
)

// Doc is the state of one document.
type Doc struct {
	HashVersion int `json:"hash_version"`
	// ContentHash is the content last seen by a writing command; move
	// following matches on it.
	ContentHash string                        `json:"content_hash"`
	Bars        Bars                          `json:"bars"`
	Pins        map[string]Pin                `json:"pins,omitempty"`      // upstream path to pin
	Grades      map[string]map[string]Verdict `json:"grades,omitempty"`    // criterion to key to verdict
	Overrides   map[string]Override           `json:"overrides,omitempty"` // criterion to override
	History     []Event                       `json:"history"`
}

// Bars is the highest bar met and the attestation behind each bar attested.
// In the file the bar names are siblings of "met".
type Bars struct {
	Met   string // "" when none
	Level map[string]Attestation
}

// Attestation records that a document met a bar.
type Attestation struct {
	ContentHash   string            `json:"content_hash"`
	ContractItems map[string]string `json:"contract_items"` // item id to item hash
	Date          string            `json:"date"`
	By            string            `json:"by"`
	Tolerated     map[string]int    `json:"tolerated"`
}

// Pin records which revision of an upstream a document was written against.
type Pin struct {
	Version   string     `json:"version,omitempty"`
	NormHash  string     `json:"norm_hash"`
	Commit    string     `json:"commit,omitempty"`
	Confirmed string     `json:"confirmed"`
	By        string     `json:"by"`
	Note      string     `json:"note,omitempty"`
	Deviation *Deviation `json:"deviation,omitempty"`
}

// Deviation is an intentional disagreement with an upstream revision.
type Deviation struct {
	Reason string `json:"reason"`
	By     string `json:"by"`
	Date   string `json:"date"`
}

// Verdict is a stored grade for one criterion. Its key in Grades says which
// content, criterion item, prompt, judge and run it is for:
// <content_hash>/<item_hash>/<prompt_hash>/<judge>/<run>.
//
// See docs/architecture.md#cache.
type Verdict struct {
	Date      string `json:"date"`
	Evidence  string `json:"evidence"`
	Note      string `json:"note"`
	Transport string `json:"transport"`
	Verdict   string `json:"verdict"` // pass, fail or unknown
}

// Override is a named decision that replaces a criterion's verdict for the
// content it was made on.
type Override struct {
	Verdict string `json:"verdict"`
	By      string `json:"by"`
	Date    string `json:"date"`
	Note    string `json:"note"`
	// ContentHash is left out only by an override written by hand or by a
	// binary older than the key; such an override counts for no content.
	ContentHash string `json:"content_hash,omitempty"`
}

// The history events of grading: one grade event for each criterion a judge
// graded, one override event for each override recorded or removed, and one
// redo event for each criterion whose stored runs grade --redo replaced.
const (
	EventGrade    = "grade"
	EventOverride = "override"
	EventRedo     = "redo"
)

// Event is one history entry.
type Event struct {
	Date             string `json:"date"`
	Event            string `json:"event"` // attest, lower, tolerate, grade, override, redo, confirm, deviate, adopt or move
	Bar              string `json:"bar,omitempty"`
	Criterion        string `json:"criterion,omitempty"`
	By               string `json:"by"`
	Reason           string `json:"reason,omitempty"`
	Judge            string `json:"judge,omitempty"`
	PromptTokens     int    `json:"prompt_tokens,omitempty"`
	CompletionTokens int    `json:"completion_tokens,omitempty"`
	// CachedPromptTokens is the part of PromptTokens served from a prompt cache.
	CachedPromptTokens int    `json:"cached_prompt_tokens,omitempty"`
	CostUSD            string `json:"cost_usd,omitempty"` // a decimal string
	// Replaced is, on a redo event, the verdicts of the runs it discarded, in
	// run order, joined by ", ".
	Replaced string `json:"replaced,omitempty"`
}

// UnmarshalJSON reads "met" and takes every other key as a bar name.
func (b *Bars) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*b = Bars{}
	for k, v := range raw {
		if k == "met" {
			if err := json.Unmarshal(v, &b.Met); err != nil {
				return fmt.Errorf("met: %w", err)
			}
			continue
		}
		var a Attestation
		if err := json.Unmarshal(v, &a); err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
		if b.Level == nil {
			b.Level = map[string]Attestation{}
		}
		b.Level[k] = a
	}
	return nil
}

// MarshalJSON is not used by Marshal, which lays the file out itself; it
// exists so a Doc encoded some other way still shows the bar names as
// siblings of "met".
func (b Bars) MarshalJSON() ([]byte, error) {
	m := make(map[string]any, len(b.Level)+1)
	for k, v := range b.Level {
		m[k] = v
	}
	m["met"] = b.Met
	return json.Marshal(m)
}
