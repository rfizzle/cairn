package gitx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"
)

// callTimeout bounds every git call.
const callTimeout = 30 * time.Second

// Exec answers Git by running the git binary. The zero value is ready to use.
type Exec struct {
	// Env is appended to the environment of every call, after the
	// environment of this process, so a test can isolate git from the
	// machine's configuration.
	Env []string
}

var _ Git = Exec{}

// inherited variables that would point git at a different repository than the
// root argument names.
var scrubbed = map[string]bool{
	"GIT_DIR":              true,
	"GIT_WORK_TREE":        true,
	"GIT_INDEX_FILE":       true,
	"GIT_OBJECT_DIRECTORY": true,
	"GIT_COMMON_DIR":       true,
}

// env builds the environment of a call: no fsmonitor hook, English messages,
// no prompts and no optional index writes.
func (e Exec) env() []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if !scrubbed[name] {
			env = append(env, kv)
		}
	}
	env = append(env,
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=core.fsmonitor",
		"GIT_CONFIG_VALUE_0=",
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_TERMINAL_PROMPT=0",
		"LC_ALL=C",
	)
	return append(env, e.Env...)
}

// run starts git in dir and returns what it wrote and how it exited. A
// non-zero exit is a result, not an error; err is for a failure to run at all
// and for a context that ended.
func (e Exec) run(ctx context.Context, dir string, stdin []byte, args ...string) (stdout []byte, stderr string, code int, err error) {
	if err := ctx.Err(); err != nil {
		return nil, "", -1, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = e.env()
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	runErr := cmd.Run()
	if err := ctx.Err(); err != nil {
		return nil, "", -1, err
	}
	var exit *exec.ExitError
	if errors.As(runErr, &exit) {
		return out.Bytes(), errBuf.String(), exit.ExitCode(), nil
	}
	if runErr != nil {
		return nil, "", -1, fmt.Errorf("git %s: %w", args[0], runErr)
	}
	return out.Bytes(), errBuf.String(), 0, nil
}

// output runs git and treats any non-zero exit as an error.
func (e Exec) output(ctx context.Context, dir string, stdin []byte, args ...string) ([]byte, error) {
	out, errText, code, err := e.run(ctx, dir, stdin, args...)
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, gitError(args[0], errText)
	}
	return out, nil
}

// gitError turns git's message into an error, wrapping the sentinel it
// matches. The environment sets LC_ALL=C, so the English text is stable.
func gitError(sub, text string) error {
	text = strings.TrimSpace(text)
	lower := strings.ToLower(text)
	var sentinel error
	switch {
	case strings.Contains(lower, "not a git repository"):
		sentinel = ErrNotRepo
	case strings.Contains(lower, "does not exist in"),
		strings.Contains(lower, "exists on disk, but not in"):
		sentinel = ErrNotFound
	case strings.Contains(lower, "not a valid object name"),
		strings.Contains(lower, "unknown revision"),
		strings.Contains(lower, "bad revision"),
		strings.Contains(lower, "invalid object name"),
		strings.Contains(lower, "bad object"),
		strings.Contains(lower, "not a valid commit"):
		sentinel = ErrUnknownRef
	}
	if sentinel != nil {
		return fmt.Errorf("git %s: %w: %s", sub, sentinel, text)
	}
	return fmt.Errorf("git %s: %s", sub, text)
}

// checkRef rejects a ref git would read as an option.
func checkRef(ref string) error {
	if ref == "" || strings.HasPrefix(ref, "-") {
		return fmt.Errorf("%w: %q", ErrUnknownRef, ref)
	}
	return nil
}

// splitNUL splits NUL-terminated output, dropping the empty tail.
func splitNUL(b []byte) []string {
	if len(b) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(b), "\x00"), "\x00")
}

func (e Exec) TopLevel(ctx context.Context, dir string) (string, error) {
	out, err := e.output(ctx, dir, nil, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(string(out), "\n"), nil
}

func (e Exec) Tracked(ctx context.Context, root string) ([]string, error) {
	out, err := e.output(ctx, root, nil, "ls-files", "-z")
	if err != nil {
		return nil, err
	}
	return splitNUL(out), nil
}

func (e Exec) Ignored(ctx context.Context, root string, paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, ctx.Err()
	}
	stdin := []byte(strings.Join(paths, "\x00") + "\x00")
	out, errText, code, err := e.run(ctx, root, stdin, "check-ignore", "-z", "--stdin")
	if err != nil {
		return nil, err
	}
	switch code {
	case 0:
		return splitNUL(out), nil
	case 1: // none of the paths is ignored
		return nil, nil
	}
	return nil, gitError("check-ignore", errText)
}

func (e Exec) MergeBase(ctx context.Context, root, a, b string) (string, error) {
	for _, ref := range []string{a, b} {
		if err := checkRef(ref); err != nil {
			return "", err
		}
	}
	out, errText, code, err := e.run(ctx, root, nil, "merge-base", a, b)
	if err != nil {
		return "", err
	}
	switch code {
	case 0:
		return strings.TrimSpace(string(out)), nil
	case 1: // no common ancestor in the history this clone has
		return "", fmt.Errorf("git merge-base: %w: no common ancestor of %s and %s", ErrUnknownRef, a, b)
	}
	return "", gitError("merge-base", errText)
}

func (e Exec) Changed(ctx context.Context, root, base string) ([]Change, error) {
	if err := checkRef(base); err != nil {
		return nil, err
	}
	out, err := e.output(ctx, root, nil, "diff", "--name-status", "-M50%", "-z",
		"--no-ext-diff", "--no-color", "--relative", base, "--")
	if err != nil {
		return nil, err
	}
	return parseChanges(splitNUL(out))
}

// parseChanges reads the tokens of "git diff --name-status -z": a status
// token, then one path, or two for a rename.
func parseChanges(tok []string) ([]Change, error) {
	var changes []Change
	for i := 0; i < len(tok); {
		status := tok[i]
		i++
		if status == "" {
			return nil, errors.New("git diff: empty status")
		}
		c := Change{Kind: status[0]}
		switch c.Kind {
		case 'R', 'C':
			if i+2 > len(tok) {
				return nil, fmt.Errorf("git diff: truncated %q entry", status)
			}
			c.OldPath, c.Path = tok[i], tok[i+1]
			i += 2
			if n, err := strconv.Atoi(status[1:]); err == nil {
				c.Similarity = n
			}
		default:
			if i >= len(tok) {
				return nil, fmt.Errorf("git diff: truncated %q entry", status)
			}
			c.Path = tok[i]
			i++
			if c.Kind == 'T' {
				c.Kind = 'M'
			}
		}
		changes = append(changes, c)
	}
	sort.SliceStable(changes, func(i, j int) bool { return changes[i].Path < changes[j].Path })
	return changes, nil
}

func (e Exec) Show(ctx context.Context, root, ref, path string) ([]byte, error) {
	if err := checkRef(ref); err != nil {
		return nil, err
	}
	return e.output(ctx, root, nil, "show", ref+":./"+path)
}

func (e Exec) ListTree(ctx context.Context, root, ref, dir string) ([]string, error) {
	if err := checkRef(ref); err != nil {
		return nil, err
	}
	if dir == "" {
		dir = "."
	}
	out, err := e.output(ctx, root, nil, "ls-tree", "-r", "--name-only", "-z", ref, "--", dir)
	if err != nil {
		return nil, err
	}
	return splitNUL(out), nil
}

// Remotes runs "git remote", which lists names from the local configuration
// and uses no network.
func (e Exec) Remotes(ctx context.Context, root string) ([]string, error) {
	out, err := e.output(ctx, root, nil, "remote")
	if err != nil {
		return nil, err
	}
	var names []string
	for _, line := range strings.Split(string(out), "\n") {
		if name := strings.TrimSpace(line); name != "" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names, nil
}

func (e Exec) LastCommit(ctx context.Context, root, path string) (string, error) {
	out, errText, code, err := e.run(ctx, root, nil, "log", "-1", "--format=%H", "--", path)
	if err != nil {
		return "", err
	}
	if code != 0 {
		if strings.Contains(errText, "does not have any commits yet") {
			return "", nil
		}
		return "", gitError("log", errText)
	}
	return strings.TrimSpace(string(out)), nil
}
