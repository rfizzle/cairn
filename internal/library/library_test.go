package library

import (
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/model"
)

func TestCheck(t *testing.T) {
	docs := func(n int) []string {
		return append([]string(nil), []string{"B.md", "A.md", "C.md"}[:n]...)
	}
	cases := []struct {
		name   string
		req    []model.Require
		counts map[string][]string
		want   []string // "rule region message"
	}{
		{"no requirements", nil, map[string][]string{"charter": docs(3)}, nil},
		{"default min met", []model.Require{{Type: "charter", Min: 1}}, map[string][]string{"charter": docs(1)}, nil},
		{"zero required", []model.Require{{Type: "charter", Min: 0}}, nil, nil},
		{"min missing", []model.Require{{Type: "charter", Min: 1}}, nil,
			[]string{"required-missing require[0] The library has 0 documents of type charter; it needs 1."}},
		{"min with room above", []model.Require{{Type: "runbook", Min: 2}}, map[string][]string{"runbook": docs(1)},
			[]string{"required-missing require[0] The library has 1 document of type runbook; it needs 2."}},
		{"min and max apart", []model.Require{{Type: "runbook", Min: 2, Max: 4}}, map[string][]string{"runbook": docs(1)},
			[]string{"required-missing require[0] The library has 1 document of type runbook; it needs at least 2."}},
		{"exactly one, one", []model.Require{{Type: "charter", Min: 1, Max: 1}}, map[string][]string{"charter": docs(1)}, nil},
		{"exactly one, two", []model.Require{{Type: "charter", Min: 1, Max: 1}}, map[string][]string{"charter": docs(2)},
			[]string{"required-excess require[0] The library has 2 documents of type charter; it allows 1: A.md, B.md."}},
		{"max alone, within", []model.Require{{Type: "glossary", Min: 0, Max: 2}}, map[string][]string{"glossary": docs(2)}, nil},
		{"two entries, order kept", []model.Require{{Type: "charter", Min: 1, Max: 1}, {Type: "role", Min: 1}},
			map[string][]string{"charter": docs(3)},
			[]string{
				"required-excess require[0] The library has 3 documents of type charter; it allows 1: A.md, B.md, C.md.",
				"required-missing require[1] The library has 0 documents of type role; it needs 1.",
			}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Check(model.Model{Require: c.req}, c.counts)
			var lines []string
			for _, f := range got {
				lines = append(lines, f.Rule+" "+f.Region.Section+" "+f.Message)
				if f.Layer != Layer || f.Bar != "" || f.Level != "error" || f.Doc != model.File || f.Fix == "" || f.Fingerprint == "" {
					t.Errorf("finding is malformed: %+v", f)
				}
			}
			if strings.Join(lines, "\n") != strings.Join(c.want, "\n") {
				t.Errorf("got\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(c.want, "\n"))
			}
		})
	}
}

// Check does not mutate the caller's paths.
func TestCheckKeepsCallerOrder(t *testing.T) {
	paths := []string{"B.md", "A.md"}
	Check(model.Model{Require: []model.Require{{Type: "x", Min: 1, Max: 1}}}, map[string][]string{"x": paths})
	if paths[0] != "B.md" {
		t.Errorf("paths were reordered: %v", paths)
	}
}

// The package takes plain data: it imports model and finding only.
func TestImports(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "library.go", nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("library.go"); err != nil {
		t.Fatal(err)
	}
	for _, imp := range f.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		if strings.HasPrefix(p, "github.com/rfizzle/cairn/") &&
			p != "github.com/rfizzle/cairn/internal/model" && p != "github.com/rfizzle/cairn/internal/finding" {
			t.Errorf("library imports %s", p)
		}
	}
}
