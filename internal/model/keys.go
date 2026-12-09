package model

import "github.com/rfizzle/cairn/internal/keys"

// Reference is the page docs/reference/cairn-toml.md, generated from Keys.
// A test compares Keys with the decoder's tags and feeds each example to
// the validator.
var Reference = keys.Page{
	File:  "docs/reference/cairn-toml.md",
	Title: "Reference: cairn.toml",
	Lead: "The corpus model is one TOML file, `" + File + "`, under the repository root. " +
		"It says which files are documents, which bars and tiers exist, and which types a document can have. " +
		"Every key is optional unless a row says otherwise, and a repository with no file gets the defaults. " +
		"Run `cairn validate` after writing it: it reports every problem in one run.",
	Rules: []string{
		"Names (bars, tiers, types, packs) use lower case letters, digits and hyphens: `design-note`, not `Design_Note`.",
		"Paths and globs are relative to the repository root and use `/` as the separator.",
		"A table can be written as `[types.note.match]` or inline as `match = { directory = \"Notes\" }`. The two are the same.",
		"An unknown key anywhere is an error: `unknown key`.",
		"Types are tried in file order and the first match wins. Put a narrow match before a broad one. Within one `match`, every key given must hold.",
		"A document that matches no type has the built-in type `document`. A file may not define a type with that name.",
		"A link may go to a document of the same tier or an earlier tier in `tiers.order`. A link to a later tier is a finding.",
		"An orthogonal type has no tier: it is listed in `tiers.orthogonal`, defined under `[types]` without `tier`, and is exempt as the source and the target of a link.",
		"Every type named in `tiers.orthogonal`, `must_reference` and `may_reference` must be defined under `[types]`.",
		"Regular expressions use the RE2 dialect of the Go standard library: no lookaround, no backreferences. Write them in single quotes so a backslash needs no escape.",
	},
	Keys: Keys,
	Examples: []keys.Example{
		{
			Title: "Minimal file",
			Intro: "One tier and one type. Every other key takes its default.",
			Body:  minimalExample,
		},
		{
			Title: "Larger file",
			Intro: "A neutral engineering handbook: three tiers, five types, an orthogonal glossary, lifecycle fields and an exec judge.",
			Body:  largeExample,
		},
	},
}

// The examples on the page. A test in the cli package validates both.
const minimalExample = `[tiers]
order = ["main"]

[types.note]
tier  = "main"
match = { directory = "Notes" }
`

const largeExample = `[cairn]
min_version = "0.1.0"

[corpus]
name                = "engineering-handbook"
include             = ["**/*.md"]
exclude             = ["README.md", "Drafts/**"]
navigation_sections = ["Related", "See Also", "References"]

[bars]
order = ["structure", "substance"]
[bars.structure]
description = "Metadata, required sections, links resolve, tier direction, must-reference."
[bars.substance]
description = "Structure, plus every pass/fail criterion passes, plus no unresolved drift."

[tiers]
order                = ["foundational", "canonical", "applied"]
orthogonal           = ["glossary"]
orthogonal_documents = ["Index.md"]

[types.value]
tier          = "foundational"
match         = { directory = "Values" }
may_reference = []

[types.standard]
tier           = "canonical"
target         = "substance"
match          = { directory = "Standards" }
must_reference = ["value"]

[types.decision]
tier           = "applied"
match          = { path_regex = '^Decisions/ADR-\d{3} - .+\.md$' }
must_reference = ["standard | value"]

[types.runbook]
tier           = "applied"
match          = { h1_regex = '^Runbook: ' }
must_reference = ["standard"]

[types.postmortem]
tier           = "applied"
match          = { filename = "Postmortem - *.md", content_regex = '^\| Severity \|' }
may_reference  = ["standard", "runbook"]

[types.glossary]
match = { directory = "Glossary" }

[[require]]
type = "glossary"
max  = 1

[[require]]
type = "runbook"
min  = 1

[lifecycle]
retired = { field = "archived", values = ["true"] }
version = { field = "version" }

[judge.exec]
command  = ["./judge.sh"]
model    = "example-judge@2026-12"
env      = ["HOME"]
timeout  = "120s"
parallel = 1
`

// Keys is the table of every key the model file takes. It is the source of
// docs/reference/cairn-toml.md. A row is a key, or a table when its Type is
// keys.Table.
var Keys = []keys.Key{
	{Path: "cairn", Type: keys.Table, Description: "The file's own settings."},
	{Path: "cairn.min_version", Type: "string", Default: "none", Required: "no", Allowed: "N.N.N, three whole numbers",
		Error:       "\"x\" is not a version of the form N.N.N\nthis repository needs cairn N.N.N or later; this binary is X",
		Description: "The oldest binary allowed to read this file.", Example: "\"0.1.0\""},

	{Path: "corpus", Type: keys.Table, Description: "Which files are documents."},
	{Path: "corpus.name", Type: "string", Default: "none", Required: "no", Allowed: "any text",
		Description: "A name for the library.", Example: "\"engineering-handbook\""},
	{Path: "corpus.include", Type: "list of string", Default: "[\"**/*.md\"]", Required: "no", Allowed: "one or more globs from the repository root; `**` crosses directories",
		Error:       "must list at least one glob\na glob may not be empty\n\"x\" is not a valid glob: ...",
		Description: "A file is a document when it matches one of these and none of `exclude`.", Example: "[\"**/*.md\"]"},
	{Path: "corpus.exclude", Type: "list of string", Default: "[]", Required: "no", Allowed: "globs, as for `include`",
		Error:       "a glob may not be empty\n\"x\" is not a valid glob: ...",
		Description: "Files that are never documents. Files git ignores and files under dot-directories are never documents either.", Example: "[\"README.md\", \"Drafts/**\"]"},
	{Path: "corpus.packs", Type: "list of string", Default: "[]", Required: "no", Allowed: "pack names, each a folder `.cairn/packs/<name>/` holding a `pack.toml`; later packs layer over earlier ones",
		Error:       "\"x\" is not a pack name (lower case letters, digits and hyphens)\npack \"x\" is listed twice",
		Description: "The packs for a repository-specific format. Most repositories need none.", Example: "[\"handbook\"]"},
	{Path: "corpus.navigation_sections", Type: "list of string", Default: "[\"Related\", \"See Also\", \"References\"]", Required: "no", Allowed: "H2 headings, compared without regard to case or surrounding space",
		Error:       "a heading may not be empty",
		Description: "Links under these headings are related links: they must resolve but are not tracked for drift.", Example: "[\"Related\"]"},

	{Path: "bars", Type: keys.Table, Description: "The bars a document can reach, lowest first. A higher bar includes every lower one. Besides `order`, each bar may have its own sub-table `[bars.<name>]`."},
	{Path: "bars.order", Type: "list of string", Default: "[\"structure\", \"substance\"]", Required: "no", Allowed: "one or more bar names, each once",
		Error:       "must list at least one bar\n\"x\" is not a bar name (lower case letters, digits and hyphens)\nbar \"x\" is listed twice\nmust be a list of bar names: ...",
		Description: "The bars from lowest to highest.", Example: "[\"structure\", \"substance\"]"},
	{Path: "bars.<name>", Type: keys.Table, Description: "One bar's own table. `<name>` must be in `bars.order`."},
	{Path: "bars.<name>.description", Type: "string", Default: "none", Required: "no", Allowed: "any text",
		Error:       "bar \"x\" is not in bars.order\nmust be a table with a description: ...",
		Description: "What a document must have to reach this bar, in a sentence.", Example: "\"Required sections exist and links resolve.\""},

	{Path: "tiers", Type: keys.Table, Description: "The order that decides which links are allowed, and the types and documents exempt from it."},
	{Path: "tiers.order", Type: "list of string", Default: "[]", Required: "no (a type that has a `tier` needs it listed here)", Allowed: "tier names, each once, earliest first",
		Error:       "\"x\" is not a tier name (lower case letters, digits and hyphens)\ntier \"x\" is listed twice",
		Description: "The tiers from earliest to latest; a link may go to the same tier or an earlier one.", Example: "[\"foundational\", \"canonical\", \"applied\"]"},
	{Path: "tiers.orthogonal", Type: "list of string", Default: "[]", Required: "no", Allowed: "type names defined under `[types]`",
		Error:       "type \"x\" is not defined under [types]",
		Description: "Types exempt from the tier rule as the source and the target of a link.", Example: "[\"glossary\"]"},
	{Path: "tiers.orthogonal_documents", Type: "list of string", Default: "[]", Required: "no", Allowed: "root-relative, slash-separated file paths",
		Error:       "\"x\" may not be empty\n\"x\" must use / as the separator\n\"x\" must be relative to the repository root\n\"x\" must be a clean path with no empty or .. segments",
		Description: "Individual documents exempt from the tier rule, as the type list above.", Example: "[\"Index.md\"]"},

	{Path: "types", Type: keys.Table, Description: "One table `[types.<name>]` per type, in the order they are tried."},
	{Path: "types.<name>", Type: keys.Table, Description: "One type. The name is lower case letters, digits and hyphens, and is not `document`.",
		Error: "\"document\" is the built-in fallback type and cannot be defined\n\"x\" is not a type name (lower case letters, digits and hyphens)"},
	{Path: "types.<name>.tier", Type: "string", Default: "none", Required: "yes, unless the type is in `tiers.orthogonal`", Allowed: "a name in `tiers.order`",
		Error:       "is required unless the type is listed in tiers.orthogonal\n\"x\" is not in tiers.order",
		Description: "The tier of every document of this type.", Example: "\"canonical\""},
	{Path: "types.<name>.target", Type: "string", Default: "none", Required: "no", Allowed: "a name in `bars.order`",
		Error:       "\"x\" is not a bar of bars.order (structure, substance)",
		Description: "The bar this type aims for. It is advice for reports: it never blocks a document and is never a finding. `cairn validate` warns when no contract item of the type sits at that bar.", Example: "\"substance\""},
	{Path: "types.<name>.must_reference", Type: "list of string", Default: "[]", Required: "no", Allowed: "each item is a type name, or type names joined by `|` for \"any one of\"; every type must be defined under `[types]`",
		Error:       "\"x\" has an empty alternative; write types as \"a | b\"\ntype \"x\" is not defined under [types]",
		Description: "Each item is a type the document must link to; a missing link is a finding.", Example: "[\"standard | value\"]"},
	{Path: "types.<name>.may_reference", Type: "list of string", Default: "absent: only the tier rule applies", Required: "no", Allowed: "type names defined under `[types]`; `[]` allows no links to other documents",
		Error:       "type \"x\" is not defined under [types]",
		Description: "When present, narrows the tier rule to links to these types only.", Example: "[]"},

	{Path: "types.<name>.match", Type: keys.Table, Description: "How a document is recognised as this type. At least one key is required. When more than one is given, every one must hold. An unknown key lists the valid ones.",
		Error: "needs at least one of directory, filename, path, path_regex, h1, h1_regex, content_regex"},
	{Path: "types.<name>.match.directory", Type: "string", Default: "none", Required: "no", Allowed: "a root-relative directory, slash-separated; matches that directory and everything below it",
		Error:       "may not be empty\n\"x\" must use / as the separator\n\"x\" must be relative to the repository root\n\"x\" must be a clean path with no empty or .. segments",
		Description: "The document's directory, as a prefix.", Example: "\"Standards\""},
	{Path: "types.<name>.match.filename", Type: "string", Default: "none", Required: "no", Allowed: "a glob for a file name, with no `/`",
		Error:       "may not be empty\n\"x\" must be a file name glob, not a path; use path\n\"x\" is not a valid glob: ...",
		Description: "The file name, as a glob.", Example: "\"Postmortem - *.md\""},
	{Path: "types.<name>.match.path", Type: "string", Default: "none", Required: "no", Allowed: "a glob from the repository root; `**` crosses directories",
		Error:       "may not be empty\n\"x\" is not a valid glob: ...",
		Description: "The whole path, as a glob.", Example: "\"Proposals/**/Proposal.md\""},
	{Path: "types.<name>.match.path_regex", Type: "string", Default: "none", Required: "no", Allowed: "an RE2 regular expression",
		Error:       "may not be empty\n\"x\" is not a valid regular expression: ...",
		Description: "The whole path, as a regular expression.", Example: "'^Decisions/ADR-\\d{3} - .+\\.md$'"},
	{Path: "types.<name>.match.h1", Type: "string", Default: "none", Required: "no", Allowed: "any non-empty text",
		Error:       "may not be empty",
		Description: "The document's first H1 heading, as a prefix.", Example: "\"Runbook: \""},
	{Path: "types.<name>.match.h1_regex", Type: "string", Default: "none", Required: "no", Allowed: "an RE2 regular expression",
		Error:       "may not be empty\n\"x\" is not a valid regular expression: ...",
		Description: "The document's first H1 heading, as a regular expression.", Example: "'^Runbook: '"},
	{Path: "types.<name>.match.content_regex", Type: "string", Default: "none", Required: "no", Allowed: "an RE2 regular expression, tried in multi-line mode",
		Error:       "may not be empty\n\"x\" is not a valid regular expression: ...",
		Description: "The first 50 lines of the document, as a regular expression.", Example: "'^\\| Severity \\|'"},

	{Path: "require", Type: keys.Table, Description: "One table `[[require]]` per type the library must hold. `cairn check --library` counts the documents of each type, leaving out retired ones, and fails when a count is outside the range. Optional; `cairn ci` does not read it."},
	{Path: "require.type", Type: "string", Default: "none", Required: "yes", Allowed: "a type name defined under `[types]`, once per file",
		Error:       "is required: the type the library must hold\ntype \"x\" is listed twice\ntype \"x\" is not defined under [types]",
		Description: "The type the library must contain.", Example: "\"charter\""},
	{Path: "require.min", Type: "integer", Default: "1", Required: "no", Allowed: "0 or more",
		Error:       "must be 0 or more, not -1",
		Description: "The fewest documents of the type the library may hold.", Example: "1"},
	{Path: "require.max", Type: "integer", Default: "none: no upper limit", Required: "no", Allowed: "at least `min` and at least 1",
		Error:       "must be at least 1, not 0\n2 is less than min (3)",
		Description: "The most documents of the type the library may hold. `min = 1, max = 1` means exactly one.", Example: "1"},

	{Path: "lifecycle", Type: keys.Table, Description: "Which metadata fields say a document is retired and what its version is. The fields come from front matter or a pack's metadata sources. Without this table the defaults apply: retired when `archived` is `true`, version in `version`."},
	{Path: "lifecycle.retired", Type: keys.Table, Description: "When both keys are given, a document whose field has one of the values is retired."},
	{Path: "lifecycle.retired.field", Type: "string", Default: "\"archived\"", Required: "yes, when `[lifecycle.retired]` is given", Allowed: "a metadata field name",
		Error:       "is required and may not be empty",
		Description: "The metadata field that marks a retired document.", Example: "\"archived\""},
	{Path: "lifecycle.retired.values", Type: "list of string", Default: "[\"true\"]", Required: "yes, when `[lifecycle.retired]` is given", Allowed: "one or more non-empty values",
		Error:       "is required and must list at least one value\na value may not be empty",
		Description: "The values of that field that mean retired.", Example: "[\"true\"]"},
	{Path: "lifecycle.version", Type: keys.Table, Description: "Which metadata field holds the document's version."},
	{Path: "lifecycle.version.field", Type: "string", Default: "\"version\"", Required: "yes, when `[lifecycle.version]` is given", Allowed: "a metadata field name",
		Error:       "is required and may not be empty",
		Description: "The metadata field that holds the version.", Example: "\"version\""},

	{Path: "judge", Type: keys.Table, Description: "Programs and models `cairn grade` can run to grade a pass/fail criterion. Optional: only `cairn grade` reads it, and no other command runs a judge. `cairn grade` runs `judge.exec`; `judge.llm` is read and not used yet."},
	{Path: "judge.exec", Type: keys.Table, Description: "A program that reads one grading request on stdin and writes one response on stdout, once per criterion. It runs from the repository root without a shell."},
	{Path: "judge.exec.command", Type: "list of string", Default: "none", Required: "yes, when `[judge.exec]` is given", Allowed: "the program, then its arguments; the program is not empty",
		Error:       "is required: the program and its arguments, as a list\nthe program may not be empty",
		Description: "The command to run, as a list: no shell reads it. A program with a `/` and not absolute is read from the repository root.", Example: "[\"./judge.sh\"]"},
	{Path: "judge.exec.model", Type: "string", Default: "none", Required: "no", Allowed: "`name@version`, as the command's responses name the judge",
		Description: "The pinned judge. When it is set, a response that names any other judge is rejected and nothing is stored; `cairn grade` refuses a value without `@`.", Example: "\"example-judge@2026-12\""},
	{Path: "judge.exec.env", Type: "list of string", Default: "[]", Required: "no", Allowed: "environment variable names: letters, digits and `_`, not starting with a digit; each once",
		Error:       "\"x\" is not an environment variable name: letters, digits and _, not starting with a digit; give names only, never values\n\"x\" is listed twice",
		Description: "The environment variables passed through to the command, by name. The command gets these and `PATH` (and `SYSTEMROOT` on Windows), nothing else. Write names only: the values are read when it runs and never written anywhere.", Example: "[\"HOME\"]"},
	{Path: "judge.exec.timeout", Type: "string", Default: "\"120s\"", Required: "no", Allowed: "a positive Go duration",
		Error:       "\"x\" is not a positive duration such as \"120s\"",
		Description: "How long one call may take. A call that takes longer is stopped and rejected.", Example: "\"120s\""},
	{Path: "judge.exec.parallel", Type: "integer", Default: "1", Required: "no", Allowed: "a whole number from 1 to 8",
		Error:       "must be a whole number from 1 to 8, not 0",
		Description: "How many calls to the command may run at once: `cairn grade` for one document, `cairn calibrate` for one type. The first call runs alone, and the first call of each other shared prompt prefix (a section, a calibration case) finishes before the rest with that prefix start, so a provider can cache the prefix; then up to this many go out. What is printed and stored keeps the contract's order whatever order the calls finish in. Documents are still graded one after another.", Example: "4"},
	{Path: "judge.llm", Type: keys.Table, Description: "A provider and a pinned model."},
	{Path: "judge.llm.provider", Type: "string", Default: "none", Required: "yes, when `[judge.llm]` is given", Allowed: "a provider name",
		Error:       "is required",
		Description: "The model provider.", Example: "\"example-provider\""},
	{Path: "judge.llm.model", Type: "string", Default: "none", Required: "yes, when `[judge.llm]` is given", Allowed: "a model identifier",
		Error:       "is required: the pinned model",
		Description: "The pinned model, so a grade is repeatable.", Example: "\"pinned-model-name\""},
}
