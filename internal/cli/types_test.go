package cli

import (
	"strings"
	"testing"
)

func TestTypesGolden(t *testing.T) {
	cases := []struct {
		golden string
		args   []string
	}{
		{"types/handbook.txt", []string{"types"}},
		{"types/named.txt", []string{"types", "Glossary/Glossary.md", codeReview}},
	}
	for _, c := range cases {
		t.Run(c.golden, func(t *testing.T) {
			env, out, errOut := repoEnv(t, handbookDir(t))
			if code := Run(c.args, env); code != ExitOK {
				t.Fatalf("exit code = %d; stderr %q", code, errOut)
			}
			golden(t, c.golden, out.Bytes())
		})
	}
}

func TestTypesRejectsANamedNonDocument(t *testing.T) {
	env, out, errOut := repoEnv(t, handbookDir(t))
	if code := Run([]string{"types", "Drafts/Untitled Idea.md"}, env); code != ExitUsage {
		t.Errorf("exit code = %d, want %d", code, ExitUsage)
	}
	if !strings.Contains(errOut.String(), "Drafts/Untitled Idea.md: not a document: matches a corpus.exclude glob") {
		t.Errorf("stderr = %q", errOut)
	}
	if strings.Contains(out.String(), "Untitled") {
		t.Errorf("stdout lists the rejected path:\n%s", out)
	}
}

func TestBriefGolden(t *testing.T) {
	env, out, errOut := repoEnv(t, handbookDir(t))
	if code := Run([]string{"brief", "standard"}, env); code != ExitOK {
		t.Fatalf("exit code = %d; stderr %q", code, errOut)
	}
	golden(t, "brief/standard.md", out.Bytes())
	// The architecture asks for about sixty lines.
	if n := strings.Count(out.String(), "\n"); n < 40 || n > 80 {
		t.Errorf("brief standard has %d lines, want about sixty", n)
	}
}

func TestBriefOfADocument(t *testing.T) {
	env, out, errOut := repoEnv(t, handbookDir(t))
	if code := Run([]string{"brief", codeReview}, env); code != ExitOK {
		t.Fatalf("exit code = %d; stderr %q", code, errOut)
	}
	golden(t, "brief/document.md", out.Bytes())
	// After its header the output is the brief of the type, byte for byte.
	env, want, _ := repoEnv(t, handbookDir(t))
	if code := Run([]string{"brief", "standard"}, env); code != ExitOK {
		t.Fatalf("brief standard: exit code = %d", code)
	}
	if !strings.HasSuffix(out.String(), "\n\n"+want.String()) {
		t.Errorf("brief of a document does not end with the brief of its type:\n%s", out)
	}
}

func TestBriefOfARetiredDocument(t *testing.T) {
	c := newCIRepo(t)
	c.retire(testing_)
	code, out, errOut := run(t, c.root, "brief", testing_)
	wantCode(t, code, out, errOut, ExitOK, "retired, no rule runs on it", "# Brief: standard")
	golden(t, "brief/retired.md", []byte(out))
}

func TestBriefRefusesANameThatIsATypeAndAPath(t *testing.T) {
	c := newCIRepo(t)
	c.write("standard", "x\n")
	code, out, errOut := run(t, c.root, "brief", "standard")
	if code != ExitUsage || out != "" || !strings.Contains(errOut, `"standard" is both a type`) {
		t.Errorf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestBriefRefusesAFileThatIsNotADocument(t *testing.T) {
	env, out, errOut := repoEnv(t, handbookDir(t))
	if code := Run([]string{"brief", "Drafts/Untitled Idea.md"}, env); code != ExitUsage {
		t.Errorf("exit code = %d, want %d", code, ExitUsage)
	}
	if out.Len() != 0 || !strings.Contains(errOut.String(), "not a document: matches a corpus.exclude glob") {
		t.Errorf("stdout %q, stderr %q", out, errOut)
	}
}

func TestBriefErrors(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"brief"}, "usage: cairn brief <type|document>"},
		{[]string{"brief", "standard", "value"}, "usage: cairn brief <type|document>"},
		{[]string{"brief", "memo"}, `"memo" is not a type of .cairn/cairn.toml`},
	}
	for _, c := range cases {
		env, out, errOut := repoEnv(t, handbookDir(t))
		if code := Run(c.args, env); code != ExitUsage {
			t.Errorf("%q: exit code = %d, want %d", c.args, code, ExitUsage)
		}
		if out.Len() != 0 || !strings.Contains(errOut.String(), c.want) {
			t.Errorf("%q: stdout %q, stderr %q, want %q", c.args, out, errOut, c.want)
		}
	}
}
