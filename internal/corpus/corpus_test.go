package corpus_test

import (
	"context"
	"io/fs"
	"os"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/corpus"
	"github.com/rfizzle/cairn/internal/gitx"
	"github.com/rfizzle/cairn/internal/model"
	"github.com/rfizzle/cairn/internal/pack"
	"github.com/rfizzle/cairn/internal/pack/packtest"
)

const handbook = "../../testdata/handbook"

// handbookFiles are the files of the fixture as git would track them.
func handbookFiles(t *testing.T) []string {
	t.Helper()
	var out []string
	err := fs.WalkDir(os.DirFS(handbook), ".", func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !e.IsDir() {
			out = append(out, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

type fixture struct {
	fsys  fs.FS
	model model.Model
	pack  pack.Pack
	set   contract.Set
	git   gitx.Fake
}

func loadFixture(t *testing.T) fixture {
	t.Helper()
	fsys := os.DirFS(handbook)
	m, err := model.Load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	p, err := pack.Load(fsys, "handbook")
	if err != nil {
		t.Fatal(err)
	}
	set, err := contract.Load(fsys, m, []contract.PackLayer{p.Layer()})
	if err != nil {
		t.Fatal(err)
	}
	return fixture{fsys: fsys, model: m, pack: p, set: set, git: gitx.Fake{Top: "/repo", Files: handbookFiles(t)}}
}

func (f fixture) open(t *testing.T, cfg corpus.Config) *corpus.Corpus {
	t.Helper()
	cfg.FS, cfg.Model, cfg.Packs, cfg.Contracts = f.fsys, f.model, []pack.Pack{f.pack}, f.set
	c, err := corpus.Open(context.Background(), "/repo", f.git, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func parseModel(t *testing.T, src string) model.Model {
	t.Helper()
	m, err := model.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestDiscoverFixture(t *testing.T) {
	f := loadFixture(t)
	d, err := corpus.Discover(context.Background(), "/repo", f.fsys, f.model, f.git, corpus.DiscoverOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Decisions/Pin Dependencies By Digest.md",
		"Decisions/Use One Database Per Service.md",
		"Glossary/Glossary.md",
		"Proposals/Adopt Trunk-Based Development.md",
		"Proposals/Introduce a Review Rota.md",
		"Runbooks/Restore a Database Backup.md",
		"Standards/Code Review.md",
		"Standards/Release Process.md",
		"Standards/Testing.md",
		"Values/Own What You Ship.md",
		"Values/Small Reversible Changes.md",
	}
	if !reflect.DeepEqual(d.Paths, want) {
		t.Errorf("paths = %q\nwant %q", d.Paths, want)
	}
	if !d.Git || len(d.Untracked) != 0 {
		t.Errorf("git = %v, untracked = %v", d.Git, d.Untracked)
	}
}

func TestDiscoverGlobs(t *testing.T) {
	m := parseModel(t, `[corpus]
include = ["**/*.md"]
exclude = ["Archive/**", "**/README.md"]
`)
	files := []string{
		"a.md", "README.md", "x/README.md", "x/y/z.md", "Archive/old.md", "Archive/deep/older.md",
		".github/template.md", "x/.hidden/q.md", ".notes.md", "notes.txt",
	}
	fsys := fstest.MapFS{}
	for _, p := range files {
		fsys[p] = &fstest.MapFile{Data: []byte("# T\n")}
	}
	d, err := corpus.Discover(context.Background(), "/r", fsys, m, gitx.Fake{Top: "/r", Files: files}, corpus.DiscoverOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{".notes.md", "a.md", "x/y/z.md"}
	if !reflect.DeepEqual(d.Paths, want) {
		t.Errorf("paths = %q, want %q", d.Paths, want)
	}
}

func TestDiscoverUntrackedAndNamed(t *testing.T) {
	m := parseModel(t, "[corpus]\nexclude = [\"README.md\"]\n")
	fsys := fstest.MapFS{
		"a.md":          {Data: []byte("# A\n")},
		"draft.md":      {Data: []byte("# Draft\n")},
		"README.md":     {Data: []byte("# Read me\n")},
		"build/out.md":  {Data: []byte("# Out\n")},
		".cache/c.md":   {Data: []byte("# C\n")},
		"deleted-later": {Data: []byte("x")},
	}
	g := gitx.Fake{Top: "/r", Files: []string{"README.md", "a.md", "gone.md"}, IgnoredPaths: []string{"build"}}
	ctx := context.Background()

	d, err := corpus.Discover(ctx, "/r", fsys, m, g, corpus.DiscoverOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(d.Paths, []string{"a.md"}) {
		t.Errorf("tracked only: paths = %q", d.Paths)
	}

	d, err = corpus.Discover(ctx, "/r", fsys, m, g, corpus.DiscoverOptions{Untracked: true})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(d.Paths, []string{"a.md", "draft.md"}) || !reflect.DeepEqual(d.Untracked, []string{"draft.md"}) {
		t.Errorf("--untracked: paths = %q, untracked = %q", d.Paths, d.Untracked)
	}

	named := []string{"draft.md", "build/out.md", "README.md", "missing.md", ".cache/c.md"}
	d, err = corpus.Discover(ctx, "/r", fsys, m, g, corpus.DiscoverOptions{Named: named})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(d.Paths, []string{"a.md", "draft.md"}) || !reflect.DeepEqual(d.Untracked, []string{"draft.md"}) {
		t.Errorf("named: paths = %q, untracked = %q", d.Paths, d.Untracked)
	}
	wantRejected := []corpus.Rejection{
		{Path: "build/out.md", Reason: corpus.ReasonIgnored},
		{Path: "README.md", Reason: corpus.ReasonExcluded},
		{Path: "missing.md", Reason: corpus.ReasonNotFound},
		{Path: ".cache/c.md", Reason: corpus.ReasonDotDir},
	}
	if !reflect.DeepEqual(d.Rejected, wantRejected) {
		t.Errorf("rejected = %+v\nwant %+v", d.Rejected, wantRejected)
	}
}

func TestDiscoverOutsideGit(t *testing.T) {
	m := parseModel(t, "")
	fsys := fstest.MapFS{
		"a.md":           {Data: []byte("# A\n")},
		"sub/b.md":       {Data: []byte("# B\n")},
		".git/x.md":      {Data: []byte("x")},
		"sub/.hide/c.md": {Data: []byte("x")},
	}
	for name, g := range map[string]gitx.Git{"no repository": gitx.Fake{}, "no git": nil} {
		d, err := corpus.Discover(context.Background(), "/r", fsys, m, g, corpus.DiscoverOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if d.Git || !reflect.DeepEqual(d.Paths, []string{"a.md", "sub/b.md"}) || len(d.Untracked) != 0 {
			t.Errorf("%s: git = %v, paths = %q, untracked = %q", name, d.Git, d.Paths, d.Untracked)
		}
	}
}

func TestTypesFixture(t *testing.T) {
	f := loadFixture(t)
	c := f.open(t, corpus.Config{})
	var got []string
	for _, d := range c.Index.Documents() {
		got = append(got, d.Path+" | "+d.Type+" | "+d.Tier+" | "+d.Match.String())
	}
	want := []string{
		`Decisions/Pin Dependencies By Digest.md | decision | applied | directory "Decisions"`,
		`Decisions/Use One Database Per Service.md | decision | applied | directory "Decisions"`,
		`Glossary/Glossary.md | glossary |  | directory "Glossary"`,
		`Proposals/Adopt Trunk-Based Development.md | proposal | applied | directory "Proposals"`,
		`Proposals/Introduce a Review Rota.md | proposal | applied | directory "Proposals"`,
		`Runbooks/Restore a Database Backup.md | runbook | applied | directory "Runbooks"`,
		`Standards/Code Review.md | standard | canonical | directory "Standards"`,
		`Standards/Release Process.md | standard | canonical | directory "Standards"`,
		`Standards/Testing.md | standard | canonical | directory "Standards"`,
		`Values/Own What You Ship.md | value | foundational | directory "Values"`,
		`Values/Small Reversible Changes.md | value | foundational | directory "Values"`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("types:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	g := c.Index.Doc("Glossary/Glossary.md")
	if !g.Orthogonal || c.Index.Doc("Standards/Testing.md").Orthogonal {
		t.Error("only the glossary is orthogonal")
	}
	if g.Contract.Type != "glossary" || c.Index.Doc("Standards/Testing.md").Contract.Type != "standard" {
		t.Error("contract not attached by type")
	}
	if c.Index.Rank("foundational") != 0 || c.Index.Rank("applied") != 2 || c.Index.Rank("") != -1 {
		t.Error("tier ranks")
	}
}

const resolveModel = `
[types.narrow]
tier = "a"
match = { path = "Proposals/**/Proposal.md" }

[types.broad]
tier = "a"
match = { directory = "Proposals" }

[types.adr]
tier = "a"
match = { path_regex = '^Decisions/ADR-\d{3} - .+\.md$' }

[types.postmortem]
tier = "a"
match = { filename = "Postmortem - *.md", h1 = "Postmortem: " }

[types.runbook]
tier = "a"
match = { h1_regex = '^(Runbook|Playbook): ' }

[types.record]
tier = "a"
match = { content_regex = '^\| Decision \| Status \|' }

[types.standard]
tier = "a"
match = { directory = "Standards" }

[tiers]
order = ["a"]
`

func TestResolve(t *testing.T) {
	m := parseModel(t, resolveModel)
	table := "| Decision | Status |\n"
	cases := []struct {
		path, h1, text string
		typ, match     string
	}{
		{"Proposals/x/Proposal.md", "", "", "narrow", `path "Proposals/**/Proposal.md"`},
		{"Proposals/Proposal.md", "", "", "narrow", `path "Proposals/**/Proposal.md"`},
		{"Proposals/x/Notes.md", "", "", "broad", `directory "Proposals"`},
		{"Decisions/ADR-001 - Use Go.md", "", "", "adr", `path_regex "^Decisions/ADR-\\d{3} - .+\\.md$"`},
		{"Decisions/ADR-1 - Use Go.md", "", "", contract.FallbackType, "no match"},
		{"Ops/Postmortem - Outage.md", "Postmortem: Outage", "", "postmortem", `filename "Postmortem - *.md", h1 "Postmortem: "`},
		{"Ops/Postmortem - Outage.md", "Outage", "", contract.FallbackType, "no match"},
		{"Ops/Restore.md", "Playbook: Restore", "", "runbook", `h1_regex "^(Runbook|Playbook): "`},
		{"Ops/r.md", "", "# R\n\n" + table, "record", `content_regex "^\\| Decision \\| Status \\|"`},
		{"Ops/late.md", "", strings.Repeat("x\n", 50) + table, contract.FallbackType, "no match"},
		{"Ops/edge.md", "", strings.Repeat("x\n", 49) + table, "record", `content_regex "^\\| Decision \\| Status \\|"`},
		{"Standards/Security/Keys.md", "", "", "standard", `directory "Standards"`},
		{"Standards-old/Keys.md", "", "", contract.FallbackType, "no match"},
		{"README.md", "", "", contract.FallbackType, "no match"},
	}
	for _, c := range cases {
		ty, match := corpus.Resolve(m, c.path, c.h1, c.text)
		if ty.Name != c.typ || match.String() != c.match {
			t.Errorf("%s: type %s (%s), want %s (%s)", c.path, ty.Name, match, c.typ, c.match)
		}
	}
	if ty, _ := corpus.Resolve(m, "README.md", "", ""); ty.Tier != "" {
		t.Errorf("fallback tier = %q", ty.Tier)
	}
}

func TestTypeOverride(t *testing.T) {
	f := loadFixture(t)
	rota := "Proposals/Introduce a Review Rota.md"
	c := f.open(t, corpus.Config{Type: "standard", Named: []string{rota}})
	d := c.Index.Doc(rota)
	if d.Type != "standard" || d.Tier != "canonical" || d.Match.String() != corpus.KeyOverride || d.Contract.Type != "standard" {
		t.Errorf("overridden = %s %s %s %s", d.Type, d.Tier, d.Match, d.Contract.Type)
	}
	if o := c.Index.Doc("Proposals/Adopt Trunk-Based Development.md"); o.Type != "proposal" {
		t.Errorf("an unnamed document took the override: %s", o.Type)
	}

	c = f.open(t, corpus.Config{Type: contract.FallbackType})
	for _, d := range c.Index.Documents() {
		if d.Type != contract.FallbackType || d.Tier != "" {
			t.Errorf("%s: %s with nothing named", d.Path, d.Type)
		}
	}

	_, err := corpus.Open(context.Background(), "/repo", f.git, corpus.Config{FS: f.fsys, Model: f.model, Type: "nope"})
	if err == nil || !strings.Contains(err.Error(), `"nope"`) {
		t.Errorf("unknown type: %v", err)
	}
}

func TestIndexLookup(t *testing.T) {
	f := loadFixture(t)
	x := f.open(t, corpus.Config{}).Index
	cases := []struct {
		field, key string
		fold       bool
		want       []string
	}{
		{"path", "Standards/Testing.md", false, []string{"Standards/Testing.md"}},
		{"path", "standards/testing.md", false, nil},
		{"path", "standards/testing.md", true, []string{"Standards/Testing.md"}},
		{"h1", "Code Review", false, []string{"Standards/Code Review.md"}},
		{"h1", "code review", false, nil},
		{"h1", "code review", true, []string{"Standards/Code Review.md"}},
		{"metadata:id", "2001", false, []string{"Standards/Code Review.md"}},
		{"metadata:id", "3002", false, []string{"Proposals/Introduce a Review Rota.md"}}, // header comment source
		{"metadata:owner", "Platform Team", false, []string{
			"Decisions/Pin Dependencies By Digest.md", "Decisions/Use One Database Per Service.md",
			"Proposals/Adopt Trunk-Based Development.md", "Proposals/Introduce a Review Rota.md", "Runbooks/Restore a Database Backup.md",
			"Standards/Code Review.md", "Standards/Release Process.md", "Standards/Testing.md",
		}},
		{"metadata:id", "9999", false, nil},
		{"metadata:nope", "1", false, nil},
	}
	for _, c := range cases {
		got := x.Lookup(c.field, c.key, c.fold)
		if len(got) == 0 && len(c.want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("Lookup(%s, %s, %v) = %q, want %q", c.field, c.key, c.fold, got, c.want)
		}
	}
}

func TestFixtureLinksAndEdges(t *testing.T) {
	f := loadFixture(t)
	x := f.open(t, corpus.Config{}).Index

	cr := x.Doc("Standards/Code Review.md")
	if len(cr.Links) != 14 {
		t.Errorf("Code Review has %d links, want 14", len(cr.Links))
	}
	for _, l := range cr.Links {
		if l.Status != corpus.LinkResolved {
			t.Errorf("Code Review line %d: %s is %s", l.Line, l.Target, l.Status)
		}
	}
	var got []string
	for _, e := range cr.Edges(cr.Contract) {
		got = append(got, string(e.Kind)+" "+e.To)
	}
	want := []string{
		"derives Glossary/Glossary.md",
		"derives Standards/Release Process.md",
		"derives Standards/Testing.md",
		"derives Values/Own What You Ship.md",
		"derives Values/Small Reversible Changes.md",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Code Review edges = %q\nwant %q", got, want)
	}

	tst := x.Doc("Standards/Testing.md")
	got = nil
	for _, e := range tst.Edges(tst.Contract) {
		got = append(got, string(e.Kind)+" "+e.To)
	}
	want = []string{
		"related Standards/Code Review.md",
		"related Standards/Release Process.md",
		"derives Values/Own What You Ship.md",
		"derives Values/Small Reversible Changes.md",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Testing edges = %q\nwant %q", got, want)
	}

	rota := x.Doc("Proposals/Introduce a Review Rota.md")
	if len(rota.Links) != 1 || !rota.Links[0].Wiki || rota.Links[0].Status != corpus.LinkResolved ||
		!reflect.DeepEqual(rota.Links[0].Targets, []string{"Standards/Code Review.md"}) {
		t.Errorf("wikilink = %+v", rota.Links)
	}
}

// corpusOf builds a corpus from files, all tracked, under a model and the
// contracts in the same map.
func corpusOf(t *testing.T, modelSrc string, files map[string]string, packs ...pack.Pack) *corpus.Corpus {
	t.Helper()
	fsys := fstest.MapFS{}
	var tracked []string
	for p, s := range files {
		fsys[p] = &fstest.MapFile{Data: []byte(s)}
		tracked = append(tracked, p)
	}
	m := parseModel(t, modelSrc)
	var layers []contract.PackLayer
	for _, p := range packs {
		layers = append(layers, p.Layer())
	}
	set, err := contract.Load(fsys, m, layers)
	if err != nil {
		t.Fatal(err)
	}
	c, err := corpus.Open(context.Background(), "/r", gitx.Fake{Top: "/r", Files: tracked},
		corpus.Config{FS: fsys, Model: m, Packs: packs, Contracts: set})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func titlePack(t *testing.T) pack.Pack {
	t.Helper()
	p, err := pack.Parse("p.toml", "titles", []byte(`[pack]
name = "titles"
[links]
wikilinks = true
[[resolver]]
match = '^([^/:]+)$'
lookup = "h1"
`))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAmbiguousTitle(t *testing.T) {
	c := corpusOf(t, "[corpus]\npacks = [\"titles\"]\n", map[string]string{
		"a/One.md":  "# Shared\n",
		"b/Two.md":  "# Shared\n",
		"Citing.md": "# Citing\n\nSee [[Shared]] and [[Citing]] and [[Nobody]].\n",
	}, titlePack(t))
	d := c.Index.Doc("Citing.md")
	if len(d.Links) != 3 {
		t.Fatalf("links = %+v", d.Links)
	}
	if l := d.Links[0]; l.Status != corpus.LinkAmbiguous || !reflect.DeepEqual(l.Targets, []string{"a/One.md", "b/Two.md"}) {
		t.Errorf("ambiguous link = %+v", l)
	}
	if l := d.Links[1]; l.Status != corpus.LinkResolved {
		t.Errorf("self link = %+v", l)
	}
	if l := d.Links[2]; l.Status != corpus.LinkBroken {
		t.Errorf("unknown title = %+v", l)
	}
	if e := d.Edges(d.Contract); len(e) != 0 {
		t.Errorf("an ambiguous, self or broken link made edges: %+v", e)
	}
}

const edgeModel = `
[corpus]
exclude = ["README.md"]

[tiers]
order = ["a"]

[types.standard]
tier = "a"
match = { directory = "Standards" }
`

func TestEdgesBySection(t *testing.T) {
	c := corpusOf(t, edgeModel, map[string]string{
		".cairn/contracts/standard.toml": `[contract]
type = "standard"
[[section]]
id = "values"
match = ["Values", "See Also"]
derivation = true
bar = "structure"
`,
		"README.md":      "# Readme\n",
		"Values/A.md":    "# A\n",
		"Values/B.md":    "# B\n",
		"Values/C.md":    "# C\n",
		"Values/D.md":    "# D\n",
		"Values/E.md":    "# E\n",
		"Standards/S.md": "# S\n\nLead [A](../Values/A.md).\n\n## Body\n\n[B](../Values/B.md) and [C](/Values/C.md#part).\n\n## Related\n\n- [D](../Values/D.md)\n- [B again](../Values/B.md)\n- [Me](S.md)\n\n## See Also\n\n- [E](../Values/E.md)\n\n## values\n\n[Site](https://example.com/x.md), [anchor](#body), [img](../pic.png), [readme](../README.md), [gone](../Values/Z.md), [out](../../x.md)\n",
	})
	d := c.Index.Doc("Standards/S.md")
	var got []string
	for _, e := range d.Edges(d.Contract) {
		got = append(got, string(e.Kind)+" "+e.To+" "+strings.Repeat("*", len(e.Links)))
	}
	want := []string{
		"derives Values/A.md *",
		"derives Values/B.md **", // a body link wins over the related one
		"derives Values/C.md *",
		"related Values/D.md *",
		"derives Values/E.md *", // a derivation section that is also a navigation heading
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("edges = %q\nwant %q", got, want)
	}

	status := map[string]corpus.LinkStatus{}
	for _, l := range d.Links {
		status[l.Text] = l.Status
	}
	wantStatus := map[string]corpus.LinkStatus{
		"Site": corpus.LinkExternal, "anchor": corpus.LinkExternal, "img": corpus.LinkExternal,
		"readme": corpus.LinkNotDocument, "gone": corpus.LinkBroken, "out": corpus.LinkBroken,
		"Me": corpus.LinkResolved,
	}
	for text, w := range wantStatus {
		if status[text] != w {
			t.Errorf("link %q: %s, want %s", text, status[text], w)
		}
	}

	// With no contract, no section is a derivation: See Also is navigation.
	var none []string
	for _, e := range d.Edges(contract.Contract{}) {
		if e.To == "Values/E.md" {
			none = append(none, string(e.Kind))
		}
	}
	if !reflect.DeepEqual(none, []string{"related"}) {
		t.Errorf("See Also without the contract = %v", none)
	}
}

func TestDefaultMetadataIsFrontMatter(t *testing.T) {
	c := corpusOf(t, "", map[string]string{
		"a.md": "---\nid: 7\nversion: 1.2\n---\n# A\n",
	})
	if got := c.Index.Doc("a.md").Metadata; got["id"] != "7" || got["version"] != "1.2" {
		t.Errorf("metadata = %v", got)
	}
}

func TestRelativeResolverSuite(t *testing.T) {
	// The built-in resolver, seen through an index of one document per
	// directory level, resolved from Standards/.
	c := corpusOf(t, "", map[string]string{
		"Standards/Code Review.md": "# Code Review\n",
		"Values/Small.md":          "# Small\n",
		"Top.md":                   "# Top\n",
		"Standards/From.md": "# From\n\n" +
			"[a](Code%20Review.md) [b](../Values/Small.md#x) [c](/Top.md) [d](../Top.md?q=1) " +
			"[e](Missing.md) [f](doc:1) [g](https://example.com/a.md) [h](pic.png) [i](../../Top.md)\n",
	})
	d := c.Index.Doc("Standards/From.md")
	want := map[string]struct {
		status  corpus.LinkStatus
		targets []string
	}{
		"a": {corpus.LinkResolved, []string{"Standards/Code Review.md"}},
		"b": {corpus.LinkResolved, []string{"Values/Small.md"}},
		"c": {corpus.LinkResolved, []string{"Top.md"}},
		"d": {corpus.LinkResolved, []string{"Top.md"}},
		"e": {corpus.LinkBroken, nil},
		"f": {corpus.LinkExternal, nil},
		"g": {corpus.LinkExternal, nil},
		"h": {corpus.LinkExternal, nil},
		"i": {corpus.LinkBroken, nil},
	}
	for _, l := range d.Links {
		w := want[l.Text]
		if l.Status != w.status || !reflect.DeepEqual(l.Targets, w.targets) {
			t.Errorf("link %s (%s): %s %v, want %s %v", l.Text, l.Target, l.Status, l.Targets, w.status, w.targets)
		}
	}

	// The same resolver passes the pack package's resolver suite.
	packtest.TestResolver(t, corpus.RelativeResolver("Standards"), packtest.ResolverFixture{
		Index: packtest.NewIndex(
			packtest.Doc{Path: "Standards/Code Review.md"},
			packtest.Doc{Path: "Values/Small.md"},
		),
		Cases: []packtest.ResolverCase{
			{Target: "Code%20Review.md", Matched: true, Want: []string{"Standards/Code Review.md"}},
			{Target: "../Values/Small.md#part", Matched: true, Want: []string{"Values/Small.md"}},
			{Target: "Missing.md", Matched: true},
			{Target: "doc:1"},
			{Target: "https://example.com/a.md"},
			{Target: "#anchor"},
			{Target: "pic.png"},
		},
	})
}
