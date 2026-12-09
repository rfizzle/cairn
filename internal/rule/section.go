package rule

import (
	"context"
	"fmt"
	"strings"

	"github.com/rfizzle/cairn/internal/corpus"
	"github.com/rfizzle/cairn/internal/finding"
	"github.com/rfizzle/cairn/internal/markdown"
)

// sectionRule checks H2 sections. A [[section]] item and a rule of type
// section take the same parameters, except order, which only a rule takes.
//
// Parameters: match (the heading, or a list of aliases; compared as the
// corpus compares headings, without regard to case or surrounding space),
// required, forbidden, empty (false: a matched section must have a body),
// order (a rule only: [[section]] ids of the contract, which must appear in
// that order when present). A [[section]] item must name match. A rule
// without match applies empty to every H2 section.
//
// See docs/architecture.md#rule-types.
type sectionRule struct {
	base
	match     []string // nil: every H2 section
	required  bool
	forbidden bool
	nonEmpty  bool
	order     []orderEntry
}

type orderEntry struct {
	id      string
	aliases []string
}

func buildSection(p *params, b builder, item bool) Rule {
	r := &sectionRule{base: p.base}
	match, hasMatch := p.list("match")
	r.match = match
	r.required, _ = p.boolean("required")
	r.forbidden, _ = p.boolean("forbidden")
	empty, emptySet := p.boolean("empty")
	r.nonEmpty = emptySet && !empty
	switch {
	case item && !hasMatch:
		p.fail("match", "is required: the heading of the section, or a list of aliases")
	case hasMatch && len(match) == 0:
		p.fail("match", "names no heading")
	case !hasMatch && (r.required || r.forbidden):
		p.fail("match", "is required when the rule says a section is required or forbidden")
	}
	if r.required && r.forbidden {
		p.fail("forbidden", "a section cannot be both required and forbidden")
	}
	if item {
		return r
	}
	ids, hasOrder := p.list("order")
	if hasOrder && len(ids) < 2 {
		p.fail("order", "names fewer than two sections")
	}
	for _, id := range ids {
		r.order = append(r.order, orderEntry{id: id, aliases: b.aliases(p, "order", id)})
	}
	return r
}

func headingIn(h string, aliases []string) bool {
	for _, a := range aliases {
		if corpus.SameHeading(h, a) {
			return true
		}
	}
	return false
}

func (r *sectionRule) Check(_ context.Context, d *corpus.Document, _ *corpus.Index) []finding.Finding {
	var out []finding.Finding
	var matched []markdown.Section
	for _, s := range d.Markdown.Sections {
		if s.Heading != "" && (r.match == nil || headingIn(s.Heading, r.match)) {
			matched = append(matched, s)
		}
	}
	if r.required && len(matched) == 0 {
		// A missing section has no heading to name; its matched text is the
		// item id. See docs/architecture.md#finding-format.
		out = append(out, r.finding(d, "", 0, r.id,
			fmt.Sprintf("The document has no %q section.", r.match[0]),
			fmt.Sprintf("add a %q section", "## "+r.match[0])))
	}
	for _, s := range matched {
		if r.forbidden {
			out = append(out, r.finding(d, s.Heading, s.Start, s.Heading,
				fmt.Sprintf("The document has a %q section, which this type does not allow.", s.Heading),
				fmt.Sprintf("remove the %q section or move its content", s.Heading)))
		}
		if r.nonEmpty && strings.TrimSpace(markdown.Normalize(s.Body)) == "" {
			out = append(out, r.finding(d, s.Heading, s.Start, s.Heading,
				fmt.Sprintf("The %q section is empty.", s.Heading),
				fmt.Sprintf("write the %q section or remove it", s.Heading)))
		}
	}
	return append(out, r.checkOrder(d)...)
}

// checkOrder reports each present section that comes before one the order
// puts ahead of it.
func (r *sectionRule) checkOrder(d *corpus.Document) []finding.Finding {
	var out []finding.Finding
	last, lastID := -1, ""
	for _, e := range r.order {
		pos := -1
		for i, s := range d.Markdown.Sections {
			if s.Heading != "" && headingIn(s.Heading, e.aliases) {
				pos = i
				break
			}
		}
		if pos < 0 {
			continue
		}
		if pos < last {
			s := d.Markdown.Sections[pos]
			out = append(out, r.finding(d, s.Heading, s.Start, e.id,
				fmt.Sprintf("The %q section comes before the %s section; the order is %s.", s.Heading, lastID, r.orderNames()),
				fmt.Sprintf("move the %q section after the %s section", s.Heading, lastID)))
			continue
		}
		last, lastID = pos, e.id
	}
	return out
}

func (r *sectionRule) orderNames() string {
	ids := make([]string, len(r.order))
	for i, e := range r.order {
		ids[i] = e.id
	}
	return strings.Join(ids, ", ")
}
