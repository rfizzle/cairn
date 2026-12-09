package state

import "github.com/rfizzle/cairn/internal/keys"

// Reference is the page docs/reference/state.md, generated from Keys. A test
// compares Keys with the types' json tags, and feeds each example to Parse and
// checks that Marshal writes it back unchanged.
var Reference = keys.Page{
	File:  "docs/reference/state.md",
	Title: "Reference: state files",
	Lead: "**Cairn writes a state file. People and AIs do not write it, and do not edit it by hand.** " +
		"It records what a document has met: the bars attested, the upstream revisions pinned, the grades and overrides, and a history of every change. " +
		"This page is for a reader who meets a state file in a review, or who needs to know what a line in it means. " +
		"There is one JSON file for each attested or pinned document, at `" + Dir + "/<document path>.json`, so the files mirror the document tree. " +
		"`.json` is added to the whole name: `a.md` has `a.md.json`.",
	Rules: []string{
		"Only Cairn's own commands write a file: `attest`, `adopt`, `grade`, and the follow of a document that moved. To change a state, run the command that does it. A hand edit that lowers `bars.met` or removes an attestation without a `history` entry is blocked by `ci`.",
		"A verdict counts only for the content and the criterion it was made on. `check`, `attest`, `report` and `ci` read the verdicts whose key starts with the current content hash and the criterion's current item hash, and ignore the rest. Of those, the latest prompt and judge are read, and the majority of their runs decides: a tie is `unknown`. A stored `pass` whose quote is not found in the current text of the document reads as `unknown`, and so does a `fail` that quotes text not found there; `unknown` never passes a bar. An override for the current content decides before any verdict.",
		"The layout is fixed: UTF-8, LF line ends, two-space indent, keys sorted at every level, a trailing newline. Each record (an attestation, a pin, a verdict, an override, a history event) is one compact line with its keys sorted, so two branches that touch different records change different lines.",
		"Empty optional keys are left out of the file. A key the format does not define is an error that names its line: `unknown key`. A value of the wrong type is an error: `expected a string`, `expected an integer`, `expected an object` or `expected an array`.",
		"A file with no `hash_version`, or a `hash_version` of zero, is an error. A `hash_version` newer than the binary's is an error too: `written by a newer cairn`. An older one is read, and every hash stored in it counts as unknown.",
		"Dates are `YYYY-MM-DD`. Every hash is `sha256:` followed by 64 lower case hexadecimal characters.",
		"Two branches that attest different bars for one document conflict in git. Resolve the conflict like any other file, then run `cairn check` on the document.",
	},
	Keys:       Keys,
	ErrorsLead: "The message a state file gives when it cannot be read. A command prints it as `file:line: key: message`, with the dotted path of the key.",
	Lang:       "json",
	Examples: []keys.Example{
		{
			Title: "Minimal state file",
			Intro: "A document that has no bar met yet, but is recorded. The tool writes exactly this layout.",
			Body:  minimalExample,
		},
		{
			Title: "Larger state file",
			Intro: "A document that met `structure` by adoption and then `substance`, with one pin, one verdict and one override.",
			Body:  largeExample,
		},
	},
}

const minimalExample = `{
  "bars": {
    "met": ""
  },
  "content_hash": "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
  "hash_version": 1,
  "history": []
}
`

const largeExample = `{
  "bars": {
    "met": "substance",
    "structure": {"by":"adoption","content_hash":"sha256:1111111111111111111111111111111111111111111111111111111111111111","contract_items":{"rule:owner-required":"sha256:2222222222222222222222222222222222222222222222222222222222222222"},"date":"2026-11-27","tolerated":{"title-link-syntax":7}},
    "substance": {"by":"Platform Team","content_hash":"sha256:4444444444444444444444444444444444444444444444444444444444444444","contract_items":{"criterion:single-purpose":"sha256:7777777777777777777777777777777777777777777777777777777777777777","criterion:value-derivation":"sha256:3333333333333333333333333333333333333333333333333333333333333333","rule:owner-required":"sha256:2222222222222222222222222222222222222222222222222222222222222222"},"date":"2026-12-09","tolerated":{}}
  },
  "content_hash": "sha256:4444444444444444444444444444444444444444444444444444444444444444",
  "grades": {
    "value-derivation": {
      "sha256:4444444444444444444444444444444444444444444444444444444444444444/sha256:3333333333333333333333333333333333333333333333333333333333333333/sha256:6666666666666666666666666666666666666666666666666666666666666666/example-judge@2026-12/1": {"date":"2026-12-09","evidence":"Each requirement links its value.","note":"Every requirement names the value it serves.","transport":"exec","verdict":"pass"}
    }
  },
  "hash_version": 1,
  "history": [
    {"bar":"structure","by":"adoption","date":"2026-11-27","event":"attest","reason":"legacy"},
    {"by":"Platform Team","completion_tokens":80,"cost_usd":"0.0123","criterion":"value-derivation","date":"2026-12-09","event":"grade","judge":"example-judge@2026-12","prompt_tokens":1200},
    {"by":"Platform Team","criterion":"single-purpose","date":"2026-12-09","event":"override","reason":"a standard's scope is its purpose"},
    {"bar":"substance","by":"Platform Team","date":"2026-12-09","event":"attest"}
  ],
  "overrides": {
    "single-purpose": {"by":"Platform Team","content_hash":"sha256:4444444444444444444444444444444444444444444444444444444444444444","date":"2026-12-09","note":"a standard's scope is its purpose","verdict":"pass"}
  },
  "pins": {
    "Values/Small Reversible Changes.md": {"by":"Platform Team","confirmed":"2026-12-09","norm_hash":"sha256:5555555555555555555555555555555555555555555555555555555555555555","version":"1.3"}
  }
}
`

// Keys is the table of every key a state file holds. Paths use <name> for a
// key the tool chooses: a bar name, an upstream path, a criterion id. A row is
// a key, or an object when its Type is keys.Table or keys.TableArray. The
// Required column says whether the tool always writes the key.
var Keys = []keys.Key{
	{Path: "", Type: keys.Table, Heading: "Top level of the file", Description: "The keys of the file's one object. `bars`, `content_hash`, `hash_version` and `history` are always written."},
	{Path: "hash_version", Type: "integer", Default: "none", Required: "always written", Allowed: "a whole number from 1 up to the binary's own version",
		Error:       "missing or zero\nwritten by a newer cairn (hash_version N; this binary reads up to M)\nexpected an integer",
		Description: "The version of the hash functions that made every hash in the file.", Example: "1"},
	{Path: "content_hash", Type: "string", Default: "none", Required: "always written", Allowed: "a content hash",
		Error:       "expected a string",
		Description: "The content of the document when a command last wrote this file. A moved document is found again by it.", Example: "\"sha256:0123...\""},
	{Path: "bars", Type: keys.Table, Heading: "bars", Description: "The bars the document has met. The bar names sit beside `met`."},
	{Path: "bars.met", Type: "string", Default: "\"\"", Required: "always written", Allowed: "a bar name, or empty when no bar is met",
		Error:       "expected a string",
		Description: "The highest bar met. A higher bar includes the lower ones.", Example: "\"substance\""},
	{Path: "bars.<name>", Type: keys.Table, Heading: "bars.<name>", Description: "The attestation of one bar, one line. `<name>` is a bar of `bars.order`."},
	{Path: "bars.<name>.content_hash", Type: "string", Default: "none", Required: "always written", Allowed: "a content hash",
		Error: "expected a string", Description: "The content of the document when the bar was attested. A different current content is shown as \"attested at an earlier revision\".", Example: "\"sha256:1111...\""},
	{Path: "bars.<name>.contract_items", Type: "object of hash by item", Default: "{}", Required: "always written", Allowed: "`<kind>:<id>` = an item hash",
		Error: "expected an object", Description: "The item hash of every rule and criterion that was checked. It lets the ratchet tell a regression from a contract change.", Example: "{\"rule:owner-required\": \"sha256:2222...\"}"},
	{Path: "bars.<name>.date", Type: "string", Default: "none", Required: "always written", Allowed: "YYYY-MM-DD",
		Error: "expected a string", Description: "The day of the attestation.", Example: "\"2026-12-09\""},
	{Path: "bars.<name>.by", Type: "string", Default: "none", Required: "always written", Allowed: "a name",
		Error: "expected a string", Description: "Who attested. `adoption` for a document taken in by `adopt`.", Example: "\"Platform Team\""},
	{Path: "bars.<name>.tolerated", Type: "object of count by rule", Default: "{}", Required: "always written", Allowed: "a rule id = a whole number",
		Error: "expected an object\nexpected an integer", Description: "Findings accepted at attestation, per rule. Counts only shrink.", Example: "{\"title-link-syntax\": 7}"},

	{Path: "pins", Type: keys.Table, Heading: "pins", Description: "One pin for each upstream document this one is written against. Left out when empty."},
	{Path: "pins.<path>", Type: keys.Table, Heading: "pins.<path>", Description: "The pin of one upstream. `<path>` is the upstream's root-relative path."},
	{Path: "pins.<path>.version", Type: "string", Default: "left out", Required: "left out when empty", Allowed: "the upstream's version field",
		Error: "expected a string", Description: "The upstream's version when pinned.", Example: "\"1.3\""},
	{Path: "pins.<path>.norm_hash", Type: "string", Default: "none", Required: "always written", Allowed: "a norm hash",
		Error: "expected a string", Description: "The hash of the upstream's authoritative sections when pinned. A different current hash makes this document suspect.", Example: "\"sha256:5555...\""},
	{Path: "pins.<path>.commit", Type: "string", Default: "left out", Required: "left out when empty", Allowed: "a git commit id",
		Error: "expected a string", Description: "The upstream's last commit when pinned. Used only to show a diff.", Example: "\"3f9c2ab\""},
	{Path: "pins.<path>.confirmed", Type: "string", Default: "none", Required: "always written", Allowed: "YYYY-MM-DD",
		Error: "expected a string", Description: "The day the pin was made or confirmed.", Example: "\"2026-12-09\""},
	{Path: "pins.<path>.by", Type: "string", Default: "none", Required: "always written", Allowed: "a name",
		Error: "expected a string", Description: "Who confirmed.", Example: "\"Platform Team\""},
	{Path: "pins.<path>.note", Type: "string", Default: "left out", Required: "left out when empty", Allowed: "any text",
		Error: "expected a string", Description: "The reason given with the confirmation.", Example: "\"wording change only\""},
	{Path: "pins.<path>.deviation", Type: keys.Table, Heading: "pins.<path>.deviation", Description: "An intentional disagreement with the upstream. Left out when there is none."},
	{Path: "pins.<path>.deviation.reason", Type: "string", Default: "none", Required: "always written", Allowed: "any text",
		Error: "expected a string", Description: "Why the document differs.", Example: "\"the regional policy is stricter\""},
	{Path: "pins.<path>.deviation.by", Type: "string", Default: "none", Required: "always written", Allowed: "a name",
		Error: "expected a string", Description: "Who recorded it.", Example: "\"Platform Team\""},
	{Path: "pins.<path>.deviation.date", Type: "string", Default: "none", Required: "always written", Allowed: "YYYY-MM-DD",
		Error: "expected a string", Description: "The day it was recorded.", Example: "\"2026-12-09\""},

	{Path: "grades", Type: keys.Table, Heading: "grades", Description: "The stored verdict for each criterion, one for each content, item, prompt, judge and run it was graded at. Left out when empty."},
	{Path: "grades.<criterion>", Type: keys.Table, Heading: "grades.<criterion>", Description: "The verdicts of one criterion. `<criterion>` is its id."},
	{Path: "grades.<criterion>.<key>", Type: keys.Table, Heading: "grades.<criterion>.<key>", Description: "One verdict, one line. `<key>` is `<content_hash>/<item_hash>/<prompt_hash>/<judge>/<run>`: the content graded, the criterion's item hash, the prompt template's hash, the judge as `name@version`, and the run, a whole number from 1. A key of any other shape is ignored."},
	{Path: "grades.<criterion>.<key>.verdict", Type: "string", Default: "none", Required: "always written", Allowed: "pass, fail or unknown",
		Error: "expected a string", Description: "The grader's answer. Any other value reads as `unknown`.", Example: "\"pass\""},
	{Path: "grades.<criterion>.<key>.evidence", Type: "string", Default: "none", Required: "always written", Allowed: "a quote from the document, with comments and inline markup removed",
		Error: "expected a string", Description: "The passage the grader quoted, without its Markdown markup. Every command checks it again on read, after collapsing its whitespace: a `pass` whose quote is not in the current text reads as `unknown`, and so does a `fail` that quotes text not there. A quote written in the earlier normalised form, with its markup, is found too.", Example: "\"Each requirement links its value.\""},
	{Path: "grades.<criterion>.<key>.note", Type: "string", Default: "\"\"", Required: "always written", Allowed: "one line, at most 300 characters",
		Error: "expected a string", Description: "The grader's reason.", Example: "\"Every requirement names the value it serves.\""},
	{Path: "grades.<criterion>.<key>.transport", Type: "string", Default: "none", Required: "always written", Allowed: "the name of the way the grade was made",
		Error: "expected a string", Description: "How the grade reached Cairn.", Example: "\"exec\""},
	{Path: "grades.<criterion>.<key>.date", Type: "string", Default: "none", Required: "always written", Allowed: "YYYY-MM-DD",
		Error: "expected a string", Description: "The day of the grade.", Example: "\"2026-12-09\""},

	{Path: "overrides", Type: keys.Table, Heading: "overrides", Description: "A named decision that replaces the verdict of a criterion. Written by `cairn grade --override`. Left out when empty."},
	{Path: "overrides.<criterion>", Type: keys.Table, Heading: "overrides.<criterion>", Description: "The override of one criterion, one line. `<criterion>` is its id."},
	{Path: "overrides.<criterion>.verdict", Type: "string", Default: "none", Required: "always written", Allowed: "pass, fail, unknown or n/a",
		Error: "expected a string", Description: "The verdict that counts. `n/a` says the criterion does not apply to this content: it is met and left out of the score. Any other value reads as `unknown`.", Example: "\"pass\""},
	{Path: "overrides.<criterion>.content_hash", Type: "string", Default: "none", Required: "always written by `grade --override`", Allowed: "a content hash",
		Error: "expected a string", Description: "The content the override was made on. It counts only while the document has this content; after an edit the criterion is not graded again. An override without it counts for no content.", Example: "\"sha256:4444...\""},
	{Path: "overrides.<criterion>.by", Type: "string", Default: "none", Required: "always written", Allowed: "a name",
		Error: "expected a string", Description: "Who decided.", Example: "\"Platform Team\""},
	{Path: "overrides.<criterion>.date", Type: "string", Default: "none", Required: "always written", Allowed: "YYYY-MM-DD",
		Error: "expected a string", Description: "The day of the decision.", Example: "\"2026-12-09\""},
	{Path: "overrides.<criterion>.note", Type: "string", Default: "none", Required: "always written", Allowed: "one line, at most 300 characters",
		Error: "expected a string", Description: "The reason given with `--reason`.", Example: "\"the criterion does not apply to this document\""},

	{Path: "history[]", Type: keys.TableArray, Heading: "history[]", Description: "Every change to the file, oldest first, one line each. It is what lets CI tell a recorded lowering from a hand edit."},
	{Path: "history[].date", Type: "string", Default: "none", Required: "always written", Allowed: "YYYY-MM-DD",
		Error: "expected a string", Description: "The day of the event.", Example: "\"2026-12-09\""},
	{Path: "history[].event", Type: "string", Default: "none", Required: "always written", Allowed: "attest, lower, tolerate, grade, override, redo, confirm, deviate, adopt or move",
		Error: "expected a string", Description: "What happened. `redo` is written by `grade --redo` for each criterion whose stored runs it replaced, just before that criterion's `grade` event.", Example: "\"attest\""},
	{Path: "history[].bar", Type: "string", Default: "left out", Required: "left out when empty", Allowed: "a bar name",
		Error: "expected a string", Description: "The bar the event is about.", Example: "\"structure\""},
	{Path: "history[].criterion", Type: "string", Default: "left out", Required: "left out when empty", Allowed: "a criterion id",
		Error: "expected a string", Description: "The criterion of an `override` event, recorded or removed, of a `grade` event: `grade` writes one event for each criterion it stores a verdict for, and of a `redo` event.", Example: "\"single-purpose\""},
	{Path: "history[].by", Type: "string", Default: "none", Required: "always written", Allowed: "a name",
		Error: "expected a string", Description: "Who did it.", Example: "\"Platform Team\""},
	{Path: "history[].reason", Type: "string", Default: "left out", Required: "left out when empty", Allowed: "any text",
		Error: "expected a string", Description: "Why. For a `move`, the old path. For a `grade` made with `--uncalibrated`, `uncalibrated:` and the calibration the type's file names against the one the run used. For a `redo`, the `--reason` given, if any.", Example: "\"legacy\""},
	{Path: "history[].judge", Type: "string", Default: "left out", Required: "left out when empty", Allowed: "`name@version`, without `/` or whitespace",
		Error: "expected a string", Description: "The judge of a `grade` or `redo` event.", Example: "\"example-judge@2026-12\""},
	{Path: "history[].replaced", Type: "string", Default: "left out", Required: "always written on a `redo` event", Allowed: "verdicts (pass, fail or unknown) joined by `, `",
		Error: "expected a string", Description: "The verdicts of the runs a `redo` event discarded, in run order. `ci` lists them and blocks when they are not the runs the change removed.", Example: "\"unknown, fail\""},
	{Path: "history[].prompt_tokens", Type: "integer", Default: "left out", Required: "left out when zero", Allowed: "a whole number",
		Error: "expected an integer", Description: "Prompt size of a grade event.", Example: "1200"},
	{Path: "history[].completion_tokens", Type: "integer", Default: "left out", Required: "left out when zero", Allowed: "a whole number",
		Error: "expected an integer", Description: "Answer size of a grade event.", Example: "80"},
	{Path: "history[].cached_prompt_tokens", Type: "integer", Default: "left out", Required: "left out when zero", Allowed: "a whole number, at most `prompt_tokens`",
		Error: "expected an integer", Description: "The part of the prompt of a grade event that the provider served from its prompt cache, when the judge reports it.", Example: "900"},
	{Path: "history[].cost_usd", Type: "string", Default: "left out", Required: "left out when empty", Allowed: "a decimal number as text",
		Error: "expected a string", Description: "Cost of a grade event, in US dollars.", Example: "\"0.0123\""},
}
