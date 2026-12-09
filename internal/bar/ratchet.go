package bar

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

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
	// A grade or an override the change wrote with no history event to
	// match it, one the change recorded with its event, and an override
	// the change removed with its event.
	RuleGradeUnrecorded    = "grade-unrecorded"
	RuleOverrideUnrecorded = "override-unrecorded"
	RuleGradeRecorded      = "grade-recorded"
	RuleOverrideRecorded   = "override-recorded"
	RuleOverrideRemoved    = "override-removed"
	// The stored runs of a criterion the change replaced with grade --redo,
	// listed with the verdicts its redo event says it discarded.
	RuleGradeRedone = "grade-redone"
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
	// Quotable is the text every stored quote of the document now is
	// searched in, as the caller prepares it (see Grades). Empty, no pass can
	// be read.
	Quotable string
	// NotApplicable maps each criterion of Items that does not apply to the
	// document now to why, as the caller decides it (see Grades).
	NotApplicable map[string]string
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
// history entry, a tolerance raised by hand, a grade or an override written
// with no history event, and a state file that does not parse block. A rule
// the attestation did not record, a criterion with no grade for the current
// content, drift and every finding of a document that has met no bar warn. A
// lowering with a named, reasoned history entry, and each grade and override
// the change records, are listed. Tolerated and advisory findings are left
// out.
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
		out = append(out, gradeChanges(s)...)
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

	grades := Grades(s.Head, s.ContentHash, s.Quotable, s.Items, s.NotApplicable)
	failing, _ := criteria(Input{Doc: doc, Bars: s.Bars, Bar: at, Items: s.Items, Grades: grades})
	for _, f := range failing {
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

// How a grade or an override differs from the base.
const (
	recordAdded   = "added"
	recordChanged = "changed"
	recordRemoved = "removed"
)

// record is one grade or override that differs between the base and now:
// the record now, or the one at the base when it was removed.
type record struct {
	criterion string
	change    string
	override  bool
	key       string // a grade's key; "" for an override
	grade     state.Verdict
	ovr       state.Override
}

// gradeChanges compares the grades and overrides now with those at the base,
// the tripwire on the state file. Every grade and override the change adds or
// changes is listed, and so is every override it removes with its event. A
// grade added, changed, or removed while it held its criterion below pass for
// the content now, with no new grade event naming its criterion (see
// hasEvent), blocks; so does an override with no new override event naming
// its criterion, who and why. grade and grade --override write that event, so
// a record without one was written by hand. A grade changed in place, and a
// run removed while its group of content, item, prompt and judge keeps a
// record, are held to the redo rule instead (see redoChanges). A document that
// has met no bar is warned instead. A pass removed from a group that is gone
// is not caught here: its criterion reads as not graded, which warns.
//
// The event is not proof. Whoever can write the state file can write the
// event too, and a record with a real quote then passes; the change shows
// the record's judge, transport and quote to its reviewer.
//
// See docs/architecture.md#the-ratchet-in-ci.
func gradeChanges(s Subject) []finding.Finding {
	if s.Head == nil {
		return nil
	}
	doc := s.Change.Path
	events := s.Head.History
	if s.Base != nil {
		events = newEvents(s.Base, s.Head)
	}
	ratchet := Block
	if s.Met() == "" {
		// It has met nothing, so it has nothing to lose.
		ratchet = Warn
	}
	items := map[string]string{}
	for _, it := range s.Items {
		if it.Kind == contract.KindCriterion {
			items[it.ID] = it.Hash
		}
	}

	type gap struct {
		criterion string
		override  bool
		changes   []string
	}
	var gaps []*gap
	var listed, redone []finding.Finding
	// The groups of runs, one prompt and judge for one content and item, that
	// hold a record now: a run removed from one of them was replaced, not
	// pruned. See redoChanges.
	persists := map[string]bool{}
	for id, byKey := range s.Head.Grades {
		for k := range byKey {
			if g, ok := groupOf(k); ok {
				persists[id+"\x00"+g] = true
			}
		}
	}
	replaced := map[string][]record{} // criterion and group to its runs removed
	file := state.File(doc)
	for _, r := range diffRecords(s.Base, s.Head) {
		if !r.override && r.change == recordChanged {
			if parts, ok := splitKey(r.key); ok {
				// No command rewrites a run: a new run takes the next number.
				listed = append(listed, listing(doc, r))
				redone = append(redone, stateFinding(doc, RuleGradeUnrecorded, ratchet, s.Bar(), r.criterion+"\x00"+r.key,
					fmt.Sprintf("run %s of %s changed in place: no command of Cairn rewrites a stored run, so the state file was edited by hand", parts[4], r.criterion),
					fmt.Sprintf("restore %s from the base, then ask again with cairn grade %q --criterion %s --redo", file, doc, r.criterion)))
				continue
			}
		}
		// A record of a criterion that does not apply is not read, so its
		// removal raises nothing (heldBelowPass).
		if _, na := s.NotApplicable[r.criterion]; !r.override && r.change == recordRemoved && !na {
			if g, ok := groupOf(r.key); ok && persists[r.criterion+"\x00"+g] {
				replaced[r.criterion+"\x00"+g] = append(replaced[r.criterion+"\x00"+g], r)
				continue
			}
		}
		if r.change == recordRemoved && r.override {
			if e, ok := overrideEvent(events, r.criterion); ok {
				listed = append(listed, stateFinding(doc, RuleOverrideRemoved, Allow, "", r.criterion,
					fmt.Sprintf("%s: override %s removed by %s on %s: %s", r.criterion, r.ovr.Verdict, e.By, e.Date, e.Reason), ""))
				continue
			}
		}
		if r.change == recordRemoved {
			if !heldBelowPass(r, s, items) {
				continue
			}
		} else {
			listed = append(listed, listing(doc, r))
		}
		if hasEvent(events, r) {
			continue
		}
		if n := len(gaps); n == 0 || gaps[n-1].criterion != r.criterion || gaps[n-1].override != r.override {
			gaps = append(gaps, &gap{criterion: r.criterion, override: r.override})
		}
		g := gaps[len(gaps)-1]
		if !slices.Contains(g.changes, r.change) {
			g.changes = append(g.changes, r.change)
		}
	}

	var out []finding.Finding
	for _, g := range gaps {
		if g.override {
			out = append(out, stateFinding(doc, RuleOverrideUnrecorded, ratchet, s.Bar(), g.criterion,
				fmt.Sprintf("the override of %s %s with no new override event naming who and why: the state file was edited by hand", g.criterion, andList(g.changes)),
				fmt.Sprintf("restore %s from the base, then record the override: cairn grade %q --override %s=<pass|fail|unknown|n/a|none> --reason WHY", file, doc, g.criterion)))
			continue
		}
		out = append(out, stateFinding(doc, RuleGradeUnrecorded, ratchet, s.Bar(), g.criterion,
			fmt.Sprintf("grades of %s %s with no new grade event in the history: the state file was edited by hand", g.criterion, andList(g.changes)),
			fmt.Sprintf("restore %s from the base, then record the verdict with cairn grade %q, or name one: cairn grade %q --override %s=<pass|fail|unknown|n/a> --reason WHY", file, doc, doc, g.criterion)))
	}
	blocks, redoListed := redoChanges(s, events, replaced, ratchet)
	out = append(out, redone...)
	out = append(out, blocks...)
	out = append(out, listed...)
	return append(out, redoListed...)
}

// groupOf is the content, item, prompt and judge of a grade key: the group
// whose runs make one majority. false for a key of another shape.
func groupOf(key string) (string, bool) {
	parts, ok := splitKey(key)
	if !ok {
		return "", false
	}
	return strings.Join(parts[:4], "/"), true
}

// redoChanges checks the runs the change replaced against the new redo
// events, and lists each redo event. replaced maps a criterion and a group
// that still holds a record now to its runs removed: only grade --redo
// removes a run and keeps its group, so each such group needs a new redo
// event of its criterion, by someone, of its judge when the event names one.
// The first such event of the criterion must say it replaced every run the
// group held at the base, in run order, and no run of the group may remain
// from the base, since a redo discards them all. A redo event may name more
// runs than the change removed only after a grade event of its criterion in
// the change, which stored the runs it then replaced. Every redo event needs
// a grade event of its criterion after it: a redo that asked nothing again
// would leave the criterion emptied. Each failure is a hand edit.
//
// See docs/architecture.md#the-ratchet-in-ci.
func redoChanges(s Subject, events []state.Event, replaced map[string][]record, ratchet string) (blocks, listed []finding.Finding) {
	doc := s.Change.Path
	file := state.File(doc)
	redoFix := func(id string) string {
		return fmt.Sprintf("restore %s from the base, then replace the runs on record: cairn grade %q --criterion %s --redo", file, doc, id)
	}
	block := func(id, key, msg string) {
		blocks = append(blocks, stateFinding(doc, RuleGradeUnrecorded, ratchet, s.Bar(), id+"\x00redo\x00"+key, msg, redoFix(id)))
	}
	// removed is, per redo event, the verdicts of the runs at the base it
	// accounts for.
	removed := map[int][]string{}
	for _, key := range sortedKeys(replaced) {
		runs := replaced[key]
		id, group, _ := strings.Cut(key, "\x00")
		judge := group[strings.LastIndex(group, "/")+1:]
		at := -1
		for i, e := range events {
			if _, used := removed[i]; !used && isRedo(e) && e.Criterion == id && (e.Judge == "" || e.Judge == judge) {
				at = i
				break
			}
		}
		var gone, kept []string
		for _, b := range baseRuns(s.Base, id, group) {
			if _, ok := s.Head.Grades[id][b.key]; ok {
				kept = append(kept, b.run)
			} else {
				gone = append(gone, vocabulary(b.verdict))
			}
		}
		var nums []string
		for _, r := range runs {
			p, _ := splitKey(r.key)
			nums = append(nums, p[4])
		}
		word := "run"
		if len(nums) > 1 {
			word = "runs"
		}
		switch {
		case at < 0:
			block(id, group, fmt.Sprintf("%s %s of %s removed while runs of the same prompt and judge remain, with no new redo event: the state file was edited by hand", word, andList(nums), id))
		case len(kept) > 0:
			block(id, group, fmt.Sprintf("%s %s of %s removed beside run %s kept from the base: grade --redo discards every stored run, so the state file was edited by hand", word, andList(nums), id, andList(kept)))
			removed[at] = gone
		default:
			removed[at] = gone
		}
	}
	added := map[string]int{} // criterion and judge to the runs the change added
	for _, r := range diffRecords(s.Base, s.Head) {
		if p, ok := splitKey(r.key); ok && !r.override && r.change == recordAdded {
			added[r.criterion+"\x00"+p[3]]++
		}
	}
	for i, e := range events {
		if !isRedo(e) {
			continue
		}
		said := splitVerdicts(e.Replaced)
		gone := removed[i]
		graded := func(from, to int) bool {
			for _, g := range events[from:to] {
				if g.Event == state.EventGrade && g.By != "" && g.Criterion == e.Criterion && (e.Judge == "" || g.Judge == "" || g.Judge == e.Judge) {
					return true
				}
			}
			return false
		}
		switch {
		case len(said) < len(gone) || !slices.Equal(said[:len(gone)], gone) || (len(said) > len(gone) && !graded(0, i)):
			block(e.Criterion, strconv.Itoa(i), fmt.Sprintf("the redo event of %s says it replaced %s, but the change removed %s: the state file was edited by hand",
				e.Criterion, orNothing(strings.Join(said, ", ")), orNothing(strings.Join(gone, ", "))))
		case !graded(i+1, len(events)):
			block(e.Criterion, strconv.Itoa(i), fmt.Sprintf("a redo event of %s with no grade event after it: the runs it replaced were not asked again, so the state file was edited by hand", e.Criterion))
		}
		msg := fmt.Sprintf("%s: runs replaced by %s on %s: %s", e.Criterion, e.By, e.Date, orNothing(e.Replaced))
		if n := added[e.Criterion+"\x00"+e.Judge]; e.Judge != "" {
			msg += fmt.Sprintf("; %s by %s in the change", plural(n, "new run"), e.Judge)
		}
		if e.Reason != "" {
			msg += ": " + e.Reason
		}
		listed = append(listed, stateFinding(doc, RuleGradeRedone, Allow, "", e.Criterion+"\x00"+strconv.Itoa(i), msg, ""))
	}
	return blocks, listed
}

// isRedo says whether e is a redo event that names its criterion and who.
func isRedo(e state.Event) bool {
	return e.Event == state.EventRedo && e.By != "" && e.Criterion != ""
}

// baseRun is one run of a group stored at the base.
type baseRun struct {
	key, run, verdict string
}

// baseRuns are the runs of criterion id in group at the base, in run order.
func baseRuns(base *state.Doc, id, group string) []baseRun {
	if base == nil {
		return nil
	}
	var out []baseRun
	for k, v := range base.Grades[id] {
		if g, ok := groupOf(k); ok && g == group {
			out = append(out, baseRun{key: k, run: k[strings.LastIndex(k, "/")+1:], verdict: v.Verdict})
		}
	}
	slices.SortFunc(out, func(a, b baseRun) int {
		x, _ := strconv.Atoi(a.run)
		y, _ := strconv.Atoi(b.run)
		return x - y
	})
	return out
}

// splitVerdicts reads the replaced value of a redo event: verdicts joined by
// ", ", each read through the vocabulary of a grade record.
func splitVerdicts(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var out []string
	for _, v := range strings.Split(s, ",") {
		out = append(out, vocabulary(strings.TrimSpace(v)))
	}
	return out
}

// plural is "1 new run" or "2 new runs".
func plural(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

// orNothing is s, or "nothing" when s is empty.
func orNothing(s string) string {
	if s == "" {
		return "nothing"
	}
	return s
}

// diffRecords lists the grades and overrides that differ between base and
// head, by criterion, a criterion's grades by key before its override. A nil
// state holds none.
func diffRecords(base, head *state.Doc) []record {
	var was, now state.Doc
	if base != nil {
		was = *base
	}
	if head != nil {
		now = *head
	}
	ids := map[string]bool{}
	for _, m := range []map[string]map[string]state.Verdict{was.Grades, now.Grades} {
		for id := range m {
			ids[id] = true
		}
	}
	for _, m := range []map[string]state.Override{was.Overrides, now.Overrides} {
		for id := range m {
			ids[id] = true
		}
	}
	var out []record
	for _, id := range sortedKeys(ids) {
		keys := map[string]bool{}
		for k := range was.Grades[id] {
			keys[k] = true
		}
		for k := range now.Grades[id] {
			keys[k] = true
		}
		for _, k := range sortedKeys(keys) {
			b, inBase := was.Grades[id][k]
			h, inHead := now.Grades[id][k]
			if c := changeOf(inBase, inHead, b == h); c != "" {
				r := record{criterion: id, change: c, key: k, grade: h}
				if c == recordRemoved {
					r.grade = b
				}
				out = append(out, r)
			}
		}
		b, inBase := was.Overrides[id]
		h, inHead := now.Overrides[id]
		if c := changeOf(inBase, inHead, b == h); c != "" {
			r := record{criterion: id, change: c, override: true, ovr: h}
			if c == recordRemoved {
				r.ovr = b
			}
			out = append(out, r)
		}
	}
	return out
}

// changeOf is how a record differs from the base; "" when it does not.
func changeOf(inBase, inHead, same bool) string {
	switch {
	case inHead && !inBase:
		return recordAdded
	case inHead && !same:
		return recordChanged
	case inBase && !inHead:
		return recordRemoved
	}
	return ""
}

// heldBelowPass says whether a removed record was read for the criterion's
// content and item now and did not read as a pass: removing it can only
// raise the grade read. A grade record of a criterion that does not apply was
// not read, so removing it raises nothing; an override is read before the
// test, so its removal is judged as for any criterion.
func heldBelowPass(r record, s Subject, items map[string]string) bool {
	item, ok := items[r.criterion]
	if !ok {
		return false
	}
	if r.override {
		return r.ovr.ContentHash == s.ContentHash && overrideVocabulary(r.ovr.Verdict) != GradePass
	}
	if _, na := s.NotApplicable[r.criterion]; na {
		return false
	}
	parts, ok := splitKey(r.key)
	return ok && parts[0] == s.ContentHash && parts[1] == item && quoted(r.grade, s.Quotable).verdict != GradePass
}

// hasEvent says whether events hold the event that records r: an override
// event that names the criterion, who and why, or a grade event that names
// who and the criterion, as grade writes one per criterion a run grades. A
// grade event that names no criterion records nothing. When the event and
// the key of a grade added or changed both name a judge, they are the same
// judge. A grade removed needs no judge to match: a run of a new judge
// removes the records of the old one.
func hasEvent(events []state.Event, r record) bool {
	if r.override {
		_, ok := overrideEvent(events, r.criterion)
		return ok
	}
	judge := ""
	if parts, ok := splitKey(r.key); ok && r.change != recordRemoved {
		judge = parts[3]
	}
	for _, e := range events {
		if e.Event == state.EventGrade && e.By != "" && e.Criterion == r.criterion &&
			(judge == "" || e.Judge == "" || e.Judge == judge) {
			return true
		}
	}
	return false
}

// overrideEvent returns the last of events that records an override of
// criterion: one that names it, who and why.
func overrideEvent(events []state.Event, criterion string) (state.Event, bool) {
	for i := len(events) - 1; i >= 0; i-- {
		if e := events[i]; e.Event == state.EventOverride && e.Criterion == criterion && e.By != "" && e.Reason != "" {
			return e, true
		}
	}
	return state.Event{}, false
}

// listing is the line of the job output for a grade or override the change
// records: criterion, verdict, judge or person, date, and transport.
func listing(doc string, r record) finding.Finding {
	if r.override {
		o := r.ovr
		return stateFinding(doc, RuleOverrideRecorded, Allow, "", r.criterion,
			fmt.Sprintf("%s: overridden %s by %s on %s: %s", r.criterion, o.Verdict, o.By, o.Date, o.Note), "")
	}
	v := r.grade
	judge, run := "a key of another shape", ""
	if parts, ok := splitKey(r.key); ok {
		judge, run = parts[3], parts[4]
	}
	msg := fmt.Sprintf("%s: %s by %s on %s", r.criterion, v.Verdict, judge, v.Date)
	if run != "" && run != "1" {
		msg += ", run " + run
	}
	if v.Transport != "" {
		msg += " (" + v.Transport + ")"
	}
	return stateFinding(doc, RuleGradeRecorded, Allow, "", r.criterion+"\x00"+r.key, msg, "")
}

// andList joins words as "a, b and c".
func andList(words []string) string {
	if len(words) < 2 {
		return strings.Join(words, "")
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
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
	// Quotable is the text a stored quote is searched in, as in Subject.
	Quotable   string
	State      *state.Doc
	Met        string
	Head, Base Side
}

// Side is a document checked under one set of contracts.
type Side struct {
	// Bars are the bar names of that side's model, lowest first.
	Bars []string
	// Findings are what that side's rules found at Met and below.
	Findings []finding.Finding
	// Items are that side's rules and criteria of the document's contract.
	Items []contract.Item
	// NotApplicable maps each criterion of Items that does not apply to the
	// document under that side's contracts to why, as in Subject.
	NotApplicable map[string]string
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
			Grades: Grades(r.State, r.ContentHash, r.Quotable, sd.Items, sd.NotApplicable)}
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

// Grade is what a criterion reads for the current content: a named override,
// or the stored verdicts of one prompt and judge.
type Grade struct {
	// Verdict is GradePass, GradeFail or GradeUnknown, or GradeNA for a
	// criterion that does not apply, whose Note then says why.
	Verdict string
	// Judge is the judge of the verdicts read, as name@version; "" for an
	// override.
	Judge string
	// Prompt is the prompt hash of the verdicts read; "" for an override.
	// No verdict depends on it.
	Prompt string
	// Date is the day of the latest verdict read, or of the override.
	Date string
	// Override is set when a named override decided; By and Note are then
	// who made it and why.
	Override bool
	By, Note string
	// Unquoted is the verdict a judge stored with a quote that is not in the
	// document now, or a pass with a quote shorter than MinQuote, which was
	// read as GradeUnknown; "" when every quote read was found.
	Unquoted string
	// Short is set when the quote Unquoted names was too short for a pass.
	Short bool
}

// MinQuote is the fewest characters a stored pass's quote must have, after
// its whitespace collapses, to be read as a pass. It is the minimum the judge
// package holds a new pass to, counted on the quote as judge stores it; bar
// may not import it, so a test outside both packages keeps the two equal.
const MinQuote = 12

// message is the finding message of a grade that does not pass.
func (g Grade) message() string {
	switch {
	case g.Override:
		return fmt.Sprintf("overridden by %s on %s: %s", g.By, g.Date, g.Note)
	case g.Short && g.Verdict == GradeUnknown:
		return "graded " + g.Unquoted + " but the quote is too short to support a pass"
	case g.Unquoted != "" && g.Verdict == GradeUnknown:
		return "graded " + g.Unquoted + " but the quote is not in the document"
	}
	return fmt.Sprintf("graded %s by %s on %s", g.Verdict, g.Judge, g.Date)
}

// Grades maps each criterion of items to its grade for the content: the
// override made on this content when there is one, else the verdicts stored
// under a key that starts with this content hash and the criterion's item
// hash. Of those, the group of one prompt and judge with the latest date is
// read (on one date, the group whose key sorts last), and the majority of its
// runs decides; a tie is GradeUnknown. The prompt and the judge are not
// compared with anything, so the answer does not change with the binary's
// prompt: grade alone re-asks when they differ.
//
// quotable is the text a stored quote is searched in: the forms of the
// document's text a quote may be stored in, one per line, which the caller
// prepares; bar knows no Markdown. A stored quote has its whitespace
// collapsed before the search, so it holds no line break and is found only
// within one form. A stored pass whose quote, so collapsed, is shorter than
// MinQuote or not in it reads as GradeUnknown, and so does a fail that
// quotes something not in it; a fail with no quote stands, since an absence
// has nothing to quote.
// An override needs no quote. A verdict or an override outside the
// vocabulary reads as GradeUnknown. A key not of the shape
// <content>/<item>/<prompt>/<judge>/<run> is ignored. A criterion with
// nothing for the content is missing, which is "not graded". A state of
// another hash version has no usable grade.
//
// notApplicable maps each criterion that does not apply to the document now
// to why, as the caller decides it from the contract and the text; bar knows
// neither. Such a criterion reads GradeNA with why as its Note, whatever
// state there is, unless an override for the content decides first; its
// stored verdicts are not read. No grade record holds GradeNA: a stored
// verdict that says it is outside the vocabulary. An override may say it, and
// then reads GradeNA with its Note worded as a reason, for any criterion.
//
// See docs/architecture.md#bar-verdict and docs/architecture.md#cache.
func Grades(st *state.Doc, contentHash, quotable string, items []contract.Item, notApplicable map[string]string) map[string]Grade {
	usable := st != nil && st.HashVersion == hash.HashVersion && contentHash != ""
	var out map[string]Grade
	if usable {
		out = map[string]Grade{}
	}
	for _, it := range items {
		if it.Kind != contract.KindCriterion {
			continue
		}
		if usable {
			if o, ok := st.Overrides[it.ID]; ok && o.ContentHash == contentHash {
				g := Grade{Verdict: overrideVocabulary(o.Verdict), Date: o.Date, Override: true, By: o.By, Note: o.Note}
				if g.Verdict == GradeNA {
					// Worded as the mechanical reason is, so every command
					// shows who decided it and why, apart from a failed test.
					g.Note = fmt.Sprintf("%soverridden by %s on %s: %s", NotApplicablePrefix, o.By, o.Date, o.Note)
				}
				out[it.ID] = g
				continue
			}
		}
		if why, ok := notApplicable[it.ID]; ok {
			if out == nil {
				out = map[string]Grade{}
			}
			out[it.ID] = Grade{Verdict: GradeNA, Note: why}
			continue
		}
		if !usable {
			continue
		}
		if g, ok := stored(st.Grades[it.ID], contentHash, it.Hash, quotable); ok {
			out[it.ID] = g
		}
	}
	return out
}

// vocabulary returns v when it is a verdict a judge can record, else
// GradeUnknown. GradeNA is not one: a grade record that says it reads unknown.
func vocabulary(v string) string {
	switch v {
	case GradePass, GradeFail, GradeUnknown:
		return v
	}
	return GradeUnknown
}

// overrideVocabulary returns v when it is a verdict a named person can record
// in an override, else GradeUnknown. It is vocabulary and GradeNA: only a
// person decides that a criterion does not apply when its test says it does.
func overrideVocabulary(v string) string {
	if v == GradeNA {
		return v
	}
	return vocabulary(v)
}

// run is one stored verdict of a group, as read.
type run struct {
	verdict  string
	unquoted string
	short    bool
}

// group is the stored verdicts of one prompt and judge.
type group struct {
	prompt, judge, date, last string
	runs                      []run
}

// stored reads the verdicts of one criterion for content and item; false when
// there is none.
func stored(byKey map[string]state.Verdict, content, item, quotable string) (Grade, bool) {
	groups := map[string]*group{}
	// In key order, so the quote a grade names does not depend on map order.
	for _, k := range sortedKeys(byKey) {
		v := byKey[k]
		parts, ok := splitKey(k)
		if !ok || parts[0] != content || parts[1] != item {
			continue
		}
		id := parts[2] + "/" + parts[3]
		g := groups[id]
		if g == nil {
			g = &group{prompt: parts[2], judge: parts[3]}
			groups[id] = g
		}
		g.date = max(g.date, v.Date)
		g.last = max(g.last, k)
		g.runs = append(g.runs, quoted(v, quotable))
	}
	var pick *group
	for _, g := range groups {
		if pick == nil || g.date > pick.date || (g.date == pick.date && g.last > pick.last) {
			pick = g
		}
	}
	if pick == nil {
		return Grade{}, false
	}
	out := Grade{Verdict: majority(pick.runs), Judge: pick.judge, Prompt: pick.prompt, Date: pick.date}
	for _, r := range pick.runs {
		// A pass without its quote is the one to name, whatever the order.
		if r.unquoted != "" && out.Unquoted != GradePass {
			out.Unquoted, out.Short = r.unquoted, r.short
		}
	}
	return out, true
}

// splitKey splits a stored verdict's key into content, item, prompt, judge
// and run; false when it is not of that shape, and so is never read.
func splitKey(k string) ([]string, bool) {
	parts := strings.Split(k, "/")
	if len(parts) != 5 || parts[2] == "" || !validJudge(parts[3]) {
		return nil, false
	}
	if n, err := strconv.Atoi(parts[4]); err != nil || n < 1 || strconv.Itoa(n) != parts[4] {
		return nil, false
	}
	return parts, true
}

// validJudge says whether a key's judge is name@version with no whitespace;
// "/" cannot occur, as it separates the key.
func validJudge(j string) bool {
	name, version, ok := strings.Cut(j, "@")
	return ok && name != "" && version != "" && !strings.ContainsAny(j, " \t\r\n\v\f")
}

// quoted is a stored verdict checked against the document now: a pass whose
// quote is shorter than MinQuote, and a pass or a fail that quotes whose
// quote is not found, read as unknown.
func quoted(v state.Verdict, quotable string) run {
	verdict := vocabulary(v.Verdict)
	q := strings.Join(strings.Fields(v.Evidence), " ")
	found := q != "" && strings.Contains(quotable, q)
	switch {
	case verdict == GradePass && q != "" && utf8.RuneCountInString(q) < MinQuote:
		return run{verdict: GradeUnknown, unquoted: verdict, short: true}
	case verdict == GradePass && !found, verdict == GradeFail && q != "" && !found:
		return run{verdict: GradeUnknown, unquoted: verdict}
	}
	return run{verdict: verdict}
}

// majority is the verdict more than half of the runs gave, else GradeUnknown.
func majority(runs []run) string {
	n := map[string]int{}
	for _, r := range runs {
		n[r.verdict]++
	}
	for v, c := range n {
		if 2*c > len(runs) {
			return v
		}
	}
	return GradeUnknown
}
