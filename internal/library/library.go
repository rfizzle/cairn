// Package library checks the library as a whole against the model: the
// [[require]] entries, which say how many documents of a type it must hold.
//
// Check is a pure function over plain data. It is not a rule, because a rule
// reads one document. It imports model and finding only, reads no state and
// produces no score and no output text beyond the finding messages.
//
// A target bar is not checked here: it is advice, never a finding.
//
// See docs/architecture.md#library-shape-target-and-require.
package library

import (
	"fmt"
	"sort"
	"strings"

	"github.com/rfizzle/cairn/internal/finding"
	"github.com/rfizzle/cairn/internal/model"
)

// Layer is the layer of every finding Check makes.
const Layer = "library"

// The rule ids of the findings.
const (
	RuleMissing = "required-missing"
	RuleExcess  = "required-excess"
)

// Source is the source of every finding Check makes.
const Source = "deterministic"

// Check compares the library with m.Require. counts maps a type name to the
// root-relative paths of its documents; the caller leaves out retired
// documents, which do not count. A type with no entry has no documents.
//
// It returns one finding per entry that is out of range, in the order of
// m.Require: required-missing when the count is under Min, required-excess
// when it is over Max. Both are errors, belong to no bar and name the model
// file, with the region require[i]. An empty result means the library is as
// required.
func Check(m model.Model, counts map[string][]string) []finding.Finding {
	var out []finding.Finding
	for i, r := range m.Require {
		paths := append([]string(nil), counts[r.Type]...)
		sort.Strings(paths)
		n := len(paths)
		region := fmt.Sprintf("require[%d]", i)
		switch {
		case n < r.Min:
			need := fmt.Sprintf("%d", r.Min)
			if r.HasMax() && r.Max > r.Min {
				need = "at least " + need
			}
			out = append(out, make1(RuleMissing, region, r.Type,
				fmt.Sprintf("The library has %s of type %s; it needs %s.", documents(n), r.Type, need),
				fmt.Sprintf("add %s %s document; see cairn brief %s", article(r.Type), r.Type, r.Type)))
		case r.HasMax() && n > r.Max:
			out = append(out, make1(RuleExcess, region, r.Type,
				fmt.Sprintf("The library has %s of type %s; it allows %d: %s.", documents(n), r.Type, r.Max, strings.Join(paths, ", ")),
				fmt.Sprintf("merge or retire documents until at most %d remain", r.Max)))
		}
	}
	return out
}

func make1(rule, region, typ, message, fix string) finding.Finding {
	return finding.Finding{
		Rule:        rule,
		Layer:       Layer,
		Level:       "error",
		Doc:         model.File,
		Region:      finding.Region{Section: region},
		Message:     message,
		Fix:         fix,
		Fingerprint: finding.Fingerprint(model.File, rule, region, typ),
		Source:      Source,
	}
}

func documents(n int) string {
	if n == 1 {
		return "1 document"
	}
	return fmt.Sprintf("%d documents", n)
}

// article is "an" before a vowel, else "a".
func article(word string) string {
	if word != "" && strings.ContainsRune("aeiou", rune(word[0])) {
		return "an"
	}
	return "a"
}
