package rule

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/rfizzle/cairn/internal/corpus"
	"github.com/rfizzle/cairn/internal/finding"
	"github.com/rfizzle/cairn/internal/markdown"
)

// The scopes of a pattern rule.
const (
	scopeBody     = "body"
	scopeLine     = "line"
	scopeSections = "sections:"
)

// patternRule matches a regular expression, or counts words, over a scope.
//
// Parameters: exactly one of find, forbid and max; scope (default body).
//
//   - forbid: every match in the scope is a finding.
//   - find: the scope must hold at least one match; a scope that is present
//     and holds none is one finding. The architecture names find beside
//     forbid as its opposite, and its worked example passes the structure
//     bar with the requirement-level rule on a Requirements section that
//     holds lower-case levels, which only this reading allows.
//     See docs/architecture.md#rule-types and docs/architecture.md#worked-example.
//   - max = { words = N }: every paragraph of the scope, or every line in the
//     line scope, of more than N words is a finding.
//
// Scopes: body (every section after the H1, matched section by section),
// sections:<id> (the sections a [[section]] item of the contract matches),
// line (every line of the file, front matter and headings included, matched
// one line at a time). Regular expressions are RE2.
//
// Fenced code: the lines of a fenced code block (``` or ~~~, any info string,
// closed by a matching fence or the end of the document) and its fence lines
// are emptied before matching, so nothing matches inside one, as the link
// scanner reads no link there; code = true matches them. Paragraphs never hold
// fenced lines, so max = { words } counts none whatever code says; in the line
// scope a fenced line is empty, so it has no words unless code = true. Indented
// code blocks are not fences and stay matched. applies_when.find matches fenced
// code by design and takes no such key.
type patternRule struct {
	base
	scope    string
	aliases  []string // sections:<id>
	find     *regexp.Regexp
	forbid   *regexp.Regexp
	maxWords int
	code     bool // match inside fenced code blocks too
}

// region is a run of text a pattern is matched against.
type region struct {
	heading string
	line    int // line of the first character of text
	text    string
	paras   []markdown.Paragraph
}

func buildPattern(p *params, b builder) Rule {
	r := &patternRule{base: p.base, scope: scopeBody}
	if s, ok := p.str("scope", false); ok {
		r.scope = s
	}
	switch {
	case r.scope == scopeBody, r.scope == scopeLine:
	case strings.HasPrefix(r.scope, scopeSections):
		r.aliases = b.aliases(p, "scope", strings.TrimPrefix(r.scope, scopeSections))
	default:
		p.fail("scope", "%q is not body, line or sections:<id>", r.scope)
	}
	r.find, _ = p.regex("find")
	r.forbid, _ = p.regex("forbid")
	r.code, _ = p.boolean("code")
	p.allow("max")
	if v, ok := p.it.Fields["max"]; ok {
		t, isTable := v.(map[string]any)
		n, isInt := t["words"].(int64)
		if !isTable || len(t) != 1 || !isInt || n < 1 {
			p.fail("max", "must be a table with one key, words, a whole number of at least 1: max = { words = 100 }")
		}
		r.maxWords = int(n)
	}
	given := 0
	for _, k := range []string{"find", "forbid", "max"} {
		if p.has(k) {
			given++
		}
	}
	if given != 1 {
		p.fail("", "a pattern rule takes exactly one of find, forbid and max")
	}
	return r
}

func (r *patternRule) regions(d *corpus.Document) []region {
	if r.scope == scopeLine {
		lines := strings.Split(strings.TrimSuffix(d.Text, "\n"), "\n")
		fenced := markdown.FencedLines(lines)
		out := make([]region, len(lines))
		for i, l := range lines {
			if fenced[i] && !r.code {
				l = ""
			}
			out[i] = region{heading: headingOf(d, i+1), line: i + 1, text: l}
		}
		return out
	}
	var out []region
	for _, s := range d.Markdown.Sections {
		if r.aliases != nil && (s.Heading == "" || !headingIn(s.Heading, r.aliases)) {
			continue
		}
		out = append(out, region{heading: s.Heading, line: bodyStart(s), text: r.visible(s.Body), paras: s.Paragraphs})
	}
	return out
}

// visible returns body with every line of a fenced code block, fence lines
// included, emptied unless the rule asks for code. The lines stay, so a match's
// line number is still the line in the file. A fence does not cross a section
// (a heading inside one is text), so each body is read from a fresh state.
func (r *patternRule) visible(body string) string {
	if r.code {
		return body
	}
	lines := strings.Split(body, "\n")
	for i, f := range markdown.FencedLines(lines) {
		if f {
			lines[i] = ""
		}
	}
	return strings.Join(lines, "\n")
}

func (r *patternRule) Check(_ context.Context, d *corpus.Document, _ *corpus.Index) []finding.Finding {
	regions := r.regions(d)
	var out []finding.Finding
	switch {
	case r.forbid != nil:
		for _, g := range regions {
			for _, m := range r.forbid.FindAllStringIndex(g.text, -1) {
				line := g.line + strings.Count(g.text[:m[0]], "\n")
				text := g.text[m[0]:m[1]]
				out = append(out, r.finding(d, g.heading, line, text,
					fmt.Sprintf("Found %q.", text), "remove or rewrite the matched text"))
			}
		}
	case r.find != nil:
		if len(regions) == 0 {
			return nil // nothing in scope; a missing section is the section rule's to report
		}
		for _, g := range regions {
			if r.find.MatchString(g.text) {
				return nil
			}
		}
		heading := ""
		if r.aliases != nil {
			heading = regions[0].heading
		}
		out = append(out, r.finding(d, heading, regions[0].line, r.find.String(),
			fmt.Sprintf("Nothing in the %s matches %s.", r.scope, r.find), "write the text the rule asks for"))
	case r.maxWords > 0:
		out = r.checkWords(d, regions)
	}
	return out
}

func (r *patternRule) checkWords(d *corpus.Document, regions []region) []finding.Finding {
	var out []finding.Finding
	over := func(g region, line, words int, text, unit string) {
		out = append(out, r.finding(d, g.heading, line, text,
			fmt.Sprintf("The %s has %d words, over %d.", unit, words, r.maxWords),
			fmt.Sprintf("split the %s", unit)))
	}
	for _, g := range regions {
		if r.scope == scopeLine {
			if n := len(strings.Fields(g.text)); n > r.maxWords {
				over(g, g.line, n, g.text, "line")
			}
			continue
		}
		for _, para := range g.paras {
			if para.Words > r.maxWords {
				over(g, para.Line, para.Words, para.Text, "paragraph")
			}
		}
	}
	return out
}
