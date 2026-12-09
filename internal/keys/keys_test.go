package keys

import (
	"reflect"
	"strings"
	"testing"
)

type inner struct {
	Field string `toml:"field"`
}

type decoder struct {
	Name  string            `toml:"name"`
	Skip  string            `toml:"-"`
	Plain string            // no tag
	Sub   *inner            `toml:"sub"`
	Named map[string]*inner `toml:"named"`
}

func TestPaths(t *testing.T) {
	got := Paths(reflect.TypeOf(decoder{}), "")
	want := []string{"name", "sub.field", "named.<name>.field"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Paths = %v, want %v", got, want)
	}
}

func TestDiff(t *testing.T) {
	paths := []string{"a", "b"}
	if d := Diff([]Key{{Path: "a"}, {Path: "t", Type: Table}, {Path: "b"}}, paths); len(d) != 0 {
		t.Fatalf("agreeing table: %v", d)
	}
	d := strings.Join(Diff([]Key{{Path: "a"}, {Path: "c"}}, paths), "\n")
	for _, want := range []string{"lists c, which the decoder lacks", "has b, which the table lacks"} {
		if !strings.Contains(d, want) {
			t.Errorf("Diff = %q, missing %q", d, want)
		}
	}
}

func TestRender(t *testing.T) {
	out := Render(Page{
		Title: "Reference: x", Lead: "lead.", Rules: []string{"a rule"},
		Keys: []Key{
			{Path: "t", Type: Table, Description: "the t table"},
			{Path: "t.k", Type: "string", Default: "none", Required: "no", Allowed: "a | b", Error: "bad\nworse", Description: "means k", Example: "\"a\""},
		},
		Examples: []Example{{Title: "Minimal", Body: "[t]\nk = \"a\"\n"}},
	})
	for _, want := range []string{
		"# Reference: x", "- a rule", "### `[t]`", "the t table",
		"| `t.k` | string | none | no | a \\| b | means k Example: `\"a\"`. |",
		"| `t.k` | bad<br>worse |", "## Minimal", "```toml\n[t]\nk = \"a\"\n```",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("page lacks %q:\n%s", want, out)
		}
	}
	if !strings.HasSuffix(out, "\n") || strings.HasSuffix(out, "\n\n") {
		t.Error("page must end in exactly one newline")
	}
}

type event struct {
	Date string `json:"date"`
}

type record struct {
	ID      string                       `json:"id"`
	Marks   map[string]int               `json:"marks"`
	History []event                      `json:"history"`
	Grades  map[string]map[string]*event `json:"grades"`
}

func TestPathsTag(t *testing.T) {
	got := PathsTag(reflect.TypeOf(record{}), "", "json")
	want := []string{"id", "marks", "history[].date", "grades.<name>.<name>.date"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("PathsTag = %v, want %v", got, want)
	}
}

func TestRenderArraysHeadingsAndTopLevel(t *testing.T) {
	out := Render(Page{
		Title: "Reference: y", Lead: "lead.", Lang: "json", ErrorsLead: "Read errors.",
		Sections: []Section{{Title: "Extra", Body: "Some prose.\n"}},
		Keys: []Key{
			{Path: "id", Type: "string", Default: "none", Required: "yes", Allowed: "text", Description: "the id"},
			{Path: "item", Type: TableArray, Description: "the items"},
			{Path: "item.kind", Type: "string", Default: "none", Required: "yes", Allowed: "text", Description: "the kind"},
			{Path: "item.a", Type: Table, Heading: "[[item]] with kind = \"a\"", Description: "kind a"},
			{Path: "item.a.size", Type: "integer", Default: "none", Required: "no", Allowed: "1 or more", Description: "the size"},
		},
		Examples: []Example{{Title: "One", Body: "{}\n"}},
	})
	for _, want := range []string{
		"## Extra\n\nSome prose.\n\n## Keys", "### `top level`", "### `[[item]]`", "### `[[item]] with kind = \"a\"`",
		"| `item.a.size` |", "Read errors.", "```json\n{}\n```",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("page lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "### `[id]`") || strings.Contains(out, "### `[item.a]`") {
		t.Errorf("a top-level key or an overridden heading got its path heading:\n%s", out)
	}
}
