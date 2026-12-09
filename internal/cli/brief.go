package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/model"
)

// runBrief is `cairn brief <type>`: the merged contract of a type as
// Markdown an author's agent reads before writing. It names the purpose,
// where the document goes, the required sections and metadata, what the type
// must reference and must not do, the criteria as questions with their
// passing anchor, and every other rule in one line with its bar.
//
// See docs/architecture.md#the-brief.
func runBrief(args []string, env Env) int {
	fl := flag.NewFlagSet("brief", flag.ContinueOnError)
	fl.SetOutput(env.Stderr)
	fl.Usage = func() { fmt.Fprintln(env.Stderr, "usage: cairn brief <type|document>") }
	pos, err := parseArgs(fl, args)
	if err != nil {
		return ExitUsage
	}
	if len(pos) != 1 {
		fl.Usage()
		return ExitUsage
	}
	arg := pos[0]
	ctx := context.Background()
	w, err := openWorkspace(ctx, env, nil)
	if err != nil {
		return configError(env, "brief", err)
	}
	known := false
	for _, t := range w.contracts.Types() {
		known = known || t == arg
	}
	_, statErr := os.Stat(filepath.Join(env.Dir, arg))
	exists := statErr == nil
	if known && exists {
		return configError(env, "brief", fmt.Errorf("%q is both a type of %s and a path; name the document as ./%s", arg, model.File, arg))
	}
	if known {
		typ, _ := modelType(w.model, arg)
		fmt.Fprint(env.Stdout, brief(w.model, typ, arg, w.contracts.For(arg)))
		return ExitOK
	}
	if !exists {
		return configError(env, "brief", fmt.Errorf("%q is not a type of %s, and no such path; the types are %s",
			arg, model.File, strings.Join(w.contracts.Types(), ", ")))
	}

	// A path resolves to its type as check does: the same corpus, the same match.
	root, _, err := repoRoot(ctx, env)
	if err != nil {
		return configError(env, "brief", err)
	}
	rel, err := rootRelative(env, root, arg)
	if err != nil {
		return configError(env, "brief", err)
	}
	if w, err = openWorkspaceWith(ctx, env, openOptions{named: []string{rel}}); err != nil {
		return configError(env, "brief", err)
	}
	for _, r := range w.corpus.Rejected {
		return configError(env, "brief", fmt.Errorf("%s: not a document: %s", r.Path, r.Reason))
	}
	d := w.corpus.Index.Doc(rel)
	if d == nil {
		return configError(env, "brief", fmt.Errorf("%s: not a document", rel))
	}
	head := fmt.Sprintf("Document %s: type %s (matched: %s)", d.Path, d.Type, d.Match.String())
	if d.Retired {
		head += "; retired, no rule runs on it"
	}
	fmt.Fprintln(env.Stdout, head)
	fmt.Fprintln(env.Stdout)
	typ, _ := modelType(w.model, d.Type)
	fmt.Fprint(env.Stdout, brief(w.model, typ, d.Type, w.contracts.For(d.Type)))
	return ExitOK
}

// brief renders the contract. Sections with nothing to say are left out.
func brief(m model.Model, typ model.Type, name string, c contract.Contract) string {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	section := func(title string, lines []string) {
		if len(lines) == 0 {
			return
		}
		line("")
		line("## %s", title)
		line("")
		for _, l := range lines {
			line("%s", l)
		}
	}
	relBar := ""
	if len(m.Bars) > 0 {
		relBar = m.Bars[0].Name
	}

	line("# Brief: %s", name)
	if p := strings.TrimSpace(c.Purpose); p != "" {
		line("")
		line("%s", strings.Join(strings.Fields(p), " "))
	}

	var where []string
	if typ.Tier != "" {
		where = append(where, fmt.Sprintf("- Tier: %s. %s", typ.Tier, tierRule(m, typ.Tier)))
	} else if typ.Name != "" {
		where = append(where, "- Tier: none. The type is orthogonal: exempt from the tier rule as source and as target.")
	} else {
		where = append(where, "- Tier: none. A document no type matches gets this type: universal checks only, no relationships check.")
	}
	if keys := matchText(typ.Match); keys != "" {
		where = append(where, "- Matched by: "+keys)
	}
	if a := c.Authoring; a.Directory != "" || a.Filename != "" || a.H1 != "" || a.Template != "" {
		var parts []string
		if a.Directory != "" || a.Filename != "" {
			parts = append(parts, "file "+strings.TrimPrefix(a.Directory+"/"+a.Filename, "/"))
		}
		if a.H1 != "" {
			parts = append(parts, fmt.Sprintf("title %q", a.H1))
		}
		if a.Template != "" {
			parts = append(parts, "template "+a.Template)
		}
		where = append(where, "- New document: "+strings.Join(parts, ", "))
	}
	section("Where it goes", where)

	var questions []string
	for _, q := range c.Authoring.Questions {
		questions = append(questions, "- "+q)
	}
	section("Answer before writing", questions)

	var sections []string
	for _, it := range c.Of(contract.KindSection) {
		required, _ := it.Fields["required"].(bool)
		if !required {
			continue
		}
		s := fmt.Sprintf("- %s: %s", it.ID, headings(it.Fields["match"]))
		if v, _ := it.Fields["derivation"].(bool); v {
			s += "; every link here is a derivation"
		}
		if v, _ := it.Fields["authoritative"].(bool); v {
			s += "; authoritative: a change here makes dependents suspect"
		}
		sections = append(sections, s+" "+barTag(it.Bar))
	}
	section("Required sections", sections)

	var meta []string
	for _, it := range c.Of(contract.KindMetadata) {
		meta = append(meta, fmt.Sprintf("- %s: %s %s", it.ID, fieldText(it.Fields), barTag(it.Bar)))
	}
	section("Metadata", meta)

	var must []string
	for _, alt := range typ.MustReference {
		must = append(must, fmt.Sprintf("- A %s, linked from a body section %s", strings.Join(alt, " or a "), barTag(relBar)))
	}
	section("Must reference", must)

	var mustNot []string
	if typ.Tier != "" {
		if later := laterTiers(m, typ.Tier); len(later) > 0 {
			mustNot = append(mustNot, fmt.Sprintf("- Link to a document of a later tier: %s %s", strings.Join(later, ", "), barTag(relBar)))
		}
	}
	if typ.MayReferenceSet {
		mustNot = append(mustNot, fmt.Sprintf("- Reference a type other than %s %s", mayList(typ.MayReference), barTag(relBar)))
	}
	for _, it := range c.Of(contract.KindRule) {
		if forbid, ok := it.Fields["forbid"].(string); ok {
			mustNot = append(mustNot, fmt.Sprintf("- Contain `%s`: %s %s", forbid, ruleText(it), barTag(it.Bar)))
		}
	}
	for _, it := range c.Of(contract.KindSection) {
		if v, _ := it.Fields["forbidden"].(bool); v {
			mustNot = append(mustNot, fmt.Sprintf("- Have a section %s %s", headings(it.Fields["match"]), barTag(it.Bar)))
		}
	}
	section("Must not", mustNot)

	var criteria []string
	for _, it := range c.Of(contract.KindCriterion) {
		q, _ := it.Fields["question"].(string)
		pass, _ := it.Fields["pass_anchor"].(string)
		criteria = append(criteria, fmt.Sprintf("- %s %s: %s Passes when: %s", it.ID, barTag(it.Bar), oneLine(q), oneLine(pass)))
	}
	section("Criteria", criteria)

	var rules []string
	for _, it := range c.Items {
		if it.Kind != contract.KindRule && it.Kind != contract.KindHeader {
			continue
		}
		if _, ok := it.Fields["forbid"]; ok {
			continue // under "Must not"
		}
		rules = append(rules, fmt.Sprintf("- %s %s: %s", it.ID, barTag(it.Bar), ruleText(it)))
	}
	section("Other rules", rules)

	var bars []string
	for _, bar := range m.Bars {
		s := "- " + bar.Name
		if bar.Description != "" {
			s += ": " + bar.Description
		}
		bars = append(bars, s)
	}
	section("Bars, lowest first", bars)
	return b.String()
}

// tierRule says which documents a document of tier may link to.
func tierRule(m model.Model, tier string) string {
	var allowed []string
	for _, t := range m.Tiers.Order {
		allowed = append(allowed, t)
		if t == tier {
			break
		}
	}
	s := "A link may target a document of tier " + allowed[0]
	if n := len(allowed); n > 1 {
		s = "A link may target a document of tier " + strings.Join(allowed[:n-1], ", ") + " or " + allowed[n-1]
	}
	if len(m.Tiers.Orthogonal) > 0 {
		s += "; " + strings.Join(m.Tiers.Orthogonal, ", ") + " documents are exempt"
	}
	return s + "."
}

func laterTiers(m model.Model, tier string) []string {
	for i, t := range m.Tiers.Order {
		if t == tier {
			return m.Tiers.Order[i+1:]
		}
	}
	return nil
}

func mayList(types []string) string {
	if len(types) == 0 {
		return "none: no inline reference at all"
	}
	return strings.Join(types, ", ")
}

func matchText(mt model.Match) string {
	var parts []string
	add := func(name, value string) {
		if value != "" {
			parts = append(parts, fmt.Sprintf("%s %q", name, value))
		}
	}
	add("directory", mt.Directory)
	add("filename", mt.Filename)
	add("path", mt.Path)
	add("path_regex", mt.PathRegexSource)
	add("h1", mt.H1)
	add("h1_regex", mt.H1RegexSource)
	add("content_regex", mt.ContentRegexSource)
	return strings.Join(parts, ", ")
}

// headings renders a match value: "Values" or "Why".
func headings(v any) string {
	var hs []string
	switch x := v.(type) {
	case string:
		hs = []string{x}
	case []string:
		hs = x
	case []any:
		for _, e := range x {
			if s, ok := e.(string); ok {
				hs = append(hs, s)
			}
		}
	}
	for i, h := range hs {
		hs[i] = fmt.Sprintf("%q", h)
	}
	return strings.Join(hs, " or ")
}

func fieldText(f map[string]any) string {
	var parts []string
	if v, _ := f["required"].(bool); v {
		parts = append(parts, "required")
	}
	if v, ok := f["pattern"].(string); ok {
		parts = append(parts, fmt.Sprintf("matches `%s`", v))
	}
	if v, ok := f["format"].(string); ok {
		parts = append(parts, "format "+v)
	}
	if v, ok := f["values"]; ok {
		parts = append(parts, "one of "+headings(v))
	}
	if len(parts) == 0 {
		return "optional"
	}
	return strings.Join(parts, ", ")
}

// ruleText is a rule's message, or its type when it has none.
func ruleText(it contract.Item) string {
	if msg, ok := it.Fields["message"].(string); ok && msg != "" {
		return oneLine(msg)
	}
	if t, ok := it.Fields["type"].(string); ok {
		return "a " + t + " rule"
	}
	return "a " + it.Kind + " rule"
}

// barTag is "[structure]", or "[advisory]" for an item with no bar.
func barTag(bar string) string {
	if bar == "" || bar == "none" {
		return "[advisory]"
	}
	return "[" + bar + "]"
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
