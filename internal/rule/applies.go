package rule

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/corpus"
	"github.com/rfizzle/cairn/internal/markdown"
)

// The keys of a criterion's applies_when table.
const (
	appliesWhen    = "applies_when"
	appliesSection = "section"
	appliesFind    = "find"
	appliesScope   = "scope"
)

// NotApplicable opens every reason Applies gives.
const NotApplicable = "not applicable: "

// Applies says whether criterion it applies to d and, when it does not, why,
// in the words check prints: `not applicable: no section "exceptions"` or
// `not applicable: nothing in the body matches <pattern>`. A criterion
// without applies_when applies, and so does one whose test cannot be read:
// validate reports that, and a criterion that applies is asked as before.
//
// A section test applies when d has an H2 section the [[section]] item of
// d's contract matches. A find test applies when the pattern matches the text
// of at least one region of its scope, each region with its HTML comments
// removed: a subject must be visible, as a quote must. Fenced code is text
// and is matched. The scopes and their regions are the pattern rule's; the
// default is the criterion's section when it names one, else the body.
//
// See docs/architecture.md#not-applicable.
func Applies(d *corpus.Document, it contract.Item) (applies bool, why string) {
	t, ok := it.Fields[appliesWhen].(map[string]any)
	if !ok {
		return true, ""
	}
	if id, ok := t[appliesSection].(string); ok {
		if sectionPresent(d, id) {
			return true, ""
		}
		return false, fmt.Sprintf("%sno section %q", NotApplicable, id)
	}
	re, pattern, scope, ok := findTest(it)
	if !ok {
		return true, ""
	}
	r := &patternRule{scope: scope, code: true} // fenced code is matched, unlike a pattern rule
	switch {
	case scope == scopeBody:
	case scope == scopeLine:
		// Every line, comments removed over the whole text first, so a
		// comment across lines hides all of it.
		for _, l := range strings.Split(markdown.StripComments(d.Text), "\n") {
			if re.MatchString(l) {
				return true, ""
			}
		}
		return false, fmt.Sprintf("%snothing in the %s matches %s", NotApplicable, scope, pattern)
	case strings.HasPrefix(scope, scopeSections):
		id := strings.TrimPrefix(scope, scopeSections)
		if r.aliases, _ = d.Contract.SectionHeadings(id); r.aliases == nil {
			r.aliases = []string{}
		}
	default:
		return true, ""
	}
	regions := r.regions(d)
	if len(regions) == 0 && r.aliases != nil {
		return false, fmt.Sprintf("%sno section %q", NotApplicable, strings.TrimPrefix(scope, scopeSections))
	}
	for _, g := range regions {
		if re.MatchString(markdown.StripComments(g.text)) {
			return true, ""
		}
	}
	return false, fmt.Sprintf("%snothing in the %s matches %s", NotApplicable, scope, pattern)
}

// AppliesToText says whether criterion it applies to a bare passage, as
// calibrate asks it of a text example, and when it does not, why. The passage
// stands for the whole of what is sent, so a find test matches it with its
// HTML comments removed, in every scope but line, where each line is matched;
// the passage of a criterion that names a section is that section's body. A
// section test applies, since a passage is sent as the section's body. A
// criterion without applies_when, or whose test cannot be read, applies.
//
// It reads the test as Applies does and matches as Applies does.
//
// See docs/architecture.md#not-applicable.
func AppliesToText(it contract.Item, text string) (applies bool, why string) {
	re, pattern, scope, ok := findTest(it)
	if !ok {
		return true, ""
	}
	switch {
	case scope == scopeBody, strings.HasPrefix(scope, scopeSections):
		if re.MatchString(markdown.StripComments(text)) {
			return true, ""
		}
	case scope == scopeLine:
		for _, l := range strings.Split(markdown.StripComments(text), "\n") {
			if re.MatchString(l) {
				return true, ""
			}
		}
	default:
		return true, ""
	}
	return false, fmt.Sprintf("%snothing in the passage matches %s", NotApplicable, pattern)
}

// findTest reads the find test of a criterion: the compiled pattern, its
// source and its scope. ok is false for a criterion without a find test and
// for one whose test cannot be read.
func findTest(it contract.Item) (re *regexp.Regexp, pattern, scope string, ok bool) {
	t, _ := it.Fields[appliesWhen].(map[string]any)
	pattern, ok = t[appliesFind].(string)
	if !ok {
		return nil, "", "", false
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, "", "", false
	}
	return re, pattern, appliesScopeOf(it, t), true
}

// appliesScopeOf is the scope of a find test: the one given, else the
// criterion's section, else the body.
func appliesScopeOf(it contract.Item, t map[string]any) string {
	if s, ok := t[appliesScope].(string); ok {
		return s
	}
	if id, ok := it.Fields["section"].(string); ok && id != "" {
		return scopeSections + id
	}
	return scopeBody
}

// sectionPresent says whether d has an H2 section the [[section]] item id of
// its contract matches, as a criterion's section is looked up.
func sectionPresent(d *corpus.Document, id string) bool {
	aliases, _ := d.Contract.SectionHeadings(id)
	for _, s := range d.Markdown.Sections {
		if s.Heading != "" && headingIn(s.Heading, aliases) {
			return true
		}
	}
	return false
}
