package model

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/rfizzle/cairn/internal/tomlpos"
)

// The raw shapes mirror the file; the validator turns them into a Model.

type rawModel struct {
	Cairn     rawCairn                  `toml:"cairn"`
	Corpus    rawCorpus                 `toml:"corpus"`
	Bars      map[string]toml.Primitive `toml:"bars"`
	Tiers     rawTiers                  `toml:"tiers"`
	Types     map[string]rawType        `toml:"types"`
	Require   []rawRequire              `toml:"require"`
	Lifecycle rawLifecycle              `toml:"lifecycle"`
	Judge     rawJudge                  `toml:"judge"`
}

type rawCairn struct {
	MinVersion string `toml:"min_version"`
}

type rawCorpus struct {
	Name               string   `toml:"name"`
	Include            []string `toml:"include"`
	Exclude            []string `toml:"exclude"`
	Packs              []string `toml:"packs"`
	NavigationSections []string `toml:"navigation_sections"`
}

type rawBar struct {
	Description string `toml:"description"`
}

type rawTiers struct {
	Order               []string `toml:"order"`
	Orthogonal          []string `toml:"orthogonal"`
	OrthogonalDocuments []string `toml:"orthogonal_documents"`
}

type rawType struct {
	Tier          string   `toml:"tier"`
	Target        string   `toml:"target"`
	Match         rawMatch `toml:"match"`
	MustReference []string `toml:"must_reference"`
	MayReference  []string `toml:"may_reference"`
}

type rawMatch struct {
	Directory    string `toml:"directory"`
	Filename     string `toml:"filename"`
	Path         string `toml:"path"`
	PathRegex    string `toml:"path_regex"`
	H1           string `toml:"h1"`
	H1Regex      string `toml:"h1_regex"`
	ContentRegex string `toml:"content_regex"`
}

type rawLifecycle struct {
	Retired *struct {
		Field  string   `toml:"field"`
		Values []string `toml:"values"`
	} `toml:"retired"`
	Version *struct {
		Field string `toml:"field"`
	} `toml:"version"`
}

type rawJudge struct {
	Exec *struct {
		Command  []string `toml:"command"`
		Model    string   `toml:"model"`
		Env      []string `toml:"env"`
		Timeout  *string  `toml:"timeout"`
		Parallel *int     `toml:"parallel"`
	} `toml:"exec"`
	LLM *struct {
		Provider string `toml:"provider"`
		Model    string `toml:"model"`
	} `toml:"llm"`
}

var (
	nameRE    = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	versionRE = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
	envNameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// fallbackType is the type of a document no match table claims; a model may
// not define it.
const fallbackType = "document"

type validator struct {
	md   *toml.MetaData
	loc  *tomlpos.Locator
	errs []error
}

func newValidator(src []byte, md *toml.MetaData) *validator {
	return &validator{md: md, loc: tomlpos.New(src)}
}

func (v *validator) errf(key []string, format string, args ...any) {
	line, _ := v.loc.Find(key)
	v.errs = append(v.errs, &Error{
		File: File,
		Line: line,
		Key:  toml.Key(key).String(),
		Msg:  fmt.Sprintf(format, args...),
	})
}

// errAt is errf for a key whose line is already known, with the key written
// out, as an entry of a [[table]] is.
func (v *validator) errAt(line int, key, format string, args ...any) {
	v.errs = append(v.errs, &Error{File: File, Line: line, Key: key, Msg: fmt.Sprintf(format, args...)})
}

// strs returns the value of an optional string array: the default when the key
// is absent from the file.
func (v *validator) strs(have bool, got, def []string) []string {
	if have {
		return append([]string{}, got...)
	}
	return append([]string(nil), def...)
}

func (v *validator) build(r rawModel) Model {
	m := defaults()

	if k := r.Cairn.MinVersion; v.md.IsDefined("cairn", "min_version") {
		if !versionRE.MatchString(k) {
			v.errf([]string{"cairn", "min_version"}, "%q is not a version of the form N.N.N", k)
		}
		m.Cairn.MinVersion = k
	}

	v.corpus(&m, r.Corpus)
	v.bars(&m, r.Bars)
	v.tiers(&m, r.Tiers)
	v.types(&m, r.Types)
	v.require(&m, r.Require)
	v.lifecycle(&m, r.Lifecycle)
	v.judge(&m, r.Judge)
	v.references(&m)
	return m
}

func (v *validator) corpus(m *Model, r rawCorpus) {
	c := &m.Corpus
	c.Name = r.Name
	c.Include = v.strs(v.md.IsDefined("corpus", "include"), r.Include, defaultInclude)
	c.Exclude = v.strs(v.md.IsDefined("corpus", "exclude"), r.Exclude, nil)
	c.Packs = v.strs(v.md.IsDefined("corpus", "packs"), r.Packs, nil)
	c.NavigationSections = v.strs(v.md.IsDefined("corpus", "navigation_sections"), r.NavigationSections, defaultNavigation)

	if len(c.Include) == 0 {
		v.errf([]string{"corpus", "include"}, "must list at least one glob")
	}
	for _, key := range []string{"include", "exclude"} {
		globs := c.Include
		if key == "exclude" {
			globs = c.Exclude
		}
		for _, g := range globs {
			v.glob([]string{"corpus", key}, g)
		}
	}
	for _, p := range c.Packs {
		if !nameRE.MatchString(p) {
			v.errf([]string{"corpus", "packs"}, "%q is not a pack name (lower case letters, digits and hyphens)", p)
		}
	}
	seen := map[string]bool{}
	for _, p := range c.Packs {
		if seen[p] {
			v.errf([]string{"corpus", "packs"}, "pack %q is listed twice", p)
		}
		seen[p] = true
	}
	for _, s := range c.NavigationSections {
		if strings.TrimSpace(s) == "" {
			v.errf([]string{"corpus", "navigation_sections"}, "a heading may not be empty")
		}
	}
}

func (v *validator) glob(key []string, g string) {
	if g == "" {
		v.errf(key, "a glob may not be empty")
		return
	}
	if _, err := path.Match(g, "x"); err != nil {
		v.errf(key, "%q is not a valid glob: %v", g, err)
	}
}

func (v *validator) bars(m *Model, raw map[string]toml.Primitive) {
	var order []string
	if p, ok := raw["order"]; ok {
		if err := v.md.PrimitiveDecode(p, &order); err != nil {
			v.errf([]string{"bars", "order"}, "must be a list of bar names: %v", err)
			return
		}
		if len(order) == 0 {
			v.errf([]string{"bars", "order"}, "must list at least one bar")
			return
		}
	} else {
		order = defaultBars
	}

	desc := map[string]string{}
	for name, p := range raw {
		if name == "order" {
			continue
		}
		var b rawBar
		if err := v.md.PrimitiveDecode(p, &b); err != nil {
			v.errf([]string{"bars", name}, "must be a table with a description: %v", err)
			continue
		}
		desc[name] = b.Description
	}

	m.Bars = nil
	seen := map[string]bool{}
	for _, n := range order {
		switch {
		case !nameRE.MatchString(n):
			v.errf([]string{"bars", "order"}, "%q is not a bar name (lower case letters, digits and hyphens)", n)
		case seen[n]:
			v.errf([]string{"bars", "order"}, "bar %q is listed twice", n)
		}
		seen[n] = true
		m.Bars = append(m.Bars, Bar{Name: n, Description: desc[n]})
	}
	extra := make([]string, 0, len(desc))
	for name := range desc {
		extra = append(extra, name)
	}
	sort.Strings(extra)
	for _, name := range extra {
		if !seen[name] {
			v.errf([]string{"bars", name}, "bar %q is not in bars.order", name)
		}
	}
}

func (v *validator) tiers(m *Model, r rawTiers) {
	t := &m.Tiers
	t.Order = append([]string{}, r.Order...)
	t.Orthogonal = append([]string{}, r.Orthogonal...)
	t.OrthogonalDocuments = append([]string{}, r.OrthogonalDocuments...)

	seen := map[string]bool{}
	for _, n := range t.Order {
		switch {
		case !nameRE.MatchString(n):
			v.errf([]string{"tiers", "order"}, "%q is not a tier name (lower case letters, digits and hyphens)", n)
		case seen[n]:
			v.errf([]string{"tiers", "order"}, "tier %q is listed twice", n)
		}
		seen[n] = true
	}
	for _, d := range t.OrthogonalDocuments {
		if bad := badRelPath(d); bad != "" {
			v.errf([]string{"tiers", "orthogonal_documents"}, "%q %s", d, bad)
		}
	}
}

func (v *validator) types(m *Model, raw map[string]rawType) {
	// The decoder gives a map; the file gives the order, and the first
	// match wins, so the order is part of the model.
	var names []string
	seen := map[string]bool{}
	for _, k := range v.md.Keys() {
		if len(k) >= 2 && k[0] == "types" && !seen[k[1]] {
			seen[k[1]] = true
			names = append(names, k[1])
		}
	}

	orthogonal := map[string]bool{}
	for _, o := range m.Tiers.Orthogonal {
		orthogonal[o] = true
	}
	tiers := map[string]bool{}
	for _, t := range m.Tiers.Order {
		tiers[t] = true
	}

	for _, name := range names {
		r := raw[name]
		key := []string{"types", name}
		t := Type{Name: name, Tier: r.Tier}
		switch {
		case name == fallbackType:
			v.errf(key, "%q is the built-in fallback type and cannot be defined", name)
		case !nameRE.MatchString(name):
			v.errf(key, "%q is not a type name (lower case letters, digits and hyphens)", name)
		}

		switch {
		case r.Tier == "" && !orthogonal[name]:
			v.errf(append(key, "tier"), "is required unless the type is listed in tiers.orthogonal")
		case r.Tier != "" && !tiers[r.Tier]:
			v.errf(append(key, "tier"), "%q is not in tiers.order", r.Tier)
		}

		if v.md.IsDefined("types", name, "target") {
			v.target(m, name, r.Target)
			t.Target = r.Target
		}

		t.Match = v.match(key, r.Match)

		for _, e := range r.MustReference {
			alts := Alternatives{}
			for _, a := range strings.Split(e, "|") {
				a = strings.TrimSpace(a)
				if a == "" {
					v.errf(append(key, "must_reference"), "%q has an empty alternative; write types as \"a | b\"", e)
					alts = nil
					break
				}
				alts = append(alts, a)
			}
			if alts != nil {
				t.MustReference = append(t.MustReference, alts)
			}
		}
		if v.md.IsDefined("types", name, "may_reference") {
			t.MayReferenceSet = true
			t.MayReference = append([]string{}, r.MayReference...)
		}
		m.Types = append(m.Types, t)
	}
}

func (v *validator) match(typeKey []string, r rawMatch) Match {
	key := append(append([]string{}, typeKey...), "match")
	var out Match
	set := 0
	field := func(name, value string) bool {
		if !v.md.IsDefined(append(append([]string{}, key...), name)...) {
			return false
		}
		set++
		if value == "" {
			v.errf(append(append([]string{}, key...), name), "may not be empty")
			return false
		}
		return true
	}
	sub := func(name string) []string { return append(append([]string{}, key...), name) }

	if field("directory", r.Directory) {
		if bad := badRelPath(strings.TrimSuffix(r.Directory, "/")); bad != "" {
			v.errf(sub("directory"), "%q %s", r.Directory, bad)
		}
		out.Directory = path.Clean(strings.TrimSuffix(r.Directory, "/"))
	}
	if field("filename", r.Filename) {
		if strings.Contains(r.Filename, "/") {
			v.errf(sub("filename"), "%q must be a file name glob, not a path; use path", r.Filename)
		}
		v.glob(sub("filename"), r.Filename)
		out.Filename = r.Filename
	}
	if field("path", r.Path) {
		v.glob(sub("path"), r.Path)
		out.Path = r.Path
	}
	if field("path_regex", r.PathRegex) {
		out.PathRegex = v.regex(sub("path_regex"), r.PathRegex, false)
		out.PathRegexSource = r.PathRegex
	}
	if field("h1", r.H1) {
		out.H1 = r.H1
	}
	if field("h1_regex", r.H1Regex) {
		out.H1Regex = v.regex(sub("h1_regex"), r.H1Regex, false)
		out.H1RegexSource = r.H1Regex
	}
	if field("content_regex", r.ContentRegex) {
		out.ContentRegex = v.regex(sub("content_regex"), r.ContentRegex, true)
		out.ContentRegexSource = r.ContentRegex
	}
	if set == 0 {
		v.errf(key, "needs at least one of directory, filename, path, path_regex, h1, h1_regex, content_regex")
	}
	return out
}

func (v *validator) regex(key []string, expr string, multiline bool) *regexp.Regexp {
	src := expr
	if multiline {
		src = "(?m)" + expr
	}
	re, err := regexp.Compile(src)
	if err != nil {
		v.errf(key, "%q is not a valid regular expression: %v", expr, err)
		return nil
	}
	return re
}

func (v *validator) lifecycle(m *Model, r rawLifecycle) {
	l := &m.Lifecycle
	if r.Retired != nil {
		key := []string{"lifecycle", "retired"}
		if r.Retired.Field == "" {
			v.errf(append(key, "field"), "is required and may not be empty")
		}
		if !v.md.IsDefined("lifecycle", "retired", "values") || len(r.Retired.Values) == 0 {
			v.errf(append(key, "values"), "is required and must list at least one value")
		}
		for _, s := range r.Retired.Values {
			if s == "" {
				v.errf(append(key, "values"), "a value may not be empty")
			}
		}
		l.RetiredField = r.Retired.Field
		l.RetiredValues = append([]string{}, r.Retired.Values...)
	}
	if r.Version != nil {
		if r.Version.Field == "" {
			v.errf([]string{"lifecycle", "version", "field"}, "is required and may not be empty")
		}
		l.VersionField = r.Version.Field
	}
}

func (v *validator) judge(m *Model, r rawJudge) {
	if e := r.Exec; e != nil {
		key := []string{"judge", "exec"}
		if len(e.Command) == 0 {
			v.errf(append(key, "command"), "is required: the program and its arguments, as a list")
		} else if e.Command[0] == "" {
			v.errf(append(key, "command"), "the program may not be empty")
		}
		j := &JudgeExec{Command: append([]string{}, e.Command...), Model: e.Model, Timeout: DefaultJudgeTimeout, Parallel: 1}
		seen := map[string]bool{}
		for _, name := range e.Env {
			switch {
			case !envNameRE.MatchString(name):
				v.errf(append(key, "env"), "%q is not an environment variable name: letters, digits and _, not starting with a digit; give names only, never values", name)
			case seen[name]:
				v.errf(append(key, "env"), "%q is listed twice", name)
			}
			seen[name] = true
			j.Env = append(j.Env, name)
		}
		v.judgeLimits(key, e.Timeout, e.Parallel, j)
		m.Judge.Exec = j
	}
	if l := r.LLM; l != nil {
		key := []string{"judge", "llm"}
		if l.Provider == "" {
			v.errf(append(key, "provider"), "is required")
		}
		if l.Model == "" {
			v.errf(append(key, "model"), "is required: the pinned model")
		}
		m.Judge.LLM = &JudgeLLM{Provider: l.Provider, Model: l.Model}
	}
}

// judgeLimits reads judge.exec.timeout and judge.exec.parallel into j, which
// holds their defaults; key is the judge.exec table.
func (v *validator) judgeLimits(key []string, timeout *string, parallel *int, j *JudgeExec) {
	if timeout != nil {
		d, err := time.ParseDuration(*timeout)
		if err != nil || d <= 0 {
			v.errf(append(key, "timeout"), "%q is not a positive duration such as \"120s\"", *timeout)
		} else {
			j.Timeout = d
		}
	}
	if parallel != nil {
		if n := *parallel; n < 1 || n > MaxJudgeParallel {
			v.errf(append(key, "parallel"), "must be a whole number from 1 to %d, not %d", MaxJudgeParallel, n)
		} else {
			j.Parallel = n
		}
	}
}

// references checks that every type named by tiers.orthogonal, must_reference
// and may_reference is defined.
func (v *validator) references(m *Model) {
	known := map[string]bool{}
	for _, t := range m.Types {
		known[t.Name] = true
	}
	for _, o := range m.Tiers.Orthogonal {
		if !known[o] {
			v.errf([]string{"tiers", "orthogonal"}, "type %q is not defined under [types]", o)
		}
	}
	for i, r := range m.Require {
		if r.Type != "" && !known[r.Type] {
			v.errAt(v.loc.At("require", i, "type"), fmt.Sprintf("require[%d].type", i), "type %q is not defined under [types]", r.Type)
		}
	}
	for _, t := range m.Types {
		for _, alts := range t.MustReference {
			for _, a := range alts {
				if !known[a] {
					v.errf([]string{"types", t.Name, "must_reference"}, "type %q is not defined under [types]", a)
				}
			}
		}
		for _, a := range t.MayReference {
			if !known[a] {
				v.errf([]string{"types", t.Name, "may_reference"}, "type %q is not defined under [types]", a)
			}
		}
	}
}

// unknownKeys reports every key the decoder did not use. A bad key inside a
// match table lists the valid ones.
func (v *validator) unknownKeys() {
	for _, k := range v.md.Undecoded() {
		msg := "unknown key"
		if len(k) == 4 && k[0] == "types" && k[2] == "match" {
			msg = "unknown match key; valid keys are directory, filename, path, path_regex, h1, h1_regex, content_regex"
		}
		v.errf(k, "%s", msg)
	}
}

// badRelPath says why p is not a root-relative, slash-separated path, or ""
// when it is one.
func badRelPath(p string) string {
	switch {
	case p == "":
		return "may not be empty"
	case strings.Contains(p, `\`):
		return "must use / as the separator"
	case strings.HasPrefix(p, "/"):
		return "must be relative to the repository root"
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." || seg == "" {
			return "must be a clean path with no empty or .. segments"
		}
	}
	return ""
}
