package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/model"
	"github.com/rfizzle/cairn/internal/pack"
)

// scratch builds a directory holding the given files, slash-separated paths
// to contents.
func scratch(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for p, body := range files {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// validateIn runs `cairn validate` with Dir set to dir and no git.
func validateIn(t *testing.T, dir string, args ...string) (int, string, string) {
	t.Helper()
	env, out, errOut := testEnv()
	env.Dir = dir
	code := Run(append([]string{"validate"}, args...), env)
	return code, out.String(), errOut.String()
}

const okModel = `[bars]
order = ["structure", "substance"]
[tiers]
order = ["main"]
[types.note]
tier = "main"
match = { directory = "Notes" }
`

const okContract = `[[rule]]
id   = "h"
type = "section"
empty = false
bar  = "structure"
[[criterion]]
id       = "c"
question = "Is it clear?"
evidence = "quote the sentence"
pass_anchor = "states the rule"
fail_anchor = "only hints at it"
bar      = "substance"
`

func TestValidateGolden(t *testing.T) {
	cases := []struct {
		golden string
		files  map[string]string
		args   []string
		code   int
	}{
		{"validate/model-errors.txt", map[string]string{
			".cairn/cairn.toml": "[bars]\norder = [\"structure\", \"substance\"]\n[types.note]\nmatch = { directory = \"Notes\" }\nmust_reference = [\"charter\"]\nmystery = 1\n",
		}, nil, ExitUsage},
		{"validate/pack-errors.txt", map[string]string{
			".cairn/cairn.toml":          "[corpus]\npacks = [\"one\", \"two\"]\n",
			".cairn/packs/one/pack.toml": "[pack]\nname = \"one\"\n[[resolver]]\nmatch = '^x$'\nlookup = \"title\"\n",
			".cairn/packs/two/pack.toml": "[pack]\nname = \"two\"\nbogus = true\n",
		}, nil, ExitUsage},
		{"validate/skipped-stages.txt", map[string]string{
			".cairn/cairn.toml":          okModel,
			".cairn/contracts/note.toml": "[[rule]]\nid = \"x\"\ntype = \"section\"\nbar = \"nope\"\n",
		}, nil, ExitUsage},
		{"validate/warnings.txt", map[string]string{
			".cairn/cairn.toml":            "[bars]\norder = [\"structure\", \"substance\", \"gold\"]\n[tiers]\norder = [\"main\"]\n[types.note]\ntier = \"main\"\nmatch = { directory = \"Notes\" }\n[types.memo]\ntier = \"main\"\nmatch = { directory = \"Memos\" }\n",
			".cairn/contracts/note.toml":   okContract,
			".cairn/packs/spare/pack.toml": "[pack]\nname = \"spare\"\n",
			"Notes/a.md":                   "# A\n",
			"Other/b.md":                   "# B\n",
			"Other/c.md":                   "# C\n",
		}, nil, ExitOK},
		{"validate/errors.json", map[string]string{
			".cairn/cairn.toml": "[bars]\norder = [\"structure\"]\n[types.note]\nmatch = { directory = \"Notes\" }\nmust_reference = [\"charter\"]\n",
		}, []string{"--format", "json"}, ExitUsage},
	}
	for _, c := range cases {
		t.Run(c.golden, func(t *testing.T) {
			dir := scratch(t, c.files)
			code, out, errOut := validateIn(t, dir, c.args...)
			if code != c.code || errOut != "" {
				t.Fatalf("exit code = %d, want %d; stderr %q", code, c.code, errOut)
			}
			golden(t, c.golden, []byte(out))
		})
	}
}

func TestValidateFixture(t *testing.T) {
	for _, format := range []string{"text", "json"} {
		env, out, errOut := testEnv()
		env.Dir = handbookDir(t)
		if code := Run([]string{"validate", "--format", format}, env); code != ExitOK {
			t.Fatalf("exit code = %d; stdout %q stderr %q", code, out, errOut)
		}
		golden(t, "validate/valid."+map[string]string{"text": "txt", "json": "json"}[format], out.Bytes())
	}
}

func TestValidateNamedDirNeedsNoGit(t *testing.T) {
	dir := scratch(t, map[string]string{".cairn/cairn.toml": okModel})
	env, out, errOut := testEnv()
	env.Dir = t.TempDir()
	if code := Run([]string{"validate", dir}, env); code != ExitOK {
		t.Fatalf("exit code = %d; %q %q", code, out, errOut)
	}
	empty := t.TempDir()
	out.Reset()
	if code := Run([]string{"validate", empty}, env); code != ExitUsage {
		t.Errorf("a directory with no model file exits %d, want %d", code, ExitUsage)
	}
	if !strings.Contains(out.String()+errOut.String(), "does not exist") {
		t.Errorf("no model file: output does not say so: %q %q", out, errOut)
	}
	if code := Run([]string{"validate", filepath.Join(dir, "missing")}, env); code != ExitUsage {
		t.Errorf("a missing directory exits %d, want %d", code, ExitUsage)
	}
}

func TestValidateJSONShape(t *testing.T) {
	dir := scratch(t, map[string]string{".cairn/cairn.toml": "[corpus]\ninclude = []\n"})
	code, out, _ := validateIn(t, dir, "--format", "json")
	if code != ExitUsage {
		t.Fatalf("exit code = %d", code)
	}
	var got struct {
		Valid    bool
		Problems []map[string]any
		Skipped  []string
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got.Valid || len(got.Problems) == 0 || len(got.Skipped) != 2 {
		t.Errorf("unexpected result %+v", got)
	}
	for _, k := range []string{"severity", "stage", "file", "line", "key", "message"} {
		if _, ok := got.Problems[0][k]; !ok {
			t.Errorf("problem has no key %q", k)
		}
	}
}

func TestValidateBadFormat(t *testing.T) {
	if code, _, errOut := validateIn(t, t.TempDir(), "--format", "sarif"); code != ExitUsage || !strings.Contains(errOut, "use text or json") {
		t.Errorf("code %d, stderr %q", code, errOut)
	}
}

// The text of a problem is the loader's own error text, so the two cannot
// drift.
func TestValidateTextIsTheLoadersText(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		load  func(dir string) error
	}{
		{"model", map[string]string{".cairn/cairn.toml": "[bars]\norder = [\"a\", \"a\"]\n"},
			func(dir string) error { _, err := model.Load(os.DirFS(dir)); return err }},
		{"pack", map[string]string{
			".cairn/cairn.toml":        "[corpus]\npacks = [\"p\"]\n",
			".cairn/packs/p/pack.toml": "[pack]\nname = \"p\"\nbogus = 1\n"},
			func(dir string) error { _, err := pack.Load(os.DirFS(dir), "p"); return err }},
		{"contract", map[string]string{
			".cairn/cairn.toml":          okModel,
			".cairn/contracts/note.toml": "[[rule]]\nid = \"x\"\nbar = \"nope\"\n"},
			func(dir string) error {
				m, err := model.Load(os.DirFS(dir))
				if err != nil {
					return err
				}
				_, err = contract.Load(os.DirFS(dir), m, nil)
				return err
			}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := scratch(t, c.files)
			want := c.load(dir)
			if want == nil {
				t.Fatal("the loader found no error")
			}
			code, out, _ := validateIn(t, dir)
			if code != ExitUsage {
				t.Fatalf("exit code = %d", code)
			}
			for _, line := range strings.Split(want.Error(), "\n") {
				if !strings.Contains(out, line+"\n") {
					t.Errorf("output lacks the loader's line %q:\n%s", line, out)
				}
			}
		})
	}
}

// judge.exec.parallel outside 1 to 8 is an error with its file and line.
func TestValidateJudgeParallel(t *testing.T) {
	for _, n := range []string{"0", "9"} {
		dir := scratch(t, map[string]string{".cairn/cairn.toml": okModel + "[judge.exec]\ncommand = [\"./judge.sh\"]\nparallel = " + n + "\n"})
		code, out, _ := validateIn(t, dir)
		if want := ".cairn/cairn.toml:10: judge.exec.parallel: must be a whole number from 1 to 8, not " + n; code != ExitUsage || !strings.Contains(out, want) {
			t.Errorf("parallel = %s: exit %d, output lacks %q:\n%s", n, code, want, out)
		}
	}
}

func TestValidateSilentWithoutDocuments(t *testing.T) {
	dir := scratch(t, map[string]string{".cairn/cairn.toml": okModel})
	_, out, _ := validateIn(t, dir)
	if strings.Contains(out, "type-matches-nothing") || strings.Contains(out, "fallback-documents") {
		t.Errorf("document warnings in a tree with no document:\n%s", out)
	}
}

func TestLoadConfigStopsAtTheFirstBadPack(t *testing.T) {
	dir := scratch(t, map[string]string{
		".cairn/cairn.toml":          "[corpus]\npacks = [\"one\", \"two\"]\n",
		".cairn/packs/one/pack.toml": "[pack]\nname = \"one\"\nbogus = 1\n",
		".cairn/packs/two/pack.toml": "[pack]\nname = \"two\"\nbogus = 2\n",
	})
	env, _, _ := testEnv()
	_, err := loadConfig(os.DirFS(dir), dir, env)
	if err == nil || !strings.Contains(err.Error(), "packs/one") || strings.Contains(err.Error(), "packs/two") {
		t.Errorf("err = %v, want only the first pack's error", err)
	}
}
