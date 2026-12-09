package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/gitx"
)

// TestCIInARepository runs the ratchet against a real repository made from
// the fixture through the git binary: Testing attested on main, then a branch
// that regresses it, a branch that edits a document that has met no bar, and
// a shallow clone that lacks the base.
func TestCIInARepository(t *testing.T) {
	root, err := filepath.EvalSymlinks(handbook(t, true))
	if err != nil {
		t.Fatal(err)
	}
	genv := isolatedEnv(t.TempDir(), filepath.Dir(root))
	git := func(dir string, args ...string) { runGit(t, genv, dir, args...) }
	cairn := func(dir string, args ...string) (int, string, string) {
		env, out, errOut := testEnv()
		env.Dir = dir
		env.Git = gitx.Exec{Env: genv}
		env.User = func() string { return "Platform Team" }
		code := Run(args, env)
		return code, out.String(), errOut.String()
	}

	git(root, "init", "-q", "-b", "main")
	git(root, "add", ".")
	git(root, "commit", "-q", "-m", "fixture")
	if code, out, errOut := cairn(root, "attest", testing_, "--bar", "structure"); code != ExitOK {
		t.Fatalf("attest: exit %d\n%s%s", code, out, errOut)
	}
	git(root, "add", ".cairn/docs")
	git(root, "commit", "-q", "-m", "attest testing")

	t.Run("a regression in an attested document blocks", func(t *testing.T) {
		git(root, "checkout", "-q", "-b", "regress", "main")
		withPlaceholders(t, root, 1)
		git(root, "commit", "-q", "-a", "-m", "regress")
		code, out, errOut := cairn(root, "ci", "--base", "main")
		wantCode(t, code, out, errOut, ExitFail, "Document   "+testing_, "placeholder", "[block]", "ci: BLOCK (1 block)")
	})

	t.Run("an edit to a document that met no bar passes", func(t *testing.T) {
		git(root, "checkout", "-q", "-b", "unattested", "main")
		c := &ciRepo{t: t, root: root}
		c.regress(releaseProcess)
		git(root, "commit", "-q", "-a", "-m", "draft")
		code, out, errOut := cairn(root, "ci", "--base", "main")
		wantCode(t, code, out, errOut, ExitOK, "Document   "+releaseProcess, "nothing met: findings only warn", "placeholder", "[warn]")
		if strings.Contains(out, "[block]") {
			t.Errorf("an edit to a document that met no bar blocks:\n%s", out)
		}
	})

	t.Run("a shallow clone exits with the fetch hint", func(t *testing.T) {
		clone := filepath.Join(filepath.Dir(root), "clone")
		git(filepath.Dir(root), "clone", "-q", "--depth", "1", "--single-branch", "--branch", "regress", "--no-tags", "file://"+root, clone)
		code, out, errOut := cairn(clone, "ci", "--base", "origin/main")
		if code != ExitUsage {
			t.Fatalf("exit %d, want %d\n%s%s", code, ExitUsage, out, errOut)
		}
		if !strings.Contains(errOut, "fetch it first: git fetch --no-tags origin +refs/heads/main:refs/remotes/origin/main") {
			t.Errorf("stderr = %q", errOut)
		}
	})
}
