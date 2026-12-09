package cli

import (
	"strings"
	"testing"
)

// A directory stands for every document under it, each with its own report,
// and the text ends with one summary line.
func TestCheckDirectoryChecksEveryDocumentUnderIt(t *testing.T) {
	code, out, errOut := run(t, handbookDir(t), "check", "Standards")
	if code != ExitOK && code != ExitFail {
		t.Fatalf("exit %d; stderr %q", code, errOut)
	}
	for _, p := range []string{codeReview, testing_, "Standards/Release Process.md"} {
		if !strings.Contains(out, "Document   "+p) {
			t.Errorf("no report for %s:\n%s", p, out)
		}
	}
	if !strings.Contains(out, "checked 3 documents under Standards: ") {
		t.Errorf("no summary line:\n%s", out)
	}
	// The same documents as naming them one by one.
	code2, _, _ := run(t, handbookDir(t), "check", codeReview, testing_, "Standards/Release Process.md")
	if code2 != code {
		t.Errorf("exit %d for the directory, %d for its documents", code, code2)
	}
}

// A directory with no document says so and exits 2; a path that is neither a
// directory nor a document stays an error naming the reason.
func TestCheckDirectoryWithNoDocumentsAndMissingPath(t *testing.T) {
	code, out, errOut := run(t, handbookDir(t), "check", "scripts")
	if code != ExitUsage || out != "" || !strings.Contains(errOut, "scripts: no documents under this directory") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	code, _, errOut = run(t, handbookDir(t), "check", "Nowhere")
	if code != ExitUsage || !strings.Contains(errOut, "Nowhere: not a document: no such file") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}

// report takes one document; for a directory it says so and points at check.
func TestReportDirectoryPointsAtCheck(t *testing.T) {
	code, out, errOut := run(t, handbookDir(t), "report", "Standards")
	if code != ExitUsage || out != "" || !strings.Contains(errOut, "Standards: is a directory, not a document") || !strings.Contains(errOut, "cairn check Standards") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}
