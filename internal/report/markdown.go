package report

import (
	"io"
	"strings"

	"github.com/rfizzle/cairn/internal/finding"
)

// cell escapes a table cell.
func cell(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "|", `\|`), "\n", " ")
}

func renderMarkdown(w io.Writer, d Document) error {
	p := &printer{w: w}
	id := d.Identity
	p.f("# Report: %s\n\n", id.Path)

	p.f("## Identity\n\n")
	p.f("| Field | Value |\n|-------|-------|\n")
	p.f("| Type | %s (matched: %s) |\n", cell(id.Type), cell(id.Matched))
	p.f("| Tier | %s |\n", id.tierName())
	p.f("| Tracked | %s |\n", yesNo(id.Tracked))
	p.f("| Retired | %s |\n\n", yesNo(id.Retired))

	p.f("## Bar\n\n")
	p.f("Bar met: %s\n\n", d.standingLine())
	if len(d.Bar.Attestations) > 0 {
		for _, a := range d.Bar.Attestations {
			p.f("- %s\n", a.text())
		}
		p.f("\n")
	}

	p.f("## Score\n\n%s\n\n", d.scoreHead())
	if d.Score != nil && d.Score.TotalWeight > 0 {
		for _, l := range scoreLines(*d.Score) {
			p.f("- %s\n", l)
		}
		p.f("\n")
		for i, l := range fixLines(*d.Score) {
			p.f("%d. %s\n", i+1, l)
		}
		if len(d.Score.Fixes) > 0 {
			p.f("\n")
		}
	}

	p.f("## Findings at every bar\n\n")
	for _, b := range d.Bars {
		verdict := "PASS"
		if !b.Pass {
			verdict = "FAIL"
		}
		p.f("### %s: %s\n\n", b.Bar, verdict)
		if len(b.Findings)+len(b.Tolerated) == 0 {
			p.f("Nothing stands at this bar.\n\n")
			continue
		}
		for _, f := range b.Findings {
			mdFinding(p, "FAIL", f)
		}
		for _, f := range b.Tolerated {
			mdFinding(p, "tolerated", f)
		}
		p.f("\n")
	}
	if len(d.Advisory) > 0 {
		p.f("### Advisory\n\n")
		for _, f := range d.Advisory {
			mdFinding(p, "note", f)
		}
		p.f("\n")
	}

	p.f("## Tolerances\n\n")
	if len(d.Tolerances) == 0 {
		p.f("None.\n\n")
	} else {
		p.f("| Rule | Bar | Accepted | Reason | By | Date |\n|------|-----|----------|--------|----|------|\n")
		for _, t := range d.Tolerances {
			p.f("| %s | %s | %d | %s | %s | %s |\n", cell(t.Rule), cell(t.Bar), t.Count, cell(t.Reason), cell(t.By), t.Date)
		}
		p.f("\n")
	}

	p.f("## Criteria not graded\n\n")
	if len(d.NotGraded) == 0 {
		p.f("None.\n\n")
	} else {
		p.f("| Criterion | Bar | Question | Status |\n|-----------|-----|----------|--------|\n")
		for _, c := range d.NotGraded {
			p.f("| %s | %s | %s | %s |\n", cell(c.ID), cell(c.Bar), cell(c.Question), cell(c.Status))
		}
		p.f("\n")
	}

	if len(d.NotApplicable) > 0 {
		p.f("## Criteria not applicable\n\n")
		p.f("| Criterion | Bar | Question | Reason |\n|-----------|-----|----------|--------|\n")
		for _, c := range d.NotApplicable {
			p.f("| %s | %s | %s | %s |\n", cell(c.ID), cell(c.Bar), cell(c.Question), cell(c.Status))
		}
		p.f("\n")
	}

	mdCitations(p, "Cites", d.Cites)
	mdCitations(p, "Cited by", d.CitedBy)

	p.f("## History\n\n")
	if len(d.History) == 0 {
		p.f("None.\n")
	} else {
		p.f("| Date | Event | Bar | By | Reason |\n|------|-------|-----|----|--------|\n")
		for _, e := range d.History {
			p.f("| %s | %s | %s | %s | %s |\n", e.Date, cell(e.Event), cell(orDash(e.Bar)), cell(e.By), cell(e.Reason))
		}
	}
	return p.err
}

func mdFinding(p *printer, label string, f finding.Finding) {
	line := "- **" + label + "** `" + f.Rule + "`"
	if r := region(f.Region); r != "" {
		line += " " + r
	}
	p.f("%s [%s]\n", line, f.Layer)
	if f.Message != "" {
		p.f("  - %s\n", f.Message)
	}
	if f.Fix != "" {
		p.f("  - fix: %s\n", f.Fix)
	}
}

func mdCitations(p *printer, title string, cs []Citation) {
	p.f("## %s\n\n", title)
	if len(cs) == 0 {
		p.f("None.\n\n")
		return
	}
	for _, c := range cs {
		p.f("- `%s` (%s)\n", c.Path, c.where())
	}
	p.f("\n")
}
