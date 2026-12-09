package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/corpus"
	"github.com/rfizzle/cairn/internal/gitx"
	"github.com/rfizzle/cairn/internal/hash"
	"github.com/rfizzle/cairn/internal/model"
	"github.com/rfizzle/cairn/internal/pack"
	"github.com/rfizzle/cairn/internal/rule"
	"github.com/rfizzle/cairn/internal/state"
)

// workspace is a repository opened for a command: the model, the corpus
// loaded and indexed, and the rules prepared.
type workspace struct {
	root      string
	model     model.Model
	packs     []pack.Pack
	contracts contract.Set
	corpus    *corpus.Corpus
	rules     *rule.Set
}

// openOptions widens what openWorkspace loads.
type openOptions struct {
	named     []string // root-relative paths named on the command line
	untracked bool     // --untracked
	typ       string   // --type
}

// repoRoot is the repository holding env.Dir, or env.Dir itself outside a
// repository, with the git to ask about it (nil outside one).
func repoRoot(ctx context.Context, env Env) (string, gitx.Git, error) {
	if env.Git == nil {
		return env.Dir, nil, nil
	}
	root, err := env.Git.TopLevel(ctx, env.Dir)
	switch {
	case errors.Is(err, gitx.ErrNotRepo):
		return env.Dir, nil, nil
	case err != nil:
		return "", nil, err
	}
	return root, env.Git, nil
}

// openWorkspace loads the model, the packs and the contracts of the
// repository holding env.Dir, prepares the rules and opens the corpus. named
// are root-relative paths named on the command line.
func openWorkspace(ctx context.Context, env Env, named []string) (*workspace, error) {
	return openWorkspaceWith(ctx, env, openOptions{named: named})
}

// openWorkspaceWith is openWorkspace with --untracked and --type.
func openWorkspaceWith(ctx context.Context, env Env, opts openOptions) (*workspace, error) {
	root, g, err := repoRoot(ctx, env)
	if err != nil {
		return nil, err
	}
	fsys := os.DirFS(root)
	cfg, err := loadConfig(fsys, root, env)
	if err != nil {
		return nil, err
	}
	c, err := corpus.Open(ctx, root, g, corpus.Config{
		FS: fsys, Model: cfg.model, Packs: cfg.packs, Contracts: cfg.contracts,
		Named: opts.named, Untracked: opts.untracked, Type: opts.typ,
	})
	if err != nil {
		return nil, err
	}
	if !c.Git {
		fmt.Fprintln(env.Stderr, "cairn: not a git repository: .gitignore is not honoured, commit fields are empty")
	}
	return &workspace{root: root, model: cfg.model, packs: cfg.packs, contracts: cfg.contracts, corpus: c, rules: cfg.rules}, nil
}

// openWorkspaceAt opens the documents of the working tree under the model,
// packs and contracts of ref, read through git: what `ci` judges a change
// against, so the change cannot weaken a rule and pass under it in one step.
// Only tracked documents are loaded, from the working tree under root.
//
// See docs/architecture.md#ci-job.
func openWorkspaceAt(ctx context.Context, env Env, root string, g gitx.Git, ref string) (*workspace, error) {
	cfg, err := loadConfig(gitx.FSAt(g, root, ref), root, env)
	if err != nil {
		return nil, fmt.Errorf("at %s: %w", ref, err)
	}
	c, err := corpus.Open(ctx, root, g, corpus.Config{
		FS: os.DirFS(root), Model: cfg.model, Packs: cfg.packs, Contracts: cfg.contracts,
	})
	if err != nil {
		return nil, err
	}
	return &workspace{root: root, model: cfg.model, packs: cfg.packs, contracts: cfg.contracts, corpus: c, rules: cfg.rules}, nil
}

// config is the model, the packs and the contracts of one tree, with the
// rules prepared from them.
type config struct {
	model     model.Model
	packs     []pack.Pack
	contracts contract.Set
	rules     *rule.Set
}

// loadConfig reads the model, the packs and the contracts from fsys, checks
// min_version and prepares the rules. Exec commands run in root.
func loadConfig(fsys fs.FS, root string, env Env) (config, error) {
	m, err := model.Load(fsys)
	if err != nil {
		return config{}, err
	}
	if err := checkMinVersion(m.Cairn.MinVersion, binaryVersion(), env.Stderr); err != nil {
		return config{}, err
	}
	packs := make([]pack.Pack, 0, len(m.Corpus.Packs))
	layers := make([]contract.PackLayer, 0, len(m.Corpus.Packs))
	for _, name := range m.Corpus.Packs {
		p, err := pack.Load(fsys, name)
		if err != nil {
			return config{}, err
		}
		packs = append(packs, p)
		layers = append(layers, p.Layer())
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

// barNames are the bars of the model, lowest first.
func (w *workspace) barNames() []string {
	out := make([]string, len(w.model.Bars))
	for i, b := range w.model.Bars {
		out[i] = b.Name
	}
	return out
}

// items are the rules and criteria of a document's contract: the prepared
// rules, the relationship rules the model implies included, then the
// criteria.
func (w *workspace) items(d *corpus.Document) []contract.Item {
	var out []contract.Item
	for _, p := range w.rules.Rules(d.Type) {
		out = append(out, p.Item)
	}
	return append(out, d.Contract.Of(contract.KindCriterion)...)
}

// rejection says why a named path is not a document.
func (w *workspace) rejection(p string) string {
	for _, r := range w.corpus.Rejected {
		if r.Path == p {
			return r.Reason
		}
	}
	return "not a document of the corpus"
}

// rootRelative turns a path from the command line, relative to env.Dir or
// absolute, into a slash-separated path relative to root.
func rootRelative(env Env, root, arg string) (string, error) {
	abs := arg
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(env.Dir, arg)
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return "", err
	}
	rel = filepath.ToSlash(rel)
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return "", fmt.Errorf("%s is outside the repository", arg)
	}
	return rel, nil
}

// loadState reads a document's state file: nil when it has none. A file
// written by a newer binary is refused, naming its version.
//
// See docs/architecture.md#where-state-lives.
func loadState(root, doc string) (*state.Doc, error) {
	st, err := state.Load(root, doc)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if st.HashVersion > hash.HashVersion {
		return nil, fmt.Errorf("%s has hash_version %d; this cairn reads %d or older: upgrade cairn",
			state.File(doc), st.HashVersion, hash.HashVersion)
	}
	return st, nil
}
