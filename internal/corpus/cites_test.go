package corpus_test

import (
	"reflect"
	"sort"
	"testing"

	"github.com/rfizzle/cairn/internal/corpus"
)

func TestCitedByIsTheInverseOfEdges(t *testing.T) {
	x := loadFixture(t).open(t, corpus.Config{}).Index
	want := map[string][]string{}
	for _, d := range x.Documents() {
		for _, e := range d.Edges(d.Contract) {
			want[e.To] = append(want[e.To], string(e.Kind)+" "+d.Path)
		}
	}
	got := map[string][]string{}
	for _, d := range x.Documents() {
		var prev string
		for _, c := range x.CitedBy(d.Path) {
			if c.From <= prev {
				t.Errorf("CitedBy(%s) is not sorted by From: %q after %q", d.Path, c.From, prev)
			}
			prev = c.From
			if len(c.Links) == 0 {
				t.Errorf("CitedBy(%s) from %s has no links", d.Path, c.From)
			}
			got[d.Path] = append(got[d.Path], string(c.Kind)+" "+c.From)
		}
	}
	for _, m := range []map[string][]string{want, got} {
		for _, v := range m {
			sort.Strings(v)
		}
	}
	if len(want) == 0 || !reflect.DeepEqual(got, want) {
		t.Errorf("CitedBy = %v\nwant the inverse of Edges %v", got, want)
	}
}

func TestCitedByFixtureCarriesSections(t *testing.T) {
	x := loadFixture(t).open(t, corpus.Config{}).Index
	var sections []string
	for _, c := range x.CitedBy("Standards/Release Process.md") {
		if c.From == "Standards/Code Review.md" {
			for _, l := range c.Links {
				sections = append(sections, l.Section)
			}
		}
	}
	if len(sections) == 0 {
		t.Error("Code Review cites Release Process with no section")
	}
}

const impactModel = `
[corpus]
exclude = ["README.md"]
`

func impactCorpus(t *testing.T) *corpus.Index {
	t.Helper()
	return corpusOf(t, impactModel, map[string]string{
		"Base.md": "# Base\n",
		// A and B cite Base; A also cites B, so B is at distance 1 and the
		// route through A does not move it.
		"A.md": "# A\n\n[Base](Base.md) [B](B.md)\n",
		"B.md": "# B\n\n[Base](Base.md)\n",
		// C cites A: distance 2 via A.
		"C.md": "# C\n\n[A](A.md)\n",
		// A cycle: E and F cite each other, and E cites C.
		"E.md": "# E\n\n[F](F.md) [C](C.md)\n",
		"F.md": "# F\n\n[E](E.md)\n",
		// Breakage makes no citation.
		"G.md": "# G\n\n[gone](Missing.md) [out](../x.md)\n",
	}).Index
}

func impactRows(im []corpus.Impacted) []string {
	var out []string
	for _, i := range im {
		s := i.From + " "
		s += string(rune('0' + i.Distance))
		if i.Via != "" {
			s += " via " + i.Via
		}
		out = append(out, s)
	}
	return out
}

func TestImpactDepthAndShortestDistance(t *testing.T) {
	x := impactCorpus(t)
	for _, c := range []struct {
		depth int
		want  []string
	}{
		{0, []string{"A.md 1", "B.md 1"}},
		{1, []string{"A.md 1", "B.md 1"}},
		{2, []string{"A.md 1", "B.md 1", "C.md 2 via A.md"}},
		{9, []string{"A.md 1", "B.md 1", "C.md 2 via A.md", "E.md 3 via C.md", "F.md 4 via E.md"}},
	} {
		if got := impactRows(x.Impact("Base.md", c.depth)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("depth %d: %q\nwant %q", c.depth, got, c.want)
		}
	}
}

func TestImpactCycleEnds(t *testing.T) {
	x := impactCorpus(t)
	// E cites C and F; F cites E. Walking from C reaches E, then F, and F's
	// citer E is the document already seen.
	got := impactRows(x.Impact("C.md", 50))
	want := []string{"E.md 1", "F.md 2 via E.md"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("impact of C = %q\nwant %q", got, want)
	}
	// The starting document is never listed, though F cites it.
	got = impactRows(x.Impact("E.md", 50))
	if want := []string{"F.md 1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("impact of E = %q\nwant %q", got, want)
	}
}

func TestImpactFollowsDerivesOnly(t *testing.T) {
	c := corpusOf(t, "[corpus]\nnavigation_sections = [\"See Also\"]\nexclude = [\"README.md\"]\n", map[string]string{
		"Base.md": "# Base\n",
		"Peer.md": "# Peer\n\n## See Also\n\n[Base](Base.md)\n",
		"Next.md": "# Next\n\n[Peer](Peer.md)\n",
		"Far.md":  "# Far\n\n## See Also\n\n[Next](Next.md)\n",
	})
	x := c.Index
	if got, want := impactRows(x.Impact("Base.md", 3)), []string{"Peer.md 1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("a related citer at depth 1: %q, want %q", got, want)
	}
	// Next cites Peer by derives, so it follows Peer; Far cites Next by a
	// related edge, which is shown at distance 1 of Next and not followed.
	if got, want := impactRows(x.Impact("Peer.md", 3)), []string{"Next.md 1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("impact of Peer: %q, want %q", got, want)
	}
	if got, want := impactRows(x.Impact("Next.md", 3)), []string{"Far.md 1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("impact of Next: %q, want %q", got, want)
	}
	if c := x.Impact("Far.md", 3); len(c) != 0 {
		t.Errorf("cited by nobody: %v", c)
	}
}

func TestCitedByIgnoresAmbiguousAndBrokenLinks(t *testing.T) {
	c := corpusOf(t, "[corpus]\npacks = [\"titles\"]\n", map[string]string{
		"a/One.md":  "# Shared\n",
		"b/Two.md":  "# Shared\n",
		"Citing.md": "# Citing\n\nSee [[Shared]] and [[Nobody]] and [[Citing]].\n",
	}, titlePack(t))
	for _, p := range []string{"a/One.md", "b/Two.md", "Citing.md"} {
		if got := c.Index.CitedBy(p); len(got) != 0 {
			t.Errorf("CitedBy(%s) = %+v, want none", p, got)
		}
	}
}

func TestCitedByListsARetiredCiter(t *testing.T) {
	c := corpusOf(t, "", map[string]string{
		"Base.md": "# Base\n",
		"Old.md":  "---\narchived: true\n---\n# Old\n\n[Base](Base.md)\n",
	})
	got := c.Index.CitedBy("Base.md")
	if len(got) != 1 || got[0].From != "Old.md" || !c.Index.Doc("Old.md").Retired {
		t.Errorf("CitedBy = %+v, retired %v", got, c.Index.Doc("Old.md").Retired)
	}
}
