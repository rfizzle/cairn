package markdown

import "strings"

// fenceState tracks fenced code block lines. It is the one reading of a fence
// that the scanner and FencedLines share: a fence opens on a line of at most
// three spaces then three or more backticks or tildes, any info string, and
// closes on a line of the same character, at least as long, with nothing after
// it, or at the end of the text.
type fenceState struct {
	open bool
	mark string
}

// next reports whether raw is part of a fenced code block, fence lines
// included, and advances the state.
func (f *fenceState) next(raw string) bool {
	m := fenceRe.FindStringSubmatch(raw)
	if f.open {
		if m != nil && strings.HasPrefix(m[1], f.mark[:1]) &&
			len(m[1]) >= len(f.mark) && strings.TrimSpace(raw[len(m[0]):]) == "" {
			f.open = false
		}
		return true
	}
	if m != nil {
		f.open, f.mark = true, m[1]
		return true
	}
	return false
}

// FencedLines returns, for each line of text, whether it is a fence line or
// inside a fenced code block, read as the scanner reads them. The reading
// starts outside any fence, so pass the whole file or one section body.
func FencedLines(lines []string) []bool {
	out := make([]bool, len(lines))
	var f fenceState
	for i, l := range lines {
		out[i] = f.next(l)
	}
	return out
}
