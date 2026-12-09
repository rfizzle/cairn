package gitxtest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/gitx"
)

// recorder is a testing.TB that records failures instead of failing.
type recorder struct {
	testing.TB
	msgs []string
}

func (r *recorder) Helper()                   {}
func (r *recorder) Errorf(f string, a ...any) { r.msgs = append(r.msgs, fmt.Sprintf(f, a...)) }

func fixture() (gitx.Fake, Fixture) {
	g := gitx.Fake{
		Top:          "/repo",
		Files:        []string{"a.md", "b.md"},
		IgnoredPaths: []string{"build"},
		MergeBases:   map[[2]string]string{{"x", "y"}: "m"},
		Changes:      map[string][]gitx.Change{"m": {{Kind: 'M', Path: "a.md"}}},
		Trees:        map[string]map[string]string{"m": {"d/f": "body"}},
		Commits:      map[string]string{"a.md": "h"},
		RemoteNames:  []string{"origin"},
	}
	return g, Fixture{
		Root: "/repo", Inside: "/repo/d", Outside: "/other",
		Tracked:    []string{"a.md", "b.md"},
		Candidates: []string{"a.md", "build/o"}, WantIgnored: []string{"build/o"},
		MergeBaseA: "x", MergeBaseB: "y", WantMergeBase: "m",
		Base: "m", WantChanged: []gitx.Change{{Kind: 'M', Path: "a.md"}},
		Files: map[string]string{"d/f": "body"}, Dir: "d", WantDir: []string{"d/f"}, Missing: "d/none",
		CommitPath: "a.md", WantCommit: "h",
		WantRemotes: []string{"origin"},
	}
}

func TestSuiteAcceptsFake(t *testing.T) {
	g, fx := fixture()
	Run(t, g, fx)
}

// A wrong expectation must fail, and the message must carry the call, the
// value the implementation gave and the value the fixture wanted.
func TestSuiteDetectsMismatch(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Fixture)
		clause func(testing.TB, gitx.Git, Fixture)
		want   []string
	}{
		{"tracked", func(f *Fixture) { f.Tracked = []string{"a.md"} }, tracked, []string{"Tracked", `"a.md" "b.md"`, `"a.md"`}},
		{"changed", func(f *Fixture) { f.WantChanged[0].Kind = 'A' }, changed, []string{"Changed", "Kind:77", "Kind:65"}},
		{"merge base", func(f *Fixture) { f.WantMergeBase = "z" }, mergeBase, []string{"MergeBase", `"m"`, `"z"`}},
		{"show", func(f *Fixture) { f.Files = map[string]string{"d/f": "other"} }, show, []string{"Show", `"body"`, `"other"`}},
		{"last commit", func(f *Fixture) { f.WantCommit = "q" }, lastCommit, []string{"LastCommit", `"h"`, `"q"`}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g, fx := fixture()
			fx.WantChanged = append([]gitx.Change(nil), fx.WantChanged...)
			c.mutate(&fx)
			r := &recorder{TB: t}
			c.clause(r, g, fx)
			if len(r.msgs) == 0 {
				t.Fatal("suite accepted a wrong expectation")
			}
			for _, w := range c.want {
				if !strings.Contains(r.msgs[0], w) {
					t.Errorf("message %q does not contain %q", r.msgs[0], w)
				}
			}
		})
	}
}
