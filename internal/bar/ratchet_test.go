package bar

import (
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/finding"
	"github.com/rfizzle/cairn/internal/hash"
	"github.com/rfizzle/cairn/internal/state"
)

const content = "sha256:content-now"

// metState is a state that met bar with every item of items() at it and
// below recorded, as attest writes it.
func metState(bar string, tolerated map[string]int) *state.Doc {
	if tolerated == nil {
		tolerated = map[string]int{}
	}
	d := &state.Doc{HashVersion: hash.HashVersion, ContentHash: "sha256:content-then", History: []state.Event{
		{Date: "2026-12-01", Event: EventAttest, Bar: bar, By: "Platform Team"},
	}}
	d.Bars.Met = bar
	d.Bars.Level = map[string]state.Attestation{}
	for _, b := range bars {
		d.Bars.Level[b] = state.Attestation{
			ContentHash: "sha256:content-then", ContractItems: checked(bars, items(), b),
			Date: "2026-12-01", By: "Platform Team", Tolerated: tolerated,
		}
		if b == bar {
			break
		}
	}
	return d
}

func subject(head, base *state.Doc, fs ...finding.Finding) Subject {
	return Subject{
		Change: Change{Kind: Modified, Path: doc}, Bars: bars, ContentHash: content,
		Head: head, Base: base, Findings: fs, Items: items(),
	}
}

// ratchets lists each finding as "rule ratchet".
func ratchets(fs []finding.Finding) []string {
	out := []string{}
	for _, f := range fs {
		out = append(out, f.Rule+" "+f.Ratchet)
	}
	return out
}

func wantRatchets(t *testing.T, got []finding.Finding, want ...string) {
	t.Helper()
	if want == nil {
		want = []string{}
	}
	if g := ratchets(got); strings.Join(g, "|") != strings.Join(want, "|") {
		t.Errorf("ratchet = %q, want %q", g, want)
	}
}

func grade(st *state.Doc, criterion, verdict, date string) {
	var h string
	for _, it := range items() {
		if it.ID == criterion {
			h = it.Hash
		}
	}
	if st.Grades == nil {
		st.Grades = map[string]map[string]state.Verdict{}
	}
	if st.Grades[criterion] == nil {
		st.Grades[criterion] = map[string]state.Verdict{}
	}
	key := content + "/" + h + "/judge@1"
	if len(st.Grades[criterion]) > 0 {
		key += "-2" // a --fresh regrade
	}
	st.Grades[criterion][key] = state.Verdict{Date: date, Verdict: verdict}
}

// One test per row of the ratchet table, in the table's order.
// See docs/architecture.md#the-ratchet-in-ci.

func TestRatchetBlocksAFailingRuleTheAttestationRecorded(t *testing.T) {
	st := metState("structure", nil)
	got := Ratchet(subject(st, st, f("placeholder", "universal", "structure")))
	wantRatchets(t, got, "placeholder block")
	if got[0].Level != "error" {
		t.Errorf("level = %q, want error", got[0].Level)
	}
}

func TestRatchetWarnsWhenTheContractMoved(t *testing.T) {
	st := metState("structure", nil)
	a := st.Bars.Level["structure"]
	a.ContractItems["rule:placeholder"] = "sha256:an-older-placeholder"
	got := Ratchet(subject(st, st, f("placeholder", "universal", "structure")))
	wantRatchets(t, got, "placeholder warn")
	if !strings.HasPrefix(got[0].Message, "contract moved; re-attest") {
		t.Errorf("message = %q", got[0].Message)
	}
}

func TestRatchetWarnsOnARuleTheAttestationDidNotRecord(t *testing.T) {
	st := metState("structure", nil)
	delete(st.Bars.Level["structure"].ContractItems, "section:requirements")
	got := Ratchet(subject(st, st, f("requirements", "type:standard", "structure")))
	wantRatchets(t, got, "requirements warn")
}

func TestRatchetBlocksATolerancedCountThatRose(t *testing.T) {
	st := metState("structure", map[string]int{"placeholder": 1})
	got := Ratchet(subject(st, st, placeholders(2)...))
	wantRatchets(t, got, "placeholder block", "placeholder block")
	if !strings.Contains(got[0].Message, "2 findings, 1 tolerated") {
		t.Errorf("message = %q", got[0].Message)
	}
}

func TestRatchetLeavesOutFindingsATolerancedCovers(t *testing.T) {
	st := metState("structure", map[string]int{"placeholder": 2})
	wantRatchets(t, Ratchet(subject(st, st, placeholders(2)...)))
}

func TestRatchetBlocksACriterionGradedFailForTheCurrentContent(t *testing.T) {
	for _, verdict := range []string{GradeFail, GradeUnknown} {
		t.Run(verdict, func(t *testing.T) {
			st := metState("substance", nil)
			grade(st, "value-derivation", verdict, "2026-12-08")
			grade(st, "single-purpose", GradePass, "2026-12-08")
			got := Ratchet(subject(st, st))
			wantRatchets(t, got, "value-derivation block")
			if got[0].Message != "graded "+verdict {
				t.Errorf("message = %q", got[0].Message)
			}
		})
	}
}

func TestRatchetAcceptsAnOverride(t *testing.T) {
	st := metState("substance", nil)
	grade(st, "value-derivation", GradeFail, "2026-12-08")
	grade(st, "single-purpose", GradePass, "2026-12-08")
	st.Overrides = map[string]state.Override{"value-derivation": {Verdict: GradePass, By: "Docs Guild", Date: "2026-12-08", Note: "reviewed"}}
	wantRatchets(t, Ratchet(subject(st, st)))
}

func TestRatchetWarnsOnACriterionWithNoGradeForTheCurrentContent(t *testing.T) {
	st := metState("substance", nil)
	grade(st, "single-purpose", GradePass, "2026-12-08")
	// A grade of an earlier revision does not count.
	st.Grades["value-derivation"] = map[string]state.Verdict{
		"sha256:content-then/sha256:value-derivation/judge@1": {Date: "2026-12-01", Verdict: GradePass},
	}
	got := Ratchet(subject(st, st))
	wantRatchets(t, got, "value-derivation warn")
	if got[0].Message != "substance not re-attested for this revision: no grade for the current content" {
		t.Errorf("message = %q", got[0].Message)
	}
}

func TestRatchetWarnsOnDrift(t *testing.T) {
	st := metState("substance", nil)
	grade(st, "value-derivation", GradePass, "2026-12-08")
	grade(st, "single-purpose", GradePass, "2026-12-08")
	got := Ratchet(subject(st, st, f("drift-suspect", "drift", "substance"), f("upstream-retired", "drift", "substance")))
	wantRatchets(t, got, "drift-suspect warn", "upstream-retired warn")
}

func TestRatchetListsALoweringWithAHistoryEntry(t *testing.T) {
	base := metState("substance", nil)
	head, err := Lower(base, Lowering{Bars: bars, To: "structure", By: "Docs Guild", Reason: "rewrite under way", Date: "2026-12-09"})
	if err != nil {
		t.Fatal(err)
	}
	got := Ratchet(subject(head, base))
	wantRatchets(t, got, "bar-lowered none")
	if !strings.Contains(got[0].Message, "by Docs Guild: rewrite under way") {
		t.Errorf("message = %q", got[0].Message)
	}
}

func TestRatchetBlocksALoweringWithNoHistoryEntry(t *testing.T) {
	base := metState("substance", nil)
	t.Run("met lowered", func(t *testing.T) {
		head, _ := Lower(base, Lowering{Bars: bars, To: "structure", By: "Docs Guild", Reason: "why", Date: "2026-12-09"})
		head.History = head.History[:len(head.History)-1]
		wantRatchets(t, Ratchet(subject(head, base)), "bar-lowered block")
	})
	t.Run("attestation removed", func(t *testing.T) {
		head := metState("substance", nil)
		delete(head.Bars.Level, "structure")
		grade(head, "value-derivation", GradePass, "2026-12-08")
		grade(head, "single-purpose", GradePass, "2026-12-08")
		wantRatchets(t, Ratchet(subject(head, base)), "bar-lowered block")
	})
	t.Run("state file removed", func(t *testing.T) {
		got := Ratchet(subject(nil, base))
		wantRatchets(t, got, "bar-lowered block")
		if !strings.Contains(got[0].Message, "state file was removed") {
			t.Errorf("message = %q", got[0].Message)
		}
	})
	t.Run("an old lower entry does not count", func(t *testing.T) {
		old, _ := Lower(metState("substance", nil), Lowering{Bars: bars, To: "structure", By: "Docs Guild", Reason: "why", Date: "2026-11-01"})
		was := metState("substance", nil)
		was.History = old.History
		head := metState("structure", nil)
		head.History = old.History
		wantRatchets(t, Ratchet(subject(head, was)), "bar-lowered block")
	})
}

func TestRatchetWarnsOnlyWhenNothingIsMet(t *testing.T) {
	got := Ratchet(subject(nil, nil, f("placeholder", "universal", "structure"), f("paragraph-length", "universal", "")))
	wantRatchets(t, got, "placeholder warn")
}

func TestRatchetWarnsADependent(t *testing.T) {
	st := metState("structure", nil)
	s := subject(st, nil, f("broken-link", "relationships", "structure"))
	s.Dependent = true
	got := Ratchet(s)
	wantRatchets(t, got, "broken-link warn")
	if got[0].Level != "warning" {
		t.Errorf("level = %q, want warning", got[0].Level)
	}
}

// Beyond the table: state the ratchet reads.

func TestRatchetBlocksAToleranceRaisedByHand(t *testing.T) {
	base := metState("structure", map[string]int{"placeholder": 1})
	head := metState("structure", map[string]int{"placeholder": 3})
	wantRatchets(t, Ratchet(subject(head, base, placeholders(3)...)), "tolerance-raised block")

	lowered, _ := Lower(base, Lowering{Bars: bars, To: None, By: "Docs Guild", Reason: "rework", Date: "2026-12-09"})
	head.History = append(lowered.History, state.Event{Date: "2026-12-09", Event: EventAttest, Bar: "structure", By: "Docs Guild", Reason: "rework"})
	// Lowered and attested again on record: the new tolerance stands.
	wantRatchets(t, Ratchet(subject(head, base, placeholders(3)...)))

	// A lowering on record does not cover a tolerance raised by hand at a
	// level that was not attested again.
	was := metState("substance", map[string]int{"placeholder": 1})
	now, _ := Lower(was, Lowering{Bars: bars, To: "structure", By: "Docs Guild", Reason: "rework", Date: "2026-12-09"})
	a := now.Bars.Level["structure"]
	a.Tolerated = map[string]int{"placeholder": 5}
	now.Bars.Level["structure"] = a
	wantRatchets(t, Ratchet(subject(now, was, placeholders(3)...)), "bar-lowered none", "tolerance-raised block")
}

func TestRatchetBlocksAStateFileThatDoesNotParse(t *testing.T) {
	s := subject(nil, metState("structure", nil), f("placeholder", "universal", "structure"))
	s.HeadError = ".cairn/docs/Standards/Testing.md.json:3: bars: unknown key"
	got := Ratchet(s)
	wantRatchets(t, got, "state-unreadable block")
	if !strings.HasPrefix(got[0].Message, "state file does not parse; restore it from git or fix it") {
		t.Errorf("message = %q", got[0].Message)
	}
}

func TestRatchetTreatsAnOlderHashVersionAsContractMoved(t *testing.T) {
	st := metState("structure", nil)
	st.HashVersion = hash.HashVersion - 1
	wantRatchets(t, Ratchet(subject(st, st, f("placeholder", "universal", "structure"))), "placeholder warn")
}

func TestRatchetListsAMove(t *testing.T) {
	st := metState("structure", nil)
	s := subject(st, st)
	s.Change = Change{Kind: Renamed, Path: doc, OldPath: "Standards/Old Testing.md"}
	got := Ratchet(s)
	wantRatchets(t, got, "state-moved none")
}

func TestRemovedNamesTheOldPathAndTheBar(t *testing.T) {
	got := Removed("Standards/Gone.md", "structure")
	wantRatchets(t, got, "document-removed warn")
	if !strings.Contains(got[0].Message, "Standards/Gone.md") || !strings.Contains(got[0].Message, "met structure") {
		t.Errorf("message = %q", got[0].Message)
	}
	if Removed("Standards/Gone.md", "") != nil {
		t.Error("a document that met nothing gives a finding")
	}
}

func TestContractChangeWarnsOnlyWhatTheNewContractAdds(t *testing.T) {
	st := metState("structure", nil)
	base := Side{Bars: bars, Items: items(), Findings: []finding.Finding{f("placeholder", "universal", "structure")}}
	headItems := append(items(), contract.Item{ID: "owner-required", Kind: contract.KindRule, Bar: "structure", Hash: "sha256:owner", Origin: contract.Origin{Layer: "pack:handbook"}})
	head := Side{Bars: bars, Items: headItems, Findings: []finding.Finding{
		f("placeholder", "universal", "structure"), f("owner-required", "pack:handbook", "structure"),
	}}
	got := ContractChange(Report{Doc: doc, ContentHash: content, State: st, Met: "structure", Head: head, Base: base})
	wantRatchets(t, got, "owner-required warn")
	if !strings.HasPrefix(got[0].Message, "contract change: ") {
		t.Errorf("message = %q", got[0].Message)
	}
}

func TestCurrentGradesTakesTheLatest(t *testing.T) {
	st := metState("substance", nil)
	grade(st, "value-derivation", GradeFail, "2026-12-08")
	grade(st, "value-derivation", GradePass, "2026-12-09")
	if g := CurrentGrades(st, content, items()); g["value-derivation"] != GradePass {
		t.Errorf("grades = %v", g)
	}
	if g := CurrentGrades(st, "sha256:other", items()); len(g) != 0 {
		t.Errorf("grades of other content = %v", g)
	}
}
