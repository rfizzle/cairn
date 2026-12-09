package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/rfizzle/cairn/internal/bar"
	"github.com/rfizzle/cairn/internal/judge"
	"github.com/rfizzle/cairn/internal/state"
)

// The quotes the helper judge gives for Code Review: two passages of the
// document and one sentence it does not hold.
const (
	purposeQuote  = "Review exists to keep changes small and reversible."
	scopeQuote    = "It does not cover experiments that are never merged."
	inventedQuote = "Every change is approved by two reviewers."
)

// The variables of the environment test. The values must reach no output,
// state or error.
const (
	listedVar     = "CAIRN_TEST_JUDGE_TOKEN"
	unlistedVar   = "CAIRN_TEST_OTHER_TOKEN"
	listedValue   = "listed-value-5d1e9a"
	unlistedValue = "unlisted-value-0b7c44"
)

// TestJudgeHelperProcess is the judge command of these tests: the test
// binary itself, told what to answer by the arguments after "--". It reads
// the request and answers deterministically; it calls no model. Run without
// those arguments it is not a test and returns at once.
func TestJudgeHelperProcess(t *testing.T) {
	args := flag.Args()
	if len(args) == 0 {
		return
	}
	var req judge.Request
	if err := json.NewDecoder(os.Stdin).Decode(&req); err != nil {
		fmt.Fprintln(os.Stderr, "bad request:", err)
		os.Exit(4)
	}
	if args[0] == "trace" { // records the call's start and end in the file named, then answers as the mode after it
		traceCall(args[1], req)
		args = args[2:]
	}
	name := "fake-judge"
	a := judge.Answer{Quote: purposeQuote, Reason: "The passage settles it.", Verdict: judge.Pass}
	id := req.Criterion.ID
	switch mode, extra := args[0], args[1:]; mode {
	case "pass": // every criterion passes with the quote given
		a.Quote = extra[0]
	case "mixed": // a pass, a fail, an unknown and a pass whose quote is invented
		switch id {
		case "single-purpose":
			a.Reason = "The opening states what the standard is for."
		case "reusable":
			a = judge.Answer{Quote: scopeQuote, Reason: "The scope names one group's repositories.", Verdict: judge.Fail}
		case "value-derivation":
			a = judge.Answer{Reason: "The text does not settle whether every rule traces to a value.", Verdict: judge.Unknown}
		case "prescriptive-precision":
			a = judge.Answer{Quote: inventedQuote, Reason: "The requirements name numbers.", Verdict: judge.Pass}
		}
	case "byrun": // answers by run number: records "id run" in the file named, then gives verdicts[run-1], cycling
		if f, err := os.OpenFile(extra[0], os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			fmt.Fprintln(f, id, req.Run)
			f.Close()
		}
		vs := strings.Split(extra[1], ",")
		switch vs[(req.Run-1)%len(vs)] {
		case "fail":
			a = judge.Answer{Quote: scopeQuote, Reason: "The scope names one group's repositories.", Verdict: judge.Fail}
		case "unknown":
			a = judge.Answer{Reason: "The text does not settle it.", Verdict: judge.Unknown}
		case "bad":
			writeResponse(req, name, "I think it passes.")
			os.Exit(0)
		}
	case "save": // writes the prompt it was sent to the file named, then passes with the quote given
		if err := os.WriteFile(extra[0], []byte(req.Prompt), 0o644); err != nil {
			os.Exit(6)
		}
		a.Quote = extra[1]
	case "text": // records "path<TAB>id<TAB>run<TAB>prompt hash" in the file named, then answers by the first rule "passage=v1,v2" whose passage is in the text sent, quoting it, the verdicts cycling by run; unknown when none matches
		if f, err := os.OpenFile(extra[0], os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			fmt.Fprintf(f, "%s\t%s\t%d\t%s\n", req.Doc.Path, id, req.Run, req.PromptHash)
			f.Close()
		}
		a = judge.Answer{Reason: "No rule matched.", Verdict: judge.Unknown}
		sent := sentText(req.Prompt)
		for _, rule := range extra[1:] {
			i := strings.LastIndex(rule, "=")
			passage, vs := rule[:i], strings.Split(rule[i+1:], ",")
			if strings.Contains(sent, passage) {
				a = judge.Answer{Quote: passage, Reason: "The rule for this passage says so.", Verdict: judge.Verdict(vs[(req.Run-1)%len(vs)])}
				if a.Verdict == judge.Unknown {
					a.Quote = ""
				}
				break
			}
		}
	case "escape": // text that would drive a terminal
		a = judge.Answer{Quote: "\x1b]0;owned\x07 Review is optional.", Reason: "\x1b[31mred\x1b[0m and \u202Ereversed", Verdict: judge.Fail}
	case "impostor": // a judge other than the pin
		name = "other-judge"
	case "reject-one": // one criterion gets an answer that is not JSON
		if id == "value-derivation" {
			writeResponse(req, name, "I think it passes.")
			os.Exit(0)
		}
	case "cached": // passes with the quote given, after checking the request names a shared prefix, and reports 600 prompt tokens cached
		if req.SharedPrefix == "" || !strings.HasPrefix(req.Prompt, req.SharedPrefix) || strings.Contains(req.SharedPrefix, "Criterion: ") {
			fmt.Fprintln(os.Stderr, "the request has no usable shared_prefix")
			os.Exit(3)
		}
		a.Quote = extra[0]
		reportCached = 600
	case "nocost": // passes with the quote given and reports no cost
		a.Quote = extra[0]
		omitCost = true
	case "short": // a pass whose quote is one word of the document
		a.Quote = "Review"
	case "broken": // value-derivation outlasts any timeout, prescriptive-precision exits 3, the rest pass
		switch id {
		case "value-derivation":
			time.Sleep(time.Minute)
		case "prescriptive-precision":
			fmt.Fprintln(os.Stderr, "this criterion fails on purpose")
			os.Exit(3)
		}
	case "count": // records the call in the file named, then passes
		f, err := os.OpenFile(extra[0], os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprintln(f, id)
			f.Close()
		}
	case "env": // names what it sees, never a value; fails on the unlisted one
		if os.Getenv(unlistedVar) != "" || os.Getenv(listedVar) != listedValue {
			fmt.Fprintln(os.Stderr, "the environment is not the one listed")
			os.Exit(3)
		}
		if id == "value-derivation" {
			fmt.Fprintln(os.Stderr, "this criterion fails on purpose; the token is set")
			os.Exit(3)
		}
		var names []string
		for _, kv := range os.Environ() {
			n, _, _ := strings.Cut(kv, "=")
			names = append(names, n)
		}
		a.Reason = "saw " + strings.Join(names, " ")
	}
	b, _ := json.Marshal(a)
	writeResponse(req, name, string(b))
	os.Exit(0)
}

// sentText is the text a prompt carries between its two marker lines: the
// document, the section or the passage the judge was given.
func sentText(prompt string) string {
	lines := strings.Split(prompt, "\n")
	start := -1
	for i, l := range lines {
		switch {
		case start < 0 && strings.HasPrefix(l, "<<<DOCUMENT ") && strings.HasSuffix(l, ">>>"):
			start = i + 1
		case start >= 0 && strings.HasPrefix(l, "<<<END OF DOCUMENT ") && strings.HasSuffix(l, ">>>"):
			return strings.Join(lines[start:i], "\n")
		}
	}
	return ""
}

// reportCached is the cached prompt token count the helper reports; zero
// leaves the key out, as a judge that does not report it does.
var reportCached int

// omitCost leaves cost_usd out of the usage the helper reports.
var omitCost bool

func writeResponse(req judge.Request, name, answer string) {
	usage := map[string]any{"prompt_tokens": 1000, "completion_tokens": 20, "cost_usd": "0.0025"}
	if omitCost {
		delete(usage, "cost_usd")
	}
	if reportCached > 0 {
		usage["cached_prompt_tokens"] = reportCached
	}
	out, _ := json.Marshal(map[string]any{
		"schema": judge.ResponseSchema, "criterion": req.Criterion.ID, "content_hash": req.Doc.ContentHash,
		"judge": map[string]string{"name": name, "version": "1"}, "answer": answer,
		"usage": usage,
	})
	if _, err := os.Stdout.Write(out); err != nil {
		os.Exit(5)
	}
}

// withJudge adds a [judge.exec] table to root's model that runs the helper
// in mode, pinned to fake-judge@1, with the names in env passed through.
func withJudge(t *testing.T, root string, env []string, mode ...string) {
	t.Helper()
	argv := append([]string{os.Args[0], "-test.run=^TestJudgeHelperProcess$", "--"}, mode...)
	var quoted []string
	for _, a := range argv {
		quoted = append(quoted, strconv.Quote(a))
	}
	var names []string
	for _, n := range env {
		names = append(names, strconv.Quote(n))
	}
	b, err := os.ReadFile(filepath.Join(root, ".cairn", "cairn.toml"))
	if err != nil {
		t.Fatal(err)
	}
	model := string(b) + "\n[judge.exec]\ncommand = [" + strings.Join(quoted, ", ") + "]\nmodel = \"fake-judge@1\"\nenv = [" + strings.Join(names, ", ") + "]\ntimeout = \"30s\"\n"
	if err := write(root, ".cairn/cairn.toml", model); err != nil {
		t.Fatal(err)
	}
}

// grade runs cairn grade in root with getenv as the process's environment.
func grade(t *testing.T, root string, getenv func(string) string, args ...string) (int, string, string) {
	t.Helper()
	env, out, errOut := repoEnv(t, root)
	if getenv != nil {
		env.Getenv = getenv
	}
	code := Run(append([]string{"grade"}, args...), env)
	return code, out.String(), errOut.String()
}

func TestGradeStoresAVerdictPerCriterion(t *testing.T) {
	root := handbook(t, true)
	withJudge(t, root, nil, "mixed")
	code, out, errOut := grade(t, root, nil, codeReview)
	if code != ExitFail {
		t.Fatalf("exit %d, want %d\n%s%s", code, ExitFail, out, errOut)
	}
	golden(t, "grade/run.txt", []byte(out))
	golden(t, "grade/run.state.json", readState(t, root, codeReview))

	st, err := state.Load(root, codeReview)
	if err != nil {
		t.Fatal(err)
	}
	content, items := criteria(t, root, codeReview)
	want := map[string]state.Verdict{
		"single-purpose":         {Date: "2026-12-09", Evidence: purposeQuote, Note: "The opening states what the standard is for.", Transport: "exec", Verdict: bar.GradePass},
		"reusable":               {Date: "2026-12-09", Evidence: scopeQuote, Note: "The scope names one group's repositories.", Transport: "exec", Verdict: bar.GradeFail},
		"value-derivation":       {Date: "2026-12-09", Note: "The text does not settle whether every rule traces to a value.", Transport: "exec", Verdict: bar.GradeUnknown},
		"prescriptive-precision": {Date: "2026-12-09", Note: "The requirements name numbers.", Transport: "exec", Verdict: bar.GradeUnknown},
	}
	for id, v := range want {
		key := content + "/" + items[id].Hash + "/" + judge.PromptHash() + "/fake-judge@1/1"
		if got := st.Grades[id]; len(got) != 1 || got[key] != v {
			t.Errorf("%s: grades %v, want %s: %+v", id, got, key, v)
		}
	}
	// One grade event per criterion, with judge and usage.
	events := map[string]state.Event{}
	for _, e := range st.History {
		if e.Event == state.EventGrade {
			events[e.Criterion] = e
		}
	}
	for id := range want {
		e := events[id]
		if e.By != "Platform Team" || e.Judge != "fake-judge@1" || e.PromptTokens != 1000 || e.CompletionTokens != 20 || e.CostUSD != "0.0025" {
			t.Errorf("%s: event %+v", id, e)
		}
	}
	if len(st.History) != 4 {
		t.Errorf("history %+v, want four grade events", st.History)
	}

	// check reads what grade stored.
	code, out, _ = run(t, root, "check", codeReview, "--bar", "substance")
	if code != ExitFail || !strings.Contains(out, "FAIL   reusable   graded fail by fake-judge@1 on 2026-12-09") || !strings.Contains(out, "substance: FAIL (3 criteria)") {
		t.Errorf("check after grade: exit %d\n%s", code, out)
	}
}

// A judge that reports cached prompt tokens gets them summed per criterion
// onto the grade event and printed in the summary line; one that does not
// report them leaves both as they were.
func TestGradeRecordsCachedPromptTokens(t *testing.T) {
	root := handbook(t, true)
	withJudge(t, root, nil, "cached", purposeQuote)
	code, out, errOut := grade(t, root, nil, codeReview)
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	want := "4000 prompt tokens, 80 completion tokens (2400 of the prompt tokens cached), $0.0100"
	if !strings.Contains(out, want) {
		t.Errorf("summary lacks %q:\n%s", want, out)
	}
	st, err := state.Load(root, codeReview)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range st.History {
		if e.Event == state.EventGrade {
			n++
			if e.CachedPromptTokens != 600 || e.PromptTokens != 1000 {
				t.Errorf("event %+v", e)
			}
		}
	}
	if n != 4 {
		t.Errorf("%d grade events, want 4", n)
	}
}

func TestGradeExitsZeroWhenEveryCriterionPasses(t *testing.T) {
	root := handbook(t, true)
	withJudge(t, root, nil, "pass", purposeQuote)
	code, out, errOut := grade(t, root, nil, codeReview)
	if code != ExitOK || !strings.Contains(out, "graded 4 criteria: 4 pass, 0 fail, 0 unknown; 4 calls, 0 reused; 4000 prompt tokens, 80 completion tokens, $0.0100") ||
		!strings.Contains(out, "structure: PASS (1 advisory)      substance: PASS (1 advisory)") {
		t.Errorf("exit %d\n%s%s", code, out, errOut)
	}
}

// A second run asks nothing: every criterion has a verdict for the content,
// item, prompt and judge now.
func TestGradeReusesAndDoesNotCallAgain(t *testing.T) {
	root := handbook(t, true)
	calls := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, "count", calls)
	if code, out, errOut := grade(t, root, nil, codeReview); code != ExitOK {
		t.Fatalf("first run: exit %d\n%s%s", code, out, errOut)
	}
	before := readFile(t, calls)
	if strings.Count(before, "\n") != 4 {
		t.Fatalf("first run made calls %q, want 4", before)
	}
	stateBefore := readState(t, root, codeReview)
	code, out, errOut := grade(t, root, nil, codeReview)
	if code != ExitOK || strings.Count(out, "(reused: graded on 2026-12-09 by fake-judge@1)") != 4 || !strings.Contains(out, "0 calls, 4 reused") {
		t.Errorf("second run: exit %d\n%s%s", code, out, errOut)
	}
	if after := readFile(t, calls); after != before {
		t.Errorf("the second run called the judge: %q", after)
	}
	if string(readState(t, root, codeReview)) != string(stateBefore) {
		t.Error("the second run wrote the state")
	}
	// --criterion limits the run; a reused criterion is still not asked.
	code, out, _ = grade(t, root, nil, codeReview, "--criterion", "reusable")
	if code != ExitOK || strings.Count(out, "reused:") != 1 || strings.Contains(out, "single-purpose") {
		t.Errorf("--criterion: exit %d\n%s", code, out)
	}
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The pin is enforced: an answer from another judge stores nothing.
func TestGradeRejectsAJudgeOtherThanThePin(t *testing.T) {
	root := handbook(t, true)
	withJudge(t, root, nil, "impostor")
	code, out, errOut := grade(t, root, nil, codeReview)
	if code != ExitUsage {
		t.Fatalf("exit %d, want %d\n%s%s", code, ExitUsage, out, errOut)
	}
	golden(t, "grade/rejected.txt", []byte(out))
	if !strings.Contains(errOut, `judge response rejected (pin): judge "other-judge@1", but the model file pins fake-judge@1`) {
		t.Errorf("stderr:\n%s", errOut)
	}
	noState(t, root, codeReview)
}

// A rejected response stores nothing and writes no event, and leaves the
// other criteria's verdicts as they are.
func TestGradeRejectionTouchesNoOtherCriterion(t *testing.T) {
	root := handbook(t, true)
	withJudge(t, root, nil, "reject-one")
	code, out, errOut := grade(t, root, nil, codeReview)
	if code != ExitUsage || !strings.Contains(out, "REJECTED value-derivation") || !strings.Contains(out, "3 pass, 0 fail, 0 unknown; 4 calls, 0 reused, 1 rejected") {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	st, err := state.Load(root, codeReview)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := st.Grades["value-derivation"]; ok {
		t.Errorf("a rejected response was stored: %v", st.Grades["value-derivation"])
	}
	for _, id := range []string{"single-purpose", "reusable", "prescriptive-precision"} {
		if len(st.Grades[id]) != 1 {
			t.Errorf("%s: grades %v", id, st.Grades[id])
		}
	}
	for _, e := range st.History {
		if e.Criterion == "value-derivation" {
			t.Errorf("a rejected response wrote an event: %+v", e)
		}
	}
	if len(st.History) != 3 {
		t.Errorf("history %+v, want three events", st.History)
	}
}

// What a model wrote reaches the terminal escaped: no escape sequence or
// bidirectional override is printed as itself.
func TestGradeEscapesTheModelsText(t *testing.T) {
	root := handbook(t, true)
	withJudge(t, root, nil, "escape")
	code, out, errOut := grade(t, root, nil, codeReview)
	if code != ExitFail {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	for _, bad := range []string{"\x1b", "\x07", "\u202E"} {
		if strings.Contains(out, bad) || strings.Contains(errOut, bad) {
			t.Errorf("output holds %q:\n%s%s", bad, out, errOut)
		}
	}
	for _, want := range []string{`reason: \u001b[31mred\u001b[0m and \u202ereversed`, `quote:  "\u001b]0;owned\u0007 Review is optional."   (not counted)`} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestPrintable(t *testing.T) {
	cases := map[string]string{
		"plain text":                   "plain text",
		"two\nlines\tand  spaces":      "two lines and spaces",
		"\x1b[2Jclear":                 `\u001b[2Jclear`,
		"bell\x07":                     `bell\u0007`,
		"csi\u009b31m":                 `csi\u009b31m`,
		"rtl \u202Eevil":               `rtl \u202eevil`,
		"bad \xff byte":                `bad \xff byte`,
		"[Security Architect] may act": "[Security Architect] may act",
	}
	for in, want := range cases {
		if got := printable(in); got != want {
			t.Errorf("printable(%q) = %q, want %q", in, got, want)
		}
	}
}

// A one-word quote cannot support a pass.
func TestGradeReadsAShortQuoteAsUnknown(t *testing.T) {
	root := handbook(t, true)
	withJudge(t, root, nil, "short")
	code, out, _ := grade(t, root, nil, codeReview, "--criterion", "single-purpose")
	if code != ExitFail || !strings.Contains(out, "note:   answered pass, read as unknown: "+judge.DemotedShort) {
		t.Errorf("exit %d\n%s", code, out)
	}
}

// A quote over the limit is not a rejection: it is cut at a word boundary and
// the note says from what to what; the verdict stands.
func TestGradeCutsAnOverLongQuote(t *testing.T) {
	long := "A change waits for review at a cost to the author, who cannot move on. Reviewers therefore treat a request as the first task of the morning or after lunch, and answer it before starting new work. If the change is large, or the reviewer cannot read it that day, the reviewer says so in the first hour and either names a colleague who can or asks the author to split the change. An author who has had no reply by the end of the working day asks the owner for a different reviewer. A waiting review is a queue, and the people who feed it and drain it manage it together. Out of hours A change opened late in the day is reviewed on the next working day."
	n := utf8.RuneCountInString(long)
	if n <= judge.MaxQuote {
		t.Fatalf("setup: the quote is %d characters", n)
	}
	root := handbook(t, true)
	withJudge(t, root, nil, "cached", long)
	code, out, errOut := grade(t, root, nil, codeReview, "--criterion", "single-purpose")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	m := regexp.MustCompile(`note:   quote cut from (\d+) to (\d+) characters`).FindStringSubmatch(out)
	if m == nil || m[1] != strconv.Itoa(n) {
		t.Fatalf("no note naming %d characters:\n%s", n, out)
	}
	if to, _ := strconv.Atoi(m[2]); to > judge.MaxQuote || to < judge.MaxQuote-40 {
		t.Errorf("cut to %d characters", to)
	}
	if strings.Contains(out, "read as unknown") {
		t.Errorf("the verdict did not stand:\n%s", out)
	}
}

// A cut quote that is not in the document reads unknown, and the note still
// says it was cut, to the length of the quote that was printed as not found.
func TestGradeSaysACutQuoteThatIsNotFoundWasCut(t *testing.T) {
	invented := strings.Repeat("Every change is approved by two named reviewers. ", 15)
	root := handbook(t, true)
	withJudge(t, root, nil, "cached", invented)
	code, out, errOut := grade(t, root, nil, codeReview, "--criterion", "single-purpose")
	if code != ExitFail {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	m := regexp.MustCompile(`note:   quote cut from (\d+) to (\d+) characters`).FindStringSubmatch(out)
	if m == nil || !strings.Contains(out, "read as unknown: "+judge.DemotedNotFound) {
		t.Fatalf("want the cut note and the demotion:\n%s", out)
	}
	if to, _ := strconv.Atoi(m[2]); to > judge.MaxQuote || to < judge.MaxQuote-50 {
		t.Errorf("cut to %d characters", to)
	}
}

// The command gets the minimal base and the names listed, nothing else, and
// no value of either reaches the output, the state or an error.
func TestGradePassesOnlyTheListedEnvironment(t *testing.T) {
	root := handbook(t, true)
	withJudge(t, root, []string{listedVar}, "env")
	values := map[string]string{listedVar: listedValue, unlistedVar: unlistedValue}
	code, out, errOut := grade(t, root, func(k string) string { return values[k] }, codeReview)
	if code != ExitUsage {
		t.Fatalf("exit %d, want %d (one criterion fails on purpose)\n%s%s", code, ExitUsage, out, errOut)
	}
	if !strings.Contains(out, "reason: saw "+listedVar) || strings.Contains(out, "saw PATH") {
		t.Errorf("the command did not see only %s:\n%s", listedVar, out)
	}
	if !strings.Contains(errOut, "this criterion fails on purpose; the token is set") {
		t.Errorf("stderr lacks the command's first line:\n%s", errOut)
	}
	st := string(readState(t, root, codeReview))
	for _, v := range []string{listedValue, unlistedValue} {
		for where, text := range map[string]string{"stdout": out, "stderr": errOut, "state": st} {
			if strings.Contains(text, v) {
				t.Errorf("%s holds the value %q", where, v)
			}
		}
	}
}

// A dry run says what it would ask and runs nothing.
func TestGradeDryRunRunsNothing(t *testing.T) {
	root := handbook(t, true)
	calls := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, "count", calls)
	storeGrades(t, root, codeReview, reviewQuote, map[string][]string{"reusable": {bar.GradePass}})
	// The verdict stored above is under another prompt hash: grade it again
	// for this one, so one criterion is reused.
	if code, out, errOut := grade(t, root, nil, codeReview, "--criterion", "reusable"); code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	if err := os.Remove(calls); err != nil {
		t.Fatal(err)
	}
	stateBefore := readState(t, root, codeReview)
	code, out, errOut := grade(t, root, nil, codeReview, "--dry-run")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "grade/dry-run.txt", []byte(out))
	if _, err := os.Stat(calls); !os.IsNotExist(err) {
		t.Errorf("a dry run ran the judge (stat: %v)", err)
	}
	if string(readState(t, root, codeReview)) != string(stateBefore) {
		t.Error("a dry run wrote the state")
	}

	code, out, _ = grade(t, root, nil, codeReview, "--dry-run", "--show-prompt", "--by", "")
	if code != ExitOK || !strings.Contains(out, "the prompt for single-purpose of Standards/Code Review.md:") || !strings.Contains(out, "Criterion: single-purpose") {
		t.Errorf("--show-prompt: exit %d\n%s", code, out)
	}
	if _, err := os.Stat(calls); !os.IsNotExist(err) {
		t.Errorf("--show-prompt ran the judge (stat: %v)", err)
	}
}

// A dry run totals the characters it would send and how many of them are
// the shared prefix repeated; a long document with criteria that name no
// section earns the hint, a short one does not.
func TestGradeDryRunTotals(t *testing.T) {
	root := handbook(t, true)
	withJudge(t, root, nil, "pass", purposeQuote)
	code, out, errOut := grade(t, root, nil, codeReview, "--dry-run")
	if code != ExitOK || errOut != "" {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	if !strings.Contains(out, "would send 34320 characters in 4 calls; 21087 of them are the shared prefix") || strings.Contains(out, "hint:") {
		t.Errorf("short document:\n%s", out)
	}

	b := readFile(t, filepath.Join(root, filepath.FromSlash(codeReview)))
	if err := write(root, codeReview, b+"\n"+strings.Repeat("Reviewers read every line of the change before approving it.\n\n", 400)); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = grade(t, root, nil, codeReview, "--dry-run")
	if code != ExitOK || errOut != "" {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	if !strings.Contains(out, "would send ") || !strings.Contains(out, "hint: a criterion that names a section in its contract sends only that section") {
		t.Errorf("long document:\n%s", out)
	}
	if strings.Index(out, "would send ") > strings.Index(out, "hint:") {
		t.Errorf("the hint comes after the total:\n%s", out)
	}
}

// --budget stops asking once the reported cost reaches it: the runs made are
// stored with their events, the rest are printed as not asked, exit 1.
func TestGradeBudgetStopsAskingAtTheAmount(t *testing.T) {
	root := handbook(t, true)
	calls := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, "count", calls)
	code, out, errOut := grade(t, root, nil, codeReview, "--budget", "0.005")
	if code != ExitFail || errOut != "" {
		t.Fatalf("exit %d, want %d\n%s%s", code, ExitFail, out, errOut)
	}
	golden(t, "grade/budget.txt", []byte(out))
	if n := strings.Count(readFile(t, calls), "\n"); n != 2 {
		t.Errorf("%d calls, want 2", n)
	}
	st, err := state.Load(root, codeReview)
	if err != nil {
		t.Fatal(err)
	}
	events := 0
	for _, e := range st.History {
		if e.Event == state.EventGrade {
			events++
		}
	}
	if events != 2 || len(st.Grades) != 2 {
		t.Errorf("%d grade events and %d graded criteria, want 2 and 2", events, len(st.Grades))
	}
	// A second run asks only what is left.
	if err := os.Remove(calls); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := grade(t, root, nil, codeReview, "--budget", "1"); code != ExitOK {
		t.Fatalf("second run: exit %d\n%s%s", code, out, errOut)
	}
	if n := strings.Count(readFile(t, calls), "\n"); n != 2 {
		t.Errorf("second run made %d calls, want 2", n)
	}
}

// A judge that reports no cost cannot be held to a budget: the run stops
// after its first response, which is kept, and exits 2.
func TestGradeBudgetNeedsACost(t *testing.T) {
	root := handbook(t, true)
	withJudge(t, root, nil, "nocost", purposeQuote)
	code, out, errOut := grade(t, root, nil, codeReview, "--budget", "5")
	if code != ExitUsage || !strings.Contains(errOut, "the judge reports no cost, so --budget cannot be kept") {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	if strings.Count(out, "not asked ") != 3 || !strings.Contains(out, "stopped: the judge reports no cost") {
		t.Errorf("output:\n%s", out)
	}
	st, err := state.Load(root, codeReview)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Grades) != 1 {
		t.Errorf("%d criteria stored, want the first response's 1", len(st.Grades))
	}
}

func TestGradeBudgetUsageErrors(t *testing.T) {
	root := handbook(t, true)
	withJudge(t, root, nil, "pass", purposeQuote)
	reqDir := filepath.Join(t.TempDir(), "req")
	for _, args := range [][]string{
		{codeReview, "--budget", "0.01", "--dry-run"},
		{codeReview, "--budget", "0.01", "--request", reqDir},
		{codeReview, "--budget", "0.01", "--accept", "x.json"},
		{codeReview, "--budget", "0.01", "--override", "reusable=pass", "--reason", "r"},
		{codeReview, "--budget", "0"},
		{codeReview, "--budget", "0.00"},
		{codeReview, "--budget", "-1"},
		{codeReview, "--budget", "abc"},
		{codeReview, "--budget", "1e3"},
		{codeReview, "--budget", "1/2"},
		{codeReview, "--budget", "1."},
	} {
		code, out, errOut := grade(t, root, nil, args...)
		if code != ExitUsage || out != "" || !strings.Contains(errOut, "--budget") {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
	}
	noState(t, root, codeReview)
}

// A retired or untracked document is refused before any call.
func TestGradeRefusesARetiredOrUntrackedDocument(t *testing.T) {
	root := handbook(t, true)
	calls := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, "count", calls)
	b := readFile(t, filepath.Join(root, filepath.FromSlash(codeReview)))
	// git is asked before the draft is written, so it does not track it.
	env, _, errOut := repoEnv(t, root)
	const draft = "Standards/Draft Standard.md"
	if err := write(root, draft, b); err != nil {
		t.Fatal(err)
	}
	if code := Run([]string{"grade", codeReview, draft}, env); code != ExitUsage || !strings.Contains(errOut.String(), "an untracked document is never graded") {
		t.Errorf("untracked: exit %d\n%s", code, errOut)
	}

	retired := "Standards/Retired Standard.md"
	if err := write(root, retired, strings.Replace(b, "owner: Platform Team\n", "owner: Platform Team\narchived: true\n", 1)); err != nil {
		t.Fatal(err)
	}
	code, _, errOut2 := grade(t, root, nil, retired)
	if code != ExitUsage || !strings.Contains(errOut2, "a retired document is never graded") {
		t.Errorf("retired: exit %d\n%s", code, errOut2)
	}
	if _, err := os.Stat(calls); !os.IsNotExist(err) {
		t.Errorf("a refused run called the judge (stat: %v)", err)
	}
	noState(t, root, codeReview)
}

func TestGradeUsageErrorsOfTheJudgeRun(t *testing.T) {
	root := handbook(t, true)
	withJudge(t, root, nil, "pass", purposeQuote)
	cases := []struct {
		args []string
		want string
	}{
		{[]string{codeReview, "--bar", "gold"}, `--bar "gold": not a bar of .cairn/cairn.toml`},
		{[]string{codeReview, "--criterion", "nope"}, "--criterion nope: not a criterion of the contract of any document named"},
		{[]string{codeReview, "--criterion", "reusable", "--criterion", "reusable"}, "reusable is given twice"},
		{[]string{"README.md"}, "README.md"},
	}
	for _, c := range cases {
		code, out, errOut := grade(t, root, nil, c.args...)
		if code != ExitUsage || !strings.Contains(errOut, c.want) || out != "" {
			t.Errorf("%v: exit %d, stdout %q, stderr %q, want %q", c.args, code, out, errOut, c.want)
		}
	}
	// A pin a response could never match is refused before any call.
	b := readFile(t, filepath.Join(root, ".cairn", "cairn.toml"))
	if err := write(root, ".cairn/cairn.toml", strings.Replace(b, `model = "fake-judge@1"`, `model = "pinned-model-name"`, 1)); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := grade(t, root, nil, codeReview); code != ExitUsage || !strings.Contains(errOut, `judge.exec.model "pinned-model-name" is not name@version`) {
		t.Errorf("bad pin: exit %d\n%s", code, errOut)
	}
	noState(t, root, codeReview)
}

// After grade records verdicts, ci passes its tripwire on the change; with
// one grade event removed it blocks.
func TestCIPassesWhatGradeRecorded(t *testing.T) {
	c := newCIRepo(t)
	withJudge(t, c.root, nil, "pass", testingQuote)
	c.cairn("attest", testing_, "--bar", "structure")
	c.commit()
	c.cairn("grade", testing_)
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitOK, "grade-recorded   single-purpose: pass by fake-judge@1 on 2026-12-09 (exec)")
	if strings.Contains(out, bar.RuleGradeUnrecorded) || strings.Contains(out, "[block]") {
		t.Errorf("what grade recorded trips the tripwire:\n%s", out)
	}
	c.dropLastEvent(testing_)
	code, out, errOut = c.ci(nil)
	wantCode(t, code, out, errOut, ExitFail, "grade-unrecorded", "[block]")
}

// runsOf is the run numbers the judge was asked for id, in order, read from
// the file the byrun helper wrote.
func runsOf(t *testing.T, calls, id string) string {
	t.Helper()
	b, err := os.ReadFile(calls)
	if os.IsNotExist(err) {
		return ""
	} else if err != nil {
		t.Fatal(err)
	}
	var runs []string
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if name, n, ok := strings.Cut(line, " "); ok && name == id {
			runs = append(runs, n)
		}
	}
	return strings.Join(runs, ",")
}

// storedRunKeys are the run numbers stored for id, in order.
func storedRunKeys(t *testing.T, root, id string) string {
	t.Helper()
	st, err := state.Load(root, codeReview)
	if err != nil {
		t.Fatal(err)
	}
	var runs []string
	for k := range st.Grades[id] {
		runs = append(runs, k[strings.LastIndex(k, "/")+1:])
	}
	sort.Strings(runs)
	return strings.Join(runs, ",")
}

// --runs 3 stores runs 1 to 3 and prints the majority; two of three pass
// reads pass, and the criterion has one grade event with the usage summed.
func TestGradeRunsStoresEachRunAndPrintsTheMajority(t *testing.T) {
	root := handbook(t, true)
	calls := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, "byrun", calls, "pass,fail,pass")
	code, out, errOut := grade(t, root, nil, codeReview, "--criterion", "single-purpose", "--runs", "3")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "grade/runs-majority.txt", []byte(out))
	if got := runsOf(t, calls, "single-purpose"); got != "1,2,3" {
		t.Errorf("asked runs %q, want 1,2,3", got)
	}
	if got := storedRunKeys(t, root, "single-purpose"); got != "1,2,3" {
		t.Errorf("stored runs %q, want 1,2,3", got)
	}
	st, err := state.Load(root, codeReview)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.History) != 1 {
		t.Fatalf("history %+v, want one grade event for three runs", st.History)
	}
	if e := st.History[0]; e.Criterion != "single-purpose" || e.Judge != "fake-judge@1" || e.PromptTokens != 3000 || e.CompletionTokens != 60 || e.CostUSD != "0.0075" {
		t.Errorf("event %+v", e)
	}
	// check reads the same majority.
	if code, out, _ := run(t, root, "check", codeReview, "--bar", "structure"); code == ExitUsage || strings.Contains(out, "single-purpose   graded fail") {
		t.Errorf("check after grade: exit %d\n%s", code, out)
	}
}

// One of two reads unknown and says which runs disagreed.
func TestGradeRunsSplitReadsUnknown(t *testing.T) {
	root := handbook(t, true)
	calls := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, "byrun", calls, "pass,fail")
	code, out, errOut := grade(t, root, nil, codeReview, "--criterion", "single-purpose", "--runs", "2")
	if code != ExitFail {
		t.Fatalf("exit %d, want %d\n%s%s", code, ExitFail, out, errOut)
	}
	golden(t, "grade/runs-split.txt", []byte(out))
	if !strings.Contains(out, "UNKNOWN  single-purpose   (runs: pass, fail)") {
		t.Errorf("a split does not read unknown:\n%s", out)
	}
}

// Reuse counts the runs present against the runs asked; --fresh adds one
// run beside them even when enough exist, which settles a split.
func TestGradeRunsReuseAndFresh(t *testing.T) {
	root := handbook(t, true)
	calls := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, "byrun", calls, "pass,fail,pass,pass")
	args := []string{codeReview, "--criterion", "single-purpose"}
	if code, out, errOut := grade(t, root, nil, append(args, "--runs", "2")...); code != ExitFail {
		t.Fatalf("two runs: exit %d\n%s%s", code, out, errOut)
	}
	// Enough runs exist: nothing is asked, nothing written.
	before := readState(t, root, codeReview)
	code, out, _ := grade(t, root, nil, append(args, "--runs", "2")...)
	if code != ExitFail || !strings.Contains(out, "UNKNOWN  single-purpose   (runs: pass, fail)   (reused: graded on 2026-12-09 by fake-judge@1)") || !strings.Contains(out, "0 calls, 1 reused") {
		t.Errorf("reuse: exit %d\n%s", code, out)
	}
	if got := runsOf(t, calls, "single-purpose"); got != "1,2" || string(readState(t, root, codeReview)) != string(before) {
		t.Errorf("reuse asked %q or wrote the state", got)
	}
	// Fewer runs asked than present: still reused.
	if code, out, _ := grade(t, root, nil, args...); !strings.Contains(out, "0 calls, 1 reused") {
		t.Errorf("--runs 1 beside two runs: exit %d\n%s", code, out)
	}
	// More runs asked: only the missing run is asked.
	code, out, _ = grade(t, root, nil, append(args, "--runs", "3")...)
	if code != ExitOK || !strings.Contains(out, "pass     single-purpose   (runs: pass, fail, pass)") || !strings.Contains(out, "1 call, 0 reused") {
		t.Errorf("--runs 3: exit %d\n%s", code, out)
	}
	if got := runsOf(t, calls, "single-purpose"); got != "1,2,3" {
		t.Errorf("asked runs %q, want 1,2,3", got)
	}
	// --fresh adds run 4 though three exist.
	code, out, _ = grade(t, root, nil, append(args, "--fresh")...)
	if code != ExitOK || !strings.Contains(out, "(runs: pass, fail, pass, pass)") || !strings.Contains(out, "1 call, 0 reused") {
		t.Errorf("--fresh: exit %d\n%s", code, out)
	}
	if got := storedRunKeys(t, root, "single-purpose"); got != "1,2,3,4" {
		t.Errorf("stored runs %q, want 1,2,3,4", got)
	}
}

// A split stored as unknown is settled by --fresh.
func TestGradeFreshSettlesAStoredUnknown(t *testing.T) {
	root := handbook(t, true)
	calls := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, "byrun", calls, "pass,fail,fail")
	args := []string{codeReview, "--criterion", "single-purpose"}
	grade(t, root, nil, append(args, "--runs", "2")...)
	code, out, _ := grade(t, root, nil, append(args, "--fresh")...)
	if code != ExitFail || !strings.Contains(out, "FAIL     single-purpose   (runs: pass, fail, fail)") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

// A rejected run stores nothing and is not a run: the next --runs asks for
// it again.
func TestGradeRunsRejectedRunIsNotARun(t *testing.T) {
	root := handbook(t, true)
	calls := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, "byrun", calls, "pass,bad")
	args := []string{codeReview, "--criterion", "single-purpose", "--runs", "2"}
	code, out, errOut := grade(t, root, nil, args...)
	if code != ExitUsage || !strings.Contains(errOut, "single-purpose (run 2): judge response rejected") || !strings.Contains(out, "1 rejected") {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	if got := storedRunKeys(t, root, "single-purpose"); got != "1" {
		t.Errorf("stored runs %q, want only run 1", got)
	}
	grade(t, root, nil, args...)
	if got := runsOf(t, calls, "single-purpose"); got != "1,2,2" {
		t.Errorf("asked runs %q: the rejected run 2 should be asked again, and run 1 not", got)
	}
}

// A criterion with an override for the content now is not asked; --fresh asks
// and the override still decides.
func TestGradeSkipsAnOverriddenCriterion(t *testing.T) {
	root := handbook(t, true)
	calls := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, "byrun", calls, "fail")
	if code, out, errOut := grade(t, root, nil, codeReview, "--override", "single-purpose=pass", "--reason", "reviewed"); code != ExitOK {
		t.Fatalf("override: exit %d\n%s%s", code, out, errOut)
	}
	args := []string{codeReview, "--criterion", "single-purpose"}
	code, out, errOut := grade(t, root, nil, args...)
	if code != ExitOK || !strings.Contains(out, "skip     single-purpose   overridden by Platform Team") || !strings.Contains(out, "0 calls, 0 reused, 1 skipped") {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	if got := runsOf(t, calls, "single-purpose"); got != "" {
		t.Errorf("an overridden criterion was asked: %q", got)
	}
	code, out, _ = grade(t, root, nil, append(args, "--dry-run")...)
	if code != ExitOK || !strings.Contains(out, "skip     single-purpose   overridden by Platform Team") || !strings.Contains(out, "would make 0 calls, 0 reused, 1 skipped") {
		t.Errorf("dry run: exit %d\n%s", code, out)
	}
	code, out, _ = grade(t, root, nil, append(args, "--fresh")...)
	if code != ExitOK || !strings.Contains(out, "pass     single-purpose") || !strings.Contains(out, "this run does not change it") {
		t.Errorf("--fresh: exit %d\n%s", code, out)
	}
	if got := runsOf(t, calls, "single-purpose"); got != "1" {
		t.Errorf("--fresh asked %q, want run 1", got)
	}
}

// A dry run says which runs it would ask and makes no call.
func TestGradeRunsDryRun(t *testing.T) {
	root := handbook(t, true)
	calls := filepath.Join(t.TempDir(), "calls")
	withJudge(t, root, nil, "byrun", calls, "pass,fail")
	grade(t, root, nil, codeReview, "--criterion", "single-purpose", "--runs", "2")
	before := readState(t, root, codeReview)
	code, out, errOut := grade(t, root, nil, codeReview, "--dry-run", "--runs", "3")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	golden(t, "grade/runs-dry-run.txt", []byte(out))
	if got := runsOf(t, calls, "single-purpose"); got != "1,2" || string(readState(t, root, codeReview)) != string(before) {
		t.Errorf("a dry run asked %q or wrote the state", got)
	}
}

func TestGradeRunsUsageErrors(t *testing.T) {
	root := handbook(t, true)
	withJudge(t, root, nil, "pass", purposeQuote)
	cases := []struct {
		args []string
		want string
	}{
		{[]string{codeReview, "--runs", "0"}, "--runs 0: want a number from 1 to 5"},
		{[]string{codeReview, "--runs", "6"}, "--runs 6: want a number from 1 to 5"},
		{[]string{codeReview, "--runs", "1", "--fresh"}, "--fresh adds one run; it takes no --runs"},
		{[]string{codeReview, "--override", "single-purpose=pass", "--reason", "r", "--runs", "2"}, "--override takes no --runs or --fresh"},
		{[]string{codeReview, "--override", "single-purpose=pass", "--reason", "r", "--fresh"}, "--override takes no --runs or --fresh"},
	}
	for _, c := range cases {
		code, out, errOut := grade(t, root, nil, c.args...)
		if code != ExitUsage || !strings.Contains(errOut, c.want) || out != "" {
			t.Errorf("%v: exit %d, stdout %q, stderr %q, want %q", c.args, code, out, errOut, c.want)
		}
	}
	noState(t, root, codeReview)
}

// After grade --runs, ci passes its tripwire: the one grade event of the
// criterion covers its runs.
func TestCIPassesWhatGradeRecordedWithRuns(t *testing.T) {
	c := newCIRepo(t)
	withJudge(t, c.root, nil, "pass", testingQuote)
	c.cairn("attest", testing_, "--bar", "structure")
	c.commit()
	c.cairn("grade", testing_, "--runs", "3")
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitOK, "grade-recorded   single-purpose: pass by fake-judge@1 on 2026-12-09 (exec)")
	if strings.Contains(out, bar.RuleGradeUnrecorded) || strings.Contains(out, "[block]") {
		t.Errorf("runs recorded by grade trip the tripwire:\n%s", out)
	}
}
