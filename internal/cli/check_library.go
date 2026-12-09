package cli

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/rfizzle/cairn/internal/finding"
	"github.com/rfizzle/cairn/internal/library"
	"github.com/rfizzle/cairn/internal/model"
)

// checkLibrary is `cairn check --library`: it counts the documents of each
// type, leaving out retired ones, and compares the counts with the model's
// [[require]] entries. It exits 1 on a missing or excess required document and
// 0 otherwise. A project that wants the gate in CI runs this command there;
// `cairn ci` does not. A target bar never changes the result.
//
// See docs/architecture.md#library-shape-target-and-require.
func checkLibrary(env Env, untracked bool, format string) int {
	ctx := context.Background()
	ws, err := openWorkspaceWith(ctx, env, openOptions{untracked: untracked})
	if err != nil {
		return configError(env, "check", err)
	}
	return libraryReport(env, ws, format)
}

// libraryReport prints the library check of ws in format and returns the exit
// code.
func libraryReport(env Env, ws *workspace, format string) int {
	counts, total, retired := libraryCounts(ws)
	fs := library.Check(ws.model, counts)
	verdict := "library: PASS"
	if len(fs) > 0 {
		verdict = fmt.Sprintf("library: FAIL (%s)", plural(len(fs), "finding"))
	}
	if format == finding.FormatText {
		fmt.Fprint(env.Stdout, libraryText(ws.model, counts, total, retired, fs, verdict))
	} else if err := finding.Render(env.Stdout, format, fs, finding.Summary{Verdict: verdict}); err != nil {
		fmt.Fprintf(env.Stderr, "cairn check: %v\n", err)
		return ExitUsage
	}
	if len(fs) > 0 {
		return ExitFail
	}
	return ExitOK
}

// libraryCounts maps each type to the paths of its documents that are not
// retired, and says how many documents count and how many are retired.
func libraryCounts(ws *workspace) (counts map[string][]string, total, retired int) {
	counts = map[string][]string{}
	for _, d := range ws.corpus.Index.Documents() {
		if d.Retired {
			retired++
			continue
		}
		total++
		counts[d.Type] = append(counts[d.Type], d.Path)
	}
	return counts, total, retired
}

// libraryText words the check as the design shows it: a header, one row per
// [[require]] entry with PASS or FAIL, the fix under a failing row, then the
// verdict.
func libraryText(m model.Model, counts map[string][]string, total, retired int, fs []finding.Finding, verdict string) string {
	var b strings.Builder
	head := fmt.Sprintf("%s, %s", plural(total, "document"), plural(len(m.Types), "type"))
	if retired > 0 {
		head += fmt.Sprintf(" (%d retired, not counted)", retired)
	}
	name := m.Corpus.Name
	if name == "" {
		name = "-"
	}
	fmt.Fprintf(&b, "%-10s %s   %s\n", "Library", name, head)

	if len(m.Require) > 0 {
		failed := map[string]finding.Finding{}
		for _, f := range fs {
			failed[f.Region.Section] = f
		}
		var rows [][]string
		var fixes []string
		for i, r := range m.Require {
			paths := append([]string(nil), counts[r.Type]...)
			sort.Strings(paths)
			f, bad := failed[fmt.Sprintf("require[%d]", i)]
			status := "PASS"
			fix := ""
			if bad {
				status, fix = "FAIL", f.Fix
			}
			rows = append(rows, []string{status, r.Type, requireRange(len(paths), r), listPaths(paths)})
			fixes = append(fixes, fix)
		}
		b.WriteString("\nrequired documents\n")
		for i, line := range columns(rows) {
			b.WriteString("  " + line + "\n")
			if fixes[i] != "" {
				b.WriteString("         fix: " + fixes[i] + "\n")
			}
		}
	}
	b.WriteString("\n" + verdict + "\n")
	return b.String()
}

// requireRange is the count against what the entry allows: "1 of 1 allowed",
// "1 of at least 2".
func requireRange(n int, r model.Require) string {
	switch {
	case r.HasMax() && r.Min > 1:
		return fmt.Sprintf("%d of %d to %d", n, r.Min, r.Max)
	case r.HasMax():
		return fmt.Sprintf("%d of %d allowed", n, r.Max)
	case r.Min > 0:
		return fmt.Sprintf("%d of at least %d", n, r.Min)
	}
	return fmt.Sprintf("%d, any number allowed", n)
}

// listPaths names up to three documents and counts the rest.
func listPaths(paths []string) string {
	if len(paths) <= 3 {
		return strings.Join(paths, ", ")
	}
	return strings.Join(paths[:3], ", ") + fmt.Sprintf(" and %d more", len(paths)-3)
}
