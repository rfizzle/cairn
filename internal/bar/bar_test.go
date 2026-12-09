package bar

import (
	"reflect"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/finding"
	"github.com/rfizzle/cairn/internal/hash"
	"github.com/rfizzle/cairn/internal/state"
)

const doc = "Standards/Testing.md"

var bars = []string{"structure", "substance"}

func items() []contract.Item {
	mk := func(id, kind, bar, layer string) contract.Item {
		return contract.Item{ID: id, Kind: kind, Bar: bar, Hash: "sha256:" + id, Origin: contract.Origin{Layer: layer}}
	}
	return []contract.Item{
		mk("placeholder", contract.KindRule, "structure", "universal"),
		mk("paragraph-length", contract.KindRule, "none", "universal"),
		mk("requirements", contract.KindSection, "structure", "type:standard"),
		mk("broken-link", contract.KindRule, "structure", "relationships"),
		mk("banned-terms", contract.KindRule, "structure", "pack:handbook"),
		mk("value-derivation", contract.KindCriterion, "substance", "type:standard"),
		mk("single-purpose", contract.KindCriterion, "substance", "universal"),
	}
}

func f(rule, layer, bar string) finding.Finding {
	return finding.Finding{Rule: rule, Layer: layer, Bar: bar, Doc: doc, Message: rule}
}

func placeholders(n int) []finding.Finding {
	var out []finding.Finding
	for range n {
		out = append(out, f("placeholder", "universal", "structure"))
	}
	return out
}

func input(b string, fs ...finding.Finding) Input {
	return Input{Doc: doc, Bars: bars, Bar: b, Findings: fs, Items: items()}
}

func rules(fs []finding.Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Rule+" "+f.Message)
	}
	return out
}

func TestVerdictPassesWithNoFindingAtTheBar(t *testing.T) {
	r, err := Verdict(input("structure", f("paragraph-length", "universal", "")))
	if err != nil {
		t.Fatal(err)
	}
	if !r.Pass || len(r.Advisory) != 1 || len(r.Failing) != 0 {
		t.Errorf("verdict = %+v, want a pass with one advisory finding", r)
	}
}

func TestVerdictFailsOnAFinding(t *testing.T) {
	r, _ := Verdict(input("structure", placeholders(2)...))
	if r.Pass || len(r.Failing) != 2 || r.Counts["placeholder"] != 2 {
		t.Errorf("verdict = %+v, want a fail with two placeholder findings", r)
	}
}

func TestVerdictToleranceCoversUpToItsCount(t *testing.T) {
	in := input("structure", placeholders(2)...)
	in.Tolerated = map[string]int{"placeholder": 2}
	if r, _ := Verdict(in); !r.Pass || len(r.Tolerated) != 2 {
		t.Errorf("at the count: %+v, want a pass with two tolerated", r)
	}
	in.Tolerated = map[string]int{"placeholder": 1}
	if r, _ := Verdict(in); r.Pass || len(r.Failing) != 2 {
		t.Errorf("above the count: %+v, want both findings failing", r)
	}
}

func TestVerdictCriteriaAtAHigherBarAreNotGraded(t *testing.T) {
	r, err := Verdict(input("substance"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"value-derivation not graded", "single-purpose not graded"}
	if r.Pass || !reflect.DeepEqual(rules(r.Failing), want) {
		t.Fatalf("failing = %v, want %v", rules(r.Failing), want)
	}
	for _, x := range r.Failing {
		if x.Fix != `run cairn grade "Standards/Testing.md"` || x.Bar != "substance" || x.Source != SourceJudge || x.Fingerprint == "" {
			t.Errorf("not graded finding = %+v", x)
		}
	}
	if r, _ := Verdict(input("structure")); !r.Pass {
		t.Errorf("structure has no criterion, want a pass: %+v", r)
	}
}

func TestVerdictReadsGrades(t *testing.T) {
	in := input("substance")
	in.Grades = map[string]Grade{
		"value-derivation": {Verdict: GradePass, Judge: "judge@1", Date: "2026-12-08"},
		"single-purpose":   {Verdict: GradeUnknown, Judge: "judge@1", Date: "2026-12-08"},
	}
	r, _ := Verdict(in)
	if want := []string{"single-purpose graded unknown by judge@1 on 2026-12-08"}; !reflect.DeepEqual(rules(r.Failing), want) {
		t.Errorf("failing = %v, want %v", rules(r.Failing), want)
	}
}

// unknown is never a pass, however it was reached: from the judge, from runs
// that disagree, from a quote not found, or from an override.
func TestVerdictNeverPassesUnknown(t *testing.T) {
	for name, g := range map[string]Grade{
		"judged":   {Verdict: GradeUnknown, Judge: "judge@1", Date: "2026-12-08"},
		"unquoted": {Verdict: GradeUnknown, Judge: "judge@1", Date: "2026-12-08", Unquoted: GradePass},
		"override": {Verdict: GradeUnknown, Date: "2026-12-08", Override: true, By: "Docs Guild", Note: "unsure"},
		"empty":    {},
	} {
		t.Run(name, func(t *testing.T) {
			in := input("substance")
			in.Grades = map[string]Grade{"value-derivation": {Verdict: GradePass}, "single-purpose": g}
			r, _ := Verdict(in)
			if r.Pass || len(r.Failing) != 1 || r.Failing[0].Rule != "single-purpose" {
				t.Errorf("verdict = %+v, want a fail on single-purpose", r)
			}
			out, err := Attest(nil, Request{Input: in, ContentHash: "sha256:c1", By: "Platform Team", Date: "2026-12-09"})
			if err != nil || out.Attested {
				t.Errorf("attested = %v, err = %v: unknown passed the bar", out.Attested, err)
			}
		})
	}
}

func TestVerdictUnknownBar(t *testing.T) {
	if _, err := Verdict(input("gold")); err == nil {
		t.Error("want an error for a bar the model does not define")
	}
}

func request(b string, fs ...finding.Finding) Request {
	return Request{Input: input(b, fs...), ContentHash: "sha256:c1", By: "Platform Team", Date: "2026-12-09"}
}

func TestAttestRefusesOnFindingsWithoutTolerate(t *testing.T) {
	out, err := Attest(nil, request("structure", placeholders(2)...))
	if err != nil {
		t.Fatal(err)
	}
	if out.Attested || out.Doc != nil || len(out.Failing) != 2 {
		t.Errorf("outcome = %+v, want a refusal with two findings", out)
	}
}

func TestAttestKeepsItemsOfTwoKindsWithOneID(t *testing.T) {
	req := request("structure")
	req.Items = []contract.Item{
		{ID: "purpose", Kind: contract.KindRule, Bar: "structure", Hash: "sha256:rule"},
		{ID: "purpose", Kind: contract.KindSection, Bar: "structure", Hash: "sha256:section"},
	}
	out, err := Attest(nil, req)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Attested {
		t.Fatalf("outcome = %+v, want attested", out)
	}
	want := map[string]string{"rule:purpose": "sha256:rule", "section:purpose": "sha256:section"}
	if got := out.Doc.Bars.Level["structure"].ContractItems; !reflect.DeepEqual(got, want) {
		t.Errorf("contract_items = %v, want %v", got, want)
	}
}

func TestAttestWritesContractItems(t *testing.T) {
	out, err := Attest(nil, request("structure", f("paragraph-length", "universal", "")))
	if err != nil {
		t.Fatal(err)
	}
	if !out.Attested {
		t.Fatalf("outcome = %+v, want attested", out)
	}
	a := out.Doc.Bars.Level["structure"]
	want := map[string]string{
		"rule:placeholder": "sha256:placeholder", "section:requirements": "sha256:requirements",
		"rule:broken-link": "sha256:broken-link", "rule:banned-terms": "sha256:banned-terms",
	}
	if !reflect.DeepEqual(a.ContractItems, want) {
		t.Errorf("contract_items = %v, want %v (no advisory rule, no criterion above the bar)", a.ContractItems, want)
	}
	if out.Doc.Bars.Met != "structure" || a.ContentHash != "sha256:c1" || a.By != "Platform Team" || a.Date != "2026-12-09" {
		t.Errorf("state = %+v", out.Doc)
	}
	if out.Doc.HashVersion != hash.HashVersion || out.Doc.ContentHash != "sha256:c1" {
		t.Errorf("hash_version and content_hash = %d %s", out.Doc.HashVersion, out.Doc.ContentHash)
	}
	wantEv := []state.Event{{Date: "2026-12-09", Event: EventAttest, Bar: "structure", By: "Platform Team"}}
	if !reflect.DeepEqual(out.Doc.History, wantEv) {
		t.Errorf("history = %+v", out.Doc.History)
	}
}

func TestAttestToleratesWithAReasonAtTheActualCount(t *testing.T) {
	req := request("structure", placeholders(2)...)
	req.Tolerate = map[string]int{"placeholder": 5}
	if _, err := Attest(nil, req); err == nil {
		t.Fatal("want an error: a tolerance needs a reason")
	}
	req.Reason = "migrating"
	out, err := Attest(nil, req)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Attested || !reflect.DeepEqual(out.Doc.Bars.Level["structure"].Tolerated, map[string]int{"placeholder": 2}) {
		t.Fatalf("outcome = %+v, want placeholder tolerated at 2", out)
	}
	if ev := out.Doc.History[0]; ev.Reason != "migrating" {
		t.Errorf("history = %+v, want the reason", ev)
	}
	req.Tolerate = map[string]int{"placeholder": 1}
	if out, _ := Attest(nil, req); out.Attested || len(out.Refusals) != 1 {
		t.Errorf("tolerate below the count: %+v, want a refusal", out)
	}
}

func TestAttestTolerancesLowerButNeverRise(t *testing.T) {
	req := request("structure", placeholders(3)...)
	req.Tolerate, req.Reason = map[string]int{"placeholder": 3}, "migrating"
	first, err := Attest(nil, req)
	if err != nil || !first.Attested {
		t.Fatalf("first attest: %+v %v", first, err)
	}
	// Lower: two findings left, no --tolerate needed, the count shrinks.
	second, err := Attest(first.Doc, request("structure", placeholders(2)...))
	if err != nil || !second.Attested {
		t.Fatalf("second attest: %+v %v", second, err)
	}
	if got := second.Doc.Bars.Level["structure"].Tolerated; !reflect.DeepEqual(got, map[string]int{"placeholder": 2}) {
		t.Errorf("tolerated = %v, want lowered to 2", got)
	}
	// Rise: three findings again, refused even with --tolerate.
	req = request("structure", placeholders(3)...)
	req.Tolerate, req.Reason = map[string]int{"placeholder": 3}, "more"
	third, err := Attest(second.Doc, req)
	if err != nil {
		t.Fatal(err)
	}
	if third.Attested || len(third.Refusals) != 1 || !strings.Contains(third.Refusals[0], "never rises") {
		t.Errorf("third attest = %+v, want a refusal because the count rose", third)
	}
	// Fixed: no finding left, the tolerance goes.
	fourth, _ := Attest(second.Doc, request("structure"))
	if got := fourth.Doc.Bars.Level["structure"].Tolerated; len(got) != 0 {
		t.Errorf("tolerated = %v, want none", got)
	}
}

func TestAttestChangedRuleMayBeToleratedAgain(t *testing.T) {
	req := request("structure", placeholders(1)...)
	req.Tolerate, req.Reason = map[string]int{"placeholder": 1}, "r"
	first, _ := Attest(nil, req)
	req = request("structure", placeholders(2)...)
	req.Items[0].Hash = "sha256:changed"
	req.Tolerate, req.Reason = map[string]int{"placeholder": 2}, "contract moved"
	out, err := Attest(first.Doc, req)
	if err != nil || !out.Attested {
		t.Errorf("outcome = %+v %v, want a changed rule tolerated anew", out, err)
	}
}

func TestAttestRefusesToTolerateWhatIsNotARule(t *testing.T) {
	for _, id := range []string{"value-derivation", "exec-failed", "drift-suspect"} {
		req := request("structure")
		req.Tolerate, req.Reason = map[string]int{id: 1}, "r"
		if _, err := Attest(nil, req); err == nil {
			t.Errorf("--tolerate %s: want an error", id)
		}
	}
	// A check that could not run is never tolerated, even by adoption.
	out, err := Adopt(nil, request("structure", f("exec-failed", "pack:handbook", "structure")))
	if err != nil || out.Attested {
		t.Errorf("adopt with exec-failed = %+v %v, want a refusal", out, err)
	}
}

func TestAttestHigherBarFailsWithNotGraded(t *testing.T) {
	out, err := Attest(nil, request("substance"))
	if err != nil {
		t.Fatal(err)
	}
	if out.Attested || len(out.Failing) != 2 || out.Failing[0].Message != NotGraded {
		t.Errorf("outcome = %+v, want not graded criteria failing the bar", out)
	}
}

func TestAttestKeepsAHigherMetBar(t *testing.T) {
	st := &state.Doc{HashVersion: hash.HashVersion, Bars: state.Bars{Met: "substance", Level: map[string]state.Attestation{"substance": {}}}}
	out, _ := Attest(st, request("structure"))
	if out.Doc.Bars.Met != "substance" || len(out.Doc.Bars.Level) != 2 {
		t.Errorf("bars = %+v, want substance still met", out.Doc.Bars)
	}
	if st.Bars.Level["structure"].Date != "" || len(st.History) != 0 {
		t.Error("Attest changed the state it was given")
	}
}

func TestAdoptToleratesCurrentCounts(t *testing.T) {
	fs := append(placeholders(2), f("requirements", "type:standard", "structure"), f("paragraph-length", "universal", ""))
	out, err := Adopt(nil, request("structure", fs...))
	if err != nil || !out.Attested {
		t.Fatalf("adopt = %+v %v", out, err)
	}
	a := out.Doc.Bars.Level["structure"]
	if !reflect.DeepEqual(a.Tolerated, map[string]int{"placeholder": 2, "requirements": 1}) || a.By != AdoptionBy {
		t.Errorf("attestation = %+v", a)
	}
	if ev := out.Doc.History[0]; ev.By != AdoptionBy || ev.Reason != AdoptionReason || ev.Event != EventAttest {
		t.Errorf("history = %+v", ev)
	}
}

func attested(t *testing.T) *state.Doc {
	t.Helper()
	st := &state.Doc{HashVersion: hash.HashVersion, Bars: state.Bars{Met: "substance", Level: map[string]state.Attestation{
		"structure": {Date: "2026-11-27"}, "substance": {Date: "2026-12-01"},
	}}}
	return st
}

func TestLowerWritesAHistoryEntry(t *testing.T) {
	d, err := Lower(attested(t), Lowering{Bars: bars, To: "structure", By: "Platform Team", Reason: "criteria changed", Date: "2026-12-09"})
	if err != nil {
		t.Fatal(err)
	}
	if d.Bars.Met != "structure" || len(d.Bars.Level) != 1 {
		t.Errorf("bars = %+v, want structure met and the substance attestation gone", d.Bars)
	}
	want := []state.Event{{Date: "2026-12-09", Event: EventLower, Bar: "structure", By: "Platform Team", Reason: "criteria changed"}}
	if !reflect.DeepEqual(d.History, want) {
		t.Errorf("history = %+v, want %+v", d.History, want)
	}
	d, err = Lower(attested(t), Lowering{Bars: bars, To: None, By: "P", Reason: "r", Date: "2026-12-09"})
	if err != nil || d.Bars.Met != "" || len(d.Bars.Level) != 0 || d.History[0].Bar != None {
		t.Errorf("lower to none = %+v %v", d, err)
	}
}

func TestLowerRefuses(t *testing.T) {
	ok := Lowering{Bars: bars, To: "structure", By: "P", Reason: "r", Date: "2026-12-09"}
	cases := []struct {
		name string
		st   *state.Doc
		edit func(*Lowering)
	}{
		{"no reason", attested(t), func(l *Lowering) { l.Reason = "" }},
		{"no name", attested(t), func(l *Lowering) { l.By = "" }},
		{"unknown bar", attested(t), func(l *Lowering) { l.To = "gold" }},
		{"not lower", attested(t), func(l *Lowering) { l.To = "substance" }},
		{"nothing met", nil, func(*Lowering) {}},
	}
	for _, c := range cases {
		l := ok
		c.edit(&l)
		if _, err := Lower(c.st, l); err == nil {
			t.Errorf("%s: want an error", c.name)
		}
	}
}
