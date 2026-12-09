package rule

import (
	"slices"

	"github.com/rfizzle/cairn/internal/contract"
	"github.com/rfizzle/cairn/internal/keys"
)

// ContractReference is the page docs/reference/contract.md. The contract
// package owns the file-level keys, the criterion keys and the prose about
// merging; this package owns the keys of the items a rule builder reads, so
// the page is assembled here, where both are visible. A test compares each
// table with what the builders accept and feeds each example to validate.
var ContractReference = keys.Page{
	File:     "docs/reference/contract.md",
	Title:    "Reference: contracts",
	Lead:     contract.Lead,
	Rules:    contract.Rules,
	Sections: slices.Concat(contract.Sections, sections),
	Keys:     slices.Concat(contract.FileKeys, Keys, contract.CriterionKeys),
	Examples: contract.Examples,
}

var sections = []keys.Section{
	{Title: "Rule types", Body: `A ` + "`[[rule]]`" + ` names its kind of check with ` + "`type`" + `. Each type reads its own keys, listed under "Keys" below, and every other key is an error: ` + "`unknown key for this kind of rule`" + `.

| Type | What it checks | Keys it reads |
|------|----------------|---------------|
| ` + "`header`" + ` | One leading ` + "`<!-- Key: value -->`" + ` comment. Fields found elsewhere do not count. | ` + "`key`, `required`, `pattern`, `position`" + ` |
| ` + "`section`" + ` | H2 sections: present, absent, not empty, in order. | ` + "`match`, `required`, `forbidden`, `empty`, `order`" + ` |
| ` + "`pattern`" + ` | A regular expression over the body, one section or each line, or the length of paragraphs. | ` + "`scope`, `find`, `forbid`, `max`, `code`" + ` |
| ` + "`field`" + ` | One metadata field, as the packs' sources supply it: present, matching, a date, one of a list. | ` + "`field`, `required`, `pattern`, `format`, `values`" + ` |
| ` + "`link`" + ` | Links and edges against the model. | ` + "`check`" + ` |
| ` + "`unique`" + ` | A value that no other document holds. | ` + "`field`" + ` |
| ` + "`exec`" + ` | Anything else: a program of your own. | ` + "`command`, `timeout`" + `, and any key you add |

A ` + "`[metadata]`" + ` entry is a ` + "`field`" + ` rule written short: the field name is the id, and ` + "`field`" + ` is not written. A ` + "`[[section]]`" + ` is a ` + "`section`" + ` rule that also names the section so other items can refer to it by id: ` + "`order`" + ` lists section ids, and ` + "`scope = \"sections:<id>\"`" + ` limits a pattern to one section. A ` + "`[[header]]`" + ` appears in pack files and is a ` + "`header`" + ` rule.`},

	{Title: "Exec rules", Body: `An ` + "`exec`" + ` rule runs a program once for each document. There is no shell: ` + "`command`" + ` is the program and its arguments as a list. A relative program path that has a slash is read from the repository root. The program runs in the repository root with a minimal environment (` + "`PATH`" + `).

The program reads one JSON request on stdin and writes one JSON response on stdout.

` + "```json" + `
{ "schema": "cairn.exec.request/1",
  "doc":  { "path": "Standards/Logging.md", "text": "..." },
  "rule": { "id": "term-list", "params": { "banned": ["foo"] } } }
` + "```" + `

` + "```json" + `
{ "schema": "cairn.exec.response/1",
  "findings": [
    { "message": "The term \"foo\" is banned.", "line": 12, "section": "Requirements",
      "matched_text": "foo", "fix": "use \"bar\"" } ] }
` + "```" + `

- Every key of the rule other than the keys in the table below goes to the program as ` + "`rule.params`" + `.
- Exit code 0 with a response means the findings in it. A non-zero exit, a timeout, or output that is not a response is one finding named ` + "`exec-failed`" + ` at the rule's bar, with the first line of stderr.
- ` + "`timeout`" + ` is a Go duration such as ` + "`\"20s\"`" + `. The default is 30 seconds.`},
}

// common returns the rows of the keys every item may have. The metadata
// entries have no id: the field name is the id.
func common(prefix string, withID bool) []keys.Key {
	var out []keys.Key
	if withID {
		out = append(out, keys.Key{Path: prefix + ".id", Type: "string", Default: "none", Required: "yes",
			Allowed:     "lower case letters, digits, hyphens and underscores, starting with a letter",
			Error:       "is required\n\"x\" is not an item id (lower case letters, digits, hyphens and underscores)\n" + prefix + " \"x\" is defined twice in this file\n\"x\" is both disabled and defined in this file",
			Description: "The item's name. A later layer that uses the same kind and id replaces this item.", Example: "\"requirement-level-case\""})
	}
	return append(out,
		keys.Key{Path: prefix + ".bar", Type: "string", Default: "none", Required: "yes", Allowed: "a bar name from the model, or `none`",
			Error:       "is required: a bar name from the model, or \"none\" for an advisory item\n\"x\" is not a bar in the model, and not \"none\"",
			Description: "The lowest bar the item must pass. `none` makes it advisory.", Example: "\"structure\""},
		keys.Key{Path: prefix + ".level", Type: "string", Default: "\"error\", or \"note\" when bar is none", Required: "no", Allowed: "error, warning or note",
			Error:       "\"x\" is not error, warning or note",
			Description: "How a finding of this item is reported. Not in the item hash.", Example: "\"warning\""},
		keys.Key{Path: prefix + ".message", Type: "string", Default: "none", Required: "no", Allowed: "any text",
			Error:       "must be a string",
			Description: "Text put before the finding's own sentence, to say why the item exists. Not in the item hash.", Example: "\"Write requirement levels in capitals.\""},
		keys.Key{Path: prefix + ".fix", Type: "string", Default: "none", Required: "no", Allowed: "any text",
			Error:       "must be a string",
			Description: "Replaces the suggested fix of a finding. Not in the item hash.", Example: "\"write MUST, SHOULD or MAY\""},
		keys.Key{Path: prefix + ".description", Type: "string", Default: "none", Required: "no", Allowed: "any text",
			Error:       "must be a string",
			Description: "A note for people who read the contract. Not in the item hash.", Example: "\"Agreed in the March review.\""},
	)
}

func key(path, typ, def, required, allowed, errs, desc, example string) keys.Key {
	return keys.Key{Path: path, Type: typ, Default: def, Required: required, Allowed: allowed, Error: errs, Description: desc, Example: example}
}

// Keys is the table of every key an item of a contract holds, apart from the
// keys of [contract], [authoring] and [[criterion]], which the contract
// package owns.
var Keys = slices.Concat(metadataKeys, sectionKeys, ruleKeys, headerKeys)

// withCommon puts the common rows after the first n rows, which are the
// table's own rows, so id and bar head every table.
func withCommon(n int, rows, c []keys.Key) []keys.Key {
	return slices.Concat(rows[:n], c, rows[n:])
}

var metadataKeys = withCommon(2, []keys.Key{
	{Path: "metadata", Type: keys.Table, Description: "One entry for each metadata field a document must carry. An entry is a rule on that field, so the keys are those of a `field` rule without `field` and without `id`: the field name is the id. Write `[metadata.<name>]` or `<name> = { ... }` under `[metadata]`."},
	{Path: "metadata.<name>", Type: keys.Table, Description: "One field. `<name>` is the field's name, and the id of the item.",
		Error: "a metadata field has no id key; the field name is the id"},
	key("metadata.<name>.required", "boolean", "false", "no", "true or false", "must be true or false",
		"The field must be present and not empty.", "true"),
	key("metadata.<name>.pattern", "string", "none", "no", "an RE2 regular expression", "a regular expression error, for example `missing closing )`",
		"The value must match.", "'^\\d+\\.\\d+$'"),
	key("metadata.<name>.format", "string", "none", "no", "`YYYY-MM-DD`", "\"x\" is not a known format; the one format is YYYY-MM-DD",
		"The value must be a real calendar date in this form.", "\"YYYY-MM-DD\""),
	key("metadata.<name>.values", "string or list of string", "none", "no", "one or more values, compared exactly", "lists no value",
		"The value must be one of these.", "[\"draft\", \"approved\"]"),
}, common("metadata.<name>", false))

var sectionKeys = withCommon(1, []keys.Key{
	{Path: "section", Type: keys.TableArray, Description: "A section the type names, so other items can refer to it by id. It takes the keys of a `section` rule, except `order`, and two more that the corpus reads."},
	key("section.match", "string or list of string", "none", "yes", "a heading, or a list of aliases; compared without regard to case or surrounding space", "is required: the heading of the section, or a list of aliases\nnames no heading",
		"The H2 heading of the section. Give aliases when documents write it differently.", "[\"Requirements\", \"Rules\"]"),
	key("section.required", "boolean", "false", "no", "true or false", "must be true or false\na section cannot be both required and forbidden",
		"The document must have this section.", "true"),
	key("section.forbidden", "boolean", "false", "no", "true or false", "must be true or false\na section cannot be both required and forbidden",
		"The document must not have this section.", "false"),
	key("section.empty", "boolean", "true", "no", "true or false; false means a matched section must have a body", "must be true or false",
		"Set false to say a section that is present must not be empty.", "false"),
	key("section.authoritative", "boolean", "false", "no", "true or false", "must be true or false",
		"The section's text is what a dependent document is pinned to: a change in it makes dependents suspect.", "true"),
	key("section.derivation", "boolean", "false", "no", "true or false", "must be true or false",
		"A link in this section is a `derives` edge: the document follows from what it links.", "true"),
}, common("section", true))

var ruleKeys = slices.Concat([]keys.Key{
	{Path: "rule", Type: keys.TableArray, Description: "A deterministic check. The keys here are common to every type. The section for each `type` below lists the rest. An item of a pack's `[[rule]]` takes the same keys."},
	key("rule.type", "string", "none", "yes", "header, section, pattern, field, link, unique or exec", "is required\n\"x\" is not a rule type: header, section, pattern, field, link, unique or exec",
		"The kind of check; it decides which other keys are read.", "\"pattern\""),
}, common("rule", true), headerParams, sectionParams, patternParams, fieldParams, linkParams, uniqueParams, execParams)

var headerParams = []keys.Key{
	{Path: "rule.header", Type: keys.Table, Heading: "[[rule]] with type = \"header\"", Description: "Checks one of the leading `<!-- Key: value -->` comments of the document, and only those."},
	key("rule.header.key", "string", "none", "yes", "the comment's key, compared exactly", "is required\nmust be a string",
		"Which header comment to check.", "\"Owner\""),
	key("rule.header.required", "boolean", "false", "no", "true or false", "must be true or false",
		"The header must be present.", "true"),
	key("rule.header.pattern", "string", "none", "no", "an RE2 regular expression", "a regular expression error, for example `missing closing )`",
		"The header's value must match.", "'^\\d+$'"),
	key("rule.header.position", "integer", "none", "no", "a whole number of at least 1", "must be a whole number of at least 1",
		"The place of the header among the leading comments, counting from 1.", "1"),
}

var sectionParams = []keys.Key{
	{Path: "rule.section", Type: keys.Table, Heading: "[[rule]] with type = \"section\"", Description: "Checks H2 sections. With no `match`, `empty = false` applies to every H2 section."},
	key("rule.section.match", "string or list of string", "none", "yes, when `required` or `forbidden` is true", "a heading, or a list of aliases; compared without regard to case or surrounding space", "is required when the rule says a section is required or forbidden\nnames no heading",
		"The sections the rule looks at.", "[\"Requirements\", \"Rules\"]"),
	key("rule.section.required", "boolean", "false", "no", "true or false", "must be true or false\na section cannot be both required and forbidden",
		"At least one section must match.", "true"),
	key("rule.section.forbidden", "boolean", "false", "no", "true or false", "must be true or false\na section cannot be both required and forbidden",
		"Every section that matches is a finding.", "true"),
	key("rule.section.empty", "boolean", "true", "no", "true or false; false means a matched section must have a body", "must be true or false",
		"Set false to make an empty section a finding.", "false"),
	key("rule.section.order", "list of string", "none", "no", "two or more ids of `[[section]]` items of any contract", "names fewer than two sections\n\"x\" names no [[section]] id of any contract",
		"The sections that are present must appear in this order.", "[\"summary\", \"requirements\"]"),
}

var patternParams = []keys.Key{
	{Path: "rule.pattern", Type: keys.Table, Heading: "[[rule]] with type = \"pattern\"", Description: "Matches a regular expression, or counts words, over a scope. Give exactly one of `find`, `forbid` and `max`.",
		Error: "a pattern rule takes exactly one of find, forbid and max"},
	key("rule.pattern.scope", "string", "\"body\"", "no", "`body` (each section after the H1), `line` (each line of the file, front matter and headings included) or `sections:<id>` (the sections of the `[[section]]` with that id)", "\"x\" is not body, line or sections:<id>\n\"x\" names no [[section]] id of any contract",
		"Where the rule looks.", "\"sections:requirements\""),
	key("rule.pattern.code", "boolean", "false", "no", "true or false", "must be true or false",
		"Match inside fenced code blocks too (``` or ~~~, any info string, closed by a matching fence or the end of the document). By default the lines of a fenced block and its fence lines match nothing, as the link scanner finds no link there, and a finding's line is still the line in the file. `max = { words = N }` counts paragraphs, which never hold fenced code, so `code` changes it only in the `line` scope. An indented code block is not a fence and is always matched. `applies_when.find` matches fenced code and takes no `code` key.", "true"),
	key("rule.pattern.find", "string", "none", "one of find, forbid, max", "an RE2 regular expression", "a regular expression error, for example `missing closing )`",
		"The scope must hold at least one match. A scope that is present and holds none is one finding. A scope with no section is not checked: use a `section` rule for that.", "'\\b(MUST|SHOULD|MAY)\\b'"),
	key("rule.pattern.forbid", "string", "none", "one of find, forbid, max", "an RE2 regular expression", "a regular expression error, for example `missing closing )`",
		"Every match in the scope is a finding.", "'(?i)\\bTODO\\b'"),
	key("rule.pattern.max", "inline table", "none", "one of find, forbid, max", "`{ words = N }` with N a whole number of at least 1", "must be a table with one key, words, a whole number of at least 1: max = { words = 100 }",
		"Every paragraph of the scope, or every line in the `line` scope, with more than N words is a finding.", "{ words = 120 }"),
}

var fieldParams = []keys.Key{
	{Path: "rule.field", Type: keys.Table, Heading: "[[rule]] with type = \"field\"", Description: "Checks one metadata field as the packs' metadata sources supply it. An absent or empty field passes unless `required` is true. A `[metadata]` entry is the short form."},
	key("rule.field.field", "string", "none", "yes", "a metadata field name", "is required\nmust be a string",
		"The field to check.", "\"owner\""),
	key("rule.field.required", "boolean", "false", "no", "true or false", "must be true or false",
		"The field must be present and not empty.", "true"),
	key("rule.field.pattern", "string", "none", "no", "an RE2 regular expression", "a regular expression error, for example `missing closing )`",
		"The value must match.", "'^\\d+\\.\\d+$'"),
	key("rule.field.format", "string", "none", "no", "`YYYY-MM-DD`", "\"x\" is not a known format; the one format is YYYY-MM-DD",
		"The value must be a real calendar date in this form.", "\"YYYY-MM-DD\""),
	key("rule.field.values", "string or list of string", "none", "no", "one or more values, compared exactly", "lists no value",
		"The value must be one of these.", "[\"draft\", \"approved\"]"),
}

var linkParams = []keys.Key{
	{Path: "rule.link", Type: keys.Table, Heading: "[[rule]] with type = \"link\"", Description: "Checks the links and edges of a document against the model. The tier rule and `may_reference` come from `cairn.toml`, not from the item. The model already adds one such rule for each `check` at the lowest bar; an item with the same id replaces it. A link to a file that is not a document, and a link no resolver reads, is not checked."},
	key("rule.link.check", "string", "none", "yes", "broken-link (a link names no document), ambiguous-link (a link names more than one), hierarchy-upward (a link goes to a later tier, or to a type `may_reference` does not list) or missing-derivation (a `must_reference` entry has no `derives` edge)", "is required\n\"x\" is not broken-link, ambiguous-link, hierarchy-upward, missing-derivation",
		"Which check to run. The implied rule of each check has the same id as the check.", "\"broken-link\""),
}

var uniqueParams = []keys.Key{
	{Path: "rule.unique", Type: keys.Table, Heading: "[[rule]] with type = \"unique\"", Description: "Reports a value that more than one document holds. A document with no value is not checked, and values are compared exactly."},
	key("rule.unique.field", "string", "none", "yes", "`h1` or `metadata:<field>`", "is required\n\"x\" is not h1 or metadata:<field>",
		"The value that must be unique.", "\"metadata:id\""),
}

var execParams = []keys.Key{
	{Path: "rule.exec", Type: keys.Table, Heading: "[[rule]] with type = \"exec\"", Description: "Runs a program of your own: see \"Exec rules\" above. Any key that is not listed here is passed to the program as a parameter, so an exec rule has no unknown keys."},
	key("rule.exec.command", "list of string", "none", "yes", "the program, then its arguments; no element is empty; written as a list, never one string", "is required: the command and its arguments as a list, run without a shell\nmust be a list of non-empty strings\nmust be a list, not a string: the command runs without a shell",
		"The command to run.", "[\"scripts/check-terms.sh\", \"--strict\"]"),
	key("rule.exec.timeout", "string", "\"30s\"", "no", "a positive Go duration", "\"x\" is not a positive duration such as \"20s\"",
		"How long the command may run before it counts as failed.", "\"20s\""),
}

var headerKeys = withCommon(1, []keys.Key{
	{Path: "header", Type: keys.TableArray, Description: "Used in a pack file only: a `header` rule written without `type`. It takes the keys of the `header` rule above, and the same common keys."},
	key("header.key", "string", "none", "yes", "the comment's key, compared exactly", "is required: the name of the header comment\nmust be a string",
		"Which header comment to check.", "\"Id\""),
	key("header.required", "boolean", "false", "no", "true or false", "must be true or false",
		"The header must be present.", "true"),
	key("header.pattern", "string", "none", "no", "an RE2 regular expression", "a regular expression error, for example `missing closing )`",
		"The header's value must match.", "'^\\d+$'"),
	key("header.position", "integer", "none", "no", "a whole number of at least 1", "must be a whole number of at least 1",
		"The place of the header among the leading comments, counting from 1.", "1"),
}, common("header", true))
