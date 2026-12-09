package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/bar"
	"github.com/rfizzle/cairn/internal/judge"
	"github.com/rfizzle/cairn/internal/judge/judgetest"
	"github.com/rfizzle/cairn/internal/state"
)

// The usage and the answer the helper judge gives in "pass" mode, which a
// response file written by the fake repeats, so the two transports store the
// same record.
var (
	helperUsage = judge.Usage{PromptTokens: 1000, CompletionTokens: 20, CostUSD: "0.0025"}
	helperPass  = judge.Answer{Quote: purposeQuote, Reason: "The passage settles it.", Verdict: judge.Pass}
)

// requestFiles reads the request files in dir, by name, each decoded as a
// request with no key the request does not have.
func requestFiles(t *testing.T, dir string) (names []string, reqs []judge.Request) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		b := readFile(t, filepath.Join(dir, e.Name()))
		dec := json.NewDecoder(strings.NewReader(b))
		dec.DisallowUnknownFields()
		var req judge.Request
		if err := dec.Decode(&req); err != nil {
			t.Fatalf("%s: %v", e.Name(), err)
		}
		if req.Schema != judge.RequestSchema || req.Doc.ContentHash == "" || req.Criterion.ItemHash == "" || req.PromptHash == "" || req.Run < 1 || req.Prompt == "" {
			t.Errorf("%s is not a whole request: %+v", e.Name(), req)
		}
		names = append(names, e.Name())
		reqs = append(reqs, req)
	}
	sort.Strings(names)
	return names, reqs
}

// responseFile is resp in the file form, answering req: the response with the
// item hash, prompt hash and run of req beside it. edit, when not nil,
// changes the object before it is written.
func responseFile(t *testing.T, dir, name string, req judge.Request, resp judge.Response, edit func(map[string]any)) string {
	t.Helper()
	m := map[string]any{
		"schema": resp.Schema, "criterion": resp.Criterion, "content_hash": resp.ContentHash,
		"item_hash": req.Criterion.ItemHash, "prompt_hash": req.PromptHash, "run": req.Run,
		"judge": resp.Judge, "answer": resp.Answer,
	}
	if resp.Usage != nil {
		m["usage"] = resp.Usage
	}
	if edit != nil {
		edit(m)
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// answerAll writes a response file, by the fake, for each request in reqDir,
// into a new directory, and returns the files in request order.
func answerAll(t *testing.T, reqDir string, f judge.Judge) []string {
	t.Helper()
	out := t.TempDir()
	names, reqs := requestFiles(t, reqDir)
	var files []string
	for i, req := range reqs {
		resp, err := f.Grade(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, responseFile(t, out, "response-"+names[i], req, resp, nil))
	}
	return files
}

// passFake is the fake that answers as the helper judge does in "pass" mode.
func passFake() judgetest.Fake {
	u := helperUsage
	return judgetest.Fake{Answer: helperPass, Usage: &u}
}

// withoutDir is out with the temporary directory dir written <dir>, for a
// golden file.
func withoutDir(out, dir string) string {
	return strings.ReplaceAll(out, dir, "<dir>")
}

// --request writes one file per criterion and run a run would ask, each a
// request, runs no judge, writes no state, and says who must answer.
func TestGradeRequestWritesTheRequestsOfARun(t *testing.T) {
	root := handbook(t, true)
	calls := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, "count", calls)
	dir := filepath.Join(t.TempDir(), "requests")
	code, out, errOut := grade(t, root, nil, codeReview, "--request", dir, "--by", "")
	if code != ExitOK || errOut != "" {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "grade/request.txt", []byte(withoutDir(out, dir)))
	if !strings.Contains(out, "a grader with a fresh context that did not write the document") {
		t.Errorf("no instruction on who grades:\n%s", out)
	}
	names, reqs := requestFiles(t, dir)
	if strings.Join(names, " ") != "001-single-purpose-run1.json 002-reusable-run1.json 003-value-derivation-run1.json 004-prescriptive-precision-run1.json" {
		t.Errorf("files %v", names)
	}
	golden(t, "grade/request-single-purpose.json", []byte(readFile(t, filepath.Join(dir, names[0]))))
	// Each is the request the exec transport would send.
	content, items := criteria(t, root, codeReview)
	if reqs[0].Doc != (judge.Doc{Path: codeReview, ContentHash: content}) || reqs[0].Criterion.ItemHash != items["single-purpose"].Hash || reqs[0].PromptHash != judge.PromptHash() {
		t.Errorf("request %+v", reqs[0])
	}
	if _, err := os.Stat(calls); !os.IsNotExist(err) {
		t.Errorf("--request ran the judge (stat: %v)", err)
	}
	noState(t, root, codeReview)
}

// The plan is a run's: --criterion, --runs, a reused run, an override and a
// section criterion all shape it as they shape a run.
func TestGradeRequestFollowsThePlanOfARun(t *testing.T) {
	root := handbook(t, true)
	withSectionCriteria(t, root)
	withJudge(t, root, nil, "byrun", filepath.Join(t.TempDir(), "calls"), "pass")
	grade(t, root, nil, codeReview, "--criterion", "single-purpose")
	grade(t, root, nil, codeReview, "--override", "reusable=pass", "--reason", "reviewed")
	dir := filepath.Join(t.TempDir(), "requests")
	code, out, errOut := grade(t, root, nil, codeReview, "--request", dir, "--runs", "2",
		"--criterion", "single-purpose", "--criterion", "reusable", "--criterion", "requirement-parameters", "--criterion", "appendix-sources")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	names, reqs := requestFiles(t, dir)
	want := "001-single-purpose-run2.json 002-requirement-parameters-run1.json 003-requirement-parameters-run2.json"
	if strings.Join(names, " ") != want || !strings.Contains(out, "(0 reused, 1 skipped, 1 not graded)") {
		t.Errorf("files %v, want %s\n%s", names, want, out)
	}
	if reqs[1].PromptHash != judge.SectionPromptHash() || !strings.Contains(reqs[1].Prompt, "## Requirements") || strings.Contains(reqs[1].Prompt, purposeQuote) {
		t.Errorf("the section request is not the section's: %+v", reqs[1].PromptHash)
	}
	// Nothing left to ask writes nothing and makes no directory.
	empty := filepath.Join(t.TempDir(), "none")
	code, out, _ = grade(t, root, nil, codeReview, "--request", empty, "--criterion", "single-purpose")
	if code != ExitOK || !strings.Contains(out, "nothing to ask: 1 reused, 0 skipped; no request written") {
		t.Errorf("exit %d\n%s", code, out)
	}
	if _, err := os.Stat(empty); !os.IsNotExist(err) {
		t.Errorf("the directory was made (stat: %v)", err)
	}
}

// The directory must be empty or new, and outside .cairn/ and the
// directories of documents.
func TestGradeRequestRefusesADirectory(t *testing.T) {
	root := handbook(t, true)
	withJudge(t, root, nil, "pass", purposeQuote)
	full := t.TempDir()
	if err := os.WriteFile(filepath.Join(full, "old.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		full: "is not empty",
		filepath.Join(root, ".cairn", "requests"): "inside .cairn/",
		root:                                    "is the repository root",
		filepath.Join(root, "Standards"):        "is a directory of documents",
		filepath.Join(root, "Standards", "new"): "is a directory of documents",
	}
	for dir, want := range cases {
		code, out, errOut := grade(t, root, nil, codeReview, "--request", dir)
		if code != ExitUsage || !strings.Contains(errOut, want) || out != "" {
			t.Errorf("%s: exit %d, stderr %q, want %q", dir, code, errOut, want)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".cairn", "requests")); !os.IsNotExist(err) {
		t.Errorf("a refused directory was made (stat: %v)", err)
	}
	noState(t, root, codeReview)
}

// The record --accept stores is the one the exec transport stores, byte for
// byte, but for its transport; and the state is the same but for that.
func TestGradeAcceptStoresWhatTheExecJudgeStores(t *testing.T) {
	execRoot := handbook(t, true)
	withJudge(t, execRoot, nil, "pass", purposeQuote)
	if code, out, errOut := grade(t, execRoot, nil, codeReview); code != ExitOK {
		t.Fatalf("exec: exit %d\n%s%s", code, out, errOut)
	}

	root := handbook(t, true)
	withJudge(t, root, nil, "count", filepath.Join(t.TempDir(), "calls"))
	dir := filepath.Join(t.TempDir(), "requests")
	if code, out, errOut := grade(t, root, nil, codeReview, "--request", dir); code != ExitOK {
		t.Fatalf("request: exit %d\n%s%s", code, out, errOut)
	}
	files := answerAll(t, dir, passFake())
	code, out, errOut := grade(t, root, nil, append([]string{codeReview, "--accept"}, files...)...)
	if code != ExitOK || errOut != "" {
		t.Fatalf("accept: exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "grade/accept.txt", []byte(out))

	want := strings.ReplaceAll(string(readState(t, execRoot, codeReview)), `"transport":"exec"`, `"transport":"file"`)
	got := string(readState(t, root, codeReview))
	if got != want {
		t.Errorf("the state differs from the exec transport's but for the transport:\n--- file\n%s\n--- exec\n%s", got, want)
	}
	if strings.Count(got, `"transport":"file"`) != 4 {
		t.Errorf("state:\n%s", got)
	}
}

// A file that does not answer a request of this run is refused: it stores
// nothing, writes no event, and the other files are stored.
func TestGradeAcceptRefusesAResponseToAnotherRequest(t *testing.T) {
	root := handbook(t, true)
	withJudge(t, root, nil, "pass", purposeQuote)
	dir := filepath.Join(t.TempDir(), "requests")
	if code, out, errOut := grade(t, root, nil, codeReview, "--request", dir); code != ExitOK {
		t.Fatalf("request: exit %d\n%s%s", code, out, errOut)
	}
	_, reqs := requestFiles(t, dir)
	out := t.TempDir()
	resp, err := passFake().Grade(context.Background(), reqs[0])
	if err != nil {
		t.Fatal(err)
	}
	set := func(k string, v any) func(map[string]any) { return func(m map[string]any) { m[k] = v } }
	symlink := filepath.Join(out, "6-link.json")
	files := []string{
		responseFile(t, out, "0-good.json", reqs[0], resp, nil),
		responseFile(t, out, "1-content.json", reqs[0], resp, set("content_hash", "sha256:"+strings.Repeat("0", 64))),
		responseFile(t, out, "2-criterion.json", reqs[0], resp, set("criterion", "no-such-criterion")),
		responseFile(t, out, "3-item.json", reqs[0], resp, set("item_hash", "sha256:"+strings.Repeat("1", 64))),
		responseFile(t, out, "4-prompt.json", reqs[0], resp, set("prompt_hash", "sha256:"+strings.Repeat("2", 64))),
		responseFile(t, out, "5-run.json", reqs[0], resp, set("run", 2)),
		symlink,
		responseFile(t, out, "7-again.json", reqs[0], resp, nil),
		responseFile(t, out, "8-big.json", reqs[0], resp, set("answer", strings.Repeat("x", 70_000))),
		responseFile(t, out, "9-shape.json", reqs[0], resp, set("verdict", "pass")),
	}
	if err := os.Symlink(files[0], symlink); err != nil {
		t.Fatal(err)
	}
	code, stdout, errOut := grade(t, root, nil, append([]string{codeReview, "--accept"}, files...)...)
	if code != ExitUsage {
		t.Fatalf("exit %d\n%s%s", code, stdout, errOut)
	}
	golden(t, "grade/accept-refused.txt", []byte(withoutDir(stdout+"--- stderr\n"+errOut, out)))
	if n := strings.Count(errOut, "refused, nothing stored"); n != 9 {
		t.Errorf("%d refused, want 9:\n%s", n, errOut)
	}
	st, err := state.Load(root, codeReview)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Grades) != 1 || len(st.Grades["single-purpose"]) != 1 || len(st.History) != 1 || st.History[0].Criterion != "single-purpose" {
		t.Errorf("stored %v, history %+v: want the one good file", st.Grades, st.History)
	}
}

// Of two files for one request, the one that passes the checks is kept,
// whichever comes first: a bad file cannot keep a good one out.
func TestGradeAcceptKeepsTheFileThatPassesOfTwo(t *testing.T) {
	root := handbook(t, true)
	withJudge(t, root, nil, "pass", purposeQuote)
	dir := filepath.Join(t.TempDir(), "requests")
	grade(t, root, nil, codeReview, "--request", dir, "--criterion", "single-purpose")
	_, reqs := requestFiles(t, dir)
	out := t.TempDir()
	impostor, err := judgetest.Fake{Judge: judge.Identity{Name: "other-judge", Version: "1"}, Answer: helperPass}.Grade(context.Background(), reqs[0])
	if err != nil {
		t.Fatal(err)
	}
	good, err := passFake().Grade(context.Background(), reqs[0])
	if err != nil {
		t.Fatal(err)
	}
	bad := responseFile(t, out, "bad.json", reqs[0], impostor, nil)
	files := []string{bad, responseFile(t, out, "good.json", reqs[0], good, nil), responseFile(t, out, "again.json", reqs[0], impostor, nil)}
	code, stdout, errOut := grade(t, root, nil, append([]string{codeReview, "--criterion", "single-purpose", "--accept"}, files...)...)
	if code != ExitUsage || !strings.Contains(stdout, "pass     single-purpose") || strings.Count(errOut, "refused, nothing stored") != 2 ||
		!strings.Contains(errOut, "bad.json: refused, nothing stored: run 1 of single-purpose is answered by "+files[1]+", which passes the checks") {
		t.Fatalf("exit %d\n%s%s", code, stdout, errOut)
	}
	if g, ok := readGrade(t, root, "single-purpose"); !ok || g.Verdict != bar.GradePass {
		t.Errorf("the good file was not stored: %+v", g)
	}
}

// Only refused files store nothing at all.
func TestGradeAcceptWithEveryFileRefusedStoresNothing(t *testing.T) {
	root := handbook(t, true)
	withJudge(t, root, nil, "pass", purposeQuote)
	dir := filepath.Join(t.TempDir(), "requests")
	grade(t, root, nil, codeReview, "--request", dir)
	_, reqs := requestFiles(t, dir)
	resp, _ := passFake().Grade(context.Background(), reqs[0])
	f := responseFile(t, t.TempDir(), "r.json", reqs[0], resp, func(m map[string]any) { m["content_hash"] = "sha256:other" })
	code, out, errOut := grade(t, root, nil, codeReview, "--accept", f)
	if code != ExitUsage || out != "" || !strings.Contains(errOut, `content hash "sha256:other", but the document is now sha256:`) || !strings.Contains(errOut, "no response file was accepted; nothing stored") {
		t.Errorf("exit %d\n%s%s", code, out, errOut)
	}
	noState(t, root, codeReview)
}

// A criterion whose contract item changed after the request is refused.
func TestGradeAcceptRefusesAResponseForAChangedCriterion(t *testing.T) {
	root := handbook(t, true)
	withJudge(t, root, nil, "pass", purposeQuote)
	dir := filepath.Join(t.TempDir(), "requests")
	grade(t, root, nil, codeReview, "--request", dir, "--criterion", "value-derivation")
	files := answerAll(t, dir, passFake())
	contract := filepath.Join(root, ".cairn", "contracts", "standard.toml")
	b := readFile(t, contract)
	if err := os.WriteFile(contract, []byte(strings.Replace(b, "Does every rule trace to a value,", "Does each rule trace to a value,", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := grade(t, root, nil, append([]string{codeReview, "--accept"}, files...)...)
	if code != ExitUsage || !strings.Contains(errOut, "the criterion changed since the request") {
		t.Errorf("exit %d\n%s", code, errOut)
	}
	noState(t, root, codeReview)
}

// Every check of judge.Validate applies to a response file: the pin, the
// quote in the text sent (the section's for a section criterion), and the
// shortest quote; and the model's text is printed escaped.
func TestGradeAcceptValidatesAsARunDoes(t *testing.T) {
	root := handbook(t, true)
	withSectionCriteria(t, root)
	withJudge(t, root, nil, "pass", purposeQuote)
	dir := filepath.Join(t.TempDir(), "requests")
	if code, out, errOut := grade(t, root, nil, codeReview, "--request", dir); code != ExitOK {
		t.Fatalf("request: exit %d\n%s%s", code, out, errOut)
	}
	names, reqs := requestFiles(t, dir)
	out := t.TempDir()
	var files []string
	for i, req := range reqs {
		var f judge.Judge
		switch req.Criterion.ID {
		case "single-purpose": // another judge than the pin
			f = judgetest.Fake{Judge: judge.Identity{Name: "other-judge", Version: "1"}, Answer: helperPass}
		case "reusable": // a one-word quote
			f = judgetest.Fake{Answer: judge.Answer{Quote: "Review", Reason: "r", Verdict: judge.Pass}}
		case "requirement-parameters": // a passage of the document outside the section
			f = passFake()
		case "value-derivation": // text that would drive a terminal
			f = judgetest.Fake{Answer: judge.Answer{Reason: "\x1b[31mred\x1b[0m and \u202Ereversed", Verdict: judge.Fail}}
		default:
			f = judgetest.Fabricating{Verdict: judge.Pass}
		}
		resp, err := f.Grade(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, responseFile(t, out, names[i], req, resp, nil))
	}
	code, stdout, errOut := grade(t, root, nil, append([]string{codeReview, "--accept"}, files...)...)
	if code != ExitUsage {
		t.Fatalf("exit %d\n%s%s", code, stdout, errOut)
	}
	for _, want := range []string{
		`single-purpose: judge response rejected (pin): judge "other-judge@1", but the model file pins fake-judge@1`,
	} {
		if !strings.Contains(errOut, want) {
			t.Errorf("stderr lacks %q:\n%s", want, errOut)
		}
	}
	for _, want := range []string{
		"REJECTED single-purpose",
		"note:   answered pass, read as unknown: " + judge.DemotedShort,
		"UNKNOWN  requirement-parameters",
		`reason: \u001b[31mred\u001b[0m and \u202ereversed`,
		"UNKNOWN  prescriptive-precision",
		"have a fresh grader answer the request again",
		"graded 4 criteria: 0 pass, 1 fail, 3 unknown; 5 response files, 0 reused, 1 rejected",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, stdout)
		}
	}
	for _, bad := range []string{"\x1b", "\u202E"} {
		if strings.Contains(stdout+errOut, bad) {
			t.Errorf("output holds %q", bad)
		}
	}
	st, err := state.Load(root, codeReview)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := st.Grades["single-purpose"]; ok {
		t.Error("a response from another judge was stored")
	}
	if g, ok := readGrade(t, root, "requirement-parameters"); !ok || g.Verdict != bar.GradeUnknown {
		t.Errorf("a quote from outside the section reads %+v", g)
	}
}

// The calibration gate refuses --accept as it refuses a run, and
// --uncalibrated passes it; --request only warns.
func TestGradeAcceptPassesTheCalibrationGate(t *testing.T) {
	root := handbook(t, true)
	withJudge(t, root, nil, "pass", purposeQuote)
	old := "fake-judge@0 " + judge.PromptHash()
	setCalibratedWith(t, root, old)
	dir := filepath.Join(t.TempDir(), "requests")
	code, out, errOut := grade(t, root, nil, codeReview, "--request", dir, "--criterion", "single-purpose")
	want := "cairn grade: warning: type standard: calibrated with " + old + "; now fake-judge@1 " + judge.PromptHash() +
		": --accept will refuse its responses until you run cairn calibrate standard and paste its last line into .cairn/calibration/standard.toml, or give --uncalibrated\n"
	if code != ExitOK || errOut != want || !strings.Contains(out, "wrote 1 request") {
		t.Fatalf("request: exit %d\nstderr %q\nwant   %q", code, errOut, want)
	}
	files := answerAll(t, dir, passFake())
	args := append([]string{codeReview, "--criterion", "single-purpose", "--accept"}, files...)

	// The refusal a run gives, word for word.
	_, _, runRefusal := grade(t, root, nil, codeReview, "--criterion", "single-purpose")
	code, out, errOut = grade(t, root, nil, args...)
	if code != ExitUsage || out != "" || errOut != runRefusal || !strings.Contains(errOut, "or give --uncalibrated") {
		t.Errorf("accept: exit %d\nstderr %q\nrun    %q", code, errOut, runRefusal)
	}
	noState(t, root, codeReview)

	code, out, errOut = grade(t, root, nil, append(args, "--uncalibrated")...)
	if code != ExitOK || !strings.Contains(errOut, "--uncalibrated: type standard: calibrated with "+old) {
		t.Fatalf("--uncalibrated: exit %d\n%s%s", code, out, errOut)
	}
	st, err := state.Load(root, codeReview)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.History) != 1 || !strings.HasPrefix(st.History[0].Reason, "uncalibrated: calibrated with "+old) {
		t.Errorf("history %+v", st.History)
	}
}

// After --accept, ci passes its tripwire and lists the grade as carried by
// a file.
func TestCIPassesWhatAcceptRecorded(t *testing.T) {
	c := newCIRepo(t)
	withJudge(t, c.root, nil, "pass", testingQuote)
	c.cairn("attest", testing_, "--bar", "structure")
	c.commit()
	dir := filepath.Join(t.TempDir(), "requests")
	c.cairn("grade", testing_, "--request", dir)
	u := helperUsage
	files := answerAll(t, dir, judgetest.Fake{Answer: judge.Answer{Quote: testingQuote, Reason: "r", Verdict: judge.Pass}, Usage: &u})
	c.cairn(append([]string{"grade", testing_, "--accept"}, files...)...)
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitOK, "grade-recorded   single-purpose: pass by fake-judge@1 on 2026-12-09 (file)")
	if strings.Contains(out, bar.RuleGradeUnrecorded) || strings.Contains(out, "[block]") {
		t.Errorf("what --accept recorded trips the tripwire:\n%s", out)
	}
}

// The file transport needs no [judge.exec] table: with none, nothing is
// pinned and the gate says so.
func TestGradeFileTransportNeedsNoCommand(t *testing.T) {
	root := handbook(t, true)
	if err := os.Remove(filepath.Join(root, ".cairn", "calibration", "standard.toml")); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "requests")
	code, out, errOut := grade(t, root, nil, codeReview, "--request", dir, "--criterion", "single-purpose")
	if code != ExitOK || !strings.Contains(errOut, "has no .cairn/calibration/standard.toml") {
		t.Fatalf("request: exit %d\n%s%s", code, out, errOut)
	}
	files := answerAll(t, dir, passFake())
	code, out, errOut = grade(t, root, nil, append([]string{codeReview, "--criterion", "single-purpose", "--accept"}, files...)...)
	if code != ExitOK || !strings.Contains(out, "Judge      not pinned (file)") {
		t.Errorf("accept: exit %d\n%s%s", code, out, errOut)
	}
}

func TestGradeFileTransportUsageErrors(t *testing.T) {
	root := handbook(t, true)
	withJudge(t, root, nil, "pass", purposeQuote)
	dir := filepath.Join(t.TempDir(), "requests")
	cases := []struct {
		args []string
		want string
	}{
		{[]string{codeReview, "--request", dir, "--accept", "r.json"}, "give one of them"},
		{[]string{codeReview, "--request", dir, "--dry-run"}, "take no --dry-run or --show-prompt"},
		{[]string{codeReview, "--accept", "r.json", "--dry-run"}, "take no --dry-run or --show-prompt"},
		{[]string{codeReview, "--accept"}, "--accept names the document, then one or more response files"},
		{[]string{codeReview, "--override", "single-purpose=pass", "--reason", "r", "--request", dir}, "it takes no --request or --accept"},
		{[]string{codeReview, "--override", "single-purpose=pass", "--reason", "r", "--accept"}, "it takes no --request or --accept"},
		{[]string{codeReview, "--accept", filepath.Join(dir, "missing.json")}, "cannot be read"},
	}
	for _, c := range cases {
		code, out, errOut := grade(t, root, nil, c.args...)
		if code != ExitUsage || !strings.Contains(errOut, c.want) || out != "" {
			t.Errorf("%v: exit %d, stdout %q, stderr %q, want %q", c.args, code, out, errOut, c.want)
		}
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("a refused run made the directory (stat: %v)", err)
	}
	noState(t, root, codeReview)
}

// Repeat runs need a pinned judge: unpinned, runs by different judges never
// make one majority.
func TestGradeRunsNeedAPin(t *testing.T) {
	root := handbook(t, true)
	calls := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, "count", calls)
	b := readFile(t, filepath.Join(root, ".cairn", "cairn.toml"))
	if err := write(root, ".cairn/cairn.toml", strings.Replace(b, `model = "fake-judge@1"`+"\n", "", 1)); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{codeReview, "--runs", "2"},
		{codeReview, "--fresh"},
		{codeReview, "--runs", "3", "--dry-run"},
		{codeReview, "--runs", "2", "--request", filepath.Join(t.TempDir(), "requests")},
	} {
		code, out, errOut := grade(t, root, nil, args...)
		if code != ExitUsage || out != "" || !strings.Contains(errOut, "needs judge.exec.model") {
			t.Errorf("%v: exit %d\n%s%s", args, code, out, errOut)
		}
	}
	if _, err := os.Stat(calls); !os.IsNotExist(err) {
		t.Errorf("a refused run called the judge (stat: %v)", err)
	}
	noState(t, root, codeReview)
}
