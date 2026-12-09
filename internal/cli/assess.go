package cli

import (
	"context"

	"github.com/rfizzle/cairn/internal/bar"
	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/corpus"
	"github.com/rfizzle/cairn/internal/finding"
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
	return a, nil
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
// found nothing, by layer.
func (a assessment) passed(limit int) map[string][]contract.Item {
	out := map[string][]contract.Item{}
	for _, r := range a.runs {
		if len(r.found) == 0 && a.included(r.item, limit) {
			out[r.item.Layer] = append(out[r.item.Layer], r.item)
		}
	}
	return out
}

// verdict is bar.Verdict for the bar named, decided from the findings of the
// bars up to index limit and the tolerances the state records at that bar. No
// grade is read yet: every criterion at the bar is "not graded" and fails it.
//
// See docs/architecture.md#bar-verdict.
func (a assessment) verdict(name string, limit int) (bar.Result, error) {
	in := bar.Input{Doc: a.doc.Path, Bars: a.bars, Bar: name, Findings: a.findings(limit), Items: a.items}
	if a.state != nil {
		in.Tolerated = a.state.Bars.Level[name].Tolerated
	}
	return bar.Verdict(in)
}
