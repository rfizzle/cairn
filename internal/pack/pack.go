package pack

import (
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/markdown"
)

// Dir is the folder that holds the packs; a pack is Dir/<name>/pack.toml.
const Dir = ".cairn/packs"

// File returns the root-relative path of the pack file of name.
func File(name string) string { return Dir + "/" + name + "/pack.toml" }

// Source kinds, as the pack file spells them.
const (
	KindFrontMatter    = "front_matter"
	KindHeaderComments = "header_comments"
	KindTable          = "table"
	KindRegex          = "regex"
)

// Table layouts.
const (
	LayoutKeyValue  = "key_value"
	LayoutHeaderRow = "header_row"
	LayoutAuto      = "auto"
)

// Lookups a resolver may name.
const (
	LookupPath     = "path"
	LookupH1       = "h1"
	LookupMetadata = "metadata:" // followed by a field name
)

// Pack is a loaded pack.toml. Nothing in it runs code: sources and resolvers
// are data the core interprets, and an exec rule is only declared here.
type Pack struct {
	Name        string
	Description string
	File        string // root-relative path of pack.toml

	// Links is the extra link syntax the scanner must read for this pack's
	// documents.
	Links markdown.Options

	Resolvers []Resolver
	Sources   []MetadataSource

	// Items are the [[header]] and [[rule]] tables in file order, as plain
	// data in the shape the contract merge reads. The exec rule is among them,
	// checked for shape and not run.
	Items []Item
}

// Item is one [[header]] or [[rule]] table of the pack file.
type Item struct {
	Kind   string // contract.KindHeader or contract.KindRule
	Fields map[string]any
	Line   int
}

// Layer returns the pack's rules and headers as a layer for contract.Load.
func (p Pack) Layer() contract.PackLayer {
	l := contract.PackLayer{Name: p.Name, File: p.File}
	for _, it := range p.Items {
		l.Items = append(l.Items, contract.RawItem{Kind: it.Kind, Fields: it.Fields, Line: it.Line})
	}
	return l
}

// Input scans raw as this pack's documents are scanned: with its link syntax.
func (p Pack) Input(raw []byte) Input { return NewInput(raw, p.Links) }

// Metadata returns the document's fields. The sources are tried in order and
// the first one that yields a field wins for that field.
func (p Pack) Metadata(in Input) map[string]string {
	out := map[string]string{}
	for _, s := range p.Sources {
		got := s.Extract(in)
		names := make([]string, 0, len(got))
		for n := range got {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			if _, ok := out[n]; !ok {
				out[n] = got[n]
			}
		}
	}
	return out
}

// Resolve maps a link target to documents. The resolvers are tried in order;
// the first that matches the target and finds a document wins. matched is true
// when some resolver read the target's shape, so a caller can tell a link that
// points at nothing from a target no resolver of this pack handles.
func (p Pack) Resolve(target string, idx Index) (paths []string, matched bool) {
	for _, r := range p.Resolvers {
		got, ok := r.Resolve(target, idx)
		matched = matched || ok
		if len(got) > 0 {
			return got, true
		}
	}
	return nil, matched
}

// Error is a problem in a pack file.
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

// Load reads the pack called name from fsys. Every problem is returned as one
// error that joins the *Error values.
func Load(fsys fs.FS, name string) (Pack, error) {
	file := File(name)
	src, err := fs.ReadFile(fsys, file)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Pack{}, &Error{File: file, Msg: "pack file not found"}
		}
		return Pack{}, &Error{File: file, Msg: err.Error()}
	}
	return Parse(file, name, src)
}

// Parse reads the text of a pack file. file names it in errors and name is the
// name the model gave it; the two must agree with the file's own [pack].name.
func Parse(file, name string, src []byte) (Pack, error) {
	p, errs := parse(file, name, src)
	if len(errs) > 0 {
		return Pack{}, errors.Join(errs...)
	}
	return p, nil
}
