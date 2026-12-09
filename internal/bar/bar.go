package bar

import (
	"fmt"
	"sort"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/finding"
)

// None is the bar a lowering names to take away every bar met.
const None = "none"

// NotGraded is the message of a criterion with no grade for the current
// content.
const NotGraded = "not graded"

// NotApplicablePrefix opens the reason of a criterion read as GradeNA, whether
// its test said so or a person's override did.
const NotApplicablePrefix = "not applicable: "

// The grade verdicts a criterion can have. GradeNA is never in a grade record
// and never a judge's: Grades derives it from the caller's applicability test
// on every read, or reads it from a named override, and it meets the bar.
const (
	GradePass    = "pass"
	GradeFail    = "fail"
	GradeUnknown = "unknown"
	GradeNA      = "n/a"
)

// SourceJudge is the source of the finding a criterion makes.
const SourceJudge = "judge"

// Input is what a verdict is decided from.
type Input struct {
	// Doc is the document path, root-relative and slash-separated.
	Doc string
	// Bars are the bar names of the model, lowest first.
	Bars []string
	// Bar is the bar asked about.
	Bar string
	// Findings are what the rule runner returned for the document at Bar,
	// advisory findings included.
	Findings []finding.Finding
	// Items are the rules and criteria of the document's contract, the
	// relationship rules the model implies included. Other kinds are
	// ignored.
	Items []contract.Item
	// Grades maps a criterion id to its grade for the current content, as
	// Grades reads it. A criterion missing from it is not graded.
	Grades map[string]Grade
	// Tolerated maps a rule id to the number of its findings accepted.
	Tolerated map[string]int
}

// Result is the verdict for one document at one bar.
type Result struct {
	Bar  string
	Pass bool
	// Failing are the findings that fail the bar: rule findings no
	// tolerance covers, in the order given, then the criteria that are not
	// graded or not passed, in contract order.
	Failing []finding.Finding
	// Tolerated are the rule findings a tolerance covers.
	Tolerated []finding.Finding
	// Advisory are the findings of rules with no bar.
	Advisory []finding.Finding
	// Counts is the number of findings at the bar per rule id, tolerated or
	// not. Advisory findings and criteria are not counted.
	Counts map[string]int
	// NotApplicable are the criteria at the bar that read GradeNA, met with
	// no finding, in contract order.
	NotApplicable []string
}

// rank is the position of a bar in the model, -1 when it has none.
func rank(bars []string, name string) int {
	for i, b := range bars {
		if b == name {
			return i
		}
	}
	return -1
}

// applies says whether an item belongs to bar or a lower one. An advisory item
// never does.
func applies(bars []string, it contract.Item, bar string) bool {
	r := rank(bars, it.Bar)
	return r >= 0 && r <= rank(bars, bar)
}

// isRule says whether an item is one the rule runner checks.
func isRule(it contract.Item) bool {
	switch it.Kind {
	case contract.KindRule, contract.KindSection, contract.KindMetadata, contract.KindHeader:
		return true
	}
	return false
}

// ruleItem returns the rule item a finding came from. A finding with no such
// item (a check that could not run, drift) is not tolerable.
func ruleItem(items []contract.Item, f finding.Finding) (contract.Item, bool) {
	for _, it := range items {
		if isRule(it) && it.ID == f.Rule && it.Layer == f.Layer {
			return it, true
		}
	}
	return contract.Item{}, false
}

// Verdict decides whether the document meets in.Bar.
//
// See docs/architecture.md#bar-verdict.
func Verdict(in Input) (Result, error) {
	if rank(in.Bars, in.Bar) < 0 {
		return Result{}, fmt.Errorf("bar: %q is not a bar of the model", in.Bar)
	}
	res := Result{Bar: in.Bar, Counts: counts(in)}
	for _, f := range in.Findings {
		switch {
		case f.Bar == "":
			res.Advisory = append(res.Advisory, f)
		case rank(in.Bars, f.Bar) > rank(in.Bars, in.Bar):
			// Not at this bar: the runner should not have returned it.
		case tolerable(in.Items, f) && res.Counts[f.Rule] <= in.Tolerated[f.Rule]:
			res.Tolerated = append(res.Tolerated, f)
		default:
			res.Failing = append(res.Failing, f)
		}
	}
	failing, na := criteria(in)
	res.Failing = append(res.Failing, failing...)
	res.NotApplicable = na
	res.Pass = len(res.Failing) == 0
	return res, nil
}

func tolerable(items []contract.Item, f finding.Finding) bool {
	_, ok := ruleItem(items, f)
	return ok
}

// counts is the number of findings at the bar per rule id.
func counts(in Input) map[string]int {
	n := map[string]int{}
	for _, f := range in.Findings {
		if f.Bar == "" || rank(in.Bars, f.Bar) > rank(in.Bars, in.Bar) {
			continue
		}
		n[f.Rule]++
	}
	return n
}

// criteria returns a finding for every criterion at the bar that has not
// passed, and the ids of those that read GradeNA, which are met. Criteria are
// not run here: the grade is read. A criterion with no grade for the current
// content is "not graded" and fails the bar with the fix to grade it.
//
// See docs/architecture.md#bar-verdict.
func criteria(in Input) (out []finding.Finding, notApplicable []string) {
	for _, it := range in.Items {
		if it.Kind != contract.KindCriterion || !applies(in.Bars, it, in.Bar) {
			continue
		}
		f := finding.Finding{
			Rule:        it.ID,
			Layer:       it.Layer,
			Bar:         it.Bar,
			Level:       "error",
			Doc:         in.Doc,
			Fix:         fmt.Sprintf("run cairn grade %q", in.Doc),
			Fingerprint: finding.Fingerprint(in.Doc, it.ID, "", it.ID),
			Source:      SourceJudge,
		}
		g, ok := in.Grades[it.ID]
		switch {
		case ok && g.Verdict == GradePass:
			continue
		case ok && g.Verdict == GradeNA:
			notApplicable = append(notApplicable, it.ID)
			continue
		case !ok:
			f.Message = NotGraded
		default:
			f.Message = g.message()
			f.Fix = "edit the document, then " + f.Fix
		}
		out = append(out, f)
	}
	return out, notApplicable
}

// checked is the item hash of every rule and criterion at the bar or below,
// by key: what an attestation records as contract_items.
func checked(bars []string, items []contract.Item, bar string) map[string]string {
	out := map[string]string{}
	for _, it := range items {
		if (isRule(it) || it.Kind == contract.KindCriterion) && applies(bars, it, bar) {
			out[it.Key()] = it.Hash
		}
	}
	return out
}

// sortedKeys returns the keys of m in order.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
