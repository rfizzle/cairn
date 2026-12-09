package finding

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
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

// layerOrder is the order the text groups findings in; an unknown layer
// follows, alphabetically.
var layerOrder = []string{"universal", "tier", "type", "relationships", "drift"}

func renderText(fs []Finding, s Summary) []byte {
	var sb strings.Builder
	header := []struct{ label, value string }{
		{"Document", s.Document}, {"Type", s.Type}, {"Tier", s.Tier},
		{"Bar", s.Bar}, {"Attested", s.Attested},
	}
	wrote := false
	for _, h := range header {
		if h.value != "" {
			fmt.Fprintf(&sb, "%-10s %s\n", h.label, h.value)
			wrote = true
		}
	}
	for _, layer := range layers(fs) {
		if wrote {
			sb.WriteString("\n")
		}
		wrote = true
		sb.WriteString(layer + "\n")
		for _, f := range fs {
			if f.Layer == layer {
				writeText(&sb, f)
			}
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

// layers returns the layers present in fs, known ones first.
func layers(fs []Finding) []string {
	seen := map[string]bool{}
	for _, f := range fs {
		seen[f.Layer] = true
	}
	var out []string
	for _, l := range layerOrder {
		if seen[l] {
			out = append(out, l)
			delete(seen, l)
		}
	}
	var rest []string
	for l := range seen {
		rest = append(rest, l)
	}
	sort.Strings(rest)
	return append(out, rest...)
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

func writeText(sb *strings.Builder, f Finding) {
	const indent = "         "
	fmt.Fprintf(sb, "  %-6s %s   %s", label(f), f.Rule, f.Message)
	if f.Bar == "" {
		sb.WriteString("   [advisory]")
	}
	if f.Ratchet != "" {
		fmt.Fprintf(sb, "   [%s]", f.Ratchet)
	}
	sb.WriteString("\n")
	if f.Doc != "" || f.Region.Section != "" || f.Region.Line > 0 {
		sb.WriteString(indent + "at: " + where(f) + "\n")
	}
	if f.Fix != "" {
		sb.WriteString(indent + "fix: " + f.Fix + "\n")
	}
}

func where(f Finding) string {
	var parts []string
	if f.Doc != "" {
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
