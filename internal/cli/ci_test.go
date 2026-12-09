package cli

import (
	"context"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/bar"
	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/gitx"
	"github.com/rfizzle/cairn/internal/state"
)

// mergeBase is the commit the fake git reports as the merge base of main and
// HEAD.
const mergeBase = "0b1e2c3d"

const releaseProcess = "Standards/Release Process.md"

// ciRepo is a copy of the fixture with a fake git: commit records the tree as
// the merge base, and ci compares the tree now with it.
type ciRepo struct {
	t    *testing.T
	root string
	base map[string]string
}

func newCIRepo(t *testing.T) *ciRepo {
	t.Helper()
	return &ciRepo{t: t, root: handbook(t, true)}
}

// snapshot is every file under the root, path to content.
func (c *ciRepo) snapshot() map[string]string {
	c.t.Helper()
	out := map[string]string{}
	err := fs.WalkDir(os.DirFS(c.root), ".", func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		b, err := os.ReadFile(filepath.Join(c.root, filepath.FromSlash(p)))
		out[p] = string(b)
		return err
	})
	if err != nil {
		c.t.Fatal(err)
	}
	return out
}

// commit makes the tree now the merge base.
func (c *ciRepo) commit() { c.base = c.snapshot() }

// cairn runs a command that must succeed.
func (c *ciRepo) cairn(args ...string) {
	c.t.Helper()
	if code, out, errOut := run(c.t, c.root, args...); code != ExitOK {
		c.t.Fatalf("cairn %s: exit %d\n%s%s", strings.Join(args, " "), code, out, errOut)
	}
}

// git is the fake git for the tree now: the changed set is the difference
// from the merge base, with renames as given (new path to old path).
func (c *ciRepo) git(renames map[string]string) gitx.Fake {
	c.t.Helper()
	head := c.snapshot()
	old := map[string]bool{}
	for _, o := range renames {
		old[o] = true
	}
	var changes []gitx.Change
	files := make([]string, 0, len(head))
	for p, now := range head {
		files = append(files, p)
		was, ok := c.base[p]
		switch {
		case renames[p] != "":
			changes = append(changes, gitx.Change{Kind: 'R', Path: p, OldPath: renames[p], Similarity: 90})
		case !ok:
			changes = append(changes, gitx.Change{Kind: 'A', Path: p})
		case was != now:
			changes = append(changes, gitx.Change{Kind: 'M', Path: p})
		}
	}
	for p := range c.base {
		if _, ok := head[p]; !ok && !old[p] {
			changes = append(changes, gitx.Change{Kind: 'D', Path: p})
		}
	}
	sort.Strings(files)
	return gitx.Fake{
		Top:        c.root,
		Files:      files,
		MergeBases: map[[2]string]string{{"main", "HEAD"}: mergeBase},
		Changes:    map[string][]gitx.Change{mergeBase: changes},
		Trees:      map[string]map[string]string{mergeBase: c.base},
	}
}

// ci runs `cairn ci --base main` on the tree now.
func (c *ciRepo) ci(renames map[string]string, args ...string) (int, string, string) {
	c.t.Helper()
	env, out, errOut := testEnv()
	env.Dir = c.root
	env.Git = c.git(renames)
	code := Run(append([]string{"ci", "--base", "main"}, args...), env)
	return code, out.String(), errOut.String()
}

func (c *ciRepo) read(p string) string {
	c.t.Helper()
	b, err := os.ReadFile(filepath.Join(c.root, filepath.FromSlash(p)))
	if err != nil {
		c.t.Fatal(err)
	}
	return string(b)
}

func (c *ciRepo) write(p, content string) {
	c.t.Helper()
	if err := write(c.root, p, content); err != nil {
		c.t.Fatal(err)
	}
}

// edit replaces the one occurrence of old in p.
func (c *ciRepo) edit(p, old, new string) {
	c.t.Helper()
	text := c.read(p)
	if strings.Count(text, old) != 1 {
		c.t.Fatalf("%s holds %q %d times", p, old, strings.Count(text, old))
	}
	c.write(p, strings.Replace(text, old, new, 1))
}

func (c *ciRepo) remove(p string) {
	c.t.Helper()
	if err := os.Remove(filepath.Join(c.root, filepath.FromSlash(p))); err != nil {
		c.t.Fatal(err)
	}
}

// move renames a file as git mv does.
func (c *ciRepo) move(from, to string) {
	c.t.Helper()
	c.write(to, c.read(from))
	c.remove(from)
}

// regress gives Testing a placeholder, which the structure bar forbids.
func (c *ciRepo) regress(p string) {
	c.t.Helper()
	c.edit(p, "## Requirements\n", "## Requirements\n\nTODO: name the owner of each suite.\n")
}

// wantCode checks the exit code and that every want is in the output.
func wantCode(t *testing.T, code int, out, errOut string, wantExit int, want ...string) {
	t.Helper()
	if code != wantExit {
		t.Fatalf("exit %d, want %d\nstdout:\n%s\nstderr:\n%s", code, wantExit, out, errOut)
	}
	for _, w := range want {
		if !strings.Contains(out, w) {
			t.Errorf("output lacks %q:\n%s", w, out)
		}
	}
}

// One test per row of the ratchet table, in its order, built from the
// fixture, state written by attest and a fake git.
// See docs/architecture.md#the-ratchet-in-ci.

func TestCIBlocksARegressionInAnAttestedDocument(t *testing.T) {
	c := newCIRepo(t)
	c.cairn("attest", testing_, "--bar", "structure")
	c.commit()
	c.regress(testing_)
	for _, format := range []string{"txt", "json", "sarif"} {
		var args []string
		if format != "txt" {
			args = []string{"--format", format}
		}
		code, out, errOut := c.ci(nil, args...)
		wantCode(t, code, out, errOut, ExitFail, "placeholder", testing_, "block")
		golden(t, "ci/regression."+format, []byte(out))
	}
}

func TestCIWarnsWhenTheContractMovedUnderTheAttestation(t *testing.T) {
	c := newCIRepo(t)
	c.cairn("attest", testing_, "--bar", "structure")
	// A contract change merged after the attestation: the base holds it,
	// and the attestation recorded the rule before it.
	c.edit(".cairn/contracts/universal.toml", `forbid  = '\b(TODO|TBD|FIXME)\b'`, `forbid  = '\b(TODO|TBD|FIXME|XXX)\b'`)
	c.commit()
	c.regress(testing_)
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitOK, "contract moved; re-attest", "[warn]")
	if strings.Contains(out, "[block]") {
		t.Errorf("a moved contract blocks:\n%s", out)
	}
}

func TestCIBlocksATolerancedCountThatRose(t *testing.T) {
	c := newCIRepo(t)
	withPlaceholders(t, c.root, 1)
	c.cairn("attest", testing_, "--bar", "structure", "--tolerate", "placeholder=1", "--reason", "legacy")
	c.commit()
	withPlaceholders(t, c.root, 2)
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitFail, "2 findings, 1 tolerated", "[block]")
}

// testingQuote is a passage of Testing.md that the tests' edits leave in place.
const testingQuote = "A fixed fault MUST have a test that reproduces it."

// gradeEvent is the history event a grade run writes for criterion.
func gradeEvent(criterion string) state.Event {
	return state.Event{Date: "2026-12-09", Event: state.EventGrade, Criterion: criterion, By: "Platform Team", Judge: "fake-judge@1"}
}

// substance gives doc's state a substance attestation over the contract now,
// with the grades given stored for the content now, each quoting
// testingQuote, and a grade event for each, as a judge's grade would be
// stored. The structure attestation it builds on is attest's own.
func (c *ciRepo) substance(doc string, grades map[string]string) {
	c.t.Helper()
	env, _, _ := repoEnv(c.t, c.root)
	ws, err := openWorkspace(context.Background(), env, []string{doc})
	if err != nil {
		c.t.Fatal(err)
	}
	d := ws.corpus.Index.Doc(doc)
	st, err := state.Load(c.root, doc)
	if err != nil {
		c.t.Fatal(err)
	}
	items := map[string]string{}
	st.Grades = map[string]map[string]state.Verdict{}
	for _, it := range ws.items(d) {
		if it.Bar == "none" {
			continue
		}
		items[it.Key()] = it.Hash
		if v, ok := grades[it.ID]; ok && it.Kind == contract.KindCriterion {
			st.Grades[it.ID] = map[string]state.Verdict{
				gradeKey(d.ContentHash, it.Hash, 1): {Date: "2026-12-09", Evidence: testingQuote, Transport: "exec", Verdict: v},
			}
			st.History = append(st.History, gradeEvent(it.ID))
		}
	}
	st.Bars.Met = "substance"
	st.Bars.Level["substance"] = state.Attestation{ContentHash: d.ContentHash, ContractItems: items, Date: "2026-12-09", By: "Platform Team", Tolerated: map[string]int{}}
	if err := state.Save(c.root, doc, st); err != nil {
		c.t.Fatal(err)
	}
}

var passing = map[string]string{"value-derivation": bar.GradePass, "prescriptive-precision": bar.GradePass, "single-purpose": bar.GradePass}

func TestCIBlocksACriterionGradedFailForTheCurrentContent(t *testing.T) {
	c := newCIRepo(t)
	c.cairn("attest", testing_, "--bar", "structure")
	c.substance(testing_, passing)
	c.commit()
	c.edit(testing_, "It does not cover manual exploratory testing.", "It does not cover manual testing.")
	c.substance(testing_, map[string]string{"value-derivation": bar.GradeFail, "prescriptive-precision": bar.GradePass, "single-purpose": bar.GradePass})
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitFail, "value-derivation", "graded fail by fake-judge@1 on 2026-12-09", "[block]")
}

func TestCIReadsAPassForTheCurrentContent(t *testing.T) {
	c := newCIRepo(t)
	c.cairn("attest", testing_, "--bar", "structure")
	c.substance(testing_, passing)
	c.commit()
	c.edit(testing_, "It does not cover manual exploratory testing.", "It does not cover manual testing.")
	c.substance(testing_, passing)
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitOK, "grade-recorded   value-derivation: pass by fake-judge@1 on 2026-12-09 (exec)")
	if strings.Contains(out, "[block]") || strings.Contains(out, "FAIL   value-derivation") {
		t.Errorf("a pass quoting the document is not read:\n%s", out)
	}
}

// ci checks every stored quote against the document now: an invented one
// reads as unknown, and unknown on a met bar blocks, though a grade event
// records it.
func TestCIBlocksAPassWhoseQuoteIsNotInTheDocument(t *testing.T) {
	c := newCIRepo(t)
	c.cairn("attest", testing_, "--bar", "structure")
	c.substance(testing_, passing)
	c.commit()
	c.edit(testing_, "A fixed fault MUST have a test that reproduces it.", "A fixed fault SHOULD have a test.")
	c.substance(testing_, passing)
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitFail, "graded pass but the quote is not in the document", "[block]")
	if strings.Contains(out, bar.RuleGradeUnrecorded) {
		t.Errorf("a grade with its event trips the state check:\n%s", out)
	}
}

func TestCIWarnsOnACriterionWithNoGradeForTheCurrentContent(t *testing.T) {
	c := newCIRepo(t)
	c.cairn("attest", testing_, "--bar", "structure")
	c.substance(testing_, passing)
	c.commit()
	c.edit(testing_, "It does not cover manual exploratory testing.", "It does not cover manual testing.")
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitOK, "substance not re-attested for this revision", "[warn]")
}

// recordGrades stores the verdicts given for doc's content now, each quoting
// testingQuote, beside the grades already stored, with the grade event a
// judge's run writes for each criterion, in criterion order.
func (c *ciRepo) recordGrades(doc string, verdicts map[string]string) {
	c.t.Helper()
	c.recordQuoted(doc, testingQuote, verdicts)
}

// recordQuoted is recordGrades with each verdict quoting evidence.
func (c *ciRepo) recordQuoted(doc, evidence string, verdicts map[string]string) {
	c.t.Helper()
	content, items := criteria(c.t, c.root, doc)
	st, err := loadState(c.root, doc)
	if err != nil {
		c.t.Fatal(err)
	}
	if st == nil {
		st = &state.Doc{HashVersion: 1, ContentHash: content, History: []state.Event{}}
	}
	if st.Grades == nil {
		st.Grades = map[string]map[string]state.Verdict{}
	}
	for _, id := range slices.Sorted(maps.Keys(verdicts)) {
		it, ok := items[id]
		if !ok {
			c.t.Fatalf("%s is not a criterion of %s", id, doc)
		}
		st.Grades[id] = map[string]state.Verdict{
			gradeKey(content, it.Hash, 1): {Date: "2026-12-09", Evidence: evidence, Note: "a reason", Transport: "exec", Verdict: verdicts[id]},
		}
		st.History = append(st.History, gradeEvent(id))
	}
	if err := state.Save(c.root, doc, st); err != nil {
		c.t.Fatal(err)
	}
}

// dropLastEvent removes the last history entry of doc's state: the hand
// edit that writes a record without its event.
func (c *ciRepo) dropLastEvent(doc string) {
	c.t.Helper()
	st, err := state.Load(c.root, doc)
	if err != nil {
		c.t.Fatal(err)
	}
	st.History = st.History[:len(st.History)-1]
	if err := state.Save(c.root, doc, st); err != nil {
		c.t.Fatal(err)
	}
}

// A pass written into the state by hand, quoting a real sentence: the quote
// check reads it as a pass, and only the missing grade event shows the edit.
// See docs/architecture.md#the-ratchet-in-ci.
func TestCIBlocksAPassWrittenByHandWithNoEvent(t *testing.T) {
	c := newCIRepo(t)
	c.cairn("attest", testing_, "--bar", "structure")
	c.substance(testing_, passing)
	c.commit()
	c.edit(testing_, "It does not cover manual exploratory testing.", "It does not cover manual testing.")
	c.recordGrades(testing_, map[string]string{"value-derivation": bar.GradePass})
	c.dropLastEvent(testing_)
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitFail,
		"grade-unrecorded   grades of value-derivation added with no new grade event in the history: the state file was edited by hand   [block]",
		`fix: restore .cairn/docs/Standards/Testing.md.json from the base, then record the verdict with cairn grade "Standards/Testing.md"`,
		"grade-recorded   value-derivation: pass by fake-judge@1 on 2026-12-09 (exec)")
	golden(t, "ci/grade-unrecorded.txt", []byte(out))

	// The same record with the event a grade run writes passes the tripwire.
	c.recordGrades(testing_, map[string]string{"value-derivation": bar.GradePass})
	code, out, errOut = c.ci(nil)
	wantCode(t, code, out, errOut, ExitOK, "grade-recorded   value-derivation: pass by fake-judge@1 on 2026-12-09 (exec)")
	if strings.Contains(out, bar.RuleGradeUnrecorded) {
		t.Errorf("a grade with its event trips the state check:\n%s", out)
	}
}

func TestCIBlocksAnOverrideWrittenByHandWithNoEvent(t *testing.T) {
	c := newCIRepo(t)
	c.cairn("attest", testing_, "--bar", "structure")
	c.substance(testing_, passing)
	c.commit()
	c.cairn("grade", testing_, "--override", "reusable=pass", "--reason", "reviewed by hand", "--by", "Docs Guild")
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitOK, "override-recorded   reusable: overridden pass by Docs Guild on 2026-12-09: reviewed by hand")
	c.dropLastEvent(testing_)
	code, out, errOut = c.ci(nil)
	wantCode(t, code, out, errOut, ExitFail, "override-unrecorded   the override of reusable added with no new override event naming who and why", "[block]")
}

// editLastEvent changes the last history entry of doc's state: the hand edit
// that writes a record beside an event that does not record it.
func (c *ciRepo) editLastEvent(doc string, edit func(*state.Event)) {
	c.t.Helper()
	st, err := state.Load(c.root, doc)
	if err != nil {
		c.t.Fatal(err)
	}
	edit(&st.History[len(st.History)-1])
	if err := state.Save(c.root, doc, st); err != nil {
		c.t.Fatal(err)
	}
}

// A grade event records only the criterion it names, under the judge it
// names: a pass written by hand beside any other event blocks.
func TestCIBlocksAGradeWhoseEventDoesNotNameIt(t *testing.T) {
	for name, edit := range map[string]func(*state.Event){
		"no criterion":      func(e *state.Event) { e.Criterion = "" },
		"another criterion": func(e *state.Event) { e.Criterion = "single-purpose" },
		"another judge":     func(e *state.Event) { e.Judge = "other-judge@1" },
	} {
		t.Run(name, func(t *testing.T) {
			c := newCIRepo(t)
			c.cairn("attest", testing_, "--bar", "structure")
			c.substance(testing_, passing)
			c.commit()
			c.edit(testing_, "It does not cover manual exploratory testing.", "It does not cover manual testing.")
			c.recordGrades(testing_, map[string]string{"value-derivation": bar.GradePass})
			c.editLastEvent(testing_, edit)
			code, out, errOut := c.ci(nil)
			wantCode(t, code, out, errOut, ExitFail,
				"grade-unrecorded   grades of value-derivation added with no new grade event in the history: the state file was edited by hand   [block]")
		})
	}
}

// A stored pass needs a quote as long as a new one does, whatever event
// records it.
func TestCIBlocksAPassWhoseQuoteIsTooShort(t *testing.T) {
	c := newCIRepo(t)
	c.cairn("attest", testing_, "--bar", "structure")
	c.substance(testing_, passing)
	c.commit()
	c.edit(testing_, "It does not cover manual exploratory testing.", "It does not cover manual testing.")
	c.substance(testing_, passing)
	c.recordQuoted(testing_, "fixed fault", map[string]string{"value-derivation": bar.GradePass})
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitFail, "value-derivation   graded pass but the quote is too short to support a pass   [block]")
	if strings.Contains(out, bar.RuleGradeUnrecorded) {
		t.Errorf("a grade with its event trips the state check:\n%s", out)
	}
}

// grade --override x=none removes an override with its event: the change
// lists the removal.
func TestCIListsAnOverrideRemovedWithItsEvent(t *testing.T) {
	c := newCIRepo(t)
	c.cairn("attest", testing_, "--bar", "structure")
	c.substance(testing_, passing)
	c.cairn("grade", testing_, "--override", "reusable=pass", "--reason", "reviewed by hand", "--by", "Docs Guild")
	c.commit()
	c.cairn("grade", testing_, "--override", "reusable=none", "--reason", "regrade with a judge", "--by", "Docs Guild")
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitOK, "override-removed   reusable: override pass removed by Docs Guild on 2026-12-09: regrade with a judge   [advisory]   [none]")
	if strings.Contains(out, "[block]") {
		t.Errorf("a recorded removal blocks:\n%s", out)
	}
}

// The path a real change takes: verdicts graded with their event, an override
// named, and the bar attested over them, all in one change.
func TestCIPassesAGradeAndAnAttestInOneChange(t *testing.T) {
	c := newCIRepo(t)
	c.cairn("attest", testing_, "--bar", "structure")
	c.commit()
	c.recordGrades(testing_, passing)
	c.cairn("grade", testing_, "--override", "reusable=pass", "--reason", "reviewed by hand", "--by", "Docs Guild")
	c.cairn("attest", testing_, "--bar", "substance")
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitOK, "substance on 2026-12-09 by Platform Team",
		"grade-recorded   single-purpose: pass by fake-judge@1 on 2026-12-09 (exec)",
		"override-recorded   reusable: overridden pass by Docs Guild on 2026-12-09: reviewed by hand")
	if strings.Contains(out, "[block]") || strings.Contains(out, "[warn]") {
		t.Errorf("a recorded grade and attest is flagged:\n%s", out)
	}
	golden(t, "ci/grade-recorded.txt", []byte(out))
}

// A document that has met no bar is never blocked, even by a record written
// by hand.
func TestCIWarnsOnlyOnAGradeWrittenByHandWhenNothingIsMet(t *testing.T) {
	c := newCIRepo(t)
	c.commit()
	c.recordGrades(testing_, passing)
	c.dropLastEvent(testing_)
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitOK, "grade-unrecorded", "[warn]")
	if strings.Contains(out, "[block]") {
		t.Errorf("a document that met nothing blocks:\n%s", out)
	}
}

// The drift row (drift-suspect, upstream-retired, a changed authority pin)
// needs pins, a later increment: bar.TestRatchetWarnsOnDrift covers it.

func TestCIListsALoweringWithAHistoryEntry(t *testing.T) {
	c := newCIRepo(t)
	c.cairn("attest", testing_, "--bar", "structure")
	c.commit()
	c.cairn("attest", testing_, "--lower-to", "none", "--by", "Docs Guild", "--reason", "rewrite under way")
	c.regress(testing_)
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitOK, "bar-lowered", "by Docs Guild: rewrite under way", "[none]")
	golden(t, "ci/lowered.txt", []byte(out))
}

func TestCIBlocksALoweringWithNoHistoryEntry(t *testing.T) {
	t.Run("met lowered by hand", func(t *testing.T) {
		c := newCIRepo(t)
		c.cairn("attest", testing_, "--bar", "structure")
		c.commit()
		c.cairn("attest", testing_, "--lower-to", "none", "--by", "Docs Guild", "--reason", "why")
		st, err := state.Load(c.root, testing_)
		if err != nil {
			t.Fatal(err)
		}
		st.History = st.History[:len(st.History)-1] // the hand edit
		if err := state.Save(c.root, testing_, st); err != nil {
			t.Fatal(err)
		}
		code, out, errOut := c.ci(nil)
		wantCode(t, code, out, errOut, ExitFail, "bar-lowered", "no history entry", "[block]")
	})
	t.Run("state file removed while the document remains", func(t *testing.T) {
		c := newCIRepo(t)
		c.cairn("attest", testing_, "--bar", "structure")
		c.commit()
		c.remove(state.File(testing_))
		code, out, errOut := c.ci(nil)
		wantCode(t, code, out, errOut, ExitFail, "the state file was removed while the document remains", "[block]")
	})
}

func TestCIWarnsOnlyOnADocumentThatHasMetNoBar(t *testing.T) {
	c := newCIRepo(t)
	c.commit()
	c.regress(testing_)
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitOK, "nothing met: findings only warn", "placeholder", "[warn]")
	if strings.Contains(out, "[block]") {
		t.Errorf("a document that met nothing blocks:\n%s", out)
	}
}

func TestCIWarnsTheDirectDependentsOfADeletedDocument(t *testing.T) {
	c := newCIRepo(t)
	c.cairn("attest", testing_, "--bar", "structure")
	c.cairn("attest", codeReview, "--bar", "structure")
	c.commit()
	c.remove(testing_)
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitOK,
		"document-removed", "it had met structure",
		"Document   "+codeReview, "Document   "+releaseProcess, "dependent of "+testing_, "broken-link")
	if strings.Contains(out, "[block]") {
		t.Errorf("a deletion blocks:\n%s", out)
	}
	golden(t, "ci/deleted.txt", []byte(out))
}

// Beyond the table.

func TestCIRenamedDocumentKeepsItsState(t *testing.T) {
	const moved = "Standards/Testing Practice.md"
	for _, tc := range []struct {
		name    string
		renames map[string]string
	}{
		{"by git rename", map[string]string{moved: testing_}},
		{"by content hash", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newCIRepo(t)
			c.cairn("attest", testing_, "--bar", "structure")
			c.commit()
			c.move(testing_, moved)
			code, out, errOut := c.ci(tc.renames)
			wantCode(t, code, out, errOut, ExitOK, "state-moved", "moved from "+testing_, "structure on 2026-12-09 by Platform Team")
			if strings.Contains(out, "document-removed") {
				t.Errorf("the moved document is reported as removed:\n%s", out)
			}
			if tc.renames == nil {
				return
			}
			golden(t, "ci/renamed.txt", []byte(out))

			// The state it carried still holds the bar. A move by content
			// hash cannot carry an edit: that is a new document.
			c.regress(moved)
			code, out, errOut = c.ci(tc.renames)
			wantCode(t, code, out, errOut, ExitFail, "placeholder", "[block]")
		})
	}
}

// A contract relaxed in the change does not let a document that relies on
// it pass in the same step: the ratchet reads the base contracts.
// See docs/architecture.md#ci-job.
func TestCIJudgesAgainstTheBaseContracts(t *testing.T) {
	c := newCIRepo(t)
	c.cairn("attest", testing_, "--bar", "structure")
	c.commit()
	c.edit(".cairn/contracts/universal.toml", `forbid  = '\b(TODO|TBD|FIXME)\b'`, `forbid  = '\b(TBD|FIXME)\b'`)
	c.regress(testing_)
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitFail, "placeholder", "[block]", "universal.toml changed")
}

func TestCIMoveWithARewriteKeepsTheStateThatMovedWithIt(t *testing.T) {
	const moved = "Standards/Testing Practice.md"
	c := newCIRepo(t)
	c.cairn("attest", testing_, "--bar", "structure")
	c.commit()
	c.move(testing_, moved)
	c.edit(moved, "It does not cover manual exploratory testing.", "It does not cover manual testing.")
	c.move(state.File(testing_), state.File(moved))
	// Git sees the state file move; the document, rewritten, is a deletion
	// and an addition.
	code, out, errOut := c.ci(map[string]string{state.File(moved): state.File(testing_)})
	wantCode(t, code, out, errOut, ExitOK, "state-moved", "moved from "+testing_, "Changed    1 document, 0 removed")
	if strings.Contains(out, "document-removed") {
		t.Errorf("the moved document is reported as removed:\n%s", out)
	}
}

func TestCIStateOnlyChangeWarnsNoDependent(t *testing.T) {
	c := newCIRepo(t)
	c.cairn("attest", testing_, "--bar", "structure")
	c.regress(releaseProcess) // a finding a dependent report would show
	c.commit()
	c.cairn("attest", testing_, "--lower-to", "none", "--by", "Docs Guild", "--reason", "rewrite under way")
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitOK, "bar-lowered")
	if strings.Contains(out, releaseProcess) {
		t.Errorf("a change to state alone reports a dependent:\n%s", out)
	}
}

func TestCIContractChangeWarnsAndBlocksNobody(t *testing.T) {
	c := newCIRepo(t)
	c.cairn("attest", testing_, "--bar", "structure")
	c.cairn("attest", codeReview, "--bar", "structure")
	c.commit()
	// The contract now requires a section no standard has, and an edit to
	// Testing rides in the same change.
	c.edit(".cairn/contracts/standard.toml", "[[rule]]\nid      = \"requirement-level-case\"",
		"[[section]]\nid       = \"ownership\"\nmatch    = [\"Ownership\"]\nrequired = true\nbar      = \"structure\"\n\n[[rule]]\nid      = \"requirement-level-case\"")
	c.edit(testing_, "It does not cover manual exploratory testing.", "It does not cover manual testing.")
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitOK, "contract change: ", ".cairn/contracts/standard.toml changed", codeReview, testing_)
	if strings.Contains(out, "[block]") {
		t.Errorf("a contract change blocks:\n%s", out)
	}
	golden(t, "ci/contract-change.txt", []byte(out))
}

func TestCIBlocksAStateFileThatDoesNotParse(t *testing.T) {
	c := newCIRepo(t)
	c.cairn("attest", testing_, "--bar", "structure")
	c.commit()
	c.write(state.File(testing_), "{\"bars\": 1}\n")
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitFail, "state-unreadable", "state file does not parse; restore it from git or fix it")
}

func TestCIPassesAnUnchangedTree(t *testing.T) {
	c := newCIRepo(t)
	c.cairn("attest", testing_, "--bar", "structure")
	c.commit()
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitOK, "Changed    0 documents, 0 removed", "ci: PASS")
}

func TestCIShallowCloneExitsWithTheFetchHint(t *testing.T) {
	c := newCIRepo(t)
	c.commit()
	env, out, errOut := testEnv()
	env.Dir = c.root
	g := c.git(nil)
	g.MergeBases = nil // a shallow clone has no common ancestor
	g.RemoteNames = []string{"origin"}
	env.Git = g
	code := Run([]string{"ci", "--base", "origin/main"}, env)
	if code != ExitUsage {
		t.Fatalf("exit %d, want %d\n%s%s", code, ExitUsage, out, errOut)
	}
	want := "cairn ci: base ref origin/main is not available; fetch it first: git fetch --no-tags origin +refs/heads/main:refs/remotes/origin/main\n"
	if errOut.String() != want {
		t.Errorf("stderr = %q, want %q", errOut.String(), want)
	}
}

// The first path segment is a remote only when git lists one by that name:
// release/1.0 is a branch of origin, not a remote called release.
func TestCIFetchHintNamesOnlyARealRemote(t *testing.T) {
	c := newCIRepo(t)
	c.commit()
	for _, tc := range []struct {
		name, base, golden string
		remotes            []string
	}{
		{"branch with a slash", "release/1.0", "ci/fetch-hint-slash-branch.txt", []string{"origin"}},
		{"bare branch", "main", "ci/fetch-hint-bare-branch.txt", []string{"origin"}},
		{"no remotes", "origin/main", "ci/fetch-hint-no-remotes.txt", nil},
		{"second remote", "upstream/main", "ci/fetch-hint-second-remote.txt", []string{"origin", "upstream"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env, out, errOut := testEnv()
			env.Dir = c.root
			g := c.git(nil)
			g.MergeBases = nil
			g.RemoteNames = tc.remotes
			env.Git = g
			if code := Run([]string{"ci", "--base", tc.base}, env); code != ExitUsage {
				t.Fatalf("exit %d, want %d\n%s%s", code, ExitUsage, out, errOut)
			}
			golden(t, tc.golden, errOut.Bytes())
		})
	}
}

func TestCIUsageErrors(t *testing.T) {
	c := newCIRepo(t)
	c.commit()
	for _, tc := range []struct {
		name string
		args []string
		git  bool
		want string
	}{
		{"no base", []string{"ci"}, true, "usage: cairn ci --base <ref>"},
		{"a path", []string{"ci", "--base", "main", testing_}, true, "usage: cairn ci --base <ref>"},
		{"bad format", []string{"ci", "--base", "main", "--format", "xml"}, true, `--format "xml"`},
		{"outside a repository", []string{"ci", "--base", "main"}, false, "not a git repository"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env, _, errOut := testEnv()
			env.Dir = c.root
			if tc.git {
				env.Git = c.git(nil)
			}
			if code := Run(tc.args, env); code != ExitUsage {
				t.Errorf("exit %d, want %d", code, ExitUsage)
			}
			if !strings.Contains(errOut.String(), tc.want) {
				t.Errorf("stderr = %q, want %q in it", errOut.String(), tc.want)
			}
		})
	}
}
