package rule

import (
	"context"
	"fmt"
	"regexp"

	"github.com/rfizzle/cairn/internal/corpus"
	"github.com/rfizzle/cairn/internal/finding"
)

// headerRule checks one key among the leading <!-- Key: value --> comments,
// and only those: a field the metadata sources found elsewhere does not count.
//
// Parameters: key (the comment's key, compared exactly), required, pattern
// (the value must match), position (1-based place among the leading
// comments).
//
// See docs/architecture.md#rule-types.
type headerRule struct {
	base
	key      string
	required bool
	pattern  *regexp.Regexp
	position int
}

func buildHeader(p *params) Rule {
	r := &headerRule{base: p.base}
	r.key, _ = p.str("key", true)
	r.required, _ = p.boolean("required")
	r.pattern, _ = p.regex("pattern")
	r.position, _ = p.integer("position")
	return r
}

func (r *headerRule) Check(_ context.Context, d *corpus.Document, _ *corpus.Index) []finding.Finding {
	var out []finding.Finding
	found := false
	for i, h := range d.Markdown.Headers {
		if h.Key != r.key {
			continue
		}
		found = true
		if r.pattern != nil && !r.pattern.MatchString(h.Value) {
			out = append(out, r.finding(d, "", h.Line, r.key,
				fmt.Sprintf("The %s header %q does not match %s.", r.key, h.Value, r.pattern),
				fmt.Sprintf("write the %s header so that it matches %s", r.key, r.pattern)))
		}
		if r.position > 0 && i+1 != r.position {
			out = append(out, r.finding(d, "", h.Line, "position of "+r.key,
				fmt.Sprintf("The %s header is header comment %d, not %d.", r.key, i+1, r.position),
				fmt.Sprintf("move the %s header to place %d among the leading header comments", r.key, r.position)))
		}
	}
	if !found && r.required {
		out = append(out, r.finding(d, "", 0, r.key,
			fmt.Sprintf("The document has no <!-- %s: ... --> header comment.", r.key),
			fmt.Sprintf("add <!-- %s: ... --> to the header comments at the top of the file", r.key)))
	}
	return out
}
