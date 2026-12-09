package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/rfizzle/cairn/internal/corpus"
)

// Output formats of impact.
const (
	impactText     = "text"
	impactMarkdown = "markdown"
	impactJSON     = "json"
)

// runImpact is `cairn impact <path>... [--depth N] [--format text|markdown|json]
// [--untracked]`: for each named document, the documents that cite it, with
// the edge kind and each citing section and line, and at depth 2 and more
// the documents that cite those through derives edges. It reads no state and
// never exits 1: the answer is a list, not a verdict.
//
// See docs/architecture.md#10-agent-surface.
func runImpact(args []string, env Env) int {
	fl := flag.NewFlagSet("impact", flag.ContinueOnError)
	fl.SetOutput(env.Stderr)
	depth := fl.Int("depth", 1, "how far to follow citations: 1 lists the citers, 2 and more add citers of derives edges")
	format := fl.String("format", impactText, "output `format`: text, markdown or json")
	untracked := fl.Bool("untracked", false, "count files git does not track as documents")
	fl.Usage = func() {
		fmt.Fprintln(env.Stderr, "usage: cairn impact <path>... [--depth N] [--format text|markdown|json] [--untracked]")
		fl.PrintDefaults()
	}
	paths, err := parseArgs(fl, args)
	if err != nil {
		return ExitUsage
	}
	switch *format {
	case impactText, impactMarkdown, impactJSON:
	default:
		fmt.Fprintf(env.Stderr, "cairn impact: --format %q: use text, markdown or json\n", *format)
		return ExitUsage
	}
	if *depth < 1 {
		fmt.Fprintf(env.Stderr, "cairn impact: --depth %d: use 1 or more\n", *depth)
		return ExitUsage
	}
	if len(paths) == 0 {
		fl.Usage()
		return ExitUsage
	}

	ctx := context.Background()
	root, _, err := repoRoot(ctx, env)
	if err != nil {
		return configError(env, "impact", err)
	}
	named := make([]string, len(paths))
	for i, p := range paths {
		if named[i], err = rootRelative(env, root, p); err != nil {
			return configError(env, "impact", err)
		}
	}
	w, err := openWorkspaceWith(ctx, env, openOptions{named: named, untracked: *untracked})
	if err != nil {
		return configError(env, "impact", err)
	}

	code := ExitOK
	var blocks []impactBlock
	seen := map[string]bool{}
	for _, p := range named {
		d := w.corpus.Index.Doc(p)
		if d == nil || seen[p] {
			continue
		}
		seen[p] = true
		blocks = append(blocks, newImpactBlock(w.corpus.Index, d, *depth))
	}
	// A named file that is not a document is reported with the reason, as check
	// does, and the others are still answered.
	for _, r := range w.corpus.Rejected {
		fmt.Fprintf(env.Stderr, "cairn impact: %s: not a document: %s\n", r.Path, r.Reason)
		code = ExitUsage
	}

	switch *format {
	case impactJSON:
		err = writeImpactJSON(env.Stdout, blocks)
	case impactMarkdown:
		for i, b := range blocks {
			if i > 0 {
				fmt.Fprintln(env.Stdout)
			}
			b.markdown(env.Stdout)
		}
	default:
		for i, b := range blocks {
			if i > 0 {
				fmt.Fprintln(env.Stdout)
			}
			b.text(env.Stdout)
		}
	}
	if err != nil {
		fmt.Fprintf(env.Stderr, "cairn impact: %v\n", err)
		return ExitUsage
	}
	return code
}

// impactBlock is the answer for one document: who cites it. It is the
// document's data, not its rendering.
type impactBlock struct {
	doc      *corpus.Document
	depth    int
	impacted []impactRow
	children map[string][]int // Via path to the indexes in impacted, "" for depth 1
}

type impactRow struct {
	corpus.Impacted
	doc *corpus.Document
}

func newImpactBlock(x *corpus.Index, d *corpus.Document, depth int) impactBlock {
	b := impactBlock{doc: d, depth: depth, children: map[string][]int{}}
	for _, im := range x.Impact(d.Path, depth) {
		b.children[im.Via] = append(b.children[im.Via], len(b.impacted))
		b.impacted = append(b.impacted, impactRow{Impacted: im, doc: x.Doc(im.From)})
	}
	return b
}

// describe is "type, tier" with ", retired" when the document is.
func describe(d *corpus.Document) string {
	s := d.Type
	switch {
	case d.Orthogonal:
		s += ", orthogonal"
	case d.Tier != "":
		s += ", " + d.Tier
	}
	if d.Retired {
		s += ", retired"
	}
	return s
}

// cited is "Cited by 4 documents, depth 1".
func (b impactBlock) cited() string {
	switch n := len(b.impacted); n {
	case 0:
		return fmt.Sprintf("Cited by nobody, depth %d", b.depth)
	case 1:
		return fmt.Sprintf("Cited by 1 document, depth %d", b.depth)
	default:
		return fmt.Sprintf("Cited by %d documents, depth %d", n, b.depth)
	}
}

// where is a citation's place: the section and line.
func where(l corpus.Link) string {
	if l.Section == "" {
		return fmt.Sprintf("line %d", l.Line)
	}
	return fmt.Sprintf("%q, line %d", l.Section, l.Line)
}

func (b impactBlock) text(w io.Writer) {
	fmt.Fprintf(w, "%s   %s\n", b.doc.Path, describe(b.doc))
	fmt.Fprintln(w, b.cited())
	if len(b.impacted) > 0 {
		fmt.Fprintln(w)
	}
	b.textLevel(w, "", 1)
}

// textLevel writes the rows cited through via, indented by their distance.
// Paths of one group are padded to the longest, so the types line up.
func (b impactBlock) textLevel(w io.Writer, via string, level int) {
	idx := b.children[via]
	width := 0
	for _, i := range idx {
		width = max(width, utf8.RuneCountInString(b.impacted[i].From))
	}
	pad := strings.Repeat("    ", level-1)
	for _, i := range idx {
		r := b.impacted[i]
		fmt.Fprintf(w, "%s  %s%s   %s\n", pad, r.From, strings.Repeat(" ", width-utf8.RuneCountInString(r.From)), describe(r.doc))
		if via != "" {
			fmt.Fprintf(w, "%s    via %s\n", pad, via)
		}
		for _, l := range r.Links {
			fmt.Fprintf(w, "%s    %s   %s\n", pad, r.Kind, where(l))
		}
		b.textLevel(w, r.From, level+1)
	}
}

func (b impactBlock) markdown(w io.Writer) {
	fmt.Fprintf(w, "# Impact: %s\n\n", b.doc.Path)
	fmt.Fprintf(w, "%s. %s.\n", describe(b.doc), b.cited())
	if len(b.impacted) > 0 {
		fmt.Fprintln(w)
	}
	b.markdownLevel(w, "", 0)
}

func (b impactBlock) markdownLevel(w io.Writer, via string, level int) {
	pad := strings.Repeat("    ", level)
	for _, i := range b.children[via] {
		r := b.impacted[i]
		fmt.Fprintf(w, "%s- `%s`: %s\n", pad, r.From, describe(r.doc))
		for _, l := range r.Links {
			fmt.Fprintf(w, "%s    - %s: %s\n", pad, r.Kind, where(l))
		}
		b.markdownLevel(w, r.From, level+1)
	}
}

// The JSON of one document. Fields beyond the first six are present only
// when they say something.
type impactJSONDoc struct {
	Document string          `json:"document"`
	Type     string          `json:"type"`
	Tier     string          `json:"tier"`
	Retired  bool            `json:"retired,omitempty"`
	Depth    int             `json:"depth"`
	CitedBy  []impactJSONRow `json:"cited_by"`
}

type impactJSONRow struct {
	Path      string             `json:"path"`
	Type      string             `json:"type"`
	Tier      string             `json:"tier"`
	Retired   bool               `json:"retired,omitempty"`
	Kind      string             `json:"kind"`
	Distance  int                `json:"distance"`
	Via       string             `json:"via"`
	Citations []impactJSONCiting `json:"citations"`
}

type impactJSONCiting struct {
	Section string `json:"section"`
	Line    int    `json:"line"`
}

// writeImpactJSON writes one object for one document and an array for
// several, so a script reads a stable shape for the call it made.
func writeImpactJSON(w io.Writer, blocks []impactBlock) error {
	docs := make([]impactJSONDoc, 0, len(blocks))
	for _, b := range blocks {
		d := impactJSONDoc{Document: b.doc.Path, Type: b.doc.Type, Tier: b.doc.Tier, Retired: b.doc.Retired,
			Depth: b.depth, CitedBy: []impactJSONRow{}}
		for _, r := range b.impacted {
			row := impactJSONRow{Path: r.From, Type: r.doc.Type, Tier: r.doc.Tier, Retired: r.doc.Retired,
				Kind: string(r.Kind), Distance: r.Distance, Via: r.Via, Citations: []impactJSONCiting{}}
			for _, l := range r.Links {
				row.Citations = append(row.Citations, impactJSONCiting{Section: l.Section, Line: l.Line})
			}
			d.CitedBy = append(d.CitedBy, row)
		}
		docs = append(docs, d)
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if len(docs) == 1 {
		return enc.Encode(docs[0])
	}
	return enc.Encode(docs)
}
