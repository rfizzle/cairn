package report

import (
	"reflect"
	"testing"

	"github.com/rfizzle/cairn/internal/finding"
)

var bars = []string{"structure", "substance"}

func fail(rule, layer, bar, fix string) finding.Finding {
	return finding.Finding{Rule: rule, Layer: layer, Bar: bar, Fix: fix}
}

func judged(rule, layer, bar string) finding.Finding {
	f := fail(rule, layer, bar, "run cairn grade")
	f.Source = "judge"
	return f
}

func TestScoreWeightsEachItemByItsLevel(t *testing.T) {
	in := ScoreInput{
		Bars: bars, Target: "structure",
		Items: []Item{
			{ID: "a", Layer: "universal", Bar: "structure"},
			{ID: "b", Layer: "universal", Bar: "structure"},
			{ID: "n", Layer: "universal", Bar: "none"},
		},
		Failing: []finding.Finding{fail("b", "universal", "structure", "fix b")},
	}
	s := NewScore(in)
	if s.Total != 3 || s.Met != 2 {
		t.Errorf("items = %d of %d, want 2 of 3", s.Met, s.Total)
	}
	if want := 2*WeightBlocking + WeightAdvisory; s.TotalWeight != want {
		t.Errorf("total weight = %d, want %d", s.TotalWeight, want)
	}
	if want := WeightBlocking + WeightAdvisory; s.MetWeight != want {
		t.Errorf("met weight = %d, want %d", s.MetWeight, want)
	}
	if WeightBlocking <= WeightAdvisory {
		t.Error("a blocking item must weigh more than an advisory one")
	}
}

func TestScoreWeightNeverOffsetsAFailedBlockingItem(t *testing.T) {
	// Twenty advisory items met outweigh one blocking item failed, and the
	// answer is still no.
	var items []Item
	for i := range 20 {
		items = append(items, Item{ID: string(rune('a' + i)), Layer: "universal", Bar: "none"})
	}
	items = append(items, Item{ID: "must", Layer: "universal", Bar: "structure"})
	s := NewScore(ScoreInput{
		Bars: bars, Target: "structure", Items: items,
		Failing: []finding.Finding{fail("must", "universal", "structure", "do it")},
	})
	if s.BlockingMet {
		t.Error("BlockingMet = true with a blocking item failing")
	}
	if s.Percent() < 70 {
		t.Errorf("share = %d%%, want a high share to prove it does not offset", s.Percent())
	}
	if s.BlockingFailing != 1 {
		t.Errorf("BlockingFailing = %d, want 1", s.BlockingFailing)
	}
}

func TestScoreLeavesCriteriaNotGradedOutOfTheShare(t *testing.T) {
	items := []Item{
		{ID: "r", Layer: "universal", Bar: "structure"},
		{ID: "c1", Layer: "type:x", Bar: "substance", Criterion: true},
		{ID: "c2", Layer: "type:x", Bar: "substance", Criterion: true},
		{ID: "c3", Layer: "type:x", Bar: "substance", Criterion: true},
	}
	s := NewScore(ScoreInput{
		Bars: bars, Target: "substance", Items: items,
		Failing: []finding.Finding{judged("c1", "type:x", "substance"), judged("c2", "type:x", "substance"), judged("c3", "type:x", "substance")},
		Grades:  map[string]string{"c2": "pass", "c3": "unknown"},
	})
	if s.NotGraded != 2 {
		t.Errorf("NotGraded = %d, want 2 (a missing grade and unknown)", s.NotGraded)
	}
	if s.Total != 2 || s.Met != 2 {
		t.Errorf("share = %d of %d, want 2 of 2: the rule and the criterion graded pass", s.Met, s.Total)
	}
	if s.BlockingMet || s.BlockingNotGraded != 2 {
		t.Errorf("BlockingMet = %v, BlockingNotGraded = %d: a blocking criterion not graded is not met", s.BlockingMet, s.BlockingNotGraded)
	}
}

func TestScoreLeavesACriterionThatDoesNotApplyOutOfTheShare(t *testing.T) {
	items := []Item{
		{ID: "r", Layer: "universal", Bar: "structure"},
		{ID: "c1", Layer: "type:x", Bar: "substance", Criterion: true},
		{ID: "c2", Layer: "type:x", Bar: "substance", Criterion: true},
	}
	s := NewScore(ScoreInput{
		Bars: bars, Target: "substance", Items: items,
		Grades: map[string]string{"c1": "pass", "c2": "n/a"},
	})
	if s.NotApplicable != 1 || s.NotGraded != 0 {
		t.Errorf("NotApplicable = %d, NotGraded = %d, want 1 and 0", s.NotApplicable, s.NotGraded)
	}
	if s.Total != 2 || s.Met != 2 || s.TotalWeight != 2*WeightBlocking || s.MetWeight != 2*WeightBlocking || s.Percent() != 100 {
		t.Errorf("share = %d of %d, weight %d of %d: want the rule and c1 only", s.Met, s.Total, s.MetWeight, s.TotalWeight)
	}
	if !s.BlockingMet || s.BlockingNotGraded != 0 || s.BlockingFailing != 0 || len(s.Fixes) != 0 {
		t.Errorf("score = %+v: a criterion that does not apply blocks nothing and is never a fix", s)
	}
}

func TestScoreCountsAGradedFailAsFailing(t *testing.T) {
	f := judged("c", "type:x", "substance")
	f.Fix = "edit the document, then run cairn grade"
	s := NewScore(ScoreInput{
		Bars: bars, Target: "substance",
		Items:   []Item{{ID: "c", Layer: "type:x", Bar: "substance", Criterion: true}},
		Failing: []finding.Finding{f},
		Grades:  map[string]string{"c": "fail"},
	})
	if s.Total != 1 || s.Met != 0 || len(s.Fixes) != 1 || s.Fixes[0].Fix != f.Fix {
		t.Errorf("score = %+v", s)
	}
}

func TestScoreIgnoresItemsAboveTheTarget(t *testing.T) {
	s := NewScore(ScoreInput{
		Bars: bars, Target: "structure",
		Items: []Item{
			{ID: "low", Layer: "universal", Bar: "structure"},
			{ID: "high", Layer: "universal", Bar: "substance"},
			{ID: "c", Layer: "universal", Bar: "substance", Criterion: true},
		},
	})
	if s.Total != 1 || s.NotGraded != 0 {
		t.Errorf("score = %+v, want only the item at the target", s)
	}
}

func TestScoreToleratedFindingsAreMetAndCounted(t *testing.T) {
	s := NewScore(ScoreInput{
		Bars: bars, Target: "structure",
		Items:     []Item{{ID: "p", Layer: "universal", Bar: "structure"}},
		Tolerated: []finding.Finding{fail("p", "universal", "structure", "x"), fail("p", "universal", "structure", "x")},
	})
	if s.Met != 1 || s.Tolerated != 1 || !s.BlockingMet {
		t.Errorf("score = %+v", s)
	}
}

func TestScoreCountsAFindingWithNoItemAsABlockingFailure(t *testing.T) {
	s := NewScore(ScoreInput{
		Bars: bars, Target: "structure",
		Failing: []finding.Finding{fail("exec-failed", "pack:x", "structure", "install the tool")},
	})
	if s.BlockingMet || s.Total != 1 || s.Met != 0 {
		t.Errorf("score = %+v", s)
	}
}

func TestScoreRanksFixesByWeightThenCount(t *testing.T) {
	s := NewScore(ScoreInput{
		Bars: bars, Target: "structure",
		Items: []Item{
			{ID: "adv", Layer: "universal", Bar: "none"},
			{ID: "one", Layer: "universal", Bar: "structure"},
			{ID: "three", Layer: "universal", Bar: "structure"},
		},
		Failing: []finding.Finding{
			fail("adv", "universal", "", "fa"),
			fail("one", "universal", "structure", "f1"),
			fail("three", "universal", "structure", "f3"),
			fail("three", "universal", "structure", "f3"),
			fail("three", "universal", "structure", "f3"),
		},
	})
	var got []string
	for _, f := range s.Fixes {
		got = append(got, f.Rule)
	}
	if want := []string{"three", "one", "adv"}; !reflect.DeepEqual(got, want) {
		t.Errorf("fixes = %v, want %v", got, want)
	}
	if s.Fixes[0].Findings != 3 || s.Fixes[0].Fix != "f3" {
		t.Errorf("first fix = %+v", s.Fixes[0])
	}
}

func TestScoreWithAnUnknownTargetCountsNothing(t *testing.T) {
	s := NewScore(ScoreInput{Bars: bars, Target: "gold", Items: []Item{{ID: "a", Bar: "structure"}}})
	if s.Total != 0 || s.Percent() != 0 {
		t.Errorf("score = %+v", s)
	}
}

func TestPercentRoundsDown(t *testing.T) {
	if got := (Score{MetWeight: 35, TotalWeight: 36}).Percent(); got != 97 {
		t.Errorf("Percent = %d, want 97: anything short of everything is below 100", got)
	}
}
