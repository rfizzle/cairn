package rule_test

import (
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestImports guards the package's place: a rule result cannot depend on
// what was attested, so rule never imports state, drift, bar or judge.
func TestImports(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	forbidden := []string{"state", "drift", "bar", "judge", "cli"}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			for _, bad := range forbidden {
				if p == "github.com/rfizzle/cairn/internal/"+bad || strings.HasPrefix(p, "github.com/rfizzle/cairn/internal/"+bad+"/") {
					t.Errorf("%s imports %s", name, p)
				}
			}
		}
	}
}
