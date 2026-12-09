package pack

import (
	"regexp"
	"strings"
)

// Index is the corpus as a resolver sees it. Lookup returns the paths of the
// documents whose field equals key: field is "path", "h1" or "metadata:<name>",
// and fold compares without regard to case. The result is sorted; more than one
// path means the key is ambiguous.
type Index interface {
	Lookup(field, key string, fold bool) []string
}

// Resolver maps a link target to documents. Resolve reports matched when the
// target has the shape the resolver reads, and returns the paths it names:
// none for a link that points at nothing, several for an ambiguous one.
type Resolver interface {
	Resolve(target string, idx Index) (paths []string, matched bool)
}

// patternResolver is the resolver the pack file declares: a pattern on the
// target whose first group is looked up in one index.
type patternResolver struct {
	match  *regexp.Regexp
	lookup string
	fold   bool
}

func (r patternResolver) Resolve(target string, idx Index) ([]string, bool) {
	m := r.match.FindStringSubmatch(target)
	if m == nil {
		return nil, false
	}
	key := m[0]
	if len(m) > 1 {
		key = m[1]
	}
	return idx.Lookup(r.lookup, key, r.fold), true
}

// validLookup reports whether s names an index.
func validLookup(s string) bool {
	if s == LookupPath || s == LookupH1 {
		return true
	}
	name, ok := strings.CutPrefix(s, LookupMetadata)
	return ok && name != ""
}
