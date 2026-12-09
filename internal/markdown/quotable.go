package markdown

import (
	"bytes"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	// Curly quotation marks, U+2018 to U+201F, as straight ones.
	typographic = strings.NewReplacer(
		"\xe2\x80\x98", "'", "\xe2\x80\x99", "'", "\xe2\x80\x9a", "'", "\xe2\x80\x9b", "'",
		"\xe2\x80\x9c", `"`, "\xe2\x80\x9d", `"`, "\xe2\x80\x9e", `"`, "\xe2\x80\x9f", `"`)
	// A reference definition line: a label, a colon, a destination with no
	// whitespace or in angle brackets, and an optional title, nothing else.
	quoteRefDefRe = regexp.MustCompile(`(?m)^[ \t]*\[[^\]\n]+\]:[ \t]*(?:<[^<>\n]*>|\S+)(?:[ \t]+(?:"[^"\n]*"|'[^'\n]*'|\([^()\n]*\)))?[ \t]*$`)
	// The target of an inline link or image: a destination with no
	// whitespace (one level of parentheses allowed) or in angle brackets,
	// then an optional title, on one line.
	targetRe = regexp.MustCompile(`\]\([ \t]*(?:<[^<>\n]*>|(?:[^\s()]|\([^\s()]*\))*)(?:[ \t]+(?:"[^"\n]*"|'[^'\n]*'|\([^()\n]*\)))?[ \t]*\)`)
	// The label of a reference link, [text][label] or [text][].
	refLabelRe = regexp.MustCompile(`\]\[[^\[\]\n]*\]`)
)

// Quotable is the text a quote is searched in: what a reader sees of text,
// for comparing a judge's quote with a document. Both go through it, and
// the quote is stored in its form. In this order it
//
//   - removes HTML comments, so a comment can never be quoted;
//   - drops reference definition lines, [label]: target;
//   - reduces [[target|alias]] to alias and [[target]] to target;
//   - removes every backtick, so inline code keeps its text;
//   - removes the target of an inline link or image, ](target), and the
//     label of a reference link, ][label], then a "!" before a square
//     bracket, as an image's, and every square bracket, so a link keeps
//     its text;
//   - removes a run of "*" and "_" that touches a word on one side only, as
//     emphasis markers do; a run with whitespace on both sides (a list
//     bullet, "2 * 3") or a word on both sides (snake_case, "2*3") stays;
//   - removes, at the start of each line, block quote markers, an ATX
//     heading's "#" run and a list bullet or number, each only when
//     whitespace or the line's end follows it, and a heading's closing "#"
//     run;
//   - turns curly quotation marks into straight ones;
//   - collapses runs of whitespace, a non-breaking space and a line or
//     paragraph break among them, to one space, and trims the ends.
//
// Table pipes, an escaping backslash and text in a fenced code block stay as
// they are. Nothing is ever added, and nothing but markup, a link target and
// a comment is removed, so no words are dropped from between two others; a
// paragraph break reads as one space, as it does in markdown.Normalize. The
// result has no backtick, square bracket or comment, which keeps it a fixed
// point: Quotable(Quotable(s)) == Quotable(s). Every step is linear in the
// length of text.
//
// See docs/architecture.md#the-request-and-the-response.
func Quotable(text string) string {
	text = stripComments(text)
	text = quoteRefDefRe.ReplaceAllString(text, "")
	text = wikiNormRe.ReplaceAllStringFunc(text, func(m string) string {
		sub := wikiNormRe.FindStringSubmatch(m)
		if sub[2] != "" {
			return sub[2]
		}
		return sub[1]
	})
	text = strings.ReplaceAll(text, "`", "")
	text = targetRe.ReplaceAllString(text, "]")
	text = refLabelRe.ReplaceAllString(text, "]")
	text = strings.ReplaceAll(text, "![", "[")
	text = strings.NewReplacer("[", "", "]", "").Replace(text)
	// Removing a backtick or bracket from inside comment markers may leave a
	// comment whole; it goes before emphasis is judged.
	text = stripComments(text)
	text = stripEmphasis(text)
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = stripLineMarks(l)
	}
	// Last, so that no byte removed after it can join two halves of a
	// malformed character into a curly mark.
	text = typographic.Replace(strings.Join(lines, "\n"))
	return strings.Join(strings.Fields(text), " ")
}

// stripComments removes every HTML comment, "<!--" to the next "-->", as
// StripComments does, and also one that removing another leaves whole, such as
// the outer of "<!<!---->-- a -->". An unclosed "<!--" stays.
func stripComments(text string) string {
	if !strings.Contains(text, "<!") {
		return text
	}
	out := make([]byte, 0, len(text))
	open := -1 // where the comment not yet closed starts in out
	for i := 0; i < len(text); i++ {
		out = append(out, text[i])
		switch {
		case open < 0 && bytes.HasSuffix(out, []byte("<!--")):
			open = len(out) - 4
		case open >= 0 && len(out)-open >= 7 && bytes.HasSuffix(out, []byte("-->")):
			out, open = out[:open], -1
		}
	}
	return string(out)
}

// stripEmphasis removes each maximal run of "*" and "_" that is left-flanking
// or right-flanking, as CommonMark defines them, but not both: the shape of an
// emphasis marker at the edge of a word. Runs are maximal, so removing one
// leaves every other run with the neighbours it had.
func stripEmphasis(text string) string {
	if !strings.ContainsAny(text, "*_") {
		return text
	}
	var b strings.Builder
	b.Grow(len(text))
	for i := 0; i < len(text); {
		if text[i] != '*' && text[i] != '_' {
			b.WriteByte(text[i])
			i++
			continue
		}
		j := i
		for j < len(text) && (text[j] == '*' || text[j] == '_') {
			j++
		}
		before, _ := utf8.DecodeLastRuneInString(text[:i])
		after, _ := utf8.DecodeRuneInString(text[j:])
		if i == 0 {
			before = ' '
		}
		if j == len(text) {
			after = ' '
		}
		if flanking(before, after) == flanking(after, before) {
			b.WriteString(text[i:j])
		}
		i = j
	}
	return b.String()
}

// flanking reports whether a delimiter run between before and after is
// left-flanking; with the arguments swapped, right-flanking. The run is
// followed by a non-space, and if that is punctuation, it is preceded by
// space or punctuation.
func flanking(before, after rune) bool {
	return !unicode.IsSpace(after) && (!punct(after) || unicode.IsSpace(before) || punct(before))
}

func punct(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) }

// stripLineMarks removes the block quote, heading and list markers a line
// starts with, and a heading's closing "#" run.
func stripLineMarks(line string) string {
	heading := false
	for {
		line = strings.TrimLeftFunc(line, unicode.IsSpace)
		n := lineMark(line)
		if n == 0 {
			break
		}
		heading = heading || line[0] == '#'
		line = line[n:]
	}
	if !heading {
		return line
	}
	s := strings.TrimRightFunc(line, unicode.IsSpace)
	t := strings.TrimRight(s, "#")
	if r, _ := utf8.DecodeLastRuneInString(t); t != s && (t == "" || unicode.IsSpace(r)) {
		return t
	}
	return line
}

// lineMark is the length of the marker line starts with, 0 when none: a run
// of ">", one to six "#", one "-", "*" or "+", or one to nine digits and "."
// or ")". A marker counts only when whitespace or the line's end follows it.
func lineMark(line string) int {
	if line == "" {
		return 0
	}
	var n int
	switch line[0] {
	case '>':
		n = len(line) - len(strings.TrimLeft(line, ">"))
	case '#':
		if n = len(line) - len(strings.TrimLeft(line, "#")); n > 6 {
			return 0
		}
	case '-', '*', '+':
		n = 1
	default:
		n = len(line) - len(strings.TrimLeft(line, "0123456789"))
		if n == 0 || n > 9 || n == len(line) || (line[n] != '.' && line[n] != ')') {
			return 0
		}
		n++
	}
	if r, _ := utf8.DecodeRuneInString(line[n:]); n < len(line) && !unicode.IsSpace(r) {
		return 0
	}
	return n
}
