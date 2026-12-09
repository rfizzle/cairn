package cli

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rfizzle/cairn/internal/judge"
	"github.com/rfizzle/cairn/internal/state"
)

// parallelLimit is judge.exec.parallel in the parallel copy of these tests.
const parallelLimit = 4

// traceCall is the trace mode of the helper judge: it appends
// "start<TAB>call" to the file named, then waits, and appends "end<TAB>call".
// The first call of a shared prefix waits a moment, so a call of its prefix
// started too early shows in the file; any other waits until the file shows
// two calls running at once (or five seconds pass, so a run that never
// overlaps fails the test rather than hangs). call is the shared prefix as a
// short hash, the document, the criterion and the run, tab-separated. One
// short write with O_APPEND is one line, whichever process wrote it.
func traceCall(file string, req judge.Request) {
	sum := sha256.Sum256([]byte(req.SharedPrefix))
	call := fmt.Sprintf("%x\t%s\t%s\t%d", sum[:4], req.Doc.Path, req.Criterion.ID, req.Run)
	appendTrace(file, "start\t"+call)
	if firstOfPrefix(readTrace(file), call) {
		time.Sleep(100 * time.Millisecond)
		appendTrace(file, "end\t"+call)
		return
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline) && mostRunning(readTrace(file)) < 2; {
		time.Sleep(5 * time.Millisecond)
	}
	appendTrace(file, "end\t"+call)
}

func appendTrace(file, line string) {
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		os.Exit(7)
	}
	defer f.Close()
	if _, err := f.WriteString(line + "\n"); err != nil {
		os.Exit(7)
	}
}

// readTrace is the lines of the trace file, none when there is no file.
func readTrace(file string) []string {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// traceMark is one line of a trace: a start or an end, and the call.
func traceMark(line string) (start bool, prefix, doc, call string) {
	what, call, _ := strings.Cut(line, "\t")
	fields := strings.Split(call, "\t")
	if len(fields) < 2 {
		return what == "start", "", "", call
	}
	return what == "start", fields[0], fields[1], call
}

// firstOfPrefix says whether call is the first call of its prefix to start in
// lines.
func firstOfPrefix(lines []string, call string) bool {
	_, prefix, _, _ := traceMark("start\t" + call)
	for _, l := range lines {
		if start, p, _, c := traceMark(l); start && p == prefix {
			return c == call
		}
	}
	return false
}

// mostRunning is the most calls running at once in lines.
func mostRunning(lines []string) int {
	n, most := 0, 0
	for _, l := range lines {
		if start, _, _, _ := traceMark(l); start {
			n++
		} else {
			n--
		}
		most = max(most, n)
	}
	return most
}

// checkTrace checks the order of the calls a parallel run of grade made: the
// first call of each document ran alone, the first call of each shared
// prefix ended before any other with that prefix began, at most limit ran at
// once, and more than one did. It returns the number of calls.
func checkTrace(t *testing.T, lines []string, limit int) int {
	t.Helper()
	return checkCalls(t, lines, limit, true)
}

// checkCalls is checkTrace; with perDoc false only the very first call must
// have run alone, as for calibrate, whose cases need not name a document.
func checkCalls(t *testing.T, lines []string, limit int, perDoc bool) int {
	t.Helper()
	if len(lines) < 2 {
		t.Fatalf("trace %q: want two calls or more", lines)
	}
	if _, _, _, call := traceMark(lines[0]); lines[1] != "end\t"+call {
		t.Errorf("the first call did not run alone:\n%s", strings.Join(lines, "\n"))
	}
	seenDoc := map[string]bool{}
	first := map[string]string{} // the first call of each prefix
	primed := map[string]bool{}  // its first call has ended
	calls := 0
	for i, l := range lines {
		start, prefix, doc, call := traceMark(l)
		if !start {
			primed[prefix] = primed[prefix] || first[prefix] == call
			continue
		}
		calls++
		if perDoc && !seenDoc[doc] {
			seenDoc[doc] = true
			if i+1 >= len(lines) || lines[i+1] != "end\t"+call {
				t.Errorf("the first call of %s did not run alone:\n%s", doc, strings.Join(lines, "\n"))
			}
		}
		switch {
		case first[prefix] == "":
			first[prefix] = call
		case !primed[prefix]:
			t.Errorf("%q began before the first call of its prefix, %q, ended:\n%s", call, first[prefix], strings.Join(lines, "\n"))
		}
	}
	if most := mostRunning(lines); most > limit || most < 2 {
		t.Errorf("at most %d calls ran at once, want 2 to %d:\n%s", most, limit, strings.Join(lines, "\n"))
	}
	return calls
}

// parallelRoots are two copies of the handbook made alike: seq grades with
// judge.exec.parallel = 1, par with parallelLimit, tracing its calls to
// trace.
type parallelRoots struct {
	seq, par, trace string
}

func newParallelRoots(t *testing.T) parallelRoots {
	t.Helper()
	return parallelRoots{seq: handbook(t, true), par: handbook(t, true), trace: filepath.Join(t.TempDir(), "trace")}
}

// both runs f on each copy.
func (r parallelRoots) both(f func(root string)) {
	f(r.seq)
	f(r.par)
}

// judge sets the helper judge of both copies to mode, in place of the one
// set before; the parallel copy traces its calls.
func (r parallelRoots) judge(t *testing.T, mode ...string) {
	t.Helper()
	setJudge(t, r.seq, 1, mode...)
	setJudge(t, r.par, parallelLimit, append([]string{"trace", r.trace}, mode...)...)
}

// setJudge sets the [judge.exec] table of root's model to the helper in
// mode, with judge.exec.parallel set to n.
func setJudge(t *testing.T, root string, n int, mode ...string) {
	t.Helper()
	b := readFile(t, filepath.Join(root, ".cairn", "cairn.toml"))
	if i := strings.Index(b, "\n[judge.exec]\n"); i >= 0 {
		if err := write(root, ".cairn/cairn.toml", b[:i+1]); err != nil {
			t.Fatal(err)
		}
	}
	withJudge(t, root, nil, mode...)
	b = readFile(t, filepath.Join(root, ".cairn", "cairn.toml"))
	if err := write(root, ".cairn/cairn.toml", b+fmt.Sprintf("parallel = %d\n", n)); err != nil {
		t.Fatal(err)
	}
}

// grade runs grade with args in both copies and fails unless the exit code,
// stdout, stderr and the state of each document in docs are the same. It
// returns the parallel run's exit code, stdout and stderr and the lines of
// its trace.
func (r parallelRoots) grade(t *testing.T, docs []string, args ...string) (code int, out, errOut string, trace []string) {
	t.Helper()
	if err := os.Remove(r.trace); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	seqCode, seqOut, seqErr := grade(t, r.seq, nil, args...)
	code, out, errOut = grade(t, r.par, nil, args...)
	if code != seqCode || out != seqOut || errOut != seqErr {
		t.Errorf("the parallel run differs from the sequential one:\nexit %d, want %d\n%s%s\nwant\n%s%s", code, seqCode, out, errOut, seqOut, seqErr)
	}
	for _, d := range docs {
		if got, want := stateText(t, r.par, d), stateText(t, r.seq, d); got != want {
			t.Errorf("%s: the parallel run stored\n%s\nwant\n%s", d, got, want)
		}
	}
	return code, out, errOut, readTrace(r.trace)
}

// stateText is the state file of doc in root, "" when there is none.
func stateText(t *testing.T, root, doc string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(state.File(doc))))
	if errors.Is(err, os.ErrNotExist) {
		return ""
	} else if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// With parallel 4, the first call of each document runs alone, the first of
// each shared prefix (the whole document, a section) ends before the rest of
// that prefix start, at most four run at once and more than one does; the
// output, the stored runs, the history and the run numbers are those of a
// sequential run. Runs of one criterion run in parallel after the first call,
// and the majority is the same.
func TestGradeParallelPrimesEachPrefixThenFansOut(t *testing.T) {
	r := newParallelRoots(t)
	r.both(func(root string) { withSectionCriteria(t, root) })
	r.judge(t, "byrun", filepath.Join(t.TempDir(), "calls"), "pass,fail")
	code, out, errOut, trace := r.grade(t, []string{codeReview, testing_}, codeReview, testing_, "--runs", "2",
		"--criterion", "single-purpose", "--criterion", "reusable", "--criterion", "requirement-parameters")
	if code == ExitUsage {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	if !strings.Contains(out, "UNKNOWN  single-purpose   (runs: pass, fail)") {
		t.Errorf("no split of two runs:\n%s", out)
	}
	// Two whole-document criteria and one section criterion of each
	// document, two runs each.
	if n := checkTrace(t, trace, parallelLimit); n != 12 {
		t.Errorf("%d calls, want 12", n)
	}
}

// A rejected response, a command that times out and one that exits non-zero
// are each reported as in a sequential run, stop no other call, and leave the
// other verdicts stored.
func TestGradeParallelReportsFailedCallsAsASequentialRun(t *testing.T) {
	r := newParallelRoots(t)
	r.judge(t, "reject-one")
	code, out, errOut, trace := r.grade(t, []string{codeReview}, codeReview)
	if code != ExitUsage || !strings.Contains(out, "REJECTED value-derivation") || !strings.Contains(errOut, "value-derivation: judge response rejected") {
		t.Errorf("rejected: exit %d\n%s%s", code, out, errOut)
	}
	checkTrace(t, trace, parallelLimit)

	r = newParallelRoots(t)
	r.judge(t, "broken")
	// The timeout is long enough for a call of the race-built helper under
	// load, so only value-derivation, which sleeps a minute, reaches it.
	r.both(func(root string) {
		b := readFile(t, filepath.Join(root, ".cairn", "cairn.toml"))
		if err := write(root, ".cairn/cairn.toml", strings.Replace(b, `timeout = "30s"`, `timeout = "10s"`, 1)); err != nil {
			t.Fatal(err)
		}
	})
	code, out, errOut, trace = r.grade(t, []string{codeReview}, codeReview)
	if code != ExitUsage || !strings.Contains(errOut, "value-derivation: the judge command") || !strings.Contains(errOut, "timed out after 10s") ||
		!strings.Contains(errOut, "this criterion fails on purpose") || !strings.Contains(out, "2 pass, 0 fail, 0 unknown; 4 calls, 0 reused, 2 rejected") {
		t.Errorf("broken: exit %d\n%s%s", code, out, errOut)
	}
	if n := checkTrace(t, trace, parallelLimit); n != 4 {
		t.Errorf("%d calls, want 4", n)
	}
}

// --fresh and --redo keep their meaning: --fresh adds one run to each
// criterion, and --redo replaces the runs of a criterion whole or not at all.
func TestGradeParallelFreshAndRedo(t *testing.T) {
	r := newParallelRoots(t)
	calls := filepath.Join(t.TempDir(), "calls")
	r.judge(t, "byrun", calls, "pass")
	r.both(func(root string) {
		if code, out, errOut := grade(t, root, nil, codeReview); code != ExitOK {
			t.Fatalf("exit %d\n%s%s", code, out, errOut)
		}
	})
	r.judge(t, "byrun", calls, "pass,fail")
	code, out, errOut, trace := r.grade(t, []string{codeReview}, codeReview, "--fresh")
	if code != ExitFail || strings.Count(out, "(runs: pass, fail)") != 4 {
		t.Errorf("--fresh: exit %d\n%s%s", code, out, errOut)
	}
	if n := checkTrace(t, trace, parallelLimit); n != 4 {
		t.Errorf("--fresh: %d calls, want 4", n)
	}

	// value-derivation is rejected, so its stored runs stand; reusable's
	// are replaced.
	r.judge(t, "reject-one")
	code, out, errOut, trace = r.grade(t, []string{codeReview}, codeReview, "--redo", "--criterion", "value-derivation", "--criterion", "reusable", "--runs", "2", "--reason", "settle")
	if code != ExitUsage || !strings.Contains(out, "replacing 4 stored runs of 2 criteria") {
		t.Errorf("--redo: exit %d\n%s%s", code, out, errOut)
	}
	if got := storedRunKeys(t, r.par, "value-derivation"); got != "1,2" {
		t.Errorf("value-derivation runs %q, want the stored 1,2", got)
	}
	if got := storedRunKeys(t, r.par, "reusable"); got != "3,4" {
		t.Errorf("reusable runs %q, want the new 3,4", got)
	}
	if n := checkTrace(t, trace, parallelLimit); n != 4 {
		t.Errorf("--redo: %d calls, want 4", n)
	}
}

// --budget is checked before each call is sent: once the cost reported
// reaches it nothing more is sent, the calls already running finish and are
// stored and counted, and the criteria never sent print as not asked.
func TestGradeParallelBudget(t *testing.T) {
	root := handbook(t, true)
	trace := filepath.Join(t.TempDir(), "trace")
	setJudge(t, root, parallelLimit, "trace", trace, "pass", purposeQuote)
	code, out, errOut := grade(t, root, nil, codeReview, "--runs", "3", "--budget", "0.005")
	if code != ExitFail || errOut != "" {
		t.Fatalf("exit %d, want %d\n%s%s", code, ExitFail, out, errOut)
	}
	// The first call alone spends 0.0025; four more go out at once, and the
	// first of them to return reaches 0.005, so the other three finish and
	// nothing more is sent: runs 1 to 3 of single-purpose and 1 and 2 of
	// reusable.
	if n := checkTrace(t, readTrace(trace), parallelLimit); n != 5 {
		t.Errorf("%d calls, want 5", n)
	}
	for _, want := range []string{
		"not asked value-derivation   budget reached", "not asked prescriptive-precision   budget reached",
		"1 run not asked: budget reached", "5 calls, 0 reused", "$0.0125; stopped at the budget of 0.005",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if got := storedRunKeys(t, root, "single-purpose") + " " + storedRunKeys(t, root, "reusable"); got != "1,2,3 1,2" {
		t.Errorf("stored runs %q, want 1,2,3 1,2", got)
	}
}

// A judge that reports no cost stops a run under --budget after its first
// response, as a sequential run does.
func TestGradeParallelBudgetNeedsACost(t *testing.T) {
	r := newParallelRoots(t)
	r.judge(t, "nocost", purposeQuote)
	code, out, errOut, trace := r.grade(t, []string{codeReview}, codeReview, "--budget", "5", "--runs", "2")
	if code != ExitUsage || !strings.Contains(errOut, "the judge reports no cost, so --budget cannot be kept") || strings.Count(out, "not asked ") != 3 {
		t.Errorf("exit %d\n%s%s", code, out, errOut)
	}
	if len(trace) != 2 {
		t.Errorf("trace %q, want one call", trace)
	}
}

// calibrate sends its cases through the same pool and reports as a
// sequential run does.
func TestCalibrateParallel(t *testing.T) {
	r := newParallelRoots(t)
	r.judge(t, append([]string{"text", filepath.Join(t.TempDir(), "calls")}, append(anchorRules, exampleRules...)...)...)
	var outs, errs [2]string
	var codes [2]int
	for i, root := range []string{r.seq, r.par} {
		codes[i], outs[i], errs[i] = run(t, root, "calibrate", "standard", "--criterion", "single-purpose", "--runs", "2")
	}
	if codes[0] != codes[1] || outs[0] != outs[1] || errs[0] != errs[1] {
		t.Errorf("the parallel run differs:\nexit %d, want %d\n%s%s\nwant\n%s%s", codes[1], codes[0], outs[1], errs[1], outs[0], errs[0])
	}
	if n := checkCalls(t, readTrace(r.trace), parallelLimit, false); n < 2*3 {
		t.Errorf("%d calls, want two for each of at least 3 cases", n)
	}
}

// fakeCalls is a judge for askAll: it answers the request whose run is 1 at
// once, and holds every other until ctx is done, counting the calls running.
type fakeCalls struct {
	mu      sync.Mutex
	running int
	most    int
	started chan struct{}
}

func (f *fakeCalls) Grade(ctx context.Context, req judge.Request) (judge.Response, error) {
	if err := ctx.Err(); err != nil {
		return judge.Response{}, err
	}
	if req.Run == 1 {
		return judge.Response{}, nil
	}
	f.mu.Lock()
	f.running++
	f.most = max(f.most, f.running)
	f.mu.Unlock()
	f.started <- struct{}{}
	<-ctx.Done()
	f.mu.Lock()
	f.running--
	f.mu.Unlock()
	return judge.Response{}, ctx.Err()
}

// requests are n requests of one shared prefix, runs 1 to n.
func requests(n int) []judge.Request {
	var reqs []judge.Request
	for i := 1; i <= n; i++ {
		reqs = append(reqs, judge.Request{SharedPrefix: "the document", Run: i})
	}
	return reqs
}

// A cancelled context ends the calls running; every request left is still
// handed to the judge, which answers it with the context's error, as when
// the requests are sent one by one; the answers come back in request order.
func TestAskAllCancelled(t *testing.T) {
	f := &fakeCalls{started: make(chan struct{}, 8)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan []answer)
	go func() { result <- askAll(ctx, f, requests(8), parallelLimit, nil, nil) }()
	for range parallelLimit {
		<-f.started
	}
	cancel()
	answers := <-result
	if answers[0].err != nil || !answers[0].asked {
		t.Errorf("the first call: %+v", answers[0])
	}
	for i, a := range answers[1:] {
		if !a.asked || !errors.Is(a.err, context.Canceled) {
			t.Errorf("request %d: %+v, want asked and cancelled", i+2, a)
		}
	}
	if f.most != parallelLimit {
		t.Errorf("%d calls ran at once, want %d", f.most, parallelLimit)
	}
}

// Once more says false nothing more is sent; the calls running finish, done
// is told of each, and the rest are not asked.
func TestAskAllStopsWhenMoreSaysSo(t *testing.T) {
	answered := 0
	j := judgeFunc(func(context.Context, judge.Request) (judge.Response, error) { return judge.Response{}, nil })
	answers := askAll(context.Background(), j, requests(9), 3, func() bool { return answered < 2 }, func(judge.Response) { answered++ })
	asked := 0
	for i, a := range answers {
		if a.asked {
			asked++
			if i >= 4 {
				t.Errorf("request %d was asked after the stop", i+1)
			}
		}
	}
	// The first call alone, then three at once; the first of them to return
	// makes two, so the other two finish and nothing more is sent.
	if asked != 4 || answered != 4 {
		t.Errorf("%d asked, %d answered, want 4 and 4", asked, answered)
	}
}

// The first request runs alone; the first of another prefix holds back the
// rest of that prefix, not the calls of other prefixes; and no more than the
// limit run at once. The first request of prefix B is held until the calls of
// A have returned, so a call of B started before it returned is seen.
func TestAskAllPrimesEachPrefix(t *testing.T) {
	reqs := []judge.Request{
		{SharedPrefix: "A", Run: 1}, {SharedPrefix: "A", Run: 2}, {SharedPrefix: "A", Run: 3},
		{SharedPrefix: "B", Run: 1}, {SharedPrefix: "B", Run: 2}, {SharedPrefix: "B", Run: 3},
	}
	var (
		mu       sync.Mutex
		returned = map[string]bool{}
		running  int
		most     int
		bad      []string
	)
	aDone := make(chan struct{}, 2)
	release := make(chan struct{})
	// A2, A3 and B1 meet before any goes on, so three run at once; a pool
	// that never sends them together fails the count after five seconds.
	var met sync.WaitGroup
	met.Add(3)
	allMet := make(chan struct{})
	go func() { met.Wait(); close(allMet) }()
	meet := func() {
		met.Done()
		select {
		case <-allMet:
		case <-time.After(5 * time.Second):
		}
	}
	j := judgeFunc(func(_ context.Context, req judge.Request) (judge.Response, error) {
		name := fmt.Sprintf("%s%d", req.SharedPrefix, req.Run)
		mu.Lock()
		running++
		most = max(most, running)
		if first := req.SharedPrefix + "1"; req.Run > 1 && !returned[first] {
			bad = append(bad, name+" started before "+first+" returned")
		}
		if name != "A1" && !returned["A1"] {
			bad = append(bad, name+" started before A1 returned")
		}
		mu.Unlock()
		switch name {
		case "A2", "A3":
			defer func() { aDone <- struct{}{} }()
			meet()
		case "B1":
			meet()
			<-release
		}
		mu.Lock()
		running--
		returned[name] = true
		mu.Unlock()
		return judge.Response{}, nil
	})
	go func() {
		<-aDone
		<-aDone
		// A pool that sent B2 into a slot A freed has sent it by now.
		time.Sleep(50 * time.Millisecond)
		close(release)
	}()
	answers := askAll(context.Background(), j, reqs, 3, nil, nil)
	for i, a := range answers {
		if !a.asked || a.err != nil {
			t.Errorf("request %d: %+v", i, a)
		}
	}
	if len(bad) > 0 || most != 3 {
		t.Errorf("most running %d, want 3; %v", most, bad)
	}
}

// judgeFunc is a function as a judge.
type judgeFunc func(context.Context, judge.Request) (judge.Response, error)

func (f judgeFunc) Grade(ctx context.Context, req judge.Request) (judge.Response, error) {
	return f(ctx, req)
}
