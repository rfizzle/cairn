package cli

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/gitx"
)

// handbookDir is the fixture corpus, as an absolute path with links resolved.
func handbookDir(t *testing.T) string {
	t.Helper()
	return realDir(t, filepath.Join("..", "..", "testdata", "handbook"))
}

// realDir is dir made absolute with symbolic links resolved, as git reports
// a repository root.
func realDir(t *testing.T, dir string) string {
	t.Helper()
	abs, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		t.Fatal(err)
	}
	return real
}

// filesOf lists every file under root, slash-separated, as git would track
// them.
func filesOf(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, p)
		out = append(out, filepath.ToSlash(rel))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestCheckGolden(t *testing.T) {
	cases := []struct {
		golden string
		args   []string
		code   int
	}{
		{"check/code-review-structure.txt", []string{codeReview, "--bar", "structure"}, ExitOK},
		{"check/code-review-structure.txt", []string{codeReview}, ExitOK}, // the lowest bar by default
		{"check/code-review-substance.txt", []string{codeReview, "--bar", "substance"}, ExitFail},
		{"check/code-review-explain.txt", []string{"--explain", codeReview}, ExitOK},
		{"check/review-rota.txt", []string{"Proposals/Introduce a Review Rota.md"}, ExitOK},
		{"check/review-rota.json", []string{"--format", "json", "Proposals/Introduce a Review Rota.md"}, ExitOK},
		{"check/review-rota.sarif", []string{"--format", "sarif", "Proposals/Introduce a Review Rota.md"}, ExitOK},
		{"check/two-documents.txt", []string{codeReview, "Values/Own What You Ship.md", "--bar", "substance"}, ExitFail},
		{"check/two-documents.json", []string{codeReview, "Values/Own What You Ship.md", "--format", "json"}, ExitOK},
		{"check/glossary-as-standard.txt", []string{"--type", "standard", "Glossary/Glossary.md"}, ExitFail},
	}
	for _, c := range cases {
		t.Run(strings.Join(c.args, " "), func(t *testing.T) {
			env, out, errOut := repoEnv(t, handbookDir(t))
			if code := Run(append([]string{"check"}, c.args...), env); code != c.code {
				t.Errorf("exit code = %d, want %d; stderr:\n%s", code, c.code, errOut)
			}
			if errOut.Len() != 0 {
				t.Errorf("stderr = %q, want nothing", errOut)
			}
			golden(t, c.golden, out.Bytes())
		})
	}
}

// TestCheckFromSubdirectory names a path relative to a working directory
// below the root.
func TestCheckFromSubdirectory(t *testing.T) {
	root := handbookDir(t)
	env, out, errOut := repoEnv(t, root)
	env.Dir = filepath.Join(root, "Standards")
	if code := Run([]string{"check", "Code Review.md"}, env); code != ExitOK {
		t.Fatalf("exit code = %d; stderr:\n%s", code, errOut)
	}
	golden(t, "check/code-review-structure.txt", out.Bytes())
}

func TestCheckUsageAndConfigErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string // on stderr
	}{
		{"no path", []string{"check"}, "usage: cairn check"},
		{"unknown flag", []string{"check", "--frob", codeReview}, "flag provided but not defined"},
		{"unknown bar", []string{"check", codeReview, "--bar", "gold"}, `--bar "gold": not a bar`},
		{"unknown type", []string{"check", codeReview, "--type", "memo"}, `--type "memo": no such type`},
		{"unknown format", []string{"check", codeReview, "--format", "xml"}, `--format "xml"`},
		{"not a document", []string{"check", "README.md"}, "README.md: not a document: matches a corpus.exclude glob"},
		{"missing file", []string{"check", "Standards/Nope.md"}, "Standards/Nope.md: not a document: no such file"},
		{"outside the root", []string{"check", "../outside.md"}, "../outside.md is outside the repository"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			env, out, errOut := repoEnv(t, handbookDir(t))
			if code := Run(c.args, env); code != ExitUsage {
				t.Errorf("exit code = %d, want %d", code, ExitUsage)
			}
			if out.Len() != 0 {
				t.Errorf("stdout = %q, want nothing", out)
			}
			if !strings.Contains(errOut.String(), c.want) {
				t.Errorf("stderr = %q, want it to contain %q", errOut, c.want)
			}
		})
	}
}

// copyFixture copies the fixture corpus under a temporary directory, keeping
// file modes, so a test can change it.
func copyFixture(t *testing.T) string {
	t.Helper()
	src := handbookDir(t)
	dst := filepath.Join(realDir(t, t.TempDir()), "handbook")
	for _, p := range filesOf(t, src) {
		from := filepath.Join(src, filepath.FromSlash(p))
		info, err := os.Stat(from)
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, dst, p, string(b), info.Mode().Perm())
	}
	return dst
}

func writeFile(t *testing.T, root, name, content string, mode fs.FileMode) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	// WriteFile keeps the mode of an existing file; set it either way.
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
}

// TestCheckContractErrorExitsTwo: a rule the contract gets wrong is a
// configuration error naming the file, the line and the key, for every
// command that loads the contracts.
func TestCheckContractErrorExitsTwo(t *testing.T) {
	root := copyFixture(t)
	const file = ".cairn/contracts/universal.toml"
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
	if err != nil {
		t.Fatal(err)
	}
	broken := strings.Replace(string(b), "max     = { words = 100 }", "max     = { words = 100 }\nlimit   = 3", 1)
	writeFile(t, root, file, broken, 0o644)
	for _, args := range [][]string{{"check", codeReview}, {"types"}, {"brief", "standard"}} {
		env, out, errOut := repoEnv(t, root)
		if code := Run(args, env); code != ExitUsage {
			t.Errorf("%s: exit code = %d, want %d", args[0], code, ExitUsage)
		}
		if out.Len() != 0 {
			t.Errorf("%s: stdout = %q, want nothing", args[0], out)
		}
		if want := file + ":"; !strings.Contains(errOut.String(), want) || !strings.Contains(errOut.String(), "rule.limit") {
			t.Errorf("%s: stderr = %q, want the file, line and key", args[0], errOut)
		}
	}
}

func TestCheckMinVersion(t *testing.T) {
	root := copyFixture(t)
	const file = ".cairn/cairn.toml"
	b, err := os.ReadFile(filepath.Join(root, file))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, file, "[cairn]\nmin_version = \"0.3.0\"\n\n"+string(b), 0o644)
	was := binaryVersion
	t.Cleanup(func() { binaryVersion = was })

	cases := []struct {
		version string
		code    int
		want    string
	}{
		{"v0.2.9", ExitUsage, "needs cairn 0.3.0 or later; this binary is v0.2.9"},
		{"v0.3.0", ExitOK, ""},
		{"v1.0.0", ExitOK, ""},
		{"(devel)", ExitOK, "warning: .cairn/cairn.toml asks for cairn 0.3.0 or later; this is a (devel) build"},
		{"v0.0.0-20261209120000-abcdef123456", ExitOK, "this is a v0.0.0-20261209120000-abcdef123456 build, which is not checked"},
	}
	for _, c := range cases {
		binaryVersion = func() string { return c.version }
		env, _, errOut := repoEnv(t, root)
		if code := Run([]string{"check", codeReview}, env); code != c.code {
			t.Errorf("%s: exit code = %d, want %d; stderr %q", c.version, code, c.code, errOut)
		}
		if c.want == "" && errOut.Len() != 0 || !strings.Contains(errOut.String(), c.want) {
			t.Errorf("%s: stderr = %q, want %q", c.version, errOut, c.want)
		}
	}
}

// TestCheckFailsClosed: with the pack's term script missing, the exec rule
// cannot run and the structure bar fails.
func TestCheckFailsClosed(t *testing.T) {
	root := copyFixture(t)
	if err := os.Remove(filepath.Join(root, "scripts", "check-terms.sh")); err != nil {
		t.Fatal(err)
	}
	env, out, errOut := repoEnv(t, root)
	if code := Run([]string{"check", codeReview}, env); code != ExitFail {
		t.Fatalf("exit code = %d, want %d; stderr %q", code, ExitFail, errOut)
	}
	if !strings.Contains(out.String(), "FAIL   exec-failed") || !strings.Contains(out.String(), "structure: FAIL (1 finding)") {
		t.Errorf("stdout:\n%s", out)
	}
}

// TestCheckWritesNothing: check reads the corpus and leaves every file as it
// was.
func TestCheckWritesNothing(t *testing.T) {
	root := copyFixture(t)
	before := filesOf(t, root)
	env, _, _ := repoEnv(t, root)
	Run([]string{"check", codeReview, "--bar", "substance"}, env)
	if after := filesOf(t, root); strings.Join(after, "\n") != strings.Join(before, "\n") {
		t.Errorf("files changed:\nbefore %q\nafter  %q", before, after)
	}
}

// TestCheckAttestedLine reads the document's state file.
func TestCheckAttestedLine(t *testing.T) {
	root := copyFixture(t)
	writeFile(t, root, ".cairn/docs/Standards/Code Review.md.json", `{
  "bars": {
    "met": "structure",
    "structure": {"by":"adoption","content_hash":"sha256:0000000000000000000000000000000000000000000000000000000000000000","contract_items":{},"date":"2026-11-27","tolerated":{}}
  },
  "content_hash": "sha256:0000000000000000000000000000000000000000000000000000000000000000",
  "hash_version": 1,
  "history": []
}
`, 0o644)
	env, out, errOut := repoEnv(t, root)
	if code := Run([]string{"check", codeReview, "--bar", "substance"}, env); code != ExitFail {
		t.Fatalf("exit code = %d; stderr %q", code, errOut)
	}
	want := "Attested   structure at 2026-11-27 (earlier revision), substance never\n"
	if !strings.Contains(out.String(), want) {
		t.Errorf("stdout:\n%s\nwant the line %q", out, want)
	}
}

// isolatedEnv keeps git off the machine's configuration, as the gitx tests
// do: no system or user config, a home inside the test directory, a fixed
// identity and fixed dates. ceiling stops repository discovery from climbing
// out of the test directory.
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

// TestEndToEndGitRepository runs the commands against a real repository made
// from the fixture, through the git binary: the same output as the fake.
func TestEndToEndGitRepository(t *testing.T) {
	root := copyFixture(t)
	genv := isolatedEnv(filepath.Dir(root), filepath.Dir(root))
	runGit(t, genv, root, "init", "-q", "-b", "main")
	runGit(t, genv, root, "add", ".")
	runGit(t, genv, root, "commit", "-q", "-m", "fixture")
	// An untracked draft is not a document until it is named.
	writeFile(t, root, "Standards/Draft.md", "# Draft\n", 0o644)

	cases := []struct {
		args   []string
		golden string
		code   int
	}{
		{[]string{"check", "Code Review.md", "--bar", "structure"}, "check/code-review-structure.txt", ExitOK},
		{[]string{"types"}, "types/handbook.txt", ExitOK},
		{[]string{"brief", "standard"}, "brief/standard.md", ExitOK},
	}
	for _, c := range cases {
		env, out, errOut := testEnv()
		env.Dir, env.Git = filepath.Join(root, "Standards"), gitx.Exec{Env: genv}
		if code := Run(c.args, env); code != c.code {
			t.Errorf("%s: exit code = %d, want %d; stderr %q", c.args[0], code, c.code, errOut)
		}
		golden(t, c.golden, out.Bytes())
	}
}
