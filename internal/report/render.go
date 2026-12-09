// Package report holds what `cairn report` says: the data of a report, the
// score of a document, and the renderings of both as text, Markdown and JSON.
//
// The data is plain and filled by the command layer from the same assessment
// `check` renders, so the two cannot disagree. The renderers decide nothing
// and read no file. A score is computed on demand, stored nowhere, and is
// never an input to a bar, `check`, `ci` or `attest`.
//
// See docs/architecture.md#10-agent-surface.
package report

import (
	"fmt"
	"io"

	"github.com/rfizzle/cairn/internal/finding"
)

// Render writes the report in one of the formats: text, markdown or json.
func Render(w io.Writer, format string, d Document) error {
	d = d.normalised()
	switch format {
	case FormatText:
		return renderText(w, d)
	case FormatMarkdown:
		return renderMarkdown(w, d)
	case FormatJSON:
		return renderJSON(w, d)
	}
	return fmt.Errorf("report: unknown format %q", format)
}

// normalised returns the document with every list set, so JSON writes [] and
// not null.
func (d Document) normalised() Document {
	if d.Bar.Attestations == nil {
		d.Bar.Attestations = []Attestation{}
	}
	d.Bars = append([]BarFindings{}, d.Bars...)
	for i := range d.Bars {
		if d.Bars[i].Findings == nil {
			d.Bars[i].Findings = []finding.Finding{}
		}
		if d.Bars[i].Tolerated == nil {
			d.Bars[i].Tolerated = []finding.Finding{}
		}
	}
	if d.Advisory == nil {
		d.Advisory = []finding.Finding{}
	}
	if d.Tolerances == nil {
		d.Tolerances = []Tolerance{}
	}
	if d.NotGraded == nil {
		d.NotGraded = []Criterion{}
	}
	if d.Cites == nil {
		d.Cites = []Citation{}
	}
	if d.CitedBy == nil {
		d.CitedBy = []Citation{}
	}
	if d.History == nil {
		d.History = []Event{}
	}
	return d
}

// printer writes and remembers the first error, so a renderer reads as the
// text it writes.
type printer struct {
	w   io.Writer
	err error
}

func (p *printer) f(format string, args ...any) {
	if p.err == nil {
		_, p.err = fmt.Fprintf(p.w, format, args...)
	}
}

// plural is "1 finding" or "n findings".
func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// yesNo is the word for a flag.
func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
