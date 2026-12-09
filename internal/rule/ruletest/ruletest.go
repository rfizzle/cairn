// Package ruletest is the conformance suite every rule type passes, and a
// helper that builds a corpus from a map of files for it.
//
// A rule is deterministic, every finding it makes is complete (rule, layer,
// document, message, fix, fingerprint, source), carries the bar of the item
// the rule was built from, and keeps its fingerprint when the document gains
// a blank line above the match, because no line number enters it.
//
// See docs/architecture.md#finding-format.
package ruletest

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/corpus"
	"github.com/rfizzle/cairn/internal/finding"
	"github.com/rfizzle/cairn/internal/gitx"
	"github.com/rfizzle/cairn/internal/model"
	"github.com/rfizzle/cairn/internal/pack"
	"github.com/rfizzle/cairn/internal/rule"
)

// Root is the root path Open gives the corpus. Nothing is read from it.
const Root = "/r"

// Corpus is a corpus built from files, with what built it.
type Corpus struct {
	*corpus.Corpus
	Model     model.Model
	Contracts contract.Set
}

// Fixture is what a rule's test supplies to the suite.
type Fixture struct {
	// Files are the corpus: root-relative path to text, documents and .cairn
	// files alike, every one tracked.
	Files map[string]string
	// Doc is the document checked. The rule must find something in it.
	Doc string
	// Layer and Bar are what every finding must name; Bar is "" for an
	// advisory rule.
	Layer, Bar string
}

// Open builds a corpus from files: the model, the packs it lists, the
// contracts and the documents, under a fake git that tracks every file.
func Open(files map[string]string) (*Corpus, error) {
	fsys := fstest.MapFS{}
	tracked := make([]string, 0, len(files))
	for p, s := range files {
		fsys[p] = &fstest.MapFile{Data: []byte(s)}
		tracked = append(tracked, p)
	}
	sort.Strings(tracked)
	m, err := model.Load(fsys)
	if err != nil {
		return nil, err
	}
	var packs []pack.Pack
	var layers []contract.PackLayer
	for _, name := range m.Corpus.Packs {
		p, err := pack.Load(fsys, name)
		if err != nil {
			return nil, err
		}
		packs = append(packs, p)
		layers = append(layers, p.Layer())
	}
	set, err := contract.Load(fsys, m, layers)
	if err != nil {
		return nil, err
	}
	c, err := corpus.Open(context.Background(), Root, gitx.Fake{Top: Root, Files: tracked},
		corpus.Config{FS: fsys, Model: m, Packs: packs, Contracts: set})
	if err != nil {
		return nil, err
	}
	return &Corpus{Corpus: c, Model: m, Contracts: set}, nil
}

// MustOpen is Open that fails the test on an error.
func MustOpen(t testing.TB, files map[string]string) *Corpus {
	t.Helper()
	c, err := Open(files)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// TestRule runs the contract against r, which was built from fx.Files.
// Every rule type calls it; it must not be skipped or subset.
func TestRule(t *testing.T, r rule.Rule, fx Fixture) {
	t.Helper()
	for _, clause := range verify(r, fx) {
		t.Run(clause.name, func(t *testing.T) {
			t.Helper()
			for _, msg := range clause.problems {
				t.Error(msg)
			}
		})
	}
}

// clause is one contract clause and what broke it.
type clause struct {
	name     string
	problems []string
}

// verify checks every clause and returns them all, broken or not, so the
// suite's own test can prove it fails a bad rule.
func verify(r rule.Rule, fx Fixture) []clause {
	ctx := context.Background()
	open := clause{name: "Open"}
	finds := clause{name: "Check/Finds"}
	determ := clause{name: "Check/Deterministic"}
	fields := clause{name: "Finding/Fields"}
	bar := clause{name: "Finding/Bar"}
	layer := clause{name: "Finding/Layer"}
	fp := clause{name: "Fingerprint/BlankLineAbove"}
	all := func() []clause { return []clause{open, finds, determ, fields, bar, layer, fp} }

	c, err := Open(fx.Files)
	if err != nil {
		open.problems = append(open.problems, fmt.Sprintf("the fixture does not open: %v", err))
		return all()
	}
	d := c.Index.Doc(fx.Doc)
	if d == nil {
		open.problems = append(open.problems, fmt.Sprintf("%s is not a document of the fixture", fx.Doc))
		return all()
	}
	if r.ID() == "" {
		fields.problems = append(fields.problems, "the rule has no id")
	}
	got := r.Check(ctx, d, c.Index)
	if len(got) == 0 {
		finds.problems = append(finds.problems, fmt.Sprintf("rule %s found nothing in %s; the fixture must provoke it", r.ID(), fx.Doc))
		return all()
	}
	if again := r.Check(ctx, d, c.Index); !reflect.DeepEqual(got, again) {
		determ.problems = append(determ.problems, fmt.Sprintf("two checks differ:\n%+v\n%+v", got, again))
	}
	for i, f := range got {
		for _, e := range []struct{ name, value string }{
			{"rule", f.Rule}, {"layer", f.Layer}, {"doc", f.Doc}, {"message", f.Message},
			{"fix", f.Fix}, {"fingerprint", f.Fingerprint}, {"source", f.Source},
		} {
			if e.value == "" {
				fields.problems = append(fields.problems, fmt.Sprintf("finding %d has no %s: %+v", i, e.name, f))
			}
		}
		if f.Doc != "" && f.Doc != fx.Doc {
			fields.problems = append(fields.problems, fmt.Sprintf("finding %d names doc %q, want %q", i, f.Doc, fx.Doc))
		}
		if f.Bar != fx.Bar {
			bar.problems = append(bar.problems, fmt.Sprintf("finding %d has bar %q, want %q from the item", i, f.Bar, fx.Bar))
		}
		if f.Layer != fx.Layer {
			layer.problems = append(layer.problems, fmt.Sprintf("finding %d has layer %q, want %q", i, f.Layer, fx.Layer))
		}
	}
	fp.problems = blankLine(ctx, r, fx, d, got)
	return all()
}

// blankLine inserts a blank line above the first finding's line, or after
// the H1 when it has none, and compares the fingerprints.
func blankLine(ctx context.Context, r rule.Rule, fx Fixture, d *corpus.Document, before []finding.Finding) []string {
	lines := strings.Split(fx.Files[fx.Doc], "\n")
	at := before[0].Region.Line - 1
	if at < 1 {
		at = d.Markdown.H1Line
	}
	if at < 0 || at > len(lines) {
		at = len(lines)
	}
	shifted := append(append(append([]string{}, lines[:at]...), ""), lines[at:]...)
	files := make(map[string]string, len(fx.Files))
	for k, v := range fx.Files {
		files[k] = v
	}
	files[fx.Doc] = strings.Join(shifted, "\n")
	c, err := Open(files)
	if err != nil {
		return []string{fmt.Sprintf("the shifted fixture does not open: %v", err)}
	}
	after := r.Check(ctx, c.Index.Doc(fx.Doc), c.Index)
	if a, b := prints(before), prints(after); !reflect.DeepEqual(a, b) {
		return []string{fmt.Sprintf("a blank line at line %d changed the fingerprints:\nbefore %v\nafter  %v", at+1, a, b)}
	}
	return nil
}

func prints(fs []finding.Finding) []string {
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = f.Fingerprint
	}
	sort.Strings(out)
	return out
}
