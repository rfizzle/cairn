package markdown

import (
	"regexp"
	"strings"
)

var (
	commentRe  = regexp.MustCompile(`(?s)<!--.*?-->`)
	wikiNormRe = regexp.MustCompile(`\[\[([^\[\]|]*)(?:\|([^\[\]]*))?\]\]`)
	refDefRe   = regexp.MustCompile(`(?m)^[ \t]*\[[^\]\n]+\]:[ \t]*\S.*$`)
)

// Normalize reduces text to what a reader would call its words, for hashing:
// HTML comments are removed, an inline link becomes its bracketed text,
// [[target|alias]] becomes [alias] and [[target]] becomes [target], reference
// definition lines are dropped, runs of whitespace collapse to one space and
// the ends are trimmed. Editing a link destination, a comment or the spacing
// therefore leaves the result unchanged.
//
// See docs/architecture.md#4-drift-model.
func Normalize(text string) string {
	text = StripComments(text)
	text = wikiNormRe.ReplaceAllStringFunc(text, func(m string) string {
		sub := wikiNormRe.FindStringSubmatch(m)
		if sub[2] != "" {
			return "[" + sub[2] + "]"
		}
		return "[" + sub[1] + "]"
	})
	text = linkRe.ReplaceAllString(text, "[$1]")
	text = refDefRe.ReplaceAllString(text, "")
	return strings.Join(strings.Fields(text), " ")
}

// StripComments removes every HTML comment, "<!--" to the next "-->", and
// changes nothing else: the first step of Normalize, for text that keeps its
// lines. An unclosed "<!--" is left as it is.
func StripComments(text string) string {
	return commentRe.ReplaceAllString(text, "")
}
