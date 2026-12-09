package cli

import (
	"errors"
	"flag"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// parseArgs parses flags that may come before, between or after the
// positional arguments, as in `cairn attest <path> --bar structure`, and
// returns the positional arguments in order. Everything after "--" is
// positional.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		before := len(args)
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if len(rest) == 0 {
			return pos, nil
		}
		// flag stops at "--" and drops it; what follows is all positional.
		if consumed := before - len(rest); consumed > 0 && args[consumed-1] == "--" {
			return append(pos, rest...), nil
		}
		pos = append(pos, rest[0])
		args = rest[1:]
	}
}

// listFlag collects a flag that may be given more than once, in order, each
// value once.
type listFlag []string

func (l *listFlag) String() string { return strings.Join(*l, ",") }

func (l *listFlag) Set(v string) error {
	switch {
	case v == "":
		return errors.New("want a value")
	case slices.Contains(*l, v):
		return fmt.Errorf("%s is given twice", v)
	}
	*l = append(*l, v)
	return nil
}

// tolerateFlag collects --tolerate rule=n, which may be given more than once.
type tolerateFlag map[string]int

func (t tolerateFlag) String() string {
	keys := make([]string, 0, len(t))
	for k := range t {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s=%d", k, t[k])
	}
	return strings.Join(parts, ",")
}

func (t tolerateFlag) Set(v string) error {
	id, n, ok := strings.Cut(v, "=")
	if !ok || id == "" {
		return fmt.Errorf("want rule=n, got %q", v)
	}
	count, err := strconv.Atoi(n)
	if err != nil || count < 0 {
		return fmt.Errorf("want a count of zero or more after %q=, got %q", id, n)
	}
	if _, dup := t[id]; dup {
		return fmt.Errorf("%s is tolerated twice", id)
	}
	t[id] = count
	return nil
}
