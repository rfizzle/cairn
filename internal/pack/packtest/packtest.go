// Package packtest holds the conformance suites for the interfaces of package
// pack: every MetadataSource and every Resolver runs the one suite for it,
// from its own tests. It also holds a map-backed Index, so a resolver can be
// tested without a corpus.
//
// See docs/architecture.md#1-file-formats.
package packtest

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/markdown"
	"github.com/rfizzle/cairn/internal/pack"
)

// SourceCase is one document and the fields a source must read from it. Want
// is the whole result: a field the source returns that Want lacks fails the
// case, and so does a missing one.
type SourceCase struct {
	Name string
	Raw  string
	Want map[string]string
}

// SourceFixture is what an implementation supplies to TestMetadataSource.
type SourceFixture struct {
	Kind  string // the kind the source must report
	Opts  markdown.Options
	Cases []SourceCase
}

// TestMetadataSource runs the contract of pack.MetadataSource against src. It
// must not be skipped or subset.
func TestMetadataSource(t *testing.T, src pack.MetadataSource, fx SourceFixture) {
	t.Helper()
	clauses := []struct {
		name string
		run  func(pack.MetadataSource, SourceFixture) []string
	}{
		{"Kind", sourceKind},
		{"Cases", sourceCases},
		{"Values", sourceValues},
		{"Deterministic", sourceDeterministic},
		{"Pure", sourcePure},
		{"Isolated", sourceIsolated},
		{"Empty", sourceEmpty},
	}
	for _, c := range clauses {
		t.Run(c.name, func(t *testing.T) {
			t.Helper()
			for _, msg := range c.run(src, fx) {
				t.Error(msg)
			}
		})
	}
}

func input(fx SourceFixture, raw string) pack.Input {
	return pack.NewInput([]byte(raw), fx.Opts)
}

func sourceKind(src pack.MetadataSource, fx SourceFixture) []string {
	if src.Kind() != fx.Kind {
		return []string{fmt.Sprintf("Kind() = %q, want %q", src.Kind(), fx.Kind)}
	}
	return nil
}

func sourceCases(src pack.MetadataSource, fx SourceFixture) []string {
	var out []string
	for _, c := range fx.Cases {
		got := src.Extract(input(fx, c.Raw))
		for _, k := range keys(c.Want) {
			if g, ok := got[k]; !ok {
				out = append(out, fmt.Sprintf("case %q: field %q missing, want %q", c.Name, k, c.Want[k]))
			} else if g != c.Want[k] {
				out = append(out, fmt.Sprintf("case %q: field %q = %q, want %q", c.Name, k, g, c.Want[k]))
			}
		}
		for _, k := range keys(got) {
			if _, ok := c.Want[k]; !ok {
				out = append(out, fmt.Sprintf("case %q: unexpected field %q = %q", c.Name, k, got[k]))
			}
		}
	}
	return out
}

func sourceValues(src pack.MetadataSource, fx SourceFixture) []string {
	var out []string
	for _, c := range fx.Cases {
		for k, v := range src.Extract(input(fx, c.Raw)) {
			if v == "" || v != strings.TrimSpace(v) {
				out = append(out, fmt.Sprintf("case %q: field %q = %q is empty or not trimmed", c.Name, k, v))
			}
		}
	}
	return out
}

func sourceDeterministic(src pack.MetadataSource, fx SourceFixture) []string {
	var out []string
	for _, c := range fx.Cases {
		a, b := src.Extract(input(fx, c.Raw)), src.Extract(input(fx, c.Raw))
		if !reflect.DeepEqual(a, b) {
			out = append(out, fmt.Sprintf("case %q: two calls gave %v and %v", c.Name, a, b))
		}
	}
	return out
}

func sourcePure(src pack.MetadataSource, fx SourceFixture) []string {
	var out []string
	for _, c := range fx.Cases {
		in := input(fx, c.Raw)
		before := input(fx, c.Raw)
		src.Extract(in)
		if !reflect.DeepEqual(in, before) {
			out = append(out, fmt.Sprintf("case %q: Extract changed its input", c.Name))
		}
	}
	return out
}

func sourceIsolated(src pack.MetadataSource, fx SourceFixture) []string {
	var out []string
	for _, c := range fx.Cases {
		first := src.Extract(input(fx, c.Raw))
		if first == nil {
			continue
		}
		for k := range first {
			first[k] = "changed by the caller"
		}
		first["extra"] = "added by the caller"
		if got := src.Extract(input(fx, c.Raw)); !reflect.DeepEqual(wantOrNil(got), wantOrNil(c.Want)) {
			out = append(out, fmt.Sprintf("case %q: the result of one call is shared with the next: %v", c.Name, got))
		}
	}
	return out
}

func sourceEmpty(src pack.MetadataSource, fx SourceFixture) []string {
	var out []string
	for _, raw := range []string{"", "\n", "# Title\n"} {
		if got := src.Extract(input(fx, raw)); len(got) != 0 {
			out = append(out, fmt.Sprintf("input %q gave fields %v, want none", raw, got))
		}
	}
	return out
}

func wantOrNil(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	return m
}

// ResolverCase is one link target and what a resolver must say of it.
type ResolverCase struct {
	Target  string
	Matched bool     // the resolver reads this shape of target
	Want    []string // the paths it names, sorted
}

// ResolverFixture is what an implementation supplies to TestResolver.
type ResolverFixture struct {
	Index pack.Index
	Cases []ResolverCase
}

// TestResolver runs the contract of pack.Resolver against r. It must not be
// skipped or subset.
func TestResolver(t *testing.T, r pack.Resolver, fx ResolverFixture) {
	t.Helper()
	clauses := []struct {
		name string
		run  func(pack.Resolver, ResolverFixture) []string
	}{
		{"Cases", resolverCases},
		{"Deterministic", resolverDeterministic},
		{"Unmatched", resolverUnmatched},
	}
	for _, c := range clauses {
		t.Run(c.name, func(t *testing.T) {
			t.Helper()
			for _, msg := range c.run(r, fx) {
				t.Error(msg)
			}
		})
	}
}

func resolverCases(r pack.Resolver, fx ResolverFixture) []string {
	var out []string
	for _, c := range fx.Cases {
		got, matched := r.Resolve(c.Target, fx.Index)
		if matched != c.Matched {
			out = append(out, fmt.Sprintf("target %q: matched = %v, want %v", c.Target, matched, c.Matched))
		}
		if !reflect.DeepEqual(wantList(got), wantList(c.Want)) {
			out = append(out, fmt.Sprintf("target %q: paths = %v, want %v", c.Target, got, c.Want))
		}
	}
	return out
}

func resolverDeterministic(r pack.Resolver, fx ResolverFixture) []string {
	var out []string
	for _, c := range fx.Cases {
		a, am := r.Resolve(c.Target, fx.Index)
		b, bm := r.Resolve(c.Target, fx.Index)
		if am != bm || !reflect.DeepEqual(a, b) {
			out = append(out, fmt.Sprintf("target %q: two calls gave %v and %v", c.Target, a, b))
		}
	}
	return out
}

// resolverUnmatched checks that a target the resolver does not read names no
// document.
func resolverUnmatched(r pack.Resolver, fx ResolverFixture) []string {
	var out []string
	for _, c := range fx.Cases {
		if got, matched := r.Resolve(c.Target, fx.Index); !matched && len(got) != 0 {
			out = append(out, fmt.Sprintf("target %q: not matched but named %v", c.Target, got))
		}
	}
	return out
}

func wantList(s []string) []string {
	if len(s) == 0 {
		return nil
	}
	return s
}

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Doc is one document of a fake Index.
type Doc struct {
	Path     string
	H1       string
	Metadata map[string]string
}

type index []Doc

// NewIndex returns an Index over docs, for tests of resolvers and of callers
// that need no corpus.
func NewIndex(docs ...Doc) pack.Index { return index(docs) }

func (x index) Lookup(field, key string, fold bool) []string {
	eq := func(a string) bool {
		if fold {
			return strings.EqualFold(a, key)
		}
		return a == key
	}
	var out []string
	for _, d := range x {
		var v string
		var ok bool
		switch {
		case field == pack.LookupPath:
			v, ok = d.Path, true
		case field == pack.LookupH1:
			v, ok = d.H1, d.H1 != ""
		case strings.HasPrefix(field, pack.LookupMetadata):
			v, ok = d.Metadata[strings.TrimPrefix(field, pack.LookupMetadata)]
		}
		if ok && eq(v) {
			out = append(out, d.Path)
		}
	}
	sort.Strings(out)
	return out
}
