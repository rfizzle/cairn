package corpus

import "sort"

// Citation is one document citing another: the edge seen from the cited end.
type Citation struct {
	From  string // root-relative path of the citing document
	Kind  EdgeKind
	Links []Link // the resolved links that make the edge, in document order
}

// Impacted is a document reached by walking the cited-by relation from a
// starting document.
type Impacted struct {
	Citation
	// Distance is the number of edges between the starting document and
	// this one: 1 for a document that cites it directly.
	Distance int
	// Via is the document this one cites on the way to the starting
	// document, empty at distance 1.
	Via string
}

// CitedBy returns every document that cites the document at to, one Citation
// per citing document, sorted by From. A document linked from the same
// document in both kinds of section is one derives citation, as Edges says.
// Retired documents are included: the answer is who cites, not who is
// checked. Links that do not resolve to exactly one document make no
// citation.
//
// The reverse index is built from Document.Edges on the first call and
// kept, so the Index stays safe to share. The result carries no state and no
// formatting; callers add both.
//
// See docs/architecture.md#dependency-edges.
func (x *Index) CitedBy(to string) []Citation {
	x.citedOnce.Do(func() {
		x.cited = map[string][]Citation{}
		for _, d := range x.docs { // sorted by path, so each list is sorted by From
			for _, e := range d.Edges(d.Contract) {
				x.cited[e.To] = append(x.cited[e.To], Citation{From: d.Path, Kind: e.Kind, Links: e.Links})
			}
		}
	})
	return append([]Citation(nil), x.cited[to]...)
}

// Impact returns the documents that cite the document at to, then those that
// cite them, to depth edges (a depth below 1 is read as 1). Distance 1 lists
// every citer, derives or related. Beyond that the walk follows derives
// edges only, because a related edge carries no drift: a related citer is
// listed at distance 1 and its own citers are not. A document reached by
// more than one route is listed once, at its shortest distance, with the
// first route found in path order as Via; the starting document is never
// listed, so a cycle ends. The result is ordered by distance, then path.
//
// See docs/architecture.md#how-a-change-travels-down-the-tiers.
func (x *Index) Impact(to string, depth int) []Impacted {
	depth = max(depth, 1)
	seen := map[string]bool{to: true}
	var out []Impacted
	frontier := []string{to}
	for dist := 1; dist <= depth && len(frontier) > 0; dist++ {
		var level []Impacted
		for _, at := range frontier {
			for _, c := range x.CitedBy(at) {
				if seen[c.From] || (dist > 1 && c.Kind != Derives) {
					continue
				}
				seen[c.From] = true
				im := Impacted{Citation: c, Distance: dist}
				if dist > 1 {
					im.Via = at
				}
				level = append(level, im)
			}
		}
		sort.Slice(level, func(i, j int) bool { return level[i].From < level[j].From })
		frontier = frontier[:0]
		for _, im := range level {
			if im.Kind == Derives { // a related citer is shown, never walked on
				frontier = append(frontier, im.From)
			}
		}
		out = append(out, level...)
	}
	return out
}
