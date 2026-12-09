package state

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"

	"github.com/rfizzle/cairn/internal/hash"
)

// entry is one key of an object being laid out; val is already rendered.
type entry struct{ key, val string }

// enc writes v as compact JSON without HTML escaping. Map keys come out
// sorted, which is what makes a leaf record one stable line.
func enc(v any) string {
	var buf bytes.Buffer
	e := json.NewEncoder(&buf)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		panic("state: encode: " + err.Error()) // only strings, ints and maps of them go in
	}
	return strings.TrimSuffix(buf.String(), "\n")
}

// leaf renders a record as one line with its keys sorted: the struct goes
// through a map, as the format requires.
func leaf(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic("state: encode: " + err.Error())
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		panic("state: decode: " + err.Error())
	}
	return enc(m)
}

// object lays out entries sorted by key, one per line, at the given indent.
func object(indent int, es []entry) string {
	if len(es) == 0 {
		return "{}"
	}
	sort.Slice(es, func(i, j int) bool { return es[i].key < es[j].key })
	pad := strings.Repeat("  ", indent+1)
	var sb strings.Builder
	sb.WriteString("{\n")
	for i, e := range es {
		sb.WriteString(pad + enc(e.key) + ": " + e.val)
		if i < len(es)-1 {
			sb.WriteString(",")
		}
		sb.WriteString("\n")
	}
	sb.WriteString(strings.Repeat("  ", indent) + "}")
	return sb.String()
}

func array(indent int, lines []string) string {
	if len(lines) == 0 {
		return "[]"
	}
	pad := strings.Repeat("  ", indent+1)
	var sb strings.Builder
	sb.WriteString("[\n")
	for i, l := range lines {
		sb.WriteString(pad + l)
		if i < len(lines)-1 {
			sb.WriteString(",")
		}
		sb.WriteString("\n")
	}
	sb.WriteString(strings.Repeat("  ", indent) + "]")
	return sb.String()
}

// Marshal returns the bytes of a state file: UTF-8, LF, two-space indent, keys
// sorted at every level, each leaf record on one line, a trailing newline.
func Marshal(d *Doc) []byte {
	v := d.HashVersion
	if v == 0 {
		v = hash.HashVersion
	}
	bars := []entry{{"met", enc(d.Bars.Met)}}
	for name, a := range d.Bars.Level {
		if a.ContractItems == nil {
			a.ContractItems = map[string]string{}
		}
		if a.Tolerated == nil {
			a.Tolerated = map[string]int{}
		}
		bars = append(bars, entry{name, leaf(a)})
	}
	top := []entry{
		{"bars", object(1, bars)},
		{"content_hash", enc(d.ContentHash)},
		{"hash_version", enc(v)},
	}
	if len(d.Pins) > 0 {
		var es []entry
		for k, p := range d.Pins {
			es = append(es, entry{k, leaf(p)})
		}
		top = append(top, entry{"pins", object(1, es)})
	}
	if len(d.Grades) > 0 {
		var es []entry
		for crit, byKey := range d.Grades {
			var inner []entry
			for k, g := range byKey {
				inner = append(inner, entry{k, leaf(g)})
			}
			es = append(es, entry{crit, object(2, inner)})
		}
		top = append(top, entry{"grades", object(1, es)})
	}
	if len(d.Overrides) > 0 {
		var es []entry
		for k, o := range d.Overrides {
			es = append(es, entry{k, leaf(o)})
		}
		top = append(top, entry{"overrides", object(1, es)})
	}
	lines := make([]string, len(d.History))
	for i, e := range d.History {
		lines[i] = leaf(e)
	}
	top = append(top, entry{"history", array(1, lines)})
	return []byte(object(0, top) + "\n")
}
