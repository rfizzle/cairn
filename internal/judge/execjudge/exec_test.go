package execjudge_test

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/rfizzle/cairn/internal/judge"
	"github.com/rfizzle/cairn/internal/judge/execjudge"
	"github.com/rfizzle/cairn/internal/judge/judgetest"
)

// The variables the environment tests set: one listed in the model file, one
// not. Their values must reach no output.
const (
	listedVar     = "CAIRN_JUDGE_LISTED"
	unlistedVar   = "CAIRN_JUDGE_UNLISTED"
	listedValue   = "listed-secret-value-7f3a"
	unlistedValue = "unlisted-secret-value-91c2"
)

// TestHelperProcess is the judge command in these tests: the test binary
// itself, told what to do by the argument after "--". It is not a test: run
// without that argument it returns at once.
func TestHelperProcess(t *testing.T) {
	args := flag.Args()
	if len(args) == 0 {
		return
	}
	var req judge.Request
	if err := json.NewDecoder(os.Stdin).Decode(&req); err != nil {
		fmt.Fprintln(os.Stderr, "bad request:", err)
		os.Exit(4)
	}
	answer := judge.Answer{Quote: "", Reason: "Nothing settles it.", Verdict: judge.Unknown}
	switch args[0] {
	case "answer": // a well-formed unknown that echoes the request
	case "env": // names the variables it sees; never their values
		var names []string
		for _, kv := range os.Environ() {
			name, _, _ := strings.Cut(kv, "=")
			names = append(names, name)
		}
		sort.Strings(names)
		answer.Reason = strings.Join(names, " ")
	case "fail":
		fmt.Fprintln(os.Stderr, "")
		fmt.Fprintln(os.Stderr, "model tool not found\x1b[2J")
		os.Exit(3)
	case "garbage":
		fmt.Println("not json")
		os.Exit(0)
	case "flood": // a valid response padded far past the cap
		fmt.Print(strings.Repeat(" ", execjudge.MaxResponse))
	case "sleep":
		time.Sleep(10 * time.Second)
	case "args": // reports its arguments, as the program received them
		answer.Reason = strings.Join(args[1:], "|")
	}
	b, _ := json.Marshal(answer)
	out, _ := json.Marshal(map[string]any{
		"schema": judge.ResponseSchema, "criterion": req.Criterion.ID, "content_hash": req.Doc.ContentHash,
		"judge": map[string]string{"name": "helper-judge", "version": "1"}, "answer": string(b),
		"usage": map[string]any{"prompt_tokens": len(req.Prompt), "completion_tokens": 7, "cost_usd": "0.001"},
	})
	if _, err := os.Stdout.Write(out); err != nil {
		os.Exit(5)
	}
	os.Exit(0)
}

// helper is a judge that runs TestHelperProcess in mode, with env as its
// whole environment.
func helper(t *testing.T, mode string, env []string, extra ...string) *execjudge.Judge {
	t.Helper()
	argv := append([]string{os.Args[0], "-test.run=^TestHelperProcess$", "--", mode}, extra...)
	j, err := execjudge.New(execjudge.Config{Argv: argv, Dir: t.TempDir(), Env: env, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func request(t *testing.T) judge.Request {
	t.Helper()
	req, err := judge.NewRequest(judge.Doc{Path: "Standards/One.md", ContentHash: "sha256:" + strings.Repeat("1", 64)},
		"# One\n\nEvery change is reviewed by one person.\n",
		judge.Criterion{ID: "reviewed", ItemHash: "sha256:" + strings.Repeat("2", 64), Question: "Is every change reviewed?", Evidence: "Quote it.", PassAnchor: "p", FailAnchor: "f"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	return req
}

func TestConformance(t *testing.T) {
	judgetest.TestJudge(t, helper(t, "answer", nil))
}

func TestGradeNamesTheTransportAndUsage(t *testing.T) {
	req := request(t)
	resp, err := helper(t, "answer", nil).Grade(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	r, err := judge.Validate(req, resp, "helper-judge@1")
	if err != nil {
		t.Fatal(err)
	}
	if r.Transport != execjudge.Transport || r.Usage.CompletionTokens != 7 || r.Usage.CostUSD != "0.001" || r.Judge != "helper-judge@1" {
		t.Errorf("result = %+v", r)
	}
}

// The command sees PATH and the variables listed, nothing else of the
// process; a value is never part of what Grade returns.
func TestEnvironHoldsOnlyTheBaseAndTheNamesListed(t *testing.T) {
	values := map[string]string{"PATH": "/usr/bin", listedVar: listedValue, unlistedVar: unlistedValue, "HOME": "/home/someone"}
	getenv := func(k string) string { return values[k] }
	env := execjudge.Environ([]string{listedVar, "UNSET_VAR"}, getenv)
	want := []string{"PATH=/usr/bin", listedVar + "=" + listedValue}
	if runtime.GOOS == "windows" {
		t.Skip("the base holds SYSTEMROOT on Windows")
	}
	if strings.Join(env, "\n") != strings.Join(want, "\n") {
		t.Fatalf("Environ = %q, want %q", env, want)
	}

	resp, err := helper(t, "env", env).Grade(context.Background(), request(t))
	if err != nil {
		t.Fatal(err)
	}
	a, err := judge.ParseAnswer(resp.Answer)
	if err != nil {
		t.Fatal(err)
	}
	seen := strings.Fields(a.Reason)
	if !contains(seen, listedVar) || contains(seen, unlistedVar) || contains(seen, "HOME") {
		t.Errorf("the command saw %v: want %s and not %s or HOME", seen, listedVar, unlistedVar)
	}
	b, _ := json.Marshal(resp)
	for _, v := range []string{listedValue, unlistedValue} {
		if strings.Contains(string(b), v) {
			t.Errorf("a value reached the response: %s", b)
		}
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// Every way a call can fail is an *Error naming the program and the first
// line of stderr, escaped; none returns a response.
func TestGradeRejects(t *testing.T) {
	cases := []struct {
		mode string
		want []string
	}{
		{"fail", []string{"failed: exit status 3", "model tool not found?[2J"}},
		{"garbage", []string{"did not answer with a response", "not a JSON object"}},
		{"flood", []string{fmt.Sprintf("wrote more than %d bytes", execjudge.MaxResponse)}},
	}
	for _, c := range cases {
		t.Run(c.mode, func(t *testing.T) {
			env := []string{listedVar + "=" + listedValue}
			resp, err := helper(t, c.mode, env).Grade(context.Background(), request(t))
			var e *execjudge.Error
			if !errors.As(err, &e) {
				t.Fatalf("err = %v, response %+v", err, resp)
			}
			if resp != (judge.Response{}) {
				t.Errorf("a rejected call returned %+v", resp)
			}
			for _, w := range c.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q lacks %q", err, w)
				}
			}
			if strings.ContainsAny(err.Error(), "\x1b\n") || strings.Contains(err.Error(), listedValue) {
				t.Errorf("error %q holds a control character or a value", err)
			}
		})
	}
}

func TestGradeTimesOut(t *testing.T) {
	argv := []string{os.Args[0], "-test.run=^TestHelperProcess$", "--", "sleep"}
	j, err := execjudge.New(execjudge.Config{Argv: argv, Dir: t.TempDir(), Timeout: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_, err = j.Grade(context.Background(), request(t))
	if err == nil || !strings.Contains(err.Error(), "timed out after 200ms") {
		t.Errorf("err = %v", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("the call took %s", d)
	}
}

// The arguments reach the program as they are written: no shell splits,
// expands or runs them.
func TestGradeRunsNoShell(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "shell-ran")
	odd := []string{"a b", "$(touch " + marker + ")", "; touch " + marker, "*"}
	resp, err := helper(t, "args", nil, odd...).Grade(context.Background(), request(t))
	if err != nil {
		t.Fatal(err)
	}
	a, err := judge.ParseAnswer(resp.Answer)
	if err != nil {
		t.Fatal(err)
	}
	if a.Reason != strings.Join(odd, "|") {
		t.Errorf("the program received %q, want %q", a.Reason, strings.Join(odd, "|"))
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Errorf("a shell ran the arguments (stat: %v)", err)
	}
}

// A relative program with a slash is read from the repository root, not the
// working directory of the process.
func TestGradeReadsARelativeProgramFromTheRoot(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a symbolic link needs privileges on Windows")
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(os.Args[0], filepath.Join(root, "scripts", "judge")); err != nil {
		t.Fatal(err)
	}
	j, err := execjudge.New(execjudge.Config{Argv: []string{"./scripts/judge", "-test.run=^TestHelperProcess$", "--", "answer"}, Dir: root, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := j.Grade(context.Background(), request(t)); err != nil {
		t.Error(err)
	}
}

func TestGradeOfAMissingProgram(t *testing.T) {
	j, err := execjudge.New(execjudge.Config{Argv: []string{"./no-such-judge"}, Dir: t.TempDir(), Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	_, err = j.Grade(context.Background(), request(t))
	if err == nil || !strings.Contains(err.Error(), "the judge command ./no-such-judge could not run") || strings.Contains(err.Error(), os.TempDir()) {
		t.Errorf("err = %v", err)
	}
}

func TestNewRefusesAnEmptyCommandOrTimeout(t *testing.T) {
	for _, c := range []execjudge.Config{{Timeout: time.Second}, {Argv: []string{""}, Timeout: time.Second}, {Argv: []string{"j"}}} {
		if _, err := execjudge.New(c); err == nil {
			t.Errorf("New(%+v) = nil error", c)
		}
	}
}
