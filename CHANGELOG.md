# Changelog

All notable changes to Cairn. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/). Before 1.0 a removed or renamed key
in `cairn.toml`, a contract or a pack is a breaking change and is noted here.

## [Unreleased]

## [0.0.1] - 2026-12-11

### Changed

- Behaviour change: `cairn grade` no longer warns that a type has no calibration file. Calibration is opt-in: it is silent until `.cairn/calibration/<type>.toml` exists, and a type with a file keeps the gate. `--uncalibrated` on a type with no file is accepted and changes nothing.
- Behaviour change: the grading prompt states a criterion's anchors as conditions, `A document FAILS when:` and `A document PASSES when:`, where it called them example passages, and asks for a quote from the document, not from the criterion. An anchor may be written as a description of what the document has or as a short passage; the contract reference says so. This changes both prompt hashes (the whole-document and the section prompt); the part of the prompt before the criterion, the shared prefix, is unchanged. Every stored grade is asked again the next time `cairn grade` runs on its document, and each type needs `cairn calibrate` once and its `calibrated_with` line pasted before `grade` runs without `--uncalibrated`. `check`, `report` and `ci` keep reading the grades already stored until then.
- Behaviour change: `cairn calibrate` no longer grades a criterion's anchors: an anchor describes a passing or failing document and is not one. It measures the labelled set alone and withholds `calibrated_with`, with exit 1, unless the examples sent hold at least one labelled pass and one labelled fail; a type with no labelled set makes no call. A stamp already in a file stays valid for `grade`.
- Behaviour change: `cairn ci` blocks a stored run removed while a run of the same content, criterion, prompt and judge stays, unless a new `redo` event records it, and blocks a run changed in place. Adding a run with `--fresh` and deleting a failing one by hand used to pass with the `grade` event alone. A regrade under a new prompt or judge, which drops the old one's runs, still passes with its `grade` event.
- `cairn grade`: runs asked to bring a criterion to `--runs` are numbered on from the highest run stored, so no run number is used twice.
- `cairn grade`: a quote longer than 600 characters is no longer a rejection. It is cut at the last word boundary at or under 600 characters before it is looked for, the cut quote is what is checked and stored, and `grade` prints `quote cut from N to M characters`; a cut quote that is not in the document reads `unknown` as any unfound quote does.
- Behaviour change: the grading prompt tells the model to quote one unbroken passage exactly as written, never to join passages with an ellipsis or leave words out, to keep the quote under 500 characters, and to quote a table cell or row as it is written. This changes both prompt hashes (the whole-document and the section prompt). Every stored grade is asked again the next time `cairn grade` runs on its document, and each type needs `cairn calibrate` once and its `calibrated_with` line pasted before `grade` runs without `--uncalibrated`. `check`, `report` and `ci` keep reading the grades already stored until then.
- Behaviour change: a `pattern` rule no longer matches inside a fenced code block (``` or ~~~), as the link scanner reads no link there. Add `code = true` to the rule to match fenced code as before. `applies_when.find` still matches it.

### Added

Commands:

- `cairn check`: check documents against a bar and print the findings.
- `cairn types`: list documents with their type and the key that matched.
- `cairn brief`: print the merged contract of a type, or of a document's type, for an author.
- `cairn attest`: check a document at a bar and record it, or lower a bar met.
- `cairn adopt`: attest the lowest bar for matching documents, tolerating their findings, to bring an existing handbook under Cairn.
- `cairn ci`: block a change that takes a document below a bar it has met.
- `cairn validate`: check the whole configuration (model, packs, contracts and rules) and report every problem with its file and line.
- `cairn impact`: list the documents that cite a document, by section and line.
- `cairn report`: print the whole standing of one document, with its score and how to raise it.
- `cairn grade --override`: record, or remove, a named verdict for one criterion of a document's current content. `check`, `attest`, `adopt`, `report` and `ci` read the grades stored for the current content; a quote no longer in the document, or runs that disagree, read as `unknown`, which never passes a bar.
- `cairn ci`: block a grade or override written into a state file with no `grade` or `override` event, and list each grade and override a change records.
- `cairn ci`: a grade needs a `grade` event that names its criterion and, when both name one, its judge; an override removed with its event is listed. Every reading command reads a stored `pass` whose quote is shorter than 12 characters as `unknown`.
- `cairn grade`: grade each criterion of a document through the command in `[judge.exec]`, one call per criterion. The command runs without a shell, with a timeout, a cap on its output and only the environment variables named. Each verdict that passes the mechanical checks is stored with a `grade` event of its own. A verdict for the current content, criterion, prompt and judge is reused. `--criterion`, `--bar` and `--dry-run` bound the run. `--runs <n>` (1 to 5) asks until each criterion has `n` runs and prints the majority, a split reading `unknown (runs: pass, fail)`; `--fresh` adds one run beside the stored ones; a criterion with an override for the current content is skipped. A pass whose quote is shorter than 12 characters reads as `unknown`.
- `cairn calibrate <type>`: grade every example of the type's labelled set through the configured judge, and print the agreement with the labels per criterion (a rate only from five examples in a class), the stale labels, the overrides no example records, the count of criteria with no example, and last the `calibrated_with` value to paste. The value is stated only when the examples sent hold at least one labelled pass and one labelled fail; below that it is withheld with the reason and the exit is 1, and a type with no labelled set makes no call and exits 1. `--runs 2` counts the examples whose runs disagree. It writes nothing. A run limited with `--criterion` withholds the `calibrated_with` line and says why, since the value is of the whole type. `--dry-run` lists the examples it would send and the stale labels, and calls nothing.
- `cairn grade`: refuses, with exit 2, a type whose `calibrated_with` names another judge or prompt hash than the run would use; `--uncalibrated` grades it and records that on each `grade` event. A type with no calibration file is graded with a warning.
- `cairn grade --request <dir>`: write each request a run would send to a file of its own, for a grader with a fresh context, and print them; it runs no judge and writes no state. `cairn grade <doc> --accept <file>...` matches each response file to a request built again from the document now, checks it as a response from the judge command, and stores it with `transport = "file"`; a response for another content, criterion, prompt or run is refused and stores nothing. The tool cannot tell who wrote a response file.
- `cairn grade`: `--runs` above 1 and `--fresh` need `judge.exec.model`, since runs by different judges never make one majority.
- `cairn grade`: a quote is found whether or not it keeps the inline markup of its passage (emphasis, code ticks, link syntax, a heading's `#`, curly quotation marks); every reading command searches the same form, and a quote stored before is still found.
- `cairn report`: list a criterion that does not apply to a document under `Not applicable` with its reason, and leave it out of the score, the library headline and the fixes; `report_version` is unchanged.
- `cairn grade`: a criterion that does not apply to the document (`applies_when`) is printed `n/a` with why, also by `--dry-run`, asks nothing under `--fresh`, `--runs`, `--criterion` or `--request`, is refused by `--accept`, is counted as `N not applicable` and is met for the exit code.
- `cairn calibrate`: list an example the criterion does not apply to under `not applicable (not sent)` with file, line and reason, send it nowhere and leave it out of every count and rate; `expect = "n/a"` is a `validate` error.
- `cairn version`: print the version, the revision and the hash version.
- `cairn grade --override <criterion>=n/a --reason WHY`: record that a criterion does not apply to the document's current content, for any criterion. It reads `n/a`, meets the bar, is left out of the score, and every command shows it as `not applicable: overridden by <name> on <date>: <reason>`. It prints no calibration example; `ci` lists it and blocks it written without its `override` event. A grade record that says `n/a` still reads `unknown`.

Configuration:

- `.cairn/calibration/<type>.toml`: a type's labelled set, checked by `validate`.

- Target bars: the bar each type of document is held to.
- Required documents: the documents a handbook must contain.
- `judge.exec.env` and `judge.exec.timeout`: the environment variables a judge command gets, by name, and how long one call may take.
- `applies_when` on a `[[criterion]]`: one test, `section = "<id>"` or `find = '<pattern>'` with an optional `scope`, for when the criterion applies. A document the test does not pass reads `n/a` for it: the criterion meets its bar, no grader is asked and nothing is stored. It is not in the item hash. `validate` checks the shape, the pattern and that both anchors match a `find`.
- `section` on a `[[criterion]]`: the id of a `[[section]]`. `grade` sends that section's heading and body only, under a section prompt that names the section, and a quote must come from it, so a sentence elsewhere in the document reads `unknown`. A document without the section is printed as `not present; not graded`, asks nothing and stores nothing, and the bar reads the criterion as not graded. `validate` reports a section id no contract defines, with file and line. The key is in the item hash, so adding it asks that criterion again once. The section prompt is a second template with a hash of its own; the whole-document template and its hash are unchanged, so no stored whole-document grade is asked again.

Reference pages:

- One page each for `cairn.toml`, the contract, the pack, the state file and the calibration file, generated from the key tables.

Grading cost:

- `cairn grade --dry-run`: end with the characters it would send in all, how many of them are the shared prefix repeated (what a provider's prompt cache can serve), and, for a long document sent whole, a hint that a criterion naming a `section` sends only that section.
- `cairn grade --budget <amount>`: stop asking once the `cost_usd` the judge reported in the run reaches the amount; the verdicts made stay stored, the criteria left are printed `not asked`, and the run exits 1. A judge that reports no cost is refused after its first response, with exit 2. It goes with none of `--dry-run`, `--request`, `--accept` and `--override`.
- `cairn grade --redo --criterion <id>`: replace the runs stored for the current content, prompt and judge of each criterion named with new runs (one, or `--runs n`), recording a `redo` event whose `replaced` lists the verdicts discarded. Nothing is discarded unless every new run of the criterion is stored. It needs `judge.exec.model` and goes with none of `--fresh`, `--override`, `--request` and `--accept`; `--dry-run` shows the runs it would replace. `cairn ci` lists each redo and blocks one whose `replaced` is not the runs the change removed, or that no `grade` event follows.
- `judge.exec.parallel` (1 to 8, default 1): run that many judge calls at once, those of one document in `cairn grade` and those of one type in `cairn calibrate`. The first call, and the first of each other shared prefix (a section, a calibration case), finishes before the rest with that prefix start, so a provider can cache it; what is printed and stored keeps the contract's order, the same as one call at a time.

Examples:

- Two complete handbooks to copy: an engineering handbook and a security architecture handbook.
- A judge wrapper that shows the exec protocol, with a placeholder for the model call.
- `cairn grade`: each request names its `shared_prefix`, the part of the prompt that repeats across the criteria of one document, so a wrapper can mark it for a provider cache; a response may report `cached_prompt_tokens` in `usage`, which `grade` records on the `grade` event and prints in its summary line. Neither changes a prompt hash or a stored verdict.

Install:

- `brew install --cask rfizzle/tap/cairn` installs a release from Homebrew; the macOS binaries are signed and notarized.

### Fixed

- `cairn report`: while a criterion up to the target is not graded, the headline leads with the count of criteria not graded (and, for the library, of documents), then the share of the graded weight. The library JSON score gains `documents_not_graded`; no field is renamed or removed and `report_version` stays 1.

- `cairn check <directory>` checks every document under the directory, with the usual report for each and a summary line, instead of failing with "not a document"; a directory with no document is an error. `cairn report <directory>` says it is a directory and points at `cairn check`.

- `cairn report` (library): the retired count was always 0; it now counts the retired documents, as `cairn check --library` does.
- `hierarchy-upward`: a type with `may_reference = []` now reads "may not reference any other typed document", not "may reference only no type".
- The fix hints of `cairn grade` and of the `grade-unrecorded` and `override-unrecorded` findings name `n/a` among the words `--override` takes.

[Unreleased]: https://github.com/rfizzle/cairn/compare/v0.0.1...HEAD
[0.0.1]: https://github.com/rfizzle/cairn/releases/tag/v0.0.1
