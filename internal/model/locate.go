package model

import (
	"regexp"
	"strings"
)

// locator maps a TOML key to the line where the file first sets it, so an
// error can say where to look. The decoder reports positions for syntax errors
// only, so this reads the source again: it follows [table] and [[table]]
// headers and "key =" lines, which covers everything a model file uses. A key
// inside an inline table is not indexed; find then returns the line of the
// nearest enclosing key.
type locator struct {
	lines map[string]int
}

var (
	headerRE = regexp.MustCompile(`^\s*\[\[?\s*(.+?)\s*\]\]?\s*(?:#.*)?$`)
	keyRE    = regexp.MustCompile(`^\s*((?:[A-Za-z0-9_-]+|"[^"]*"|'[^']*')(?:\s*\.\s*(?:[A-Za-z0-9_-]+|"[^"]*"|'[^']*'))*)\s*=`)
	partRE   = regexp.MustCompile(`[A-Za-z0-9_-]+|"[^"]*"|'[^']*'`)
)

func newLocator(src []byte) *locator {
	l := &locator{lines: map[string]int{}}
	var table []string
	for i, line := range strings.Split(string(src), "\n") {
		n := i + 1
		if m := headerRE.FindStringSubmatch(line); m != nil {
			table = splitKey(m[1])
			l.set(table, n)
			continue
		}
		if m := keyRE.FindStringSubmatch(line); m != nil {
			l.set(append(append([]string{}, table...), splitKey(m[1])...), n)
		}
	}
	return l
}

func (l *locator) set(key []string, line int) {
	k := strings.Join(key, "\x00")
	if _, ok := l.lines[k]; !ok {
		l.lines[k] = line
	}
}

// find returns the line of key, or of its longest prefix the file sets.
func (l *locator) find(key []string) (int, bool) {
	for n := len(key); n > 0; n-- {
		if line, ok := l.lines[strings.Join(key[:n], "\x00")]; ok {
			return line, true
		}
	}
	return 0, false
}

// splitKey splits a dotted key into its parts, dropping the quotes.
func splitKey(s string) []string {
	var parts []string
	for _, p := range partRE.FindAllString(s, -1) {
		parts = append(parts, strings.Trim(p, `"'`))
	}
	return parts
}
