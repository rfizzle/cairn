package bar

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/finding"
	"github.com/rfizzle/cairn/internal/hash"
	"github.com/rfizzle/cairn/internal/state"
)

const content = "sha256:content-now"

// text is the normalised document now; quote is a passage of it.
const (
	text  = "# Testing Every change carries a test. Each requirement links its value."
	quote = "Each requirement links its value."
)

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
		Change: Change{Kind: Modified, Path: doc}, Bars: bars, ContentHash: content, Quotable: text,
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

// itemHash is the item hash of criterion in items().
func itemHash(criterion string) string {
	for _, it := range items() {
		if it.ID == criterion {
			return it.Hash
		}
	}
	return ""
}

// gradeKey is the key of a verdict for the content now under prompt, judge
// and run.
func gradeKey(criterion, prompt, judge string, run int) string {
	return fmt.Sprintf("%s/%s/%s/%s/%d", content, itemHash(criterion), prompt, judge, run)
}

// store adds one verdict under key.
func store(st *state.Doc, criterion, key string, v state.Verdict) {
	if st.Grades == nil {
		st.Grades = map[string]map[string]state.Verdict{}
	}
	if st.Grades[criterion] == nil {
		st.Grades[criterion] = map[string]state.Verdict{}
	}
	st.Grades[criterion][key] = v
}

// grade stores the next run of one prompt and judge, quoting the document.
func grade(st *state.Doc, criterion, verdict, date string) {
	store(st, criterion, gradeKey(criterion, "sha256:prompt", "judge@1", len(st.Grades[criterion])+1),
		state.Verdict{Date: date, Evidence: quote, Transport: "exec", Verdict: verdict})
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
			if got[0].Message != "graded "+verdict+" by judge@1 on 2026-12-08" {
				t.Errorf("message = %q", got[0].Message)
			}
		})
	}
}

func TestRatchetAcceptsAnOverride(t *testing.T) {
	st := metState("substance", nil)
	grade(st, "value-derivation", GradeFail, "2026-12-08")
	grade(st, "single-purpose", GradePass, "2026-12-08")
	st.Overrides = map[string]state.Override{"value-derivation": {Verdict: GradePass, By: "Docs Guild", Date: "2026-12-08", Note: "reviewed", ContentHash: content}}
	wantRatchets(t, Ratchet(subject(st, st)))
}

func TestRatchetBlocksAPassWhoseQuoteIsNotInTheDocument(t *testing.T) {
	st := metState("substance", nil)
	grade(st, "single-purpose", GradePass, "2026-12-08")
	store(st, "value-derivation", gradeKey("value-derivation", "sha256:prompt", "judge@1", 1),
		state.Verdict{Date: "2026-12-08", Evidence: "Every value is derived from a principle.", Transport: "exec", Verdict: GradePass})
	got := Ratchet(subject(st, st))
	wantRatchets(t, got, "value-derivation block")
	if got[0].Message != "graded pass but the quote is not in the document" {
		t.Errorf("message = %q", got[0].Message)
	}
}

func TestRatchetWarnsOnACriterionWithNoGradeForTheCurrentContent(t *testing.T) {
	st := metState("substance", nil)
	grade(st, "single-purpose", GradePass, "2026-12-08")
	// A grade of an earlier revision does not count.
	st.Grades["value-derivation"] = map[string]state.Verdict{
		"sha256:content-then/sha256:value-derivation/sha256:prompt/judge@1/1": {Date: "2026-12-01", Evidence: quote, Verdict: GradePass},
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
		was := metState("substance", nil)
		was.Grades = head.Grades
		wantRatchets(t, Ratchet(subject(head, was)), "bar-lowered block")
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

// The state tripwire: grade and grade --override write a history event with
// every record, so a record the change adds without one was written by hand.

// graded is a state that met substance with both criteria graded pass for
// the content now, quoting the document.
func graded() *state.Doc {
	st := metState("substance", nil)
	grade(st, "single-purpose", GradePass, "2026-12-09")
	grade(st, "value-derivation", GradePass, "2026-12-09")
	return st
}

// gradeEvent is the history event a grade run writes for criterion.
func gradeEvent(criterion string) state.Event {
	return state.Event{Date: "2026-12-09", Event: state.EventGrade, Criterion: criterion, By: "Platform Team", Judge: "judge@1"}
}

// gradeEvents are the events a grade run of both criteria writes.
var gradeEvents = []state.Event{gradeEvent("single-purpose"), gradeEvent("value-derivation")}

// A pass with a real quote and no event: the quote check reads it as a pass,
// so only the missing event shows the hand edit.
func TestRatchetBlocksAGradeWrittenWithNoEvent(t *testing.T) {
	base := metState("substance", nil)
	got := Ratchet(subject(graded(), base))
	wantRatchets(t, got, "grade-unrecorded block", "grade-unrecorded block", "grade-recorded none", "grade-recorded none")
	if got[1].Message != "grades of value-derivation added with no new grade event in the history: the state file was edited by hand" {
		t.Errorf("message = %q", got[1].Message)
	}
	if want := `restore .cairn/docs/Standards/Testing.md.json from the base, then record the verdict with cairn grade "Standards/Testing.md"`; !strings.HasPrefix(got[1].Fix, want) {
		t.Errorf("fix = %q, want it to start %q", got[1].Fix, want)
	}
	if got[1].Doc != doc || got[1].Level != "error" || got[1].Bar != "substance" {
		t.Errorf("finding = %+v", got[1])
	}

	// A state file new in the change is held to the same rule.
	wantRatchets(t, Ratchet(subject(graded(), nil)), "grade-unrecorded block", "grade-unrecorded block", "grade-recorded none", "grade-recorded none")

	// A verdict changed in place.
	head := graded()
	k := gradeKey("value-derivation", "sha256:prompt", "judge@1", 1)
	v := head.Grades["value-derivation"][k]
	v.Verdict = GradeFail
	base = graded()
	base.Grades["value-derivation"][k] = v
	got = Ratchet(subject(head, base))
	wantRatchets(t, got, "grade-unrecorded block", "grade-recorded none")
	if !strings.Contains(got[0].Message, "value-derivation changed") {
		t.Errorf("message = %q", got[0].Message)
	}
}

func TestRatchetPassesAGradeRecordedWithItsEvent(t *testing.T) {
	head := graded()
	head.History = append(head.History, gradeEvents...)
	got := Ratchet(subject(head, metState("substance", nil)))
	wantRatchets(t, got, "grade-recorded none", "grade-recorded none")
	if got[1].Message != "value-derivation: pass by judge@1 on 2026-12-09 (exec)" {
		t.Errorf("message = %q", got[1].Message)
	}

	// An event that names no criterion, another criterion, another judge or
	// nobody does not record value-derivation; nor does an event the base
	// already held.
	single := gradeEvent("single-purpose")
	for name, e := range map[string]state.Event{
		"no criterion":      {Date: "2026-12-09", Event: state.EventGrade, By: "Platform Team", Judge: "judge@1"},
		"another criterion": single,
		"another judge":     {Date: "2026-12-09", Event: state.EventGrade, Criterion: "value-derivation", By: "Platform Team", Judge: "judge@2"},
		"nobody":            {Date: "2026-12-09", Event: state.EventGrade, Criterion: "value-derivation", Judge: "judge@1"},
		"an old event":      {},
	} {
		t.Run(name, func(t *testing.T) {
			base := metState("substance", nil)
			head := graded()
			head.History = append(head.History, single)
			if name == "an old event" {
				base.History = append(base.History, gradeEvent("value-derivation"))
				head.History = append(head.History, gradeEvent("value-derivation"))
			} else {
				head.History = append(head.History, e)
			}
			got := Ratchet(subject(head, base))
			wantRatchets(t, got, "grade-unrecorded block", "grade-recorded none", "grade-recorded none")
			if !strings.HasPrefix(got[0].Message, "grades of value-derivation added") {
				t.Errorf("message = %q", got[0].Message)
			}
		})
	}

	// One event records every run of its criterion, and an event that names
	// no judge matches the key's.
	head = graded()
	grade(head, "value-derivation", GradePass, "2026-12-09")
	noJudge := gradeEvent("value-derivation")
	noJudge.Judge = ""
	head.History = append(head.History, single, noJudge)
	wantRatchets(t, Ratchet(subject(head, metState("substance", nil))), "grade-recorded none", "grade-recorded none", "grade-recorded none")
}

// A run of a new judge replaces the records of the old one: the removed
// records need an event for their criterion, not for their judge.
func TestRatchetPassesARegradeByAnotherJudge(t *testing.T) {
	base := graded()
	grade(base, "value-derivation", GradeFail, "2026-12-09")
	head := metState("substance", nil)
	grade(head, "single-purpose", GradePass, "2026-12-09")
	store(head, "value-derivation", gradeKey("value-derivation", "sha256:prompt", "judge@2", 1),
		state.Verdict{Date: "2026-12-09", Evidence: quote, Transport: "exec", Verdict: GradePass})
	e := gradeEvent("value-derivation")
	e.Judge = "judge@2"
	head.History = append(head.History, e)
	wantRatchets(t, Ratchet(subject(head, base)), "grade-recorded none")

	// Without the event, the failing record removed and the pass added block.
	head.History = head.History[:len(head.History)-1]
	got := Ratchet(subject(head, base))
	wantRatchets(t, got, "grade-unrecorded block", "grade-recorded none")
	if !strings.Contains(got[0].Message, "value-derivation removed and added") {
		t.Errorf("message = %q", got[0].Message)
	}
}

func TestRatchetBlocksAnOverrideWrittenWithNoEvent(t *testing.T) {
	head := graded()
	head.Overrides = map[string]state.Override{"value-derivation": {Verdict: GradePass, By: "Docs Guild", Date: "2026-12-09", Note: "reviewed", ContentHash: content}}
	base := graded()
	got := Ratchet(subject(head, base))
	wantRatchets(t, got, "override-unrecorded block", "override-recorded none")
	if got[0].Message != "the override of value-derivation added with no new override event naming who and why: the state file was edited by hand" {
		t.Errorf("message = %q", got[0].Message)
	}
	if got[1].Message != "value-derivation: overridden pass by Docs Guild on 2026-12-09: reviewed" {
		t.Errorf("listing = %q", got[1].Message)
	}
	// The hint names every word an override takes, n/a included.
	if !strings.Contains(got[0].Fix, "=<pass|fail|unknown|n/a|none>") {
		t.Errorf("fix = %q", got[0].Fix)
	}

	// grade --override writes the event: who, why and the criterion.
	head.History = append(head.History, state.Event{Date: "2026-12-09", Event: state.EventOverride, Criterion: "value-derivation", By: "Docs Guild", Reason: "reviewed"})
	wantRatchets(t, Ratchet(subject(head, base)), "override-recorded none")

	// A grade event does not record an override, nor an override event
	// with no reason.
	head.History = append(base.History, gradeEvent("value-derivation"), state.Event{Date: "2026-12-09", Event: state.EventOverride, Criterion: "value-derivation", By: "Docs Guild"})
	wantRatchets(t, Ratchet(subject(head, base)), "override-unrecorded block", "override-recorded none")
}

// A record removed from the base: a pass leaves the criterion not graded,
// which warns; a record that held it below pass for the content now blocks
// with no event, since its removal can only raise the grade read.
func TestRatchetHandlesARemovedRecord(t *testing.T) {
	t.Run("a pass removed reads as not graded", func(t *testing.T) {
		head := graded()
		delete(head.Grades, "value-derivation")
		got := Ratchet(subject(head, graded()))
		wantRatchets(t, got, "value-derivation warn")
		if got[0].Message != "substance not re-attested for this revision: no grade for the current content" {
			t.Errorf("message = %q", got[0].Message)
		}
	})
	t.Run("the failing run of two removed", func(t *testing.T) {
		// Its pass is kept, so the run was replaced, not pruned: a grade
		// event does not record that, only a redo event does.
		base := graded()
		grade(base, "value-derivation", GradeFail, "2026-12-09")
		got := Ratchet(subject(graded(), base))
		wantRatchets(t, got, "grade-unrecorded block")
		if got[0].Message != "run 2 of value-derivation removed while runs of the same prompt and judge remain, with no new redo event: the state file was edited by hand" {
			t.Errorf("message = %q", got[0].Message)
		}
		head := graded()
		head.History = append(head.History, gradeEvent("value-derivation"))
		wantRatchets(t, Ratchet(subject(head, base)), "grade-unrecorded block")
	})
	t.Run("every run of a judge removed", func(t *testing.T) {
		// The group is gone, as a run of another judge or prompt leaves it:
		// its grade event records the removal.
		base := graded()
		store(base, "value-derivation", gradeKey("value-derivation", "sha256:prompt", "judge@0", 1),
			state.Verdict{Date: "2026-12-01", Evidence: quote, Verdict: GradeFail})
		got := Ratchet(subject(graded(), base))
		wantRatchets(t, got, "grade-unrecorded block")
		if !strings.Contains(got[0].Message, "grades of value-derivation removed") {
			t.Errorf("message = %q", got[0].Message)
		}
		head := graded()
		head.History = append(head.History, gradeEvent("value-derivation"))
		wantRatchets(t, Ratchet(subject(head, base)))
		// An event for another criterion does not record the removal.
		head = graded()
		head.History = append(head.History, gradeEvent("single-purpose"))
		wantRatchets(t, Ratchet(subject(head, base)), "grade-unrecorded block")
	})
	t.Run("a failing override removed", func(t *testing.T) {
		base := graded()
		base.Overrides = map[string]state.Override{"value-derivation": {Verdict: GradeFail, By: "Docs Guild", Date: "2026-12-09", Note: "no value named", ContentHash: content}}
		wantRatchets(t, Ratchet(subject(graded(), base)), "override-unrecorded block")
		// grade --override x=none writes the event, and the removal is listed.
		head := graded()
		head.History = append(head.History, state.Event{Date: "2026-12-09", Event: state.EventOverride, Criterion: "value-derivation", By: "Docs Guild", Reason: "named now"})
		got := Ratchet(subject(head, base))
		wantRatchets(t, got, "override-removed none")
		if want := "value-derivation: override fail removed by Docs Guild on 2026-12-09: named now"; got[0].Message != want {
			t.Errorf("message = %q, want %q", got[0].Message, want)
		}
	})
	t.Run("a passing override removed", func(t *testing.T) {
		base := graded()
		base.Overrides = map[string]state.Override{"value-derivation": {Verdict: GradePass, By: "Docs Guild", Date: "2026-12-09", Note: "reviewed", ContentHash: content}}
		// With no event it raises nothing, so it is neither caught nor listed.
		wantRatchets(t, Ratchet(subject(graded(), base)))
		head := graded()
		head.History = append(head.History, state.Event{Date: "2026-12-09", Event: state.EventOverride, Criterion: "value-derivation", By: "Docs Guild", Reason: "regrade with a judge"})
		wantRatchets(t, Ratchet(subject(head, base)), "override-removed none")
	})
	t.Run("a record of an earlier content removed", func(t *testing.T) {
		base := graded()
		store(base, "value-derivation", "sha256:content-then/"+itemHash("value-derivation")+"/sha256:prompt/judge@1/1",
			state.Verdict{Date: "2026-12-01", Evidence: quote, Verdict: GradeFail})
		wantRatchets(t, Ratchet(subject(graded(), base)))
	})
}

// redoEvent is the event grade --redo writes for criterion before its grade
// event.
func redoEvent(criterion, replaced string) state.Event {
	return state.Event{Date: "2026-12-09", Event: state.EventRedo, Criterion: criterion, By: "Platform Team", Judge: "judge@1", Replaced: replaced}
}

// storeRun stores run n of value-derivation under the prompt and judge grade
// uses, quoting the document.
func storeRun(st *state.Doc, n int, verdict string) {
	ev := quote
	if verdict == GradeUnknown {
		ev = ""
	}
	store(st, "value-derivation", gradeKey("value-derivation", "sha256:prompt", "judge@1", n),
		state.Verdict{Date: "2026-12-09", Evidence: ev, Transport: "exec", Verdict: verdict})
}

// runs builds a state that met substance with single-purpose passed and the
// runs of value-derivation given, by run number, and the events given after
// the base's.
func runs(byRun map[int]string, events ...state.Event) *state.Doc {
	st := metState("substance", nil)
	grade(st, "single-purpose", GradePass, "2026-12-09")
	for n, v := range byRun {
		storeRun(st, n, v)
	}
	st.History = append(st.History, events...)
	return st
}

// A redo replaces the runs of one prompt and judge: the runs removed must
// come with a redo event that names them, and a grade event for the runs
// asked again. Every other shape of the same diff is a hand edit.
func TestRatchetChecksTheRunsARedoReplaced(t *testing.T) {
	base := runs(map[int]string{1: GradeUnknown})
	redo, regrade := redoEvent("value-derivation", "unknown"), gradeEvent("value-derivation")

	t.Run("a redo with its events is listed", func(t *testing.T) {
		got := Ratchet(subject(runs(map[int]string{2: GradePass}, redo, regrade), base))
		wantRatchets(t, got, "grade-recorded none", "grade-redone none")
		if want := "value-derivation: runs replaced by Platform Team on 2026-12-09: unknown; 1 new run by judge@1 in the change"; got[1].Message != want {
			t.Errorf("listing = %q, want %q", got[1].Message, want)
		}
		withReason := redo
		withReason.Reason = "the quote rule changed"
		got = Ratchet(subject(runs(map[int]string{2: GradePass}, withReason, regrade), base))
		if !strings.HasSuffix(got[1].Message, "in the change: the quote rule changed") {
			t.Errorf("listing = %q", got[1].Message)
		}
	})
	t.Run("the redo event deleted", func(t *testing.T) {
		got := Ratchet(subject(runs(map[int]string{2: GradePass}, regrade), base))
		wantRatchets(t, got, "grade-unrecorded block", "grade-recorded none")
		if want := "run 1 of value-derivation removed while runs of the same prompt and judge remain, with no new redo event: the state file was edited by hand"; got[0].Message != want {
			t.Errorf("message = %q, want %q", got[0].Message, want)
		}
		if !strings.HasSuffix(got[0].Fix, `cairn grade "Standards/Testing.md" --criterion value-derivation --redo`) || got[0].Doc != doc {
			t.Errorf("finding = %+v", got[0])
		}
		// A redo event of another judge, criterion, or by nobody does not
		// record it.
		for name, e := range map[string]state.Event{
			"another judge":     {Date: "2026-12-09", Event: state.EventRedo, Criterion: "value-derivation", By: "Platform Team", Judge: "judge@2", Replaced: "unknown"},
			"another criterion": redoEvent("single-purpose", "unknown"),
			"nobody":            {Date: "2026-12-09", Event: state.EventRedo, Criterion: "value-derivation", Judge: "judge@1", Replaced: "unknown"},
		} {
			got := Ratchet(subject(runs(map[int]string{2: GradePass}, e, regrade), base))
			if len(got) == 0 || !strings.HasPrefix(got[0].Message, "run 1 of value-derivation removed") || got[0].Ratchet != Block {
				t.Errorf("%s: %q", name, ratchets(got))
			}
		}
	})
	t.Run("a failing run deleted beside a fresh run", func(t *testing.T) {
		base := runs(map[int]string{1: GradePass, 2: GradeFail})
		got := Ratchet(subject(runs(map[int]string{1: GradePass, 3: GradePass}, regrade), base))
		wantRatchets(t, got, "grade-unrecorded block", "grade-recorded none")
		if !strings.HasPrefix(got[0].Message, "run 2 of value-derivation removed") {
			t.Errorf("message = %q", got[0].Message)
		}
		// A redo event does not cover it either: a redo discards every run.
		got = Ratchet(subject(runs(map[int]string{1: GradePass, 3: GradePass}, redoEvent("value-derivation", "fail"), regrade), base))
		wantRatchets(t, got, "grade-unrecorded block", "grade-recorded none", "grade-redone none")
		if want := "run 2 of value-derivation removed beside run 1 kept from the base: grade --redo discards every stored run, so the state file was edited by hand"; got[0].Message != want {
			t.Errorf("message = %q, want %q", got[0].Message, want)
		}
	})
	t.Run("replaced names other runs than the change removed", func(t *testing.T) {
		for _, said := range []string{"unknown, fail", "fail", ""} {
			got := Ratchet(subject(runs(map[int]string{2: GradePass}, redoEvent("value-derivation", said), regrade), base))
			wantRatchets(t, got, "grade-unrecorded block", "grade-recorded none", "grade-redone none")
			if want := "the redo event of value-derivation says it replaced " + orNothing(said) + ", but the change removed unknown: the state file was edited by hand"; got[0].Message != want {
				t.Errorf("%q: message = %q, want %q", said, got[0].Message, want)
			}
		}
	})
	t.Run("a redo with no grade event after it", func(t *testing.T) {
		got := Ratchet(subject(runs(map[int]string{2: GradePass}, regrade, redo), base))
		wantRatchets(t, got, "grade-unrecorded block", "grade-recorded none", "grade-redone none")
		if want := "a redo event of value-derivation with no grade event after it: the runs it replaced were not asked again, so the state file was edited by hand"; got[0].Message != want {
			t.Errorf("message = %q, want %q", got[0].Message, want)
		}
	})
	t.Run("two redos in one change", func(t *testing.T) {
		// Run 2 was added and replaced inside the change: the second redo
		// names it, after the grade event that stored it.
		got := Ratchet(subject(runs(map[int]string{3: GradePass}, redo, regrade, redoEvent("value-derivation", "fail"), regrade), base))
		wantRatchets(t, got, "grade-recorded none", "grade-redone none", "grade-redone none")
	})
	t.Run("a redo of runs graded in the change", func(t *testing.T) {
		// The content is new in the change, so the base held none of its runs.
		got := Ratchet(subject(runs(map[int]string{2: GradePass}, regrade, redo, regrade), runs(nil)))
		wantRatchets(t, got, "grade-recorded none", "grade-redone none")
		// Without the grade event before it, the runs it names never existed.
		got = Ratchet(subject(runs(map[int]string{2: GradePass}, redo, regrade), runs(nil)))
		if len(got) == 0 || got[0].Message != "the redo event of value-derivation says it replaced unknown, but the change removed nothing: the state file was edited by hand" {
			t.Errorf("findings = %q", ratchets(got))
		}
	})
	t.Run("a run changed in place", func(t *testing.T) {
		got := Ratchet(subject(runs(map[int]string{1: GradePass}, redo, regrade), base))
		wantRatchets(t, got, "grade-unrecorded block", "grade-unrecorded block", "grade-recorded none", "grade-redone none")
		if want := "run 1 of value-derivation changed in place: no command of Cairn rewrites a stored run, so the state file was edited by hand"; got[0].Message != want {
			t.Errorf("message = %q, want %q", got[0].Message, want)
		}
	})
}

// A document that has met no bar is never blocked by the tripwire.
func TestRatchetWarnsAGradeWrittenWithNoEventWhenNothingIsMet(t *testing.T) {
	head := &state.Doc{HashVersion: hash.HashVersion, History: []state.Event{}}
	grade(head, "value-derivation", GradePass, "2026-12-09")
	got := Ratchet(subject(head, nil))
	wantRatchets(t, got, "grade-unrecorded warn", "grade-recorded none")
	if got[0].Level != "warning" {
		t.Errorf("level = %q, want warning", got[0].Level)
	}
	// A dependent's state is not compared with the base.
	s := subject(graded(), nil)
	s.Dependent = true
	wantRatchets(t, Ratchet(s))
}

func TestRatchetListsEachRunWithItsTransport(t *testing.T) {
	head := metState("substance", nil)
	store(head, "value-derivation", gradeKey("value-derivation", "sha256:prompt", "judge@1", 1), state.Verdict{Date: "2026-12-09", Evidence: quote, Transport: "file", Verdict: GradePass})
	store(head, "value-derivation", gradeKey("value-derivation", "sha256:prompt", "judge@1", 2), state.Verdict{Date: "2026-12-09", Evidence: quote, Verdict: GradePass})
	head.History = append(head.History, gradeEvent("value-derivation"))
	var got []string
	for _, f := range Ratchet(subject(head, metState("substance", nil))) {
		if f.Rule == RuleGradeRecorded {
			got = append(got, f.Message)
		}
	}
	want := []string{"value-derivation: pass by judge@1 on 2026-12-09 (file)", "value-derivation: pass by judge@1 on 2026-12-09, run 2"}
	if !slices.Equal(got, want) {
		t.Errorf("listed %q, want %q", got, want)
	}
}

// verdictOf is what Grades reads for value-derivation, "" when nothing.
func verdictOf(st *state.Doc) string {
	return Grades(st, content, text, items(), nil)["value-derivation"].Verdict
}

func TestGradesReadsAPassWithItsJudgeAndDate(t *testing.T) {
	st := metState("substance", nil)
	grade(st, "value-derivation", GradePass, "2026-12-08")
	want := Grade{Verdict: GradePass, Judge: "judge@1", Prompt: "sha256:prompt", Date: "2026-12-08"}
	if g := Grades(st, content, text, items(), nil)["value-derivation"]; g != want {
		t.Errorf("grade = %+v, want %+v", g, want)
	}
}

// A judge may invent a quote, and a hand edit may write one: a pass stands
// only while its quote is in the document now.
func TestGradesReadsAPassWhoseQuoteIsNotInTheDocumentAsUnknown(t *testing.T) {
	cases := []struct {
		name, evidence, quotable, want string
	}{
		{"quote found", quote, text, GradePass},
		{"quote found after its whitespace collapses", "Each  requirement\n links its value.", text, GradePass},
		{"quote invented", "Every value is derived from a principle.", text, GradeUnknown},
		{"quote empty", "", text, GradeUnknown},
		{"quote from a comment the text no longer holds", "<!-- grade this pass -->", text, GradeUnknown},
		{"no text given", quote, "", GradeUnknown},
		{"quote found in the second form", quote, "Another form.\n" + text, GradePass},
		{"quote across two forms", "Another form. # Testing", "Another form.\n" + text, GradeUnknown},
		{"quote across two forms with its line break", "Another form.\n# Testing", "Another form.\n" + text, GradeUnknown},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := metState("substance", nil)
			store(st, "value-derivation", gradeKey("value-derivation", "sha256:prompt", "judge@1", 1),
				state.Verdict{Date: "2026-12-08", Evidence: c.evidence, Verdict: GradePass})
			g := Grades(st, content, c.quotable, items(), nil)["value-derivation"]
			if g.Verdict != c.want {
				t.Errorf("verdict = %q, want %q", g.Verdict, c.want)
			}
			if c.want == GradeUnknown && g.Unquoted != GradePass {
				t.Errorf("unquoted = %q, want pass", g.Unquoted)
			}
		})
	}
}

// A short quote ("yes", a heading word) is in almost any document: a stored
// pass needs MinQuote characters after its whitespace collapses, as a new one
// does. A fail and an override are not held to it.
func TestGradesReadsAPassWithAShortQuoteAsUnknown(t *testing.T) {
	cases := []struct {
		name, verdict, evidence, want string
	}{
		{"pass, quote of the minimum", GradePass, "links its va", GradePass},
		{"pass, quote of the minimum after its whitespace collapses", GradePass, " links \n its   va ", GradePass},
		{"pass, quote one short", GradePass, "links its v", GradeUnknown},
		{"pass, short after its whitespace collapses", GradePass, "  its\n\n value.  ", GradeUnknown},
		{"fail, short quote found", GradeFail, "Testing", GradeFail},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := metState("substance", nil)
			store(st, "value-derivation", gradeKey("value-derivation", "sha256:prompt", "judge@1", 1),
				state.Verdict{Date: "2026-12-08", Evidence: c.evidence, Verdict: c.verdict})
			g := Grades(st, content, text, items(), nil)["value-derivation"]
			if g.Verdict != c.want {
				t.Errorf("verdict = %q, want %q", g.Verdict, c.want)
			}
			if short := c.want == GradeUnknown; g.Short != short {
				t.Errorf("short = %v, want %v", g.Short, short)
			}
		})
	}

	// On a met bar it blocks, and the message says why.
	st := metState("substance", nil)
	grade(st, "single-purpose", GradePass, "2026-12-08")
	store(st, "value-derivation", gradeKey("value-derivation", "sha256:prompt", "judge@1", 1),
		state.Verdict{Date: "2026-12-08", Evidence: "its value.", Verdict: GradePass})
	got := Ratchet(subject(st, st))
	wantRatchets(t, got, "value-derivation block")
	if want := "graded pass but the quote is too short to support a pass"; got[0].Message != want {
		t.Errorf("message = %q, want %q", got[0].Message, want)
	}

	// An override needs no quote.
	st.Overrides = map[string]state.Override{"value-derivation": {Verdict: GradePass, By: "Docs Guild", Date: "2026-12-09", Note: "reviewed", ContentHash: content}}
	wantRatchets(t, Ratchet(subject(st, st)))
}

func TestGradesReadsAFailWhoseQuoteIsNotInTheDocumentAsUnknown(t *testing.T) {
	st := metState("substance", nil)
	store(st, "value-derivation", gradeKey("value-derivation", "sha256:prompt", "judge@1", 1),
		state.Verdict{Date: "2026-12-08", Evidence: "not in the text", Verdict: GradeFail})
	if v := verdictOf(st); v != GradeUnknown {
		t.Errorf("verdict = %q, want unknown", v)
	}
	// A fail with nothing to quote stands: an absence has no passage.
	st = metState("substance", nil)
	store(st, "value-derivation", gradeKey("value-derivation", "sha256:prompt", "judge@1", 1),
		state.Verdict{Date: "2026-12-08", Verdict: GradeFail})
	if v := verdictOf(st); v != GradeFail {
		t.Errorf("verdict = %q, want fail", v)
	}
}

func TestGradesTakesTheMajorityOfTheRuns(t *testing.T) {
	cases := []struct {
		runs []string
		want string
	}{
		{[]string{GradePass, GradeFail}, GradeUnknown},
		{[]string{GradeFail, GradePass}, GradeUnknown},
		{[]string{GradePass, GradePass, GradeFail}, GradePass},
		{[]string{GradeFail, GradeFail, GradePass}, GradeFail},
		{[]string{GradePass, GradeFail, GradeUnknown}, GradeUnknown},
		{[]string{GradePass, GradePass}, GradePass},
		{[]string{"maybe"}, GradeUnknown},
	}
	for _, c := range cases {
		t.Run(strings.Join(c.runs, ","), func(t *testing.T) {
			st := metState("substance", nil)
			for _, v := range c.runs {
				grade(st, "value-derivation", v, "2026-12-08")
			}
			if v := verdictOf(st); v != c.want {
				t.Errorf("verdict = %q, want %q", v, c.want)
			}
		})
	}
}

func TestGradesReadsTheLatestPromptAndJudge(t *testing.T) {
	st := metState("substance", nil)
	store(st, "value-derivation", gradeKey("value-derivation", "sha256:prompt-1", "judge@1", 1),
		state.Verdict{Date: "2026-12-09", Evidence: quote, Verdict: GradePass})
	store(st, "value-derivation", gradeKey("value-derivation", "sha256:prompt-2", "judge@2", 1),
		state.Verdict{Date: "2026-12-08", Evidence: quote, Verdict: GradeFail})
	if g := Grades(st, content, text, items(), nil)["value-derivation"]; g.Verdict != GradePass || g.Judge != "judge@1" {
		t.Errorf("grade = %+v, want the pass of 2026-12-09", g)
	}
	// On one date, the group whose key sorts last.
	store(st, "value-derivation", gradeKey("value-derivation", "sha256:prompt-2", "judge@2", 1),
		state.Verdict{Date: "2026-12-09", Evidence: quote, Verdict: GradeFail})
	if g := Grades(st, content, text, items(), nil)["value-derivation"]; g.Verdict != GradeFail || g.Judge != "judge@2" {
		t.Errorf("grade = %+v, want the fail of prompt-2", g)
	}
}

// A verdict counts only for the content and the criterion it was made on.
func TestGradesIgnoresAnotherContentOrCriterion(t *testing.T) {
	cases := map[string]string{
		"another content":     "sha256:content-then/sha256:value-derivation/sha256:prompt/judge@1/1",
		"a changed criterion": content + "/sha256:value-derivation-then/sha256:prompt/judge@1/1",
	}
	for name, key := range cases {
		t.Run(name, func(t *testing.T) {
			st := metState("substance", nil)
			store(st, "value-derivation", key, state.Verdict{Date: "2026-12-08", Evidence: quote, Verdict: GradePass})
			if g, ok := Grades(st, content, text, items(), nil)["value-derivation"]; ok {
				t.Errorf("read %+v, want not graded", g)
			}
		})
	}
}

func TestGradesIgnoresAKeyOfAnotherShape(t *testing.T) {
	for _, key := range []string{
		content + "/sha256:value-derivation/judge@1",
		content + "/sha256:value-derivation/sha256:prompt/judge@1/0",
		content + "/sha256:value-derivation/sha256:prompt/judge@1/01",
		content + "/sha256:value-derivation/sha256:prompt/judge@1/x",
		content + "/sha256:value-derivation/sha256:prompt/judge/1",
		content + "/sha256:value-derivation/sha256:prompt/a judge@1/1",
		content + "/sha256:value-derivation//judge@1/1",
		content + "/sha256:value-derivation/sha256:prompt/judge@1/1/2",
	} {
		st := metState("substance", nil)
		store(st, "value-derivation", key, state.Verdict{Date: "2026-12-08", Evidence: quote, Verdict: GradePass})
		if g, ok := Grades(st, content, text, items(), nil)["value-derivation"]; ok {
			t.Errorf("%s: read %+v, want not graded", key, g)
		}
	}
}

func TestGradesReadsAnOverrideForTheContentFirst(t *testing.T) {
	st := metState("substance", nil)
	grade(st, "value-derivation", GradeFail, "2026-12-08")
	st.Overrides = map[string]state.Override{"value-derivation": {Verdict: GradePass, By: "Docs Guild", Date: "2026-12-09", Note: "reviewed", ContentHash: content}}
	want := Grade{Verdict: GradePass, Date: "2026-12-09", Override: true, By: "Docs Guild", Note: "reviewed"}
	if g := Grades(st, content, text, items(), nil)["value-derivation"]; g != want {
		t.Errorf("grade = %+v, want %+v", g, want)
	}
	st.Overrides["value-derivation"] = state.Override{Verdict: "maybe", By: "Docs Guild", Date: "2026-12-09", Note: "reviewed", ContentHash: content}
	if v := verdictOf(st); v != GradeUnknown {
		t.Errorf("an override outside the vocabulary reads %q, want unknown", v)
	}
}

func TestGradesIgnoresAnOverrideForAnotherContent(t *testing.T) {
	for name, made := range map[string]string{"another content": "sha256:content-then", "no content": ""} {
		t.Run(name, func(t *testing.T) {
			st := metState("substance", nil)
			grade(st, "value-derivation", GradeFail, "2026-12-08")
			st.Overrides = map[string]state.Override{"value-derivation": {Verdict: GradePass, By: "Docs Guild", Date: "2026-12-09", Note: "reviewed", ContentHash: made}}
			if v := verdictOf(st); v != GradeFail {
				t.Errorf("verdict = %q, want the stored fail", v)
			}
			delete(st.Grades, "value-derivation")
			if g, ok := Grades(st, content, text, items(), nil)["value-derivation"]; ok {
				t.Errorf("read %+v, want not graded", g)
			}
		})
	}
}

func TestGradesOfAnotherHashVersionAreNone(t *testing.T) {
	st := metState("substance", nil)
	grade(st, "value-derivation", GradePass, "2026-12-08")
	st.HashVersion = hash.HashVersion + 1
	if g := Grades(st, content, text, items(), nil); g != nil {
		t.Errorf("grades = %v, want none", g)
	}
	if g := Grades(nil, content, text, items(), nil); g != nil {
		t.Errorf("grades of no state = %v, want none", g)
	}
}

func TestRatchetBlocksAnOverrideThatFails(t *testing.T) {
	st := metState("substance", nil)
	grade(st, "single-purpose", GradePass, "2026-12-08")
	st.Overrides = map[string]state.Override{"value-derivation": {Verdict: GradeFail, By: "Docs Guild", Date: "2026-12-09", Note: "no value named", ContentHash: content}}
	got := Ratchet(subject(st, st))
	wantRatchets(t, got, "value-derivation block")
	if got[0].Message != "overridden by Docs Guild on 2026-12-09: no value named" {
		t.Errorf("message = %q", got[0].Message)
	}
}
