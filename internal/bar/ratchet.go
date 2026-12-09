package bar

import (
	"fmt"
	"sort"
	"strings"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/finding"
	"github.com/rfizzle/cairn/internal/hash"
	"github.com/rfizzle/cairn/internal/state"
)

// The ratchet results a finding carries in CI.
//
// See docs/architecture.md#finding-format.
const (
	Block = "block"
	Warn  = "warn"
	Allow = "none" // listed in the job output, never fails it
)

// LayerState is the layer of the findings the ratchet makes about state:
// a bar lowered, a tolerance raised, a state file that does not parse, a
// document moved or removed.
const LayerState = "state"

// The rules of the findings the ratchet makes itself.
const (
	RuleBarLowered      = "bar-lowered"
	RuleToleranceRaised = "tolerance-raised"
	RuleStateUnreadable = "state-unreadable"
	RuleStateMoved      = "state-moved"
	RuleDocumentRemoved = "document-removed"
)

// The words the ratchet puts in front of a message, and the message of a
// criterion with no grade for the current content.
const (
	contractMovedPrefix  = "contract moved; re-attest: "
	contractChangePrefix = "contract change: "
	notReattestedMessage = "%s not re-attested for this revision: no grade for the current content"
)

// ChangeKind is how a document differs from the base.
type ChangeKind byte

// The kinds of change, as git names them.
const (
	Added    ChangeKind = 'A'
	Modified ChangeKind = 'M'
	Deleted  ChangeKind = 'D'
	Renamed  ChangeKind = 'R'
)

// Change is one document in the diff against the base.
type Change struct {
	Kind ChangeKind
	// Path is the path now; for a deletion, the path removed.
	Path string
	// OldPath is the path at the base when the document moved: a rename git
	// reported, or a move followed by content hash. Empty otherwise.
	OldPath string
}

// Subject is one document the ratchet classifies, as plain data.
type Subject struct {
	Change Change
	// Bars are the bar names of the base model, lowest first.
	Bars []string
	// ContentHash is hash.Content of the document now.
	ContentHash string
	// Head is the state now, with a followed move applied; nil when none.
	Head *state.Doc
	// HeadError says why the state file now cannot be read; "" when it can
	// or there is none.
	HeadError string
	// Base is the state at the merge base, read at Change.OldPath for a
	// moved document; nil when none.
	Base *state.Doc
	// Findings are what the base rules found in the document now, at the
	// bar Bar returns and below. Advisory findings are ignored.
	Findings []finding.Finding
	// Items are the rules and criteria of the document's contract at the
	// base, the relationship rules the model implies included.
	Items []contract.Item
	// Dependent marks a document that is not in the diff but directly
	// depends on one that is: it is reported, never blocked, and its state
	// is not compared with the base.
	Dependent bool
}

// Met is the bar the document has met now, "" when none or when the base
// model has no such bar.
func (s Subject) Met() string {
	if s.Head == nil || rank(s.Bars, s.Head.Bars.Met) < 0 {
		return ""
	}
	return s.Head.Bars.Met
}

// Bar is the bar the document is checked at: the bar it has met, or the
// lowest bar when it has met none, so its findings are shown.
func (s Subject) Bar() string {
	if m := s.Met(); m != "" {
		return m
	}
	if len(s.Bars) == 0 {
		return ""
	}
	return s.Bars[0]
}

// Ratchet classifies one document of the change: every finding it returns
// carries Ratchet Block, Warn or Allow. A local rule of the attested contract
// that fails, a tolerated count that rose, a criterion graded fail for the
// current content, a met bar lowered or an attestation removed with no
// history entry, a tolerance raised by hand and a state file that does not
// parse block. A rule the attestation did not record, a criterion with no
// grade for the current content, drift and every finding of a document that
// has met no bar warn. A lowering with a named, reasoned history entry is
// listed. Tolerated and advisory findings are left out.
//
// See docs/architecture.md#the-ratchet-in-ci.
func Ratchet(s Subject) []finding.Finding {
	doc := s.Change.Path
	if s.HeadError != "" && !s.Dependent {
		// See docs/architecture.md#5-bars-attestation-and-the-ratchet.
		return []finding.Finding{stateFinding(doc, RuleStateUnreadable, Block, "", s.HeadError,
			"state file does not parse; restore it from git or fix it: "+s.HeadError,
			fmt.Sprintf("git checkout <base> -- %q, or fix the file", state.File(doc)))}
	}
	var out []finding.Finding
	if !s.Dependent {
		out = append(out, stateChanges(s)...)
	}
	out = append(out, classify(s)...)
	// In CI the level follows the ratchet, so a SARIF reader shows a block
	// as an error and a warning as a warning.
	for i := range out {
		if s.Dependent && out[i].Ratchet == Block {
			out[i].Ratchet = Warn
		}
		switch out[i].Ratchet {
		case Block:
			out[i].Level = "error"
		case Warn:
			out[i].Level = "warning"
		}
	}
	return out
}

// classify sorts the findings and the criteria of the document at its bar.
func classify(s Subject) []finding.Finding {
	doc := s.Change.Path
	met := s.Met()
	at := s.Bar()
	if at == "" {
		return nil
	}
	var tolerated map[string]int
	if met != "" {
		tolerated = s.Head.Bars.Level[met].Tolerated
	}
	in := Input{Doc: doc, Bars: s.Bars, Bar: at, Findings: s.Findings, Items: s.Items}
	n := counts(in)

	var out []finding.Finding
	for _, f := range s.Findings {
		if f.Bar == "" || rank(s.Bars, f.Bar) < 0 || rank(s.Bars, f.Bar) > rank(s.Bars, at) {
			continue
		}
		it, local := ruleItem(s.Items, f)
		switch {
		case met == "":
			// It has met nothing, so it has nothing to lose.
			f.Ratchet = Warn
		case !local:
			// Drift, or anything not a rule of the document's own
			// contract: caused elsewhere, cleared by a judgment.
			f.Ratchet = Warn
		case n[f.Rule] <= tolerated[f.Rule]:
			continue
		case !known(s, met, it):
			f.Ratchet = Warn
			f.Message = contractMovedPrefix + f.Message
		default:
			f.Ratchet = Block
			if t := tolerated[f.Rule]; t > 0 {
				f.Message += fmt.Sprintf(" (%d findings, %d tolerated: a tolerated count never rises)", n[f.Rule], t)
			}
		}
		out = append(out, f)
	}

	grades := CurrentGrades(s.Head, s.ContentHash, s.Items)
	for _, f := range criteria(Input{Doc: doc, Bars: s.Bars, Bar: at, Items: s.Items, Grades: grades}) {
		switch {
		case met == "":
			f.Ratchet = Warn
		case f.Message == NotGraded:
			// CI never calls a model; it names the gap instead.
			f.Ratchet = Warn
			f.Message = fmt.Sprintf(notReattestedMessage, f.Bar)
			f.Fix = fmt.Sprintf("run cairn grade %q, then cairn attest %q --bar %s", doc, doc, at)
		default:
			f.Ratchet = Block
		}
		out = append(out, f)
	}
	return out
}

// known says whether an attestation at met or a lower bar recorded the item
// with the hash it has now. A state written with another hash version records
// no usable hash.
func known(s Subject, met string, it contract.Item) bool {
	if s.Head.HashVersion != hash.HashVersion {
		return false
	}
	top := rank(s.Bars, met)
	for name, a := range s.Head.Bars.Level {
		if r := rank(s.Bars, name); r < 0 || r > top {
			continue
		}
		if a.ContractItems[it.Key()] == it.Hash {
			return true
		}
	}
	return false
}

// stateChanges compares the state now with the state at the base: a bar
// lowered or an attestation removed, and a tolerance raised, block unless a
// new lower entry in the history names who and why. A followed move is
// listed.
//
// See docs/architecture.md#the-ratchet-in-ci and
// docs/architecture.md#3-document-identity-and-dependency-pinning.
func stateChanges(s Subject) []finding.Finding {
	doc := s.Change.Path
	var out []finding.Finding
	if s.Change.OldPath != "" && s.Head != nil && s.Head.Bars.Met != "" {
		out = append(out, stateFinding(doc, RuleStateMoved, Allow, "", s.Change.OldPath,
			fmt.Sprintf("moved from %s; it keeps the state recorded there (met %s)", s.Change.OldPath, s.Head.Bars.Met),
			fmt.Sprintf("the next cairn attest %q moves the state file", doc)))
	}
	if s.Base == nil {
		return out
	}
	baseMet := s.Base.Bars.Met
	headMet := ""
	var head state.Doc
	if s.Head != nil {
		head = *s.Head
		headMet = head.Bars.Met
	}
	lowering := newLowering(s.Bars, s.Base, s.Head)

	var why []string
	if headMet != baseMet && rank(s.Bars, headMet) < rank(s.Bars, baseMet) {
		why = append(why, fmt.Sprintf("bars.met lowered from %s to %s", baseMet, orNone(headMet)))
	}
	for _, b := range sortedKeys(s.Base.Bars.Level) {
		if _, ok := head.Bars.Level[b]; !ok {
			why = append(why, fmt.Sprintf("the attestation at %s removed", b))
		}
	}
	if len(why) > 0 {
		switch {
		case lowering != nil:
			out = append(out, stateFinding(doc, RuleBarLowered, Allow, "", baseMet,
				fmt.Sprintf("%s; recorded by %s: %s", strings.Join(why, "; "), lowering.By, lowering.Reason), ""))
		case s.Head == nil:
			out = append(out, stateFinding(doc, RuleBarLowered, Block, baseMet, baseMet,
				fmt.Sprintf("the state file was removed while the document remains: %s dropped by hand", baseMet),
				lowerFix(doc, state.File(doc))))
		default:
			out = append(out, stateFinding(doc, RuleBarLowered, Block, baseMet, baseMet,
				strings.Join(why, "; ")+" with no history entry naming who and why: the state file was edited by hand",
				lowerFix(doc, state.File(doc))))
		}
	}
	if s.Head == nil {
		return out
	}
	// A bar lowered on record and attested again may carry a new
	// tolerance; every other level keeps the one the base recorded.
	reattested := reattestedAfterLowering(s.Bars, s.Base, s.Head)
	for _, b := range sortedKeys(head.Bars.Level) {
		was, ok := s.Base.Bars.Level[b]
		if !ok || reattested[b] {
			continue
		}
		now := head.Bars.Level[b]
		for _, id := range sortedKeys(now.Tolerated) {
			if now.Tolerated[id] <= was.Tolerated[id] || !sameRule(was, now, id) {
				continue
			}
			out = append(out, stateFinding(doc, RuleToleranceRaised, Block, b, b+"\x00"+id,
				fmt.Sprintf("the tolerance of %s at %s rose from %d to %d while the rule is unchanged, with no lowering recorded: a tolerated count never rises",
					id, b, was.Tolerated[id], now.Tolerated[id]),
				lowerFix(doc, state.File(doc))))
		}
	}
	return out
}

// sameRule says whether both attestations recorded rule id with one hash.
func sameRule(a, b state.Attestation, id string) bool {
	for k, h := range a.ContractItems {
		if _, rid, ok := strings.Cut(k, ":"); ok && rid == id && h != "" && b.ContractItems[k] == h {
			return true
		}
	}
	return false
}

// newLowering returns a lower entry that the history has now and did not
// have at the base, naming who and why, to a bar no higher than the one met
// now; nil when there is none.
func newLowering(bars []string, base, head *state.Doc) *state.Event {
	if head == nil {
		return nil
	}
	top := rank(bars, head.Bars.Met)
	for _, e := range newEvents(base, head) {
		if isLowering(e) && (e.Bar == None || rank(bars, e.Bar) <= top) {
			return &e
		}
	}
	return nil
}

// isLowering says whether e lowers a bar and names who and why.
func isLowering(e state.Event) bool {
	return e.Event == EventLower && e.By != "" && e.Reason != ""
}

// reattestedAfterLowering returns the bars attested again, in the history
// now, after a new lowering on record that took them away.
func reattestedAfterLowering(bars []string, base, head *state.Doc) map[string]bool {
	out := map[string]bool{}
	lowered := -2 // the rank a lowering went down to; -2 is none yet
	for _, e := range newEvents(base, head) {
		switch {
		case isLowering(e):
			r := rank(bars, e.Bar)
			if e.Bar == None {
				r = -1
			}
			if lowered == -2 || r < lowered {
				lowered = r
			}
		case e.Event == EventAttest && lowered > -2 && rank(bars, e.Bar) > lowered:
			out[e.Bar] = true
		}
	}
	return out
}

// newEvents are the history entries of head that base does not have, in
// order.
func newEvents(base, head *state.Doc) []state.Event {
	seen := map[state.Event]int{}
	for _, e := range base.History {
		seen[e]++
	}
	var out []state.Event
	for _, e := range head.History {
		if seen[e] > 0 {
			seen[e]--
			continue
		}
		out = append(out, e)
	}
	return out
}

func lowerFix(doc, file string) string {
	return fmt.Sprintf("restore %s from the base, or lower the bar on record: cairn attest %q --lower-to <bar|none> --by NAME --reason WHY", file, doc)
}

func orNone(b string) string {
	if b == "" {
		return None
	}
	return b
}

// stateFinding is a finding the ratchet makes itself. bar is the bar it
// concerns, "" for one that is listed only; key goes into the fingerprint.
func stateFinding(doc, ruleID, ratchet, bar, key, message, fix string) finding.Finding {
	level := "error"
	switch ratchet {
	case Warn:
		level = "warning"
	case Allow:
		level, bar = "note", ""
	}
	return finding.Finding{
		Rule:        ruleID,
		Layer:       LayerState,
		Bar:         bar,
		Level:       level,
		Doc:         doc,
		Message:     message,
		Fix:         fix,
		Fingerprint: finding.Fingerprint(doc, ruleID, "", key),
		Ratchet:     ratchet,
		Source:      "deterministic",
	}
}

// Removed is the warning for a document the change deleted, or moved where
// nothing matched it, that had met a bar: it names the old path and the bar.
// Deleting a document is the author's right, so it never blocks. met "" gives
// nothing.
//
// See docs/architecture.md#identity.
func Removed(doc, met string) []finding.Finding {
	if met == "" {
		return nil
	}
	return []finding.Finding{stateFinding(doc, RuleDocumentRemoved, Warn, met, met,
		fmt.Sprintf("%s is gone and nothing in the change matches it; it had met %s", doc, met),
		fmt.Sprintf("if it moved, attest the new path again: cairn attest <new path> --bar %s", met))}
}

// Report is one document of the contract-change report: the document now,
// checked at its met bar under the contracts of the change (Head) and of the
// base (Base).
type Report struct {
	Doc         string
	ContentHash string
	State       *state.Doc
	Met         string
	Head, Base  Side
}

// Side is a document checked under one set of contracts.
type Side struct {
	// Bars are the bar names of that side's model, lowest first.
	Bars []string
	// Findings are what that side's rules found at Met and below.
	Findings []finding.Finding
	// Items are that side's rules and criteria of the document's contract.
	Items []contract.Item
}

// ContractChange is the contract-change report for one document: what fails
// its met bar under the contracts of the change and did not under the base,
// each a warning. A contract author sees the blast radius; nobody is
// blocked by it.
//
// See docs/architecture.md#contract-changes.
func ContractChange(r Report) []finding.Finding {
	failing := func(sd Side) []finding.Finding {
		if rank(sd.Bars, r.Met) < 0 {
			return nil
		}
		in := Input{Doc: r.Doc, Bars: sd.Bars, Bar: r.Met, Findings: sd.Findings, Items: sd.Items,
			Grades: CurrentGrades(r.State, r.ContentHash, sd.Items)}
		if r.State != nil {
			in.Tolerated = r.State.Bars.Level[r.Met].Tolerated
		}
		res, err := Verdict(in)
		if err != nil {
			return nil
		}
		return res.Failing
	}
	before := map[string]bool{}
	for _, f := range failing(r.Base) {
		before[f.Rule+"\x00"+f.Fingerprint] = true
	}
	var out []finding.Finding
	for _, f := range failing(r.Head) {
		if before[f.Rule+"\x00"+f.Fingerprint] {
			continue
		}
		f.Ratchet, f.Level = Warn, "warning"
		f.Message = contractChangePrefix + f.Message
		out = append(out, f)
	}
	return out
}

// CurrentGrades maps each criterion of items to its verdict for the content
// hash: the override when there is one, else the latest stored grade keyed by
// this content and the criterion's item hash, whatever the judge. A
// criterion with neither is missing. A state of another hash version has no
// usable grade.
//
// See docs/architecture.md#bar-verdict.
func CurrentGrades(st *state.Doc, contentHash string, items []contract.Item) map[string]string {
	if st == nil || st.HashVersion != hash.HashVersion {
		return nil
	}
	out := map[string]string{}
	for _, it := range items {
		if it.Kind != contract.KindCriterion {
			continue
		}
		if o, ok := st.Overrides[it.ID]; ok && o.Verdict != "" {
			out[it.ID] = o.Verdict
			continue
		}
		prefix := contentHash + "/" + it.Hash + "/"
		var keys []string
		for k := range st.Grades[it.ID] {
			if strings.HasPrefix(k, prefix) {
				keys = append(keys, k)
			}
		}
		// The latest grade wins; on one date, the key that sorts last,
		// which is a --fresh regrade.
		sort.Slice(keys, func(i, j int) bool {
			a, b := st.Grades[it.ID][keys[i]], st.Grades[it.ID][keys[j]]
			if a.Date != b.Date {
				return a.Date < b.Date
			}
			return keys[i] < keys[j]
		})
		if len(keys) > 0 {
			out[it.ID] = st.Grades[it.ID][keys[len(keys)-1]].Verdict
		}
	}
	return out
}
