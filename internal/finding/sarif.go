package finding

import "sort"

// The SARIF 2.1.0 subset Cairn writes, by hand with the standard library.
// Field order is the struct order, so the output is byte-stable.

const (
	sarifVersion = "2.1.0"
	sarifSchema  = "https://json.schemastore.org/sarif-2.1.0.json"

	// FingerprintKey names the partial fingerprint; the number is the
	// fingerprint scheme, not the hash version.
	FingerprintKey = "cairn/v1"
)

type sarifLog struct {
	Schema  string     `json:"$schema"`
	Version string     `json:"version"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool    sarifTool     `json:"tool"`
	Results []sarifResult `json:"results"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name  string      `json:"name"`
	Rules []sarifRule `json:"rules"`
}

type sarifRule struct {
	ID string `json:"id"`
}

type sarifResult struct {
	RuleID              string            `json:"ruleId"`
	Level               string            `json:"level"`
	Message             sarifText         `json:"message"`
	Locations           []sarifLocation   `json:"locations"`
	PartialFingerprints map[string]string `json:"partialFingerprints"`
	Properties          sarifProperties   `json:"properties"`
}

type sarifText struct {
	Text string `json:"text"`
}

type sarifLocation struct {
	PhysicalLocation sarifPhysical `json:"physicalLocation"`
}

type sarifPhysical struct {
	ArtifactLocation sarifArtifact `json:"artifactLocation"`
	Region           *sarifRegion  `json:"region,omitempty"`
}

type sarifArtifact struct {
	URI string `json:"uri"`
}

type sarifRegion struct {
	StartLine int `json:"startLine"`
}

type sarifProperties struct {
	Layer   string `json:"layer"`
	Bar     string `json:"bar,omitempty"`
	Section string `json:"section,omitempty"`
	Fix     string `json:"fix,omitempty"`
	Ratchet string `json:"ratchet,omitempty"`
	Source  string `json:"source,omitempty"`
}

func renderSARIF(fs []Finding) ([]byte, error) {
	results := []sarifResult{}
	ids := map[string]bool{}
	for _, f := range fs {
		ids[f.Rule] = true
		loc := sarifPhysical{ArtifactLocation: sarifArtifact{URI: f.Doc}}
		if f.Region.Line > 0 {
			loc.Region = &sarifRegion{StartLine: f.Region.Line}
		}
		results = append(results, sarifResult{
			RuleID:              f.Rule,
			Level:               sarifLevel(f.Level),
			Message:             sarifText{f.Message},
			Locations:           []sarifLocation{{loc}},
			PartialFingerprints: map[string]string{FingerprintKey: f.Fingerprint},
			Properties: sarifProperties{
				Layer: f.Layer, Bar: f.Bar, Section: f.Region.Section,
				Fix: f.Fix, Ratchet: f.Ratchet, Source: f.Source,
			},
		})
	}
	rules := []sarifRule{}
	for id := range ids {
		rules = append(rules, sarifRule{id})
	}
	sort.Slice(rules, func(i, j int) bool { return rules[i].ID < rules[j].ID })
	return marshal(sarifLog{
		Schema:  sarifSchema,
		Version: sarifVersion,
		Runs: []sarifRun{{
			Tool:    sarifTool{sarifDriver{Name: "cairn", Rules: rules}},
			Results: results,
		}},
	})
}

// sarifLevel maps a finding level to the three SARIF levels that matter; a
// missing level is a warning.
func sarifLevel(level string) string {
	switch level {
	case "error", "note":
		return level
	}
	return "warning"
}
