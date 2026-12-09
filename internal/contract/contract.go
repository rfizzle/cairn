// Package contract reads the contract files of a repository and merges them
// into one Contract per type.
//
// A type's contract is built from layers, earliest first: universal.toml, the
// contract of each pack in corpus.packs order, the contract of the type's tier,
// and the type's own file. A later layer replaces an item of the same kind and
// id, and its disable list drops items by id. Every item keeps where it came
// from, and what replaced or disabled it, for --explain, and carries an item
// hash over its semantic fields, so a rewording of a message invalidates
// nothing. The package interprets no rule: it reads the shape of the files and
// leaves the meaning of a rule's keys to the rule package. It imports only
// hash, keys, model and tomlpos.
//
// See docs/architecture.md#per-type-contract-cairncontractstypetoml
package contract

import (
	"fmt"
	"strings"

	"github.com/rfizzle/cairn/internal/hash"
)

// Dir is the contracts folder under the repository root. The files are
// Dir/universal.toml, Dir/tiers/<tier>.toml and Dir/<type>.toml.
const Dir = ".cairn/contracts"

// FallbackType is the type of a document no match table claims. Its contract
// is the universal layer and the packs, with no tier layer; Dir/document.toml
// may add to it.
const FallbackType = "document"

// The kinds of item a contract holds.
const (
	KindMetadata  = "metadata"  // one per [metadata] field; the id is the field name
	KindSection   = "section"   // [[section]]
	KindRule      = "rule"      // [[rule]]
	KindCriterion = "criterion" // [[criterion]]
	KindHeader    = "header"    // [[header]], pack layers only
)

// The kinds of layer.
const (
	LayerUniversal = "universal"
	LayerPack      = "pack"
	LayerTier      = "tier"
	LayerType      = "type"
)

// Origin says where an item, or the act that shadowed one, came from.
type Origin struct {
	Layer string // "universal", "pack:<name>", "tier:<name>" or "type:<name>"
	File  string // root-relative, slash-separated
	Line  int    // 0 when not known
}

// Item is one rule, criterion, section, metadata field or header of a merged
// contract.
type Item struct {
	ID   string
	Kind string
	// Bar is a bar name from the model, or "none" for an advisory item.
	Bar string
	// Fields is every key of the item as decoded from TOML, id included.
	// The rule package reads its parameters from here. Do not change it.
	Fields map[string]any
	// Hash is hash.Item(Fields): the identity attestations and grades are
	// keyed by. The layer and the file are not in it.
	Hash string

	Origin
	// Replaced is set on an item a later layer replaced; Disabled on one a
	// later layer dropped. Only items in Contract.Shadowed carry either.
	Replaced *Origin
	Disabled *Origin
}

// Key is the identity of an item within a contract, <kind>:<id>: the key an
// attestation records its item hash under. An id alone is not unique, since
// items of two kinds may share one.
//
// See docs/architecture.md#attestation.
func (it Item) Key() string { return it.Kind + ":" + it.ID }

// Authoring is the [authoring] table of a type's own file.
type Authoring struct {
	Template  string
	Directory string
	Filename  string
	H1        string
	Questions []string
}

// Contract is the merged contract of one type.
type Contract struct {
	Type string
	// Purpose and Authoring come from the type's own file only; they do not
	// inherit.
	Purpose   string
	Authoring Authoring
	// Items holds the live items in merge order. A replacement takes the
	// place of the item it replaced.
	Items []Item
	// Shadowed holds the items a later layer replaced or disabled, in the
	// order they were shadowed.
	Shadowed []Item
	// Files lists every contract file that took part, in layer order.
	Files []string
}

// Of returns the live items of one kind, in merge order.
func (c Contract) Of(kind string) []Item {
	var out []Item
	for _, it := range c.Items {
		if it.Kind == kind {
			out = append(out, it)
		}
	}
	return out
}

// Find returns the live item of the kind and id.
func (c Contract) Find(kind, id string) (Item, bool) {
	for _, it := range c.Items {
		if it.Kind == kind && it.ID == id {
			return it, true
		}
	}
	return Item{}, false
}

// SectionHeadings returns the headings, the aliases of its match key, of the
// live [[section]] item id. ok is false when the contract has no such item;
// the list is nil when the item names no heading.
func (c Contract) SectionHeadings(id string) (headings []string, ok bool) {
	it, ok := c.Find(KindSection, id)
	if !ok {
		return nil, false
	}
	switch v := it.Fields["match"].(type) {
	case string:
		return []string{v}, true
	case []string:
		return v, true
	case []any:
		var out []string
		for _, x := range v {
			if s, isStr := x.(string); isStr {
				out = append(out, s)
			}
		}
		return out, true
	}
	return nil, true
}

// Set is the merged contract of every type in a model, and of the fallback
// type.
type Set struct {
	byType map[string]Contract
	order  []string
}

// For returns the contract of a type. A name the model does not define gets
// the contract of the fallback type.
func (s Set) For(typeName string) Contract {
	if c, ok := s.byType[typeName]; ok {
		return c
	}
	return s.byType[FallbackType]
}

// Types returns the type names the set holds, in model order, the fallback
// type last.
func (s Set) Types() []string { return append([]string(nil), s.order...) }

// RawItem is one item a pack supplies: the keys of one of its tables, already
// parsed. The pack package is the one that reads pack.toml; this is the least
// the merge needs from it.
type RawItem struct {
	Kind   string
	Fields map[string]any
	Line   int // line of the item in the pack file, 0 when not known
}

// PackLayer is one pack's contribution: its rules and headers, in file order.
type PackLayer struct {
	Name  string
	File  string // root-relative path of pack.toml, for provenance and errors
	Items []RawItem
}

// Error is a problem in a contract file.
type Error struct {
	File string
	Line int    // 0 when the line is not known
	Key  string // dotted TOML key, empty for a syntax error
	Msg  string
}

func (e *Error) Error() string {
	var b strings.Builder
	b.WriteString(e.File)
	if e.Line > 0 {
		fmt.Fprintf(&b, ":%d", e.Line)
	}
	b.WriteString(": ")
	if e.Key != "" {
		b.WriteString(e.Key)
		b.WriteString(": ")
	}
	b.WriteString(e.Msg)
	return b.String()
}

// itemHash is the item hash of a set of fields.
func itemHash(fields map[string]any) string { return hash.Item(fields) }
