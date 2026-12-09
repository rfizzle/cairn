package judge

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const module = "github.com/rfizzle/cairn/internal/"

// TestImports guards the package's place. judge imports, of the module,
// hash and markdown only, judgetest judge and markdown only, and those two
// import nothing from the module: every package a judge reaches is a leaf.
// None of them imports a network, process or file package, so neither the
// core nor the fake can call out. (text/template brings net/url, which
// escapes strings and opens nothing.)
func TestImports(t *testing.T) {
	allowed := map[string][]string{
		".":           {"hash", "markdown"},
		"judgetest":   {"judge", "markdown"},
		"../hash":     nil,
		"../markdown": nil,
	}
	for dir, want := range allowed {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: no Go files (%v)", dir, err)
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, imp := range f.Imports {
				p, _ := strconv.Unquote(imp.Path.Value)
				if strings.HasPrefix(p, module) && !contains(want, strings.TrimPrefix(p, module)) {
					t.Errorf("%s imports %s", file, p)
				}
				if forbidden(p) {
					t.Errorf("%s imports %s", file, p)
				}
			}
		}
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func forbidden(p string) bool {
	switch {
	case p == "net" || strings.HasPrefix(p, "net/"), p == "crypto/tls":
		return true
	case p == "os" || strings.HasPrefix(p, "os/"), p == "syscall", p == "io/fs", p == "plugin", p == "unsafe":
		return true
	}
	return false
}
