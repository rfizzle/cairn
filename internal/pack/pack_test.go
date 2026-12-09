package pack_test

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/markdown"
	"github.com/rfizzle/cairn/internal/model"
	"github.com/rfizzle/cairn/internal/pack"
	"github.com/rfizzle/cairn/internal/pack/packtest"
)

func handbook(t *testing.T) (fs.FS, pack.Pack) {
	t.Helper()
	fsys := os.DirFS("../../testdata/handbook")
	p, err := pack.Load(fsys, "handbook")
	if err != nil {
		t.Fatal(err)
	}
	return fsys, p
}

func TestLoadHandbook(t *testing.T) {
	_, p := handbook(t)
	if p.Name != "handbook" || p.File != ".cairn/packs/handbook/pack.toml" || !p.Links.Wikilinks {
		t.Errorf("pack = %+v", p)
	}
	var kinds []string
	for _, s := range p.Sources {
		kinds = append(kinds, s.Kind())
	}
	if got := strings.Join(kinds, " "); got != "front_matter header_comments table regex" {
		t.Errorf("sources = %s", got)
	}
	if len(p.Resolvers) != 2 {
		t.Errorf("resolvers = %d", len(p.Resolvers))
	}
	var items []string
	for _, it := range p.Items {
		items = append(items, it.Kind+":"+it.Fields["id"].(string))
		if it.Line == 0 {
			t.Errorf("item %v has no line", it.Fields["id"])
		}
	}
	want := "header:id-header-format rule:owner-required rule:title-link-syntax rule:banned-terms"
	if got := strings.Join(items, " "); got != want {
		t.Errorf("items = %s, want %s", got, want)
	}
}

func TestSourcesOnHandbook(t *testing.T) {
	fsys, p := handbook(t)
	want := map[string]map[string]string{
		"Values/Own What You Ship.md":                {"id": "1001", "owner": "Engineering Leadership", "version": "1.1", "last_updated": "2026-10-14"},
		"Values/Small Reversible Changes.md":         {"id": "1002", "owner": "Engineering Leadership", "version": "1.4", "last_updated": "2026-12-02"},
		"Proposals/Adopt Trunk-Based Development.md": {"id": "3001", "owner": "Platform Team", "version": "0.2", "last_updated": "2026-11-24"},
		"Proposals/Introduce a Review Rota.md":       {"id": "3002", "owner": "Platform Team", "version": "0.1", "last_updated": "2026-11-30"},
		"Standards/Code Review.md":                   {"id": "2001", "owner": "Platform Team", "version": "1.2", "last_updated": "2026-11-20"},
		"Standards/Release Process.md":               {"id": "2002", "owner": "Platform Team", "version": "1.0", "last_updated": "2026-10-30"},
		"Standards/Testing.md":                       {"id": "2003", "owner": "Platform Team", "version": "1.0", "last_updated": "2026-09-18"},
		"Decisions/Pin Dependencies By Digest.md":    {"id": "4001", "owner": "Platform Team", "version": "1.0", "last_updated": "2026-10-05"},
		"Decisions/Use One Database Per Service.md":  {"id": "4002", "owner": "Platform Team", "version": "1.0", "last_updated": "2026-08-21"},
		"Runbooks/Restore a Database Backup.md":      {"id": "5001", "owner": "Platform Team", "version": "1.1", "last_updated": "2026-11-12"},
		"Glossary/Glossary.md":                       {"id": "6001", "owner": "Engineering Leadership", "version": "1.0", "last_updated": "2026-09-01"},
	}
	for path, w := range want {
		raw, err := fs.ReadFile(fsys, path)
		if err != nil {
			t.Fatal(err)
		}
		got := p.Metadata(p.Input(raw))
		for k, v := range w {
			if got[k] != v {
				t.Errorf("%s: %s = %q, want %q", path, k, got[k], v)
			}
		}
		if len(got) != len(w) {
			t.Errorf("%s: fields = %v", path, got)
		}
	}
}

// docs scans every fixture document into the fake index.
func docs(t *testing.T, fsys fs.FS, p pack.Pack) (pack.Index, map[string]markdown.Doc) {
	t.Helper()
	var list []packtest.Doc
	scanned := map[string]markdown.Doc{}
	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".md") || strings.HasPrefix(path, "Drafts/") || path == "README.md" {
			return err
		}
		raw, err := fs.ReadFile(fsys, path)
		if err != nil {
			return err
		}
		in := p.Input(raw)
		scanned[path] = in.Doc
		list = append(list, packtest.Doc{Path: path, H1: in.Doc.H1, Metadata: p.Metadata(in)})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return packtest.NewIndex(list...), scanned
}

func TestResolveHandbookLinks(t *testing.T) {
	fsys, p := handbook(t)
	idx, scanned := docs(t, fsys, p)
	var byID, byTitle int
	for path, doc := range scanned {
		for _, l := range doc.Links {
			paths, _ := p.Resolve(l.Target, idx)
			switch {
			case strings.HasPrefix(l.Target, "doc:"):
				byID++
				if len(paths) != 1 {
					t.Errorf("%s:%d: %s resolves to %v", path, l.Line, l.Target, paths)
				}
			case l.Wiki:
				byTitle++
				if len(paths) != 1 || paths[0] != "Standards/"+l.Target+".md" {
					t.Errorf("%s:%d: [[%s]] resolves to %v", path, l.Line, l.Target, paths)
				}
			}
		}
	}
	if byID == 0 || byTitle != 1 {
		t.Errorf("links by id %d and by title %d", byID, byTitle)
	}
	if got, matched := p.Resolve("doc:9999", idx); got != nil || !matched {
		t.Errorf("doc:9999 = %v, %v; want no paths and matched", got, matched)
	}
	if got, matched := p.Resolve("https://example.com", idx); got != nil || matched {
		t.Errorf("a URL = %v, %v; want unmatched", got, matched)
	}
}

func TestSuitesOnHandbook(t *testing.T) {
	fsys, p := handbook(t)
	idx, _ := docs(t, fsys, p)

	t.Run("resolver/id", func(t *testing.T) {
		packtest.TestResolver(t, p.Resolvers[0], packtest.ResolverFixture{Index: idx, Cases: []packtest.ResolverCase{
			{Target: "doc:1001", Matched: true, Want: []string{"Values/Own What You Ship.md"}},
			{Target: "doc:9999", Matched: true},
			{Target: "Code Review", Matched: false},
			{Target: "doc:abc", Matched: false},
		}})
	})
	t.Run("resolver/title", func(t *testing.T) {
		packtest.TestResolver(t, p.Resolvers[1], packtest.ResolverFixture{Index: idx, Cases: []packtest.ResolverCase{
			{Target: "Code Review", Matched: true, Want: []string{"Standards/Code Review.md"}},
			{Target: "code review", Matched: true}, // fold_case is false
			{Target: "doc:1001", Matched: false},
			{Target: "Standards/Code Review", Matched: false},
		}})
	})

	front := "---\nid: 7\nowner: \"Platform Team\"\n# a comment\nversion: 2.1\n---\n# T\n"
	t.Run("source/front_matter", func(t *testing.T) {
		packtest.TestMetadataSource(t, p.Sources[0], packtest.SourceFixture{Kind: "front_matter", Cases: []packtest.SourceCase{
			{Name: "block", Raw: front, Want: map[string]string{"id": "7", "owner": "Platform Team", "version": "2.1"}},
			{Name: "crlf", Raw: strings.ReplaceAll(front, "\n", "\r\n"), Want: map[string]string{"id": "7", "owner": "Platform Team", "version": "2.1"}},
			{Name: "unclosed", Raw: "---\nid: 7\n# T\n"},
			{Name: "not at the top", Raw: "# T\n---\nid: 7\n---\n"},
			{Name: "empty value", Raw: "---\nid:\n---\n"},
		}})
	})
	t.Run("source/header_comments", func(t *testing.T) {
		packtest.TestMetadataSource(t, p.Sources[1], packtest.SourceFixture{Kind: "header_comments", Cases: []packtest.SourceCase{
			{Name: "both", Raw: "<!-- Id: 4002 -->\n<!-- Owner: Platform Team -->\n\n# T\n", Want: map[string]string{"id": "4002", "owner": "Platform Team"}},
			{Name: "key case", Raw: "<!-- id: 5 -->\n# T\n", Want: map[string]string{"id": "5"}},
			{Name: "stops at the first other line", Raw: "<!-- Id: 1 -->\ntext\n<!-- Owner: Late -->\n# T\n", Want: map[string]string{"id": "1"}},
			{Name: "after the H1", Raw: "# T\n<!-- Id: 1 -->\n"},
			{Name: "unlisted key", Raw: "<!-- Emoji: x -->\n# T\n"},
		}})
	})
	t.Run("source/table", func(t *testing.T) {
		packtest.TestMetadataSource(t, p.Sources[2], packtest.SourceFixture{Kind: "table", Cases: []packtest.SourceCase{
			{Name: "key value", Raw: "# T\n\n## Revision history\n\n| Field | Value |\n|---|---|\n| Version | 1.1 |\n| Updated | 2026-10-14 |\n",
				Want: map[string]string{"version": "1.1", "last_updated": "2026-10-14"}},
			{Name: "header row", Raw: "# T\n\n## Revision history\n\n| Version | Updated |\n|---|---|\n| 1.2 | 2026-11-20 |\n",
				Want: map[string]string{"version": "1.2", "last_updated": "2026-11-20"}},
			{Name: "history, newest first", Raw: "# T\n\n## Revision history\n\n| Version | Date | Changes |\n|---|---|---|\n| 0.2 | 2026-11-24 | b |\n| 0.1 | 2026-11-10 | a |\n",
				Want: map[string]string{"version": "0.2", "last_updated": "2026-11-24"}},
			{Name: "heading case", Raw: "# T\n\n## revision HISTORY\n\n| Version |\n|---|\n| 3 |\n", Want: map[string]string{"version": "3"}},
			{Name: "other heading", Raw: "# T\n\n## Terms\n\n| Version | Updated |\n|---|---|\n| 1 | 2 |\n"},
			{Name: "no data row", Raw: "# T\n\n## Revision history\n\n| Version | Updated |\n|---|---|\n"},
		}})
	})
	t.Run("source/regex", func(t *testing.T) {
		packtest.TestMetadataSource(t, p.Sources[3], packtest.SourceFixture{Kind: "regex", Cases: []packtest.SourceCase{
			{Name: "bold line", Raw: "# T\n\n**Version:** 1.0\n", Want: map[string]string{"version": "1.0"}},
			{Name: "trimmed", Raw: "# T\n**Version:**   2.3   \n", Want: map[string]string{"version": "2.3"}},
			{Name: "past line 40", Raw: strings.Repeat("x\n", 40) + "**Version:** 9\n"},
			{Name: "on line 40", Raw: strings.Repeat("x\n", 39) + "**Version:** 9\n", Want: map[string]string{"version": "9"}},
		}})
	})
}

func TestLayerFeedsContract(t *testing.T) {
	fsys, p := handbook(t)
	m, err := model.Load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	m.Corpus.Packs = []string{"handbook"}
	set, err := contract.Load(fsys, m, []contract.PackLayer{p.Layer()})
	if err != nil {
		t.Fatal(err)
	}
	c := set.For(m.Types[0].Name)
	for _, id := range []string{"id-header-format", "owner-required", "title-link-syntax", "banned-terms"} {
		found := false
		for _, it := range c.Items {
			if it.ID == id && strings.HasPrefix(it.Origin.Layer, contract.LayerPack) {
				found = true
			}
		}
		if !found {
			t.Errorf("item %s is not in the merged contract", id)
		}
	}
}

func TestLoadErrors(t *testing.T) {
	const head = "[pack]\nname = \"p\"\n"
	cases := []struct {
		name, body, want string
	}{
		{"syntax", head + "[links\n", "pack.toml:4: "},
		{"unknown top key", head + "colour = 1\n", "unknown key"},
		{"unknown links key", head + "[links]\nwikilink = true\n", "links.wikilink: unknown key"},
		{"name missing", "[links]\nwikilinks = true\n", "pack.name: is required"},
		{"name differs", "[pack]\nname = \"q\"\n", `pack.name: "q" does not match`},
		{"resolver without match", head + "[[resolver]]\nlookup = \"h1\"\n", "pack.toml:3: resolver.match: is required"},
		{"resolver bad regex", head + "[[resolver]]\nmatch = '('\nlookup = \"h1\"\n", "resolver.match: "},
		{"resolver bad lookup", head + "[[resolver]]\nmatch = 'x'\nlookup = \"title\"\n", `resolver.lookup: "title" is not`},
		{"resolver empty field", head + "[[resolver]]\nmatch = 'x'\nlookup = \"metadata:\"\n", "resolver.lookup"},
		{"resolver unknown key", head + "[[resolver]]\nmatch = 'x'\nlookup = \"h1\"\nfold = true\n", "resolver.fold: unknown key"},
		{"resolver fold type", head + "[[resolver]]\nmatch = 'x'\nlookup = \"h1\"\nfold_case = \"yes\"\n", "resolver.fold_case: must be"},
		{"source kind", head + "[[metadata.source]]\nkind = \"yaml\"\n", `metadata.source.kind: "yaml" is not`},
		{"source key of another kind", head + "[[metadata.source]]\nkind = \"front_matter\"\nscope = \"all\"\n", "metadata.source.scope: unknown key for a front_matter source"},
		{"source fields missing", head + "[[metadata.source]]\nkind = \"header_comments\"\n", "metadata.source.fields: is required"},
		{"source fields type", head + "[[metadata.source]]\nkind = \"header_comments\"\nfields = [\"a\"]\n", "metadata.source.fields: must be a table"},
		{"table heading", head + "[[metadata.source]]\nkind = \"table\"\nfields = { a = \"A\" }\n", "metadata.source.heading: is required"},
		{"table layout", head + "[[metadata.source]]\nkind = \"table\"\nheading = [\"H\"]\nlayout = \"grid\"\nfields = { a = \"A\" }\n", "metadata.source.layout"},
		{"regex scope", head + "[[metadata.source]]\nkind = \"regex\"\nscope = \"body\"\nfields = { a = 'x' }\n", "metadata.source.scope"},
		{"regex scope zero", head + "[[metadata.source]]\nkind = \"regex\"\nscope = \"first_lines:0\"\nfields = { a = 'x' }\n", "first_lines needs a count"},
		{"regex bad", head + "[[metadata.source]]\nkind = \"regex\"\nfields = { a = '(' }\n", "metadata.source.fields: a: "},
		{"regex list", head + "[[metadata.source]]\nkind = \"regex\"\nfields = { a = ['x', 'y'] }\n", "a regex field takes one expression"},
		{"header without key", head + "[[header]]\nid = \"h\"\nbar = \"none\"\n", "header.key: is required"},
		{"exec without command", head + "[[rule]]\nid = \"e\"\ntype = \"exec\"\nbar = \"none\"\n", "rule.command: is required"},
		{"exec shell string", head + "[[rule]]\nid = \"e\"\ntype = \"exec\"\ncommand = \"a.sh\"\nbar = \"none\"\n", "rule.command: is required"},
		{"exec empty element", head + "[[rule]]\nid = \"e\"\ntype = \"exec\"\ncommand = [\"a\", \"\"]\nbar = \"none\"\n", "every element"},
		{"exec timeout", head + "[[rule]]\nid = \"e\"\ntype = \"exec\"\ncommand = [\"a\"]\ntimeout = \"soon\"\nbar = \"none\"\n", "rule.timeout"},
		{"exec timeout zero", head + "[[rule]]\nid = \"e\"\ntype = \"exec\"\ncommand = [\"a\"]\ntimeout = \"0s\"\nbar = \"none\"\n", "rule.timeout"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fsys := fstest.MapFS{pack.File("p"): {Data: []byte(c.body)}}
			_, err := pack.Load(fsys, "p")
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want it to contain %q", err, c.want)
			}
			var pe *pack.Error
			if !errors.As(err, &pe) || pe.File != pack.File("p") {
				t.Errorf("err is not a *pack.Error naming the file: %v", err)
			}
		})
	}
}

func TestLoadExecAccepted(t *testing.T) {
	body := "[pack]\nname = \"p\"\n[[rule]]\nid = \"e\"\ntype = \"exec\"\ncommand = [\"a\", \"--cairn\"]\ntimeout = \"1m30s\"\nbar = \"none\"\nextra = \"param\"\n"
	p, err := pack.Load(fstest.MapFS{pack.File("p"): {Data: []byte(body)}}, "p")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 1 || p.Items[0].Fields["extra"] != "param" || p.Items[0].Line != 3 {
		t.Errorf("items = %+v", p.Items)
	}
}

func TestLoadMissing(t *testing.T) {
	_, err := pack.Load(fstest.MapFS{}, "nope")
	if err == nil || err.Error() != ".cairn/packs/nope/pack.toml: pack file not found" {
		t.Errorf("err = %v", err)
	}
}

func TestMetadataFirstSourceWins(t *testing.T) {
	body := "[pack]\nname = \"p\"\n[[metadata.source]]\nkind = \"regex\"\nfields = { a = 'A=(\\w+)', b = 'B=(\\w+)' }\n[[metadata.source]]\nkind = \"regex\"\nfields = { a = 'A=\\w+ A=(\\w+)', c = 'C=(\\w+)' }\n"
	p, err := pack.Load(fstest.MapFS{pack.File("p"): {Data: []byte(body)}}, "p")
	if err != nil {
		t.Fatal(err)
	}
	got := p.Metadata(p.Input([]byte("A=1 A=2 B=3 C=4\n")))
	want := map[string]string{"a": "1", "b": "3", "c": "4"}
	if len(got) != 3 || got["a"] != want["a"] || got["b"] != want["b"] || got["c"] != want["c"] {
		t.Errorf("metadata = %v, want %v", got, want)
	}
}
