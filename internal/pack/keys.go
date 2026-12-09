package pack

import "github.com/rfizzle/cairn/internal/keys"

// Reference is the page docs/reference/pack.md, generated from Keys. A test
// compares Keys with the decoder and feeds each example to validate.
var Reference = keys.Page{
	File:  "docs/reference/pack.md",
	Title: "Reference: packs",
	Lead: "A pack is for a repository whose documents follow a format of their own: metadata kept in a table, links written by id, a header comment at the top. " +
		"**Most repositories need no pack.** Without one, metadata comes from front matter, links are standard Markdown links, and `cairn.toml` and the contracts are all there is. " +
		"A pack is the file `" + Dir + "/<name>/pack.toml`, and the model turns it on with `corpus.packs = [\"<name>\"]`. " +
		"It holds data only and runs no code. Run `cairn validate` after writing one: it reports every problem in one run.",
	Rules: []string{
		"The folder name, the entry in `corpus.packs` and `pack.name` are the same name. A pack that is listed and missing is an error: `pack file not found`.",
		"A pack has four jobs: it reads extra link syntax (`links`), maps a link target to a document (`resolver`), supplies metadata fields (`metadata.source`) and adds rules to every type's contract (`header`, `rule`).",
		"Packs listed later in `corpus.packs` layer over earlier ones. Pack rules and headers join the contract merge after `universal.toml` and before the tier file; see [contract.md](contract.md).",
		"Resolvers are tried in file order. The first resolver whose `match` fits the link target and finds a document wins. A resolver whose `match` fits but finds nothing makes the link broken.",
		"Metadata sources are tried in file order. For each field, the first source that yields it wins.",
		"Every `[[header]]` and `[[rule]]` takes the keys of the same item in [contract.md](contract.md); an `exec` rule is checked for shape and run only by `check`.",
		"Regular expressions use the RE2 dialect of the Go standard library: no lookaround and no backreferences. Write them in single quotes so a backslash needs no escape.",
		"An unknown key is an error: `unknown key`. A field label or a regular expression that is empty is an error too.",
	},
	Sections: []keys.Section{
		{Title: "Metadata sources", Body: "A source supplies named fields of a document. The field names are yours: the contract's `[metadata]` entries and `field` rules, and `[lifecycle]` in `cairn.toml`, read them by name. A source yields only the fields it finds, and an empty value is no value.\n\n" +
			"| Kind | Reads | `fields` |\n|------|-------|----------|\n" +
			"| `front_matter` | The flat `key: value` lines between two `---` lines at the top of the file. Every key found is a field, named as it is written. Nested values and lists are skipped. | not allowed |\n" +
			"| `header_comments` | The leading `<!-- Key: value -->` comments. Keys compare without regard to case. | field name = key, or a list of keys to try |\n" +
			"| `table` | A table under an H2 heading. `key_value` reads the second cell of the row whose first cell is the label. `header_row` reads the first row under the column whose title is the label, which is the newest row of a history table. `auto` chooses `header_row` when the first row holds a label. | field name = label, or a list of labels to try |\n" +
			"| `regex` | The text of the file, or its first lines. Group 1 of the expression is the value; with no group, the whole match. | field name = one regular expression |\n\n" +
			"The four sources, as one `pack.toml` would write them, with the text each one reads:\n\n" +
			"```toml\n[[metadata.source]]\nkind = \"front_matter\"            # reads: version: 1.2\n\n" +
			"[[metadata.source]]\nkind   = \"header_comments\"         # reads: <!-- Owner: Platform Team -->\nfields = { owner = \"Owner\" }\n\n" +
			"[[metadata.source]]\nkind    = \"table\"                   # reads: | Version | Date | in a table under \"## Revision history\"\nheading = [\"Revision history\"]\nlayout  = \"header_row\"\nfields  = { version = \"Version\", last_updated = [\"Date\", \"Updated\"] }\n\n" +
			"[[metadata.source]]\nkind   = \"regex\"                   # reads: **Status:** approved\nscope  = \"first_lines:40\"\nfields = { status = '(?m)^\\*\\*Status:\\*\\*\\s*(.+?)\\s*$' }\n```\n"},
		{Title: "Resolvers", Body: "A resolver maps the target of a link to a document. A standard Markdown link to a path needs none. A resolver is for a target that is not a path.\n\n" +
			"- `match` is a regular expression on the link target. Group 1 is the key to look up; with no group, the whole match.\n" +
			"- `lookup` names the index to look in: `path`, `h1` (the document's first heading) or `metadata:<field>` (a field a metadata source supplies).\n" +
			"- A target that finds two documents is an ambiguous link, and one that finds none is a broken link.\n\n" +
			"Two resolvers, one for ids and one for titles:\n\n" +
			"```toml\n[[resolver]]\nmatch  = '^doc:(\\d+)$'      # [Logging](doc:42) looks for a document whose id field is 42\nlookup = \"metadata:id\"\n\n" +
			"[[resolver]]\nmatch     = '^([^/:]+)$'     # [[Logging]] looks for a document titled Logging\nlookup    = \"h1\"\nfold_case = true\n```\n"},
	},
	Keys:       Keys,
	ErrorsLead: "The message each key gives when its value is wrong. `validate` prints it as `file:line: key: message`. A pack that fails to load stops the stages that need it.",
	Examples: []keys.Example{
		{
			Title: "Minimal pack",
			Intro: "A pack named `notes` that reads an owner from a header comment and requires it. It is turned on with `corpus.packs = [\"notes\"]`.",
			Body: `# File: .cairn/packs/notes/pack.toml
[pack]
name = "notes"

[[metadata.source]]
kind   = "header_comments"
fields = { owner = "Owner" }

[[rule]]
id       = "owner-required"
type     = "field"
field    = "owner"
required = true
bar      = "structure"
`,
		},
		{
			Title: "Larger pack",
			Intro: "A pack named `notes` with link syntax, two resolvers, the four metadata source kinds, a header rule and three rules.",
			Body:  largeExample,
		},
	},
}

const largeExample = `# File: .cairn/packs/notes/pack.toml
[pack]
name        = "notes"
description = "Front matter, id links and revision tables of the example handbook."

[links]
wikilinks = true

[[resolver]]
match  = '^doc:(\d+)$'
lookup = "metadata:id"

[[resolver]]
match     = '^([^/:]+)$'
lookup    = "h1"
fold_case = true

[[metadata.source]]
kind = "front_matter"

[[metadata.source]]
kind   = "header_comments"
fields = { id = "Id", owner = "Owner" }

[[metadata.source]]
kind    = "table"
heading = ["Revision history"]
layout  = "auto"
fields  = { version = "Version", last_updated = ["Updated", "Date"] }

[[metadata.source]]
kind   = "regex"
scope  = "first_lines:40"
fields = { status = '(?m)^\*\*Status:\*\*\s*(.+?)\s*$' }

[[header]]
id      = "id-header-format"
key     = "Id"
pattern = '^\d+$'
bar     = "structure"
message = "An Id header must be a number."

[[rule]]
id       = "owner-required"
type     = "field"
field    = "owner"
required = true
bar      = "structure"
message  = "Every document names its owner."

[[rule]]
id      = "title-link-syntax"
type    = "pattern"
scope   = "body"
forbid  = '\[\['
bar     = "none"
message = "Link by document id, not by title."

[[rule]]
id      = "banned-terms"
type    = "exec"
command = ["scripts/check-terms.sh"]
timeout = "20s"
bar     = "structure"
`

// Keys is the table of every key a pack file takes. A row is a key, or a table
// when its Type is keys.Table or keys.TableArray.
var Keys = []keys.Key{
	{Path: "pack", Type: keys.Table, Description: "The pack's own settings."},
	{Path: "pack.name", Type: "string", Default: "none", Required: "yes", Allowed: "the name of the pack's folder: lower case letters, digits and hyphens",
		Error:       "is required\n\"x\" does not match the pack's folder; expected \"y\"",
		Description: "The pack's name, written down so a moved folder is noticed.", Example: "\"notes\""},
	{Path: "pack.description", Type: "string", Default: "none", Required: "no", Allowed: "any text",
		Description: "What the pack is for, in a sentence.", Example: "\"Id links and revision tables.\""},

	{Path: "links", Type: keys.Table, Description: "Extra link syntax the scanner reads in every document. Standard `[text](target)` links are always read."},
	{Path: "links.wikilinks", Type: "boolean", Default: "false", Required: "no", Allowed: "true or false",
		Description: "Read `[[Target]]` and `[[Target|alias]]` as links to `Target`.", Example: "true"},

	{Path: "resolver", Type: keys.TableArray, Description: "Maps the target of a link to a document. Tried in file order; the first that matches and finds a document wins. Read \"Resolvers\" above."},
	{Path: "resolver.match", Type: "string", Default: "none", Required: "yes", Allowed: "an RE2 regular expression on the link target; group 1 is the key",
		Error:       "is required: a regular expression on the link target\na regular expression error, for example `missing closing )`",
		Description: "Which link targets this resolver reads.", Example: "'^doc:(\\d+)$'"},
	{Path: "resolver.lookup", Type: "string", Default: "none", Required: "yes", Allowed: "`path`, `h1` or `metadata:<field>`",
		Error:       "is required: path, h1 or metadata:<field>\n\"x\" is not path, h1 or metadata:<field>",
		Description: "The index the key is looked up in.", Example: "\"metadata:id\""},
	{Path: "resolver.fold_case", Type: "boolean", Default: "false", Required: "no", Allowed: "true or false",
		Error:       "must be true or false",
		Description: "Compare the key with the index without regard to case.", Example: "true"},

	{Path: "metadata", Type: keys.Table, Description: "Where a document's metadata fields come from. Only `metadata.source` is a key of a pack; the fields to check are the contract's `[metadata]`."},
	{Path: "metadata.source", Type: keys.TableArray, Description: "A metadata source. Tried in file order; the first source that yields a field wins for that field. Read \"Metadata sources\" above."},
	{Path: "metadata.source.kind", Type: "string", Default: "none", Required: "yes", Allowed: "front_matter, header_comments, table or regex",
		Error:       "\"x\" is not front_matter, header_comments, table or regex",
		Description: "The kind of source. It decides which other keys are read.", Example: "\"table\""},

	{Path: "metadata.source.front_matter", Type: keys.Table, Heading: "[[metadata.source]] with kind = \"front_matter\"", Description: "Reads every flat `key: value` line of the front matter. It takes no other key.",
		Error: "unknown key for a front_matter source"},

	{Path: "metadata.source.header_comments", Type: keys.Table, Heading: "[[metadata.source]] with kind = \"header_comments\"", Description: "Reads leading `<!-- Key: value -->` comments."},
	{Path: "metadata.source.header_comments.fields", Type: "table of field name to key", Default: "none", Required: "yes", Allowed: "field name = a key, or a list of keys to try in order; no empty key",
		Error:       "is required: field name = what it is called in the document\nmust be a table of field name = label\nnames no field\n<field>: label is empty\n<field>: labels must be non-empty strings\n<field>: label list is empty\n<field>: must be a label or a list of labels",
		Description: "The fields to read, and what each is called in the comment.", Example: "{ id = \"Id\", owner = \"Owner\" }"},

	{Path: "metadata.source.table", Type: keys.Table, Heading: "[[metadata.source]] with kind = \"table\"", Description: "Reads a Markdown table under an H2 heading."},
	{Path: "metadata.source.table.heading", Type: "string or list of string", Default: "none", Required: "yes", Allowed: "an H2 heading, or a list of aliases; compared without regard to case",
		Error:       "is required: the H2 heading, or a list of aliases, of the table's section\nmust be a heading or a list of headings",
		Description: "The section that holds the table.", Example: "[\"Revision history\"]"},
	{Path: "metadata.source.table.layout", Type: "string", Default: "\"auto\"", Required: "no", Allowed: "key_value, header_row or auto",
		Error:       "<value> is not key_value, header_row or auto",
		Description: "How the table is read: label and value in a row, or labels in the first row and the newest row under them.", Example: "\"header_row\""},
	{Path: "metadata.source.table.fields", Type: "table of field name to label", Default: "none", Required: "yes", Allowed: "field name = a label, or a list of labels to try in order; no empty label",
		Error:       "is required: field name = what it is called in the document\nmust be a table of field name = label\nnames no field\n<field>: label is empty\n<field>: labels must be non-empty strings\n<field>: label list is empty\n<field>: must be a label or a list of labels",
		Description: "The fields to read, and what each is called in the table.", Example: "{ version = \"Version\", last_updated = [\"Updated\", \"Date\"] }"},

	{Path: "metadata.source.regex", Type: keys.Table, Heading: "[[metadata.source]] with kind = \"regex\"", Description: "Reads a field with a regular expression."},
	{Path: "metadata.source.regex.scope", Type: "string", Default: "\"all\"", Required: "no", Allowed: "`all`, or `first_lines:<N>` with N a whole number above zero",
		Error:       "<value> is not first_lines:<N> or all\nfirst_lines needs a count above zero",
		Description: "How much of the file is searched.", Example: "\"first_lines:40\""},
	{Path: "metadata.source.regex.fields", Type: "table of field name to expression", Default: "none", Required: "yes", Allowed: "field name = one RE2 regular expression; group 1 is the value, or the whole match when there is no group",
		Error:       "is required: field name = what it is called in the document\n<field>: a regex field takes one expression\n<field>: a regular expression error, for example `missing closing )`\nnames no field",
		Description: "The fields to read.", Example: "{ status = '(?m)^\\*\\*Status:\\*\\*\\s*(.+?)\\s*$' }"},

	{Path: "header", Type: keys.TableArray, Description: "A header rule that joins the contract of every type: the check of one leading `<!-- Key: value -->` comment. Its keys are those of `[[header]]` in [contract.md](contract.md): `id`, `key`, `bar`, `required`, `pattern`, `position`, `message`, `fix`, `level` and `description`.",
		Error: "header.key: is required: the name of the header comment"},
	{Path: "rule", Type: keys.TableArray, Description: "A rule that joins the contract of every type. Its keys are those of `[[rule]]` in [contract.md](contract.md), which lists them for each `type`. An `exec` rule is checked here for the shape of `command` and `timeout`; it is run by `check`.",
		Error: "rule.command: is required: the command and its arguments as a list, run without a shell\nrule.command: every element must be a non-empty string\nrule.timeout: x is not a positive duration such as \"20s\""},
}
