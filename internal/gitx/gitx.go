// Package gitx asks git questions and never interprets the answers.
//
// Git is the interface the rest of Cairn sees. Exec answers it by running the
// git binary, Fake answers it from tables a test fills in, and FS serves the
// files of one ref as an fs.FS, so the code that reads the working tree
// through os.DirFS reads a base commit through the same calls. The package
// imports nothing else from this module.
//
// Every path that goes in or comes out is slash-separated and relative to the
// root argument, which is the directory the caller treats as the top of the
// corpus (normally the repository root). A ref is anything git accepts as a
// revision: a branch, a tag, a hash, origin/main.
//
// Implementations share one suite, in gitxtest.
package gitx

import (
	"context"
	"errors"
)

// Sentinel errors. Implementations wrap them, so callers test with errors.Is.
var (
	// ErrNotRepo means the directory is not inside a git repository.
	ErrNotRepo = errors.New("not a git repository")
	// ErrUnknownRef means a ref does not name an object the repository has.
	// A shallow clone that lacks the base commit produces it.
	ErrUnknownRef = errors.New("unknown git ref")
	// ErrNotFound means the ref exists but the path is not in its tree.
	ErrNotFound = errors.New("path not found at ref")
)

// Change is one entry of the changed set.
type Change struct {
	// Kind is 'A' added, 'M' modified, 'D' deleted or 'R' renamed.
	Kind byte
	// Path is the path now. For a deletion it is the path that was removed.
	Path string
	// OldPath is the path before a rename; empty for every other kind.
	OldPath string
	// Similarity is the percentage git reports for a rename; zero otherwise.
	Similarity int
}

// Git is every question Cairn asks git. Each method takes a context that ends
// the call early.
type Git interface {
	// TopLevel returns the repository root containing dir, or ErrNotRepo.
	TopLevel(ctx context.Context, dir string) (string, error)
	// Tracked lists the files in the index under root, sorted.
	Tracked(ctx context.Context, root string) ([]string, error)
	// Ignored returns those of paths that git ignores, in the order given.
	// A tracked file is never ignored.
	Ignored(ctx context.Context, root string, paths []string) ([]string, error)
	// MergeBase returns the best common ancestor of refs a and b.
	// It returns ErrUnknownRef when either ref is missing, and when no common
	// ancestor is reachable, as in a shallow clone.
	MergeBase(ctx context.Context, root, a, b string) (string, error)
	// Changed compares the working tree against base, sorted by path.
	// Renames are detected at 50% similarity. Untracked files are not listed.
	Changed(ctx context.Context, root, base string) ([]Change, error)
	// Show returns the content of path at ref: ErrUnknownRef when the ref is
	// missing, ErrNotFound when the path is not in its tree.
	Show(ctx context.Context, root, ref, path string) ([]byte, error)
	// ListTree lists every file under dir at ref, recursively and sorted.
	// A directory with no files gives an empty list. "." lists everything.
	ListTree(ctx context.Context, root, ref, dir string) ([]string, error)
	// LastCommit returns the hash of the last commit that touched path, or ""
	// when there is none.
	LastCommit(ctx context.Context, root, path string) (string, error)
	// Remotes lists the names of the configured remotes, sorted. It reads the
	// local configuration only and never contacts a remote.
	Remotes(ctx context.Context, root string) ([]string, error)
}
