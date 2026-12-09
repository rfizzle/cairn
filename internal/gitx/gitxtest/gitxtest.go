// Package gitxtest is the conformance suite for gitx.Git.
//
// An implementation sets up a world, describes it in a Fixture, and calls Run
// once from its own tests. Exec builds a repository under t.TempDir(); Fake
// is scripted with the same facts. The suite imports only gitx.
package gitxtest

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/rfizzle/cairn/internal/gitx"
)

// Fixture is what an implementation tells the suite about its world. Every
// path is relative to Root and slash-separated.
type Fixture struct {
	// Root is the repository root, as TopLevel reports it. Inside is a
	// directory in the repository below it, and Outside a directory in no
	// repository.
	Root, Inside, Outside string

	// Tracked is the sorted list of tracked files.
	Tracked []string

	// Candidates are paths to put to Ignored; WantIgnored are those of them
	// that are ignored, in the same order.
	Candidates, WantIgnored []string

	// MergeBaseA and MergeBaseB are two refs whose merge base is
	// WantMergeBase.
	MergeBaseA, MergeBaseB, WantMergeBase string

	// Base is a ref; WantChanged is the working tree compared against it,
	// and must include a rename.
	Base        string
	WantChanged []gitx.Change

	// Files holds the content of files at Base. Dir is a directory at Base
	// and WantDir every file under it. Missing is a path not in the tree
	// at Base.
	Files   map[string]string
	Dir     string
	WantDir []string
	Missing string

	// CommitPath is a path with a last commit, WantCommit.
	CommitPath, WantCommit string

	// WantRemotes is the sorted list of configured remote names.
	WantRemotes []string
}

// Run runs the contract against g. It must not be skipped or subset.
func Run(t *testing.T, g gitx.Git, fx Fixture) {
	t.Helper()
	clauses := []struct {
		name string
		run  func(testing.TB, gitx.Git, Fixture)
	}{
		{"TopLevel", topLevel},
		{"Tracked", tracked},
		{"Ignored", ignored},
		{"MergeBase", mergeBase},
		{"Changed", changed},
		{"Show", show},
		{"ListTree", listTree},
		{"LastCommit", lastCommit},
		{"Remotes", remotes},
		{"Deterministic", deterministic},
		{"Cancelled", cancelled},
	}
	for _, c := range clauses {
		t.Run(c.name, func(t *testing.T) { c.run(t, g, fx) })
	}
}

func ctx() context.Context { return context.Background() }

func topLevel(t testing.TB, g gitx.Git, fx Fixture) {
	t.Helper()
	for _, dir := range []string{fx.Root, fx.Inside} {
		got, err := g.TopLevel(ctx(), dir)
		if err != nil {
			t.Errorf("TopLevel(%q): %v", dir, err)
		} else if got != fx.Root {
			t.Errorf("TopLevel(%q) = %q, want %q", dir, got, fx.Root)
		}
	}
	if _, err := g.TopLevel(ctx(), fx.Outside); !errors.Is(err, gitx.ErrNotRepo) {
		t.Errorf("TopLevel(%q) error = %v, want ErrNotRepo", fx.Outside, err)
	}
}

func tracked(t testing.TB, g gitx.Git, fx Fixture) {
	t.Helper()
	got, err := g.Tracked(ctx(), fx.Root)
	if err != nil {
		t.Errorf("Tracked: %v", err)
		return
	}
	if !equalStrings(got, fx.Tracked) {
		t.Errorf("Tracked = %q, want %q", got, fx.Tracked)
	}
	if !sort.StringsAreSorted(got) {
		t.Errorf("Tracked = %q, want sorted", got)
	}
}

func ignored(t testing.TB, g gitx.Git, fx Fixture) {
	t.Helper()
	got, err := g.Ignored(ctx(), fx.Root, fx.Candidates)
	if err != nil {
		t.Errorf("Ignored(%q): %v", fx.Candidates, err)
		return
	}
	if !equalStrings(got, fx.WantIgnored) {
		t.Errorf("Ignored(%q) = %q, want %q", fx.Candidates, got, fx.WantIgnored)
	}
	got, err = g.Ignored(ctx(), fx.Root, nil)
	if err != nil || len(got) != 0 {
		t.Errorf("Ignored(nil) = %q, %v, want nothing", got, err)
	}
}

func mergeBase(t testing.TB, g gitx.Git, fx Fixture) {
	t.Helper()
	got, err := g.MergeBase(ctx(), fx.Root, fx.MergeBaseA, fx.MergeBaseB)
	if err != nil {
		t.Errorf("MergeBase(%q, %q): %v", fx.MergeBaseA, fx.MergeBaseB, err)
	} else if got != fx.WantMergeBase {
		t.Errorf("MergeBase(%q, %q) = %q, want %q", fx.MergeBaseA, fx.MergeBaseB, got, fx.WantMergeBase)
	}
	if _, err := g.MergeBase(ctx(), fx.Root, fx.MergeBaseA, "no-such-ref"); !errors.Is(err, gitx.ErrUnknownRef) {
		t.Errorf("MergeBase with an unknown ref: error = %v, want ErrUnknownRef", err)
	}
}

func changed(t testing.TB, g gitx.Git, fx Fixture) {
	t.Helper()
	got, err := g.Changed(ctx(), fx.Root, fx.Base)
	if err != nil {
		t.Errorf("Changed(%q): %v", fx.Base, err)
	} else {
		want := append([]gitx.Change(nil), fx.WantChanged...)
		sort.SliceStable(want, func(i, j int) bool { return want[i].Path < want[j].Path })
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Changed(%q) = %+v, want %+v", fx.Base, got, want)
		}
	}
	if _, err := g.Changed(ctx(), fx.Root, "no-such-ref"); !errors.Is(err, gitx.ErrUnknownRef) {
		t.Errorf("Changed with an unknown ref: error = %v, want ErrUnknownRef", err)
	}
}

func show(t testing.TB, g gitx.Git, fx Fixture) {
	t.Helper()
	for path, want := range fx.Files {
		got, err := g.Show(ctx(), fx.Root, fx.Base, path)
		if err != nil {
			t.Errorf("Show(%q, %q): %v", fx.Base, path, err)
		} else if !bytes.Equal(got, []byte(want)) {
			t.Errorf("Show(%q, %q) = %q, want %q", fx.Base, path, got, want)
		}
	}
	if _, err := g.Show(ctx(), fx.Root, fx.Base, fx.Missing); !errors.Is(err, gitx.ErrNotFound) {
		t.Errorf("Show of missing %q: error = %v, want ErrNotFound", fx.Missing, err)
	}
	for path := range fx.Files {
		if _, err := g.Show(ctx(), fx.Root, "no-such-ref", path); !errors.Is(err, gitx.ErrUnknownRef) {
			t.Errorf("Show with an unknown ref: error = %v, want ErrUnknownRef", err)
		}
		break
	}
}

func listTree(t testing.TB, g gitx.Git, fx Fixture) {
	t.Helper()
	got, err := g.ListTree(ctx(), fx.Root, fx.Base, fx.Dir)
	if err != nil {
		t.Errorf("ListTree(%q, %q): %v", fx.Base, fx.Dir, err)
	} else if !equalStrings(got, fx.WantDir) {
		t.Errorf("ListTree(%q, %q) = %q, want %q", fx.Base, fx.Dir, got, fx.WantDir)
	}
	if got, err := g.ListTree(ctx(), fx.Root, fx.Base, fx.Missing); err != nil || len(got) != 0 {
		t.Errorf("ListTree of missing %q = %q, %v, want an empty list", fx.Missing, got, err)
	}
	if _, err := g.ListTree(ctx(), fx.Root, "no-such-ref", fx.Dir); !errors.Is(err, gitx.ErrUnknownRef) {
		t.Errorf("ListTree with an unknown ref: error = %v, want ErrUnknownRef", err)
	}
}

func lastCommit(t testing.TB, g gitx.Git, fx Fixture) {
	t.Helper()
	got, err := g.LastCommit(ctx(), fx.Root, fx.CommitPath)
	if err != nil {
		t.Errorf("LastCommit(%q): %v", fx.CommitPath, err)
	} else if got != fx.WantCommit {
		t.Errorf("LastCommit(%q) = %q, want %q", fx.CommitPath, got, fx.WantCommit)
	}
}

func remotes(t testing.TB, g gitx.Git, fx Fixture) {
	t.Helper()
	got, err := g.Remotes(ctx(), fx.Root)
	if err != nil {
		t.Errorf("Remotes: %v", err)
		return
	}
	if !equalStrings(got, fx.WantRemotes) {
		t.Errorf("Remotes = %q, want %q", got, fx.WantRemotes)
	}
	if !sort.StringsAreSorted(got) {
		t.Errorf("Remotes = %q, want sorted", got)
	}
}

// deterministic asks twice and wants the same answer.
func deterministic(t testing.TB, g gitx.Git, fx Fixture) {
	t.Helper()
	ask := func() []any {
		var out []any
		add := func(v any, err error) { out = append(out, v, err) }
		add(g.Tracked(ctx(), fx.Root))
		add(g.Ignored(ctx(), fx.Root, fx.Candidates))
		add(g.Changed(ctx(), fx.Root, fx.Base))
		add(g.ListTree(ctx(), fx.Root, fx.Base, fx.Dir))
		add(g.Remotes(ctx(), fx.Root))
		return out
	}
	first, second := ask(), ask()
	if !reflect.DeepEqual(first, second) {
		t.Errorf("two identical calls disagree:\n first  %v\n second %v", first, second)
	}
}

// cancelled calls every method with a context that has ended and wants an
// error that wraps context.Canceled, promptly.
func cancelled(t testing.TB, g gitx.Git, fx Fixture) {
	t.Helper()
	c, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	calls := map[string]error{}
	_, calls["TopLevel"] = g.TopLevel(c, fx.Root)
	_, calls["Tracked"] = g.Tracked(c, fx.Root)
	_, calls["Ignored"] = g.Ignored(c, fx.Root, fx.Candidates)
	_, calls["MergeBase"] = g.MergeBase(c, fx.Root, fx.MergeBaseA, fx.MergeBaseB)
	_, calls["Changed"] = g.Changed(c, fx.Root, fx.Base)
	_, calls["Show"] = g.Show(c, fx.Root, fx.Base, fx.CommitPath)
	_, calls["ListTree"] = g.ListTree(c, fx.Root, fx.Base, fx.Dir)
	_, calls["LastCommit"] = g.LastCommit(c, fx.Root, fx.CommitPath)
	_, calls["Remotes"] = g.Remotes(c, fx.Root)
	for name, err := range calls {
		if !errors.Is(err, context.Canceled) {
			t.Errorf("%s with a cancelled context: error = %v, want context.Canceled", name, err)
		}
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("cancelled calls took %v, want them to return promptly", d)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	return reflect.DeepEqual(a, b)
}
