// Package execjudge is the exec transport of a judge: it runs the command a
// repository names in [judge.exec], writes one grading request to its stdin
// and reads one response from its stdout. It checks nothing in the response
// but its shape; the caller hands the response to judge.Validate.
//
// The command runs without a shell, from the repository root, with a timeout
// and an environment that holds only what Environ builds: a minimal base and
// the variables the model file names. What it writes is read up to
// MaxResponse bytes; more is a rejection. A failure names the first line of
// the command's stderr, as the exec rule does, and never a value of its
// environment.
//
// Of the module it imports judge only, and only cli imports it: grade is the
// one command that runs a judge.
//
// See docs/architecture.md#the-exec-judge.
package execjudge

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/rfizzle/cairn/internal/judge"
)

// Transport is the name a response carried by this package records.
const Transport = "exec"

// MaxResponse is the most a command may write to stdout, in bytes. A
// response is a few hundred bytes and an answer at most a few thousand; a
// command that writes more is broken or hostile, and is rejected unread.
const MaxResponse = 64 << 10

// maxStderr is how much of stderr is kept: enough for its first line.
const maxStderr = 8 << 10

// maxLine is the longest first line of stderr a failure quotes, in
// characters.
const maxLine = 200

// Config is one judge command, as the model file gives it.
type Config struct {
	// Argv is the program and its arguments. A program with a "/" that is
	// not absolute is read from Dir.
	Argv []string
	// Dir is the repository root: the command runs there.
	Dir string
	// Env is the command's whole environment, NAME=value; see Environ.
	Env []string
	// Timeout bounds one call. It must be positive.
	Timeout time.Duration
}

// Judge runs Config's command once per request. It is a judge.Judge.
type Judge struct {
	c Config
}

// New returns the judge that runs c.
func New(c Config) (*Judge, error) {
	switch {
	case len(c.Argv) == 0 || c.Argv[0] == "":
		return nil, errors.New("execjudge: no command to run")
	case c.Timeout <= 0:
		return nil, errors.New("execjudge: the timeout must be positive")
	}
	c.Argv = append([]string{}, c.Argv...)
	c.Env = append([]string{}, c.Env...)
	return &Judge{c: c}, nil
}

// Environ is the environment a judge command gets: PATH (and SYSTEMROOT on
// Windows), then each of names, each read through getenv. A variable that is
// unset or empty is left out. Nothing else of the process's environment is
// passed.
func Environ(names []string, getenv func(string) string) []string {
	base := []string{"PATH"}
	if runtime.GOOS == "windows" {
		base = append(base, "SYSTEMROOT")
	}
	seen := map[string]bool{}
	var env []string
	for _, k := range append(base, names...) {
		if seen[k] {
			continue
		}
		seen[k] = true
		if v := getenv(k); v != "" {
			env = append(env, k+"="+v)
		}
	}
	return env
}

// Error is a call that returned no response: the command could not run,
// failed, timed out, wrote too much, or wrote something that is not a
// response. Nothing from it may be stored.
type Error struct {
	Program string // the program, as the model file names it
	Reason  string // what went wrong, with the first line of stderr when there is one
}

func (e *Error) Error() string {
	return "the judge command " + e.Program + " " + e.Reason
}

// Grade runs the command once with req on stdin and returns its response,
// with Transport set. Any failure is an *Error, or the context's error when
// ctx is done before the command starts.
func (j *Judge) Grade(ctx context.Context, req judge.Request) (judge.Response, error) {
	if err := ctx.Err(); err != nil {
		return judge.Response{}, err
	}
	in, err := json.Marshal(req)
	if err != nil {
		return judge.Response{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, j.c.Timeout)
	defer cancel()
	name := j.c.Argv[0]
	if strings.Contains(name, "/") && !filepath.IsAbs(filepath.FromSlash(name)) {
		name = filepath.Join(j.c.Dir, filepath.FromSlash(name))
	}
	// exec.Command runs the program itself: no shell reads the arguments.
	cmd := exec.CommandContext(ctx, name, j.c.Argv[1:]...)
	cmd.Dir = j.c.Dir
	// A nil Env would hand the command the whole of this process's
	// environment; an empty one hands it nothing.
	cmd.Env = append([]string{}, j.c.Env...)
	cmd.Stdin = bytes.NewReader(in)
	cmd.WaitDelay = time.Second
	stdout := &capped{max: MaxResponse}
	stderr := &capped{max: maxStderr}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	runErr := cmd.Run()

	fail := func(reason string) (judge.Response, error) {
		if line := firstLine(stderr.buf.Bytes()); line != "" {
			reason += ": " + line
		}
		return judge.Response{}, &Error{Program: j.c.Argv[0], Reason: reason}
	}
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fail(fmt.Sprintf("timed out after %s", j.c.Timeout))
	case ctx.Err() != nil:
		return fail(ctx.Err().Error())
	case runErr != nil:
		// The reason names no path: it reads the same on every machine.
		reason := runErr.Error()
		var exit *exec.ExitError
		var perr *fs.PathError
		switch {
		case errors.As(runErr, &exit):
			reason = "failed: " + exit.String()
		case errors.As(runErr, &perr):
			reason = "could not run: " + perr.Err.Error()
		}
		return fail(reason)
	case stdout.over:
		return fail(fmt.Sprintf("wrote more than %d bytes", MaxResponse))
	}
	resp, err := judge.DecodeResponse(stdout.buf.Bytes())
	if err != nil {
		return fail("did not answer with a response: " + err.Error())
	}
	resp.Transport = Transport
	return resp, nil
}

// capped keeps the first max bytes written to it and notes that more came.
// It never fails a write, so the command is not stopped by a broken pipe
// before its exit is seen.
type capped struct {
	max  int
	buf  bytes.Buffer
	over bool
}

func (c *capped) Write(p []byte) (int, error) {
	if room := c.max - c.buf.Len(); room < len(p) {
		c.over = true
		c.buf.Write(p[:max(room, 0)])
		return len(p), nil
	}
	c.buf.Write(p)
	return len(p), nil
}

// firstLine is the first line of b that is not blank, trimmed, cut at
// maxLine characters and with control characters replaced, so it reads as
// one line and cannot drive a terminal.
func firstLine(b []byte) string {
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 0, 4096), maxStderr)
	for sc.Scan() {
		s := strings.TrimSpace(sc.Text())
		if s == "" {
			continue
		}
		s = strings.Map(func(r rune) rune {
			if r == utf8.RuneError || unicode.IsControl(r) {
				return '?'
			}
			return r
		}, s)
		if r := []rune(s); len(r) > maxLine {
			s = string(r[:maxLine]) + "…"
		}
		return s
	}
	return ""
}
