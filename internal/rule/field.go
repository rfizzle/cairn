package rule

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/rfizzle/cairn/internal/corpus"
	"github.com/rfizzle/cairn/internal/finding"
)

// formatDate is the one format a field rule knows.
const formatDate = "YYYY-MM-DD"

// fieldRule checks one metadata field, as the packs' sources supplied it. A
// [metadata] entry of a contract is a field rule on the field it names; a
// rule of type field names its field with field.
//
// Parameters: field (a rule only), required, pattern, format (YYYY-MM-DD, a
// real calendar date), values (the allowed values, compared exactly).
//
// See docs/architecture.md#rule-types.
type fieldRule struct {
	base
	field    string
	required bool
	pattern  *regexp.Regexp
	date     bool
	values   []string
}

func buildField(p *params, field string) Rule {
	r := &fieldRule{base: p.base, field: field}
	r.required, _ = p.boolean("required")
	r.pattern, _ = p.regex("pattern")
	if f, ok := p.str("format", false); ok {
		if f != formatDate {
			p.fail("format", "%q is not a known format; the one format is %s", f, formatDate)
		}
		r.date = true
	}
	if v, ok := p.list("values"); ok {
		if len(v) == 0 {
			p.fail("values", "lists no value")
		}
		r.values = v
	}
	return r
}

func (r *fieldRule) Check(_ context.Context, d *corpus.Document, _ *corpus.Index) []finding.Finding {
	v, ok := d.Metadata[r.field]
	if !ok || strings.TrimSpace(v) == "" {
		if !r.required {
			return nil
		}
		return []finding.Finding{r.finding(d, "", 0, r.field,
			fmt.Sprintf("The metadata field %q is missing.", r.field),
			fmt.Sprintf("add the %q field to the document's metadata", r.field))}
	}
	var out []finding.Finding
	bad := func(check, detail, fix string) {
		// The field name and the check, not the value, are the matched text:
		// correcting the value is what clears the finding, so it must not
		// move it.
		out = append(out, r.finding(d, "", 0, r.field+" "+check, detail, fix))
	}
	if r.pattern != nil && !r.pattern.MatchString(v) {
		bad("pattern", fmt.Sprintf("The metadata field %q is %q, which does not match %s.", r.field, v, r.pattern),
			fmt.Sprintf("write %q so that it matches %s", r.field, r.pattern))
	}
	if r.date && !isDate(v) {
		bad("format", fmt.Sprintf("The metadata field %q is %q, not a date in the form %s.", r.field, v, formatDate),
			fmt.Sprintf("write %q as %s", r.field, formatDate))
	}
	if r.values != nil && !contains(r.values, v) {
		bad("values", fmt.Sprintf("The metadata field %q is %q, not one of %s.", r.field, v, strings.Join(r.values, ", ")),
			fmt.Sprintf("set %q to one of %s", r.field, strings.Join(r.values, ", ")))
	}
	return out
}

func isDate(s string) bool {
	if len(s) != len("2006-01-02") {
		return false
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
