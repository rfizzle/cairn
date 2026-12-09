package contract

import "github.com/rfizzle/cairn/internal/keys"

// Lead opens docs/reference/contract.md. The page itself is assembled in the
// rule package, which adds the tables that hold a rule's parameters.
const Lead = "A contract says what a document of one type must have. " +
	"It is a set of TOML files under `.cairn/contracts/`, and the files are merged by layer into one contract for each type (see \"How a contract is built\"). " +
	"A contract is made of items: metadata fields, sections, rules and criteria. Every item has an `id` and a `bar`. " +
	"Rules and sections are checked by the tool, and criteria are answered by a grader. " +
	"Run `cairn validate` after writing a contract: it reports every problem in one run. " +
	"The keys of `cairn.toml` are in [cairn-toml.md](cairn-toml.md), and the keys of a pack in [pack.md](pack.md)."

// Rules are the statements of docs/reference/contract.md that belong to no
// single key.
var Rules = []string{
	"Every contract file is optional. A missing file is an empty layer, and a repository with no contract files still gets the link rules the model implies.",
	"A file that no type and no tier claims is an error: `\"x\" is not a type of cairn.toml` or `\"x\" is not a tier of tiers.order`.",
	"An unknown key in `[contract]` or `[authoring]` is an error (`unknown key`). An unknown key inside an item is an error too; its message comes from the kind of item.",
	"An id uses lower case letters, digits, hyphens and underscores, and starts with a letter: `requirement-level-case`. Within one file, two items of the same kind may not share an id.",
	"A `bar` is a bar name from `bars.order` in `cairn.toml`, or `none`. An item with `bar = \"none\"` is advisory: it is reported as a note and never changes a verdict.",
	"Regular expressions use the RE2 dialect of the Go standard library: no lookaround and no backreferences. Write them in single quotes so a backslash needs no escape. A pattern is not anchored: it matches anywhere in the text unless it starts with `^` or ends with `$`.",
	"Rules read the document as the scanner sees it: an H2 heading starts a section, and the text before the first H2 belongs to no section.",
}

// Sections are prose blocks of docs/reference/contract.md; the rule package
// adds its own after these.
var Sections = []keys.Section{
	{Title: "How a contract is built", Body: `The contract of one type is the layers below, folded from the first to the last.

| Order | Layer | File | Applies to |
|-------|-------|------|------------|
| 1 | universal | ` + "`.cairn/contracts/universal.toml`" + ` | every type, and the fallback type ` + "`document`" + ` |
| 2 | packs | ` + "`.cairn/packs/<name>/pack.toml`" + `, only its ` + "`[[header]]`" + ` and ` + "`[[rule]]`" + ` | every type; packs in ` + "`corpus.packs`" + ` order |
| 3 | tier | ` + "`.cairn/contracts/tiers/<tier>.toml`" + ` | a type whose ` + "`tier`" + ` is this tier |
| 4 | type | ` + "`.cairn/contracts/<type>.toml`" + ` | that type; ` + "`document.toml`" + ` is the fallback type's file |

How layers combine:

- An item has an identity, its kind and its id. A rule ` + "`x`" + ` and a criterion ` + "`x`" + ` are two items.
- A later layer **replaces** an item of the same kind and id as a whole. Keys of the earlier item are not kept, so write every key again.
- A later layer **disables** an item by listing its id in ` + "`[contract] disable`" + `. The id must exist in an earlier layer, in any kind. Disabled items are dropped from that type's contract only.
- A file cannot define and disable the same id.
- ` + "`purpose`" + ` and ` + "`[authoring]`" + ` are read from the type's own file only. They do not inherit.
- The fallback type ` + "`document`" + ` has no tier layer. Its own file is ` + "`.cairn/contracts/document.toml`" + `.
- For every type, the model adds four link rules at the lowest bar: ` + "`broken-link`, `ambiguous-link`, `hierarchy-upward` and `missing-derivation`" + `. A ` + "`[[rule]]`" + ` of type ` + "`link`" + ` with the same id replaces the implied one, for example to change its message or its bar.
- ` + "`cairn check --explain`" + ` shows, for each item, the layer and the line it came from, and what it replaced or what disabled it.`},

	{Title: "What changes an item hash", Body: `Every item has a hash over its keys, and an attestation records the hash of each item it checked. A changed hash tells the ratchet that the contract moved, not the document.

- Every key is in the hash **except** ` + "`message`, `fix`, `level`, `description` and a criterion's `applies_when`" + `. Rewording a message, a fix or a description invalidates nothing, and neither does adding or changing when a criterion applies.
- Changing ` + "`bar`" + `, a regular expression, a parameter or the text of a criterion changes the hash.
- The layer and the file are not in the hash. Moving an item to another file does not change it.`},

	{Title: "Writing criteria and anchors", Body: `A criterion is one yes or no question about a document that a rule cannot answer. A grader answers it from the text, and the verdict is stored. The four text keys work together, so write them as one unit.

| Key | A good one | A weak one |
|-----|------------|------------|
| ` + "`question`" + ` | One property, answerable with yes or no: "Does every requirement name the value it follows?" | "Is the document good?", or a question with "and" in it |
| ` + "`evidence`" + ` | Tells the grader what to quote: "Quote one requirement and the value it names." | "Explain your answer." |
| ` + "`pass_anchor`" + ` | What a passing document visibly has, in terms a reader can find in the text: named things, numbers, links. | "The text is clear and complete." |
| ` + "`fail_anchor`" + ` | The typical failure, written in the same terms as the pass anchor. | "The text is unclear." |

Rules for the anchors:

- An anchor is a condition, not a document. The grader reads the fail anchor after ` + "`A document FAILS when:`" + ` and the pass anchor after ` + "`A document PASSES when:`" + `. Write each as a description of what the document has, or as a short passage a document could hold; both read as the condition. An anchor is never graded on its own: to measure the judge, label documents and passages in the calibration file.
- The two anchors are the two ends of one scale for the same property as the question. A document that fits neither is graded ` + "`unknown`" + `, so the gap between them is where judgment is needed. Keep it small.
- Each anchor says something a reader can check in the text. Avoid "clear", "appropriate" and "adequate" unless a measure follows them.
- One property for each criterion. When the question needs "and", write two criteria.
- Do not write a criterion for something a rule can check. A heading, a pattern, a field value or a link is a rule.
- Use the highest bar for a criterion, because it costs a grade for each revision. Use ` + "`bar = \"none\"`" + ` for advice.
- The evidence the grader returns must be a verbatim quote from the document. Say what kind of passage to quote.
- When the property lives in one section, set ` + "`section`" + ` to the id of its ` + "`[[section]]`" + `. The grader is then shown that section's heading and body only, and a quote from anywhere else is not found, so the verdict reads ` + "`unknown`" + `. Write the question and the anchors about that section, not about the whole document. A document without the section is not graded for this criterion; the ` + "`section`" + ` rule reports the absence.
- When the subject of the question can be absent from a document (a document that cites no framework has no citation to check), say so with ` + "`applies_when`" + `; the document then reads ` + "`n/a`" + ` for the criterion and meets its bar. Prefer a ` + "`section`" + ` test: an author can word a subject so a ` + "`find`" + ` pattern misses it. Write ` + "`find`" + ` for the subject's unavoidable marks (a name, a table header; a heading only with ` + "`scope = \"line\"`" + `, since the other scopes match section bodies), and write both anchors so they hold the subject; ` + "`validate`" + ` checks that the pattern matches them.
- Editing any of ` + "`question`, `evidence`, `pass_anchor`, `fail_anchor`, `bar` or `section`" + ` changes the item hash and makes the stored verdicts of that criterion stale. Editing ` + "`applies_when`" + ` does not.`},
}

// FileKeys is the table of the keys of a contract file outside its items:
// [contract] and [authoring].
var FileKeys = []keys.Key{
	{Path: "contract", Type: keys.Table, Description: "The file's own settings. Optional in every file."},
	{Path: "contract.type", Type: "string", Default: "none", Required: "no in a type's own file; not allowed elsewhere", Allowed: "the file name without `.toml`, which is a type of `cairn.toml` or `document`",
		Error:       "only a type's own file names a type\n\"x\" does not match the file name; expected \"y\"",
		Description: "The type this file belongs to, written down so a renamed file is noticed.", Example: "\"standard\""},
	{Path: "contract.purpose", Type: "string", Default: "none", Required: "no", Allowed: "any text; a multi-line string is fine",
		Description: "What a document of this type is for, in a few sentences. `brief` prints it for an author. Read from the type's own file only.", Example: "\"A rule set that every team follows.\""},
	{Path: "contract.disable", Type: "list of string", Default: "[]", Required: "no", Allowed: "ids of items of any kind in an earlier layer, each once",
		Error:       "\"x\" is not an item id\n\"x\" is listed twice\nno item \"x\" in an earlier layer\n\"x\" is both disabled and defined in this file",
		Description: "Items to drop from this type's contract.", Example: "[\"long-lines\"]"},

	{Path: "authoring", Type: keys.Table, Description: "How an author starts a document of this type. `brief` prints it. Read from the type's own file only; every key is optional."},
	{Path: "authoring.template", Type: "string", Default: "none", Required: "no", Allowed: "a root-relative path",
		Description: "The template file to copy.", Example: "\"Templates/standard.md\""},
	{Path: "authoring.directory", Type: "string", Default: "none", Required: "no", Allowed: "a root-relative directory",
		Description: "Where new documents of this type go.", Example: "\"Standards\""},
	{Path: "authoring.filename", Type: "string", Default: "none", Required: "no", Allowed: "any text; `{Title}` stands for the title",
		Description: "The file name pattern.", Example: "\"{Title}.md\""},
	{Path: "authoring.h1", Type: "string", Default: "none", Required: "no", Allowed: "any text; `{Title}` stands for the title",
		Description: "The pattern of the first H1 heading.", Example: "\"Standard: {Title}\""},
	{Path: "authoring.questions", Type: "list of string", Default: "[]", Required: "no", Allowed: "any text",
		Description: "Questions an author answers before writing.", Example: "[\"What does this govern?\"]"},
}

// CriterionKeys is the table of the keys of a [[criterion]] item.
var CriterionKeys = []keys.Key{
	{Path: "criterion", Type: keys.TableArray, Description: "A question a grader answers about the document. Every key not listed here is an error: `unknown key; a criterion has id, question, evidence, pass_anchor, fail_anchor, bar, section and applies_when`. Criteria take no `message`, `fix` or `level`. Read \"Writing criteria and anchors\" above before writing one."},
	{Path: "criterion.id", Type: "string", Default: "none", Required: "yes", Allowed: "lower case letters, digits, hyphens and underscores, starting with a letter",
		Error:       "is required\n\"x\" is not an item id (lower case letters, digits, hyphens and underscores)\ncriterion \"x\" is defined twice in this file\n\"x\" is both disabled and defined in this file",
		Description: "The criterion's name, unique among the criteria of a file.", Example: "\"value-derivation\""},
	{Path: "criterion.bar", Type: "string", Default: "none", Required: "yes", Allowed: "a bar name from the model, or `none`",
		Error:       "is required: a bar name from the model, or \"none\" for an advisory item\n\"x\" is not a bar in the model, and not \"none\"",
		Description: "The bar this criterion belongs to. Use the highest bar.", Example: "\"substance\""},
	{Path: "criterion.question", Type: "string", Default: "none", Required: "yes", Allowed: "non-empty text",
		Error:       "is required and may not be empty",
		Description: "One yes or no question about one property.", Example: "\"Does every requirement name the value it follows?\""},
	{Path: "criterion.evidence", Type: "string", Default: "none", Required: "yes", Allowed: "non-empty text",
		Error:       "is required and may not be empty",
		Description: "Tells the grader which passage to quote as evidence.", Example: "\"Quote one requirement and the value it names.\""},
	{Path: "criterion.pass_anchor", Type: "string", Default: "none", Required: "yes", Allowed: "non-empty text",
		Error:       "is required and may not be empty",
		Description: "The condition under which a document passes: what a document that passes visibly has. The grader reads it after `A document PASSES when:`. A description or a short passage a passing document could hold.", Example: "\"Each requirement links the value it follows.\""},
	{Path: "criterion.fail_anchor", Type: "string", Default: "none", Required: "yes", Allowed: "non-empty text",
		Error:       "is required and may not be empty",
		Description: "The condition under which a document fails: the typical failure, in the same terms as the pass anchor. The grader reads it after `A document FAILS when:`.", Example: "\"Requirements are listed with no value named.\""},
	{Path: "criterion.section", Type: "string", Default: "none", Required: "no", Allowed: "the id of a `[[section]]` item of any contract",
		Error:       "\"x\" is not a section id (lower case letters, digits, hyphens and underscores): name a [[section]] item\n\"x\" names no [[section]] id of any contract",
		Description: "Grade this criterion against one section, not the whole document. The grader is shown that section's heading and body only, and the quote must come from them. A document without the section is not graded for this criterion, which fails its bar; add `applies_when = { section = \"<id>\" }` when the section is optional. Changing it changes the item hash.", Example: "\"requirements\""},
	{Path: "criterion.applies_when", Type: "inline table", Default: "none: the criterion applies to every document of the type", Required: "no",
		Allowed:     "exactly one test: `section = \"<id>\"`, the id of a `[[section]]` item of any contract; or `find = '<pattern>'`, an RE2 regular expression, with an optional `scope` of `body`, `line` or `sections:<id>` (default: the criterion's `section` when it names one, else `body`). Every value is a string. Both anchors must match a `find`",
		Error:       appliesWhenShape + "\nx must be a string\nx: unknown key; …\ntakes exactly one of section and find; …\nscope goes with find only: a section test has no scope\nsection \"x\" is not a section id (lower case letters, digits, hyphens and underscores): name a [[section]] item\n\"x\" names no [[section]] id of any contract\n\"x\" is not body, line or sections:<id>\na regular expression error, for example `missing closing )`\nx does not match the pass_anchor: an anchor shows the property, so it holds the subject the pattern looks for",
		Description: "When the criterion applies. A document the test does not pass reads `n/a` for the criterion: it meets the bar, no grader is asked and nothing is stored. A `section` test passes when the document has the section. A `find` test passes when the pattern matches the visible text of its scope: HTML comments are removed first, unlike a pattern rule, and fenced code is matched, unlike a pattern rule, which skips it unless `code = true`. An override for the current content still decides first. The test is run on every read, so an edit that adds the subject makes the criterion not graded again. Not in the item hash: adding or changing it leaves the stored verdicts current. A grader never answers `n/a`.",
		Example:     "{ find = '(?i)\\b(PCI DSS|NIST|GDPR)\\b' }"},
	{Path: "criterion.description", Type: "string", Default: "none", Required: "no", Allowed: "any text",
		Description: "A note for people who read the contract. Not in the item hash.", Example: "\"Added after the first review round.\""},
}

// Examples are the contract files the page shows. Each starts with a line
// "# File: <path>"; one example may hold several files, each starting that
// way. A test in the cli package gives every file to validate.
var Examples = []keys.Example{
	{
		Title: "Minimal contract",
		Intro: "One required section. It is the file for the type `standard` of the model in [cairn-toml.md](cairn-toml.md), with the default bars.",
		Body: `# File: .cairn/contracts/standard.toml
[contract]
type = "standard"

[[section]]
id       = "requirements"
match    = ["Requirements"]
required = true
bar      = "structure"
`,
	},
	{
		Title: "Larger contract",
		Intro: "A type's own file with metadata fields, sections, one rule of each of the seven types and two criteria.",
		Body:  largeExample,
	},
	{
		Title: "Layers: replace and disable",
		Intro: "Three files, one for each layer. The tier file replaces `no-placeholder` as a whole, so it states every key again. The type file drops `long-lines` for its type only. The contract of `standard` ends with `no-placeholder` from the tier (a warning) and without `long-lines`; every other type keeps the universal items.",
		Body: `# File: .cairn/contracts/universal.toml
[[rule]]
id      = "no-placeholder"
type    = "pattern"
forbid  = '(?i)\b(TODO|TBD)\b'
bar     = "structure"
message = "A placeholder is left in the text."

[[rule]]
id    = "long-lines"
type  = "pattern"
scope = "line"
max   = { words = 200 }
bar   = "none"

# File: .cairn/contracts/tiers/canonical.toml
[[rule]]
id      = "no-placeholder"
type    = "pattern"
forbid  = '(?i)\b(TODO|TBD)\b'
bar     = "structure"
level   = "warning"
message = "A placeholder is left in the text."

# File: .cairn/contracts/standard.toml
[contract]
type    = "standard"
disable = ["long-lines"]
`,
	},
}

const largeExample = `# File: .cairn/contracts/standard.toml
[contract]
type    = "standard"
purpose = """
A rule set that every team follows. Each requirement follows from a value
and says exactly what to do.
"""

[authoring]
template  = "Templates/standard.md"
directory = "Standards"
filename  = "{Title}.md"
h1        = "Standard: {Title}"
questions = ["What does this standard govern?", "Which value does it follow from?"]

[metadata]
version      = { required = true, pattern = '^\d+\.\d+$', bar = "structure" }
last_updated = { required = true, format = "YYYY-MM-DD", bar = "structure" }

[[section]]
id       = "summary"
match    = ["Summary", "Overview"]
required = true
bar      = "structure"

[[section]]
id            = "requirements"
match         = ["Requirements", "Rules"]
required      = true
authoritative = true
bar           = "structure"

[[section]]
id         = "rationale"
match      = ["Rationale", "Why"]
required   = true
derivation = true
bar        = "structure"

[[rule]]
id    = "section-order"
type  = "section"
order = ["summary", "requirements", "rationale"]
bar   = "structure"

[[rule]]
id       = "owner-header"
type     = "header"
key      = "Owner"
required = true
bar      = "structure"

[[rule]]
id      = "requirement-level-case"
type    = "pattern"
scope   = "sections:requirements"
find    = '\b(MUST|SHOULD|MAY)\b'
bar     = "structure"
message = "Write requirement levels in capitals: MUST, SHOULD, MAY."

[[rule]]
id    = "paragraph-length"
type  = "pattern"
max   = { words = 120 }
level = "warning"
bar   = "structure"

[[rule]]
id     = "status-values"
type   = "field"
field  = "status"
values = ["draft", "approved"]
bar    = "structure"

[[rule]]
id      = "broken-link"
type    = "link"
check   = "broken-link"
bar     = "structure"
message = "A link in this standard points at nothing."

[[rule]]
id    = "unique-title"
type  = "unique"
field = "h1"
bar   = "structure"

[[rule]]
id      = "term-list"
type    = "exec"
command = ["scripts/check-terms.sh"]
timeout = "20s"
bar     = "structure"

[[criterion]]
id          = "value-derivation"
question    = "Does every requirement name the value it follows?"
evidence    = "Quote one requirement and the value it names."
pass_anchor = "Each requirement links the value it follows, and each value links a page that states it."
fail_anchor = "Requirements are listed with no value named, or a value is named with no link."
bar         = "substance"

[[criterion]]
id          = "precision"
question    = "Would two teams reading the requirements make the same choice?"
evidence    = "Quote the least precise requirement."
pass_anchor = "Each requirement has an explicit level (MUST, SHOULD or MAY) and concrete parameters such as an interval, a size or a scope."
fail_anchor = "Requirements say 'consider' or 'ensure' with no parameter."
bar         = "substance"
`
