package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/rfizzle/cairn/internal/bar"
	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/corpus"
	"github.com/rfizzle/cairn/internal/finding"
	"github.com/rfizzle/cairn/internal/gitx"
	"github.com/rfizzle/cairn/internal/hash"
	"github.com/rfizzle/cairn/internal/model"
	"github.com/rfizzle/cairn/internal/pack"
	"github.com/rfizzle/cairn/internal/state"
)

// runCI is `cairn ci --base <ref> [--format text|json|sarif]`: the ratchet
// over the documents in the change against the merge base of ref and HEAD,
// and, when the change touches the model, a pack or a contract, the
// contract-change report. Each grade and override the change records is
// listed, so a reviewer sees it without reading the state file. It exits 1
// when a finding blocks and 0 when there are only warnings. It is read-only
// and never calls a judge.
//
// See docs/architecture.md#the-ratchet-in-ci and docs/architecture.md#ci-job.
func runCI(args []string, env Env) int {
	fl := flag.NewFlagSet("ci", flag.ContinueOnError)
	fl.SetOutput(env.Stderr)
	base := fl.String("base", "", "the `ref` the change is compared with, such as origin/main")
	format := fl.String("format", finding.FormatText, "output `format`: text, json or sarif")
	fl.Usage = func() {
		fmt.Fprintln(env.Stderr, "usage: cairn ci --base <ref> [--format text|json|sarif]")
		fl.PrintDefaults()
	}
	pos, err := parseArgs(fl, args)
	if err != nil {
		return ExitUsage
	}
	switch *format {
	case finding.FormatText, finding.FormatJSON, finding.FormatSARIF:
	default:
		fmt.Fprintf(env.Stderr, "cairn ci: --format %q: use text, json or sarif\n", *format)
		return ExitUsage
	}
	if len(pos) > 0 || *base == "" {
		fl.Usage()
		return ExitUsage
	}

	ctx := context.Background()
	root, g, err := repoRoot(ctx, env)
	if err != nil {
		return configError(env, "ci", err)
	}
	// The change is judged against a base ref, which needs a repository.
	// See docs/architecture.md#ci-job.
	if g == nil {
		fmt.Fprintln(env.Stderr, "cairn ci: not a git repository: ci compares the change with --base and needs one")
		return ExitUsage
	}
	mb, err := g.MergeBase(ctx, root, *base, "HEAD")
	if err != nil {
		return baseError(ctx, env, g, root, *base, err)
	}
	changes, err := g.Changed(ctx, root, mb)
	if err != nil {
		return baseError(ctx, env, g, root, *base, err)
	}
	ws, err := openWorkspaceAt(ctx, env, root, g, mb)
	if err != nil {
		return configError(env, "ci", err)
	}
	r := &ciRun{ctx: ctx, env: env, root: root, g: g, mergeBase: mb, ws: ws}
	res, err := r.run(changes)
	if err != nil {
		return configError(env, "ci", err)
	}
	res.base = *base
	if err := res.render(env, *format); err != nil {
		fmt.Fprintf(env.Stderr, "cairn ci: %v\n", err)
		return ExitUsage
	}
	if res.blocks > 0 {
		return ExitFail
	}
	return ExitOK
}

// baseError reports a base ref git cannot use. A shallow clone, or a base
// that was never fetched, gets the command that fetches it. The first path
// segment of base is a remote only when git lists one by that name, so
// release/1.0 is a branch of origin and origin/main is a branch of origin.
//
// See docs/architecture.md#ci-job.
func baseError(ctx context.Context, env Env, g gitx.Git, root, base string, err error) int {
	if !errors.Is(err, gitx.ErrUnknownRef) {
		return configError(env, "ci", err)
	}
	fetch := "git fetch --no-tags origin " + base
	if remote, branch, ok := strings.Cut(base, "/"); ok && remote != "" && branch != "" {
		// A failed lookup leaves the origin hint, the safe default.
		if names, rerr := g.Remotes(ctx, root); rerr == nil && slices.Contains(names, remote) {
			fetch = fmt.Sprintf("git fetch --no-tags %s +refs/heads/%s:refs/remotes/%s/%s", remote, branch, remote, branch)
		}
	}
	fmt.Fprintf(env.Stderr, "cairn ci: base ref %s is not available; fetch it first: %s\n", base, fetch)
	return ExitUsage
}

// ciRun is one run of the ratchet. ws holds the documents now under the
// model, packs and contracts of the merge base.
type ciRun struct {
	ctx       context.Context
	env       Env
	root      string
	g         gitx.Git
	mergeBase string
	ws        *workspace
}

// ciDoc is the report on one document.
type ciDoc struct {
	findings []finding.Finding
	summary  finding.Summary
}

// ciResult is everything the run found.
type ciResult struct {
	base, mergeBase string
	changed         int      // documents in the change
	removed         int      // documents the change removed
	contracts       []string // model, pack and contract files the change touches
	docs            []ciDoc  // in the change, removed, then dependents
	report          []finding.Finding
	blocks, warns   int
}

// isConfig says whether p is the model, a pack or a contract: a change to
// one gets the contract-change report. A pack is included because it
// declares rules as a contract does.
func isConfig(p string) bool {
	return p == model.File || strings.HasPrefix(p, contract.Dir+"/") || strings.HasPrefix(p, pack.Dir+"/")
}

// stateDoc returns the document a state file path names.
func stateDoc(p string) (string, bool) {
	rest, ok := strings.CutPrefix(p, state.Dir+"/")
	if !ok || !strings.HasSuffix(rest, ".json") {
		return "", false
	}
	return strings.TrimSuffix(rest, ".json"), true
}

// ciScope is what the change touches.
type ciScope struct {
	// subjects are the documents in the change: changed, or with a state
	// file changed.
	subjects map[string]bar.Change
	// edited are the subjects whose content changed, not only their
	// state: their dependents are reported.
	edited map[string]bool
	// removed are documents of the base the change deleted, or moved out
	// of the corpus.
	removed []string
	// gone are removed plus the old paths of renamed documents: their
	// dependents are reported.
	gone []string
	// contracts are the model, pack and contract files the change touches.
	contracts []string
}

// scope sorts the changed set. A document whose state file changed is in the
// change, so a hand edit of the state cannot pass unseen.
//
// See docs/architecture.md#the-ratchet-in-ci.
func (r *ciRun) scope(changes []gitx.Change) ciScope {
	isDoc := map[string]bool{}
	for _, p := range r.ws.corpus.Paths {
		isDoc[p] = true
	}
	wasDoc := func(p string) bool { return !isDoc[p] && corpus.Reject(r.ws.model, p) == "" }
	// A retired document is indexed but is not a subject: it is not
	// ratcheted. Its edit still counts for its dependents. See
	// docs/architecture.md#6-one-lifecycle-fact-retired.
	retired := func(p string) bool {
		d := r.ws.corpus.Index.Doc(p)
		return d != nil && d.Retired
	}
	sc := ciScope{subjects: map[string]bar.Change{}, edited: map[string]bool{}}
	for _, c := range changes {
		if isConfig(c.Path) || (c.OldPath != "" && isConfig(c.OldPath)) {
			sc.contracts = append(sc.contracts, c.Path)
		}
		if doc, ok := stateDoc(c.Path); ok {
			if _, seen := sc.subjects[doc]; !seen && isDoc[doc] && !retired(doc) {
				sc.subjects[doc] = bar.Change{Kind: bar.Modified, Path: doc}
			}
			continue
		}
		kind := bar.Modified
		switch c.Kind {
		case 'D':
			if wasDoc(c.Path) {
				sc.removed = append(sc.removed, c.Path)
			}
			continue
		case 'R':
			kind = bar.Renamed
			if wasDoc(c.OldPath) {
				sc.gone = append(sc.gone, c.OldPath)
				if !isDoc[c.Path] {
					sc.removed = append(sc.removed, c.OldPath)
				}
			}
		case 'A':
			kind = bar.Added
		}
		if isDoc[c.Path] {
			sc.edited[c.Path] = true
			if retired(c.Path) {
				continue
			}
			ch := bar.Change{Kind: kind, Path: c.Path}
			if kind == bar.Renamed {
				ch.OldPath = c.OldPath
			}
			sc.subjects[c.Path] = ch
		}
	}
	// A state file git saw move with its document, where the document
	// itself was rewritten too much to be seen as a rename: the document
	// moved, keeping its state. See docs/architecture.md#identity.
	moved := map[string]bool{}
	for _, c := range changes {
		from, okFrom := stateDoc(c.OldPath)
		to, okTo := stateDoc(c.Path)
		ch, in := sc.subjects[to]
		if c.Kind != 'R' || !okFrom || !okTo || !in || ch.OldPath != "" || !slices.Contains(sc.removed, from) {
			continue
		}
		ch.OldPath = from
		sc.subjects[to] = ch
		moved[from] = true
	}
	sort.Strings(sc.removed)
	sc.removed = slices.Compact(sc.removed)
	sc.gone = append(sc.gone, sc.removed...)
	sc.removed = slices.DeleteFunc(sc.removed, func(p string) bool { return moved[p] })
	return sc
}

func (r *ciRun) run(changes []gitx.Change) (*ciResult, error) {
	sc := r.scope(changes)
	res := &ciResult{mergeBase: r.mergeBase, contracts: sc.contracts}
	followed, orphanMet, err := r.follow(changes, sc.subjects)
	if err != nil {
		return nil, err
	}
	paths := sortedSet(sc.subjects)
	res.changed = len(paths)
	for _, p := range paths {
		d, err := r.subject(sc.subjects[p], followed[p])
		if err != nil {
			return nil, err
		}
		res.docs = append(res.docs, d)
	}
	removed, err := r.removed(sc.removed, followed, orphanMet)
	if err != nil {
		return nil, err
	}
	res.removed = len(removed)
	for _, d := range removed {
		if len(d.findings) > 0 {
			res.docs = append(res.docs, d)
		}
	}

	deps, err := r.dependents(sc.subjects, sc.edited, sc.gone)
	if err != nil {
		return nil, err
	}
	for _, p := range sortedSet(deps) {
		d, err := r.dependent(p, deps[p], followed[p])
		if err != nil {
			return nil, err
		}
		if len(d.findings) > 0 {
			res.docs = append(res.docs, d)
		}
	}

	if len(res.contracts) > 0 {
		if res.report, err = r.contractReport(followed); err != nil {
			return nil, err
		}
	}
	for _, d := range res.docs {
		b, w := tally(d.findings)
		res.blocks += b
		res.warns += w
	}
	_, w := tally(res.report)
	res.warns += w
	return res, nil
}

// removed reports each document the change deleted and no move matched,
// with a warning naming the bar it had met: deleting a document is the
// author's right, so it never blocks. followed maps a new path to the old
// path a state followed; orphanMet is the bar met by each orphan state that
// matched nothing.
//
// See docs/architecture.md#identity.
func (r *ciRun) removed(paths []string, followed, orphanMet map[string]string) ([]ciDoc, error) {
	moved := map[string]bool{}
	for _, from := range followed {
		moved[from] = true
	}
	var out []ciDoc
	for _, p := range paths {
		if moved[p] {
			continue
		}
		met, ok := orphanMet[p]
		if !ok {
			st, err := r.baseState(p)
			if err != nil {
				return nil, err
			}
			if st != nil {
				met = st.Bars.Met
			}
		}
		out = append(out, ciDoc{findings: bar.Removed(p, met), summary: finding.Summary{Document: p, Verdict: "removed: never blocks"}})
	}
	return out, nil
}

// follow matches the state files whose document is gone to the documents in
// the change: by a rename git reported, then by content hash. It returns the
// old path of each document a state followed, and the bar met by each orphan
// that matched nothing. CI only reads: the next attest moves the file.
//
// See docs/architecture.md#identity.
func (r *ciRun) follow(changes []gitx.Change, subjects map[string]bar.Change) (map[string]string, map[string]string, error) {
	orphans, err := state.Orphans(r.root, r.ws.corpus.Paths)
	if err != nil {
		return nil, nil, err
	}
	followed, unmatched := map[string]string{}, map[string]string{}
	if len(orphans) == 0 {
		return followed, unmatched, nil
	}
	var renames []state.Rename
	for _, c := range changes {
		if c.Kind == 'R' {
			renames = append(renames, state.Rename{Old: c.OldPath, New: c.Path})
		}
	}
	hashes := map[string]string{}
	for _, d := range r.ws.corpus.Index.Documents() {
		if !r.hasState(d.Path) {
			hashes[d.Path] = d.ContentHash
		}
	}
	for _, m := range state.Follow(orphans, renames, hashes) {
		ch, inChange := subjects[m.To]
		if m.To == "" || !inChange {
			unmatched[m.From] = m.Met
			continue
		}
		followed[m.To] = m.From
		if ch.OldPath == "" {
			ch.OldPath = m.From
			subjects[m.To] = ch
		}
	}
	return followed, unmatched, nil
}

func (r *ciRun) hasState(doc string) bool {
	_, err := os.Stat(filepath.Join(r.root, filepath.FromSlash(state.File(doc))))
	return err == nil
}

// headState reads the state of doc now: its own state file, or the one of
// the path it moved from. unreadable says why a state file does not parse;
// a file written by a newer binary is an error.
func (r *ciRun) headState(doc, from string) (st *state.Doc, unreadable string, err error) {
	if from != "" && !r.hasState(doc) {
		doc = from
	}
	st, err = state.Load(r.root, doc)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, "", nil
	case err != nil:
		return nil, err.Error(), nil
	case st.HashVersion > hash.HashVersion:
		return nil, "", fmt.Errorf("%s has hash_version %d; this cairn reads %d or older: upgrade cairn",
			state.File(doc), st.HashVersion, hash.HashVersion)
	}
	return st, "", nil
}

// baseState reads the state of doc at the merge base, nil when there is
// none or it does not parse.
func (r *ciRun) baseState(doc string) (*state.Doc, error) {
	b, err := r.g.Show(r.ctx, r.root, r.mergeBase, state.File(doc))
	if errors.Is(err, gitx.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	st, err := state.Parse(state.File(doc), b)
	if err != nil {
		return nil, nil
	}
	return st, nil
}

// subject runs the ratchet on one document in the change.
func (r *ciRun) subject(ch bar.Change, from string) (ciDoc, error) {
	d := r.ws.corpus.Index.Doc(ch.Path)
	head, unreadable, err := r.headState(ch.Path, from)
	if err != nil {
		return ciDoc{}, err
	}
	prev := ch.Path
	if ch.OldPath != "" {
		prev = ch.OldPath
	}
	base, err := r.baseState(prev)
	if err != nil {
		return ciDoc{}, err
	}
	s := bar.Subject{
		Change: ch, Bars: r.ws.barNames(), ContentHash: d.ContentHash, Quotable: quotable(d.Text),
		Head: head, HeadError: unreadable, Base: base, Items: r.ws.items(d),
	}
	s.NotApplicable = notApplicable(d, s.Items)
	if s.Findings, err = r.ws.rules.Check(r.ctx, d, r.ws.corpus.Index, s.Bar()); err != nil {
		return ciDoc{}, err
	}
	fs := bar.Ratchet(s)
	b, w := tally(fs)
	return ciDoc{findings: fs, summary: finding.Summary{
		Document: d.Path, Type: d.Type, Tier: d.Tier, Bar: s.Bar(),
		Attested: metLine(s), Verdict: "ratchet: " + verdictWord(b, w),
	}}, nil
}

// dependent reports one document outside the change that depends on one in
// it: warnings only. See docs/architecture.md#the-ratchet-in-ci.
func (r *ciRun) dependent(p string, upstreams map[string]bool, from string) (ciDoc, error) {
	d := r.ws.corpus.Index.Doc(p)
	head, _, err := r.headState(p, from)
	if err != nil {
		return ciDoc{}, err
	}
	s := bar.Subject{
		Change: bar.Change{Kind: bar.Modified, Path: p}, Bars: r.ws.barNames(), ContentHash: d.ContentHash,
		Quotable: quotable(d.Text), Head: head, Items: r.ws.items(d), Dependent: true,
	}
	s.NotApplicable = notApplicable(d, s.Items)
	if s.Findings, err = r.ws.rules.Check(r.ctx, d, r.ws.corpus.Index, s.Bar()); err != nil {
		return ciDoc{}, err
	}
	return ciDoc{findings: bar.Ratchet(s), summary: finding.Summary{
		Document: p, Type: d.Type, Tier: d.Tier, Bar: s.Bar(), Attested: metLine(s),
		Verdict: "dependent of " + strings.Join(sortedSet(upstreams), ", ") + ": reported, never blocked",
	}}, nil
}

// dependents maps each document outside the change that has an edge to a
// document whose content it changed, or to one gone, to those upstreams. A
// gone document is loaded from the merge base into a copy of the index, so
// the links that named it can be found.
func (r *ciRun) dependents(subjects map[string]bar.Change, edited map[string]bool, gone []string) (map[string]map[string]bool, error) {
	out := map[string]map[string]bool{}
	add := func(dep, up string) {
		if _, in := subjects[dep]; in || dep == up {
			return
		}
		if out[dep] == nil {
			out[dep] = map[string]bool{}
		}
		out[dep][up] = true
	}
	docs := r.ws.corpus.Index.Documents()
	for _, d := range docs {
		if d.Retired {
			continue
		}
		for _, e := range d.Edges(d.Contract) {
			if edited[e.To] {
				add(d.Path, e.To)
			}
		}
	}
	if len(gone) == 0 {
		return out, nil
	}
	baseFS := gitx.FSAt(r.g, r.root, r.mergeBase)
	loader := corpus.Loader{FS: baseFS, Model: r.ws.model, Packs: r.ws.packs}
	aux := make([]*corpus.Document, 0, len(docs)+len(gone))
	for _, d := range docs {
		c := *d
		c.Links = slices.Clone(d.Links)
		aux = append(aux, &c)
	}
	isGone := map[string]bool{}
	for _, p := range gone {
		g, err := loader.Load(p)
		if err != nil {
			continue // not at the base either: nothing linked to it there
		}
		g.Contract = r.ws.contracts.For(g.Type)
		aux = append(aux, g)
		isGone[p] = true
	}
	corpus.NewIndex(aux, r.ws.model, r.ws.packs, append(slices.Clone(r.ws.corpus.Files), gone...))
	for _, d := range aux {
		if isGone[d.Path] || d.Retired {
			continue
		}
		for _, e := range d.Edges(d.Contract) {
			if isGone[e.To] {
				add(d.Path, e.To)
			}
		}
	}
	return out, nil
}

// contractReport checks every document that has met a bar, at that bar,
// under the contracts of the change and of the base, and warns what only
// the change's contracts fail, by rule.
//
// See docs/architecture.md#contract-changes.
func (r *ciRun) contractReport(followed map[string]string) ([]finding.Finding, error) {
	head, err := openWorkspaceWith(r.ctx, r.env, openOptions{})
	if err != nil {
		return nil, err
	}
	var out []finding.Finding
	for _, d := range head.corpus.Index.Documents() {
		if d.Retired {
			continue
		}
		st, _, err := r.headState(d.Path, followed[d.Path])
		if err != nil {
			return nil, err
		}
		if st == nil || st.Bars.Met == "" {
			continue
		}
		rep := bar.Report{Doc: d.Path, ContentHash: d.ContentHash, Quotable: quotable(d.Text), State: st, Met: st.Bars.Met}
		if slices.Contains(head.barNames(), rep.Met) {
			fs, err := head.rules.Check(r.ctx, d, head.corpus.Index, rep.Met)
			if err != nil {
				return nil, err
			}
			items := head.items(d)
			rep.Head = bar.Side{Bars: head.barNames(), Findings: fs, Items: items, NotApplicable: notApplicable(d, items)}
		}
		if bd := r.ws.corpus.Index.Doc(d.Path); bd != nil && slices.Contains(r.ws.barNames(), rep.Met) {
			fs, err := r.ws.rules.Check(r.ctx, bd, r.ws.corpus.Index, rep.Met)
			if err != nil {
				return nil, err
			}
			items := r.ws.items(bd)
			rep.Base = bar.Side{Bars: r.ws.barNames(), Findings: fs, Items: items, NotApplicable: notApplicable(bd, items)}
		}
		out = append(out, bar.ContractChange(rep)...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Rule < out[j].Rule })
	return out, nil
}

// metLine says what the document has met, for the Attested line.
func metLine(s bar.Subject) string {
	met := s.Met()
	if met == "" {
		return "nothing met: findings only warn"
	}
	a, ok := s.Head.Bars.Level[met]
	if !ok {
		return met
	}
	return fmt.Sprintf("%s on %s by %s", met, a.Date, a.By)
}

// tally counts the findings that block and those that warn.
func tally(fs []finding.Finding) (blocks, warns int) {
	for _, f := range fs {
		switch f.Ratchet {
		case bar.Block:
			blocks++
		case bar.Warn:
			warns++
		}
	}
	return blocks, warns
}

// verdictWord is BLOCK or PASS with the counts.
func verdictWord(blocks, warns int) string {
	var why []string
	if blocks > 0 {
		why = append(why, plural(blocks, "block"))
	}
	if warns > 0 {
		why = append(why, plural(warns, "warning"))
	}
	word := "PASS"
	if blocks > 0 {
		word = "BLOCK"
	}
	if len(why) == 0 {
		return word
	}
	return word + " (" + strings.Join(why, ", ") + ")"
}

func sortedSet[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// render writes the result. Text gives each document its own report, then
// the contract-change report, then the answer. JSON and SARIF hold every
// finding with its ratchet in one value.
func (res *ciResult) render(env Env, format string) error {
	verdict := "ci: " + verdictWord(res.blocks, res.warns)
	if format != finding.FormatText {
		var all []finding.Finding
		for _, d := range res.docs {
			all = append(all, d.findings...)
		}
		all = append(all, res.report...)
		return finding.Render(env.Stdout, format, all, finding.Summary{Verdict: verdict})
	}
	w := env.Stdout
	fmt.Fprintf(w, "%-10s %s, merge base %s\n", "Base", res.base, res.mergeBase)
	fmt.Fprintf(w, "%-10s %s, %d removed\n", "Changed", plural(res.changed, "document"), res.removed)
	for _, d := range res.docs {
		fmt.Fprintln(w)
		if err := finding.Render(w, finding.FormatText, d.findings, d.summary); err != nil {
			return err
		}
	}
	if len(res.contracts) > 0 {
		docs := map[string]bool{}
		for _, f := range res.report {
			docs[f.Doc] = true
		}
		fmt.Fprintln(w)
		fmt.Fprintf(w, "%-10s %s changed: %s would now fail the bar met; warnings only\n",
			"Contract", strings.Join(res.contracts, ", "), plural(len(docs), "document"))
		if len(res.report) > 0 {
			fmt.Fprintln(w)
			if err := finding.Render(w, finding.FormatText, res.report, finding.Summary{}); err != nil {
				return err
			}
		}
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, verdict)
	return nil
}
