package corpus

import (
	"sort"
	"strings"

	"github.com/rfizzle/cairn/internal/contract"
)

// EdgeKind is the kind of a dependency edge.
type EdgeKind string

// Edge kinds the corpus discovers from links.
const (
	// Derives is an edge the document is written against: checked for tier
	// direction and must_reference, and pinned for drift.
	Derives EdgeKind = "derives"
	// Related is an edge from a navigation section: checked for tier
	// direction, never pinned.
	Related EdgeKind = "related"
)

// Edge is a dependency of a document on one other document.
type Edge struct {
	To   string // root-relative path of the upstream document
	Kind EdgeKind
	// Links are the resolved links that make the edge, in document order.
	Links []Link
}

// Edges returns the document's edges under contract c, one per upstream
// document, sorted by path. A resolved link in a section c marks derivation =
// true is a derives edge; one under a navigation_sections heading is a
// related edge; one anywhere else in the body is a derives edge. A document
// linked from both kinds of section is one derives edge. Links that do not
// resolve to exactly one document, and links to the document itself, make no
// edge.
//
// See docs/architecture.md#dependency-edges.
func (d *Document) Edges(c contract.Contract) []Edge {
	derivation := map[string]bool{}
	for _, it := range c.Of(contract.KindSection) {
		if v, _ := it.Fields["derivation"].(bool); v {
			for _, h := range sectionHeadings(it) {
				derivation[normHeading(h)] = true
			}
		}
	}
	byTarget := map[string]*Edge{}
	var order []string
	for _, ln := range d.Links {
		if ln.Status != LinkResolved || len(ln.Targets) != 1 || ln.Targets[0] == d.Path {
			continue
		}
		kind := d.linkKind(ln.Section, derivation)
		to := ln.Targets[0]
		e, ok := byTarget[to]
		if !ok {
			e = &Edge{To: to, Kind: kind}
			byTarget[to] = e
			order = append(order, to)
		}
		if kind == Derives {
			e.Kind = Derives
		}
		e.Links = append(e.Links, ln)
	}
	sort.Strings(order)
	out := make([]Edge, 0, len(order))
	for _, to := range order {
		out = append(out, *byTarget[to])
	}
	return out
}

// linkKind classifies a link by the H2 section holding it. A derivation
// section wins over a navigation heading, because the contract says outright
// that its links are derivations; the architecture leaves the overlap open.
func (d *Document) linkKind(section string, derivation map[string]bool) EdgeKind {
	h := normHeading(section)
	if derivation[h] {
		return Derives
	}
	for _, n := range d.navigation {
		if normHeading(n) == h && h != "" {
			return Related
		}
	}
	return Derives
}

// sectionHeadings returns the headings a [[section]] item matches.
func sectionHeadings(it contract.Item) []string {
	switch v := it.Fields["match"].(type) {
	case string:
		return []string{v}
	case []string:
		return v
	case []any:
		var out []string
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// normHeading folds a heading as a reader compares them: case and
// surrounding space do not count.
func normHeading(h string) string { return strings.ToLower(strings.TrimSpace(h)) }

// SameHeading reports whether two H2 headings are the same heading as the
// corpus compares them: case and surrounding space do not count.
func SameHeading(a, b string) bool { return normHeading(a) == normHeading(b) }
