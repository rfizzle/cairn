package report

import (
	"sort"
)

// The rules whose findings the links section counts: a link that names no
// document, one that names several, and an edge that points to a later tier.
var linkRules = []string{"broken-link", "ambiguous-link", "hierarchy-upward"}

// Library is the standing of the whole library: how its documents sit against
// the targets of their types, what is required and missing, and which fixes
// would raise the score most. It is data only, built by NewLibrary from the
// document reports of the same assessments `check` renders, and stored
// nowhere. No share in it is an input to `check`, `ci`, `attest` or a bar.
//
// See docs/architecture.md#10-agent-surface.
type Library struct {
	// Date is the day of the report, from the clock the command was given.
	Date string `json:"date"`
	Name string `json:"name"`
	// Documents counts the documents that are not retired.
	Documents int `json:"documents"`
	Types     int `json:"types"`
	Retired   int `json:"retired"`

	Score     LibraryScore `json:"score"`
	ByType    []TypeRow    `json:"by_type"`
	Required  Required     `json:"required"`
	Direction []Direction  `json:"direction"`
	Short     []ShortDoc   `json:"short_of_target"`
	Links     []LinkRow    `json:"links"`
	// RetiredDocs are listed, never scored.
	RetiredDocs []string `json:"retired_documents"`
	// Suspect is reserved for the drift work and always empty today.
	Suspect []string `json:"suspect"`
}

// LibraryScore is the score of the library: the weights summed over the
// documents whose type has a target.
type LibraryScore struct {
	// WithTarget counts the documents whose type has a target bar.
	WithTarget int `json:"documents_with_target"`
	AtTarget   int `json:"documents_at_target"`
	MetWeight  int `json:"weight_met"`
	Weight     int `json:"weight"`
	// BlockingMet counts the documents for which every blocking item is met.
	BlockingMet int `json:"documents_blocking_met"`
	// NotGraded counts the criteria left out of the share.
	NotGraded int `json:"criteria_not_graded"`
	// DocumentsNotGraded counts the documents holding at least one of them.
	DocumentsNotGraded int `json:"documents_not_graded"`
	// NotApplicable counts the criteria that do not apply to their document.
	// They are left out of the share and are not counted as not graded. The
	// field is left out of the JSON while it is 0.
	NotApplicable int `json:"criteria_not_applicable,omitempty"`
}

// Percent is the share of the weight met, rounded down; 0 when no item counts.
func (s LibraryScore) Percent() int { return percent(s.MetWeight, s.Weight) }

func percent(met, total int) int {
	if total == 0 {
		return 0
	}
	return 100 * met / total
}

// TypeRow is one type of the model.
type TypeRow struct {
	Type      string `json:"type"`
	Tier      string `json:"tier"`
	Target    string `json:"target"`
	Documents int    `json:"documents"`
	// Standing counts the documents by bar.Standing; all zero without a target.
	None  int `json:"none"`
	Below int `json:"below"`
	Met   int `json:"met"`
	Above int `json:"above"`
	// MetWeight and Weight are the summed share of the type's documents.
	MetWeight int `json:"weight_met"`
	Weight    int `json:"weight"`
}

// Percent is the type's summed share.
func (r TypeRow) Percent() int { return percent(r.MetWeight, r.Weight) }

// Required is the outcome of the [[require]] entries.
type Required struct {
	Pass int           `json:"pass"`
	Fail int           `json:"fail"`
	Rows []RequiredRow `json:"rows"`
}

// RequiredRow is one [[require]] entry.
type RequiredRow struct {
	Pass bool   `json:"pass"`
	Type string `json:"type"`
	// Count says how many documents there are against what the entry allows.
	Count     string   `json:"count"`
	Documents []string `json:"documents"`
	Fix       string   `json:"fix"`
}

// Direction is one fix that would raise the library score, summed over the
// documents it fails in.
type Direction struct {
	Rule      string `json:"rule"`
	Layer     string `json:"layer"`
	Blocking  bool   `json:"blocking"`
	Weight    int    `json:"weight"`
	Documents int    `json:"documents"`
	Findings  int    `json:"findings"`
	Fix       string `json:"fix"`
}

// ShortDoc is a document short of the target of its type.
type ShortDoc struct {
	Path      string `json:"path"`
	Type      string `json:"type"`
	Target    string `json:"target"`
	Met       string `json:"met"`
	Position  string `json:"position"`
	MetWeight int    `json:"weight_met"`
	Weight    int    `json:"weight"`
	// TopRule and TopFix are the heaviest failing item, empty when only
	// criteria not graded stand between the document and its target.
	TopRule string `json:"top_rule"`
	TopFix  string `json:"top_fix"`
}

// Percent is the document's share.
func (d ShortDoc) Percent() int { return percent(d.MetWeight, d.Weight) }

// LinkRow counts the findings of one link rule across the library.
type LinkRow struct {
	Rule      string   `json:"rule"`
	Findings  int      `json:"findings"`
	Documents int      `json:"documents"`
	First     []string `json:"first"`
}

// TypeInfo is what the model says of a type.
type TypeInfo struct {
	Name, Tier, Target string
}

// LibraryInput is everything a library report is built from.
type LibraryInput struct {
	Date, Name string
	Types      []TypeInfo
	// Docs are the document reports of every document, retired ones included.
	Docs     []Document
	Required Required
}

type dirKey struct{ rule, layer string }

// countLinks adds the link-rule findings of one document to the counts.
func countLinks(d Document, findings map[string]int, docs map[string][]string) {
	for _, b := range d.Bars {
		for _, f := range b.Findings {
			for _, r := range linkRules {
				if f.Rule != r {
					continue
				}
				findings[r]++
				if got := docs[r]; len(got) == 0 || got[len(got)-1] != d.Identity.Path {
					docs[r] = append(got, d.Identity.Path)
				}
			}
		}
	}
}

// addFixes sums one document's failing items into the direction.
func addFixes(dirs map[dirKey]*Direction, fixes []Fix) {
	for _, f := range fixes {
		k := dirKey{f.Rule, f.Layer}
		x := dirs[k]
		if x == nil {
			x = &Direction{Rule: f.Rule, Layer: f.Layer, Fix: f.Fix}
			dirs[k] = x
		}
		x.Weight += f.Weight
		x.Documents++
		x.Findings += f.Findings
		x.Blocking = x.Blocking || f.Blocking
	}
}

// NewLibrary builds the library report from the document reports, so the two
// forms use one set of numbers. The result is the same for the same input.
func NewLibrary(in LibraryInput) Library {
	lib := Library{
		Date: in.Date, Name: in.Name, Types: len(in.Types), Required: in.Required,
		ByType: []TypeRow{}, Direction: []Direction{}, Short: []ShortDoc{}, Links: []LinkRow{},
		RetiredDocs: []string{}, Suspect: []string{},
	}
	rows := map[string]*TypeRow{}
	for _, t := range in.Types {
		rows[t.Name] = &TypeRow{Type: t.Name, Tier: t.Tier, Target: t.Target}
	}
	dirs := map[dirKey]*Direction{}
	linkFindings := map[string]int{}
	linkDocs := map[string][]string{}

	for _, d := range in.Docs {
		if d.Identity.Retired {
			lib.RetiredDocs = append(lib.RetiredDocs, d.Identity.Path)
			continue
		}
		lib.Documents++
		row := rows[d.Identity.Type]
		if row == nil {
			row = &TypeRow{Type: d.Identity.Type, Tier: d.Identity.Tier, Target: d.Bar.Target}
			rows[row.Type] = row
		}
		row.Documents++
		countLinks(d, linkFindings, linkDocs)
		s := d.Score
		if s == nil {
			continue
		}
		lib.Score.WithTarget++
		lib.Score.MetWeight += s.MetWeight
		lib.Score.Weight += s.TotalWeight
		lib.Score.NotGraded += s.NotGraded
		if s.NotGraded > 0 {
			lib.Score.DocumentsNotGraded++
		}
		lib.Score.NotApplicable += s.NotApplicable
		row.MetWeight += s.MetWeight
		row.Weight += s.TotalWeight
		if s.BlockingMet {
			lib.Score.BlockingMet++
		}
		switch d.Bar.Position {
		case "met":
			row.Met++
			lib.Score.AtTarget++
		case "above":
			row.Above++
			lib.Score.AtTarget++
		case "below":
			row.Below++
		default:
			row.None++
		}
		if d.Bar.Position != "met" && d.Bar.Position != "above" {
			short := ShortDoc{
				Path: d.Identity.Path, Type: d.Identity.Type, Target: d.Bar.Target, Met: d.Bar.Met,
				Position: d.Bar.Position, MetWeight: s.MetWeight, Weight: s.TotalWeight,
			}
			if len(s.Fixes) > 0 {
				short.TopRule, short.TopFix = s.Fixes[0].Rule, s.Fixes[0].Fix
			}
			lib.Short = append(lib.Short, short)
		}
		addFixes(dirs, s.Fixes)
	}

	for _, t := range in.Types {
		lib.ByType = append(lib.ByType, *rows[t.Name])
	}
	sort.Slice(lib.ByType, func(i, j int) bool { return lib.ByType[i].Type < lib.ByType[j].Type })
	sort.Strings(lib.RetiredDocs)
	lib.Retired = len(lib.RetiredDocs)

	for _, x := range dirs {
		lib.Direction = append(lib.Direction, *x)
	}
	sort.Slice(lib.Direction, func(i, j int) bool {
		a, b := lib.Direction[i], lib.Direction[j]
		switch {
		case a.Weight != b.Weight:
			return a.Weight > b.Weight
		case a.Documents != b.Documents:
			return a.Documents > b.Documents
		case a.Rule != b.Rule:
			return a.Rule < b.Rule
		}
		return a.Layer < b.Layer
	})

	// Worst first: the smallest share, compared without division.
	sort.Slice(lib.Short, func(i, j int) bool {
		a, b := lib.Short[i], lib.Short[j]
		if l, r := a.MetWeight*b.Weight, b.MetWeight*a.Weight; l != r && a.Weight > 0 && b.Weight > 0 {
			return l < r
		}
		if (a.Weight == 0) != (b.Weight == 0) {
			return a.Weight == 0
		}
		return a.Path < b.Path
	})

	for _, r := range linkRules {
		docs := linkDocs[r]
		first := docs
		if len(first) > 3 {
			first = first[:3]
		}
		if first == nil {
			first = []string{}
		}
		lib.Links = append(lib.Links, LinkRow{Rule: r, Findings: linkFindings[r], Documents: len(docs), First: first})
	}
	if lib.Required.Rows == nil {
		lib.Required.Rows = []RequiredRow{}
	}
	for i := range lib.Required.Rows {
		if lib.Required.Rows[i].Documents == nil {
			lib.Required.Rows[i].Documents = []string{}
		}
	}
	return lib
}
