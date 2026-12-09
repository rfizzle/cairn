package corpus

import (
	"fmt"
	"io/fs"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/hash"
	"github.com/rfizzle/cairn/internal/markdown"
	"github.com/rfizzle/cairn/internal/model"
	"github.com/rfizzle/cairn/internal/pack"
)

// Document is one loaded document: what it says and what it is. A rule reads
// a Document and an Index and nothing else, so everything a rule needs is
// here once Open has run: the type and tier, the metadata, the sections, the
// links with their targets resolved, the merged contract and, through Edges,
// the edges.
type Document struct {
	Path        string // root-relative, slash-separated
	Text        string // the bytes with a byte order mark dropped and CRLF read as LF
	ContentHash string // hash.Content of the bytes as read

	// Markdown is the scan, with the link syntax every pack turns on.
	Markdown markdown.Doc
	// Metadata holds the fields the packs' metadata sources found; the first
	// source that yields a field wins. With no pack source, front matter.
	Metadata map[string]string

	Type       string // a model type name, or contract.FallbackType
	Tier       string // empty for the fallback type and for an orthogonal type
	Orthogonal bool   // exempt from the tier rule as source and as target
	Match      Match  // how the type was chosen
	Untracked  bool   // git does not track it; it is never attested

	// Retired is the one lifecycle fact: the metadata says, through the
	// model's [lifecycle] table, that the document is retired. A retired
	// document is loaded and indexed, so links to it resolve, but it is not a
	// subject: check and attest run no rule on it and ci does not ratchet it.
	// Counts of documents per type leave it out.
	Retired bool

	// Links are every link of the body in document order. Their Status and
	// Targets are set when the document joins an Index.
	Links []Link

	// Contract is the merged contract of Type, set by Open.
	Contract contract.Contract

	navigation []string // the model's navigation_sections, for Edges
}

// Loader reads documents. The zero Packs is a repository with no pack.
type Loader struct {
	FS    fs.FS
	Model model.Model
	Packs []pack.Pack
	// Type, when set, is the --type override: every document loaded gets
	// this type instead of the resolved one. It is never stored.
	Type string
}

// defaultSources is the metadata a repository with no pack source reads:
// front matter. It is declared as a pack so the pack package's own source
// reads it.
var defaultSources = func() []pack.MetadataSource {
	const src = "[pack]\nname = \"default\"\n[[metadata.source]]\nkind = \"front_matter\"\n"
	p, err := pack.Parse("(built-in)", "default", []byte(src))
	if err != nil {
		panic(err)
	}
	return p.Sources
}()

// Load reads the document at the root-relative path p.
func (l Loader) Load(p string) (*Document, error) {
	raw, err := fs.ReadFile(l.FS, p)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	var opts markdown.Options
	var sources []pack.MetadataSource
	for _, pk := range l.Packs {
		opts.Wikilinks = opts.Wikilinks || pk.Links.Wikilinks
		sources = append(sources, pk.Sources...)
	}
	if len(sources) == 0 {
		sources = defaultSources
	}
	in := pack.NewInput(raw, opts)
	d := &Document{
		Path:        p,
		Text:        in.Text,
		ContentHash: hash.Content(raw),
		Markdown:    in.Doc,
		Metadata:    pack.Pack{Sources: sources}.Metadata(in),
		navigation:  l.Model.Corpus.NavigationSections,
	}

	var t model.Type
	if l.Type != "" {
		t, d.Match, err = Override(l.Model, l.Type)
		if err != nil {
			return nil, err
		}
	} else {
		t, d.Match = Resolve(l.Model, p, in.Doc.H1, in.Text)
	}
	d.Retired = l.Model.Lifecycle.IsRetired(d.Metadata)
	d.Type, d.Tier = t.Name, t.Tier
	d.Orthogonal = contains(l.Model.Tiers.Orthogonal, t.Name) || contains(l.Model.Tiers.OrthogonalDocuments, p)

	for _, ln := range in.Doc.Links {
		d.Links = append(d.Links, Link{Link: ln})
	}
	return d, nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
