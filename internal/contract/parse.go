package contract

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/rfizzle/cairn/internal/tomlpos"
)

type rawFile struct {
	Contract  rawContract               `toml:"contract"`
	Authoring rawAuthoring              `toml:"authoring"`
	Metadata  map[string]map[string]any `toml:"metadata"`
	Section   []map[string]any          `toml:"section"`
	Rule      []map[string]any          `toml:"rule"`
	Criterion []map[string]any          `toml:"criterion"`
}

type rawContract struct {
	Type    string   `toml:"type"`
	Purpose string   `toml:"purpose"`
	Disable []string `toml:"disable"`
}

type rawAuthoring struct {
	Template  string   `toml:"template"`
	Directory string   `toml:"directory"`
	Filename  string   `toml:"filename"`
	H1        string   `toml:"h1"`
	Questions []string `toml:"questions"`
}

// layer is one parsed contract file, or one pack's items.
type layer struct {
	origin    Origin // Line unused
	disable   []disabled
	items     []Item
	purpose   string
	authoring Authoring
}

type disabled struct {
	id   string
	line int
}

var idRE = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

// criterionKeys are the keys a criterion may have: the ones its hash covers,
// and description and applies_when, which it does not. section is in the
// hash: it changes what the grader is shown. applies_when changes only
// whether the grader is asked.
//
// See docs/decisions.md#d14-how-is-a-criterion-not-applicable.
var criterionKeys = map[string]bool{
	"id": true, "question": true, "evidence": true, "pass_anchor": true,
	"fail_anchor": true, "bar": true, "section": true, "description": true,
	"applies_when": true,
}

// appliesWhenShape is the error of an applies_when that is not one test.
const appliesWhenShape = "a criterion's applies_when is a table with section, or find and optionally scope: applies_when = { section = \"<id>\" } or applies_when = { find = '<pattern>' }"

// reporter collects the errors of one file.
type reporter struct {
	file string
	errs []error
}

func (r *reporter) add(line int, key, format string, args ...any) {
	r.errs = append(r.errs, &Error{File: r.file, Line: line, Key: key, Msg: fmt.Sprintf(format, args...)})
}

// parseFile reads one contract file. wantType is the type the file must name in
// [contract].type, or "" when the file may not name one (universal and tier
// files).
func parseFile(file, layerName string, src []byte, wantType string, bars map[string]bool) (*layer, []error) {
	rep := &reporter{file: file}
	var raw rawFile
	md, err := toml.Decode(string(src), &raw)
	if err != nil {
		var pe toml.ParseError
		if errors.As(err, &pe) {
			rep.add(pe.Position.Line, "", "%s", pe.Message)
		} else {
			rep.add(0, "", "%s", strings.TrimPrefix(err.Error(), "toml: "))
		}
		return nil, rep.errs
	}
	loc := tomlpos.New(src)
	for _, k := range md.Undecoded() {
		switch k[0] {
		case "metadata", "section", "rule", "criterion":
			continue // free-form tables, checked item by item
		}
		line := 0
		switch len(k) {
		case 0:
		case 1:
			line = loc.At(k[0], -1, "")
		default:
			line = loc.At(k[0], -1, k[1])
		}
		rep.add(line, toml.Key(k).String(), "unknown key")
	}

	l := &layer{origin: Origin{Layer: layerName, File: file}}
	typeLine := loc.At("contract", -1, "type")
	switch {
	case wantType == "" && raw.Contract.Type != "":
		rep.add(typeLine, "contract.type", "only a type's own file names a type")
	case wantType != "" && md.IsDefined("contract", "type") && raw.Contract.Type != wantType:
		rep.add(typeLine, "contract.type", "%q does not match the file name; expected %q", raw.Contract.Type, wantType)
	}
	l.purpose = raw.Contract.Purpose
	l.authoring = Authoring(raw.Authoring)

	seenDisable := map[string]bool{}
	for _, id := range raw.Contract.Disable {
		line := loc.At("contract", -1, "disable")
		if !idRE.MatchString(id) {
			rep.add(line, "contract.disable", "%q is not an item id", id)
			continue
		}
		if seenDisable[id] {
			rep.add(line, "contract.disable", "%q is listed twice", id)
			continue
		}
		seenDisable[id] = true
		l.disable = append(l.disable, disabled{id: id, line: line})
	}

	seen := map[string]bool{}
	add := func(kind string, fields map[string]any, line int, table string, idx int) {
		it, ok := buildItem(rep, kind, fields, line, func(key string) int { return loc.At(table, idx, key) }, bars)
		if !ok {
			return
		}
		it.Origin = Origin{Layer: layerName, File: file, Line: line}
		k := kind + "\x00" + it.ID
		if seen[k] {
			rep.add(line, kind+".id", "%s %q is defined twice in this file", kind, it.ID)
			return
		}
		seen[k] = true
		if seenDisable[it.ID] {
			rep.add(line, kind+".id", "%q is both disabled and defined in this file", it.ID)
			return
		}
		l.items = append(l.items, it)
	}

	names := make([]string, 0, len(raw.Metadata))
	for name := range raw.Metadata {
		names = append(names, name)
	}
	sort.Strings(names)
	// The decoder gives a map, so the field order is the file's own.
	sort.SliceStable(names, func(i, j int) bool {
		return loc.At("metadata", -1, names[i]) < loc.At("metadata", -1, names[j])
	})
	for _, name := range names {
		fields := map[string]any{"id": name}
		for k, v := range raw.Metadata[name] {
			fields[k] = v
		}
		if _, dup := raw.Metadata[name]["id"]; dup {
			rep.add(loc.At("metadata", -1, name), "metadata."+name, "a metadata field has no id key; the field name is the id")
			continue
		}
		add(KindMetadata, fields, loc.At("metadata", -1, name), "metadata", -1)
	}
	for i, f := range raw.Section {
		add(KindSection, f, loc.At("section", i, ""), "section", i)
	}
	for i, f := range raw.Rule {
		add(KindRule, f, loc.At("rule", i, ""), "rule", i)
	}
	for i, f := range raw.Criterion {
		add(KindCriterion, f, loc.At("criterion", i, ""), "criterion", i)
	}
	if len(rep.errs) > 0 {
		return nil, rep.errs
	}
	return l, nil
}

// buildItem checks the shape of one item and returns it. at gives the line of
// a key of the item.
func buildItem(rep *reporter, kind string, fields map[string]any, line int, at func(key string) int, bars map[string]bool) (Item, bool) {
	start := len(rep.errs)
	fail := func(key, format string, args ...any) {
		l := at(key)
		if l == 0 {
			l = line
		}
		rep.add(l, kind+"."+key, format, args...)
	}
	str := func(key string) string {
		s, _ := fields[key].(string)
		return s
	}

	id := str("id")
	switch {
	case id == "":
		fail("id", "is required")
	case !idRE.MatchString(id):
		fail("id", "%q is not an item id (lower case letters, digits, hyphens and underscores)", id)
	}

	bar := str("bar")
	switch {
	case bar == "":
		fail("bar", "is required: a bar name from the model, or \"none\" for an advisory item")
	case bar != "none" && !bars[bar]:
		fail("bar", "%q is not a bar in the model, and not \"none\"", bar)
	}

	switch kind {
	case KindRule:
		if str("type") == "" {
			fail("type", "is required")
		}
	case KindCriterion:
		for _, k := range []string{"question", "evidence", "pass_anchor", "fail_anchor"} {
			if strings.TrimSpace(str(k)) == "" {
				fail(k, "is required and may not be empty")
			}
		}
		var extra []string
		for k := range fields {
			if !criterionKeys[k] {
				extra = append(extra, k)
			}
		}
		sort.Strings(extra)
		for _, k := range extra {
			fail(k, "unknown key; a criterion has id, question, evidence, pass_anchor, fail_anchor, bar, section and applies_when")
		}
		if v, set := fields["section"]; set {
			if s, isStr := v.(string); !isStr || !idRE.MatchString(s) {
				fail("section", "%v is not a section id (lower case letters, digits, hyphens and underscores): name a [[section]] item", v)
			}
		}
		if v, set := fields["applies_when"]; set {
			checkAppliesWhen(v, fail)
		}
	case KindSection, KindMetadata, KindHeader:
	default:
		rep.add(line, kind, "unknown kind of item")
	}
	if len(rep.errs) > start {
		return Item{}, false
	}

	own := make(map[string]any, len(fields))
	for k, v := range fields {
		own[k] = v
	}
	return Item{ID: id, Kind: kind, Bar: bar, Fields: own, Hash: itemHash(own)}, true
}

// checkAppliesWhen checks the shape of a criterion's applies_when: a table
// holding section, or find and optionally scope, every value a string and a
// section an id. What the values name (a [[section]], a pattern that compiles
// and that both anchors match) is checked with the rules.
func checkAppliesWhen(v any, fail func(key, format string, args ...any)) {
	const key = "applies_when"
	t, isTable := v.(map[string]any)
	if !isTable {
		fail(key, "%s", appliesWhenShape)
		return
	}
	var extra []string
	for k, x := range t {
		switch k {
		case "section", "find", "scope":
			if _, isStr := x.(string); !isStr {
				fail(key, "%s must be a string", k)
			}
		default:
			extra = append(extra, k)
		}
	}
	sort.Strings(extra)
	for _, k := range extra {
		fail(key, "%s: unknown key; %s", k, appliesWhenShape)
	}
	_, section := t["section"]
	_, find := t["find"]
	switch {
	case section == find:
		fail(key, "takes exactly one of section and find; %s", appliesWhenShape)
	case section:
		if _, scope := t["scope"]; scope {
			fail(key, "scope goes with find only: a section test has no scope")
		}
		if s, isStr := t["section"].(string); isStr && !idRE.MatchString(s) {
			fail(key, "section %q is not a section id (lower case letters, digits, hyphens and underscores): name a [[section]] item", s)
		}
	}
}
