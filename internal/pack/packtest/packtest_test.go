package packtest

import (
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/markdown"
	"github.com/rfizzle/cairn/internal/pack"
)

// fakeSource returns a fixed result, so each clause can be shown to fail.
type fakeSource struct {
	kind string
	out  map[string]string
}

func (s fakeSource) Kind() string                         { return s.kind }
func (s fakeSource) Extract(pack.Input) map[string]string { return s.out }

func TestSourceSuiteAcceptsAConformantSource(t *testing.T) {
	src := fakeSource{kind: "fake"}
	TestMetadataSource(t, src, SourceFixture{Kind: "fake", Cases: []SourceCase{{Name: "none", Raw: "# T\n"}}})
}

func TestSourceSuiteDetectsFailure(t *testing.T) {
	fx := SourceFixture{Kind: "fake", Opts: markdown.Options{}, Cases: []SourceCase{{Name: "c", Raw: "# T\n", Want: map[string]string{"id": "1"}}}}
	cases := []struct {
		name   string
		run    func(pack.MetadataSource, SourceFixture) []string
		src    pack.MetadataSource
		expect string
	}{
		{"kind", sourceKind, fakeSource{kind: "other"}, `Kind() = "other", want "fake"`},
		{"wrong value", sourceCases, fakeSource{out: map[string]string{"id": "2"}}, `case "c": field "id" = "2", want "1"`},
		{"missing", sourceCases, fakeSource{}, `case "c": field "id" missing, want "1"`},
		{"extra", sourceCases, fakeSource{out: map[string]string{"id": "1", "x": "y"}}, `unexpected field "x" = "y"`},
		{"untrimmed", sourceValues, fakeSource{out: map[string]string{"id": " 1"}}, `field "id" = " 1" is empty or not trimmed`},
		{"fields from nothing", sourceEmpty, fakeSource{out: map[string]string{"id": "1"}}, "want none"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := strings.Join(c.run(c.src, fx), "\n")
			if !strings.Contains(got, c.expect) {
				t.Errorf("messages = %q, want one containing %q", got, c.expect)
			}
		})
	}
}

// shared hands back one map every time.
type shared struct{ m map[string]string }

func (shared) Kind() string                           { return "fake" }
func (s shared) Extract(pack.Input) map[string]string { return s.m }

func TestSourceSuiteDetectsSharedResult(t *testing.T) {
	fx := SourceFixture{Kind: "fake", Cases: []SourceCase{{Name: "c", Raw: "# T\n", Want: map[string]string{"id": "1"}}}}
	if got := sourceIsolated(shared{m: map[string]string{"id": "1"}}, fx); len(got) == 0 {
		t.Error("a source that shares its result passed the Isolated clause")
	}
}

type fixedResolver struct {
	paths   []string
	matched bool
}

func (r fixedResolver) Resolve(string, pack.Index) ([]string, bool) { return r.paths, r.matched }

func TestResolverSuiteDetectsFailure(t *testing.T) {
	fx := ResolverFixture{Index: NewIndex(), Cases: []ResolverCase{{Target: "t", Matched: true, Want: []string{"a.md"}}}}
	got := strings.Join(resolverCases(fixedResolver{paths: []string{"b.md"}, matched: false}, fx), "\n")
	for _, want := range []string{`target "t": matched = false, want true`, `target "t": paths = [b.md], want [a.md]`} {
		if !strings.Contains(got, want) {
			t.Errorf("messages = %q, want one containing %q", got, want)
		}
	}
	if got := resolverUnmatched(fixedResolver{paths: []string{"a.md"}}, fx); len(got) == 0 {
		t.Error("a resolver that names a document for an unmatched target passed")
	}
}

func TestIndexLookup(t *testing.T) {
	idx := NewIndex(
		Doc{Path: "b.md", H1: "Alpha", Metadata: map[string]string{"id": "1"}},
		Doc{Path: "a.md", H1: "alpha", Metadata: map[string]string{"id": "2"}},
	)
	for _, c := range []struct {
		field, key string
		fold       bool
		want       string
	}{
		{"h1", "Alpha", false, "b.md"},
		{"h1", "Alpha", true, "a.md b.md"},
		{"metadata:id", "2", false, "a.md"},
		{"metadata:none", "2", false, ""},
		{"path", "b.md", false, "b.md"},
	} {
		if got := strings.Join(idx.Lookup(c.field, c.key, c.fold), " "); got != c.want {
			t.Errorf("Lookup(%q, %q, %v) = %q, want %q", c.field, c.key, c.fold, got, c.want)
		}
	}
}
