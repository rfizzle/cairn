package model

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func fsOf(toml string) fstest.MapFS {
	return fstest.MapFS{File: {Data: []byte(toml)}}
}

func TestLoadAbsentFileGivesDefaults(t *testing.T) {
	m, err := Load(fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(m.Corpus.Include, []string{"**/*.md"}) {
		t.Errorf("include = %v", m.Corpus.Include)
	}
	if len(m.Bars) != 2 || m.Bars[0].Name != "structure" || m.Bars[1].Name != "substance" {
		t.Errorf("bars = %v", m.Bars)
	}
	if m.Lifecycle.RetiredField != "archived" || !reflect.DeepEqual(m.Lifecycle.RetiredValues, []string{"true"}) || m.Lifecycle.VersionField != "version" {
		t.Errorf("lifecycle = %+v", m.Lifecycle)
	}
	if len(m.Types) != 0 || m.Judge.Exec != nil || m.Judge.LLM != nil {
		t.Errorf("types or judge not empty: %+v", m)
	}
}

func TestLoadEmptyFileGivesDefaults(t *testing.T) {
	m, err := Load(fsOf(""))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Corpus.Include) != 1 || len(m.Bars) != 2 {
		t.Errorf("model = %+v", m)
	}
}

func TestLoadFixtureModel(t *testing.T) {
	m, err := Load(os.DirFS("../../testdata/handbook"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, ty := range m.Types {
		names = append(names, ty.Name)
	}
	want := []string{"value", "standard", "proposal", "decision", "runbook", "glossary"}
	if !reflect.DeepEqual(names, want) {
		t.Errorf("types in file order = %v, want %v", names, want)
	}
	if m.Corpus.Name != "engineering-handbook" {
		t.Errorf("name = %q", m.Corpus.Name)
	}
	if m.Bars[0].Description == "" {
		t.Error("bar description lost")
	}
	dec := m.Types[3]
	if !reflect.DeepEqual(dec.MustReference, []Alternatives{{"standard", "value"}}) {
		t.Errorf("must_reference = %v", dec.MustReference)
	}
	if !m.Types[0].MayReferenceSet || len(m.Types[0].MayReference) != 0 {
		t.Errorf("may_reference = %v set=%v", m.Types[0].MayReference, m.Types[0].MayReferenceSet)
	}
	if g := m.Types[5]; g.Tier != "" || g.Match.Directory != "Glossary" {
		t.Errorf("glossary = %+v", g)
	}
	if !reflect.DeepEqual(m.Tiers.Orthogonal, []string{"glossary"}) {
		t.Errorf("orthogonal = %v", m.Tiers.Orthogonal)
	}
}

const full = `
[cairn]
min_version = "0.3.0"

[corpus]
include = ["**/*.md"]
exclude = ["Templates/**", "**/README.md"]
packs = ["handbook"]
navigation_sections = ["Related"]

[tiers]
order = ["foundational", "applied"]
orthogonal = ["notes"]
orthogonal_documents = ["Home.md"]

[lifecycle]
retired = { field = "status", values = ["Deprecated", "Archived"] }
version = { field = "rev" }

[types.proposal]
tier = "applied"
match = { path = "Proposals/**/Proposal.md" }
must_reference = ["standard | record"]

[types.record]
tier = "applied"
match = { path_regex = '^Decisions/ADR-\d{3} - .+\.md$', h1 = "ADR" }

[types.standard]
tier = "foundational"
match = { filename = "Std - *.md", h1_regex = '^(Runbook|Playbook): ', content_regex = '^\| Decision \| Status \|' }
may_reference = ["standard"]

[types.notes]
match = { directory = "Notes/" }

[judge.exec]
command = ["claude", "-p"]
model = "m-1"

[judge.llm]
provider = "anthropic"
model = "m-2"
`

func TestLoadFullModel(t *testing.T) {
	m, err := Load(fsOf(full))
	if err != nil {
		t.Fatal(err)
	}
	if m.Cairn.MinVersion != "0.3.0" {
		t.Errorf("min_version = %q", m.Cairn.MinVersion)
	}
	if !reflect.DeepEqual(m.Corpus.Packs, []string{"handbook"}) || !reflect.DeepEqual(m.Corpus.NavigationSections, []string{"Related"}) {
		t.Errorf("corpus = %+v", m.Corpus)
	}
	if !reflect.DeepEqual(m.Tiers.OrthogonalDocuments, []string{"Home.md"}) {
		t.Errorf("orthogonal_documents = %v", m.Tiers.OrthogonalDocuments)
	}
	if m.Lifecycle.RetiredField != "status" || len(m.Lifecycle.RetiredValues) != 2 || m.Lifecycle.VersionField != "rev" {
		t.Errorf("lifecycle = %+v", m.Lifecycle)
	}
	rec := m.Types[1]
	if !rec.Match.PathRegex.MatchString("Decisions/ADR-001 - Pick a database.md") || rec.Match.H1 != "ADR" {
		t.Errorf("record match = %+v", rec.Match)
	}
	std := m.Types[2]
	if got := std.Match.Keys(); !reflect.DeepEqual(got, []string{"filename", "h1_regex", "content_regex"}) {
		t.Errorf("match keys = %v", got)
	}
	if !std.Match.ContentRegex.MatchString("intro\n| Decision | Status |\n") {
		t.Error("content_regex is not multi-line")
	}
	if m.Types[3].Match.Directory != "Notes" {
		t.Errorf("directory = %q", m.Types[3].Match.Directory)
	}
	if m.Judge.Exec == nil || m.Judge.Exec.Model != "m-1" || m.Judge.LLM == nil || m.Judge.LLM.Provider != "anthropic" {
		t.Errorf("judge = %+v", m.Judge)
	}
	if m.Judge.Exec.Timeout != DefaultJudgeTimeout || m.Judge.Exec.Env != nil || m.Judge.Exec.Parallel != 1 {
		t.Errorf("exec defaults: timeout %s, env %v, parallel %d", m.Judge.Exec.Timeout, m.Judge.Exec.Env, m.Judge.Exec.Parallel)
	}
}

func TestLoadJudgeExecEnvAndTimeout(t *testing.T) {
	m, err := Load(fsOf("[judge.exec]\ncommand = [\"./judge.sh\"]\nenv = [\"HOME\", \"JUDGE_KEY_FILE\"]\ntimeout = \"45s\"\nparallel = 8\n"))
	if err != nil {
		t.Fatal(err)
	}
	if e := m.Judge.Exec; e.Timeout != 45*time.Second || e.Parallel != 8 || !reflect.DeepEqual(e.Env, []string{"HOME", "JUDGE_KEY_FILE"}) {
		t.Errorf("exec = %+v", e)
	}
}

func TestLoadErrors(t *testing.T) {
	const types = `
[tiers]
order = ["low", "high"]
[types.a]
tier = "low"
match = { directory = "A" }
`
	cases := []struct {
		name string
		toml string
		want []string // every one must appear in the error
	}{
		{"syntax error", "[corpus\nname = 1", []string{File + ":2:", "table name"}},
		{"unknown top-level key", "[corpus]\nname = \"x\"\n\n[bogus]\nx = 1\n", []string{File + ":4:", "bogus"}},
		{"unknown nested key", "[corpus]\nname = \"x\"\ncolour = 1\n", []string{File + ":3:", "corpus.colour", "unknown key"}},
		{"unknown judge", "[judge.other]\ncommand = [\"x\"]\n", []string{"judge.other", "unknown key"}},
		{"wrong type", "[corpus]\ninclude = \"x\"\n", []string{"include"}},
		{"bad min_version", "[cairn]\nmin_version = \"1.2\"\n", []string{File + ":2:", "cairn.min_version", "N.N.N"}},
		{"empty include", "[corpus]\ninclude = []\n", []string{"corpus.include", "at least one"}},
		{"bad glob", "[corpus]\nexclude = [\"[\"]\n", []string{"corpus.exclude", "valid glob"}},
		{"bad pack name", "[corpus]\npacks = [\"A/b\"]\n", []string{"corpus.packs"}},
		{"empty bars", "[bars]\norder = []\n", []string{"bars.order", "at least one"}},
		{"duplicate bar", "[bars]\norder = [\"a\", \"a\"]\n", []string{"bars.order", "twice"}},
		{"bar table not in order", "[bars]\norder = [\"a\"]\n[bars.b]\ndescription = \"x\"\n", []string{File + ":3:", "bars.b", "not in bars.order"}},
		{"unknown bar key", "[bars]\norder = [\"a\"]\n[bars.a]\ncolour = \"x\"\n", []string{"bars.a.colour", "unknown key"}},
		{"duplicate tier", "[tiers]\norder = [\"a\", \"a\"]\n", []string{"tiers.order", "twice"}},
		{"orthogonal undefined", "[tiers]\northogonal = [\"ghost\"]\n", []string{"tiers.orthogonal", "ghost"}},
		{"orthogonal document absolute", "[tiers]\northogonal_documents = [\"/Home.md\"]\n", []string{"tiers.orthogonal_documents", "relative"}},
		{"type without tier", "[types.a]\nmatch = { directory = \"A\" }\n", []string{File + ":1:", "types.a.tier", "required"}},
		{"type tier unknown", types + "[types.b]\ntier = \"mid\"\nmatch = { directory = \"B\" }\n", []string{"types.b.tier", "tiers.order"}},
		{"fallback type", types + "[types.document]\ntier = \"low\"\nmatch = { directory = \"D\" }\n", []string{"types.document", "fallback"}},
		{"type name", types + "[types.Bad_Name]\ntier = \"low\"\nmatch = { directory = \"D\" }\n", []string{"types.Bad_Name"}},
		{"no match", types + "[types.b]\ntier = \"low\"\n", []string{"types.b.match", "at least one"}},
		{"empty match", types + "[types.b]\ntier = \"low\"\nmatch = {}\n", []string{"types.b.match", "at least one"}},
		{"unknown match key", types + "[types.b]\ntier = \"low\"\nmatch = { directory = \"B\", bogus = \"x\" }\n", []string{"types.b.match.bogus", "valid keys are directory"}},
		{"empty match value", types + "[types.b]\ntier = \"low\"\nmatch = { h1 = \"\" }\n", []string{"types.b.match.h1", "empty"}},
		{"bad path_regex", types + "[types.b]\ntier = \"low\"\nmatch = { path_regex = \"(\" }\n", []string{"types.b.match.path_regex", "regular expression"}},
		{"bad content_regex", types + "[types.b]\ntier = \"low\"\nmatch = { content_regex = \"[\" }\n", []string{"types.b.match.content_regex"}},
		{"bad filename glob", types + "[types.b]\ntier = \"low\"\nmatch = { filename = \"[\" }\n", []string{"types.b.match.filename", "glob"}},
		{"filename with slash", types + "[types.b]\ntier = \"low\"\nmatch = { filename = \"a/b.md\" }\n", []string{"types.b.match.filename", "not a path"}},
		{"directory escapes", types + "[types.b]\ntier = \"low\"\nmatch = { directory = \"../x\" }\n", []string{"types.b.match.directory"}},
		{"must_reference empty alternative", types + "[types.b]\ntier = \"low\"\nmatch = { directory = \"B\" }\nmust_reference = [\"a |\"]\n", []string{"types.b.must_reference", "empty alternative"}},
		{"must_reference undefined", types + "[types.b]\ntier = \"low\"\nmatch = { directory = \"B\" }\nmust_reference = [\"a | ghost\"]\n", []string{"types.b.must_reference", "ghost"}},
		{"may_reference undefined", types + "[types.b]\ntier = \"low\"\nmatch = { directory = \"B\" }\nmay_reference = [\"ghost\"]\n", []string{"types.b.may_reference", "ghost"}},
		{"target not a bar", types + "[types.b]\ntier = \"low\"\ntarget = \"gold\"\nmatch = { directory = \"B\" }\n",
			[]string{File + ":9:", `types.b.target: "gold" is not a bar of bars.order (structure, substance)`}},
		{"target empty", types + "[types.b]\ntier = \"low\"\ntarget = \"\"\nmatch = { directory = \"B\" }\n", []string{"types.b.target"}},
		{"require without type", types + "[[require]]\nmin = 1\n", []string{File + ":7:", "require[0].type", "required"}},
		{"require undefined type", types + "[[require]]\ntype = \"ghost\"\n", []string{File + ":8:", "require[0].type", `type "ghost" is not defined under [types]`}},
		{"require duplicate type", types + "[[require]]\ntype = \"a\"\n\n[[require]]\ntype = \"a\"\n", []string{File + ":11:", "require[1].type", "listed twice"}},
		{"require negative min", types + "[[require]]\ntype = \"a\"\nmin = -1\n", []string{File + ":9:", "require[0].min", "0 or more"}},
		{"require zero max", types + "[[require]]\ntype = \"a\"\nmax = 0\n", []string{File + ":9:", "require[0].max", "at least 1"}},
		{"require max below min", types + "[[require]]\ntype = \"a\"\nmin = 3\nmax = 2\n", []string{File + ":10:", "require[0].max", "less than min (3)"}},
		{"require unknown key", types + "[[require]]\ntype = \"a\"\nexactly = 1\n", []string{"require.exactly", "unknown key"}},
		{"retired without values", "[lifecycle]\nretired = { field = \"status\" }\n", []string{"lifecycle.retired.values"}},
		{"retired without field", "[lifecycle]\nretired = { values = [\"x\"] }\n", []string{"lifecycle.retired.field"}},
		{"retired empty value", "[lifecycle]\nretired = { field = \"s\", values = [\"\"] }\n", []string{"lifecycle.retired.values", "empty"}},
		{"version without field", "[lifecycle]\nversion = {}\n", []string{"lifecycle.version.field"}},
		{"exec without command", "[judge.exec]\nmodel = \"m\"\n", []string{File + ":1:", "judge.exec.command", "required"}},
		{"llm without model", "[judge.llm]\nprovider = \"p\"\n", []string{"judge.llm.model", "required"}},
		{"exec env value", "[judge.exec]\ncommand = [\"j\"]\nenv = [\"TOKEN=abc\"]\n", []string{File + ":3:", "judge.exec.env", `"TOKEN=abc" is not an environment variable name`}},
		{"exec env twice", "[judge.exec]\ncommand = [\"j\"]\nenv = [\"HOME\", \"HOME\"]\n", []string{"judge.exec.env", `"HOME" is listed twice`}},
		{"exec timeout bad", "[judge.exec]\ncommand = [\"j\"]\ntimeout = \"soon\"\n", []string{File + ":3:", "judge.exec.timeout", "positive duration"}},
		{"exec timeout zero", "[judge.exec]\ncommand = [\"j\"]\ntimeout = \"0s\"\n", []string{"judge.exec.timeout", "positive duration"}},
		{"exec parallel zero", "[judge.exec]\ncommand = [\"j\"]\nparallel = 0\n", []string{File + ":3:", "judge.exec.parallel", "must be a whole number from 1 to 8, not 0"}},
		{"exec parallel nine", "[judge.exec]\ncommand = [\"j\"]\nparallel = 9\n", []string{File + ":3:", "judge.exec.parallel", "not 9"}},
		{"exec parallel negative", "[judge.exec]\ncommand = [\"j\"]\nparallel = -2\n", []string{File + ":3:", "judge.exec.parallel"}},
		{"exec parallel fraction", "[judge.exec]\ncommand = [\"j\"]\nparallel = 1.5\n", []string{"parallel"}},
		{"exec parallel text", "[judge.exec]\ncommand = [\"j\"]\nparallel = \"4\"\n", []string{"parallel"}},
		{"llm without provider", "[judge.llm]\nmodel = \"m\"\n", []string{"judge.llm.provider", "required"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(fsOf(tc.toml))
			if err == nil {
				t.Fatal("no error")
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q lacks %q", err, w)
				}
			}
		})
	}
}

func TestLoadLibraryShape(t *testing.T) {
	m, err := Load(fsOf(`
[tiers]
order = ["main"]
[types.charter]
tier = "main"
target = "substance"
match = { directory = "C" }
[types.note]
tier = "main"
match = { directory = "N" }
[[require]]
type = "charter"
max = 1
[[require]]
type = "note"
min = 0
`))
	if err != nil {
		t.Fatal(err)
	}
	if m.Types[0].Target != "substance" || m.Types[1].Target != "" {
		t.Errorf("targets = %q, %q", m.Types[0].Target, m.Types[1].Target)
	}
	want := []Require{{Type: "charter", Min: 1, Max: 1}, {Type: "note", Min: 0}}
	if !reflect.DeepEqual(m.Require, want) {
		t.Errorf("require = %+v, want %+v", m.Require, want)
	}
	if !m.Require[0].HasMax() || m.Require[1].HasMax() {
		t.Error("HasMax is wrong")
	}
}

func TestLoadReportsEveryProblem(t *testing.T) {
	_, err := Load(fsOf("[cairn]\nmin_version = \"x\"\n[corpus]\ninclude = []\n"))
	if err == nil {
		t.Fatal("no error")
	}
	for _, w := range []string{"cairn.min_version", "corpus.include"} {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("error %q lacks %q", err, w)
		}
	}
}

func TestLoadTypeOrderIsFileOrder(t *testing.T) {
	src := `
[tiers]
order = ["t"]
[types.zeta]
tier = "t"
match = { directory = "Z" }
[types.alpha]
tier = "t"
match = { directory = "A" }
[types.mid]
tier = "t"
match = { directory = "M" }
`
	m, err := Load(fsOf(src))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, ty := range m.Types {
		got = append(got, ty.Name)
	}
	if want := []string{"zeta", "alpha", "mid"}; !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}
