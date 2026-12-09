package cli

import (
	"context"
	"slices"

	"github.com/rfizzle/cairn/internal/bar"
	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/corpus"
	"github.com/rfizzle/cairn/internal/finding"
	"github.com/rfizzle/cairn/internal/markdown"
	"github.com/rfizzle/cairn/internal/rule"
	"github.com/rfizzle/cairn/internal/state"
)

// assessment is what is known of one document before any bar is asked about:
// every rule of its contract run once, and its state read once. check and
// report both render it, so they cannot disagree about a document. It holds
// no verdict and no output.
//
// See docs/architecture.md#10-agent-surface.
type assessment struct {
	doc *corpus.Document
	// bars are the bars of the model, lowest first.
	bars []string
	// items are the rules and criteria of the document's contract.
	items []contract.Item
	// runs are the rules in contract order, each with what it found.
	runs []ruleRun
	// state is the document's state file, nil when it has none.
	state *state.Doc
	// grades are the criteria's stored grades for the content now, as
	// bar.Grades reads them from state.
	grades map[string]bar.Grade
}

// ruleRun is one rule of the contract and its findings on the document.
type ruleRun struct {
	item  contract.Item
	found []finding.Finding
}

// assess runs every rule of d's contract once, whatever its bar, and loads
// its state once. A retired document is named and nothing runs on it. It never
// calls a model and never writes a file.
func (w *workspace) assess(ctx context.Context, d *corpus.Document) (assessment, error) {
	a := assessment{doc: d, bars: w.barNames()}
	if d.Retired {
		return a, nil
	}
	a.items = w.items(d)
	for _, p := range w.rules.Rules(d.Type) {
		a.runs = append(a.runs, ruleRun{item: p.Item, found: p.Rule.Check(ctx, d, w.corpus.Index)})
	}
	st, err := loadState(w.root, d.Path)
	if err != nil {
		return assessment{}, err
	}
	a.state = st
	a.grades = gradesOf(st, d, a.items)
	return a, nil
}

// gradesOf reads the stored grades of d's criteria for its content now, each
// quote checked against its quotable text, and reads a criterion that does
// not apply to d as n/a. It reads; it never asks a judge.
//
// See docs/architecture.md#bar-verdict.
func gradesOf(st *state.Doc, d *corpus.Document, items []contract.Item) map[string]bar.Grade {
	return bar.Grades(st, d.ContentHash, quotable(d.Text), items, notApplicable(d, items))
}

// notApplicable maps each criterion of items that does not apply to d, by
// rule.Applies, to why. Every command that reads a grade decides it here, so
// none can disagree about which criteria do not apply.
//
// See docs/architecture.md#not-applicable.
func notApplicable(d *corpus.Document, items []contract.Item) map[string]string {
	var out map[string]string
	for _, it := range items {
		if it.Kind != contract.KindCriterion {
			continue
		}
		if ok, why := rule.Applies(d, it); !ok {
			if out == nil {
				out = map[string]string{}
			}
			out[it.ID] = why
		}
	}
	return out
}

// quotable is the text bar searches a stored quote in: the document after
// markdown.Quotable, the form a quote is stored in, then on a line of its
// own the document after markdown.Normalize, the form a quote was stored in
// before inline markup was removed, so a verdict stored then is found still.
// bar collapses a stored quote's whitespace, so it never matches across the
// two.
//
// See docs/architecture.md#bar-verdict.
func quotable(text string) string {
	return markdown.Quotable(text) + "\n" + markdown.Normalize(text)
}

// included says whether a rule's findings count at the bar of index limit: an
// advisory rule always does, the others from their own bar up.
func (a assessment) included(it contract.Item, limit int) bool {
	if it.Bar == bar.None {
		return true
	}
	rank := 0 // a bar the model does not have is read as the lowest
	for i, b := range a.bars {
		if b == it.Bar {
			rank = i
		}
	}
	return rank <= limit
}

// findings are what the rules at the bar of index limit and below found,
// advisory findings included, in contract order.
func (a assessment) findings(limit int) []finding.Finding {
	var out []finding.Finding
	for _, r := range a.runs {
		if a.included(r.item, limit) {
			out = append(out, r.found...)
		}
	}
	return out
}

// passed are the items of the rules at the bar of index limit and below that
// found nothing, then the criteria there whose stored grade is a pass, by
// layer.
func (a assessment) passed(limit int) map[string][]contract.Item {
	out := map[string][]contract.Item{}
	for _, r := range a.runs {
		if len(r.found) == 0 && a.included(r.item, limit) {
			out[r.item.Layer] = append(out[r.item.Layer], r.item)
		}
	}
	for _, it := range a.items {
		if it.Kind == contract.KindCriterion && a.included(it, limit) && a.grades[it.ID].Verdict == bar.GradePass {
			out[it.Layer] = append(out[it.Layer], it)
		}
	}
	return out
}

// notApplicable are the criteria res reads as not applicable, by layer, each
// with why, in contract order.
func (a assessment) notApplicable(res bar.Result) map[string][]finding.NotApplicable {
	out := map[string][]finding.NotApplicable{}
	for _, it := range a.items {
		if it.Kind == contract.KindCriterion && slices.Contains(res.NotApplicable, it.ID) {
			out[it.Layer] = append(out[it.Layer], finding.NotApplicable{ID: it.ID, Why: a.grades[it.ID].Note})
		}
	}
	return out
}

// verdict is bar.Verdict for the bar named, decided from the findings of the
// bars up to index limit, the stored grades of the criteria and the
// tolerances the state records at that bar.
//
// See docs/architecture.md#bar-verdict.
func (a assessment) verdict(name string, limit int) (bar.Result, error) {
	in := bar.Input{Doc: a.doc.Path, Bars: a.bars, Bar: name, Findings: a.findings(limit), Items: a.items, Grades: a.grades}
	if a.state != nil {
		in.Tolerated = a.state.Bars.Level[name].Tolerated
	}
	return bar.Verdict(in)
}
