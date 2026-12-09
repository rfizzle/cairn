package bar

import (
	"reflect"
	"testing"

	"github.com/rfizzle/cairn/internal/hash"
	"github.com/rfizzle/cairn/internal/state"
)

// why is a reason the caller's applicability test gives.
const why = `not applicable: no section "exceptions"`

// na says value-derivation does not apply to the document now.
var na = map[string]string{"value-derivation": why}

// A criterion that does not apply meets the bar with no finding, is listed,
// and is recorded by an attestation as any criterion at the bar is.
func TestVerdictMeetsACriterionThatDoesNotApply(t *testing.T) {
	in := input("substance")
	in.Grades = map[string]Grade{
		"value-derivation": {Verdict: GradeNA, Note: why},
		"single-purpose":   {Verdict: GradePass, Judge: "judge@1", Date: "2026-12-08"},
	}
	r, err := Verdict(in)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Pass || len(r.Failing) != 0 || !reflect.DeepEqual(r.NotApplicable, []string{"value-derivation"}) {
		t.Fatalf("verdict = %+v, want a pass with value-derivation not applicable", r)
	}
	out, err := Attest(nil, Request{Input: in, ContentHash: content, By: "Platform Team", Date: "2026-12-09"})
	if err != nil || !out.Attested {
		t.Fatalf("attested = %v, err = %v", out.Attested, err)
	}
	if h := out.Doc.Bars.Level["substance"].ContractItems["criterion:value-derivation"]; h != itemHash("value-derivation") {
		t.Errorf("the attestation records %q for value-derivation, want its item hash", h)
	}
	if len(out.Doc.Grades) != 0 {
		t.Errorf("attest stored grades: %v", out.Doc.Grades)
	}
}

// n/a is derived on every read from what the caller decides, whatever state
// there is; an override for the content decides first, and the stored
// verdicts are not read.
func TestGradesReadsACriterionThatDoesNotApplyAsNA(t *testing.T) {
	want := Grade{Verdict: GradeNA, Note: why}
	failed := func() *state.Doc {
		st := metState("substance", nil)
		grade(st, "value-derivation", GradeFail, "2026-12-08")
		return st
	}
	other := failed()
	other.HashVersion = hash.HashVersion + 1
	elsewhere := failed()
	elsewhere.Overrides = map[string]state.Override{"value-derivation": {Verdict: GradeFail, By: "Docs Guild", Date: "2026-12-09", Note: "n", ContentHash: "sha256:content-then"}}
	for name, st := range map[string]*state.Doc{
		"no state":                        nil,
		"a stored fail":                   failed(),
		"a state of another hash version": other,
		"an override of another content":  elsewhere,
	} {
		t.Run(name, func(t *testing.T) {
			g, ok := Grades(st, content, text, items(), na)["value-derivation"]
			if !ok || g != want {
				t.Errorf("grade = %+v, %v; want %+v", g, ok, want)
			}
		})
	}
	// An override for the content now beats the test: a reviewer who sees the
	// subject under another word records fail.
	st := failed()
	st.Overrides = map[string]state.Override{"value-derivation": {Verdict: GradeFail, By: "Docs Guild", Date: "2026-12-09", Note: "the parts are components", ContentHash: content}}
	g := Grades(st, content, text, items(), na)["value-derivation"]
	if g.Verdict != GradeFail || !g.Override {
		t.Errorf("grade = %+v, want the override's fail", g)
	}
	// The other criterion is read as before.
	if g := Grades(st, content, text, items(), na)["single-purpose"]; g.Verdict != "" {
		t.Errorf("single-purpose = %+v, want not graded", g)
	}
}

// No grade record holds n/a: one that says it was written by hand, and reads
// as unknown, which never passes. Only an override may say it.
func TestGradesReadsAStoredNAAsUnknown(t *testing.T) {
	st := metState("substance", nil)
	store(st, "value-derivation", gradeKey("value-derivation", "sha256:prompt", "judge@1", 1),
		state.Verdict{Date: "2026-12-08", Evidence: quote, Verdict: GradeNA})
	if v := verdictOf(st); v != GradeUnknown {
		t.Errorf("a stored n/a reads %q, want unknown", v)
	}
	grade(st, "single-purpose", GradePass, "2026-12-08")
	wantRatchets(t, Ratchet(subject(st, st)), "value-derivation block")
}

// An override may say n/a, on any criterion: it reads n/a with a note worded as
// the mechanical reason is, whether or not the test says so; for other content
// it is ignored; an override of another word still reads as before.
func TestGradesReadsAnNAOverride(t *testing.T) {
	ovr := func(content string) *state.Doc {
		st := metState("substance", nil)
		grade(st, "value-derivation", GradeFail, "2026-12-08")
		st.Overrides = map[string]state.Override{"value-derivation": {Verdict: GradeNA, By: "Docs Guild", Date: "2026-12-09", Note: "no values", ContentHash: content}}
		return st
	}
	want := Grade{Verdict: GradeNA, Date: "2026-12-09", Override: true, By: "Docs Guild", Note: "not applicable: overridden by Docs Guild on 2026-12-09: no values"}
	for name, notApplicable := range map[string]map[string]string{"no test": nil, "a test that says n/a": na} {
		if g := Grades(ovr(content), content, text, items(), notApplicable)["value-derivation"]; g != want {
			t.Errorf("%s: grade = %+v, want %+v", name, g, want)
		}
	}
	in := input("substance")
	in.Grades = map[string]Grade{
		"value-derivation": want,
		"single-purpose":   {Verdict: GradePass, Judge: "judge@1", Date: "2026-12-08"},
	}
	if r, err := Verdict(in); err != nil || !r.Pass || len(r.NotApplicable) != 1 {
		t.Errorf("verdict = %+v, %v; want a pass with the criterion not applicable", r, err)
	}
	// For other content it is ignored, like any override.
	if g := Grades(ovr("sha256:content-then"), content, text, items(), nil)["value-derivation"]; g.Override || g.Verdict != GradeFail {
		t.Errorf("an override of other content: grade = %+v, want the stored fail", g)
	}
}

// On a met bar a criterion that does not apply neither blocks nor warns; the
// same criterion when it applies again is not graded, which warns.
func TestRatchetMeetsACriterionThatDoesNotApply(t *testing.T) {
	st := metState("substance", nil)
	grade(st, "single-purpose", GradePass, "2026-12-08")
	s := subject(st, st)
	s.NotApplicable = na
	wantRatchets(t, Ratchet(s))

	s.NotApplicable = nil
	got := Ratchet(s)
	wantRatchets(t, got, "value-derivation warn")
	if got[0].Message != "substance not re-attested for this revision: no grade for the current content" {
		t.Errorf("message = %q", got[0].Message)
	}
}

// A grade record of a criterion that does not apply is not read, so removing
// it raises nothing; an override is read first, so removing a failing one
// still needs its event.
func TestRatchetRemovedRecordOfACriterionThatDoesNotApply(t *testing.T) {
	base := graded()
	grade(base, "value-derivation", GradeFail, "2026-12-09")
	s := subject(graded(), base)
	s.NotApplicable = na
	wantRatchets(t, Ratchet(s))

	base = graded()
	base.Overrides = map[string]state.Override{"value-derivation": {Verdict: GradeFail, By: "Docs Guild", Date: "2026-12-09", Note: "no value named", ContentHash: content}}
	s = subject(graded(), base)
	s.NotApplicable = na
	wantRatchets(t, Ratchet(s), "override-unrecorded block")
}

// A grade record added for a criterion that does not apply still needs its
// event: the tripwire reads the state file, not the verdict.
func TestRatchetBlocksAGradeWrittenWithNoEventForACriterionThatDoesNotApply(t *testing.T) {
	s := subject(graded(), metState("substance", nil))
	s.NotApplicable = na
	wantRatchets(t, Ratchet(s), "grade-unrecorded block", "grade-unrecorded block", "grade-recorded none", "grade-recorded none")
}

// The contract-change report reads each side with that side's test.
func TestContractChangeReadsEachSideWithItsOwnTest(t *testing.T) {
	st := metState("substance", nil)
	grade(st, "single-purpose", GradePass, "2026-12-08")
	base := Side{Bars: bars, Items: items(), NotApplicable: na}
	head := Side{Bars: bars, Items: items()}
	got := ContractChange(Report{Doc: doc, ContentHash: content, Quotable: text, State: st, Met: "substance", Head: head, Base: base})
	wantRatchets(t, got, "value-derivation warn")
	if got[0].Message != "contract change: not graded" {
		t.Errorf("message = %q", got[0].Message)
	}
	head.NotApplicable = na
	wantRatchets(t, ContractChange(Report{Doc: doc, ContentHash: content, Quotable: text, State: st, Met: "substance", Head: head, Base: base}))
}
