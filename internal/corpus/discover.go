package corpus

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/rfizzle/cairn/internal/gitx"
	"github.com/rfizzle/cairn/internal/model"
)

// DiscoverOptions widens discovery beyond the tracked files.
type DiscoverOptions struct {
	// Untracked makes untracked files that git does not ignore candidates,
	// as --untracked does.
	Untracked bool
	// Named are root-relative paths named on the command line. A named
	// untracked file is a candidate, so a draft can be checked before git add.
	// Naming a file lifts the tracked-only rule and nothing else: it must
	// still match the include globs and no exclude glob, sit under no
	// dot-directory and not be ignored, because the architecture says such
	// files are never documents. Each named path that fails is in
	// Discovery.Rejected. See docs/architecture.md#corpus-model-cairncairntoml.
	Named []string
}

// Discovery is the result of Discover.
type Discovery struct {
	// Paths are the documents, sorted.
	Paths []string
	// Files are every file discovery looked at before the include and exclude
	// globs, sorted: the tracked files, plus the untracked ones it was asked
	// for. A link to one of these that is not a document is not broken.
	Files []string
	// Untracked are the documents git does not track, sorted. An untracked
	// document is never attested.
	Untracked []string
	// Git is false when root is not in a git repository: discovery walked the
	// file system, so .gitignore was not honoured and nothing is untracked.
	Git bool
	// Rejected are the named paths that are not documents, in the order
	// named, each with the reason.
	Rejected []Rejection
}

// Rejection is a named path that is not a document.
type Rejection struct {
	Path   string
	Reason string
}

// Reasons a named path is not a document.
const (
	ReasonNotFound    = "no such file"
	ReasonDotDir      = "under a dot-directory"
	ReasonIgnored     = "ignored by git"
	ReasonNotIncluded = "matches no corpus.include glob"
	ReasonExcluded    = "matches a corpus.exclude glob"
)

// Discover lists the documents under root. fsys serves root's files; g answers
// the git questions, and a nil g, like a root outside a repository, means the
// file system is walked instead.
//
// See docs/architecture.md#corpus-model-cairncairntoml.
func Discover(ctx context.Context, root string, fsys fs.FS, m model.Model, g gitx.Git, opts DiscoverOptions) (Discovery, error) {
	var d Discovery
	inGit := false
	if g != nil {
		_, err := g.TopLevel(ctx, root)
		switch {
		case err == nil:
			inGit = true
		case !errors.Is(err, gitx.ErrNotRepo):
			return Discovery{}, err
		}
	}
	d.Git = inGit

	files := map[string]bool{}     // every candidate file
	untracked := map[string]bool{} // candidates git does not track
	var ignoredNamed map[string]bool
	var err error
	if inGit {
		ignoredNamed, err = gitCandidates(ctx, root, fsys, m, g, opts, files, untracked)
	} else {
		err = walkCandidates(fsys, opts, files)
	}
	if err != nil {
		return Discovery{}, err
	}

	for p := range files {
		d.Files = append(d.Files, p)
		if reject(m, p) == "" {
			d.Paths = append(d.Paths, p)
			if untracked[p] {
				d.Untracked = append(d.Untracked, p)
			}
		}
	}
	sort.Strings(d.Files)
	sort.Strings(d.Paths)
	sort.Strings(d.Untracked)

	d.Rejected = rejections(m, opts.Named, files, ignoredNamed)
	return d, nil
}

// gitCandidates fills files with the tracked files and the untracked ones
// discovery was asked for, and untracked with the latter. It returns the named
// paths git ignores.
func gitCandidates(ctx context.Context, root string, fsys fs.FS, m model.Model, g gitx.Git, opts DiscoverOptions, files, untracked map[string]bool) (map[string]bool, error) {
	tracked, err := g.Tracked(ctx, root)
	if err != nil {
		return nil, err
	}
	for _, p := range tracked {
		// The index can list a file the working tree no longer has.
		if exists(fsys, p) {
			files[p] = true
		}
	}
	var extra []string
	if opts.Untracked {
		walked, err := walk(fsys)
		if err != nil {
			return nil, err
		}
		for _, p := range walked {
			// Only documents-to-be go to git: asking about every
			// untracked file of a large tree would be slow for nothing.
			if !files[p] && reject(m, p) == "" {
				extra = append(extra, p)
			}
		}
	}
	for _, p := range cleanAll(opts.Named) {
		if !files[p] && exists(fsys, p) {
			extra = append(extra, p)
		}
	}
	extra = dedupe(extra)
	ignored, err := g.Ignored(ctx, root, extra)
	if err != nil {
		return nil, err
	}
	skip := setOf(ignored)
	for _, p := range extra {
		if !skip[p] {
			files[p] = true
			untracked[p] = true
		}
	}
	return skip, nil
}

// walkCandidates fills files from a walk of the file system, for a root
// outside a git repository.
func walkCandidates(fsys fs.FS, opts DiscoverOptions, files map[string]bool) error {
	walked, err := walk(fsys)
	if err != nil {
		return err
	}
	for _, p := range walked {
		files[p] = true
	}
	// The walk skips dot-directories; a named file there is still a
	// file, so the rejection can say why it is not a document.
	for _, p := range cleanAll(opts.Named) {
		if exists(fsys, p) {
			files[p] = true
		}
	}
	return nil
}

// rejections lists the named paths that are not documents, in the order named.
func rejections(m model.Model, named []string, files, ignoredNamed map[string]bool) []Rejection {
	var out []Rejection
	for _, p := range dedupe(cleanAll(named)) {
		var why string
		switch {
		case files[p]:
			why = reject(m, p)
		case ignoredNamed[p]:
			why = ReasonIgnored
		default:
			why = ReasonNotFound
		}
		if why != "" {
			out = append(out, Rejection{Path: p, Reason: why})
		}
	}
	return out
}

// Reject says why a file at p would not be a document under m, or "" when it
// would be one. It reads the path only, so it answers for a file that is gone,
// such as one a change deleted.
func Reject(m model.Model, p string) string { return reject(m, p) }

// reject says why a candidate file is not a document, or "" when it is one.
func reject(m model.Model, p string) string {
	switch {
	case dotDir(p):
		return ReasonDotDir
	case !anyGlob(m.Corpus.Include, p):
		return ReasonNotIncluded
	case anyGlob(m.Corpus.Exclude, p):
		return ReasonExcluded
	}
	return ""
}

// anyGlob reports whether p matches one of globs; ** crosses directories.
func anyGlob(globs []string, p string) bool {
	for _, g := range globs {
		if glob(g, p) {
			return true
		}
	}
	return false
}

// glob matches a slash-separated path. The model validated the pattern, so a
// pattern error cannot happen here and counts as no match.
func glob(pattern, p string) bool {
	ok, err := doublestar.Match(pattern, p)
	return err == nil && ok
}

// dotDir reports whether p lies under a directory whose name starts with a dot.
func dotDir(p string) bool {
	parts := strings.Split(p, "/")
	for _, s := range parts[:len(parts)-1] {
		if strings.HasPrefix(s, ".") {
			return true
		}
	}
	return false
}

// walk lists every regular file of fsys, skipping dot-directories.
func walk(fsys fs.FS) ([]string, error) {
	var out []string
	err := fs.WalkDir(fsys, ".", func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			if p != "." && strings.HasPrefix(e.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		if e.Type().IsRegular() {
			out = append(out, p)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk: %w", err)
	}
	return out, nil
}

func exists(fsys fs.FS, p string) bool {
	if !fs.ValidPath(p) {
		return false
	}
	info, err := fs.Stat(fsys, p)
	return err == nil && info.Mode().IsRegular()
}

// cleanAll turns named paths into the form discovery uses.
func cleanAll(named []string) []string {
	out := make([]string, len(named))
	for i, p := range named {
		out[i] = path.Clean(p)
	}
	return out
}

func dedupe(s []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range s {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

func setOf(s []string) map[string]bool {
	out := make(map[string]bool, len(s))
	for _, x := range s {
		out[x] = true
	}
	return out
}
