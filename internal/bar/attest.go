package bar

import (
	"fmt"
	"maps"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/hash"
	"github.com/rfizzle/cairn/internal/state"
)

// The history events this package writes.
const (
	EventAttest = "attest"
	EventLower  = "lower"
)

// Adoption is the name and the reason adopt records.
// See docs/architecture.md#tolerances-the-count-baseline-per-document.
const (
	AdoptionBy     = "adoption"
	AdoptionReason = "legacy"
)

// Request is an attestation asked for. Input.Tolerated is ignored: Attest
// works out the tolerances itself.
type Request struct {
	Input
	// ContentHash is hash.Content of the document as checked.
	ContentHash string
	// Tolerate maps a rule id to the count --tolerate allows.
	Tolerate map[string]int
	// Reason is required with Tolerate and recorded in the history entry.
	Reason string
	By     string
	Date   string // YYYY-MM-DD
}

// Outcome is what Attest decided.
type Outcome struct {
	// Result is the verdict with the tolerances the attestation records.
	Result
	// Attested says the bar passed and Doc holds the new state.
	Attested bool
	// Refusals are the reasons, beside the failing findings, why a
	// tolerance could not be recorded: one sentence each, in rule order.
	Refusals []string
	// Notes say which --tolerate entries changed nothing, and why: one
	// sentence each, in rule order, without the "note:" label.
	Notes []string
	// Doc is the new state of the document when Attested.
	Doc *state.Doc
}

// Attest checks the document at the bar with the tolerances in force and the
// ones asked for and, when it passes, returns the state with the
// attestation, the bar met and a history entry. st is the current state, nil
// when the document has none; it is not changed. An error is a request that
// cannot be made (an unknown bar or rule, a criterion tolerated, a missing
// name or reason); a bar that is not met is an Outcome that is not Attested.
//
// A tolerance is recorded at the actual count. While a rule's item hash is
// the one a current attestation at this bar or a lower one recorded, its
// count may shrink and never rise, whatever --tolerate says: the bar must be
// lowered first, which is a named, recorded act. A new or changed rule needs
// --tolerate like any other.
//
// See docs/architecture.md#attestation and
// docs/architecture.md#tolerances-the-count-baseline-per-document.
func Attest(st *state.Doc, req Request) (Outcome, error) {
	if rank(req.Bars, req.Bar) < 0 {
		return Outcome{}, fmt.Errorf("%q is not a bar of the model", req.Bar)
	}
	if req.By == "" {
		return Outcome{}, fmt.Errorf("an attestation needs a name: give --by")
	}
	if len(req.Tolerate) > 0 && req.Reason == "" {
		return Outcome{}, fmt.Errorf("a tolerance needs a reason: give --reason")
	}
	for _, id := range sortedKeys(req.Tolerate) {
		if err := checkTolerate(req.Items, id, req.Tolerate[id]); err != nil {
			return Outcome{}, err
		}
	}

	ceil := ceilings(st, req.Input)
	in := req.Input
	in.Tolerated = nil
	n := counts(in)
	recorded := map[string]int{}
	var refusals, notes []string
	for _, id := range sortedKeys(req.Tolerate) {
		asked := req.Tolerate[id]
		c, has := ceil[id]
		switch {
		case n[id] == 0:
			notes = append(notes, fmt.Sprintf("--tolerate %s=%d has no effect: the rule has no findings at %s", id, asked, req.Bar))
		case !tolerableRule(in, id):
			notes = append(notes, fmt.Sprintf("--tolerate %s=%d has no effect: its findings cannot be tolerated", id, asked))
		case has && n[id] <= c:
			notes = append(notes, fmt.Sprintf("--tolerate %s=%d has no effect: an attestation already tolerates up to %d", id, asked, c))
		case asked > n[id]:
			notes = append(notes, fmt.Sprintf("--tolerate %s=%d has no effect beyond the real count: the rule has %d findings and the tolerance is recorded at that count", id, asked, n[id]))
		}
	}
	for _, id := range sortedKeys(n) {
		if !tolerableRule(in, id) {
			continue
		}
		c, has := ceil[id]
		asked, ok := req.Tolerate[id]
		switch {
		case has && n[id] > c:
			refusals = append(refusals, fmt.Sprintf(
				"%s: %d findings, %d tolerated when the bar was attested; a tolerance never rises (lower the bar with --lower-to first)",
				id, n[id], c))
		case has, ok && asked >= n[id]:
			recorded[id] = n[id]
		case ok:
			refusals = append(refusals, fmt.Sprintf("%s: %d findings, --tolerate allows %d", id, n[id], asked))
		}
	}
	in.Tolerated = recorded
	res, err := Verdict(in)
	if err != nil {
		return Outcome{}, err
	}
	out := Outcome{Result: res, Refusals: refusals, Notes: notes}
	if !res.Pass {
		return out, nil
	}

	d := clone(st)
	d.HashVersion = hash.HashVersion
	d.ContentHash = req.ContentHash
	d.Bars.Level[req.Bar] = state.Attestation{
		ContentHash:   req.ContentHash,
		ContractItems: checked(req.Bars, req.Items, req.Bar),
		Date:          req.Date,
		By:            req.By,
		Tolerated:     recorded,
	}
	if rank(req.Bars, d.Bars.Met) < rank(req.Bars, req.Bar) {
		d.Bars.Met = req.Bar
	}
	d.History = append(d.History, state.Event{Date: req.Date, Event: EventAttest, Bar: req.Bar, By: req.By, Reason: req.Reason})
	out.Attested, out.Doc = true, d
	return out, nil
}

// Adopt attests the bar tolerating every finding of the document's own rules
// at its current count, by AdoptionBy for AdoptionReason. Findings that
// cannot be tolerated (criteria not passed, a check that could not run) still
// fail it, and a tolerance still never rises above one recorded before.
// req.Tolerate, req.Reason and req.By are ignored.
//
// See docs/architecture.md#tolerances-the-count-baseline-per-document.
func Adopt(st *state.Doc, req Request) (Outcome, error) {
	req.Tolerate = map[string]int{}
	for id, n := range counts(req.Input) {
		if tolerableRule(req.Input, id) {
			req.Tolerate[id] = n
		}
	}
	req.By, req.Reason = AdoptionBy, AdoptionReason
	out, err := Attest(st, req)
	out.Notes = nil // the tolerances were not asked for, so none can be idle
	return out, err
}

// checkTolerate refuses a --tolerate that names something other than a rule
// of the contract. Drift and criteria are cleared by other means, and a check
// that could not run has no item to name.
//
// See docs/architecture.md#tolerances-the-count-baseline-per-document.
func checkTolerate(items []contract.Item, id string, n int) error {
	if n < 0 {
		return fmt.Errorf("--tolerate %s=%d: the count must not be negative", id, n)
	}
	for _, it := range items {
		if it.ID != id {
			continue
		}
		if isRule(it) {
			return nil
		}
		if it.Kind == contract.KindCriterion {
			return fmt.Errorf("--tolerate %s: a criterion cannot be tolerated; edit the document and grade it again, or record an override", id)
		}
	}
	return fmt.Errorf("--tolerate %s: no rule of the document's contract has this id; only its own rules can be tolerated", id)
}

// tolerableRule says whether the findings of rule id come from a rule of the
// contract.
func tolerableRule(in Input, id string) bool {
	for _, f := range in.Findings {
		if f.Rule == id {
			return tolerable(in.Items, f)
		}
	}
	return false
}

// ceilings returns, per rule, the lowest count tolerated by an attestation at
// bar or below that recorded the rule's current item hash: the count the rule
// may not rise above. A state written with an older hash version has no
// usable item hash, so it sets no ceiling.
//
// See docs/architecture.md#tolerances-the-count-baseline-per-document.
func ceilings(st *state.Doc, in Input) map[string]int {
	if st == nil || st.HashVersion != hash.HashVersion {
		return nil
	}
	current := checked(in.Bars, in.Items, in.Bar)
	top := rank(in.Bars, in.Bar)
	out := map[string]int{}
	for name, a := range st.Bars.Level {
		if r := rank(in.Bars, name); r < 0 || r > top {
			continue
		}
		for _, it := range in.Items {
			h := a.ContractItems[it.Key()]
			if h == "" || current[it.Key()] != h {
				continue
			}
			id := it.ID
			c := a.Tolerated[id]
			if prev, ok := out[id]; !ok || c < prev {
				out[id] = c
			}
		}
	}
	return out
}

// Lowering is a met bar taken down.
type Lowering struct {
	Bars   []string // the bar names of the model, lowest first
	To     string   // a bar lower than the one met, or None
	By     string
	Reason string
	Date   string // YYYY-MM-DD
}

// Lower returns the state with the met bar lowered to l.To, the attestations
// above it removed, and a history entry carrying the name and the reason. st
// is not changed. An error is a lowering that cannot be made: no name or
// reason, an unknown bar, nothing met, or a bar that is not lower.
//
// See docs/architecture.md#lowering-a-bar.
func Lower(st *state.Doc, l Lowering) (*state.Doc, error) {
	if l.Reason == "" {
		return nil, fmt.Errorf("lowering a bar needs a reason: give --reason")
	}
	if l.By == "" {
		return nil, fmt.Errorf("lowering a bar needs a name: give --by")
	}
	to := rank(l.Bars, l.To)
	if l.To == None {
		to = -1
	} else if to < 0 {
		return nil, fmt.Errorf("%q is not a bar of the model or %q", l.To, None)
	}
	if st == nil || st.Bars.Met == "" {
		return nil, fmt.Errorf("the document has met no bar; there is nothing to lower")
	}
	met := rank(l.Bars, st.Bars.Met)
	if met >= 0 && to >= met {
		return nil, fmt.Errorf("--lower-to %s is not lower than the bar met, %s", l.To, st.Bars.Met)
	}
	d := clone(st)
	for name := range d.Bars.Level {
		if to < 0 || rank(l.Bars, name) > to {
			delete(d.Bars.Level, name)
		}
	}
	d.Bars.Met = ""
	if to >= 0 {
		d.Bars.Met = l.To
	}
	d.HashVersion = hash.HashVersion
	d.History = append(d.History, state.Event{Date: l.Date, Event: EventLower, Bar: l.To, By: l.By, Reason: l.Reason})
	return d, nil
}

// clone copies the parts of a state this package changes; nil gives an empty
// state.
func clone(st *state.Doc) *state.Doc {
	d := &state.Doc{HashVersion: hash.HashVersion, History: []state.Event{}}
	if st != nil {
		c := *st
		d = &c
		d.History = append([]state.Event{}, st.History...)
	}
	d.Bars.Level = maps.Clone(d.Bars.Level)
	if d.Bars.Level == nil {
		d.Bars.Level = map[string]state.Attestation{}
	}
	return d
}
