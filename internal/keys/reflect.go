package keys

import (
	"reflect"
	"sort"
	"strings"
)

// Paths lists the dotted `toml` path of every leaf key of the decoder struct
// t, under prefix. See PathsTag.
func Paths(t reflect.Type, prefix string) []string { return PathsTag(t, prefix, "toml") }

// PathsTag lists the dotted path of every leaf key of the decoder struct t,
// under prefix, named by the struct tag tag ("toml" or "json"). A struct field
// is walked into. A map from string to a struct contributes <name> as the
// segment for the key the file author chooses, and a slice of structs
// contributes [] after its name. A map or slice whose elements hold no struct
// is a leaf. A field with no tag, or the tag "-", is skipped.
func PathsTag(t reflect.Type, prefix, tag string) []string {
	t = deref(t)
	var out []string
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get(tag), ",")
		if name == "" || name == "-" {
			continue
		}
		p := name
		if prefix != "" {
			p = prefix + "." + name
		}
		out = append(out, walk(f.Type, p, tag)...)
	}
	return out
}

func walk(t reflect.Type, p, tag string) []string {
	t = deref(t)
	switch {
	case t.Kind() == reflect.Map && t.Key().Kind() == reflect.String && holdsStruct(t.Elem()):
		return walk(t.Elem(), p+".<name>", tag)
	case t.Kind() == reflect.Slice && holdsStruct(t.Elem()):
		return walk(t.Elem(), p+"[]", tag)
	case t.Kind() == reflect.Struct:
		return PathsTag(t, p, tag)
	}
	return []string{p}
}

// holdsStruct reports whether t is a struct, or a map or slice that ends in one.
func holdsStruct(t reflect.Type) bool {
	t = deref(t)
	switch t.Kind() {
	case reflect.Struct:
		return true
	case reflect.Map, reflect.Slice:
		return holdsStruct(t.Elem())
	}
	return false
}

func deref(t reflect.Type) reflect.Type {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t
}

// Diff compares the value rows of table (rows of Type Table or TableArray are
// skipped) with the paths the decoder has, and returns one line per
// disagreement, sorted: empty when they agree.
func Diff(table []Key, paths []string) []string {
	have := map[string]bool{}
	for _, p := range paths {
		have[p] = true
	}
	listed := map[string]bool{}
	var out []string
	for _, k := range table {
		if k.Type == Table || k.Type == TableArray {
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
