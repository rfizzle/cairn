package gitx_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rfizzle/cairn/internal/gitx"
	"github.com/rfizzle/cairn/internal/gitx/gitxtest"
)

// isolatedEnv keeps git off the machine's configuration: no system or user
// config, a home inside the test directory, a fixed identity and fixed dates.
// ceiling stops repository discovery from climbing out of the test directory.
func isolatedEnv(home, ceiling string) []string {
	return []string{
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + home,
		"GIT_CEILING_DIRECTORIES=" + ceiling,
		"GIT_AUTHOR_NAME=Test Author",
		"GIT_AUTHOR_EMAIL=author@example.com",
		"GIT_COMMITTER_NAME=Test Committer",
		"GIT_COMMITTER_EMAIL=committer@example.com",
		"GIT_AUTHOR_DATE=2026-12-09T00:00:00Z",
		"GIT_COMMITTER_DATE=2026-12-09T00:00:00Z",
		"LC_ALL=C",
	}
}

// runGit runs git for test setup, in an environment with no GIT_ variable
// from the machine, and returns its trimmed output.
func runGit(t *testing.T, env []string, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, root, name, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

const bodyB = "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine\nten\n"

// world is a repository with two branches off one commit. main has an extra
// commit; feature, which is checked out, renames, edits, deletes and adds.
type world struct {
	env     []string
	root    string // as the repository reports it
	outside string
	base    string // the commit both branches start from
	head    string // the commit that last touched docs/a.md
	fx      gitxtest.Fixture
}

func newWorld(t *testing.T) world {
	t.Helper()
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	outside := filepath.Join(t.TempDir(), "outside")
	for _, d := range []string{repo, outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	env := isolatedEnv(tmp, filepath.Dir(outside))
	git := func(args ...string) string { return runGit(t, env, repo, args...) }

	git("init", "-q", "-b", "main")
	write(t, repo, "docs/a.md", "alpha\n")
	write(t, repo, "docs/b.md", bodyB)
	write(t, repo, "docs/gone.md", "gone\n")
	write(t, repo, ".cairn/cairn.toml", "[corpus]\n")
	write(t, repo, ".cairn/contracts/standard.toml", "[[item]]\nid = \"x\"\n")
	write(t, repo, ".gitignore", "build/\n")
	git("add", ".")
	git("commit", "-q", "-m", "base")
	// Adding a remote only writes configuration; nothing is fetched.
	git("remote", "add", "upstream", "https://example.invalid/repo.git")
	git("remote", "add", "origin", "https://example.invalid/repo.git")
	base := git("rev-parse", "HEAD")

	git("checkout", "-q", "-b", "feature")
	git("mv", "docs/b.md", "docs/c.md")
	git("rm", "-q", "docs/gone.md")
	write(t, repo, "docs/a.md", "alpha\nbeta\n")
	write(t, repo, "docs/new.md", "new\n")
	git("add", ".")
	git("commit", "-q", "-m", "feature")
	head := git("rev-parse", "HEAD")

	git("checkout", "-q", "main")
	write(t, repo, "other.md", "other\n")
	git("add", "other.md")
	git("commit", "-q", "-m", "main moves on")
	git("checkout", "-q", "feature")

	write(t, repo, "scratch.md", "untracked\n")
	write(t, repo, "build/out.txt", "ignored\n")

	root, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	root = filepath.ToSlash(root)
	w := world{env: env, root: root, outside: outside, base: base, head: head}
	w.fx = gitxtest.Fixture{
		Root:    root,
		Inside:  root + "/docs",
		Outside: outside,
		Tracked: []string{
			".cairn/cairn.toml", ".cairn/contracts/standard.toml", ".gitignore",
			"docs/a.md", "docs/c.md", "docs/new.md",
		},
		Candidates:    []string{"docs/a.md", "build/out.txt", "scratch.md"},
		WantIgnored:   []string{"build/out.txt"},
		MergeBaseA:    "main",
		MergeBaseB:    "feature",
		WantMergeBase: base,
		Base:          base,
		WantChanged: []gitx.Change{
			{Kind: 'M', Path: "docs/a.md"},
			{Kind: 'R', Path: "docs/c.md", OldPath: "docs/b.md", Similarity: 100},
			{Kind: 'D', Path: "docs/gone.md"},
			{Kind: 'A', Path: "docs/new.md"},
		},
		Files: map[string]string{
			".cairn/cairn.toml":              "[corpus]\n",
			".cairn/contracts/standard.toml": "[[item]]\nid = \"x\"\n",
			"docs/b.md":                      bodyB,
		},
		Dir:         ".cairn",
		WantDir:     []string{".cairn/cairn.toml", ".cairn/contracts/standard.toml"},
		Missing:     ".cairn/none.toml",
		CommitPath:  "docs/a.md",
		WantCommit:  head,
		WantRemotes: []string{"origin", "upstream"},
	}
	return w
}

func TestExecConformance(t *testing.T) {
	w := newWorld(t)
	gitxtest.Run(t, gitx.Exec{Env: w.env}, w.fx)
}

func TestExecChangedRename(t *testing.T) {
	w := newWorld(t)
	got, err := gitx.Exec{Env: w.env}.Changed(context.Background(), w.root, w.base)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range got {
		if c.Kind == 'R' {
			if c.OldPath != "docs/b.md" || c.Path != "docs/c.md" || c.Similarity != 100 {
				t.Errorf("rename = %+v, want docs/b.md to docs/c.md at 100", c)
			}
			return
		}
	}
	t.Errorf("Changed = %+v, want an R entry", got)
}

func TestExecShallowClone(t *testing.T) {
	w := newWorld(t)
	clone := filepath.Join(t.TempDir(), "clone")
	runGit(t, w.env, filepath.Dir(clone), "clone", "-q", "--depth", "1", "--no-tags", "file://"+w.root, clone)

	g := gitx.Exec{Env: w.env}
	_, err := g.MergeBase(context.Background(), clone, "HEAD", w.base)
	if !errors.Is(err, gitx.ErrUnknownRef) {
		t.Errorf("MergeBase in a shallow clone: error = %v, want ErrUnknownRef", err)
	}
	_, err = g.Changed(context.Background(), clone, w.base)
	if !errors.Is(err, gitx.ErrUnknownRef) {
		t.Errorf("Changed in a shallow clone: error = %v, want ErrUnknownRef", err)
	}
}

func TestExecRejectsOptionLikeRef(t *testing.T) {
	w := newWorld(t)
	g := gitx.Exec{Env: w.env}
	if _, err := g.Show(context.Background(), w.root, "--output=x", "docs/a.md"); !errors.Is(err, gitx.ErrUnknownRef) {
		t.Errorf("Show with ref --output=x: error = %v, want ErrUnknownRef", err)
	}
}

func TestExecFS(t *testing.T) {
	w := newWorld(t)
	fsys := gitx.FSAt(gitx.Exec{Env: w.env}, w.root, w.base)
	if err := fstest.TestFS(fsys, ".cairn/cairn.toml", ".cairn/contracts/standard.toml", "docs/a.md"); err != nil {
		t.Error(err)
	}
	// The snapshot is the base, not the working tree.
	b, err := fsys.(interface{ ReadFile(string) ([]byte, error) }).ReadFile("docs/a.md")
	if err != nil || string(b) != "alpha\n" {
		t.Errorf("ReadFile(docs/a.md) = %q, %v, want the base content", b, err)
	}
}
