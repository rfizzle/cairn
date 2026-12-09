package corpus_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/corpus"
	"github.com/rfizzle/cairn/internal/gitx"
)

// isolatedEnv keeps git off the machine's configuration, as the gitx tests do.
func isolatedEnv(home string) []string {
	return []string{
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + home,
		"GIT_CEILING_DIRECTORIES=" + home,
		"GIT_AUTHOR_NAME=Test Author",
		"GIT_AUTHOR_EMAIL=author@example.com",
		"GIT_COMMITTER_NAME=Test Committer",
		"GIT_COMMITTER_EMAIL=committer@example.com",
		"GIT_AUTHOR_DATE=2026-12-09T00:00:00Z",
		"GIT_COMMITTER_DATE=2026-12-09T00:00:00Z",
		"LC_ALL=C",
	}
}

func runGit(t *testing.T, env []string, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func writeFile(t *testing.T, root, name, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDiscoverExecRepository(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	env := isolatedEnv(tmp)
	writeFile(t, repo, ".gitignore", "build/\n*.tmp.md\n")
	writeFile(t, repo, "Standards/A.md", "# A\n\n[B](../Values/B.md)\n")
	writeFile(t, repo, "Values/B.md", "# B\n")
	writeFile(t, repo, ".github/template.md", "# Template\n")
	writeFile(t, repo, "README.md", "# Read me\n")
	runGit(t, env, tmp, "init", "-q", "-b", "main", repo)
	runGit(t, env, repo, "add", ".")
	runGit(t, env, repo, "commit", "-q", "-m", "base")
	writeFile(t, repo, "Values/Draft.md", "# Draft\n")
	writeFile(t, repo, "build/out.md", "# Out\n")
	writeFile(t, repo, "Values/scratch.tmp.md", "# Scratch\n")

	m := parseModel(t, "[corpus]\nexclude = [\"README.md\"]\n")
	g := gitx.Exec{Env: env}
	ctx := context.Background()

	d, err := corpus.Discover(ctx, repo, os.DirFS(repo), m, g, corpus.DiscoverOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !d.Git || !reflect.DeepEqual(d.Paths, []string{"Standards/A.md", "Values/B.md"}) {
		t.Errorf("tracked: git = %v, paths = %q", d.Git, d.Paths)
	}

	d, err = corpus.Discover(ctx, repo, os.DirFS(repo), m, g, corpus.DiscoverOptions{Untracked: true})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(d.Paths, []string{"Standards/A.md", "Values/B.md", "Values/Draft.md"}) ||
		!reflect.DeepEqual(d.Untracked, []string{"Values/Draft.md"}) {
		t.Errorf("--untracked: paths = %q, untracked = %q", d.Paths, d.Untracked)
	}

	c, err := corpus.Open(ctx, repo, g, corpus.Config{Model: m, Named: []string{"Values/Draft.md", "build/out.md"}})
	if err != nil {
		t.Fatal(err)
	}
	if !c.Index.Doc("Values/Draft.md").Untracked || c.Index.Doc("Values/B.md").Untracked {
		t.Error("untracked flag")
	}
	if !reflect.DeepEqual(c.Rejected, []corpus.Rejection{{Path: "build/out.md", Reason: corpus.ReasonIgnored}}) {
		t.Errorf("rejected = %+v", c.Rejected)
	}
	a := c.Index.Doc("Standards/A.md")
	if e := a.Edges(a.Contract); len(e) != 1 || e[0].To != "Values/B.md" || e[0].Kind != corpus.Derives {
		t.Errorf("edges = %+v", e)
	}

	// Outside a repository the file system is walked: .gitignore is not
	// honoured, dot-directories still are.
	plain := filepath.Join(tmp, "plain")
	writeFile(t, plain, ".gitignore", "build/\n")
	writeFile(t, plain, "a.md", "# A\n")
	writeFile(t, plain, "build/out.md", "# Out\n")
	writeFile(t, plain, ".hidden/x.md", "# X\n")
	d, err = corpus.Discover(ctx, plain, os.DirFS(plain), m, g, corpus.DiscoverOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if d.Git || !reflect.DeepEqual(d.Paths, []string{"a.md", "build/out.md"}) {
		t.Errorf("outside git: git = %v, paths = %q", d.Git, d.Paths)
	}
}
