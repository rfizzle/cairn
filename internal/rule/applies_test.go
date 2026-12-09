package rule_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/rule"
	"github.com/rfizzle/cairn/internal/rule/ruletest"
)

// appliesContract is a standard contract with an optional Exceptions section
// and a criterion c whose applies_when is extra.
func appliesContract(extra string) string {
	return "[contract]\ntype = \"standard\"\n" +
		"[[section]]\nid = \"rules\"\nmatch = \"Rules\"\nbar = \"structure\"\n" +
		"[[section]]\nid = \"exceptions\"\nmatch = \"Exceptions\"\nbar = \"structure\"\n" +
		"[[criterion]]\nid = \"c\"\nquestion = \"Does every citation use the required form?\"\nevidence = \"Quote one citation.\"\n" +
		"pass_anchor = \"Cites PCI DSS 4.0: 8.6.3.\"\nfail_anchor = \"Cites PCI-DSS section 8.6.3.\"\nbar = \"substance\"\n" + extra + "\n"
}

// applies runs rule.Applies for criterion c on the standard whose text is doc.
func applies(t *testing.T, extra, doc string) (bool, string) {
	t.Helper()
	ctr := ruletest.MustOpen(t, corpusFiles(map[string]string{"standard.toml": appliesContract(extra)}, map[string]string{"Standards/Review.md": doc}))
	d := ctr.Index.Doc("Standards/Review.md")
	if d == nil {
		t.Fatal("Standards/Review.md is not a document")
	}
	it, ok := d.Contract.Find(contract.KindCriterion, "c")
	if !ok {
		t.Fatal("criterion c is missing")
	}
	return rule.Applies(d, it)
}

func TestApplies(t *testing.T) {
	const head = "---\nversion: 1.0\n---\n# Review\n\n## Values\n\nSee [Small Changes](../Values/Small.md).\n\n## Rules\n\n"
	cases := []struct {
		name, extra, body string
		want              bool
		why               string
	}{
		{"no applies_when", "", "Review every change.\n", true, ""},
		{"find, no subject", `applies_when = { find = '\bPCI DSS\b' }`, "Review every change.\n",
			false, `not applicable: nothing in the body matches \bPCI DSS\b`},
		{"find, subject in the body", `applies_when = { find = '\bPCI DSS\b' }`, "Cite PCI DSS 4.0: 8.6.3 for keys.\n", true, ""},
		{"find, subject in a comment", `applies_when = { find = '\bPCI DSS\b' }`, "Review every change.\n<!-- cite PCI DSS here -->\n",
			false, `not applicable: nothing in the body matches \bPCI DSS\b`},
		{"find, subject in a comment across lines", `applies_when = { find = '\bPCI DSS\b' }`, "Review.\n<!--\nPCI DSS\n-->\n",
			false, `not applicable: nothing in the body matches \bPCI DSS\b`},
		{"find, subject in a code fence", `applies_when = { find = '\bPCI DSS\b' }`, "Review.\n\n```\nPCI DSS 4.0: 8.6.3\n```\n", true, ""},
		{"find, line scope, subject in a comment", `applies_when = { find = '\bPCI DSS\b', scope = "line" }`, "Review.\n<!--\nPCI DSS\n-->\n",
			false, `not applicable: nothing in the line matches \bPCI DSS\b`},
		{"find, line scope, subject", `applies_when = { find = '\bPCI DSS\b', scope = "line" }`, "PCI DSS applies.\n", true, ""},
		{"find in a section, subject elsewhere", `applies_when = { find = '\bPCI DSS\b', scope = "sections:exceptions" }`, "PCI DSS.\n\n## Exceptions\n\nNone.\n",
			false, `not applicable: nothing in the sections:exceptions matches \bPCI DSS\b`},
		{"find in a section the document lacks", `applies_when = { find = '\bPCI DSS\b', scope = "sections:exceptions" }`, "PCI DSS.\n",
			false, `not applicable: no section "exceptions"`},
		{"find in a section, subject there", `applies_when = { find = '\bPCI DSS\b', scope = "sections:exceptions" }`, "None.\n\n## Exceptions\n\nPCI DSS 4.0: 3.5.1.\n", true, ""},
		{"find defaults to the criterion's section", "section = \"exceptions\"\napplies_when = { find = '\\bPCI DSS\\b' }", "PCI DSS.\n\n## Exceptions\n\nNone.\n",
			false, `not applicable: nothing in the sections:exceptions matches \bPCI DSS\b`},
		{"find widened to the body", "section = \"exceptions\"\napplies_when = { find = '\\bPCI DSS\\b', scope = \"body\" }", "PCI DSS.\n\n## Exceptions\n\nNone.\n", true, ""},
		{"section, absent", `applies_when = { section = "exceptions" }`, "Review every change.\n", false, `not applicable: no section "exceptions"`},
		{"section, present under its heading", `applies_when = { section = "exceptions" }`, "Review.\n\n## Exceptions\n\nNone.\n", true, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ok, why := applies(t, c.extra, head+c.body)
			if ok != c.want || why != c.why {
				t.Errorf("Applies = %v, %q; want %v, %q", ok, why, c.want, c.why)
			}
		})
	}
}

// AppliesToText matches a passage as Applies matches a document: the same
// verdicts for the same text, with the passage in the words of the reason.
func TestAppliesToTextMatchesAsAppliesDoes(t *testing.T) {
	const find = `applies_when = { find = '\bPCI DSS\b' }`
	cases := []struct {
		name, extra, text string
		want              bool
	}{
		{"no applies_when", "", "Review every change.\n", true},
		{"no subject", find, "Review every change.\n", false},
		{"subject", find, "Cite PCI DSS 4.0: 8.6.3 for keys.\n", true},
		{"subject in a comment", find, "Review.\n<!-- cite PCI DSS here -->\n", false},
		{"subject in a comment across lines", find, "Review.\n<!--\nPCI DSS\n-->\n", false},
		{"subject in a code fence", find, "Review.\n\n```\nPCI DSS 4.0: 8.6.3\n```\n", true},
		{"line scope, subject in a comment", `applies_when = { find = '\bPCI DSS\b', scope = "line" }`, "Review.\n<!--\nPCI DSS\n-->\n", false},
		{"line scope, subject", `applies_when = { find = '\bPCI DSS\b', scope = "line" }`, "PCI DSS applies.\n", true},
		{"a section test applies to its body", `applies_when = { section = "exceptions" }`, "Review every change.\n", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctr := ruletest.MustOpen(t, corpusFiles(map[string]string{"standard.toml": appliesContract(c.extra)}, map[string]string{"Standards/Review.md": "---\nversion: 1.0\n---\n# Review\n\n" + c.text}))
			d := ctr.Index.Doc("Standards/Review.md")
			it, _ := d.Contract.Find(contract.KindCriterion, "c")
			ok, why := rule.AppliesToText(it, c.text)
			docOK, _ := rule.Applies(d, it)
			if c.extra != "" && strings.Contains(c.extra, "section =") {
				docOK = ok // a section test is decided on the document, not on a passage
			}
			if ok != c.want || ok != docOK {
				t.Errorf("AppliesToText = %v (Applies %v), want %v", ok, docOK, c.want)
			}
			if !ok && !strings.HasPrefix(why, rule.NotApplicable+"nothing in the passage matches ") {
				t.Errorf("reason %q", why)
			}
		})
	}
}

// validate reports every applies_when test that cannot be run as it says,
// with the file and line of the criterion, once however many types share it.
func TestAppliesWhenErrors(t *testing.T) {
	const crit = "[[criterion]]\nid = \"c\"\nquestion = \"q\"\nevidence = \"e\"\npass_anchor = \"Cites PCI DSS 4.0: 8.6.3.\"\nfail_anchor = \"Cites PCI-DSS section 8.6.3.\"\nbar = \"none\"\n"
	cases := []struct {
		name, line, want string
	}{
		{"section names nothing", `applies_when = { section = "nope" }`, `criterion.applies_when.section: "nope" names no [[section]] id of any contract`},
		{"bad regex", `applies_when = { find = '(PCI' }`, "criterion.applies_when.find: missing closing )"},
		{"scope word", `applies_when = { find = 'PCI', scope = "all" }`, `criterion.applies_when.scope: "all" is not body, line or sections:<id>`},
		{"scope names nothing", `applies_when = { find = 'PCI', scope = "sections:nope" }`, `criterion.applies_when.scope: "nope" names no [[section]] id of any contract`},
		{"pass anchor not matched", `applies_when = { find = 'PCI-DSS' }`, "criterion.applies_when.find: PCI-DSS does not match the pass_anchor"},
		{"fail anchor not matched", `applies_when = { find = 'PCI DSS' }`, "criterion.applies_when.find: PCI DSS does not match the fail_anchor"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctr := ruletest.MustOpen(t, corpusFiles(map[string]string{"universal.toml": crit + c.line + "\n"}, nil))
			_, err := rule.Prepare(ctr.Contracts, ctr.Model, rule.Options{})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want it to contain %q", err, c.want)
			}
			var ce *contract.Error
			if !errors.As(err, &ce) || ce.File != contract.Dir+"/universal.toml" || ce.Line == 0 {
				t.Errorf("err does not name the file and line: %#v", ce)
			}
			if n := strings.Count(err.Error(), c.want); n != 1 {
				t.Errorf("reported %d times: %v", n, err)
			}
		})
	}
	// A pattern both anchors match, in a scope the contracts define, is fine.
	ok := crit + `applies_when = { find = '(?i)\bPCI[ -]DSS\b', scope = "line" }` + "\n"
	ctr := ruletest.MustOpen(t, corpusFiles(map[string]string{"universal.toml": ok}, nil))
	if _, err := rule.Prepare(ctr.Contracts, ctr.Model, rule.Options{}); err != nil {
		t.Fatal(err)
	}
}
