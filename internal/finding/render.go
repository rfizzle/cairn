package finding

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode/utf8"
)

// Render writes findings in one format. The output depends only on its
// arguments and keeps the order of fs, so the caller sorts.
func Render(w io.Writer, format string, fs []Finding, s Summary) error {
	var b []byte
	var err error
	switch format {
	case FormatText:
		b = renderText(fs, s)
	case FormatJSON:
		b, err = renderJSON(fs, s)
	case FormatSARIF:
		b, err = renderSARIF(fs)
	default:
		return fmt.Errorf("finding: unknown format %q", format)
	}
	if err != nil {
		return err
	}
	_, err = w.Write(b)
	return err
}

// layerKinds is the order the text groups findings in, by the kind of layer:
// the part of the name before a colon. An unknown kind follows. Within a kind
// the order of Summary.Layers holds, then the name.
//
// See docs/architecture.md#worked-example.
var layerKinds = []string{"universal", "pack", "tier", "type", "relationships", "drift"}

func renderText(fs []Finding, s Summary) []byte {
	var sb strings.Builder
	typ := s.Type
	if typ != "" && s.Matched != "" {
		typ += "   (matched: " + s.Matched + ")"
	}
	bar := s.Bar
	if bar != "" && len(s.Includes) > 0 {
		bar += "   (includes " + strings.Join(s.Includes, ", ") + ")"
	}
	header := []struct{ label, value string }{
		{"Document", s.Document}, {"Type", typ}, {"Tier", s.Tier},
		{"Bar", bar}, {"Attested", s.Attested},
	}
	wrote := false
	for _, h := range header {
		if h.value != "" {
			fmt.Fprintf(&sb, "%-10s %s\n", h.label, h.value)
			wrote = true
		}
	}
	if len(s.Explain) > 0 {
		if wrote {
			sb.WriteString("\n")
		}
		wrote = true
		writeExplain(&sb, s.Explain)
	}
	pass := map[string]string{}
	na := map[string][]NotApplicable{}
	for _, l := range s.Layers {
		pass[l.Name] = l.Pass
		na[l.Name] = l.NotApplicable
	}
	for _, layer := range layers(fs, s.Layers) {
		if wrote {
			sb.WriteString("\n")
		}
		wrote = true
		sb.WriteString(displayLayer(layer) + "\n")
		n := 0
		if p := pass[layer]; p != "" {
			fmt.Fprintf(&sb, "  %-6s %s\n", "pass", p)
			n++
		}
		for _, c := range na[layer] {
			fmt.Fprintf(&sb, "  %-6s %s   %s\n", "n/a", c.ID, c.Why)
			n++
		}
		for _, f := range fs {
			if f.Layer == layer {
				writeText(&sb, f, s.Document)
				n++
			}
		}
		if n == 0 {
			fmt.Fprintf(&sb, "  %-6s %s\n", "pass", "(no rules at this layer)")
		}
	}
	if s.Verdict != "" {
		if wrote {
			sb.WriteString("\n")
		}
		sb.WriteString(s.Verdict + "\n")
	}
	return []byte(sb.String())
}

// layers returns the layers to print: those of the summary in its order, then
// those only findings name, by kind and then by name.
func layers(fs []Finding, listed []Layer) []string {
	seen := map[string]bool{}
	var out []string
	for _, l := range listed {
		if !seen[l.Name] {
			seen[l.Name] = true
			out = append(out, l.Name)
		}
	}
	var rest []string
	for _, f := range fs {
		if !seen[f.Layer] {
			seen[f.Layer] = true
			rest = append(rest, f.Layer)
		}
	}
	sort.SliceStable(rest, func(i, j int) bool {
		ri, rj := kindRank(rest[i]), kindRank(rest[j])
		if ri != rj {
			return ri < rj
		}
		return rest[i] < rest[j]
	})
	if len(listed) == 0 {
		return rest
	}
	// A layer only findings name goes after the listed layers of its kind.
	for _, l := range rest {
		at := len(out)
		for i := len(out) - 1; i >= 0; i-- {
			if kindRank(out[i]) <= kindRank(l) {
				break
			}
			at = i
		}
		out = append(out[:at], append([]string{l}, out[at:]...)...)
	}
	return out
}

// kindRank is the position of a layer's kind in layerKinds.
func kindRank(layer string) int {
	kind, _, _ := strings.Cut(layer, ":")
	for i, k := range layerKinds {
		if k == kind {
			return i
		}
	}
	return len(layerKinds)
}

// displayLayer is a layer as the text heads it: "pack: handbook" for
// "pack:handbook".
func displayLayer(layer string) string {
	if kind, name, ok := strings.Cut(layer, ":"); ok {
		return kind + ": " + name
	}
	return layer
}

// writeExplain prints where each contract item came from, one aligned row
// per item.
func writeExplain(sb *strings.Builder, items []Provenance) {
	rows := make([][]string, 0, len(items))
	for _, p := range items {
		bar := p.Bar
		if bar == "" {
			bar = "advisory"
		}
		file := p.File
		if file != "" && p.Line > 0 {
			file = fmt.Sprintf("%s:%d", file, p.Line)
		}
		row := []string{p.Kind, p.ID, bar, displayLayer(p.Layer), file}
		switch {
		case p.ReplacedBy != "":
			row = append(row, "replaced by "+p.ReplacedBy)
		case p.DisabledBy != "":
			row = append(row, "disabled by "+p.DisabledBy)
		}
		rows = append(rows, row)
	}
	sb.WriteString("explain\n")
	for _, line := range align(rows) {
		sb.WriteString("  " + line + "\n")
	}
}

// align pads every column but the last of each row to the widest cell of the
// column, with three spaces between columns and none at the end of a line.
func align(rows [][]string) []string {
	var width []int
	for _, r := range rows {
		for i, c := range r {
			if i >= len(width) {
				width = append(width, 0)
			}
			width[i] = max(width[i], utf8.RuneCountInString(c))
		}
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		var b strings.Builder
		for i, c := range r {
			b.WriteString(c)
			if i < len(r)-1 {
				b.WriteString(strings.Repeat(" ", width[i]-utf8.RuneCountInString(c)+3))
			}
		}
		out = append(out, strings.TrimRight(b.String(), " "))
	}
	return out
}

// label is the word before the rule. A finding that belongs to a bar fails
// it; one without a bar is advisory and shows its level.
func label(f Finding) string {
	if f.Bar != "" {
		return "FAIL"
	}
	switch f.Level {
	case "error":
		return "error"
	case "warning":
		return "warn"
	}
	return "note"
}

// writeText prints one finding as the worked example does: the label, the
// rule and where it is on the first line, then the message and the fix
// indented below. A finding with no place puts its message on the first line.
// doc is the document the report is about; a finding in it does not repeat
// the path.
func writeText(sb *strings.Builder, f Finding, doc string) {
	const indent = "         "
	at := where(f, doc)
	head := at
	if head == "" {
		head = f.Message
	}
	fmt.Fprintf(sb, "  %-6s %s", label(f), f.Rule)
	if head != "" {
		sb.WriteString("   " + head)
	}
	if f.Bar == "" {
		sb.WriteString("   [advisory]")
	}
	if f.Ratchet != "" {
		fmt.Fprintf(sb, "   [%s]", f.Ratchet)
	}
	sb.WriteString("\n")
	if at != "" && f.Message != "" {
		sb.WriteString(indent + f.Message + "\n")
	}
	if f.Fix != "" {
		sb.WriteString(indent + "fix: " + f.Fix + "\n")
	}
}

func where(f Finding, doc string) string {
	var parts []string
	if f.Doc != "" && f.Doc != doc {
		parts = append(parts, f.Doc)
	}
	if f.Region.Section != "" {
		parts = append(parts, fmt.Sprintf("%q", f.Region.Section))
	}
	if f.Region.Line > 0 {
		parts = append(parts, fmt.Sprintf("line %d", f.Region.Line))
	}
	return strings.Join(parts, ", ")
}

func renderJSON(fs []Finding, s Summary) ([]byte, error) {
	if fs == nil {
		fs = []Finding{}
	}
	return marshal(struct {
		Summary  Summary   `json:"summary"`
		Findings []Finding `json:"findings"`
	}{s, fs})
}

// marshal indents with two spaces, keeps "<" and "&" as written and ends with
// a newline.
func marshal(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
