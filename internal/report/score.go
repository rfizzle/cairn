package report

import (
	"sort"

	"github.com/rfizzle/cairn/internal/finding"
)

// The weight of a contract item in a score. A blocking item (one with a bar)
// counts for more than an advisory one (bar "none"). They are fixed here, not
// read from the model, a contract or a flag, so a score means the same in
// every repository. Weight never offsets a failed blocking item: the score
// says separately whether every blocking item is met.
//
// See docs/architecture.md#10-agent-surface.
const (
	WeightBlocking = 3
	WeightAdvisory = 1
)

// none is the bar of an advisory item.
const none = "none"

// The grades a criterion can hold, as the bar package spells them.
const (
	gradePass = "pass"
	gradeFail = "fail"
	gradeNA   = "n/a"
)

// Item is one rule or criterion of a document's contract, as the score reads
// it.
type Item struct {
	ID    string
	Layer string
	// Bar is a bar of the model, or "none" for an advisory item.
	Bar string
	// Criterion says the item is graded, not run.
	Criterion bool
}

// ScoreInput is everything a score is computed from. It holds plain data, so
// the same function scores a document whatever produced it.
type ScoreInput struct {
	// Bars are the bar names of the model, lowest first.
	Bars []string
	// Target is the bar the document's type aims for.
	Target string
	// Items are the rules and criteria of the contract.
	Items []Item
	// Failing are the findings that stand at the target bar: rule findings no
	// tolerance covers and the findings of criteria, as bar.Result.Failing
	// holds them, plus the advisory findings.
	Failing []finding.Finding
	// Tolerated are the rule findings a tolerance covers. An item whose only
	// findings are tolerated is met.
	Tolerated []finding.Finding
	// Grades maps a criterion id to "pass", "fail", "unknown" or "n/a". A
	// criterion missing from it, or unknown, is not graded; one that is n/a
	// does not apply and is left out of the share.
	Grades map[string]string
}

// Fix is one failing item and what to do about it: the direction of a score.
type Fix struct {
	Rule     string `json:"rule"`
	Layer    string `json:"layer"`
	Bar      string `json:"bar"`
	Blocking bool   `json:"blocking"`
	Weight   int    `json:"weight"`
	// Findings is the number of findings of the item that stand.
	Findings int    `json:"findings"`
	Fix      string `json:"fix"`
}

// Score is how much of the contract a document meets, up to the bar its type
// aims for. It is computed on demand from the findings check shows, stored
// nowhere, and never an input to a bar, check, ci or attest.
type Score struct {
	Target string `json:"target"`
	// Items counted in the share: those graded or run, up to the target.
	Met   int `json:"items_met"`
	Total int `json:"items"`
	// MetWeight and TotalWeight are the same items, each weighted by its
	// level.
	MetWeight   int `json:"weight_met"`
	TotalWeight int `json:"weight"`
	// BlockingMet is a plain yes or no: every blocking item up to the target
	// is met. A blocking criterion that is not graded is not met.
	BlockingMet bool `json:"blocking_met"`
	// BlockingFailing and BlockingNotGraded say why BlockingMet is false.
	BlockingFailing   int `json:"blocking_failing"`
	BlockingNotGraded int `json:"blocking_not_graded"`
	// NotGraded counts the criteria left out of the share.
	NotGraded int `json:"not_graded"`
	// NotApplicable counts the criteria that do not apply to the document.
	// They are left out of the share and are neither met nor not graded. The
	// field is left out of the JSON while it is 0.
	NotApplicable int `json:"not_applicable,omitempty"`
	// Tolerated counts the items met only because a tolerance covers their
	// findings.
	Tolerated int `json:"tolerated"`
	// Fixes are the failing items, heaviest first.
	Fixes []Fix `json:"fixes"`
}

// Percent is the share of the weight met, rounded down so that anything
// short of everything never reads as 100. It is 0 when no item counts.
func (s Score) Percent() int {
	if s.TotalWeight == 0 {
		return 0
	}
	return 100 * s.MetWeight / s.TotalWeight
}

func weight(bar string) int {
	if bar == none {
		return WeightAdvisory
	}
	return WeightBlocking
}

func rank(bars []string, name string) int {
	for i, b := range bars {
		if b == name {
			return i
		}
	}
	return -1
}

type itemKey struct{ rule, layer string }

// NewScore scores a document against its target. Every item at the target
// bar or below, and every advisory item, is in scope. A rule is met when no
// finding of it stands; a criterion when it is graded pass. A criterion that
// is not graded is left out of the share and counted on its own. A standing
// finding that belongs to no item of the contract (a check that could not
// run) is a blocking item that fails. The result is the same for the same
// input.
func NewScore(in ScoreInput) Score {
	s := Score{Target: in.Target, BlockingMet: true, Fixes: []Fix{}}
	limit := rank(in.Bars, in.Target)
	if limit < 0 {
		return s
	}
	standing := map[itemKey][]finding.Finding{}
	for _, f := range in.Failing {
		if f.Source == "judge" {
			continue // a criterion is read from its grade
		}
		k := itemKey{f.Rule, f.Layer}
		standing[k] = append(standing[k], f)
	}
	tolerated := map[itemKey]bool{}
	for _, f := range in.Tolerated {
		tolerated[itemKey{f.Rule, f.Layer}] = true
	}
	judged := map[itemKey]finding.Finding{}
	for _, f := range in.Failing {
		if f.Source == "judge" {
			judged[itemKey{f.Rule, f.Layer}] = f
		}
	}

	known := map[itemKey]bool{}
	for _, it := range in.Items {
		k := itemKey{it.ID, it.Layer}
		known[k] = true
		if it.Bar != none && (rank(in.Bars, it.Bar) < 0 || rank(in.Bars, it.Bar) > limit) {
			continue
		}
		w := weight(it.Bar)
		blocking := it.Bar != none
		if it.Criterion {
			switch in.Grades[it.ID] {
			case gradePass:
				s.count(w, true)
			case gradeFail:
				s.count(w, false)
				s.fail(blocking, Fix{Rule: it.ID, Layer: it.Layer, Bar: it.Bar, Blocking: blocking, Weight: w, Findings: 1, Fix: judged[k].Fix})
			case gradeNA:
				s.NotApplicable++
			default:
				s.NotGraded++
				if blocking {
					s.BlockingNotGraded++
					s.BlockingMet = false
				}
			}
			continue
		}
		if got := standing[k]; len(got) > 0 {
			s.count(w, false)
			s.fail(blocking, Fix{Rule: it.ID, Layer: it.Layer, Bar: it.Bar, Blocking: blocking, Weight: w, Findings: len(got), Fix: got[0].Fix})
			continue
		}
		s.count(w, true)
		if tolerated[k] {
			s.Tolerated++
		}
	}
	// A standing finding with no item at a bar in scope still fails it.
	var orphans []itemKey
	for k, fs := range standing {
		if !known[k] && fs[0].Bar != "" && rank(in.Bars, fs[0].Bar) >= 0 && rank(in.Bars, fs[0].Bar) <= limit {
			orphans = append(orphans, k)
		}
	}
	sort.Slice(orphans, func(i, j int) bool {
		if orphans[i].rule != orphans[j].rule {
			return orphans[i].rule < orphans[j].rule
		}
		return orphans[i].layer < orphans[j].layer
	})
	for _, k := range orphans {
		got := standing[k]
		s.count(WeightBlocking, false)
		s.fail(true, Fix{Rule: k.rule, Layer: k.layer, Bar: got[0].Bar, Blocking: true, Weight: WeightBlocking, Findings: len(got), Fix: got[0].Fix})
	}

	sort.SliceStable(s.Fixes, func(i, j int) bool {
		a, b := s.Fixes[i], s.Fixes[j]
		switch {
		case a.Weight != b.Weight:
			return a.Weight > b.Weight
		case a.Findings != b.Findings:
			return a.Findings > b.Findings
		case rank(in.Bars, a.Bar) != rank(in.Bars, b.Bar):
			return rank(in.Bars, a.Bar) < rank(in.Bars, b.Bar)
		case a.Rule != b.Rule:
			return a.Rule < b.Rule
		}
		return a.Layer < b.Layer
	})
	return s
}

// count adds one item to the share.
func (s *Score) count(w int, met bool) {
	s.Total++
	s.TotalWeight += w
	if met {
		s.Met++
		s.MetWeight += w
	}
}

// fail records a failing item as a fix, and a blocking one as a reason the
// blocking answer is no.
func (s *Score) fail(blocking bool, f Fix) {
	s.Fixes = append(s.Fixes, f)
	if blocking {
		s.BlockingFailing++
		s.BlockingMet = false
	}
}
