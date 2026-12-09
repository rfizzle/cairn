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
