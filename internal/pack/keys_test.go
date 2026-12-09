package pack

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/keys"
)

func rowsUnder(prefix string) []string {
	var out []string
	for _, k := range Keys {
		rest, ok := strings.CutPrefix(k.Path, prefix)
		if ok && k.Type != keys.Table && k.Type != keys.TableArray {
			out = append(out, rest)
		}
	}
	slices.Sort(out)
	return out
}

// The table is a second copy of the decoder's keys; this is what stops it
// lagging.
func TestKeysMatchTheDecoder(t *testing.T) {
	var paths []string
	for _, p := range keys.Paths(reflect.TypeOf(rawFile{}), "") {
		switch p {
		case "resolver", "metadata.source", "header", "rule":
			continue // free-form tables, described by their own rows
		}
		paths = append(paths, p)
	}
	var file []keys.Key
	for _, k := range Keys {
		if !strings.HasPrefix(k.Path, "resolver.") && !strings.HasPrefix(k.Path, "metadata.source.") {
			file = append(file, k)
		}
	}
	for _, d := range keys.Diff(file, paths) {
		t.Error(d)
	}
}

func TestResolverKeysMatchTheParser(t *testing.T) {
	want := slices.Clone(resolverKeys)
	slices.Sort(want)
	if got := rowsUnder("resolver."); !slices.Equal(got, want) {
		t.Errorf("the table lists %v, the parser reads %v", got, want)
	}
}

func TestSourceKeysMatchTheParser(t *testing.T) {
	var kinds []string
	for kind := range sourceKeys {
		kinds = append(kinds, kind)
	}
	slices.Sort(kinds)
	var listed []string
	for _, k := range Keys {
		if rest, ok := strings.CutPrefix(k.Path, "metadata.source."); ok && k.Type == keys.Table {
			listed = append(listed, rest)
		}
	}
	slices.Sort(listed)
	if !slices.Equal(listed, kinds) {
		t.Fatalf("the table has a section for %v, the parser knows %v", listed, kinds)
	}
	for _, kind := range kinds {
		want := slices.Clone(sourceKeys[kind])
		slices.Sort(want)
		if got := rowsUnder("metadata.source." + kind + "."); !slices.Equal(got, want) {
			t.Errorf("%s: the table lists %v, the parser reads %v", kind, got, want)
		}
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

// The files and the snippets of the page parse. The examples are also given
// to validate, in the cli package.
func TestExamplesParse(t *testing.T) {
	for _, e := range Reference.Examples {
		if _, err := Parse(File("notes"), "notes", []byte(e.Body)); err != nil {
			t.Errorf("%s: %v", e.Title, err)
		}
	}
	for _, s := range Reference.Sections {
		for _, block := range strings.Split(s.Body, "```toml\n")[1:] {
			body, _, _ := strings.Cut(block, "```")
			src := "[pack]\nname = \"notes\"\n\n" + body
			if _, err := Parse(File("notes"), "notes", []byte(src)); err != nil {
				t.Errorf("%s: %v\n%s", s.Title, err, body)
			}
		}
	}
}
