package cli

import (
	"io/fs"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/model"
	"github.com/rfizzle/cairn/internal/pack"
	"github.com/rfizzle/cairn/internal/rule"
)

// config is the model, the packs and the contracts of one tree, with the
// rules prepared from them.
type config struct {
	model     model.Model
	packs     []pack.Pack
	contracts contract.Set
	rules     *rule.Set
}

// loadConfig reads the model, the packs and the contracts from fsys, checks
// min_version and prepares the rules. Exec commands run in root. It stops at
// the first stage that fails; `validate` runs the same stages and goes on.
func loadConfig(fsys fs.FS, root string, env Env) (config, error) {
	m, err := model.Load(fsys)
	if err != nil {
		return config{}, err
	}
	if err := checkMinVersion(m.Cairn.MinVersion, binaryVersion(), env.Stderr); err != nil {
		return config{}, err
	}
	packs, layers, errs := loadPacks(fsys, m, true)
	if len(errs) > 0 {
		return config{}, errs[0]
	}
	set, err := contract.Load(fsys, m, layers)
	if err != nil {
		return config{}, err
	}
	rules, err := rule.Prepare(set, m, rule.Options{Root: root})
	if err != nil {
		return config{}, err
	}
	return config{model: m, packs: packs, contracts: set, rules: rules}, nil
}

// loadPacks loads every pack the model lists, in order. It returns one error
// per pack that fails: only the first when first is set, as loadConfig wants,
// all of them for `validate`.
func loadPacks(fsys fs.FS, m model.Model, first bool) ([]pack.Pack, []contract.PackLayer, []error) {
	packs := make([]pack.Pack, 0, len(m.Corpus.Packs))
	layers := make([]contract.PackLayer, 0, len(m.Corpus.Packs))
	var errs []error
	for _, name := range m.Corpus.Packs {
		p, err := pack.Load(fsys, name)
		if err != nil {
			errs = append(errs, err)
			if first {
				break
			}
			continue
		}
		packs = append(packs, p)
		layers = append(layers, p.Layer())
	}
	return packs, layers, errs
}
