package keys

import (
	"reflect"
	"sort"
	"strings"
)

// Paths lists the dotted `toml` path of every leaf key of the decoder struct
// t, under prefix. A struct field is walked into; a map from string to struct
// contributes <name> as the segment for the key the file author chooses. A
// field with no toml tag, or the tag "-", is skipped.
func Paths(t reflect.Type, prefix string) []string {
	t = deref(t)
	var out []string
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("toml"), ",")
		if name == "" || name == "-" {
			continue
		}
		p := name
		if prefix != "" {
			p = prefix + "." + name
		}
		ft := deref(f.Type)
		if ft.Kind() == reflect.Map && ft.Key().Kind() == reflect.String {
			if el := deref(ft.Elem()); el.Kind() == reflect.Struct {
				out = append(out, Paths(el, p+".<name>")...)
				continue
			}
		}
		if ft.Kind() == reflect.Struct {
			out = append(out, Paths(ft, p)...)
			continue
		}
		out = append(out, p)
	}
	return out
}

func deref(t reflect.Type) reflect.Type {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t
}

// Diff compares the value rows of table (rows of Type Table are skipped) with
// the paths the decoder has, and returns one line per disagreement, sorted:
// empty when they agree.
func Diff(table []Key, paths []string) []string {
	have := map[string]bool{}
	for _, p := range paths {
		have[p] = true
	}
	listed := map[string]bool{}
	var out []string
	for _, k := range table {
		if k.Type == Table {
			continue
		}
		if listed[k.Path] {
			out = append(out, "the table lists "+k.Path+" twice")
		}
		listed[k.Path] = true
		if !have[k.Path] {
			out = append(out, "the table lists "+k.Path+", which the decoder lacks")
		}
	}
	for _, p := range paths {
		if !listed[p] {
			out = append(out, "the decoder has "+p+", which the table lacks")
		}
	}
	sort.Strings(out)
	return out
}
