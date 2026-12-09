package markdown

import (
	"strings"
	"testing"
	"time"
)

// Characters written as bytes, so the test reads the same in any editor.
const (
	nbsp       = "\xc2\xa0"     // U+00A0 no-break space
	narrowNBSP = "\xe2\x80\xaf" // U+202F narrow no-break space
	emSpace    = "\xe2\x80\x83" // U+2003 em space
	lsquo      = "\xe2\x80\x98" // U+2018
	rsquo      = "\xe2\x80\x99" // U+2019
	ldquo      = "\xe2\x80\x9c" // U+201C
	rdquo      = "\xe2\x80\x9d" // U+201D
)

func TestQuotable(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"bold lead", "**Permissive defaults convert omission into access.** When a system defaults",
			"Permissive defaults convert omission into access. When a system defaults"},
		{"italic star", "an *explicit* deny", "an explicit deny"},
		{"italic underscore", "an _explicit_ deny", "an explicit deny"},
		{"strong underscore", "an __explicit__ deny", "an explicit deny"},
		{"strong emphasis", "an ***explicit*** deny", "an explicit deny"},
		{"nested", "**a _b_ c**", "a b c"},
		{"inside punctuation", "(**bold**), \"*quoted*\"", "(bold), \"quoted\""},
		{"code span", "run `make check` first", "run make check first"},
		{"double code span", "the ``a ` b`` span", "the a b span"},
		{"link", "see [the guide](https://example.com/a_b_c) first", "see the guide first"},
		{"link title", `see [the guide](x "Title") first`, "see the guide first"},
		{"link angle target", "see [the guide](<a b>) first", "see the guide first"},
		{"link nested parens", "see [Foo](https://en.wikipedia.org/wiki/Foo_(bar)) here", "see Foo here"},
		{"image", "![a diagram](d.png) shows", "a diagram shows"},
		{"reference link", "see [the guide][g] and [it][] now", "see the guide and it now"},
		{"nested link", "[a [b](c) d](e)", "a b d"},
		{"wikilink alias", "see [[Target|the target]] now", "see the target now"},
		{"wikilink", "see [[Target]] now", "see Target now"},
		{"reference definition", "text\n[g]: https://example.com \"T\"\nmore", "text more"},
		{"not a reference definition", "[Note]: read this first", "Note: read this first"},
		{"heading", "## **Heading** text\n\nBody.", "Heading text Body."},
		{"heading closing", "## Heading ##\nBody", "Heading Body"},
		{"list bullets", "- one\n* two\n+ three\n1. four\n2) five", "one two three four five"},
		{"block quote", "> quoted\n> > deeper\n>> deepest", "quoted deeper deepest"},
		{"curly quotes", ldquo + "allow" + rdquo + " and " + lsquo + "deny" + rsquo, "\"allow\" and 'deny'"},
		{"no-break spaces", "a" + nbsp + "b" + narrowNBSP + "c", "a b c"},
		{"comment", "keep <!-- hidden --> this", "keep this"},
		{"comment made by a backtick", "a <!`-- hidden --> b", "a b"},
		{"comment made by a comment", "a <!<!---->-- hidden --> b", "a b"},
		{"snake case", "set max_open_files and __init__ here", "set max_open_files and init here"},
		{"url underscores", "at https://example.com/a_b_c/d", "at https://example.com/a_b_c/d"},
		{"arithmetic", "2 * 3 and 2*3*4", "2 * 3 and 2*3*4"},
		{"thematic break", "a\n\n***\n\nb", "a *** b"},
		{"table", "| a | **b** |\n|---|---|", "| a | b | |---|---|"},
		{"fence", "```go\nx := a*b\n```", "go x := a*b"},
		{"paragraph break", "one.\n\ntwo", "one. two"},
		{"no space after marker", "#tag and >arrow", "#tag and >arrow"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Quotable(tt.in); got != tt.want {
				t.Errorf("Quotable(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// Odd and unbalanced input: no panic, and the result is a fixed point.
var oddQuotable = []string{
	"", "*", "**", "**a", "a**", "a*b*c", "_", "__init__", "snake_case_name",
	"`", "``", "```", "`a", "`` ` ``", "``a`b``", "[", "]", "[[", "]]", "[]()", "[a](", "](b)",
	"[a [b](c)](d)", "[[a](b)](c)", "![", "!", "![]()", "[p]![](r)(s)", "[p][(s)](t)",
	"<!--", "-->", "<!-- a", "<!`-- a -->", ".*<!`---->b", "# ", "#", "######", "####### x",
	"> ", ">", ">>", "- ", "-", "1.", "1234567890. x", "* * *", "- # > x", "[x]: y",
	"- [x]: y", "`[x]`: y", "**# x**", "**>*.", ldquo + "*" + rdquo, "a" + nbsp + "*b*", "\xff*\xfe_",
	"*\n\n*", "#\r", "-" + nbsp + "x", "## C# ##", "# x #" + emSpace, "[a\n\nb](c)",
	"https://x.example/_a_", "~~a~~", "\\*a\\*", "<!<!`---->---->", "<!<!---->-- a -->",
	"<!--->", "\xe2\x80[\x9c",
}

func TestQuotableOdd(t *testing.T) {
	for _, s := range oddQuotable {
		once := Quotable(s)
		if twice := Quotable(once); twice != once {
			t.Errorf("Quotable(%q) = %q, but Quotable of that = %q", s, once, twice)
		}
	}
}

func FuzzQuotable(f *testing.F) {
	for _, s := range oddQuotable {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		once := Quotable(s)
		if twice := Quotable(once); twice != once {
			t.Errorf("Quotable(%q) = %q, but Quotable of that = %q", s, once, twice)
		}
		if strings.ContainsAny(once, "`[]\n") {
			t.Errorf("Quotable(%q) = %q holds a backtick, bracket or newline", s, once)
		}
	})
}

// Long runs of markup that a backtracking or rescanning implementation would
// take quadratic time over.
func TestQuotableLinear(t *testing.T) {
	const n = 1 << 18
	for _, unit := range []string{"[", "](", "**a", "`", "*_", "<!--", "<!<!--", "# ", "> ", "[a](", "a_", "1"} {
		s := strings.Repeat(unit, n/len(unit))
		start := time.Now()
		Quotable(s)
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("Quotable of %d bytes of %q took %v", len(s), unit, d)
		}
	}
}
