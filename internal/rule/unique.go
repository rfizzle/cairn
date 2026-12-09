package rule

import (
	"context"
	"fmt"
	"strings"

	"github.com/rfizzle/cairn/internal/corpus"
	"github.com/rfizzle/cairn/internal/finding"
)

// uniqueRule reports a value that more than one document of the corpus
// holds.
//
// Parameter: field, h1 or metadata:<field>. Values compare exactly; a
// document with no value is not checked. The matched text is the duplicated
// value. See docs/architecture.md#rule-types.
type uniqueRule struct {
	base
	field string
}

func buildUnique(p *params) Rule {
	r := &uniqueRule{base: p.base}
	r.field, _ = p.str("field", true)
	name, isMeta := strings.CutPrefix(r.field, "metadata:")
	if r.field != "" && r.field != "h1" && (!isMeta || name == "") {
		p.fail("field", "%q is not h1 or metadata:<field>", r.field)
	}
	return r
}

func (r *uniqueRule) Check(_ context.Context, d *corpus.Document, x *corpus.Index) []finding.Finding {
	var value string
	line := 0
	if r.field == "h1" {
		value, line = d.Markdown.H1, d.Markdown.H1Line
	} else {
		value = d.Metadata[strings.TrimPrefix(r.field, "metadata:")]
	}
	if strings.TrimSpace(value) == "" {
		return nil
	}
	var others []string
	for _, p := range x.Lookup(r.field, value, false) {
		if p != d.Path {
			others = append(others, p)
		}
	}
	if len(others) == 0 {
		return nil
	}
	return []finding.Finding{r.finding(d, "", line, value,
		fmt.Sprintf("The %s %q is also the %s of %s.", r.field, value, r.field, strings.Join(others, ", ")),
		fmt.Sprintf("give each document its own %s", r.field))}
}
