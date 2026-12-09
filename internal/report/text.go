package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/rfizzle/cairn/internal/finding"
)

// region is "Section", line N for the places a finding can name.
func region(r finding.Region) string {
	switch {
	case r.Section != "" && r.Line > 0:
		return fmt.Sprintf("%q, line %d", r.Section, r.Line)
	case r.Section != "":
		return fmt.Sprintf("%q", r.Section)
	case r.Line > 0:
		return fmt.Sprintf("line %d", r.Line)
	}
	return ""
}

// where is a citation's sections, for a reader.
func (c Citation) where() string {
	if len(c.Sections) == 0 {
		return c.Kind
	}
	return c.Kind + ": " + strings.Join(c.Sections, ", ")
}

// standingLine is the bar met and, with a target, where that sits.
func (d Document) standingLine() string {
	s := d.Bar.Met
	if d.Bar.Target == "" {
		return s + "   (no target)"
	}
	return fmt.Sprintf("%s   (target %s, standing %s)", s, d.Bar.Target, d.Bar.Position)
}

func (a Attestation) text() string {
	rev := "earlier revision"
	if a.Current {
		rev = "current content"
	}
	return fmt.Sprintf("%s on %s by %s (%s)", a.Bar, a.Date, a.By, rev)
}

func renderText(w io.Writer, d Document) error {
	p := &printer{w: w}
	id := d.Identity
	p.f("Document   %s\n", id.Path)
	p.f("Type       %s   (matched: %s)\n", id.Type, id.Matched)
	p.f("Tier       %s\n", id.tierName())
	p.f("Tracked    %s\n", yesNo(id.Tracked))
	if id.Retired {
		p.f("Retired    yes   (no rule runs on a retired document)\n")
	}
	p.f("Bar met    %s\n", d.standingLine())
	for _, a := range d.Bar.Attestations {
		p.f("           %s\n", a.text())
	}
	p.f("Score      %s\n", d.scoreHead())
	if d.Score != nil {
		for _, l := range scoreLines(*d.Score) {
			p.f("           %s\n", l)
		}
		for i, l := range fixLines(*d.Score) {
			p.f("             %d. %s\n", i+1, l)
		}
	}
	for _, b := range d.Bars {
		verdict := "PASS"
		if !b.Pass {
			verdict = "FAIL"
		}
		p.f("\nAt %s   %s   (with the bars below it)\n", b.Bar, verdict)
		if len(b.Findings)+len(b.Tolerated) == 0 {
			p.f("  nothing stands at this bar\n")
		}
		for _, f := range b.Findings {
			textFinding(p, "FAIL", f)
		}
		for _, f := range b.Tolerated {
			textFinding(p, "tolerated", f)
		}
	}
	if len(d.Advisory) > 0 {
		p.f("\nAdvisory\n")
		for _, f := range d.Advisory {
			textFinding(p, "note", f)
		}
	}
	p.f("\n")
	if len(d.Tolerances) == 0 {
		p.f("Tolerances   none\n")
	} else {
		p.f("Tolerances\n")
		for _, t := range d.Tolerances {
			p.f("  %s at %s: %d accepted by %s on %s: %s\n", t.Rule, t.Bar, t.Count, t.By, t.Date, t.Reason)
		}
	}
	if len(d.NotGraded) == 0 {
		p.f("Not graded   none\n")
	} else {
		p.f("Not graded   %s\n", plural(len(d.NotGraded), "criterion", "criteria"))
		for _, c := range d.NotGraded {
			p.f("  %s   [%s]   %s\n", c.ID, c.Bar, c.Question)
		}
	}
	if len(d.NotApplicable) > 0 {
		p.f("Not applicable   %s\n", plural(len(d.NotApplicable), "criterion", "criteria"))
		for _, c := range d.NotApplicable {
			p.f("  %s   [%s]   %s\n", c.ID, c.Bar, c.Status)
		}
	}
	textCitations(p, "Cites", d.Cites)
	textCitations(p, "Cited by", d.CitedBy)
	if len(d.History) == 0 {
		p.f("History      none\n")
	} else {
		p.f("History\n")
		for _, e := range d.History {
			p.f("  %s   %s   %s   by %s   %s\n", e.Date, e.Event, orDash(e.Bar), e.By, e.Reason)
		}
	}
	return p.err
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func textFinding(p *printer, label string, f finding.Finding) {
	line := fmt.Sprintf("  %-9s %s", label, f.Rule)
	if r := region(f.Region); r != "" {
		line += "   " + r
	}
	p.f("%s   [%s]\n", line, f.Layer)
	if f.Message != "" {
		p.f("            %s\n", f.Message)
	}
	if f.Fix != "" {
		p.f("            fix: %s\n", f.Fix)
	}
}

func textCitations(p *printer, label string, cs []Citation) {
	if len(cs) == 0 {
		p.f("%-12s none\n", label)
		return
	}
	p.f("%s\n", label)
	for _, c := range cs {
		p.f("  %s   (%s)\n", c.Path, c.where())
	}
}

// scoreHead is the first line of the score: the share, or why there is none.
func (d Document) scoreHead() string {
	s := d.Score
	switch {
	case d.Identity.Retired:
		return "none: the document is retired"
	case s == nil:
		return fmt.Sprintf("none: type %s has no target bar", d.Identity.Type)
	}
	target := s.Target
	if s.TotalWeight == 0 {
		return fmt.Sprintf("none: no item of the contract is at or below %s", target)
	}
	// What is not known comes first, so the share is never read alone.
	lead := ""
	if s.NotGraded > 0 {
		lead = plural(s.NotGraded, "criterion", "criteria") + " not graded; "
	}
	return fmt.Sprintf("%s%d%% of the %s met (%d of %d); %d of %d items met, up to %s",
		lead, s.Percent(), weightWord(s.NotGraded), s.MetWeight, s.TotalWeight, s.Met, s.Total, s.Target)
}

// weightWord is what a percentage is a share of. While any criterion is not
// graded it says "graded weight", so the percentage never reads as a clean
// result over a contract that was only partly read.
func weightWord(notGraded int) string {
	if notGraded > 0 {
		return "graded weight"
	}
	return "weight"
}

// tierName is the tier, or "orthogonal" for a type outside the tiers.
func (id Identity) tierName() string {
	switch {
	case id.Orthogonal:
		return "orthogonal"
	case id.Tier == "":
		return "none"
	}
	return id.Tier
}

// scoreLines are the lines after the first: the yes or no, what was left out
// of the share, the weights, and the fixes in order.
func scoreLines(s Score) []string {
	out := []string{blockingLine(s)}
	if s.NotGraded > 0 {
		out = append(out, fmt.Sprintf("%s not graded, left out of the share", plural(s.NotGraded, "criterion", "criteria")))
	}
	if s.NotApplicable > 0 {
		out = append(out, fmt.Sprintf("%s not applicable, left out of the share", plural(s.NotApplicable, "criterion", "criteria")))
	}
	if s.Tolerated > 0 {
		out = append(out, fmt.Sprintf("%s met by a tolerance", plural(s.Tolerated, "item", "items")))
	}
	out = append(out, fmt.Sprintf("weights: blocking item %d, advisory item %d", WeightBlocking, WeightAdvisory))
	if len(s.Fixes) == 0 {
		out = append(out, "nothing failing to fix")
	} else {
		out = append(out, "to raise it, fix in this order:")
	}
	return out
}

// fixLines are the failing items, heaviest first, one line each.
func fixLines(s Score) []string {
	var out []string
	for _, f := range s.Fixes {
		out = append(out, fmt.Sprintf("%s [%s]   weight %d, %s   fix: %s", f.Rule, f.Layer, f.Weight, plural(f.Findings, "finding", "findings"), f.Fix))
	}
	return out
}

func blockingLine(s Score) string {
	if s.BlockingMet {
		return "every blocking item met: yes"
	}
	var why []string
	if s.BlockingFailing > 0 {
		why = append(why, fmt.Sprintf("%d failing", s.BlockingFailing))
	}
	if s.BlockingNotGraded > 0 {
		why = append(why, fmt.Sprintf("%d not graded", s.BlockingNotGraded))
	}
	return "every blocking item met: no (" + strings.Join(why, ", ") + ")"
}
