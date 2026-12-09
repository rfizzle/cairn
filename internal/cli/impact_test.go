package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const smallReversible = "Values/Small Reversible Changes.md"

func TestImpactGolden(t *testing.T) {
	cases := []struct {
		golden string
		args   []string
	}{
		{"impact/small-reversible-changes.txt", []string{"impact", smallReversible}},
		{"impact/small-reversible-changes.md", []string{"impact", smallReversible, "--format", "markdown"}},
		{"impact/small-reversible-changes.json", []string{"impact", smallReversible, "--format", "json"}},
		{"impact/depth-2.txt", []string{"impact", smallReversible, "--depth", "2"}},
		{"impact/nobody.txt", []string{"impact", "Proposals/Introduce a Review Rota.md"}},
		{"impact/two-documents.txt", []string{"impact", codeReview, smallReversible}},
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

func TestImpactNotADocument(t *testing.T) {
	env, out, errOut := repoEnv(t, handbookDir(t))
	if code := Run([]string{"impact", "Drafts/Untitled Idea.md"}, env); code != ExitUsage {
		t.Errorf("exit code = %d, want %d", code, ExitUsage)
	}
	if out.Len() != 0 {
		t.Errorf("stdout = %q", out)
	}
	golden(t, "impact/not-a-document.txt", errOut.Bytes())
}

func TestImpactAnswersTheDocumentsAmongNonDocuments(t *testing.T) {
	code, out, errOut := run(t, handbookDir(t), "impact", smallReversible, "Drafts/Untitled Idea.md")
	wantCode(t, code, out, errOut, ExitUsage, "Cited by 4 documents, depth 1")
	if !strings.Contains(errOut, "Drafts/Untitled Idea.md: not a document") {
		t.Errorf("stderr = %q", errOut)
	}
}

func TestImpactUsageErrors(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"impact"}, "usage: cairn impact"},
		{[]string{"impact", codeReview, "--depth", "0"}, "--depth 0: use 1 or more"},
		{[]string{"impact", codeReview, "--format", "sarif"}, `--format "sarif": use text, markdown or json`},
		{[]string{"impact", codeReview, "--bogus"}, "flag provided but not defined"},
	}
	for _, c := range cases {
		code, out, errOut := run(t, handbookDir(t), c.args...)
		if code != ExitUsage || out != "" || !strings.Contains(errOut, c.want) {
			t.Errorf("%q: code %d, stdout %q, stderr %q", c.args, code, out, errOut)
		}
	}
}

func TestImpactReadsNoState(t *testing.T) {
	c := newCIRepo(t)
	// A file where the state directory should be: reading it as a directory
	// fails, so any read of state would show.
	if err := os.RemoveAll(filepath.Join(c.root, ".cairn", "docs")); err != nil {
		t.Fatal(err)
	}
	c.write(".cairn/docs", "not a directory\n")
	code, out, errOut := run(t, c.root, "impact", smallReversible)
	wantCode(t, code, out, errOut, ExitOK, "Cited by 4 documents, depth 1")
	if errOut != "" {
		t.Errorf("stderr = %q", errOut)
	}
}

func TestImpactListsARetiredCiter(t *testing.T) {
	c := newCIRepo(t)
	c.retire(testing_)
	code, out, errOut := run(t, c.root, "impact", smallReversible)
	wantCode(t, code, out, errOut, ExitOK, "standard, canonical, retired", "Cited by 4 documents, depth 1")
}

func TestImpactOfARetiredDocument(t *testing.T) {
	c := newCIRepo(t)
	c.edit(smallReversible, "last_updated: 2026-12-02\n", "last_updated: 2026-12-02\narchived: true\n")
	code, out, errOut := run(t, c.root, "impact", smallReversible)
	wantCode(t, code, out, errOut, ExitOK, "value, foundational, retired", "Cited by 4 documents, depth 1")
}
