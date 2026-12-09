package cli

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/contract"
)

// Every directory under examples/ is a complete setup a person can copy. The
// examples are held to one standard, so a new directory is picked up with no
// change here: it loads clean, every sample document has a named type and
// passes the lowest bar with no finding, the library shape holds, and the
// contracts keep to their size cap and carry anchors.
func TestExamples(t *testing.T) {
	entries, err := os.ReadDir(filepath.Join("..", "..", "examples"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		t.Run(e.Name(), func(t *testing.T) {
			root := realDir(t, filepath.Join("..", "..", "examples", e.Name()))
			t.Run("validate", func(t *testing.T) { exampleValidates(t, root) })
			t.Run("documents", func(t *testing.T) { exampleDocuments(t, root) })
			t.Run("library", func(t *testing.T) {
				if code, out, errOut := run(t, root, "check", "--library"); code != ExitOK {
					t.Errorf("check --library: exit code = %d\n%s%s", code, out, errOut)
				}
			})
			t.Run("contracts", func(t *testing.T) { exampleContracts(t, root) })
			t.Run("text", func(t *testing.T) { exampleHoldsNoAddress(t, root) })
		})
	}
}

// exampleValidates: validate reports no error and no warning.
func exampleValidates(t *testing.T, root string) {
	code, out, errOut := run(t, root, "validate", ".", "--format", "json")
	var got struct {
		Valid    bool              `json:"valid"`
		Problems []json.RawMessage `json:"problems"`
		Skipped  []string          `json:"skipped"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("validate output is not JSON: %v\n%s%s", err, out, errOut)
	}
	if code != ExitOK || !got.Valid || len(got.Problems) > 0 || len(got.Skipped) > 0 {
		t.Errorf("validate: exit code = %d, skipped %v, problems:\n%s", code, got.Skipped, out)
	}
}

// exampleDocuments: every sample document has a named type and passes the
// lowest bar with no finding, advisory notes included.
func exampleDocuments(t *testing.T, root string) {
	env, _, _ := repoEnv(t, root)
	w, err := openWorkspace(context.Background(), env, nil)
	if err != nil {
		t.Fatal(err)
	}
	docs := w.corpus.Index.Documents()
	if len(docs) == 0 {
		t.Fatal("the example has no sample document")
	}
	bar := w.model.Bars[0].Name
	for _, d := range docs {
		if d.Type == contract.FallbackType {
			t.Errorf("%s: no type matches it, so it falls back to %q", d.Path, d.Type)
		}
		code, out, errOut := run(t, root, "check", d.Path, "--bar", bar, "--format", "json")
		var got struct {
			Findings []json.RawMessage `json:"findings"`
		}
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Errorf("%s: check output is not JSON: %v\n%s%s", d.Path, err, out, errOut)
			continue
		}
		if code != ExitOK || len(got.Findings) > 0 {
			t.Errorf("%s: check --bar %s: exit code = %d, %d findings\n%s", d.Path, bar, code, len(got.Findings), out)
		}
	}
}

// exampleContracts: every criterion has both anchors, and no contract file
// holds more than four criteria.
func exampleContracts(t *testing.T, root string) {
	v := validateTree(os.DirFS(root), root)
	if !v.complete {
		t.Fatalf("the configuration does not load: %v", v.Problems)
	}
	perFile := map[string]int{}
	seen := map[string]bool{}
	for _, name := range v.contracts.Types() {
		for _, it := range v.contracts.For(name).Of(contract.KindCriterion) {
			if seen[it.File+"#"+it.ID] {
				continue
			}
			seen[it.File+"#"+it.ID] = true
			perFile[it.File]++
			for _, k := range []string{"pass_anchor", "fail_anchor"} {
				if s, _ := it.Fields[k].(string); strings.TrimSpace(s) == "" {
					t.Errorf("%s: criterion %q has no %s", it.File, it.ID, k)
				}
			}
		}
	}
	for file, n := range perFile {
		if n > 4 {
			t.Errorf("%s: %d criteria, the cap is 4", file, n)
		}
	}
}

var (
	urlRE   = regexp.MustCompile(`(?i)\b(https?|ftp)://|\bwww\.`)
	emailRE = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+`)
	hostRE  = regexp.MustCompile(`(?i)\b[a-z0-9-]+(\.[a-z0-9-]+)*\.(com|org|net|io|dev|edu|gov|int|co|ai|app|cloud|local|internal|example)\b`)
)

// exampleHoldsNoAddress: no file holds a URL, an email address or a host
// name. The check is cheap and imperfect; review does the rest.
func exampleHoldsNoAddress(t *testing.T, root string) {
	err := filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		for name, re := range map[string]*regexp.Regexp{"URL": urlRE, "email address": emailRE, "host name": hostRE} {
			if m := re.FindString(string(b)); m != "" {
				t.Errorf("%s: holds a %s: %q", filepath.ToSlash(rel), name, m)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
