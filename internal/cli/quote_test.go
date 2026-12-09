package cli

import (
	"encoding/json"
	"testing"

	"github.com/rfizzle/cairn/internal/bar"
	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/hash"
	"github.com/rfizzle/cairn/internal/judge"
	"github.com/rfizzle/cairn/internal/markdown"
	"github.com/rfizzle/cairn/internal/state"
)

// quoteDoc is a document whose passages carry inline markup.
const quoteDoc = "# Access\n\n## Defaults are *denials*\n\n" +
	"**Permissive defaults convert omission into access.** When a system defaults to " +
	"\"allow unless explicitly denied,\" every resource is exposed.\n\n" +
	"A _deny_ rule needs `deny_all` and a [policy file](https://example.com/p_1) to hold.\n" +
	"See [[Policy Index|the index]] too.\n\n" +
	"The second paragraph starts here.\n\n<!-- The hidden note is never quotable. -->\n"

var (
	quoteItem = contract.Item{Kind: contract.KindCriterion, ID: "defaults", Hash: "sha256:item"}
	quoteCrit = judge.Criterion{ID: quoteItem.ID, ItemHash: quoteItem.Hash, Question: "Does it say why defaults deny?"}
	quoteJDoc = judge.Doc{Path: "Access.md", ContentHash: "sha256:content"}
)

// readQuote is what the reading commands make of st for quoteDoc.
func readQuote(st *state.Doc) string {
	return bar.Grades(st, quoteJDoc.ContentHash, quotable(quoteDoc), []contract.Item{quoteItem}, nil)[quoteItem.ID].Verdict
}

// grade stores and judge reads one rule for a quote: what Validate stores is
// what bar reads back through the text the reading commands search, for every
// case, in the whole document and in a section. A change to either reader
// that the other does not follow fails here.
func TestJudgeAndBarFindTheSameQuotes(t *testing.T) {
	cases := []struct {
		name, quote string
		answered    judge.Verdict
		want        string
	}{
		{"bold lead without its asterisks", "Permissive defaults convert omission into access. When a system defaults to \"allow unless explicitly denied,\" every resource", judge.Pass, bar.GradePass},
		{"bold lead with its asterisks", "**Permissive defaults convert omission into access.** When", judge.Pass, bar.GradePass},
		{"curly quotation marks", "defaults to \xe2\x80\x9callow unless explicitly denied,\xe2\x80\x9d every resource", judge.Pass, bar.GradePass},
		{"italic", "A deny rule needs deny_all", judge.Pass, bar.GradePass},
		{"code ticks kept", "needs `deny_all` and a", judge.Pass, bar.GradePass},
		{"link text", "and a policy file to hold.", judge.Pass, bar.GradePass},
		{"link as written", "a [policy file](https://example.com/p_1) to hold", judge.Pass, bar.GradePass},
		{"wikilink alias", "to hold. See the index too.", judge.Pass, bar.GradePass},
		{"heading without its marker", "Defaults are denials Permissive defaults", judge.Pass, bar.GradePass},
		{"across a paragraph break", "too. The second paragraph starts", judge.Pass, bar.GradePass},
		{"whitespace differs", "Permissive   defaults\nconvert omission", judge.Pass, bar.GradePass},
		{"fail quoting a passage", "every resource is exposed.", judge.Fail, bar.GradeFail},
		{"fail without a quote", "", judge.Fail, bar.GradeFail},
		{"words deleted between fragments", "Permissive defaults convert every resource is exposed.", judge.Pass, bar.GradeUnknown},
		{"a paragraph's end skipped", "See the index The second paragraph", judge.Pass, bar.GradeUnknown},
		{"a link target", "https://example.com/p_1", judge.Pass, bar.GradeUnknown},
		{"a comment", "The hidden note is never quotable.", judge.Pass, bar.GradeUnknown},
		{"too short once its markup goes", "**deny_all**", judge.Pass, bar.GradeUnknown},
		{"fail quoting nothing there", "Nothing here says so at all.", judge.Fail, bar.GradeUnknown},
	}
	whole, err := judge.NewRequest(quoteJDoc, quoteDoc, quoteCrit, 1)
	if err != nil {
		t.Fatal(err)
	}
	var sec *markdown.Section
	for _, s := range markdown.Parse([]byte(quoteDoc), markdown.Options{Wikilinks: true}).Sections {
		if s.Heading == "Defaults are *denials*" {
			sec = &s
		}
	}
	if sec == nil {
		t.Fatal("the document has no section")
	}
	section, err := judge.NewSectionRequest(quoteJDoc, sec.Heading, sec.Body, quoteCrit, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		for what, req := range map[string]judge.Request{"document": whole, "section": section} {
			t.Run(c.name+" in the "+what, func(t *testing.T) {
				a, _ := json.Marshal(judge.Answer{Quote: c.quote, Reason: "r", Verdict: c.answered})
				r, err := judge.Validate(req, judge.Response{
					Schema: judge.ResponseSchema, Criterion: quoteCrit.ID, ContentHash: quoteJDoc.ContentHash,
					Judge: judge.Identity{Name: "judge", Version: "1"}, Answer: string(a), Transport: "exec",
				}, "")
				if err != nil {
					t.Fatal(err)
				}
				got := readQuote(recordGrades(nil, quoteJDoc.ContentHash, []judge.Result{r}, "someone", "2026-12-09", ""))
				if got != string(r.Verdict) {
					t.Errorf("judge stored %s with quote %q; bar reads %s", r.Verdict, r.Quote, got)
				}
				if got != c.want {
					t.Errorf("read %s, want %s", got, c.want)
				}
			})
		}
	}
}

// A quote stored before inline markup was removed, in the form
// markdown.Normalize gave it, is found still: no stored pass turns unknown.
func TestBarFindsAQuoteStoredInTheEarlierForm(t *testing.T) {
	for _, evidence := range []string{
		"**Permissive defaults convert omission into access.** When a system",
		"A _deny_ rule needs `deny_all` and a [policy file] to hold.",
		"to hold. See [the index] too.",
		"## Defaults are *denials* **Permissive",
		markdown.Normalize(quoteDoc),
	} {
		st := &state.Doc{HashVersion: hash.HashVersion, Grades: map[string]map[string]state.Verdict{quoteItem.ID: {
			quoteJDoc.ContentHash + "/" + quoteItem.Hash + "/sha256:prompt/judge@1/1": {Date: "2026-12-01", Evidence: evidence, Verdict: bar.GradePass},
		}}}
		if got := readQuote(st); got != bar.GradePass {
			t.Errorf("a pass stored with %q reads %s", evidence, got)
		}
	}
}
