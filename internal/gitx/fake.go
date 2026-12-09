package gitx

import (
	"context"
	"fmt"
	"path"
	"sort"
	"strings"
)

// Fake answers Git from tables a test fills in; it runs no process. Leave a
// field empty and the matching question gets the answer for "nothing there".
//
//	g := gitx.Fake{
//		Top:   "/repo",
//		Files: []string{"docs/a.md"},
//		Trees: map[string]map[string]string{"base": {"docs/a.md": "old\n"}},
//	}
//
// A Fake does not model a working directory: it answers every question for
// every root, except that TopLevel checks its dir against Top.
type Fake struct {
	// Top is the repository root. Empty means there is no repository, and
	// TopLevel returns ErrNotRepo.
	Top string
	// Files are the tracked files, as Tracked returns them.
	Files []string
	// IgnoredPaths are paths git would ignore. A directory ignores
	// everything under it. A tracked file is never ignored.
	IgnoredPaths []string
	// MergeBases maps a pair of refs, in either order, to their merge base.
	// A pair not listed is unknown, as in a shallow clone.
	MergeBases map[[2]string]string
	// Changes maps a base ref to its changed set. A base not listed is an
	// unknown ref.
	Changes map[string][]Change
	// Trees maps a ref to the files at it, path to content. A ref not listed
	// is an unknown ref.
	Trees map[string]map[string]string
	// Commits maps a path to its last commit.
	Commits map[string]string
	// RemoteNames are the configured remotes, as Remotes returns them.
	RemoteNames []string
}

var _ Git = Fake{}

func (f Fake) TopLevel(ctx context.Context, dir string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	dir = strings.TrimSuffix(dir, "/")
	if f.Top == "" || (dir != f.Top && !strings.HasPrefix(dir, strings.TrimSuffix(f.Top, "/")+"/")) {
		return "", fmt.Errorf("fake: %w: %s", ErrNotRepo, dir)
	}
	return f.Top, nil
}

func (f Fake) Tracked(ctx context.Context, root string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out := append([]string(nil), f.Files...)
	sort.Strings(out)
	return out, nil
}

func (f Fake) Ignored(ctx context.Context, root string, paths []string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	tracked := make(map[string]bool, len(f.Files))
	for _, p := range f.Files {
		tracked[p] = true
	}
	var out []string
	for _, p := range paths {
		if tracked[p] {
			continue
		}
		for _, ig := range f.IgnoredPaths {
			ig = strings.TrimSuffix(ig, "/")
			if p == ig || strings.HasPrefix(p, ig+"/") {
				out = append(out, p)
				break
			}
		}
	}
	return out, nil
}

func (f Fake) MergeBase(ctx context.Context, root, a, b string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if mb, ok := f.MergeBases[[2]string{a, b}]; ok {
		return mb, nil
	}
	if mb, ok := f.MergeBases[[2]string{b, a}]; ok {
		return mb, nil
	}
	return "", fmt.Errorf("fake: %w: no merge base of %s and %s", ErrUnknownRef, a, b)
}

func (f Fake) Changed(ctx context.Context, root, base string) ([]Change, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	changes, ok := f.Changes[base]
	if !ok {
		return nil, fmt.Errorf("fake: %w: %s", ErrUnknownRef, base)
	}
	out := append([]Change(nil), changes...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

func (f Fake) Show(ctx context.Context, root, ref, p string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	tree, ok := f.Trees[ref]
	if !ok {
		return nil, fmt.Errorf("fake: %w: %s", ErrUnknownRef, ref)
	}
	content, ok := tree[p]
	if !ok {
		return nil, fmt.Errorf("fake: %w: %s at %s", ErrNotFound, p, ref)
	}
	return []byte(content), nil
}

func (f Fake) ListTree(ctx context.Context, root, ref, dir string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	tree, ok := f.Trees[ref]
	if !ok {
		return nil, fmt.Errorf("fake: %w: %s", ErrUnknownRef, ref)
	}
	dir = path.Clean(dir)
	var out []string
	for p := range tree {
		if dir == "." || p == dir || strings.HasPrefix(p, dir+"/") {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (f Fake) Remotes(ctx context.Context, root string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out := append([]string(nil), f.RemoteNames...)
	sort.Strings(out)
	return out, nil
}

func (f Fake) LastCommit(ctx context.Context, root, p string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return f.Commits[p], nil
}
