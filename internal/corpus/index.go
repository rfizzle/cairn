package corpus

import (
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/rfizzle/cairn/internal/markdown"
	"github.com/rfizzle/cairn/internal/model"
	"github.com/rfizzle/cairn/internal/pack"
)

// LinkStatus is what resolution made of a link.
type LinkStatus string

// Link statuses.
const (
	// LinkResolved names exactly one document.
	LinkResolved LinkStatus = "resolved"
	// LinkBroken is a target a resolver reads that names no document.
	LinkBroken LinkStatus = "broken"
	// LinkAmbiguous names more than one document, as a title two documents
	// share does; Targets lists them.
	LinkAmbiguous LinkStatus = "ambiguous"
	// LinkNotDocument is a relative Markdown link to a file that exists but
	// is not a document, such as an excluded README.
	LinkNotDocument LinkStatus = "not-document"
	// LinkExternal is a target no resolver reads: a URL, an anchor in the
	// same document, a file that is not Markdown. It is not checked.
	LinkExternal LinkStatus = "external"
)

// Link is a link of a document with what it resolved to.
type Link struct {
	markdown.Link
	Status LinkStatus
	// Targets are the documents the link names, sorted: one when resolved,
	// the candidates when ambiguous, none otherwise.
	Targets []string
}

// Index is the loaded corpus. It answers lookups by path, H1 and metadata
// field for the resolvers, and it resolved every document's links when it was
// built. It is not changed after NewIndex returns, so rules may share it.
type Index struct {
	model model.Model
	docs  []*Document // sorted by path
	files map[string]bool
	// exact maps a lookup field to a value to the paths that carry it,
	// sorted.
	exact map[string]map[string][]string

	// cited is the reverse of Document.Edges, built once by CitedBy.
	citedOnce sync.Once
	cited     map[string][]Citation
}

var _ pack.Index = (*Index)(nil)

// NewIndex indexes docs and resolves the links of each: first the built-in
// resolver of relative Markdown links, then each pack's resolvers in pack
// order. files are the files discovery saw, to tell a link to a file that is
// not a document from a broken one. The documents' Links are updated in place.
//
// See docs/architecture.md#dependency-edges.
func NewIndex(docs []*Document, m model.Model, packs []pack.Pack, files []string) *Index {
	x := &Index{
		model: m,
		docs:  append([]*Document(nil), docs...),
		files: setOf(files),
		exact: map[string]map[string][]string{},
	}
	sort.Slice(x.docs, func(i, j int) bool { return x.docs[i].Path < x.docs[j].Path })
	add := func(field, value, p string) {
		if x.exact[field] == nil {
			x.exact[field] = map[string][]string{}
		}
		x.exact[field][value] = append(x.exact[field][value], p)
	}
	for _, d := range x.docs {
		add(pack.LookupPath, d.Path, d.Path)
		if d.Markdown.H1 != "" {
			add(pack.LookupH1, d.Markdown.H1, d.Path)
		}
		for k, v := range d.Metadata {
			add(pack.LookupMetadata+k, v, d.Path)
		}
	}
	for _, d := range x.docs {
		for i := range d.Links {
			d.Links[i].Status, d.Links[i].Targets = x.resolve(d, d.Links[i].Target, packs)
		}
	}
	return x
}

// Lookup returns the paths of the documents whose field equals key, sorted.
// field is "path", "h1" or "metadata:<name>"; fold compares without regard to
// case.
func (x *Index) Lookup(field, key string, fold bool) []string {
	if !fold {
		return append([]string(nil), x.exact[field][key]...)
	}
	var out []string
	for value, paths := range x.exact[field] {
		if strings.EqualFold(value, key) {
			out = append(out, paths...)
		}
	}
	sort.Strings(out)
	return out
}

// Doc returns the document at p, or nil.
func (x *Index) Doc(p string) *Document {
	i := sort.Search(len(x.docs), func(i int) bool { return x.docs[i].Path >= p })
	if i < len(x.docs) && x.docs[i].Path == p {
		return x.docs[i]
	}
	return nil
}

// Documents returns every document, sorted by path.
func (x *Index) Documents() []*Document { return append([]*Document(nil), x.docs...) }

// Rank returns the position of tier in the model's tier order, earliest 0, or
// -1 for no tier. A link may target the same rank or a lower one.
func (x *Index) Rank(tier string) int {
	if tier == "" {
		return -1
	}
	for i, t := range x.model.Tiers.Order {
		if t == tier {
			return i
		}
	}
	return -1
}

// resolve resolves one link target of d.
func (x *Index) resolve(d *Document, target string, packs []pack.Pack) (LinkStatus, []string) {
	// A link to a section of a document is a link to the document.
	target, _, _ = strings.Cut(target, "#")
	if strings.TrimSpace(target) == "" {
		return LinkExternal, nil
	}
	rel := relative{dir: path.Dir(d.Path)}
	paths, matched := rel.Resolve(target, x)
	if matched && len(paths) == 0 {
		if p, _ := relativePath(rel.dir, target); x.files[p] {
			// A link to a file that is not a document, such as an excluded
			// README, is neither broken nor an edge: the architecture makes
			// edges between documents only. See
			// docs/architecture.md#dependency-edges.
			return LinkNotDocument, nil
		}
	}
	for _, pk := range packs {
		if len(paths) > 0 {
			break
		}
		var m bool
		paths, m = pk.Resolve(target, x)
		matched = matched || m
	}
	switch {
	case !matched:
		return LinkExternal, nil
	case len(paths) == 0:
		return LinkBroken, nil
	case len(paths) > 1:
		return LinkAmbiguous, paths
	}
	return LinkResolved, paths
}

// relative is the built-in resolver: a relative link to a Markdown file,
// resolved against the directory of the document holding it.
type relative struct{ dir string }

// RelativeResolver returns the built-in resolver as it reads the links of a
// document in the root-relative directory dir.
func RelativeResolver(dir string) pack.Resolver { return relative{dir: dir} }

func (r relative) Resolve(target string, idx pack.Index) ([]string, bool) {
	p, ok := relativePath(r.dir, target)
	if !ok {
		return nil, false
	}
	return idx.Lookup(pack.LookupPath, p, false), true
}

var schemeRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)

// relativePath turns a link target into a root-relative path when it is a
// relative link to a Markdown file. A leading slash means the repository
// root. A path that climbs out of the root is returned as it is, matched, so
// it resolves to nothing and counts as broken.
func relativePath(dir, target string) (string, bool) {
	t, _, _ := strings.Cut(target, "#")
	t, _, _ = strings.Cut(t, "?")
	if t == "" || schemeRe.MatchString(t) {
		return "", false
	}
	if u, err := url.PathUnescape(t); err == nil {
		t = u
	}
	if !strings.HasSuffix(strings.ToLower(t), ".md") {
		return "", false
	}
	if rest, ok := strings.CutPrefix(t, "/"); ok {
		return path.Clean(rest), true
	}
	return path.Clean(path.Join(dir, t)), true
}
