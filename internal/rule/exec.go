package rule

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/rfizzle/cairn/internal/corpus"
	"github.com/rfizzle/cairn/internal/finding"
)

// The exec protocol.
const (
	ExecRequestSchema  = "cairn.exec.request/1"
	ExecResponseSchema = "cairn.exec.response/1"
	// ExecFailed is the rule of the finding an exec rule makes when its
	// command cannot run or does not answer.
	ExecFailed = "exec-failed"
	// DefaultExecTimeout bounds a command whose rule names no timeout. The
	// design gives none; this is the bound every git call has.
	DefaultExecTimeout = 30 * time.Second
)

// execKeys are the keys an exec rule reads itself; every other key of the
// item goes to the command as a parameter.
var execKeys = []string{"command", "timeout"}

// execRule runs a command the item names: the request on stdin, the response
// on stdout.
//
// Parameters: command (argv, run without a shell; a relative path with a
// slash is read from the repository root), timeout (a Go duration, default
// DefaultExecTimeout); every other key is passed in the request's params.
// The command runs in the repository root with a minimal environment: PATH
// (and SYSTEMROOT on Windows) plus Options.Env. Exit 0 with a response is
// its findings; a non-zero exit, a timeout, or output that is not a response
// is one exec-failed finding at the rule's bar naming the command and the
// first line of stderr.
//
// See docs/architecture.md#rule-types.
type execRule struct {
	base
	argv    []string
	timeout time.Duration
	params  map[string]any
	root    string
	env     []string
}

type execRequest struct {
	Schema string      `json:"schema"`
	Doc    execDoc     `json:"doc"`
	Rule   execReqRule `json:"rule"`
}

type execDoc struct {
	Path string `json:"path"`
	Text string `json:"text"`
}

type execReqRule struct {
	ID     string         `json:"id"`
	Params map[string]any `json:"params"`
}

type execResponse struct {
	Schema   string `json:"schema"`
	Findings []struct {
		Message     string `json:"message"`
		Line        int    `json:"line"`
		Section     string `json:"section"`
		MatchedText string `json:"matched_text"`
		Fix         string `json:"fix"`
	} `json:"findings"`
}

func buildExec(p *params, opts Options) Rule {
	r := &execRule{base: p.base, timeout: DefaultExecTimeout, root: opts.Root, params: map[string]any{}}
	p.allow(execKeys...)
	argv, ok := p.list("command")
	switch {
	case !ok:
		p.fail("command", "is required: the command and its arguments as a list, run without a shell")
	case len(argv) == 0 || contains(argv, ""):
		p.fail("command", "must be a list of non-empty strings")
	}
	if _, isStr := p.it.Fields["command"].(string); isStr {
		p.fail("command", "must be a list, not a string: the command runs without a shell")
	}
	r.argv = argv
	if s, ok := p.str("timeout", false); ok {
		d, err := time.ParseDuration(s)
		if err != nil || d <= 0 {
			p.fail("timeout", "%q is not a positive duration such as \"20s\"", s)
		}
		r.timeout = d
	}
	// The rule's unknown keys are its params. See the exec contract in
	// docs/architecture.md#rule-types.
	for k, v := range p.it.Fields {
		if !p.allowed[k] {
			r.params[k] = v
			p.allow(k)
		}
	}
	r.env = execEnv(opts.Env)
	return r
}

// execEnv is the minimal environment of a command.
func execEnv(extra []string) []string {
	var env []string
	keys := []string{"PATH"}
	if runtime.GOOS == "windows" {
		keys = append(keys, "SYSTEMROOT")
	}
	for _, k := range keys {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	return append(env, extra...)
}

func (r *execRule) Check(ctx context.Context, d *corpus.Document, _ *corpus.Index) []finding.Finding {
	req, err := json.Marshal(execRequest{
		Schema: ExecRequestSchema,
		Doc:    execDoc{Path: d.Path, Text: d.Text},
		Rule:   execReqRule{ID: r.id, Params: r.params},
	})
	if err != nil {
		return []finding.Finding{r.failed(d, fmt.Sprintf("the request could not be written: %v", err))}
	}
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	name := r.argv[0]
	if strings.Contains(name, "/") && !filepath.IsAbs(filepath.FromSlash(name)) {
		name = filepath.Join(r.root, filepath.FromSlash(name))
	}
	cmd := exec.CommandContext(ctx, name, r.argv[1:]...)
	cmd.Dir = r.root
	cmd.Env = r.env
	cmd.Stdin = bytes.NewReader(req)
	cmd.WaitDelay = time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	// Every failure names the first line of stderr, whatever the reason.
	fail := func(reason string) []finding.Finding {
		if line := firstLine(stderr.Bytes()); line != "" {
			reason += ": " + line
		}
		return []finding.Finding{r.failed(d, reason)}
	}
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fail(fmt.Sprintf("timed out after %s", r.timeout))
	case ctx.Err() != nil:
		return fail(ctx.Err().Error())
	case err != nil:
		// The reason names no path: the finding must read the same on
		// every machine.
		reason := err.Error()
		var exit *exec.ExitError
		var perr *fs.PathError
		switch {
		case errors.As(err, &exit):
			reason = exit.String()
		case errors.As(err, &perr):
			reason = perr.Err.Error()
		}
		return fail(reason)
	}
	var resp execResponse
	dec := json.NewDecoder(&stdout)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&resp); err != nil {
		return fail(fmt.Sprintf("its output is not a response: %v", err))
	}
	if resp.Schema != ExecResponseSchema {
		return fail(fmt.Sprintf("its response has schema %q, not %q", resp.Schema, ExecResponseSchema))
	}
	out := make([]finding.Finding, 0, len(resp.Findings))
	for _, f := range resp.Findings {
		text := f.MatchedText
		if text == "" {
			text = f.Message
		}
		fix := f.Fix
		if fix == "" {
			fix = "change the text the command reports"
		}
		g := r.finding(d, f.Section, f.Line, text, f.Message, fix)
		if f.Fix != "" {
			g.Fix = f.Fix
		}
		out = append(out, g)
	}
	return out
}

// failed is the finding of a command that did not answer. Its rule is
// exec-failed and its matched text the rule id, so two exec rules failing on
// one document are two findings. It keeps the rule's bar: a gate whose check
// cannot run must not pass.
func (r *execRule) failed(d *corpus.Document, reason string) finding.Finding {
	b := r.base
	b.message = ""
	b.fix = ""
	return b.findingAs(ExecFailed, d, "", 0, r.id,
		fmt.Sprintf("The %s rule could not run %s: %s.", r.id, r.argv[0], reason),
		fmt.Sprintf("make %s runnable from the repository root, or correct the rule's command", r.argv[0]))
}

func firstLine(b []byte) string {
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		if s := strings.TrimSpace(sc.Text()); s != "" {
			return s
		}
	}
	return ""
}
