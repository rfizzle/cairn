package execjudge_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const module = "github.com/rfizzle/cairn/"

// TestImports guards the transport's place: of the module it imports judge
// only, it opens no socket, and no package but cli imports it, so grade is
// the one command that can run a judge.
func TestImports(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		for _, p := range importsOf(t, file) {
			if strings.HasPrefix(p, module) && p != module+"internal/judge" {
				t.Errorf("%s imports %s", file, p)
			}
			if p == "net" || strings.HasPrefix(p, "net/") || p == "crypto/tls" {
				t.Errorf("%s imports %s", file, p)
			}
		}
	}

	repo := filepath.Join("..", "..", "..")
	const self = module + "internal/judge/execjudge"
	err = filepath.WalkDir(repo, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			if name := e.Name(); p != repo && (strings.HasPrefix(name, ".") || name == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		rel, _ := filepath.Rel(repo, p)
		dir := filepath.ToSlash(filepath.Dir(rel))
		for _, imp := range importsOf(t, p) {
			if imp == self && dir != "internal/cli" {
				t.Errorf("%s imports %s: only cli may", filepath.ToSlash(rel), imp)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func importsOf(t *testing.T, file string) []string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, imp := range f.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		out = append(out, p)
	}
	return out
}
