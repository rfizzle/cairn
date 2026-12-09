package gitx_test

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/rfizzle/cairn/internal/gitx"
	"github.com/rfizzle/cairn/internal/gitx/gitxtest"
)

func newFake() (gitx.Fake, gitxtest.Fixture) {
	g := gitx.Fake{
		Top:          "/repo",
		Files:        []string{"docs/new.md", "docs/a.md", ".gitignore", "docs/c.md", ".cairn/contracts/standard.toml", ".cairn/cairn.toml"},
		IgnoredPaths: []string{"build/"},
		MergeBases:   map[[2]string]string{{"main", "feature"}: "c1"},
		Changes: map[string][]gitx.Change{"c1": {
			{Kind: 'D', Path: "docs/gone.md"},
			{Kind: 'R', Path: "docs/c.md", OldPath: "docs/b.md", Similarity: 100},
			{Kind: 'M', Path: "docs/a.md"},
			{Kind: 'A', Path: "docs/new.md"},
		}},
		Trees: map[string]map[string]string{"c1": {
			".cairn/cairn.toml":              "[corpus]\n",
			".cairn/contracts/standard.toml": "[[item]]\nid = \"x\"\n",
			"docs/b.md":                      bodyB,
		}},
		Commits:     map[string]string{"docs/a.md": "c2"},
		RemoteNames: []string{"upstream", "origin"},
	}
	fx := gitxtest.Fixture{
		Root:    "/repo",
		Inside:  "/repo/docs",
		Outside: "/elsewhere",
		Tracked: []string{
			".cairn/cairn.toml", ".cairn/contracts/standard.toml", ".gitignore",
			"docs/a.md", "docs/c.md", "docs/new.md",
		},
		Candidates:    []string{"docs/a.md", "build/out.txt", "scratch.md"},
		WantIgnored:   []string{"build/out.txt"},
		MergeBaseA:    "main",
		MergeBaseB:    "feature",
		WantMergeBase: "c1",
		Base:          "c1",
		WantChanged: []gitx.Change{
			{Kind: 'M', Path: "docs/a.md"},
			{Kind: 'R', Path: "docs/c.md", OldPath: "docs/b.md", Similarity: 100},
			{Kind: 'D', Path: "docs/gone.md"},
			{Kind: 'A', Path: "docs/new.md"},
		},
		Files:       g.Trees["c1"],
		Dir:         ".cairn",
		WantDir:     []string{".cairn/cairn.toml", ".cairn/contracts/standard.toml"},
		Missing:     ".cairn/none.toml",
		CommitPath:  "docs/a.md",
		WantCommit:  "c2",
		WantRemotes: []string{"origin", "upstream"},
	}
	return g, fx
}

func TestFakeConformance(t *testing.T) {
	g, fx := newFake()
	gitxtest.Run(t, g, fx)
}

func TestFakeFS(t *testing.T) {
	g, _ := newFake()
	fsys := gitx.FS(g, "c1")
	if err := fstest.TestFS(fsys, ".cairn/cairn.toml", ".cairn/contracts/standard.toml", "docs/b.md"); err != nil {
		t.Error(err)
	}
	entries, err := fs.ReadDir(fsys, ".cairn")
	if err != nil || len(entries) != 2 || entries[0].Name() != "cairn.toml" || !entries[1].IsDir() {
		t.Errorf("ReadDir(.cairn) = %v, %v, want cairn.toml and contracts/", entries, err)
	}
	if _, err := fs.ReadFile(fsys, ".cairn"); err == nil {
		t.Error("ReadFile of a directory succeeded")
	}
	if _, err := fs.ReadFile(fsys, ".cairn/none.toml"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadFile of a missing file: error = %v, want fs.ErrNotExist", err)
	}
	if _, err := fs.ReadFile(gitx.FS(g, "no-such-ref"), "docs/b.md"); err == nil {
		t.Error("ReadFile at an unknown ref succeeded")
	}
}
