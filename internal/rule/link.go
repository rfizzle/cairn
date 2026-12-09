package rule

import (
	"context"
	"fmt"
	"strings"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/corpus"
	"github.com/rfizzle/cairn/internal/finding"
	"github.com/rfizzle/cairn/internal/hash"
	"github.com/rfizzle/cairn/internal/model"
)

// The checks of a link rule. Each is also the id of the relationship rule
// the model implies for it.
const (
	CheckBroken     = "broken-link"
	CheckAmbiguous  = "ambiguous-link"
	CheckHierarchy  = "hierarchy-upward"
	CheckDerivation = "missing-derivation"
)

var linkChecks = []string{CheckBroken, CheckAmbiguous, CheckHierarchy, CheckDerivation}

// linkRule checks the links and edges of a document against the model.
//
// Parameter: check, one of broken-link (a link a resolver read names no
// document), ambiguous-link (a link names more than one document),
// hierarchy-upward (an edge, derives or related, to a later tier, or, when
// the type sets may_reference, to a type it does not list; orthogonal
// documents are exempt as source and as target) and missing-derivation (a
// must_reference entry no derives edge satisfies). The tier rule and
// may_reference come from the model, not from the item.
//
// Prepare adds one rule per check to every type of the model, in the
// relationships layer, unless the type's contract already has an item of
// that id. A link to a file that is not a document, and a link no resolver
// reads, is not checked.
//
// See docs/architecture.md#corpus-model-cairncairntoml and
// docs/architecture.md#dependency-edges.
type linkRule struct {
	base
	check string
	typ   model.Type
}

func buildLink(p *params, typ model.Type) Rule {
	r := &linkRule{base: p.base, typ: typ}
	r.check, _ = p.str("check", true)
	if r.check != "" && !contains(linkChecks, r.check) {
		p.fail("check", "%q is not %s", r.check, strings.Join(linkChecks, ", "))
	}
	return r
}

// relationshipRules are the link rules the model implies for a type, at the
// lowest bar. The architecture's structure bar lists "links resolve, tier
// direction, must-reference" and names no item for them, so they sit at the
// first bar of the model. See docs/architecture.md#corpus-model-cairncairntoml.
func relationshipRules(m model.Model, typ model.Type) []Prepared {
	bar := "none"
	if len(m.Bars) > 0 {
		bar = m.Bars[0].Name
	}
	out := make([]Prepared, 0, len(linkChecks))
	for _, check := range linkChecks {
		fields := map[string]any{"id": check, "type": TypeLink, "check": check, "bar": bar}
		switch check {
		case CheckHierarchy:
			if typ.MayReferenceSet {
				fields["may_reference"] = anyList(typ.MayReference)
			}
		case CheckDerivation:
			var must []string
			for _, alt := range typ.MustReference {
				must = append(must, strings.Join(alt, " | "))
			}
			fields["must_reference"] = anyList(must)
		}
		it := contract.Item{
			ID: check, Kind: contract.KindRule, Bar: bar, Fields: fields, Hash: hash.Item(fields),
			Origin: contract.Origin{Layer: LayerRelationships},
		}
		fbar, level := bar, "error"
		if bar == "none" {
			fbar, level = "", "note"
		}
		r := &linkRule{base: base{id: check, layer: LayerRelationships, bar: fbar, level: level}, check: check, typ: typ}
		out = append(out, Prepared{Rule: r, Item: it})
	}
	return out
}

func anyList(s []string) []any {
	out := make([]any, len(s))
	for i, v := range s {
		out[i] = v
	}
	return out
}

func (r *linkRule) Check(_ context.Context, d *corpus.Document, x *corpus.Index) []finding.Finding {
	switch r.check {
	case CheckBroken:
		return r.checkStatus(d, corpus.LinkBroken)
	case CheckAmbiguous:
		return r.checkStatus(d, corpus.LinkAmbiguous)
	case CheckHierarchy:
		return r.checkHierarchy(d, x)
	case CheckDerivation:
		return r.checkDerivation(d, x)
	}
	return nil
}

func (r *linkRule) checkStatus(d *corpus.Document, status corpus.LinkStatus) []finding.Finding {
	var out []finding.Finding
	for _, ln := range d.Links {
		if ln.Status != status {
			continue
		}
		if status == corpus.LinkBroken {
			out = append(out, r.finding(d, ln.Section, ln.Line, ln.Target,
				fmt.Sprintf("The link %q names no document.", ln.Target),
				"correct the link target, or remove the link"))
			continue
		}
		out = append(out, r.finding(d, ln.Section, ln.Line, ln.Target,
			fmt.Sprintf("The link %q names %d documents: %s.", ln.Target, len(ln.Targets), strings.Join(ln.Targets, ", ")),
			"link to one document by its path or id, or give the documents different titles"))
	}
	return out
}

func (r *linkRule) checkHierarchy(d *corpus.Document, x *corpus.Index) []finding.Finding {
	if d.Orthogonal || d.Tier == "" {
		return nil
	}
	var out []finding.Finding
	for _, e := range d.Edges(d.Contract) {
		t := x.Doc(e.To)
		if t == nil || t.Orthogonal || t.Tier == "" {
			continue
		}
		ln := e.Links[0]
		var detail string
		switch {
		case x.Rank(t.Tier) > x.Rank(d.Tier):
			detail = fmt.Sprintf("The %s document links to %s, a %s document of a later tier.", d.Tier, e.To, t.Tier)
		case r.typ.MayReferenceSet && !contains(r.typ.MayReference, t.Type):
			detail = mayReferenceDetail(d.Type, r.typ.MayReference, e.To, t.Type)
		default:
			continue
		}
		// One finding per upstream document: the matched text is its path,
		// so moving the link within the document keeps the fingerprint.
		out = append(out, r.finding(d, "", ln.Line, e.To, detail,
			"remove the link, or move it to a document of a tier and type that may reference it"))
	}
	return out
}

// mayReferenceDetail words a link to a type may_reference does not list. An
// empty list forbids every link to a typed document.
func mayReferenceDetail(from string, may []string, to, toType string) string {
	if len(may) == 0 {
		return fmt.Sprintf("A %s may not reference any other typed document; %s is a %s.", from, to, toType)
	}
	return fmt.Sprintf("A %s may reference only %s; %s is a %s.", from, strings.Join(may, ", "), to, toType)
}

func (r *linkRule) checkDerivation(d *corpus.Document, x *corpus.Index) []finding.Finding {
	if len(r.typ.MustReference) == 0 {
		return nil
	}
	have := map[string]bool{}
	for _, e := range d.Edges(d.Contract) {
		if e.Kind != corpus.Derives {
			continue
		}
		if t := x.Doc(e.To); t != nil {
			have[t.Type] = true
		}
	}
	var out []finding.Finding
	for _, alt := range r.typ.MustReference {
		ok := false
		for _, name := range alt {
			ok = ok || have[name]
		}
		if ok {
			continue
		}
		want := strings.Join(alt, " | ")
		out = append(out, r.finding(d, "", 0, want,
			fmt.Sprintf("The document has no derives edge to a %s.", strings.Join(alt, " or ")),
			fmt.Sprintf("link a %s from a body section of the document", strings.Join(alt, " or "))))
	}
	return out
}
