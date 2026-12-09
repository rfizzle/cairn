package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/corpus"
	"github.com/rfizzle/cairn/internal/finding"
	"github.com/rfizzle/cairn/internal/model"
	"github.com/rfizzle/cairn/internal/rule"
)

// provenance is what --explain adds: for each item of d's contract, live or
// shadowed, the layer and file it came from and what replaced or disabled it.
// The live items come first, by layer, then the relationship rules the model
// implies, then the shadowed items. How the type was chosen is on the Type
// line of every check.
//
// See docs/architecture.md#commands.
func (w *workspace) provenance(d *corpus.Document) []finding.Provenance {
	layerRank := map[string]int{}
	for i, l := range w.layers(d) {
		layerRank[l] = i
	}
	live := append([]contract.Item(nil), d.Contract.Items...)
	sort.SliceStable(live, func(i, j int) bool { return layerRank[live[i].Layer] < layerRank[live[j].Layer] })
	var out []finding.Provenance
	for _, it := range live {
		out = append(out, provenanceOf(it))
	}
	for _, p := range w.rules.Rules(d.Type) {
		if p.Item.Layer == rule.LayerRelationships {
			pv := provenanceOf(p.Item)
			pv.File = model.File // the model implies these rules; no contract file declares them
			out = append(out, pv)
		}
	}
	for _, it := range d.Contract.Shadowed {
		out = append(out, provenanceOf(it))
	}
	return out
}

func provenanceOf(it contract.Item) finding.Provenance {
	bar := it.Bar
	if bar == "none" {
		bar = ""
	}
	return finding.Provenance{
		Kind: it.Kind, ID: it.ID, Bar: bar, Layer: it.Layer, File: it.File, Line: it.Line,
		ReplacedBy: originText(it.Replaced), DisabledBy: originText(it.Disabled),
	}
}

// originText is "<layer> <file>:<line>", the layer as the check heads it.
func originText(o *contract.Origin) string {
	if o == nil {
		return ""
	}
	layer := o.Layer
	if kind, name, ok := strings.Cut(layer, ":"); ok {
		layer = kind + ": " + name
	}
	file := o.File
	if o.Line > 0 {
		file = fmt.Sprintf("%s:%d", file, o.Line)
	}
	return layer + " " + file
}
