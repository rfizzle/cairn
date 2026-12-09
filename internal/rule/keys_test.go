package rule

import (
	"slices"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/keys"
)

// allowedKeys asks the builder of an item which keys it reads, by building an
// item that has none of them.
func allowedKeys(kind, typ string) []string {
	fields := map[string]any{"id": "x", "bar": "structure"}
	if typ != "" {
		fields["type"] = typ
	}
	it := contract.Item{ID: "x", Kind: kind, Bar: "structure", Fields: fields}
	_, p := builder{}.construct(it)
	var out []string
	for k := range p.allowed {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// rows returns the key rows whose path is prefix + "." + one segment.
func rows(prefix string) []string {
	var out []string
	for _, k := range Keys {
		rest, ok := strings.CutPrefix(k.Path, prefix+".")
		if ok && !strings.Contains(rest, ".") && k.Type != keys.Table && k.Type != keys.TableArray {
			out = append(out, rest)
		}
	}
	slices.Sort(out)
	return out
}

func without(s []string, drop ...string) []string {
	var out []string
	for _, v := range s {
		if !slices.Contains(drop, v) {
			out = append(out, v)
		}
	}
	return out
}

// The tables are a second copy of what the builders read; this is what stops
// them lagging.
func TestKeysMatchTheBuilders(t *testing.T) {
	cases := []struct {
		name, prefix, kind, typ string
		drop                    []string
	}{
		{"metadata entry", "metadata.<name>", contract.KindMetadata, "", []string{"id"}},
		{"section item", "section", contract.KindSection, "", nil},
		{"header item", "header", contract.KindHeader, "", nil},
		{"rule common", "rule", contract.KindRule, "", nil},
	}
	for _, typ := range []string{TypeHeader, TypeSection, TypePattern, TypeField, TypeLink, TypeUnique, TypeExec} {
		cases = append(cases, struct {
			name, prefix, kind, typ string
			drop                    []string
		}{"rule " + typ, "rule." + typ, contract.KindRule, typ, append(slices.Clone(commonKeys), "type")})
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := rows(c.prefix)
			want := without(allowedKeys(c.kind, c.typ), c.drop...)
			if !slices.Equal(got, want) {
				t.Errorf("the table lists %v, the builder reads %v", got, want)
			}
		})
	}
}

func TestKeyRowsAreComplete(t *testing.T) {
	for _, k := range Keys {
		if k.Description == "" || k.Type == "" {
			t.Errorf("%s needs a type and a description", k.Path)
		}
		if k.Type != keys.Table && k.Type != keys.TableArray && (k.Default == "" || k.Required == "" || k.Allowed == "") {
			t.Errorf("%s needs a default, a required and an allowed value", k.Path)
		}
	}
}

// Every rule type the builder knows has a table, so a new type cannot be
// left off the page.
func TestEveryRuleTypeHasATable(t *testing.T) {
	for _, typ := range []string{TypeHeader, TypeSection, TypePattern, TypeField, TypeLink, TypeUnique, TypeExec} {
		found := false
		for _, k := range Keys {
			if k.Path == "rule."+typ && k.Type == keys.Table {
				found = true
			}
		}
		if !found {
			t.Errorf("no table for rule type %s", typ)
		}
	}
}
