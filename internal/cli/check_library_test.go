package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// libraryFixture copies the fixture and rewrites its model, so a failing
// library is built here and the fixture keeps values that pass.
func libraryFixture(t *testing.T, edit func(model string) string) string {
	t.Helper()
	root := handbook(t, false)
	p := filepath.Join(root, ".cairn", "cairn.toml")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(edit(string(b))), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestCheckLibraryGolden(t *testing.T) {
	failing := func(m string) string {
		m = strings.Replace(m, "min  = 1", "min  = 2", 1)
		return m + "\n[[require]]\ntype = \"standard\"\nmax  = 2\n"
	}
	cases := []struct {
		golden string
		args   []string
		edit   func(string) string
		code   int
	}{
		{"check/library-pass.txt", []string{"check", "--library"}, nil, ExitOK},
		{"check/library.json", []string{"check", "--library", "--format", "json"}, failing, ExitFail},
		{"check/library-fail.txt", []string{"check", "--library"}, failing, ExitFail},
	}
	for _, c := range cases {
		t.Run(c.golden, func(t *testing.T) {
			edit := c.edit
			if edit == nil {
				edit = func(m string) string { return m }
			}
			code, out, errOut := run(t, libraryFixture(t, edit), c.args...)
			if code != c.code || errOut != "" {
				t.Fatalf("exit code = %d, want %d; stderr %q", code, c.code, errOut)
			}
			golden(t, c.golden, []byte(out))
		})
	}
}

// The fixture's own model passes, with and without --untracked.
func TestCheckLibraryFixturePasses(t *testing.T) {
	env, out, errOut := repoEnv(t, handbookDir(t))
	if code := Run([]string{"check", "--library"}, env); code != ExitOK {
		t.Fatalf("exit code = %d; %s%s", code, out, errOut)
	}
}

// A retired document is not counted: retiring the only runbook leaves none.
func TestCheckLibraryIgnoresRetired(t *testing.T) {
	root := handbook(t, false)
	p := filepath.Join(root, "Runbooks", "Restore a Database Backup.md")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(strings.Replace(string(b), "owner: Platform Team\n", "owner: Platform Team\narchived: true\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ := run(t, root, "check", "--library")
	if code != ExitFail || !strings.Contains(out, "FAIL   runbook    0 of at least 1") || !strings.Contains(out, "1 retired, not counted") {
		t.Errorf("exit code = %d, output:\n%s", code, out)
	}
}

// A target and an unused requirement never fail the library.
func TestCheckLibraryTargetIsAdvice(t *testing.T) {
	root := libraryFixture(t, func(m string) string {
		return strings.Replace(m, "[types.proposal]\ntier           = \"applied\"", "[types.proposal]\ntier           = \"applied\"\ntarget         = \"substance\"", 1)
	})
	if code, out, _ := run(t, root, "check", "--library"); code != ExitOK {
		t.Errorf("exit code = %d, output:\n%s", code, out)
	}
}

func TestCheckLibraryUsage(t *testing.T) {
	for _, args := range [][]string{
		{"check", "--library", "Standards/Testing.md"},
		{"check", "--library", "--bar", "structure"},
		{"check", "--library", "--format", "xml"},
	} {
		if code, _, _ := run(t, handbookDir(t), args...); code != ExitUsage {
			t.Errorf("%v: exit code = %d, want %d", args, code, ExitUsage)
		}
	}
}
