package calibration

import "github.com/rfizzle/cairn/internal/keys"

// Reference is the page docs/reference/calibration.md, generated from Keys. A
// test compares Keys with the decoder and feeds each example to Parse.
var Reference = keys.Page{
	File:  "docs/reference/calibration.md",
	Title: "Reference: calibration files",
	Lead: "A calibration file is a type's labelled set: documents and passages a person has marked pass or fail for one criterion. " +
		"It is the file `" + Dir + "/<type>.toml`, one for each type, written by a person; Cairn reads it and never writes it. " +
		"`cairn calibrate <type>` grades every example through the configured judge, and prints how often the judge agreed with the labels. The anchors of a criterion are not graded: an anchor describes a passing or a failing document and is not one. " +
		"Run `cairn validate` after writing one: it reports every problem in one run.",
	Rules: []string{
		"The file is optional. Calibration is opt-in and silent until a file exists: a type with no file is graded with no word about calibration, and `calibrate` on it makes no call and exits 1.",
		"`calibrate` prints the `calibrated_with` value only when the run covered every criterion of the type, no call was rejected, and the examples sent hold at least one labelled `pass` and one labelled `fail`; otherwise it withholds the value with the reason, and exits 1 when the set is below that minimum. " +
			"The value certifies that the set was measured whole with that judge under those prompts, not that the judge is accurate, nor how many criteria have an example: the report prints the agreement and the count of criteria with none, and the person who pastes the value accepts them.",
		"`calibrated_with` names the judge and the prompt hash of the whole-document prompt; a type with a criterion that names a section adds the hash of the section prompt after it, since such a criterion is graded under that prompt. " +
			"A file whose `calibrated_with` differs from the judge (`judge.exec.model`) and the prompt hashes `grade` would use makes `grade` refuse that type, with exit 2, until the owner runs `cairn calibrate <type>` and pastes its last line into the file. `grade --uncalibrated` proceeds and records `uncalibrated` in the reason of each `grade` event. A judge with no `judge.exec.model` cannot be compared, so it is refused the same way.",
		"An example is a document or a passage, never both. A document example names its `path` and the `content_hash` it was labelled at; when the document's content changes, `calibrate` lists the example as stale and skips it, so a label is never applied to text nobody read. A text example carries its passage in `text`.",
		"`cairn grade <path> --override <criterion>=pass` (or `=fail`) prints the `[[example]]` block for the content it was made on; paste it here to add the override to the labelled set. `calibrate` lists every override that has no matching example (same path, criterion and content hash).",
		"For a criterion that names a section, a text example is sent as that section, under its heading and the section prompt; a document example is graded on that section of the document, and is listed as stale and skipped when the document lacks it.",
		"Every criterion of an example must be a criterion of the type's contract. A `path` that does not exist is a warning.",
		"A rate is stated only for a class (labelled pass, or labelled fail) of five or more examples. Below five, `calibrate` prints the count and the words \"too few to state a rate\". A judge answer of `unknown` is counted on its own: it is in the class, but it is not an agreement.",
		"An unknown key is an error: `unknown key`. A value that is not a string is an error: `expected a string`.",
	},
	Keys: Keys,
	Examples: []keys.Example{
		{
			Title: "A labelled set",
			Intro: "One document labelled at a revision, and one passage written to fail.",
			Body: `[calibration]
type            = "principle"
calibrated_with = "example-judge@2026-12 sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

[[example]]
criterion    = "names-cost"
path         = "Principles/Least-Privilege.md"
content_hash = "sha256:89abcdef0123456789abcdef0123456789abcdef0123456789abcdef01234567"
expect       = "pass"
by           = "Platform Team"
date         = "2026-12-09"
note         = "names maintenance effort and setup time"

[[example]]
criterion = "names-cost"
text      = "Following this principle has no downside; every team benefits from it."
expect    = "fail"
by        = "Platform Team"
date      = "2026-12-09"
`,
		},
	},
}

// Keys is the table of every key a calibration file holds.
var Keys = []keys.Key{
	{Path: "calibration", Type: keys.Table, Description: "The file's own settings."},
	{Path: "calibration.type", Type: "string", Default: "none", Required: "yes", Allowed: "the file name without `.toml`",
		Error:       "is required: the type the file labels, \"x\"\n\"x\" does not match the file name; expected \"y\"",
		Description: "The type the file labels.", Example: "\"principle\""},
	{Path: "calibration.calibrated_with", Type: "string", Default: "\"\": not calibrated", Required: "no", Allowed: "`<name>@<version> sha256:<prompt hash>`, then ` sha256:<section prompt hash>` for a type with a criterion that names a section, as the last line of `cairn calibrate` prints it",
		Error:       "\"x\" is not \"<name>@<version> sha256:<prompt hash>\", with the section prompt hash after it for a type with a section criterion: paste the last line cairn calibrate printed",
		Description: "The judge and the prompt hashes of the calibration the owner accepted. `grade` refuses the type while any of its own differ.", Example: "\"example-judge@2026-12 sha256:0123...\""},
	{Path: "example", Type: keys.TableArray, Description: "One labelled case: a criterion, the verdict a person expects, and a document or a passage."},
	{Path: "example.criterion", Type: "string", Default: "none", Required: "yes", Allowed: "the id of a criterion of the type's contract",
		Error:       "is required: the id of a criterion of the type's contract\n\"x\" is not a criterion id\n\"x\" is not a criterion of the contract of type \"t\"",
		Description: "The criterion the example is labelled for.", Example: "\"names-cost\""},
	{Path: "example.path", Type: "string", Default: "none", Required: "this or `text`", Allowed: "a root-relative path with forward slashes",
		Error:       "\"x\" is not a root-relative path with forward slashes\nan example has path or text, not both\nan example needs path and content_hash, or text",
		Description: "The document labelled.", Example: "\"Principles/Least-Privilege.md\""},
	{Path: "example.content_hash", Type: "string", Default: "none", Required: "yes with `path`; not allowed with `text`", Allowed: "a content hash",
		Error:       "is required with path: the content that was labelled, as grade --override prints it\n\"x\" is not sha256: and 64 lower case hexadecimal characters\ngoes with path; a text example is its own content",
		Description: "The content of the document when it was labelled. A different current content makes the example stale.", Example: "\"sha256:89ab...\""},
	{Path: "example.text", Type: "string", Default: "none", Required: "this or `path`", Allowed: "any text that is not blank",
		Error:       "may not be blank",
		Description: "A passage labelled in place of a document: a failure the library does not hold, for example.", Example: "\"Following this principle has no downside.\""},
	{Path: "example.expect", Type: "string", Default: "none", Required: "yes", Allowed: "`pass` or `fail`",
		Error:       "is required: pass or fail\n\"x\" is not pass or fail\n\"n/a\" is not accepted: the words are pass and fail. Calibration measures the judge, which never answers n/a, and a criterion's applies_when pattern is tested by validate",
		Description: "The verdict the person expects. `n/a` is an error: calibration measures the judge, which never answers it, and a case the criterion does not apply to is listed and not sent.", Example: "\"pass\""},
	{Path: "example.by", Type: "string", Default: "none", Required: "yes", Allowed: "a name",
		Error:       "is required: who labelled the example",
		Description: "Who labelled it.", Example: "\"Platform Team\""},
	{Path: "example.date", Type: "string", Default: "none", Required: "no", Allowed: "YYYY-MM-DD",
		Error:       "\"x\" is not YYYY-MM-DD",
		Description: "The day it was labelled.", Example: "\"2026-12-09\""},
	{Path: "example.note", Type: "string", Default: "none", Required: "no", Allowed: "any text",
		Description: "Why the label is what it is.", Example: "\"names maintenance effort and setup time\""},
}
