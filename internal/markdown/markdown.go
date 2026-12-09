// Package markdown is the line scanner every other package reads documents
// through. It turns bytes into header comments, the H1, H2 sections with line
// ranges, paragraphs, links and tables, and normalises text for hashing.
//
// It is a scanner, not a CommonMark parser: it knows ATX headings, fenced code
// blocks, inline links, optional [[wikilinks]] and pipe tables, and nothing
// else. Line numbers are 1-based and count lines after a BOM is dropped and
// CRLF is read as LF, so a file and its CRLF twin scan alike. This package
// imports nothing else from the module.
//
// See docs/architecture.md#1-file-formats.
package markdown

import (
	"bytes"
	"regexp"
	"sort"
	"strings"
)

// Options turns on the syntax a pack opts into.
type Options struct {
	Wikilinks bool // read [[target]] and [[target|alias]] as links
}

// Header is one "<!-- Key: value -->" comment in the leading block.
type Header struct {
	Key, Value string
	Line       int
}

// Paragraph is a run of consecutive prose lines outside fences and tables.
type Paragraph struct {
	Text  string // lines joined by one space
	Line  int    // first line
	Words int
}

// Section is one H2 section. The text between the H1 and the first H2 is the
// section with an empty Heading, and comes first when it is not blank.
type Section struct {
	Heading    string
	Start, End int    // heading line (the first line for the lead section) to the last line
	Body       string // raw lines after the heading, joined by LF
	Paragraphs []Paragraph
}

// Link is an inline link or, when enabled, a wikilink. Section is the heading
// of the H2 section holding it, empty before the first one.
type Link struct {
	Text, Target string
	Line         int
	Section      string
	Wiki         bool
}

// Table is a pipe table. Rows holds the header row first and drops the
// delimiter row; cells are trimmed.
type Table struct {
	Line    int // first line
	Section string
	Rows    [][]string
}

// Doc is a scanned document.
type Doc struct {
	Headers  []Header
	H1       string
	H1Line   int // 0 when there is no H1
	Sections []Section
	Links    []Link
	Tables   []Table
	Lines    int
}

var (
	headerRe  = regexp.MustCompile(`^<!--\s*([^:]+?)\s*:\s*(.*?)\s*-->$`)
	headingRe = regexp.MustCompile(`^(#{1,6})[ \t]+(.*?)(?:[ \t]+#+)?[ \t]*$`)
	fenceRe   = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
	linkRe    = regexp.MustCompile(`\[([^\]]*)\]\(\s*(<[^>]*>|[^)\s]*)(?:\s+(?:"[^"]*"|'[^']*'))?\s*\)`)
	wikiRe    = regexp.MustCompile(`\[\[([^\[\]|]+)(?:\|([^\[\]]*))?\]\]`)
	spanRe    = regexp.MustCompile("`+[^`]*`+")
	delimRe   = regexp.MustCompile(`^:?-+:?$`)
)

// Parse scans b. It never fails: text it does not recognise is prose.
func Parse(b []byte, opts Options) Doc {
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	text := strings.TrimSuffix(string(b), "\n")
	var lines []string
	if text != "" || len(b) > 0 {
		lines = strings.Split(text, "\n")
	}

	d := Doc{Lines: len(lines)}
	s := scanner{doc: &d, opts: opts, lines: lines}
	s.run()
	return d
}

type scanner struct {
	doc   *Doc
	opts  Options
	lines []string

	cur       *Section // section being filled; nil before the H1 and the lead
	body      []string
	para      *Paragraph
	table     *Table
	section   string
	inFence   bool
	fenceMark string
	inComment bool
}

func (s *scanner) run() {
	i := 0
	// Header block: comment lines at the top, blank lines allowed between.
	for ; i < len(s.lines); i++ {
		t := strings.TrimSpace(s.lines[i])
		if t == "" {
			continue
		}
		m := headerRe.FindStringSubmatch(t)
		if m == nil {
			break
		}
		s.doc.Headers = append(s.doc.Headers, Header{Key: m[1], Value: m[2], Line: i + 1})
	}
	for i = 0; i < len(s.lines); i++ {
		s.line(i+1, s.lines[i])
	}
	s.closeSection(len(s.lines))
}

func (s *scanner) line(n int, raw string) {
	if s.inFence {
		s.addBody(raw)
		if m := fenceRe.FindStringSubmatch(raw); m != nil && strings.HasPrefix(m[1], s.fenceMark[:1]) &&
			len(m[1]) >= len(s.fenceMark) && strings.TrimSpace(raw[len(m[0]):]) == "" {
			s.inFence = false
		}
		return
	}
	if m := fenceRe.FindStringSubmatch(raw); m != nil {
		s.endBlocks()
		s.inFence, s.fenceMark = true, m[1]
		s.addBody(raw)
		return
	}
	visible := s.stripComments(raw)

	if m := headingRe.FindStringSubmatch(visible); m != nil {
		level, title := len(m[1]), m[2]
		switch {
		case level == 1 && s.doc.H1Line == 0:
			s.endBlocks()
			s.doc.H1, s.doc.H1Line = title, n
			s.openLead(n)
			return
		case level == 2:
			s.endBlocks()
			s.closeSection(n - 1)
			s.cur = &Section{Heading: title, Start: n}
			s.section = title
			return
		}
	}
	s.addBody(raw)

	switch {
	case strings.TrimSpace(visible) == "":
		s.endBlocks()
	case isTableRow(visible):
		s.endPara()
		s.tableRow(n, visible)
	default:
		s.endTable()
		s.scanLinks(n, visible)
		s.paraLine(n, visible)
		return
	}
	s.scanLinks(n, visible)
}

// openLead drops what came before the H1 (the header comments) and starts the
// unnamed section that follows it.
func (s *scanner) openLead(n int) {
	s.endBlocks()
	s.body = nil
	s.cur = &Section{Start: n + 1}
	s.section = ""
}

func (s *scanner) addBody(raw string) {
	if s.cur == nil {
		s.cur = &Section{Start: 1}
		s.section = ""
	}
	s.body = append(s.body, raw)
}

func (s *scanner) closeSection(end int) {
	s.endBlocks()
	c := s.cur
	s.cur = nil
	if c == nil {
		s.body = nil
		return
	}
	c.End = end
	c.Body = strings.Join(s.body, "\n")
	s.body = nil
	if c.Heading == "" && strings.TrimSpace(c.Body) == "" {
		return
	}
	s.doc.Sections = append(s.doc.Sections, *c)
}

func (s *scanner) endBlocks() { s.endPara(); s.endTable() }

func (s *scanner) endPara() {
	if s.para == nil {
		return
	}
	s.para.Words = len(strings.Fields(s.para.Text))
	if s.cur != nil {
		s.cur.Paragraphs = append(s.cur.Paragraphs, *s.para)
	}
	s.para = nil
}

func (s *scanner) endTable() {
	if s.table == nil {
		return
	}
	s.doc.Tables = append(s.doc.Tables, *s.table)
	s.table = nil
}

func (s *scanner) paraLine(n int, visible string) {
	t := strings.TrimSpace(visible)
	if s.para == nil {
		s.para = &Paragraph{Line: n, Text: t}
		return
	}
	s.para.Text += " " + t
}

func (s *scanner) tableRow(n int, visible string) {
	cells := splitRow(visible)
	if s.table == nil {
		s.table = &Table{Line: n, Section: s.section}
	}
	if isDelimiter(cells) && len(s.table.Rows) == 1 {
		return
	}
	s.table.Rows = append(s.table.Rows, cells)
}

// stripComments blanks out HTML comment text, tracking comments that span
// lines, so links and headings inside a comment are not read.
func (s *scanner) stripComments(raw string) string {
	var sb strings.Builder
	rest := raw
	for rest != "" {
		if s.inComment {
			end := strings.Index(rest, "-->")
			if end < 0 {
				return sb.String()
			}
			rest, s.inComment = rest[end+3:], false
			continue
		}
		start := strings.Index(rest, "<!--")
		if start < 0 {
			sb.WriteString(rest)
			break
		}
		sb.WriteString(rest[:start])
		rest, s.inComment = rest[start+4:], true
	}
	return sb.String()
}

func (s *scanner) scanLinks(n int, visible string) {
	text := spanRe.ReplaceAllStringFunc(visible, func(m string) string { return strings.Repeat(" ", len(m)) })
	type found struct {
		pos  int
		link Link
	}
	var all []found
	if s.opts.Wikilinks {
		for _, m := range wikiRe.FindAllStringSubmatchIndex(text, -1) {
			target := strings.TrimSpace(text[m[2]:m[3]])
			label := target
			if m[4] >= 0 {
				if a := strings.TrimSpace(text[m[4]:m[5]]); a != "" {
					label = a
				}
			}
			all = append(all, found{m[0], Link{Text: label, Target: target, Line: n, Section: s.section, Wiki: true}})
		}
		text = wikiRe.ReplaceAllStringFunc(text, func(m string) string { return strings.Repeat(" ", len(m)) })
	}
	for _, m := range linkRe.FindAllStringSubmatchIndex(text, -1) {
		if m[0] > 0 && text[m[0]-1] == '!' { // an image, not a link
			continue
		}
		target := strings.TrimSuffix(strings.TrimPrefix(text[m[4]:m[5]], "<"), ">")
		all = append(all, found{m[0], Link{Text: text[m[2]:m[3]], Target: target, Line: n, Section: s.section}})
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].pos < all[j].pos })
	for _, f := range all {
		s.doc.Links = append(s.doc.Links, f.link)
	}
}

func isTableRow(visible string) bool {
	t := strings.TrimSpace(visible)
	return strings.HasPrefix(t, "|") && strings.Count(t, "|") >= 2
}

func splitRow(visible string) []string {
	t := strings.TrimSpace(visible)
	t = strings.TrimPrefix(t, "|")
	if strings.HasSuffix(t, "|") && !strings.HasSuffix(t, `\|`) {
		t = strings.TrimSuffix(t, "|")
	}
	var cells []string
	var cell strings.Builder
	for i := 0; i < len(t); i++ {
		switch {
		case t[i] == '\\' && i+1 < len(t) && t[i+1] == '|':
			cell.WriteByte('|')
			i++
		case t[i] == '|':
			cells = append(cells, strings.TrimSpace(cell.String()))
			cell.Reset()
		default:
			cell.WriteByte(t[i])
		}
	}
	return append(cells, strings.TrimSpace(cell.String()))
}

func isDelimiter(cells []string) bool {
	for _, c := range cells {
		if !delimRe.MatchString(c) {
			return false
		}
	}
	return len(cells) > 0
}
