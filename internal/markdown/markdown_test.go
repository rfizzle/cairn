package markdown

import (
	"bytes"
	"os"
	"reflect"
	"strings"
	"testing"
)

func load(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("../../testdata/markdown/standard.md")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseStructure(t *testing.T) {
	d := Parse(load(t), Options{Wikilinks: true})

	wantHeaders := []Header{{"Id", "STD-0001", 1}, {"Owner", "Platform Group", 2}}
	if !reflect.DeepEqual(d.Headers, wantHeaders) {
		t.Errorf("Headers = %+v, want %+v", d.Headers, wantHeaders)
	}
	if d.H1 != "Code Review" || d.H1Line != 4 {
		t.Errorf("H1 = %q at %d, want \"Code Review\" at 4", d.H1, d.H1Line)
	}

	type span struct {
		Heading    string
		Start, End int
	}
	var got []span
	for _, s := range d.Sections {
		got = append(got, span{s.Heading, s.Start, s.End})
	}
	want := []span{{"", 5, 8}, {"Purpose", 9, 20}, {"Roles", 21, 36}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("sections = %+v, want %+v", got, want)
	}
}

func TestParseParagraphs(t *testing.T) {
	d := Parse(load(t), Options{})
	purpose := d.Sections[1]
	if len(purpose.Paragraphs) != 2 {
		t.Fatalf("Purpose paragraphs = %d, want 2 (the fence is not prose)", len(purpose.Paragraphs))
	}
	p := purpose.Paragraphs[0]
	if p.Line != 11 || p.Words != 15 {
		t.Errorf("first paragraph = line %d, %d words; want line 11, 15 words", p.Line, p.Words)
	}
	if got := purpose.Paragraphs[1].Line; got != 14 {
		t.Errorf("second paragraph line = %d, want 14", got)
	}
	if strings.Contains(purpose.Body, "fenced.md") == false {
		t.Error("section body must keep fenced text")
	}
}

func TestParseLinks(t *testing.T) {
	d := Parse(load(t), Options{Wikilinks: true})
	want := []Link{
		{"release process", "../Standards/Release%20Process.md", 7, "", false},
		{"ownership", "Own What You Ship", 7, "", true},
		{"the value", "../Values/Small Reversible Changes.md", 12, "Purpose", false},
		{"Plain Target", "Plain Target", 28, "Roles", true},
	}
	if !reflect.DeepEqual(d.Links, want) {
		t.Errorf("links =\n%+v\nwant\n%+v", d.Links, want)
	}
}

func TestParseLinksWithoutWikilinks(t *testing.T) {
	d := Parse(load(t), Options{})
	for _, l := range d.Links {
		if l.Wiki {
			t.Errorf("wikilink %+v read with Wikilinks off", l)
		}
	}
	if len(d.Links) != 2 {
		t.Errorf("links = %d, want 2 inline links", len(d.Links))
	}
}

func TestParseTables(t *testing.T) {
	d := Parse(load(t), Options{})
	want := []Table{{Line: 23, Section: "Roles", Rows: [][]string{
		{"Role", "Duty"},
		{"Author", "Keeps the change small"},
		{"Reviewer", "Answers within a day | or hands over"},
	}}}
	if !reflect.DeepEqual(d.Tables, want) {
		t.Errorf("tables = %+v, want %+v", d.Tables, want)
	}
}

func TestParseCRLFTwin(t *testing.T) {
	lf := load(t)
	crlf := append([]byte("\xef\xbb\xbf"), bytes.ReplaceAll(lf, []byte("\n"), []byte("\r\n"))...)
	a, b := Parse(lf, Options{Wikilinks: true}), Parse(crlf, Options{Wikilinks: true})
	if !reflect.DeepEqual(a, b) {
		t.Error("a CRLF file with a BOM scans differently from its LF twin")
	}
}

func TestParseEdges(t *testing.T) {
	tests := []struct {
		name      string
		in        string
		h1        string
		sections  int
		lines     int
		wantLinks int
	}{
		{"empty", "", "", 0, 0, 0},
		{"no H1", "intro [a](b.md)\n\n## One\ntext", "", 2, 4, 1},
		{"H2 right after H1", "# T\n## One\n", "T", 1, 2, 0},
		{"tilde fence", "# T\n~~~\n[x](y.md)\n~~~\n[z](w.md)\n", "T", 1, 5, 1},
		{"longer fence closes only on equal or longer", "# T\n````\n```\n[x](y.md)\n````\n", "T", 1, 5, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := Parse([]byte(tt.in), Options{})
			if d.H1 != tt.h1 || len(d.Sections) != tt.sections || d.Lines != tt.lines || len(d.Links) != tt.wantLinks {
				t.Errorf("H1=%q sections=%d lines=%d links=%d; want %q %d %d %d",
					d.H1, len(d.Sections), d.Lines, len(d.Links), tt.h1, tt.sections, tt.lines, tt.wantLinks)
			}
		})
	}
}

func TestNormalize(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"comment across lines", "a <!-- x\ny --> b", "a b"},
		{"inline link", "see [the guide](a/b.md \"t\") now", "see [the guide] now"},
		{"wikilink alias", "[[Target|alias]] and [[Other]]", "[alias] and [Other]"},
		{"reference definition", "text\n[id]: https://example.test/x\nmore", "text more"},
		{"whitespace", "  a\t\tb \n\n c d  ", "a b c d"},
		{"destination edit changes nothing", "[x](one.md)", "[x]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Normalize(tt.in); got != tt.want {
				t.Errorf("Normalize(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestStripComments(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"lines kept", "<!-- Id: 1 -->\n# T\n\na  [x](y.md) <!-- note\nmore -->b\n", "\n# T\n\na  [x](y.md) b\n"},
		{"unclosed", "a <!-- b", "a <!-- b"},
		{"none", "a\n\nb", "a\n\nb"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := StripComments(tt.in); got != tt.want {
				t.Errorf("StripComments(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
