package tomlpos

import "testing"

const src = `# header
title = "x"
a.b = 1

[pack]
name = "p"
"quoted key" = 2

[[rule]]
id = "r0"
spec = { k = 1 }

[[rule]]
id = "r1"

[metadata.source]
path = "p"
`

func TestFind(t *testing.T) {
	l := New([]byte(src))
	cases := []struct {
		name string
		path []string
		line int
		ok   bool
	}{
		{"top-level key", []string{"title"}, 2, true},
		{"dotted key", []string{"a", "b"}, 3, true},
		{"table header", []string{"pack"}, 5, true},
		{"key in table", []string{"pack", "name"}, 6, true},
		{"quoted key", []string{"pack", "quoted key"}, 7, true},
		{"first array element wins", []string{"rule", "id"}, 10, true},
		{"inline table key falls back to enclosing key", []string{"rule", "spec", "k"}, 11, true},
		{"missing key falls back to table", []string{"pack", "nope"}, 5, true},
		{"dotted table", []string{"metadata", "source", "path"}, 17, true},
		{"unknown", []string{"nope"}, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			line, ok := l.Find(c.path)
			if line != c.line || ok != c.ok {
				t.Errorf("Find(%q) = %d, %v; want %d, %v", c.path, line, ok, c.line, c.ok)
			}
		})
	}
}

func TestAt(t *testing.T) {
	l := New([]byte(src))
	cases := []struct {
		name  string
		table string
		idx   int
		key   []string
		line  int
	}{
		{"plain table header", "pack", -1, nil, 5},
		{"key in plain table", "pack", -1, []string{"name"}, 6},
		{"quoted key", "pack", -1, []string{"quoted key"}, 7},
		{"first array element", "rule", 0, nil, 9},
		{"key in first element", "rule", 0, []string{"id"}, 10},
		{"second array element", "rule", 1, nil, 13},
		{"key in second element", "rule", 1, []string{"id"}, 14},
		{"inline table key gives enclosing key", "rule", 0, []string{"spec", "k"}, 11},
		{"missing key gives header", "rule", 1, []string{"spec"}, 13},
		{"dotted table name", "metadata.source", -1, []string{"path"}, 17},
		{"dotted key", "", -1, []string{"a", "b"}, 3},
		{"unknown table", "nope", -1, []string{"x"}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := l.At(c.table, c.idx, c.key...); got != c.line {
				t.Errorf("At(%q, %d, %q) = %d; want %d", c.table, c.idx, c.key, got, c.line)
			}
		})
	}
}
