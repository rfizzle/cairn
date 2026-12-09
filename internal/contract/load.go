package contract

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/rfizzle/cairn/internal/model"
)

// Load reads every contract file under Dir in fsys and merges the layers for
// each type of m, and for the fallback type. A missing file is an empty layer;
// a file no type or tier claims, a bad key and a disable that names nothing
// are errors. All problems are returned as one error joining every *Error.
//
// packs holds one entry for each name in m.Corpus.Packs, in any order; the
// merge uses the order of the model.
func Load(fsys fs.FS, m model.Model, packs []PackLayer) (Set, error) {
	var errs []error
	bars := map[string]bool{}
	for _, b := range m.Bars {
		bars[b.Name] = true
	}

	// The layers that do not depend on the type.
	byPack := map[string]PackLayer{}
	for _, p := range packs {
		byPack[p.Name] = p
	}
	known := map[string]bool{}
	for _, n := range m.Corpus.Packs {
		known[n] = true
		if _, ok := byPack[n]; !ok {
			errs = append(errs, &Error{File: model.File, Key: "corpus.packs", Msg: fmt.Sprintf("pack %q is listed but was not loaded", n)})
		}
	}
	for _, p := range packs {
		if !known[p.Name] {
			errs = append(errs, &Error{File: p.File, Msg: fmt.Sprintf("pack %q is not in corpus.packs", p.Name)})
		}
	}

	universal := readLayer(fsys, Dir+"/universal.toml", LayerUniversal, "", bars, &errs)
	var packLayers []*layer
	for _, n := range m.Corpus.Packs {
		if p, ok := byPack[n]; ok {
			packLayers = append(packLayers, packLayer(p, bars, &errs))
		}
	}

	tiers := map[string]*layer{}
	tierSet := map[string]bool{}
	for _, t := range m.Tiers.Order {
		tierSet[t] = true
		tiers[t] = readLayer(fsys, Dir+"/tiers/"+t+".toml", LayerTier+":"+t, "", bars, &errs)
	}
	typeNames := []string{}
	typeSet := map[string]bool{FallbackType: true}
	for _, t := range m.Types {
		typeNames = append(typeNames, t.Name)
		typeSet[t.Name] = true
	}
	typeNames = append(typeNames, FallbackType)
	typeLayers := map[string]*layer{}
	for _, n := range typeNames {
		typeLayers[n] = readLayer(fsys, Dir+"/"+n+".toml", LayerType+":"+n, n, bars, &errs)
	}
	strayFiles(fsys, Dir, "universal", typeSet, "a type of cairn.toml", &errs)
	strayFiles(fsys, Dir+"/tiers", "", tierSet, "a tier of tiers.order", &errs)

	set := Set{byType: map[string]Contract{}, order: typeNames}
	var mergeErrs []error
	for _, t := range m.Types {
		layers := []*layer{universal}
		layers = append(layers, packLayers...)
		if t.Tier != "" {
			layers = append(layers, tiers[t.Tier])
		}
		layers = append(layers, typeLayers[t.Name])
		set.byType[t.Name] = merge(t.Name, layers, &mergeErrs)
	}
	layers := append([]*layer{universal}, packLayers...)
	set.byType[FallbackType] = merge(FallbackType, append(layers, typeLayers[FallbackType]), &mergeErrs)

	errs = append(errs, dedupe(mergeErrs)...)
	if len(errs) > 0 {
		return Set{}, errors.Join(errs...)
	}
	return set, nil
}

// readLayer reads one optional contract file. A missing file gives a nil layer.
func readLayer(fsys fs.FS, file, layerName, wantType string, bars map[string]bool, errs *[]error) *layer {
	src, err := fs.ReadFile(fsys, file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		*errs = append(*errs, &Error{File: file, Msg: err.Error()})
		return nil
	}
	l, perrs := parseFile(file, layerName, src, wantType, bars)
	*errs = append(*errs, perrs...)
	return l
}

func packLayer(p PackLayer, bars map[string]bool, errs *[]error) *layer {
	rep := &reporter{file: p.File}
	l := &layer{origin: Origin{Layer: LayerPack + ":" + p.Name, File: p.File}}
	seen := map[string]bool{}
	for _, raw := range p.Items {
		it, ok := buildItem(rep, raw.Kind, raw.Fields, raw.Line, func(string) int { return raw.Line }, bars)
		if !ok {
			continue
		}
		it.Origin = Origin{Layer: l.origin.Layer, File: p.File, Line: raw.Line}
		k := it.Kind + "\x00" + it.ID
		if seen[k] {
			rep.add(raw.Line, it.Kind+".id", "%s %q is defined twice in this pack", it.Kind, it.ID)
			continue
		}
		seen[k] = true
		l.items = append(l.items, it)
	}
	*errs = append(*errs, rep.errs...)
	return l
}

// strayFiles reports a .toml file in dir that names nothing in want. skip is a
// file name, without extension, that is always allowed.
func strayFiles(fsys fs.FS, dir, skip string, want map[string]bool, what string, errs *[]error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return // absent folder
	}
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".toml")
		if e.IsDir() || !ok || name == skip || want[name] {
			continue
		}
		*errs = append(*errs, &Error{File: path.Join(dir, e.Name()), Msg: fmt.Sprintf("%q is not %s", name, what)})
	}
}

// merge folds the layers, earliest first, into one contract. A nil layer is an
// absent file.
func merge(typeName string, layers []*layer, errs *[]error) Contract {
	c := Contract{Type: typeName}
	index := map[string]int{} // kind\x00id to position in c.Items
	for _, l := range layers {
		if l == nil {
			continue
		}
		c.Files = append(c.Files, l.origin.File)
		by := l.origin
		for _, d := range l.disable {
			by.Line = d.line
			hit := false
			var live []Item
			for _, it := range c.Items {
				if it.ID != d.id {
					live = append(live, it)
					continue
				}
				hit = true
				o := by
				it.Disabled = &o
				c.Shadowed = append(c.Shadowed, it)
			}
			if !hit {
				*errs = append(*errs, &Error{File: l.origin.File, Line: d.line, Key: "contract.disable",
					Msg: fmt.Sprintf("no item %q in an earlier layer", d.id)})
				continue
			}
			c.Items = live
			index = map[string]int{}
			for i, it := range c.Items {
				index[it.Kind+"\x00"+it.ID] = i
			}
		}
		for _, it := range l.items {
			k := it.Kind + "\x00" + it.ID
			if i, ok := index[k]; ok {
				old := c.Items[i]
				o := it.Origin
				old.Replaced = &o
				c.Shadowed = append(c.Shadowed, old)
				c.Items[i] = it
				continue
			}
			index[k] = len(c.Items)
			c.Items = append(c.Items, it)
		}
		if l.origin.Layer == LayerType+":"+typeName {
			c.Purpose = l.purpose
			c.Authoring = l.authoring
		}
	}
	return c
}

// dedupe drops repeated errors: a universal or tier file is merged into many
// types and would report the same problem for each.
func dedupe(errs []error) []error {
	seen := map[string]bool{}
	var out []error
	for _, e := range errs {
		if !seen[e.Error()] {
			seen[e.Error()] = true
			out = append(out, e)
		}
	}
	return out
}
