package model

import (
	"fmt"
	"strings"
)

// Require is one [[require]] entry: how many documents of a type the library
// must hold. Min is at least 0 (default 1); Max is 0 when there is no upper
// limit, because a limit is at least 1.
//
// See docs/architecture.md#library-shape-target-and-require
type Require struct {
	Type string
	Min  int
	Max  int // 0: no upper limit
}

// HasMax says whether the entry has an upper limit.
func (r Require) HasMax() bool { return r.Max > 0 }

type rawRequire struct {
	Type string `toml:"type"`
	Min  *int   `toml:"min"`
	Max  *int   `toml:"max"`
}

// require reads the [[require]] entries. Each error names the entry and key,
// such as require[1].max, and the line of that key in its own entry. The types
// are checked against [types] by references, which runs after the types are
// built.
func (v *validator) require(m *Model, raw []rawRequire) {
	seen := map[string]bool{}
	for i, r := range raw {
		at := func(key, format string, args ...any) {
			v.errAt(v.loc.At("require", i, key), fmt.Sprintf("require[%d].%s", i, key), format, args...)
		}
		out := Require{Type: r.Type, Min: 1}
		switch {
		case r.Type == "":
			at("type", "is required: the type the library must hold")
		case seen[r.Type]:
			at("type", "type %q is listed twice", r.Type)
		}
		seen[r.Type] = true
		if r.Min != nil {
			out.Min = *r.Min
			if *r.Min < 0 {
				at("min", "must be 0 or more, not %d", *r.Min)
			}
		}
		if r.Max != nil {
			out.Max = *r.Max
			switch {
			case *r.Max < 1:
				at("max", "must be at least 1, not %d", *r.Max)
			case *r.Max < out.Min:
				at("max", "%d is less than min (%d)", *r.Max, out.Min)
			}
		}
		m.Require = append(m.Require, out)
	}
}

// target checks the target of one type: a bar of bars.order.
func (v *validator) target(m *Model, name, target string) {
	names := make([]string, len(m.Bars))
	for i, b := range m.Bars {
		names[i] = b.Name
		if b.Name == target {
			return
		}
	}
	v.errf([]string{"types", name, "target"}, "%q is not a bar of bars.order (%s)", target, strings.Join(names, ", "))
}
