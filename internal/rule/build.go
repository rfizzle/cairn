package rule

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/model"
)

// builder builds the rules of one type's contract.
type builder struct {
	c        contract.Contract
	typ      model.Type
	opts     Options
	sections map[string]bool // the [[section]] ids of every type's contract
}

// commonKeys are the keys every item may have whatever its type. The item's
// kind adds its own: a rule has type, a section has authoritative and
// derivation, which the corpus reads.
var commonKeys = []string{"id", "bar", "message", "fix", "level", "description"}

func (b builder) build(it contract.Item) (Rule, error) {
	r, p := b.construct(it)
	p.checkUnknown()
	if len(p.errs) > 0 {
		return nil, errors.Join(p.errs...)
	}
	return r, nil
}

// construct reads the parameters of it with the builder of its kind and type.
// The returned params hold the keys that builder asked for and every problem
// found, unknown keys not yet among them.
func (b builder) construct(it contract.Item) (Rule, *params) {
	p := newParams(it)
	var r Rule
	switch it.Kind {
	case contract.KindHeader:
		r = buildHeader(p)
	case contract.KindSection:
		p.allow("authoritative", "derivation")
		p.boolean("authoritative")
		p.boolean("derivation")
		r = buildSection(p, b, true)
	case contract.KindMetadata:
		r = buildField(p, it.ID)
	case contract.KindRule:
		p.allow("type")
		switch t, _ := it.Fields["type"].(string); t {
		case TypeHeader:
			r = buildHeader(p)
		case TypeSection:
			r = buildSection(p, b, false)
		case TypePattern:
			r = buildPattern(p, b)
		case TypeField:
			field, _ := p.str("field", true)
			r = buildField(p, field)
		case TypeLink:
			r = buildLink(p, b.typ)
		case TypeUnique:
			r = buildUnique(p)
		case TypeExec:
			r = buildExec(p, b.opts)
		default:
			p.fail("type", "%q is not a rule type: header, section, pattern, field, link, unique or exec", t)
		}
	default:
		p.fail("", "a %s item is not a rule", it.Kind)
	}
	return r, p
}

// params reads the parameters of one item and collects what is wrong with
// them.
type params struct {
	it      contract.Item
	prefix  string // the dotted key of the item in its file: rule, section, header or metadata.<field>
	allowed map[string]bool
	errs    []error
	base    base
}

func newParams(it contract.Item) *params {
	prefix := it.Kind
	if it.Kind == contract.KindMetadata {
		prefix = "metadata." + it.ID
	}
	p := &params{it: it, prefix: prefix, allowed: map[string]bool{}}
	p.allow(commonKeys...)
	bar := it.Bar
	if bar == "none" {
		bar = ""
	}
	p.base = base{id: it.ID, layer: it.Layer, bar: bar}
	p.base.message, _ = p.str("message", false)
	p.base.fix, _ = p.str("fix", false)
	level, _ := p.str("level", false)
	switch level {
	case "":
		level = "error"
		if bar == "" {
			level = "note"
		}
	case "error", "warning", "note":
	default:
		p.fail("level", "%q is not error, warning or note", level)
	}
	p.base.level = level
	return p
}

func (p *params) allow(keys ...string) {
	for _, k := range keys {
		p.allowed[k] = true
	}
}

func (p *params) fail(key, format string, args ...any) {
	k := p.prefix
	if key != "" {
		k += "." + key
	}
	p.errs = append(p.errs, &contract.Error{File: p.it.File, Line: p.it.Line, Key: k, Msg: fmt.Sprintf(format, args...)})
}

func (p *params) has(key string) bool {
	_, ok := p.it.Fields[key]
	return ok
}

// checkUnknown reports every key the item's type did not ask for.
func (p *params) checkUnknown() {
	var extra []string
	for k := range p.it.Fields {
		if !p.allowed[k] {
			extra = append(extra, k)
		}
	}
	sort.Strings(extra)
	for _, k := range extra {
		p.fail(k, "unknown key for this kind of rule")
	}
}

// str reads a string. A missing key is an error when required.
func (p *params) str(key string, required bool) (string, bool) {
	p.allow(key)
	v, ok := p.it.Fields[key]
	if !ok {
		if required {
			p.fail(key, "is required")
		}
		return "", false
	}
	s, isStr := v.(string)
	if !isStr {
		p.fail(key, "must be a string")
		return "", false
	}
	return s, true
}

func (p *params) boolean(key string) (value, set bool) {
	p.allow(key)
	v, ok := p.it.Fields[key]
	if !ok {
		return false, false
	}
	b, isBool := v.(bool)
	if !isBool {
		p.fail(key, "must be true or false")
		return false, false
	}
	return b, true
}

func (p *params) integer(key string) (int, bool) {
	p.allow(key)
	v, ok := p.it.Fields[key]
	if !ok {
		return 0, false
	}
	n, isInt := v.(int64)
	if !isInt || n < 1 {
		p.fail(key, "must be a whole number of at least 1")
		return 0, false
	}
	return int(n), true
}

// list reads a string or a list of strings.
func (p *params) list(key string) ([]string, bool) {
	p.allow(key)
	v, ok := p.it.Fields[key]
	if !ok {
		return nil, false
	}
	switch x := v.(type) {
	case string:
		return []string{x}, true
	case []string:
		return x, true
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			s, isStr := e.(string)
			if !isStr {
				p.fail(key, "must be a string or a list of strings")
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	}
	p.fail(key, "must be a string or a list of strings")
	return nil, false
}

func (p *params) regex(key string) (*regexp.Regexp, bool) {
	s, ok := p.str(key, false)
	if !ok {
		return nil, false
	}
	re, err := regexp.Compile(s)
	if err != nil {
		p.fail(key, "%s", strings.TrimPrefix(err.Error(), "error parsing regexp: "))
		return nil, false
	}
	return re, true
}

// aliases returns the headings of the [[section]] item id of this type's
// contract. A section only some types define matches nothing in the others,
// so a universal rule may name it; an id no contract defines is an error of
// the item's key.
func (b builder) aliases(p *params, key, id string) []string {
	if a, ok := sectionAliases(b.c, id); ok && a != nil {
		return a
	}
	if !b.sections[id] {
		p.fail(key, "%q names no [[section]] id of any contract", id)
	}
	return []string{}
}

// checkCriterion reports a criterion whose section names no [[section]] id of
// any contract, as a pattern rule's scope is reported, and an applies_when
// test that cannot be run as Applies runs it. The shape of the keys is
// checked when the file is read.
func (b builder) checkCriterion(it contract.Item) error {
	p := &params{it: it, prefix: it.Kind, allowed: map[string]bool{}}
	if id, ok := it.Fields["section"].(string); ok {
		b.aliases(p, "section", id)
	}
	if t, ok := it.Fields[appliesWhen].(map[string]any); ok {
		b.checkAppliesWhen(p, it, t)
	}
	return errors.Join(p.errs...)
}

// checkAppliesWhen reports a section test naming no [[section]] id of any
// contract, a find that does not compile, a scope outside the pattern rule's
// vocabulary or naming no [[section]], and a find that an anchor does not
// match: an anchor shows the property, so it holds the subject, and a test
// that calls an anchor not applicable is a broken pattern.
func (b builder) checkAppliesWhen(p *params, it contract.Item, t map[string]any) {
	const key = appliesWhen + "."
	if id, ok := t[appliesSection].(string); ok {
		b.aliases(p, key+appliesSection, id)
	}
	pattern, ok := t[appliesFind].(string)
	if !ok {
		return
	}
	if s, ok := t[appliesScope].(string); ok {
		switch {
		case s == scopeBody, s == scopeLine:
		case strings.HasPrefix(s, scopeSections):
			b.aliases(p, key+appliesScope, strings.TrimPrefix(s, scopeSections))
		default:
			p.fail(key+appliesScope, "%q is not body, line or sections:<id>", s)
		}
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		p.fail(key+appliesFind, "%s", strings.TrimPrefix(err.Error(), "error parsing regexp: "))
		return
	}
	for _, anchor := range []string{"pass_anchor", "fail_anchor"} {
		if s, _ := it.Fields[anchor].(string); !re.MatchString(s) {
			p.fail(key+appliesFind, "%s does not match the %s: an anchor shows the property, so it holds the subject the pattern looks for", pattern, anchor)
		}
	}
}

// sectionAliases returns the headings of the live [[section]] item id of c.
func sectionAliases(c contract.Contract, id string) ([]string, bool) {
	return c.SectionHeadings(id)
}
