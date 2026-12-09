package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/state"
)

// retire marks a document retired through front matter and gives it a
// placeholder, which the structure bar would fail, so a rule that ran on it
// would show.
func (c *ciRepo) retire(p string) {
	c.t.Helper()
	c.edit(p, "last_updated: 2026-09-18\n", "last_updated: 2026-09-18\narchived: true\n")
	c.regress(p)
}

// A retired document is loaded and indexed, so a link to it resolves, and it
// is named and skipped as a subject. See docs/architecture.md#6-one-lifecycle-fact-retired.

func TestCheckSkipsARetiredDocument(t *testing.T) {
	c := newCIRepo(t)
	c.retire(testing_)
	code, out, errOut := run(t, c.root, "check", testing_)
	wantCode(t, code, out, errOut, ExitOK, "Document   "+testing_, "retired, skipped")
	if strings.Contains(out, "placeholder") {
		t.Errorf("a rule ran on a retired document:\n%s", out)
	}
	golden(t, "check/retired.txt", []byte(out))

	// The document that links to it still resolves the link.
	code, out, errOut = run(t, c.root, "check", codeReview)
	wantCode(t, code, out, errOut, ExitOK)
	if strings.Contains(out, "broken-link") {
		t.Errorf("a link to a retired document does not resolve:\n%s", out)
	}
}

func TestAttestSkipsARetiredDocument(t *testing.T) {
	c := newCIRepo(t)
	c.retire(testing_)
	code, out, errOut := run(t, c.root, "attest", testing_, "--bar", "structure")
	wantCode(t, code, out, errOut, ExitOK, "Document   "+testing_, "retired, skipped")
	if _, err := os.Stat(filepath.Join(c.root, filepath.FromSlash(state.File(testing_)))); err == nil {
		t.Errorf("attest wrote a state file for a retired document")
	}
}

func TestCIDoesNotRatchetARetiredDocument(t *testing.T) {
	c := newCIRepo(t)
	c.cairn("attest", testing_, "--bar", "structure")
	c.commit()
	c.retire(testing_)
	code, out, errOut := c.ci(nil)
	wantCode(t, code, out, errOut, ExitOK)
	if strings.Contains(out, "[block]") || strings.Contains(out, "Document   "+testing_) {
		t.Errorf("ci ratcheted a retired document:\n%s", out)
	}
}
