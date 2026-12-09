package pack

import (
	"fmt"
	"regexp"
	"strings"
)

// locator maps an item of the pack file to its line. The decoder reports
// positions for syntax errors only, so this reads the source again: it follows
// [table] and [[table]] headers, dotted names included, and "key =" lines. A
// key inside an inline table is not indexed; at then returns the line of the
// enclosing key. It is the contract package's locator with dotted table names.
type locator struct {
	lines map[string]int
}

var (
	headerRE = regexp.MustCompile(`^\s*(\[\[?)\s*([A-Za-z0-9_.-]+)\s*\]\]?\s*(?:#.*)?$`)
	keyRE    = regexp.MustCompile(`^\s*([A-Za-z0-9_-]+|"[^"]*"|'[^']*')\s*=`)
)

func newLocator(src []byte) *locator {
	l := &locator{lines: map[string]int{}}
	counts := map[string]int{}
	table, idx := "", -1
	for i, line := range strings.Split(string(src), "\n") {
		n := i + 1
		if m := headerRE.FindStringSubmatch(line); m != nil {
			table, idx = m[2], -1
			if m[1] == "[[" {
				idx = counts[table]
				counts[table]++
			}
			l.set(table, idx, "", n)
			continue
		}
		if m := keyRE.FindStringSubmatch(line); m != nil {
			l.set(table, idx, strings.Trim(m[1], `"'`), n)
		}
	}
	return l
}

func (l *locator) set(table string, idx int, key string, line int) {
	k := fmt.Sprintf("%s\x00%d\x00%s", table, idx, key)
	if _, ok := l.lines[k]; !ok {
		l.lines[k] = line
	}
}

// at returns the line of key in the idx-th [[table]] (idx -1 for a plain
// [table]); an empty key, or one not found, gives the line of the table header.
func (l *locator) at(table string, idx int, key string) int {
	if key != "" {
		if n, ok := l.lines[fmt.Sprintf("%s\x00%d\x00%s", table, idx, key)]; ok {
			return n
		}
	}
	return l.lines[fmt.Sprintf("%s\x00%d\x00", table, idx)]
}
