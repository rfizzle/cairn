package pack

import (
	"bytes"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/rfizzle/cairn/internal/markdown"
)

// Input is one document as a metadata source reads it: the text with the byte
// order mark dropped and line ends read as LF, and the scanned structure.
type Input struct {
	Text string
	Doc  markdown.Doc
}

// NewInput prepares raw for the sources, scanning it with opts.
func NewInput(raw []byte, opts markdown.Options) Input {
	b := bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	return Input{Text: string(b), Doc: markdown.Parse(b, opts)}
}

// MetadataSource supplies named fields of a document. Extract returns only the
// fields it finds, each trimmed and non-empty, and nil when it finds none. It
// is pure: the same Input gives the same fields, and the Input is not changed.
type MetadataSource interface {
	// Kind is the source kind as the pack file spells it.
	Kind() string
	Extract(in Input) map[string]string
}

// fieldSpec maps a field name to the names it goes by in the document: a
// header key, a table cell or a regular expression.
type fieldSpec map[string][]string

// names returns the field names in order.
func (f fieldSpec) names() []string {
	out := make([]string, 0, len(f))
	for n := range f {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// frontMatter reads the flat "key: value" block between two "---" lines at the
// top of the file. It reads every key it finds; nested values, lists and
// comments are skipped, not parsed.
type frontMatter struct{}

func (frontMatter) Kind() string { return KindFrontMatter }

func (frontMatter) Extract(in Input) map[string]string {
	lines := strings.Split(in.Text, "\n")
	if len(lines) == 0 || strings.TrimRight(lines[0], " \t") != "---" {
		return nil
	}
	var out map[string]string
	for _, line := range lines[1:] {
		t := strings.TrimRight(line, " \t")
		if t == "---" || t == "..." {
			return out
		}
		if t == "" || line[0] == ' ' || line[0] == '\t' || line[0] == '#' || line[0] == '-' {
			continue
		}
		key, val, ok := strings.Cut(t, ":")
		if !ok || !frontKeyRE.MatchString(key) {
			continue
		}
		val = unquote(strings.TrimSpace(val))
		if val == "" {
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		if _, dup := out[key]; !dup {
			out[key] = val
		}
	}
	return nil // never closed: not front matter
}

var frontKeyRE = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		if u, err := strconv.Unquote(s); err == nil && s[0] == '"' {
			return strings.TrimSpace(u)
		}
		return strings.TrimSpace(s[1 : len(s)-1])
	}
	return s
}

// headerComments reads the leading "<!-- Key: value -->" block. The scanner
// stops that block at the first line that is not a comment.
type headerComments struct{ fields fieldSpec }

func (headerComments) Kind() string { return KindHeaderComments }

func (s headerComments) Extract(in Input) map[string]string {
	var out map[string]string
	for _, name := range s.fields.names() {
	found:
		for _, key := range s.fields[name] {
			for _, h := range in.Doc.Headers {
				if strings.EqualFold(h.Key, key) && h.Value != "" {
					out = put(out, name, h.Value)
					break found
				}
			}
		}
	}
	return out
}

// table reads a table under one of the named H2 headings.
type table struct {
	headings []string
	layout   string
	fields   fieldSpec
}

func (table) Kind() string { return KindTable }

func (s table) Extract(in Input) map[string]string {
	var out map[string]string
	for _, t := range in.Doc.Tables {
		if !s.under(t.Section) {
			continue
		}
		layout := s.layout
		if layout == LayoutAuto {
			layout = s.detect(t)
		}
		for _, name := range s.fields.names() {
			if _, done := out[name]; done {
				continue
			}
			var v string
			if layout == LayoutHeaderRow {
				v = s.headerRow(t, s.fields[name])
			} else {
				v = s.keyValue(t, s.fields[name])
			}
			if v != "" {
				out = put(out, name, v)
			}
		}
	}
	return out
}

func (s table) under(section string) bool {
	for _, h := range s.headings {
		if strings.EqualFold(strings.TrimSpace(h), section) {
			return true
		}
	}
	return false
}

// detect picks header_row when the first row names a wanted field, so a
// history table and a single header row read alike, and key_value otherwise.
func (s table) detect(t markdown.Table) string {
	if len(t.Rows) > 0 {
		for _, cell := range t.Rows[0] {
			for _, keys := range s.fields {
				if hasFold(keys, cell) {
					return LayoutHeaderRow
				}
			}
		}
	}
	return LayoutKeyValue
}

// headerRow reads the first data row under the column that one of keys names,
// which is the newest row of a history table.
func (table) headerRow(t markdown.Table, keys []string) string {
	if len(t.Rows) < 2 {
		return ""
	}
	for col, cell := range t.Rows[0] {
		if hasFold(keys, cell) && col < len(t.Rows[1]) {
			return strings.TrimSpace(t.Rows[1][col])
		}
	}
	return ""
}

// keyValue reads the second cell of the first row whose first cell is one of
// keys.
func (table) keyValue(t markdown.Table, keys []string) string {
	for _, row := range t.Rows {
		if len(row) >= 2 && hasFold(keys, row[0]) {
			if v := strings.TrimSpace(row[1]); v != "" {
				return v
			}
		}
	}
	return ""
}

// regex finds a field by regular expression in the head of the text. Group 1
// is the value; a pattern with no group yields the whole match.
type regex struct {
	firstLines int // 0 for the whole text
	fields     map[string]*regexp.Regexp
}

func (regex) Kind() string { return KindRegex }

func (s regex) Extract(in Input) map[string]string {
	text := in.Text
	if s.firstLines > 0 {
		lines := strings.SplitN(text, "\n", s.firstLines+1)
		if len(lines) > s.firstLines {
			lines = lines[:s.firstLines]
		}
		text = strings.Join(lines, "\n")
	}
	names := make([]string, 0, len(s.fields))
	for n := range s.fields {
		names = append(names, n)
	}
	sort.Strings(names)
	var out map[string]string
	for _, name := range names {
		m := s.fields[name].FindStringSubmatch(text)
		if m == nil {
			continue
		}
		v := m[0]
		if len(m) > 1 {
			v = m[1]
		}
		if v = strings.TrimSpace(v); v != "" {
			out = put(out, name, v)
		}
	}
	return out
}

func put(m map[string]string, k, v string) map[string]string {
	if m == nil {
		m = map[string]string{}
	}
	m[k] = v
	return m
}

func hasFold(list []string, s string) bool {
	s = strings.TrimSpace(s)
	for _, k := range list {
		if strings.EqualFold(strings.TrimSpace(k), s) {
			return true
		}
	}
	return false
}
