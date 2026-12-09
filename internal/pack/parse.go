package pack

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/tomlpos"
)

type rawFile struct {
	Pack struct {
		Name        string `toml:"name"`
		Description string `toml:"description"`
	} `toml:"pack"`
	Links struct {
		Wikilinks bool `toml:"wikilinks"`
	} `toml:"links"`
	Resolver []map[string]any `toml:"resolver"`
	Metadata struct {
		Source []map[string]any `toml:"source"`
	} `toml:"metadata"`
	Header []map[string]any `toml:"header"`
	Rule   []map[string]any `toml:"rule"`
}

// sourceKeys are the keys each source kind accepts besides kind.
var sourceKeys = map[string][]string{
	KindFrontMatter:    {},
	KindHeaderComments: {"fields"},
	KindTable:          {"heading", "layout", "fields"},
	KindRegex:          {"scope", "fields"},
}

// resolverKeys are the keys a resolver may have.
var resolverKeys = []string{"match", "lookup", "fold_case"}

var scopeRE = regexp.MustCompile(`^first_lines:([0-9]+)$`)

type reporter struct {
	file string
	errs []error
}

func (r *reporter) add(line int, key, format string, args ...any) {
	r.errs = append(r.errs, &Error{File: r.file, Line: line, Key: key, Msg: fmt.Sprintf(format, args...)})
}

func parse(file, name string, src []byte) (Pack, []error) {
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
		return Pack{}, rep.errs
	}
	loc := tomlpos.New(src)
	for _, k := range md.Undecoded() {
		switch {
		case k[0] == "resolver" || k[0] == "header" || k[0] == "rule":
			continue // free-form tables, checked item by item
		case k[0] == "metadata" && len(k) > 1 && k[1] == "source":
			continue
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

	p := Pack{Name: raw.Pack.Name, Description: raw.Pack.Description, File: file}
	p.Links.Wikilinks = raw.Links.Wikilinks
	switch {
	case p.Name == "":
		rep.add(loc.At("pack", -1, "name"), "pack.name", "is required")
	case p.Name != name:
		rep.add(loc.At("pack", -1, "name"), "pack.name", "%q does not match the pack's folder; expected %q", p.Name, name)
	}

	for i, r := range raw.Resolver {
		if res, ok := buildResolver(rep, loc, i, r); ok {
			p.Resolvers = append(p.Resolvers, res)
		}
	}
	for i, s := range raw.Metadata.Source {
		if src, ok := buildSource(rep, loc, i, s); ok {
			p.Sources = append(p.Sources, src)
		}
	}
	for i, h := range raw.Header {
		line := loc.At("header", i, "")
		if s, _ := h["key"].(string); strings.TrimSpace(s) == "" {
			rep.add(loc.At("header", i, "key"), "header.key", "is required: the name of the header comment")
			continue
		}
		p.Items = append(p.Items, Item{Kind: contract.KindHeader, Fields: h, Line: line})
	}
	for i, r := range raw.Rule {
		line := loc.At("rule", i, "")
		if t, _ := r["type"].(string); t == "exec" {
			checkExec(rep, loc, i, r)
		}
		p.Items = append(p.Items, Item{Kind: contract.KindRule, Fields: r, Line: line})
	}
	sort.SliceStable(p.Items, func(a, b int) bool { return p.Items[a].Line < p.Items[b].Line })
	if len(rep.errs) > 0 {
		return Pack{}, rep.errs
	}
	return p, nil
}

func buildResolver(rep *reporter, loc *tomlpos.Locator, i int, r map[string]any) (Resolver, bool) {
	start := len(rep.errs)
	fail := func(key, format string, args ...any) {
		rep.add(loc.At("resolver", i, key), "resolver."+key, format, args...)
	}
	for _, k := range sortedKeys(r) {
		if !contains(resolverKeys, k) {
			fail(k, "unknown key")
		}
	}
	res := patternResolver{}
	switch s, ok := r["match"].(string); {
	case !ok || s == "":
		fail("match", "is required: a regular expression on the link target")
	default:
		re, err := regexp.Compile(s)
		if err != nil {
			fail("match", "%s", regexpMsg(err))
			break
		}
		res.match = re
	}
	switch s, ok := r["lookup"].(string); {
	case !ok || s == "":
		fail("lookup", "is required: path, h1 or metadata:<field>")
	case !validLookup(s):
		fail("lookup", "%q is not path, h1 or metadata:<field>", s)
	default:
		res.lookup = s
	}
	if v, ok := r["fold_case"]; ok {
		b, isBool := v.(bool)
		if !isBool {
			fail("fold_case", "must be true or false")
		}
		res.fold = b
	}
	return res, len(rep.errs) == start
}

func buildSource(rep *reporter, loc *tomlpos.Locator, i int, s map[string]any) (MetadataSource, bool) {
	start := len(rep.errs)
	fail := func(key, format string, args ...any) {
		rep.add(loc.At("metadata.source", i, key), "metadata.source."+key, format, args...)
	}
	kind, _ := s["kind"].(string)
	allowed, known := sourceKeys[kind]
	if !known {
		fail("kind", "%q is not front_matter, header_comments, table or regex", kind)
		return nil, false
	}
	for _, k := range sortedKeys(s) {
		if k != "kind" && !contains(allowed, k) {
			fail(k, "unknown key for a %s source", kind)
		}
	}

	var fields fieldSpec
	if contains(allowed, "fields") {
		fields = readFields(s, fail)
		if _, ok := s["fields"]; !ok {
			fail("fields", "is required: field name = what it is called in the document")
		}
	}

	var src MetadataSource
	switch kind {
	case KindFrontMatter:
		src = frontMatter{}
	case KindHeaderComments:
		src = headerComments{fields: fields}
	case KindTable:
		t := table{layout: LayoutAuto, fields: fields}
		switch v := s["heading"].(type) {
		case string:
			t.headings = []string{v}
		case []any:
			for _, e := range v {
				h, ok := e.(string)
				if !ok || strings.TrimSpace(h) == "" {
					fail("heading", "must be a heading or a list of headings")
					break
				}
				t.headings = append(t.headings, h)
			}
		}
		if len(t.headings) == 0 {
			fail("heading", "is required: the H2 heading, or a list of aliases, of the table's section")
		}
		if v, ok := s["layout"]; ok {
			l, _ := v.(string)
			switch l {
			case LayoutKeyValue, LayoutHeaderRow, LayoutAuto:
				t.layout = l
			default:
				fail("layout", "%v is not key_value, header_row or auto", v)
			}
		}
		src = t
	case KindRegex:
		r := regex{fields: map[string]*regexp.Regexp{}}
		if v, ok := s["scope"]; ok {
			sc, _ := v.(string)
			if m := scopeRE.FindStringSubmatch(sc); m != nil {
				n, _ := strconv.Atoi(m[1])
				r.firstLines = n
			} else if sc != "all" {
				fail("scope", "%v is not first_lines:<N> or all", v)
			}
			if r.firstLines == 0 && sc != "all" && scopeRE.MatchString(sc) {
				fail("scope", "first_lines needs a count above zero")
			}
		}
		for name, pats := range fields {
			if len(pats) != 1 {
				fail("fields", "%s: a regex field takes one expression", name)
				continue
			}
			re, err := regexp.Compile(pats[0])
			if err != nil {
				fail("fields", "%s: %s", name, regexpMsg(err))
				continue
			}
			r.fields[name] = re
		}
		src = r
	}
	return src, len(rep.errs) == start
}

// readFields reads fields = { name = "Label" or ["Label", ...] }.
func readFields(s map[string]any, fail func(key, format string, args ...any)) fieldSpec {
	raw, ok := s["fields"].(map[string]any)
	if _, present := s["fields"]; present && !ok {
		fail("fields", "must be a table of field name = label")
		return nil
	}
	out := fieldSpec{}
	for _, name := range sortedKeys(raw) {
		switch v := raw[name].(type) {
		case string:
			if strings.TrimSpace(v) == "" {
				fail("fields", "%s: label is empty", name)
				continue
			}
			out[name] = []string{v}
		case []any:
			var list []string
			for _, e := range v {
				l, isStr := e.(string)
				if !isStr || strings.TrimSpace(l) == "" {
					fail("fields", "%s: labels must be non-empty strings", name)
					list = nil
					break
				}
				list = append(list, l)
			}
			if len(list) > 0 {
				out[name] = list
			} else if len(v) == 0 {
				fail("fields", "%s: label list is empty", name)
			}
		default:
			fail("fields", "%s: must be a label or a list of labels", name)
		}
	}
	if present := s["fields"] != nil; present && len(out) == 0 {
		fail("fields", "names no field")
	}
	return out
}

// checkExec validates the shape of an exec rule. The command is not run here.
func checkExec(rep *reporter, loc *tomlpos.Locator, i int, r map[string]any) {
	fail := func(key, format string, args ...any) {
		rep.add(loc.At("rule", i, key), "rule."+key, format, args...)
	}
	cmd, ok := r["command"].([]any)
	if !ok || len(cmd) == 0 {
		fail("command", "is required: the command and its arguments as a list, run without a shell")
	} else {
		for _, e := range cmd {
			if s, isStr := e.(string); !isStr || s == "" {
				fail("command", "every element must be a non-empty string")
				break
			}
		}
	}
	if v, ok := r["timeout"]; ok {
		s, _ := v.(string)
		d, err := time.ParseDuration(s)
		if err != nil || d <= 0 {
			fail("timeout", "%v is not a positive duration such as \"20s\"", v)
		}
	}
}

func regexpMsg(err error) string {
	return strings.TrimPrefix(err.Error(), "error parsing regexp: ")
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func contains(list []string, s string) bool {
	for _, e := range list {
		if e == s {
			return true
		}
	}
	return false
}
