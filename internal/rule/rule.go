package rule

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/corpus"
	"github.com/rfizzle/cairn/internal/finding"
	"github.com/rfizzle/cairn/internal/markdown"
	"github.com/rfizzle/cairn/internal/model"
)

// Rule is one deterministic check. Check reads the document and the index and
// nothing else, and returns the same findings for the same input.
type Rule interface {
	ID() string
	Check(ctx context.Context, d *corpus.Document, x *corpus.Index) []finding.Finding
}

// The rule types.
const (
	TypeHeader  = "header"
	TypeSection = "section"
	TypePattern = "pattern"
	TypeField   = "field"
	TypeLink    = "link"
	TypeUnique  = "unique"
	TypeExec    = "exec"
)

// LayerRelationships is the layer of the relationship rules the model
// implies, which no contract file declares.
const LayerRelationships = "relationships"

// Source is the source of every finding a rule makes.
const Source = "deterministic"

// Options is what Prepare needs besides the contracts and the model.
type Options struct {
	// Root is the repository root: the working directory of exec commands,
	// and the directory a relative command path is read from.
	Root string
	// Env holds extra KEY=value entries for exec commands, on top of the
	// minimal environment they always get.
	Env []string
}

// Prepared is one rule of a type with the item it was built from.
type Prepared struct {
	Rule Rule
	// Item is the contract item. A relationship rule the model implies has
	// an item made here, with Origin.Layer LayerRelationships and no file.
	Item contract.Item
}

// Set is the prepared rules of every type.
type Set struct {
	bars   map[string]int
	packs  []string
	byType map[string][]Prepared
}

// Prepare builds the rules of every type in set. Every problem is returned
// as one error joining a *contract.Error per problem, each named once even
// when the item is in the contract of several types.
func Prepare(set contract.Set, m model.Model, opts Options) (*Set, error) {
	s := &Set{bars: map[string]int{}, packs: m.Corpus.Packs, byType: map[string][]Prepared{}}
	for i, b := range m.Bars {
		s.bars[b.Name] = i
	}
	sections := map[string]bool{}
	for _, name := range set.Types() {
		for _, it := range set.For(name).Of(contract.KindSection) {
			sections[it.ID] = true
		}
	}
	var errs []error
	seen := map[string]bool{}
	for _, name := range set.Types() {
		c := set.For(name)
		typ, hasType := modelType(m, name)
		b := builder{c: c, typ: typ, opts: opts, sections: sections}
		var rules []Prepared
		ids := map[string]bool{}
		for _, it := range c.Items {
			if it.Kind == contract.KindCriterion {
				if err := b.checkCriterion(it); err != nil && !seen[err.Error()] {
					seen[err.Error()] = true
					errs = append(errs, err)
				}
				continue
			}
			r, err := b.build(it)
			if err != nil {
				if !seen[err.Error()] {
					seen[err.Error()] = true
					errs = append(errs, err)
				}
				continue
			}
			ids[it.ID] = true
			rules = append(rules, Prepared{Rule: r, Item: it})
		}
		// The fallback type has no relationships check.
		// See docs/architecture.md#2-type-resolution.
		if hasType {
			for _, p := range relationshipRules(m, typ) {
				if !ids[p.Item.ID] {
					rules = append(rules, p)
				}
			}
		}
		s.byType[name] = rules
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return s, nil
}

func modelType(m model.Model, name string) (model.Type, bool) {
	for _, t := range m.Types {
		if t.Name == name {
			return t, true
		}
	}
	return model.Type{}, false
}

// Rules returns the prepared rules of a type in contract order, the
// relationship rules last. A name the set does not hold gets the rules of the
// fallback type.
func (s *Set) Rules(typeName string) []Prepared {
	if r, ok := s.byType[typeName]; ok {
		return r
	}
	return s.byType[contract.FallbackType]
}

// Check runs the rules of d's type that belong to bar or a lower one, and
// the advisory ones, and returns their findings grouped by layer: universal,
// the packs in corpus.packs order, tier, type, relationships. Within a layer
// the findings keep rule order, then the order each rule found them in. An
// empty bar runs every rule; a bar the model does not define is an error.
//
// See docs/architecture.md#5-bars-attestation-and-the-ratchet.
func (s *Set) Check(ctx context.Context, d *corpus.Document, x *corpus.Index, bar string) ([]finding.Finding, error) {
	limit := len(s.bars)
	if bar != "" {
		r, ok := s.bars[bar]
		if !ok {
			return nil, fmt.Errorf("rule: %q is not a bar of the model", bar)
		}
		limit = r
	}
	var out []finding.Finding
	for _, p := range s.Rules(d.Type) {
		if p.Item.Bar != "none" && s.bars[p.Item.Bar] > limit {
			continue
		}
		out = append(out, p.Rule.Check(ctx, d, x)...)
	}
	sort.SliceStable(out, func(i, j int) bool { return s.layerRank(out[i].Layer) < s.layerRank(out[j].Layer) })
	return out, nil
}

// layerRank orders the layers as the merge does, relationships last.
func (s *Set) layerRank(layer string) int {
	kind, name, _ := strings.Cut(layer, ":")
	switch kind {
	case contract.LayerUniversal:
		return 0
	case contract.LayerPack:
		for i, p := range s.packs {
			if p == name {
				return 1 + i
			}
		}
		return 1 + len(s.packs)
	case contract.LayerTier:
		return 2 + len(s.packs)
	case contract.LayerType:
		return 3 + len(s.packs)
	}
	return 4 + len(s.packs)
}

// base is what every rule takes from its item.
type base struct {
	id, layer, bar, level, message, fix string
}

func (b base) ID() string { return b.id }

// finding makes one finding. section is the heading the finding is in, ""
// for none; text is the matched text before normalisation; detail is the
// sentence that says what was found, after the item's message; fix is the
// default when the item names none.
func (b base) finding(d *corpus.Document, section string, line int, text, detail, fix string) finding.Finding {
	return b.findingAs(b.id, d, section, line, text, detail, fix)
}

func (b base) findingAs(ruleID string, d *corpus.Document, section string, line int, text, detail, fix string) finding.Finding {
	msg := detail
	if b.message != "" {
		msg = strings.TrimSpace(b.message + " " + detail)
	}
	if b.fix != "" {
		fix = b.fix
	}
	return finding.Finding{
		Rule:        ruleID,
		Layer:       b.layer,
		Bar:         b.bar,
		Level:       b.level,
		Doc:         d.Path,
		Region:      finding.Region{Section: section, Line: line},
		Message:     msg,
		Fix:         fix,
		Fingerprint: finding.Fingerprint(d.Path, ruleID, section, markdown.Normalize(text)),
		Source:      Source,
	}
}

// headingOf returns the heading of the H2 section holding line n, "" for the
// lead section or outside every section.
func headingOf(d *corpus.Document, n int) string {
	for _, s := range d.Markdown.Sections {
		if n >= s.Start && n <= s.End {
			return s.Heading
		}
	}
	return ""
}

// bodyStart is the line of the first body line of a section.
func bodyStart(s markdown.Section) int {
	if s.Heading == "" {
		return s.Start
	}
	return s.Start + 1
}
