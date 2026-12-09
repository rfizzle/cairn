package state

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// How a move was found.
const (
	ByRename  = "rename"  // git reported the rename
	ByContent = "content" // the new document's content hash equals the orphan's
)

// EventMove is the history event of a state file that followed its document.
const EventMove = "move"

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

// Relocate writes d as the state of the document at to, through Save, then
// removes the state file of the document at from and any directory under Dir
// that this leaves empty. When the write fails the old file is kept.
func Relocate(root, from, to string, d *Doc) error {
	if err := checkPath(from); err != nil {
		return err
	}
	if from == to {
		return fmt.Errorf("state: %q is already the path", to)
	}
	if err := Save(root, to, d); err != nil {
		return err
	}
	old := filepath.Join(root, filepath.FromSlash(File(from)))
	if err := os.Remove(old); err != nil {
		return err
	}
	base := filepath.Join(root, filepath.FromSlash(Dir))
	for dir := filepath.Dir(old); dir != base && strings.HasPrefix(dir, base); dir = filepath.Dir(dir) {
		if os.Remove(dir) != nil { // not empty, or already gone: stop
			break
		}
	}
	return nil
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
