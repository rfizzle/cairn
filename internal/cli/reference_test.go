package cli

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rfizzle/cairn/internal/keys"
	"github.com/rfizzle/cairn/internal/model"
	"github.com/rfizzle/cairn/internal/pack"
	"github.com/rfizzle/cairn/internal/rule"
)

// requireValid fails the test for every error validate reports on fsys.
func requireValid(t *testing.T, fsys fstest.MapFS) {
	t.Helper()
	v := validateTree(fsys, t.TempDir())
	for _, p := range v.Problems {
		if p.Severity == severityError {
			t.Errorf("%s", p.text())
		}
	}
	if len(v.Skipped) > 0 {
		t.Errorf("stages skipped: %v", v.Skipped)
	}
}

// Every example on the generated model page is a file validate accepts.
func TestModelReferenceExamplesValidate(t *testing.T) {
	for _, e := range model.Reference.Examples {
		t.Run(e.Title, func(t *testing.T) {
			requireValid(t, fstest.MapFS{model.File: {Data: []byte(e.Body)}})
		})
	}
}

// files splits an example into the files it holds. Each starts with a line
// "# File: <path>".
func files(t *testing.T, e keys.Example) fstest.MapFS {
	t.Helper()
	fsys := fstest.MapFS{}
	for _, part := range strings.Split("\n"+e.Body, "\n# File: ")[1:] {
		path, body, _ := strings.Cut(part, "\n")
		fsys[path] = &fstest.MapFile{Data: []byte(body)}
	}
	if len(fsys) == 0 {
		t.Fatalf("%s: no # File: line", e.Title)
	}
	return fsys
}

// The model the contract and pack examples are written against: the default
// bars, one tier, and the type standard.
const exampleModel = `[tiers]
order = ["canonical"]

[types.standard]
tier  = "canonical"
match = { directory = "Standards" }
`

// The example test has teeth: a contract with a key no rule reads is an error.
func TestExampleModelRejectsABadContract(t *testing.T) {
	fsys := fstest.MapFS{
		model.File:                       {Data: []byte(exampleModel)},
		".cairn/contracts/standard.toml": {Data: []byte("[[rule]]\nid = \"x\"\ntype = \"unique\"\nfield = \"h1\"\nbar = \"structure\"\nbogus = 1\n")},
	}
	v := validateTree(fsys, t.TempDir())
	for _, p := range v.Problems {
		if p.Severity == severityError {
			return
		}
	}
	t.Error("validate accepted a rule with an unknown key")
}

// Every example on the generated contract page is a set of contract files
// validate accepts.
func TestContractReferenceExamplesValidate(t *testing.T) {
	for _, e := range rule.ContractReference.Examples {
		t.Run(e.Title, func(t *testing.T) {
			fsys := files(t, e)
			fsys[model.File] = &fstest.MapFile{Data: []byte(exampleModel)}
			requireValid(t, fsys)
		})
	}
}

// Every example on the generated pack page is a pack validate accepts, turned
// on by the model.
func TestPackReferenceExamplesValidate(t *testing.T) {
	for _, e := range pack.Reference.Examples {
		t.Run(e.Title, func(t *testing.T) {
			fsys := files(t, e)
			fsys[model.File] = &fstest.MapFile{Data: []byte("[corpus]\npacks = [\"notes\"]\n\n" + exampleModel)}
			requireValid(t, fsys)
		})
	}
}
