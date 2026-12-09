package corpus

import (
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/model"
)

// contentLines is how many leading lines content_regex reads.
const contentLines = 50

// KeyOverride is the key of a type chosen with --type instead of resolved.
const KeyOverride = "--type"

// Match says how a document got its type.
type Match struct {
	// Keys are the match keys of the winning type, in the order the
	// architecture lists them; every one of them held. Empty for the fallback
	// type and for an override.
	Keys []MatchKey
	// Override is true when --type chose the type.
	Override bool
}

// MatchKey is one key of a match table and the value the model gave it.
type MatchKey struct {
	Name  string // directory, filename, path, path_regex, h1, h1_regex, content_regex
	Value string
}

// String renders the match as the check header and cairn types show it:
// directory "Standards", or --type, or "no match" for the fallback type.
func (m Match) String() string {
	if m.Override {
		return KeyOverride
	}
	if len(m.Keys) == 0 {
		return "no match"
	}
	parts := make([]string, len(m.Keys))
	for i, k := range m.Keys {
		parts[i] = k.Name + " " + strconv.Quote(k.Value)
	}
	return strings.Join(parts, ", ")
}

// Resolve works out the type of a document from its path, its first H1 and
// its text. The model's types are tried in file order and the first whose
// every match key holds wins; a document no type claims gets the fallback
// type, which has no tier.
//
// See docs/architecture.md#2-type-resolution.
func Resolve(m model.Model, p, h1, text string) (model.Type, Match) {
	for _, t := range m.Types {
		if keys, ok := matches(t.Match, p, h1, text); ok {
			return t, Match{Keys: keys}
		}
	}
	return model.Type{Name: contract.FallbackType}, Match{}
}

// Override returns the type named by --type. The name must be a type of the
// model or the fallback type.
func Override(m model.Model, name string) (model.Type, Match, error) {
	if name == contract.FallbackType {
		return model.Type{Name: contract.FallbackType}, Match{Override: true}, nil
	}
	for _, t := range m.Types {
		if t.Name == name {
			return t, Match{Override: true}, nil
		}
	}
	return model.Type{}, Match{}, fmt.Errorf("--type %q: no such type in %s", name, model.File)
}

// matches tests every key of one match table.
func matches(mt model.Match, p, h1, text string) ([]MatchKey, bool) {
	var keys []MatchKey
	check := func(set, ok bool, name, value string) bool {
		if !set {
			return true
		}
		if ok {
			keys = append(keys, MatchKey{Name: name, Value: value})
		}
		return ok
	}
	dir := path.Dir(p)
	all := check(mt.Directory != "", inDir(mt.Directory, dir), "directory", mt.Directory) &&
		check(mt.Filename != "", mt.Filename != "" && glob(mt.Filename, path.Base(p)), "filename", mt.Filename) &&
		check(mt.Path != "", mt.Path != "" && glob(mt.Path, p), "path", mt.Path) &&
		check(mt.PathRegex != nil, mt.PathRegex != nil && mt.PathRegex.MatchString(p), "path_regex", mt.PathRegexSource) &&
		check(mt.H1 != "", mt.H1 != "" && strings.HasPrefix(h1, mt.H1), "h1", mt.H1) &&
		check(mt.H1Regex != nil, mt.H1Regex != nil && mt.H1Regex.MatchString(h1), "h1_regex", mt.H1RegexSource) &&
		check(mt.ContentRegex != nil, mt.ContentRegex != nil && mt.ContentRegex.MatchString(firstLines(text, contentLines)), "content_regex", mt.ContentRegexSource)
	if !all || len(keys) == 0 {
		return nil, false
	}
	return keys, true
}

// inDir reports whether dir is want or lies under it, on a directory boundary:
// "Standards" holds "Standards/Security" but not "Standards-old".
func inDir(want, dir string) bool {
	if want == "" {
		return false
	}
	return want == "." || dir == want || strings.HasPrefix(dir, want+"/")
}

// firstLines returns the first n lines of text.
func firstLines(text string, n int) string {
	i := 0
	for ; n > 0; n-- {
		j := strings.IndexByte(text[i:], '\n')
		if j < 0 {
			return text
		}
		i += j + 1
	}
	return text[:i]
}
