package rule_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/finding"
	"github.com/rfizzle/cairn/internal/rule"
	"github.com/rfizzle/cairn/internal/rule/ruletest"
)

// helperEnv names the test binary's mode when it runs as an exec command.
const helperEnv = "CAIRN_RULE_HELPER"

// TestHelperProcess is the exec rule's command in these tests: the test
// binary itself, told what to do by helperEnv. It is not a test.
func TestHelperProcess(t *testing.T) {
	mode := os.Getenv(helperEnv)
	if mode == "" {
		return
	}
	var req struct {
		Schema string `json:"schema"`
		Doc    struct{ Path, Text string }
		Rule   struct {
			ID     string         `json:"id"`
			Params map[string]any `json:"params"`
		}
	}
	if err := json.NewDecoder(os.Stdin).Decode(&req); err != nil {
		fmt.Fprintln(os.Stderr, "bad request:", err)
		os.Exit(4)
	}
	type out struct {
		Message     string `json:"message"`
		Line        int    `json:"line"`
		Section     string `json:"section,omitempty"`
		MatchedText string `json:"matched_text"`
	}
	var findings []out
	switch mode {
	case "findings": // every line holding "frobnicate", with its section
		section := ""
		sc := bufio.NewScanner(strings.NewReader(req.Doc.Text))
		for n := 1; sc.Scan(); n++ {
			l := sc.Text()
			if h, ok := strings.CutPrefix(l, "## "); ok {
				section = h
			}
			if strings.Contains(l, "frobnicate") {
				findings = append(findings, out{Message: "The term frobnicate is banned.", Line: n, Section: section, MatchedText: "frobnicate"})
			}
		}
	case "params":
		b, _ := json.Marshal(req.Rule.Params)
		findings = append(findings, out{Message: req.Schema + " " + req.Rule.ID + " " + string(b), MatchedText: "params"})
	case "none":
	case "fail":
		fmt.Fprintln(os.Stderr, "")
		fmt.Fprintln(os.Stderr, "term list not found")
		os.Exit(3)
	case "garbage":
		fmt.Fprintln(os.Stderr, "warning: list is stale")
		fmt.Println("not json")
		os.Exit(0)
	case "schema":
		fmt.Println(`{"schema":"other/1","findings":[]}`)
		os.Exit(0)
	case "sleep":
		fmt.Fprintln(os.Stderr, "loading list")
		time.Sleep(10 * time.Second)
	}
	b, _ := json.Marshal(map[string]any{"schema": rule.ExecResponseSchema, "findings": findings})
	if _, err := os.Stdout.Write(b); err != nil {
		os.Exit(5)
	}
	os.Exit(0)
}

// helperCommand is a TOML array that runs TestHelperProcess.
func helperCommand() string {
	return "[" + strconv.Quote(os.Args[0]) + ", " + strconv.Quote("-test.run=^TestHelperProcess$") + "]"
}

func helperOptions(t *testing.T, mode string) rule.Options {
	return rule.Options{Root: t.TempDir(), Env: []string{helperEnv + "=" + mode}}
}

const baseModel = `[corpus]
navigation_sections = ["Related"]
[bars]
order = ["structure", "substance"]
[bars.structure]
description = "s"
[bars.substance]
description = "t"
[tiers]
order      = ["foundational", "canonical", "applied"]
orthogonal = ["glossary"]
[types.value]
tier          = "foundational"
match         = { directory = "Values" }
may_reference = []
[types.standard]
tier           = "canonical"
match          = { directory = "Standards" }
must_reference = ["value"]
[types.proposal]
tier           = "applied"
match          = { directory = "Proposals" }
must_reference = ["standard | value"]
[types.glossary]
match = { directory = "Glossary" }
`

const (
	value    = "---\nversion: 1.0\n---\n# Small Changes\n\n## What\n\nKeep changes small.\n"
	glossary = "# Glossary\n\n## Terms\n\nA term.\n"
	standard = "---\nversion: 1.0\n---\n# Review\n\n## Values\n\nSee [Small Changes](../Values/Small.md).\n\n## Rules\n\nReview every change.\n"
)

// corpusFiles is a small corpus with the given contract files and extra or
// replaced documents.
func corpusFiles(contracts, docs map[string]string) map[string]string {
	files := map[string]string{
		".cairn/cairn.toml":     baseModel,
		"Values/Small.md":       value,
		"Glossary/Glossary.md":  glossary,
		"Standards/Review.md":   standard,
		"Proposals/Rota.md":     "# Rota\n\n## Why\n\nBased on [Review](../Standards/Review.md).\n",
		"Values/Other Value.md": "# Other Value\n\n## What\n\nText.\n",
	}
	for k, v := range contracts {
		files[contract.Dir+"/"+k] = v
	}
	for k, v := range docs {
		if v == "" {
			delete(files, k)
			continue
		}
		files[k] = v
	}
	return files
}

type env struct {
	c   *ruletest.Corpus
	set *rule.Set
}

func prepare(t *testing.T, files map[string]string, opts rule.Options) env {
	t.Helper()
	c := ruletest.MustOpen(t, files)
	set, err := rule.Prepare(c.Contracts, c.Model, opts)
	if err != nil {
		t.Fatal(err)
	}
	return env{c, set}
}

func (e env) rule(t *testing.T, typeName, id string) rule.Rule {
	t.Helper()
	for _, p := range e.set.Rules(typeName) {
		if p.Item.ID == id {
			return p.Rule
		}
	}
	t.Fatalf("type %s has no rule %s", typeName, id)
	return nil
}

func (e env) check(t *testing.T, typeName, id, doc string) []finding.Finding {
	t.Helper()
	d := e.c.Index.Doc(doc)
	if d == nil {
		t.Fatalf("%s is not a document", doc)
	}
	return e.rule(t, typeName, id).Check(context.Background(), d, e.c.Index)
}

// TestConformance runs the suite on every rule type.
func TestConformance(t *testing.T) {
	cases := []struct {
		name      string
		contracts map[string]string
		docs      map[string]string
		opts      func(t *testing.T) rule.Options
		typ, id   string
		doc       string
		layer     string
		bar       string
	}{
		{
			name:      "header",
			contracts: map[string]string{"universal.toml": "[[rule]]\nid = \"owner-header\"\ntype = \"header\"\nkey = \"Owner\"\nrequired = true\nbar = \"structure\"\n"},
			typ:       "standard", id: "owner-header", doc: "Standards/Review.md", layer: "universal", bar: "structure",
		},
		{
			name:      "section",
			contracts: map[string]string{"standard.toml": "[contract]\ntype = \"standard\"\n[[section]]\nid = \"scope\"\nmatch = [\"Scope\", \"Purpose\"]\nrequired = true\nbar = \"structure\"\n"},
			typ:       "standard", id: "scope", doc: "Standards/Review.md", layer: "type:standard", bar: "structure",
		},
		{
			name:      "pattern",
			contracts: map[string]string{"universal.toml": "[[rule]]\nid = \"placeholder\"\ntype = \"pattern\"\nforbid = '\\bTODO\\b'\nbar = \"none\"\n"},
			docs:      map[string]string{"Standards/Review.md": standard + "\nStill TODO here.\n"},
			typ:       "standard", id: "placeholder", doc: "Standards/Review.md", layer: "universal", bar: "",
		},
		{
			name:      "field",
			contracts: map[string]string{"tiers/canonical.toml": "[metadata]\nowner = { required = true, bar = \"substance\" }\n"},
			typ:       "standard", id: "owner", doc: "Standards/Review.md", layer: "tier:canonical", bar: "substance",
		},
		{
			name: "link",
			docs: map[string]string{"Standards/Review.md": standard + "\nAnd [gone](Gone.md).\n"},
			typ:  "standard", id: rule.CheckBroken, doc: "Standards/Review.md", layer: rule.LayerRelationships, bar: "structure",
		},
		{
			name:      "unique",
			contracts: map[string]string{"universal.toml": "[[rule]]\nid = \"unique-title\"\ntype = \"unique\"\nfield = \"h1\"\nbar = \"structure\"\n"},
			docs:      map[string]string{"Values/Other Value.md": "# Small Changes\n\n## What\n\nText.\n"},
			typ:       "value", id: "unique-title", doc: "Values/Small.md", layer: "universal", bar: "structure",
		},
		{
			name:      "exec",
			contracts: map[string]string{"universal.toml": "[[rule]]\nid = \"terms\"\ntype = \"exec\"\ncommand = " + helperCommand() + "\nbar = \"structure\"\n"},
			docs:      map[string]string{"Standards/Review.md": standard + "\n## Notes\n\nDo not frobnicate.\n"},
			opts:      func(t *testing.T) rule.Options { return helperOptions(t, "findings") },
			typ:       "standard", id: "terms", doc: "Standards/Review.md", layer: "universal", bar: "structure",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := corpusFiles(c.contracts, c.docs)
			var opts rule.Options
			if c.opts != nil {
				opts = c.opts(t)
			}
			e := prepare(t, files, opts)
			ruletest.TestRule(t, e.rule(t, c.typ, c.id), ruletest.Fixture{Files: files, Doc: c.doc, Layer: c.layer, Bar: c.bar})
		})
	}
}

func handbookFiles(t *testing.T) map[string]string {
	t.Helper()
	root := filepath.Join("..", "..", "testdata", "handbook")
	files := map[string]string{}
	err := fs.WalkDir(os.DirFS(root), ".", func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p)))
		files[p] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// substituteExec points the fixture pack's exec rule at the test binary.
func substituteExec(t *testing.T, files map[string]string) {
	t.Helper()
	const p = ".cairn/packs/handbook/pack.toml"
	const was = `command = ["scripts/check-terms.sh", "--cairn"]`
	if !strings.Contains(files[p], was) {
		t.Fatalf("%s no longer holds %s", p, was)
	}
	files[p] = strings.Replace(files[p], was, "command = "+helperCommand(), 1)
}

// TestWorkedExample checks the structure bar of the architecture's worked
// example: at the universal, tier and type layers, the one finding is the
// advisory paragraph-length note on "Review Turnaround", line 58, 112 words.
func TestWorkedExample(t *testing.T) {
	files := handbookFiles(t)
	substituteExec(t, files)
	e := prepare(t, files, helperOptions(t, "none"))
	d := e.c.Index.Doc("Standards/Code Review.md")
	got, err := e.set.Check(context.Background(), d, e.c.Index, "structure")
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		rule, layer, section string
		line                 int
		bar                  string
	}
	var rows []row
	for _, f := range got {
		rows = append(rows, row{f.Rule, f.Layer, f.Region.Section, f.Region.Line, f.Bar})
	}
	want := []row{{"paragraph-length", "universal", "Review Turnaround", 58, ""}}
	if fmt.Sprint(rows) != fmt.Sprint(want) {
		t.Fatalf("findings = %+v\nwant %+v", got, want)
	}
	if !strings.Contains(got[0].Message, "112 words") || got[0].Level != "note" {
		t.Errorf("paragraph-length = %+v", got[0])
	}
}

// TestFixtureExecFailsClosed runs the fixture pack as written from a root
// that lacks its script: the command does not exist, so every document gets
// one exec-failed finding at the rule's bar.
func TestFixtureExecFailsClosed(t *testing.T) {
	e := prepare(t, handbookFiles(t), rule.Options{Root: t.TempDir()})
	docs := e.c.Index.Documents()
	if len(docs) != 11 {
		t.Fatalf("%d documents, want 11", len(docs))
	}
	for _, d := range docs {
		got, err := e.set.Check(context.Background(), d, e.c.Index, "structure")
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, f := range got {
			if f.Rule != rule.ExecFailed {
				continue
			}
			n++
			if f.Bar != "structure" || f.Layer != "pack:handbook" ||
				!strings.Contains(f.Message, "banned-terms") || !strings.Contains(f.Message, "scripts/check-terms.sh") {
				t.Errorf("%s: %+v", d.Path, f)
			}
		}
		if n != 1 {
			t.Errorf("%s: %d exec-failed findings, want 1: %+v", d.Path, n, got)
		}
	}
}

func TestExec(t *testing.T) {
	contracts := func(extra string) map[string]string {
		return map[string]string{"universal.toml": "[[rule]]\nid = \"terms\"\ntype = \"exec\"\ncommand = " + helperCommand() + "\nbar = \"structure\"\nmessage = \"Banned.\"\n" + extra}
	}
	cases := []struct {
		mode, extra string
		want        []string // substrings of the one finding's message
		rule        string
	}{
		{"fail", "", []string{"exit status 3", "term list not found"}, rule.ExecFailed},
		{"garbage", "", []string{"not a response", "warning: list is stale"}, rule.ExecFailed},
		{"schema", "", []string{`"other/1"`}, rule.ExecFailed},
		{"sleep", "timeout = \"50ms\"\n", []string{"timed out after 50ms", "loading list"}, rule.ExecFailed},
		{"params", "words = [\"a\", \"b\"]\nstrict = true\n", []string{"Banned.", rule.ExecRequestSchema, `terms {"strict":true,"words":["a","b"]}`}, "terms"},
	}
	for _, c := range cases {
		t.Run(c.mode, func(t *testing.T) {
			e := prepare(t, corpusFiles(contracts(c.extra), nil), helperOptions(t, c.mode))
			start := time.Now()
			got := e.check(t, "standard", "terms", "Standards/Review.md")
			if time.Since(start) > 5*time.Second {
				t.Errorf("the check took %v", time.Since(start))
			}
			if len(got) != 1 || got[0].Rule != c.rule || got[0].Bar != "structure" {
				t.Fatalf("findings = %+v", got)
			}
			for _, w := range c.want {
				if !strings.Contains(got[0].Message, w) {
					t.Errorf("message %q lacks %q", got[0].Message, w)
				}
			}
		})
	}
	t.Run("missing command", func(t *testing.T) {
		files := corpusFiles(map[string]string{"universal.toml": "[[rule]]\nid = \"terms\"\ntype = \"exec\"\ncommand = [\"scripts/none.sh\"]\nbar = \"none\"\n"}, nil)
		e := prepare(t, files, rule.Options{Root: t.TempDir()})
		got := e.check(t, "standard", "terms", "Standards/Review.md")
		if len(got) != 1 || got[0].Rule != rule.ExecFailed || got[0].Bar != "" ||
			got[0].Message != "The terms rule could not run scripts/none.sh: no such file or directory." {
			t.Fatalf("findings = %+v", got)
		}
	})
	t.Run("minimal environment", func(t *testing.T) {
		t.Setenv("CAIRN_RULE_SECRET", "x")
		files := corpusFiles(contracts(""), nil)
		e := prepare(t, files, helperOptions(t, "none"))
		if got := e.check(t, "standard", "terms", "Standards/Review.md"); len(got) != 0 {
			t.Fatalf("findings = %+v", got)
		}
	})
}

func TestPrepareErrors(t *testing.T) {
	cases := []struct {
		name, file, body, want string
	}{
		{"unknown key", "universal.toml", "[[rule]]\nid = \"p\"\ntype = \"pattern\"\nforbid = 'x'\nwords = 3\nbar = \"none\"\n", ".cairn/contracts/universal.toml:1: rule.words: unknown key"},
		{"unknown type", "universal.toml", "[[rule]]\nid = \"d\"\ntype = \"pin\"\nbar = \"none\"\n", `rule.type: "pin" is not a rule type`},
		{"bad scope", "universal.toml", "[[rule]]\nid = \"p\"\ntype = \"pattern\"\nscope = \"sections:nope\"\nforbid = 'x'\nbar = \"none\"\n", `rule.scope: "nope" names no [[section]] id of any contract`},
		{"scope word", "universal.toml", "[[rule]]\nid = \"p\"\ntype = \"pattern\"\nscope = \"all\"\nforbid = 'x'\nbar = \"none\"\n", "is not body, line or sections:<id>"},
		{"two patterns", "universal.toml", "[[rule]]\nid = \"p\"\ntype = \"pattern\"\nfind = 'x'\nforbid = 'x'\nbar = \"none\"\n", "exactly one of find, forbid and max"},
		{"bad max", "universal.toml", "[[rule]]\nid = \"p\"\ntype = \"pattern\"\nmax = { lines = 3 }\nbar = \"none\"\n", "rule.max: must be a table with one key, words"},
		{"bad regex", "universal.toml", "[[rule]]\nid = \"p\"\ntype = \"pattern\"\nforbid = '('\nbar = \"none\"\n", "rule.forbid: missing closing )"},
		{"bad format", "universal.toml", "[metadata]\ndate = { format = \"DD/MM\", bar = \"none\" }\n", `metadata.date.format: "DD/MM" is not a known format`},
		{"metadata unknown key", "universal.toml", "[metadata]\ndate = { requried = true, bar = \"none\" }\n", "metadata.date.requried: unknown key"},
		{"section without match", "standard.toml", "[contract]\ntype = \"standard\"\n[[section]]\nid = \"s\"\nrequired = true\nbar = \"none\"\n", "section.match: is required"},
		{"required and forbidden", "standard.toml", "[contract]\ntype = \"standard\"\n[[section]]\nid = \"s\"\nmatch = \"S\"\nrequired = true\nforbidden = true\nbar = \"none\"\n", "both required and forbidden"},
		{"order names nothing", "standard.toml", "[contract]\ntype = \"standard\"\n[[rule]]\nid = \"o\"\ntype = \"section\"\norder = [\"a\", \"b\"]\nbar = \"none\"\n", `rule.order: "a" names no [[section]] id of any contract`},
		{"criterion section names nothing", "universal.toml", "[[criterion]]\nid = \"c\"\nquestion = \"q\"\nevidence = \"e\"\npass_anchor = \"p\"\nfail_anchor = \"f\"\nsection = \"nope\"\nbar = \"none\"\n", `criterion.section: "nope" names no [[section]] id of any contract`},
		{"field without field", "universal.toml", "[[rule]]\nid = \"f\"\ntype = \"field\"\nrequired = true\nbar = \"none\"\n", "rule.field: is required"},
		{"link check", "universal.toml", "[[rule]]\nid = \"l\"\ntype = \"link\"\ncheck = \"dangling\"\nbar = \"none\"\n", `rule.check: "dangling" is not`},
		{"unique field", "universal.toml", "[[rule]]\nid = \"u\"\ntype = \"unique\"\nfield = \"title\"\nbar = \"none\"\n", `rule.field: "title" is not h1 or metadata:<field>`},
		{"exec string", "universal.toml", "[[rule]]\nid = \"e\"\ntype = \"exec\"\ncommand = \"a.sh --x\"\nbar = \"none\"\n", "rule.command: must be a list"},
		{"exec timeout", "universal.toml", "[[rule]]\nid = \"e\"\ntype = \"exec\"\ncommand = [\"a\"]\ntimeout = \"soon\"\nbar = \"none\"\n", "rule.timeout"},
		{"header position", "universal.toml", "[[rule]]\nid = \"h\"\ntype = \"header\"\nkey = \"Id\"\nposition = 0\nbar = \"none\"\n", "rule.position: must be a whole number"},
		{"level", "universal.toml", "[[rule]]\nid = \"p\"\ntype = \"pattern\"\nforbid = 'x'\nlevel = \"loud\"\nbar = \"none\"\n", `rule.level: "loud" is not error, warning or note`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctr := ruletest.MustOpen(t, corpusFiles(map[string]string{c.file: c.body}, nil))
			_, err := rule.Prepare(ctr.Contracts, ctr.Model, rule.Options{})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want it to contain %q", err, c.want)
			}
			var ce *contract.Error
			if !errors.As(err, &ce) || ce.File != contract.Dir+"/"+c.file || ce.Line == 0 {
				t.Errorf("err does not name the file and line: %#v", ce)
			}
			// A universal item is in every type's contract; it is reported once.
			if n := strings.Count(err.Error(), c.want); n != 1 {
				t.Errorf("reported %d times: %v", n, err)
			}
		})
	}
}

// ruleTexts runs one rule and returns "line section: message" per finding.
func ruleTexts(t *testing.T, e env, typ, id, doc string) []string {
	t.Helper()
	var out []string
	for _, f := range e.check(t, typ, id, doc) {
		out = append(out, fmt.Sprintf("%d %s: %s", f.Region.Line, f.Region.Section, f.Message))
	}
	return out
}

func expect(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func TestSection(t *testing.T) {
	ctr := `[contract]
type = "standard"
[[section]]
id = "values"
match = ["Values", "Why"]
required = true
empty = false
bar = "structure"
[[section]]
id = "rules"
match = "rules"
required = true
bar = "structure"
[[section]]
id = "history"
match = "History"
forbidden = true
bar = "structure"
[[section]]
id = "scope"
match = "Scope"
required = true
bar = "structure"
[[rule]]
id = "order"
type = "section"
order = ["values", "rules"]
bar = "structure"
[[rule]]
id = "empty-section"
type = "section"
empty = false
bar = "structure"
`
	doc := "# Review\n\n## RULES \n\nText.\n\n## why\n\n<!-- nothing yet -->\n\n## History\n\nOld.\n\n## Notes\n"
	e := prepare(t, corpusFiles(map[string]string{"standard.toml": ctr}, map[string]string{"Standards/Review.md": doc}), rule.Options{})
	const p = "Standards/Review.md"
	expect(t, ruleTexts(t, e, "standard", "values", p), `7 why: The "why" section is empty.`)
	expect(t, ruleTexts(t, e, "standard", "rules", p)) // aliases compare without case or surrounding space
	expect(t, ruleTexts(t, e, "standard", "history", p), `11 History: The document has a "History" section, which this type does not allow.`)
	expect(t, ruleTexts(t, e, "standard", "scope", p), `0 : The document has no "Scope" section.`)
	expect(t, ruleTexts(t, e, "standard", "order", p), `3 RULES: The "RULES" section comes before the values section; the order is values, rules.`)
	expect(t, ruleTexts(t, e, "standard", "empty-section", p),
		`7 why: The "why" section is empty.`, `15 Notes: The "Notes" section is empty.`)
}

func TestPattern(t *testing.T) {
	ctr := `[contract]
type = "standard"
[[section]]
id = "rules"
match = ["Rules", "Requirements"]
bar = "structure"
[[rule]]
id = "levels"
type = "pattern"
scope = "sections:rules"
find = '\b(MUST|SHOULD|MAY)\b'
bar = "structure"
[[rule]]
id = "todo"
type = "pattern"
forbid = 'TODO|TBD'
bar = "structure"
[[rule]]
id = "title-line"
type = "pattern"
scope = "line"
forbid = '^# .*!$'
bar = "structure"
[[rule]]
id = "long-line"
type = "pattern"
scope = "line"
max = { words = 4 }
bar = "none"
[[rule]]
id = "long-paragraph"
type = "pattern"
scope = "sections:rules"
max = { words = 3 }
bar = "none"
`
	doc := "# Review!\n\nLead TODO.\n\n## Requirements\n\nTeams review changes promptly.\n\nBe quick.\n\n## Other\n\nThis is TBD and TODO.\n"
	e := prepare(t, corpusFiles(map[string]string{"standard.toml": ctr}, map[string]string{"Standards/Review.md": doc}), rule.Options{})
	const p = "Standards/Review.md"
	expect(t, ruleTexts(t, e, "standard", "levels", p), `6 Requirements: Nothing in the sections:rules matches \b(MUST|SHOULD|MAY)\b.`)
	expect(t, ruleTexts(t, e, "standard", "todo", p),
		`3 : Found "TODO".`, `13 Other: Found "TBD".`, `13 Other: Found "TODO".`)
	expect(t, ruleTexts(t, e, "standard", "title-line", p), `1 : Found "# Review!".`)
	expect(t, ruleTexts(t, e, "standard", "long-line", p), `13 Other: The line has 5 words, over 4.`)
	expect(t, ruleTexts(t, e, "standard", "long-paragraph", p), `7 Requirements: The paragraph has 4 words, over 3.`)

	// find is satisfied by one match anywhere in the scope, and silent when
	// the scope is absent.
	doc2 := "# Review\n\n## Rules\n\nYou MUST.\n"
	e = prepare(t, corpusFiles(map[string]string{"standard.toml": ctr}, map[string]string{"Standards/Review.md": doc2}), rule.Options{})
	expect(t, ruleTexts(t, e, "standard", "levels", p))
	doc3 := "# Review\n\n## Other\n\nNo levels.\n"
	e = prepare(t, corpusFiles(map[string]string{"standard.toml": ctr}, map[string]string{"Standards/Review.md": doc3}), rule.Options{})
	expect(t, ruleTexts(t, e, "standard", "levels", p))
}

func TestField(t *testing.T) {
	ctr := `[metadata]
version = { required = true, pattern = '^\d+\.\d+$', bar = "structure" }
updated = { format = "YYYY-MM-DD", bar = "structure" }
status  = { values = ["Draft", "Final"], bar = "structure" }
[[rule]]
id = "owner-required"
type = "field"
field = "owner"
required = true
bar = "structure"
message = "Every document names its owner."
`
	doc := "---\nversion: 1\nupdated: 2026-02-30\nstatus: Done\n---\n# Review\n\n## Rules\n\nText.\n"
	e := prepare(t, corpusFiles(map[string]string{"universal.toml": ctr}, map[string]string{"Standards/Review.md": doc}), rule.Options{})
	const p = "Standards/Review.md"
	expect(t, ruleTexts(t, e, "standard", "version", p), `0 : The metadata field "version" is "1", which does not match ^\d+\.\d+$.`)
	expect(t, ruleTexts(t, e, "standard", "updated", p), `0 : The metadata field "updated" is "2026-02-30", not a date in the form YYYY-MM-DD.`)
	expect(t, ruleTexts(t, e, "standard", "status", p), `0 : The metadata field "status" is "Done", not one of Draft, Final.`)
	expect(t, ruleTexts(t, e, "standard", "owner-required", p), `0 : Every document names its owner. The metadata field "owner" is missing.`)
	// Optional fields that are absent are not checked.
	expect(t, ruleTexts(t, e, "value", "updated", "Values/Small.md"))
}

func TestHeader(t *testing.T) {
	ctr := `[[rule]]
id = "id-header"
type = "header"
key = "Id"
pattern = '^\d+$'
position = 1
bar = "structure"
`
	doc := "<!-- Owner: Platform -->\n<!-- Id: x7 -->\n---\nowner: x\n---\n# Review\n\n## Rules\n\nText.\n"
	e := prepare(t, corpusFiles(map[string]string{"universal.toml": ctr}, map[string]string{"Standards/Review.md": doc}), rule.Options{})
	expect(t, ruleTexts(t, e, "standard", "id-header", "Standards/Review.md"),
		`2 : The Id header "x7" does not match ^\d+$.`, `2 : The Id header is header comment 2, not 1.`)
	// Not required: a document without the header passes.
	expect(t, ruleTexts(t, e, "value", "id-header", "Values/Small.md"))
}

func TestLink(t *testing.T) {
	docs := map[string]string{
		// A value may reference nothing: a link to another value is
		// narrowed out by may_reference, one to a standard is upward too.
		"Values/Small.md": value + "\nSee [Other](Other%20Value.md) and [Review](../Standards/Review.md) and [Glossary](../Glossary/Glossary.md).\n",
		// No derives edge to a value; a related edge does not count.
		"Standards/Review.md": "# Review\n\n## Rules\n\nSee [gone](Gone.md) and [x](../README.md).\n\n## Related\n\n[Small](../Values/Small.md)\n",
		"README.md":           "# Readme\n",
		"Proposals/Rota.md":   "# Rota\n\n## Why\n\nBased on [Small](../Values/Small.md).\n",
	}
	files := corpusFiles(nil, docs)
	files[".cairn/cairn.toml"] = strings.Replace(baseModel, "[corpus]\n", "[corpus]\nexclude = [\"README.md\"]\n", 1)
	e := prepare(t, files, rule.Options{})
	expect(t, ruleTexts(t, e, "value", rule.CheckHierarchy, "Values/Small.md"),
		`10 : The foundational document links to Standards/Review.md, a canonical document of a later tier.`,
		`10 : A value may not reference any other typed document; Values/Other Value.md is a value.`)
	expect(t, ruleTexts(t, e, "standard", rule.CheckBroken, "Standards/Review.md"), `5 Rules: The link "Gone.md" names no document.`)
	expect(t, ruleTexts(t, e, "standard", rule.CheckDerivation, "Standards/Review.md"), `0 : The document has no derives edge to a value.`)
	// "standard | value": a value satisfies it.
	expect(t, ruleTexts(t, e, "proposal", rule.CheckDerivation, "Proposals/Rota.md"))
	// An orthogonal document is exempt as a source.
	expect(t, ruleTexts(t, e, "glossary", rule.CheckHierarchy, "Glossary/Glossary.md"))
}

func TestLinkAmbiguous(t *testing.T) {
	files := corpusFiles(nil, map[string]string{
		"Standards/Review.md": standard + "\nSee [[Twin]].\n",
		"Values/A.md":         "# Twin\n",
		"Values/B.md":         "# Twin\n",
		".cairn/packs/titles/pack.toml": "[pack]\nname = \"titles\"\n[links]\nwikilinks = true\n" +
			"[[resolver]]\nmatch = '^([^/:]+)$'\nlookup = \"h1\"\n",
	})
	files[".cairn/cairn.toml"] = strings.Replace(baseModel, "[corpus]\n", "[corpus]\npacks = [\"titles\"]\n", 1)
	e := prepare(t, files, rule.Options{})
	expect(t, ruleTexts(t, e, "standard", rule.CheckAmbiguous, "Standards/Review.md"),
		`14 Rules: The link "Twin" names 2 documents: Values/A.md, Values/B.md.`)
}

func TestUnique(t *testing.T) {
	ctr := "[[rule]]\nid = \"unique-id\"\ntype = \"unique\"\nfield = \"metadata:id\"\nbar = \"structure\"\n"
	files := corpusFiles(map[string]string{"universal.toml": ctr}, map[string]string{
		"Values/Small.md":       "---\nid: 7\n---\n# Small Changes\n",
		"Values/Other Value.md": "---\nid: 7\n---\n# Other\n",
		"Standards/Review.md":   "---\nid: 8\n---\n# Review\n",
	})
	e := prepare(t, files, rule.Options{})
	expect(t, ruleTexts(t, e, "value", "unique-id", "Values/Small.md"), `0 : The metadata:id "7" is also the metadata:id of Values/Other Value.md.`)
	expect(t, ruleTexts(t, e, "standard", "unique-id", "Standards/Review.md"))
}

// TestCheckBarsAndLayers runs a set: rules above the bar are skipped,
// advisory ones always run, and findings come grouped by layer.
func TestCheckBarsAndLayers(t *testing.T) {
	ctrs := map[string]string{
		"universal.toml":       "[[rule]]\nid = \"u\"\ntype = \"pattern\"\nforbid = 'zzz'\nbar = \"none\"\n",
		"tiers/canonical.toml": "[[rule]]\nid = \"t\"\ntype = \"pattern\"\nforbid = 'zzz'\nbar = \"substance\"\n",
		"standard.toml":        "[contract]\ntype = \"standard\"\n[[rule]]\nid = \"s\"\ntype = \"pattern\"\nforbid = 'zzz'\nbar = \"structure\"\n",
	}
	files := corpusFiles(ctrs, map[string]string{"Standards/Review.md": "# Review\n\n## Rules\n\n[x](Gone.md) zzz\n"})
	e := prepare(t, files, rule.Options{})
	d := e.c.Index.Doc("Standards/Review.md")
	layers := func(bar string) string {
		got, err := e.set.Check(context.Background(), d, e.c.Index, bar)
		if err != nil {
			t.Fatal(err)
		}
		var s []string
		for _, f := range got {
			s = append(s, f.Layer+"/"+f.Rule)
		}
		return strings.Join(s, " ")
	}
	if got, want := layers("structure"), "universal/u type:standard/s relationships/broken-link relationships/missing-derivation"; got != want {
		t.Errorf("structure: %s\nwant %s", got, want)
	}
	if got, want := layers(""), "universal/u tier:canonical/t type:standard/s relationships/broken-link relationships/missing-derivation"; got != want {
		t.Errorf("all: %s\nwant %s", got, want)
	}
	if _, err := e.set.Check(context.Background(), d, e.c.Index, "gold"); err == nil {
		t.Error("an unknown bar is not an error")
	}
	// The fallback type has no relationships check.
	for _, p := range e.set.Rules(contract.FallbackType) {
		if p.Item.Layer == rule.LayerRelationships {
			t.Errorf("fallback type has %s", p.Item.ID)
		}
	}
}

// TestRelationshipItems: the implied link rules carry an item hash that
// moves with the model's must_reference.
func TestRelationshipItems(t *testing.T) {
	e := prepare(t, corpusFiles(nil, nil), rule.Options{})
	hashOf := func(e env) string {
		for _, p := range e.set.Rules("standard") {
			if p.Item.ID == rule.CheckDerivation {
				if p.Item.Bar != "structure" || p.Item.Hash == "" {
					t.Errorf("item = %+v", p.Item)
				}
				return p.Item.Hash
			}
		}
		t.Fatal("no missing-derivation rule")
		return ""
	}
	files := corpusFiles(nil, nil)
	files[".cairn/cairn.toml"] = strings.Replace(baseModel, `must_reference = ["value"]`, `must_reference = ["value | glossary"]`, 1)
	if hashOf(e) == hashOf(prepare(t, files, rule.Options{})) {
		t.Error("changing must_reference left the item hash unchanged")
	}
}
