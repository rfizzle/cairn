package cli

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/bar"
	"github.com/rfizzle/cairn/internal/gitx"
	"github.com/rfizzle/cairn/internal/state"
)

// noFindings answers the exec contract with no finding, standing in for the
// pack's banned-terms script.
const noFindings = "#!/bin/sh\ncat >/dev/null\nprintf '%s\\n' '{\"schema\":\"cairn.exec.response/1\",\"findings\":[]}'\n"

// handbook copies the fixture corpus into a temporary root, so state is
// never written into testdata. With script, the exec rule's command is a
// script that finds nothing; without it, the command does not exist.
func handbook(t *testing.T, script bool) string {
	t.Helper()
	src := filepath.Join("..", "..", "testdata", "handbook")
	root := t.TempDir()
	err := fs.WalkDir(os.DirFS(src), ".", func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		b, err := os.ReadFile(filepath.Join(src, filepath.FromSlash(p)))
		if err != nil {
			return err
		}
		return write(root, p, string(b))
	})
	if err != nil {
		t.Fatal(err)
	}
	if script {
		if err := write(root, "scripts/check-terms.sh", noFindings); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(filepath.Join(root, "scripts", "check-terms.sh"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func write(root, p, content string) error {
	full := filepath.Join(root, filepath.FromSlash(p))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	return os.WriteFile(full, []byte(content), 0o644)
}

// tracked lists every file under root, as git would track them.
func tracked(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := fs.WalkDir(os.DirFS(root), ".", func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		if !strings.HasPrefix(p, state.Dir+"/") {
			out = append(out, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// repoEnv is the test environment working in root, with a fake git that
// tracks every file there now.
func repoEnv(t *testing.T, root string) (Env, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	env, out, errOut := testEnv()
	env.Dir = root
	env.Git = gitx.Fake{Top: root, Files: tracked(t, root)}
	env.User = func() string { return "Platform Team" }
	return env, out, errOut
}

// run runs cairn in root and returns the exit code, stdout and stderr.
func run(t *testing.T, root string, args ...string) (int, string, string) {
	t.Helper()
	env, out, errOut := repoEnv(t, root)
	code := Run(args, env)
	return code, out.String(), errOut.String()
}

func readState(t *testing.T, root, doc string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(state.File(doc))))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func noState(t *testing.T, root, doc string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(state.File(doc)))); !os.IsNotExist(err) {
		t.Errorf("%s: want no state file, stat says %v", doc, err)
	}
}

const (
	codeReview = "Standards/Code Review.md"
	testing_   = "Standards/Testing.md"
)

// withPlaceholders gives Testing n placeholder findings in its Scope.
func withPlaceholders(t *testing.T, root string, n int) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "handbook", "Standards", "Testing.md"))
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "It does not cover manual exploratory testing.\n"
	text := string(b)
	if !strings.Contains(text, anchor) {
		t.Fatalf("Testing.md no longer holds %q", anchor)
	}
	text = strings.Replace(text, anchor, anchor+strings.Repeat("\nTODO: name the owner of each suite.\n", n), 1)
	if err := write(root, testing_, text); err != nil {
		t.Fatal(err)
	}
}

func TestAttestWritesTheAttestationWithContractItems(t *testing.T) {
	root := handbook(t, true)
	code, out, errOut := run(t, root, "attest", codeReview, "--bar", "structure")
	if code != ExitOK {
		t.Fatalf("exit %d, stderr %s", code, errOut)
	}
	golden(t, "attest/code-review.txt", []byte(out))
	got := readState(t, root, codeReview)
	golden(t, "attest/code-review.state.json", got)
	d, err := state.Parse(state.File(codeReview), got)
	if err != nil {
		t.Fatal(err)
	}
	a := d.Bars.Level["structure"]
	if d.Bars.Met != "structure" || len(a.ContractItems) == 0 || a.By != "Platform Team" || a.Date != "2026-12-09" {
		t.Errorf("state = %+v", d)
	}
	for id, h := range a.ContractItems {
		if !strings.HasPrefix(h, "sha256:") {
			t.Errorf("contract_items[%s] = %q", id, h)
		}
	}
}

func TestAttestByFlagOverridesTheUser(t *testing.T) {
	root := handbook(t, true)
	if code, _, errOut := run(t, root, "attest", "--by", "Docs Guild", "--bar", "structure", codeReview); code != ExitOK {
		t.Fatalf("exit %d, stderr %s", code, errOut)
	}
	d, err := state.Load(root, codeReview)
	if err != nil {
		t.Fatal(err)
	}
	if d.Bars.Level["structure"].By != "Docs Guild" {
		t.Errorf("by = %q", d.Bars.Level["structure"].By)
	}
}

func TestAttestRefusesOnFindings(t *testing.T) {
	// The exec rule's command does not exist: every document has one
	// exec-failed finding, which fails the bar and cannot be tolerated.
	root := handbook(t, false)
	code, out, _ := run(t, root, "attest", codeReview, "--bar", "structure")
	if code != ExitFail {
		t.Fatalf("exit %d, want %d", code, ExitFail)
	}
	if !strings.Contains(out, "FAIL   exec-failed") || !strings.Contains(out, "structure: FAIL (1 finding): not attested") {
		t.Errorf("output:\n%s", out)
	}
	noState(t, root, codeReview)
	code, _, errOut := run(t, root, "attest", codeReview, "--bar", "structure", "--tolerate", "exec-failed=1", "--reason", "script missing")
	if code != ExitUsage || !strings.Contains(errOut, "only its own rules can be tolerated") {
		t.Errorf("tolerate exec-failed: exit %d, stderr %s", code, errOut)
	}
	noState(t, root, codeReview)
}

func TestAttestRefusesOnFindingsUnlessTolerated(t *testing.T) {
	root := handbook(t, true)
	withPlaceholders(t, root, 2)
	code, out, _ := run(t, root, "attest", testing_, "--bar", "structure")
	if code != ExitFail {
		t.Fatalf("exit %d, want %d", code, ExitFail)
	}
	golden(t, "attest/refused.txt", []byte(out))
	noState(t, root, testing_)

	code, _, errOut := run(t, root, "attest", testing_, "--bar", "structure", "--tolerate", "placeholder=2")
	if code != ExitUsage || !strings.Contains(errOut, "--tolerate needs --reason") {
		t.Errorf("tolerate without reason: exit %d, stderr %s", code, errOut)
	}
	code, _, errOut = run(t, root, "attest", testing_, "--bar", "substance", "--tolerate", "prescriptive-precision=1", "--reason", "r")
	if code != ExitUsage || !strings.Contains(errOut, "a criterion cannot be tolerated") {
		t.Errorf("tolerate a criterion: exit %d, stderr %s", code, errOut)
	}

	code, out, errOut = run(t, root, "attest", testing_, "--bar", "structure", "--tolerate", "placeholder=2", "--reason", "owners named next quarter")
	if code != ExitOK {
		t.Fatalf("exit %d, stderr %s", code, errOut)
	}
	golden(t, "attest/tolerated.txt", []byte(out))
	golden(t, "attest/tolerated.state.json", readState(t, root, testing_))
}

func TestAttestSaysATolerateHasNoEffect(t *testing.T) {
	root := handbook(t, true)
	withPlaceholders(t, root, 2)
	code, out, errOut := run(t, root, "attest", testing_, "--bar", "structure",
		"--tolerate", "placeholder=3", "--tolerate", "empty-section=1", "--reason", "owners named next quarter")
	if code != ExitOK {
		t.Fatalf("exit %d, stderr %s", code, errOut)
	}
	golden(t, "attest/tolerate-noop.txt", []byte(out))
	if d, err := state.Load(root, testing_); err != nil || d.Bars.Level["structure"].Tolerated["placeholder"] != 2 {
		t.Errorf("state = %+v, %v", d, err)
	}
}

func TestAttestTolerancesLowerButNeverRise(t *testing.T) {
	root := handbook(t, true)
	withPlaceholders(t, root, 2)
	if code, _, errOut := run(t, root, "attest", testing_, "--bar", "structure", "--tolerate", "placeholder=2", "--reason", "r"); code != ExitOK {
		t.Fatalf("first attest: exit %d, stderr %s", code, errOut)
	}
	withPlaceholders(t, root, 1)
	if code, _, errOut := run(t, root, "attest", testing_, "--bar", "structure"); code != ExitOK {
		t.Fatalf("lower: exit %d, stderr %s", code, errOut)
	}
	lowered := readState(t, root, testing_)
	d, err := state.Parse(state.File(testing_), lowered)
	if err != nil {
		t.Fatal(err)
	}
	if got := d.Bars.Level["structure"].Tolerated; !reflect.DeepEqual(got, map[string]int{"placeholder": 1}) {
		t.Errorf("tolerated = %v, want lowered to 1", got)
	}

	withPlaceholders(t, root, 2)
	code, out, _ := run(t, root, "attest", testing_, "--bar", "structure", "--tolerate", "placeholder=2", "--reason", "more")
	if code != ExitFail || !strings.Contains(out, "refused: placeholder: 2 findings, 1 tolerated") {
		t.Errorf("rise: exit %d, output:\n%s", code, out)
	}
	if !bytes.Equal(readState(t, root, testing_), lowered) {
		t.Error("a refused attest changed the state file")
	}
}

func TestAttestLowerToWritesHistory(t *testing.T) {
	root := handbook(t, true)
	if code, _, errOut := run(t, root, "attest", codeReview, "--bar", "structure"); code != ExitOK {
		t.Fatalf("attest: exit %d, stderr %s", code, errOut)
	}
	code, _, errOut := run(t, root, "attest", codeReview, "--lower-to", "none", "--by", "Platform Team")
	if code != ExitUsage || !strings.Contains(errOut, "--lower-to needs --reason") {
		t.Errorf("lower without reason: exit %d, stderr %s", code, errOut)
	}
	code, _, errOut = run(t, root, "attest", codeReview, "--lower-to", "structure", "--reason", "r")
	if code != ExitUsage || !strings.Contains(errOut, "not lower") {
		t.Errorf("lower to the bar met: exit %d, stderr %s", code, errOut)
	}
	code, out, errOut := run(t, root, "attest", codeReview, "--lower-to", "none", "--by", "Platform Team", "--reason", "rewriting the standard")
	if code != ExitOK {
		t.Fatalf("lower: exit %d, stderr %s", code, errOut)
	}
	golden(t, "attest/lower.txt", []byte(out))
	golden(t, "attest/lower.state.json", readState(t, root, codeReview))
}

func TestAttestRefusesAnUntrackedDocument(t *testing.T) {
	root := handbook(t, true)
	env, _, errOut := repoEnv(t, root)
	b, err := os.ReadFile(filepath.Join(root, "Standards", "Testing.md"))
	if err != nil {
		t.Fatal(err)
	}
	const draft = "Standards/Draft Standard.md"
	if err := write(root, draft, string(b)); err != nil {
		t.Fatal(err)
	}
	if code := Run([]string{"attest", draft, "--bar", "structure"}, env); code != ExitUsage {
		t.Fatalf("exit %d, want %d", code, ExitUsage)
	}
	if !strings.Contains(errOut.String(), "an untracked document is never attested") {
		t.Errorf("stderr = %s", errOut)
	}
	noState(t, root, draft)
}

func TestAttestHigherBarReportsNotGraded(t *testing.T) {
	root := handbook(t, true)
	code, out, _ := run(t, root, "attest", codeReview, "--bar", "substance")
	if code != ExitFail {
		t.Fatalf("exit %d, want %d", code, ExitFail)
	}
	golden(t, "attest/not-graded.txt", []byte(out))
	if !strings.Contains(out, bar.NotGraded) || !strings.Contains(out, `fix: run cairn grade "Standards/Code Review.md"`) {
		t.Errorf("output:\n%s", out)
	}
	noState(t, root, codeReview)
}

func TestAttestUsageErrors(t *testing.T) {
	root := handbook(t, true)
	cases := [][]string{
		{"attest", "--bar", "structure"},
		{"attest", codeReview},
		{"attest", codeReview, "--bar", "gold"},
		{"attest", codeReview, "--lower-to", "none", "--bar", "structure", "--reason", "r"},
		{"attest", codeReview, "--bar", "structure", "--tolerate", "placeholder"},
		{"attest", "README.md", "--bar", "structure"},
	}
	for _, args := range cases {
		if code, _, _ := run(t, root, args...); code != ExitUsage {
			t.Errorf("%q: exit %d, want %d", args, code, ExitUsage)
		}
	}
	env, _, errOut := repoEnv(t, root)
	env.User = nil
	if code := Run([]string{"attest", codeReview, "--bar", "structure"}, env); code != ExitUsage || !strings.Contains(errOut.String(), "--by") {
		t.Errorf("no name: exit %d, stderr %s", code, errOut)
	}
}

func TestAdoptStandardsWithLegacyTolerances(t *testing.T) {
	root := handbook(t, true)
	withPlaceholders(t, root, 2)
	code, out, errOut := run(t, root, "adopt", "Standards/**")
	if code != ExitOK {
		t.Fatalf("exit %d, stderr %s", code, errOut)
	}
	golden(t, "attest/adopt.txt", []byte(out))
	golden(t, "attest/adopt-testing.state.json", readState(t, root, testing_))

	// Each tolerance equals the document's current finding count per rule.
	env, _, _ := repoEnv(t, root)
	ws, err := openWorkspace(context.Background(), env, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{codeReview, "Standards/Release Process.md", testing_} {
		d := ws.corpus.Index.Doc(p)
		findings, err := ws.rules.Check(context.Background(), d, ws.corpus.Index, "structure")
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]int{}
		for _, f := range findings {
			if f.Bar != "" {
				want[f.Rule]++
			}
		}
		st, err := state.Load(root, p)
		if err != nil {
			t.Fatal(err)
		}
		a := st.Bars.Level["structure"]
		if st.Bars.Met != "structure" || a.By != bar.AdoptionBy || !reflect.DeepEqual(a.Tolerated, want) {
			t.Errorf("%s: met %q, attestation %+v, want tolerated %v", p, st.Bars.Met, a, want)
		}
		ev := st.History[len(st.History)-1]
		if ev.By != bar.AdoptionBy || ev.Reason != bar.AdoptionReason {
			t.Errorf("%s: history %+v", p, ev)
		}
	}
	if want := map[string]int{"placeholder": 2}; !reflect.DeepEqual(mustLoad(t, root, testing_).Bars.Level["structure"].Tolerated, want) {
		t.Errorf("Testing.md tolerated, want %v", want)
	}
	noState(t, root, "Values/Own What You Ship.md")

	// A second adoption leaves adopted documents alone.
	code, out, _ = run(t, root, "adopt", "Standards/**")
	if code != ExitOK || !strings.Contains(out, "0 adopted, 3 skipped") {
		t.Errorf("second adopt: exit %d, output:\n%s", code, out)
	}
}

func mustLoad(t *testing.T, root, doc string) *state.Doc {
	t.Helper()
	d, err := state.Load(root, doc)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestAdoptRefusesWhatCannotBeTolerated(t *testing.T) {
	root := handbook(t, false)
	code, out, _ := run(t, root, "adopt", "Standards/Testing.md")
	if code != ExitFail || !strings.Contains(out, "refused  Standards/Testing.md") || !strings.Contains(out, "exec-failed") {
		t.Errorf("exit %d, output:\n%s", code, out)
	}
	noState(t, root, testing_)
}

func TestAdoptUsageErrors(t *testing.T) {
	root := handbook(t, true)
	for _, args := range [][]string{
		{"adopt"},
		{"adopt", "Nothing/**"},
		{"adopt", "Standards/[", "--bar", "structure"},
		{"adopt", "Standards/**", "--bar", "gold"},
	} {
		if code, _, _ := run(t, root, args...); code != ExitUsage {
			t.Errorf("%q: exit %d, want %d", args, code, ExitUsage)
		}
	}
}

const movedTo = "Standards/Peer Review.md"

// attestThenMove attests Code Review, then moves its document to movedTo with
// text appended, as an author would with git mv and an edit.
func attestThenMove(t *testing.T, root, extra string) {
	t.Helper()
	if code, _, errOut := run(t, root, "attest", codeReview, "--bar", "structure"); code != ExitOK {
		t.Fatalf("attest: exit %d, stderr %s", code, errOut)
	}
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(codeReview)))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(codeReview))); err != nil {
		t.Fatal(err)
	}
	if err := write(root, movedTo, string(b)+extra); err != nil {
		t.Fatal(err)
	}
}

func TestAttestFollowsAMoveByContent(t *testing.T) {
	root := handbook(t, true)
	attestThenMove(t, root, "")
	code, out, errOut := run(t, root, "attest", movedTo, "--bar", "structure")
	if code != ExitOK {
		t.Fatalf("exit %d, stderr %s", code, errOut)
	}
	golden(t, "attest/moved.txt", []byte(out))
	golden(t, "attest/moved.state.json", readState(t, root, movedTo))
	noState(t, root, codeReview)
	d, err := state.Load(root, movedTo)
	if err != nil {
		t.Fatal(err)
	}
	ev := d.History[len(d.History)-2]
	if ev.Event != state.EventMove || ev.Reason != codeReview || ev.By != "Platform Team" || ev.Date != "2026-12-09" {
		t.Errorf("move event = %+v", ev)
	}
}

func TestAttestFollowsARenameWithAnEdit(t *testing.T) {
	root := handbook(t, true)
	attestThenMove(t, root, "\nA closing line.\n")
	env, _, errOut := repoEnv(t, root)
	g := env.Git.(gitx.Fake)
	g.Changes = map[string][]gitx.Change{"HEAD": {{Kind: 'R', Path: movedTo, OldPath: codeReview, Similarity: 90}}}
	env.Git = g
	if code := Run([]string{"attest", movedTo, "--bar", "structure"}, env); code != ExitOK {
		t.Fatalf("exit %d, stderr %s", code, errOut)
	}
	noState(t, root, codeReview)
	d, err := state.Load(root, movedTo)
	if err != nil {
		t.Fatal(err)
	}
	if d.Bars.Met != "structure" || d.History[len(d.History)-2].Reason != codeReview {
		t.Errorf("state = %+v", d)
	}
}

func TestAttestWarnsOfAMoveWithNoMatch(t *testing.T) {
	root := handbook(t, true)
	attestThenMove(t, root, "\nA closing line.\n")
	before := readState(t, root, codeReview)
	code, _, errOut := run(t, root, "attest", movedTo, "--bar", "structure")
	if code != ExitOK {
		t.Fatalf("exit %d, stderr %s", code, errOut)
	}
	if !strings.Contains(errOut, "the state of "+codeReview+" (bar met: structure) matches no document and is left as it is") {
		t.Errorf("stderr:\n%s", errOut)
	}
	if got := readState(t, root, codeReview); !bytes.Equal(got, before) {
		t.Errorf("the old state changed:\n%s", got)
	}
	d, err := state.Load(root, movedTo)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.History) != 1 {
		t.Errorf("history = %+v, want the attest only", d.History)
	}
}
