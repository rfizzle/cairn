package calibration

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The package reads a file and counts; it cannot run a judge. It imports,
// of the module, tomlpos and keys only, no judge and no transport, and no
// process or network package of the standard library.
func TestImportsNoJudgeAndRunNothing(t *testing.T) {
	const module = "github.com/rfizzle/cairn/internal/"
	allowed := map[string]bool{"tomlpos": true, "keys": true}
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no Go files (%v)", err)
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
			rest, inModule := strings.CutPrefix(p, module)
			switch {
			case inModule && !allowed[rest]:
				t.Errorf("%s imports %s", file, p)
			case p == "os/exec", p == "net", strings.HasPrefix(p, "net/"), p == "crypto/tls", p == "syscall", p == "plugin", p == "unsafe":
				t.Errorf("%s imports %s", file, p)
			}
		}
	}
}
