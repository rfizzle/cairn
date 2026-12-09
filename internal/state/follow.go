package state

import "sort"

// How a move was found.
const (
	ByRename  = "rename"  // git reported the rename
	ByContent = "content" // the new document's content hash equals the orphan's
)

// Rename is one rename git reported.
type Rename struct{ Old, New string }

// Move is the outcome for one orphan. To is empty when nothing matched: the
// old path is then a deletion, and the caller warns once, naming From and Met.
type Move struct {
	From string // the old document path
	To   string // the new document path, "" when there is no match
	By   string // ByRename or ByContent, "" when there is no match
	Met  string // the bar the document had met
}

// Follow matches each orphan to the document it became: first by a rename git
// reported, then by content hash. hashes maps the path of each document that
// has no state file to its content hash. A document is claimed by at most one
// orphan, and a content hash that more than one such document shares matches
// nothing, so a copy is never taken for a move. The result has one Move per
// orphan, in path order.
func Follow(orphans []Orphan, renames []Rename, hashes map[string]string) []Move {
	sorted := append([]Orphan(nil), orphans...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Path < sorted[j].Path })

	byOld := make(map[string]string, len(renames))
	for _, r := range renames {
		byOld[r.Old] = r.New
	}
	byHash := map[string][]string{}
	for p, h := range hashes {
		byHash[h] = append(byHash[h], p)
	}

	claimed := map[string]bool{}
	out := make([]Move, len(sorted))
	for i, o := range sorted {
		m := Move{From: o.Path, Met: o.Met}
		if to, ok := byOld[o.Path]; ok && !claimed[to] {
			m.To, m.By = to, ByRename
		}
		out[i] = m
		if m.To != "" {
			claimed[m.To] = true
		}
	}
	for i, o := range sorted {
		if out[i].To != "" || o.ContentHash == "" {
			continue
		}
		c := byHash[o.ContentHash]
		if len(c) != 1 || claimed[c[0]] {
			continue
		}
		out[i].To, out[i].By = c[0], ByContent
		claimed[c[0]] = true
	}
	return out
}
