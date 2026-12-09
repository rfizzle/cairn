package report

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// maxRows is how many rows of the direction and short-of-target sections text
// and Markdown print; JSON carries all of them.
const maxRows = 10

// RenderLibrary writes the library report in one of the formats: text,
// markdown or json.
func RenderLibrary(w io.Writer, format string, l Library) error {
	switch format {
	case FormatText:
		return libraryText(w, l)
	case FormatMarkdown:
		return libraryMarkdown(w, l)
	case FormatJSON:
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(struct {
			Version int `json:"report_version"`
			Library
		}{Version, l})
	}
	return fmt.Errorf("report: unknown format %q", format)
}

func (l Library) header() string {
	name := l.Name
	if name == "" {
		name = "-"
	}
	return fmt.Sprintf("%s   %s   %s, %s, %d retired", name, l.Date,
		plural(l.Documents, "document", "documents"), plural(l.Types, "type", "types"), l.Retired)
}

// scoreHead is the first line of the score: the share, or why there is none.
func (l Library) scoreHead() string {
	s := l.Score
	switch {
	case s.WithTarget == 0:
		return "none: no document type has a target bar"
	case s.Weight == 0:
		return "none: no item of any contract is at or below its target"
	}
	// What is not known comes first, so the share is never read alone.
	head := ""
	if s.NotGraded > 0 {
		head = fmt.Sprintf("%s not graded in %s; ", plural(s.NotGraded, "criterion", "criteria"), plural(s.DocumentsNotGraded, "document", "documents"))
	}
	head += fmt.Sprintf("%d%% of the %s met (%d of %d)", s.Percent(), weightWord(s.NotGraded), s.MetWeight, s.Weight)
	if s.NotApplicable > 0 {
		head += "; " + plural(s.NotApplicable, "criterion", "criteria") + " not applicable"
	}
	return head
}

// scoreLines follow the head: the blocking count directly under it, then the
// documents at target and the weights.
func (l Library) scoreLines() []string {
	s := l.Score
	if s.WithTarget == 0 {
		return nil
	}
	return []string{
		fmt.Sprintf("every blocking item met: yes for %d of %s", s.BlockingMet, plural(s.WithTarget, "document", "documents")),
		fmt.Sprintf("documents at target: %d of %d", s.AtTarget, s.WithTarget),
		fmt.Sprintf("weights: blocking item %d, advisory item %d", WeightBlocking, WeightAdvisory),
	}
}

func (r TypeRow) targetName() string {
	if r.Target == "" {
		return "no target"
	}
	return r.Target
}

func (r TypeRow) share() string {
	if r.Target == "" {
		return "no target"
	}
	if r.Weight == 0 {
		return "-"
	}
	return fmt.Sprintf("%d%% (%d of %d)", r.Percent(), r.MetWeight, r.Weight)
}

func (r TypeRow) tierName() string {
	if r.Tier == "" {
		return "orthogonal"
	}
	return r.Tier
}

func (r RequiredRow) status() string {
	if r.Pass {
		return "PASS"
	}
	return "FAIL"
}

func (d Direction) line() string {
	level := "advisory"
	if d.Blocking {
		level = "blocking"
	}
	return fmt.Sprintf("%s [%s]   %s, weight %d   %s, %s   fix: %s", d.Rule, d.Layer, level, d.Weight,
		plural(d.Documents, "document", "documents"), plural(d.Findings, "finding", "findings"), d.Fix)
}

func (d ShortDoc) line() string {
	s := fmt.Sprintf("%s   %s, met %s, target %s   %d%% (%d of %d)", d.Path, d.Position, d.Met, d.Target, d.Percent(), d.MetWeight, d.Weight)
	if d.TopRule != "" {
		s += fmt.Sprintf("   top fix: %s: %s", d.TopRule, d.TopFix)
	} else {
		s += "   only criteria not graded stand in the way"
	}
	return s
}

func (r LinkRow) line() string {
	s := fmt.Sprintf("%-16s %s, %s", r.Rule, plural(r.Findings, "finding", "findings"), plural(r.Documents, "document", "documents"))
	if len(r.First) > 0 {
		s += ": " + strings.Join(r.First, ", ")
	}
	return s
}

// more says how many rows a capped section left out.
func more(n int) string { return fmt.Sprintf("and %d more (all are in the JSON)", n) }

func libraryText(w io.Writer, l Library) error {
	p := &printer{w: w}
	p.f("Library    %s\n", l.header())
	p.f("Score      %s\n", l.scoreHead())
	for _, s := range l.scoreLines() {
		p.f("           %s\n", s)
	}

	p.f("\nBy type\n")
	rows := [][]string{{"Type", "Tier", "Docs", "Target", "none", "below", "met", "above", "Share"}}
	for _, r := range l.ByType {
		rows = append(rows, []string{r.Type, r.tierName(), fmt.Sprint(r.Documents), r.targetName(),
			fmt.Sprint(r.None), fmt.Sprint(r.Below), fmt.Sprint(r.Met), fmt.Sprint(r.Above), r.share()})
	}
	for _, line := range table(rows) {
		p.f("  %s\n", line)
	}

	switch {
	case len(l.Required.Rows) == 0:
		p.f("\nRequired documents   none declared\n")
	default:
		p.f("\nRequired documents   %d pass, %d fail\n", l.Required.Pass, l.Required.Fail)
		for _, r := range l.Required.Rows {
			p.f("  %s   %s   %s", r.status(), r.Type, r.Count)
			if len(r.Documents) > 0 {
				p.f("   %s", strings.Join(r.Documents, ", "))
			}
			p.f("\n")
			if r.Fix != "" {
				p.f("    fix: %s\n", r.Fix)
			}
		}
	}

	if len(l.Direction) == 0 {
		p.f("\nDirection   nothing failing to fix\n")
	} else {
		p.f("\nDirection   the fixes that would raise the score most\n")
		for i, d := range l.Direction {
			if i == maxRows {
				p.f("  %s\n", more(len(l.Direction)-maxRows))
				break
			}
			p.f("  %2d. %s\n", i+1, d.line())
		}
	}

	if len(l.Short) == 0 {
		p.f("\nShort of target   none\n")
	} else {
		p.f("\nShort of target   %s, worst first\n", plural(len(l.Short), "document", "documents"))
		for i, d := range l.Short {
			if i == maxRows {
				p.f("  %s\n", more(len(l.Short)-maxRows))
				break
			}
			p.f("  %s\n", d.line())
		}
	}

	p.f("\nLinks\n")
	for _, r := range l.Links {
		p.f("  %s\n", r.line())
	}

	if len(l.RetiredDocs) == 0 {
		p.f("\nRetired   none\n")
	} else {
		p.f("\nRetired   %s, not scored\n", plural(len(l.RetiredDocs), "document", "documents"))
		for _, d := range l.RetiredDocs {
			p.f("  %s\n", d)
		}
	}
	return p.err
}

// table pads the columns of rows to their widest cell.
func table(rows [][]string) []string {
	var width []int
	for _, r := range rows {
		for i, c := range r {
			if i == len(width) {
				width = append(width, 0)
			}
			if n := len([]rune(c)); n > width[i] {
				width[i] = n
			}
		}
	}
	var out []string
	for _, r := range rows {
		var b strings.Builder
		for i, c := range r {
			b.WriteString(c)
			if i < len(r)-1 {
				b.WriteString(strings.Repeat(" ", width[i]-len([]rune(c))+2))
			}
		}
		out = append(out, b.String())
	}
	return out
}

func libraryMarkdown(w io.Writer, l Library) error {
	p := &printer{w: w}
	p.f("# Library report: %s\n\n", cell(orDash(l.Name)))
	p.f("%s\n\n", l.header())

	p.f("## Score\n\n%s\n\n", l.scoreHead())
	for _, s := range l.scoreLines() {
		p.f("- %s\n", s)
	}
	if len(l.scoreLines()) > 0 {
		p.f("\n")
	}

	p.f("## By type\n\n")
	p.f("| Type | Tier | Docs | Target | none | below | met | above | Share |\n|------|------|------|--------|------|-------|-----|-------|-------|\n")
	for _, r := range l.ByType {
		p.f("| %s | %s | %d | %s | %d | %d | %d | %d | %s |\n", cell(r.Type), r.tierName(), r.Documents, cell(r.targetName()), r.None, r.Below, r.Met, r.Above, r.share())
	}

	p.f("\n## Required documents\n\n")
	if len(l.Required.Rows) == 0 {
		p.f("None declared.\n\n")
	} else {
		p.f("%d pass, %d fail.\n\n", l.Required.Pass, l.Required.Fail)
		p.f("| Status | Type | Count | Documents | Fix |\n|--------|------|-------|-----------|-----|\n")
		for _, r := range l.Required.Rows {
			p.f("| %s | %s | %s | %s | %s |\n", r.status(), cell(r.Type), cell(r.Count), cell(strings.Join(r.Documents, ", ")), cell(r.Fix))
		}
		p.f("\n")
	}

	p.f("## Direction\n\n")
	if len(l.Direction) == 0 {
		p.f("Nothing failing to fix.\n\n")
	} else {
		p.f("The fixes that would raise the score most.\n\n")
		for i, d := range l.Direction {
			if i == maxRows {
				p.f("- %s\n", more(len(l.Direction)-maxRows))
				break
			}
			p.f("%d. %s\n", i+1, d.line())
		}
		p.f("\n")
	}

	p.f("## Short of target\n\n")
	if len(l.Short) == 0 {
		p.f("None.\n\n")
	} else {
		p.f("%s, worst first.\n\n", plural(len(l.Short), "document", "documents"))
		for i, d := range l.Short {
			if i == maxRows {
				p.f("- %s\n", more(len(l.Short)-maxRows))
				break
			}
			p.f("- %s\n", d.line())
		}
		p.f("\n")
	}

	p.f("## Links\n\n")
	for _, r := range l.Links {
		p.f("- %s\n", r.line())
	}

	p.f("\n## Retired\n\n")
	if len(l.RetiredDocs) == 0 {
		p.f("None.\n")
	} else {
		for _, d := range l.RetiredDocs {
			p.f("- `%s`\n", d)
		}
	}
	return p.err
}
