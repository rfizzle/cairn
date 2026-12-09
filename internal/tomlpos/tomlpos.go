// Package tomlpos maps the keys and tables of a TOML source to line numbers, so
// an error about a decoded value can say where to look.
//
// The decoder reports positions for syntax errors only, so this reads the
// source again. It follows [table] and [[table]] headers, dotted names
// included, and "key =" lines, dotted keys included. It does not parse values:
// a key inside an inline table is not indexed, and a lookup for it returns the
// line of the nearest enclosing key.
//
// The package is a leaf and imports nothing from this module.
package tomlpos

import (
	"fmt"
	"regexp"
	"strings"
)

// Locator holds the line of every table header and key of one source. Build it
// with New.
type Locator struct {
	// paths maps a key path (table and key parts, array indexes left out) to
	// its first line.
	paths map[string]int
	// items maps table name, array index and key path to the first line.
	items map[string]int
}

const part = `[A-Za-z0-9_-]+|"[^"]*"|'[^']*'`

var (
	headerRE = regexp.MustCompile(`^\s*(\[\[?)\s*((?:` + part + `)(?:\s*\.\s*(?:` + part + `))*)\s*\]\]?\s*(?:#.*)?$`)
	keyRE    = regexp.MustCompile(`^\s*((?:` + part + `)(?:\s*\.\s*(?:` + part + `))*)\s*=`)
	partRE   = regexp.MustCompile(part)
)

// New reads src and indexes it. Where a key or header repeats, the first line
// wins.
func New(src []byte) *Locator {
	l := &Locator{paths: map[string]int{}, items: map[string]int{}}
	counts := map[string]int{}
	var table []string
	name, idx := "", -1
	for i, line := range strings.Split(string(src), "\n") {
		n := i + 1
		if m := headerRE.FindStringSubmatch(line); m != nil {
			table = splitKey(m[2])
			name, idx = strings.Join(table, "."), -1
			if m[1] == "[[" {
				idx = counts[name]
				counts[name]++
			}
			setFirst(l.paths, pathKey(table), n)
			setFirst(l.items, itemKey(name, idx, nil), n)
			continue
		}
		if m := keyRE.FindStringSubmatch(line); m != nil {
			key := splitKey(m[1])
			setFirst(l.paths, pathKey(append(append([]string{}, table...), key...)), n)
			setFirst(l.items, itemKey(name, idx, key), n)
		}
	}
	return l
}

// Find returns the line of path, a table name followed by key parts, or of its
// longest prefix the source sets. The second result is false when no prefix is
// set. A [[table]] is one entry: Find does not tell its elements apart; use At
// for that.
func (l *Locator) Find(path []string) (int, bool) {
	for n := len(path); n > 0; n-- {
		if line, ok := l.paths[pathKey(path[:n])]; ok {
			return line, true
		}
	}
	return 0, false
}

// At returns the line of key in the idx-th [[table]], or in a plain [table]
// when idx is -1. The table is its dotted name, such as "metadata.source", and
// key is a list of parts, so a single part may itself contain a dot. A key set
// inside an inline table gives the line of its enclosing key. An empty key, or
// one the source does not set, gives the line of the table header; a table the
// source does not have gives 0.
func (l *Locator) At(table string, idx int, key ...string) int {
	for n := len(key); n > 0; n-- {
		if line, ok := l.items[itemKey(table, idx, key[:n])]; ok {
			return line
		}
	}
	return l.items[itemKey(table, idx, nil)]
}

func setFirst(m map[string]int, k string, line int) {
	if _, ok := m[k]; !ok {
		m[k] = line
	}
}

func pathKey(parts []string) string { return strings.Join(parts, "\x00") }

func itemKey(table string, idx int, key []string) string {
	return fmt.Sprintf("%s\x00%d\x00%s", table, idx, pathKey(key))
}

// splitKey splits a dotted key into its parts, dropping the quotes.
func splitKey(s string) []string {
	var parts []string
	for _, p := range partRE.FindAllString(s, -1) {
		parts = append(parts, strings.Trim(p, `"'`))
	}
	return parts
}
