package corpus

import (
	"context"
	"io/fs"
	"os"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/gitx"
	"github.com/rfizzle/cairn/internal/model"
	"github.com/rfizzle/cairn/internal/pack"
)

// Config is what Open needs besides the root and git.
type Config struct {
	// FS serves the files of the root. Nil means os.DirFS(root).
	FS        fs.FS
	Model     model.Model
	Packs     []pack.Pack  // the packs of Model.Corpus.Packs, in that order
	Contracts contract.Set // gives each document the contract of its type

	Untracked bool     // --untracked
	Named     []string // root-relative paths named on the command line
	Type      string   // --type: overrides resolution of the named documents, or of all when none is named
}

// Corpus is the documents of one root, loaded and indexed.
type Corpus struct {
	Discovery
	Index *Index
}

// Open discovers the documents under root, loads each, gives it the contract
// of its type and indexes them, which resolves every link. g may be nil
// outside a repository.
func Open(ctx context.Context, root string, g gitx.Git, cfg Config) (*Corpus, error) {
	fsys := cfg.FS
	if fsys == nil {
		fsys = os.DirFS(root)
	}
	if cfg.Type != "" {
		if _, _, err := Override(cfg.Model, cfg.Type); err != nil {
			return nil, err
		}
	}
	d, err := Discover(ctx, root, fsys, cfg.Model, g, DiscoverOptions{Untracked: cfg.Untracked, Named: cfg.Named})
	if err != nil {
		return nil, err
	}
	untracked := setOf(d.Untracked)
	resolved := Loader{FS: fsys, Model: cfg.Model, Packs: cfg.Packs}
	overridden := resolved
	overridden.Type = cfg.Type
	// --type is for trying a contract on the document being checked. When
	// paths are named it applies to them only, so the documents they link to
	// keep their own types and tiers; with nothing named it applies to every
	// document. See docs/architecture.md#2-type-resolution.
	named := setOf(cleanAll(cfg.Named))
	docs := make([]*Document, 0, len(d.Paths))
	for _, p := range d.Paths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		l := resolved
		if len(named) == 0 || named[p] {
			l = overridden
		}
		doc, err := l.Load(p)
		if err != nil {
			return nil, err
		}
		doc.Untracked = untracked[p]
		doc.Contract = cfg.Contracts.For(doc.Type)
		docs = append(docs, doc)
	}
	return &Corpus{Discovery: d, Index: NewIndex(docs, cfg.Model, cfg.Packs, d.Files)}, nil
}
