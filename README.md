<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/cairn-mark-dark.svg">
    <img src="docs/assets/cairn-mark.svg" alt="Cairn" width="120">
  </picture>
</p>

<h1 align="center">Cairn</h1>

Cairn keeps a library of typed Markdown documents up to standard and in agreement with each other. It checks each document against the contract for its type, and when a document changes it tells you which others depend on it.

> **Status: early.** Checking, attesting, the CI ratchet, impact, reports and grading work today; see [Commands](#commands). Drift tracking is designed in [`docs/`](docs/) and not built yet, so the drift lines in the output below show the planned interface, not a recording.

## See it work

Planned output. A Standard has met `structure`. Its author asks for `substance`.

```console
$ cairn check "Standards/Code Review.md" --bar substance
Type       standard   (matched: directory "Standards")
Attested   structure at 2026-11-27, substance never

  FAIL   prescriptive-precision
         evidence: "Teams should consider reviewing changes promptly."   line 112
         fix: state the requirement level and the parameter, then: cairn grade
  FAIL   drift-suspect
         upstream "Values/Small Reversible Changes.md" changed: "What This Means"
         fix: cairn confirm ...   or   cairn deviate ...

structure: PASS      substance: FAIL (1 criterion, 1 drift)

$ cairn grade "Standards/Code Review.md"       # a reviewer that did not write the text
$ cairn attest "Standards/Code Review.md" --bar substance
substance met. State saved under .cairn/docs/.

$ cairn ci --base origin/main                  # later, after a change that regresses
block   Standards/Code Review.md   met "substance"; prescriptive-precision now fails
```

`check` and `attest` never call an AI model. Only `grade` and `calibrate` do.

## The problem

A library of documents grows faster than anyone can re-read it. Each document can pass on its own while the set drifts apart. A change to one document leaves others out of date.

A dashboard that nobody owns does not fix this. People ignore findings that have no owner, sit outside their work, or come with no fix.

Cairn gives every finding an owner and a proposed fix, for one document or for the whole library. Blocking is optional: if you wire `cairn ci` into CI, it blocks only the document being changed, and only for a problem its author can fix there.

## What it does

One contract for each document type serves three jobs.

| Job | What happens |
|---|---|
| **Guide** | The author, or their AI agent, reads the contract before writing: sections, questions, references. |
| **Gate** | You name a document and a bar. Cairn returns pass or fail, with the evidence for each failure. |
| **Align** | When a document changes, Cairn marks the documents that cite it as suspect. Each owner confirms, edits, or records a deviation. |

A **bar** is a named level of quality that you define, such as `structure` and `substance`. Cairn records each bar a document has met. A document can rise freely and cannot slip back unnoticed: this is the ratchet. A new document has met no bar, so nothing blocks it.

Documents also sit in tiers of authority. A document may cite its own tier and higher ones, and when two disagree the higher tier wins; see [the tier picture](docs/concept.md#2-tiers-carry-authority-down).

## How Cairn compares

Some of these tools already cover part of the job. Cairn combines the parts for documents.

| Kind of tool | What it covers | What Cairn adds |
|---|---|---|
| Markdown linters and schema checkers (mdsmith, mdschema, mdtype) | Required headings and metadata for a kind of file, set by glob | Tiers of authority, a contract that guides the author, and graded criteria |
| Link checkers | Whether a link resolves | Whether the linked text changed after the link was confirmed |
| Requirements tools (Doorstop) | A link stores a fingerprint of the parent. A change marks the link suspect. | Links found in ordinary Markdown, and a recorded deviation with a reason |
| Ratchet and baseline tools (Betterer, eslint-seatbelt) | Per-file counts of known problems that may only shrink | The same rule for documents, with named bars |
| AI review tools | A model reads a text against a rubric | A reviewer that did not write the text, quoted evidence, and a CI step that never calls a model |

## Try it in your repository

Cairn fits a repository of Markdown documents where documents have kinds and some carry more authority than others.

1. **Describe the library** in one file, `cairn.toml`, in a directory named `.cairn` at the root of the repository: the bars, the tiers, and how to recognise each type.

   ```toml
   [bars]
   order = ["structure", "substance"]
   [tiers]
   order = ["foundational", "canonical"]
   [types.value]
   tier = "foundational"
   match = { directory = "Values" }
   [types.standard]
   tier = "canonical"
   match = { directory = "Standards" }
   must_reference = ["value"]
   ```

2. **Write one contract** for a type, such as `standard.toml` in the `contracts` directory beside it: its sections, rules, and criteria. Each criterion is one question with a passing and a failing example.
3. **Validate the configuration** with `cairn validate`. It reports every problem in the configuration with its file and line.
4. **Check a document** with `cairn check "Standards/Code Review.md"`. Use `cairn brief standard` first to see the contract before writing. `cairn check --library` checks that the library holds the documents the model requires.
5. **Hold the line in CI** with `cairn ci --base origin/main`. It fails a change that takes a document below a bar it has met.

Or start from a complete setup in [`examples/`](examples/README.md): copy its configuration directory and change it.

The [architecture](docs/architecture.md) has the full file formats. The [concept](docs/concept.md) follows one document from first draft to the highest bar.

## Commands

| Command | What it does |
|---|---|
| `cairn validate` | Checks the whole configuration and reports every problem with its file and line. |
| `cairn types` | Lists the documents with their type and the key that matched. |
| `cairn brief <type>` | Prints the contract of a type, or of a document's type, for an author. |
| `cairn check <path>` | Checks documents against a bar and prints the findings. `--library` checks the document counts the model requires. |
| `cairn attest <path> --bar <bar>` | Checks a document at a bar and records that it met it. |
| `cairn adopt` | Brings an existing library under Cairn: attests the lowest bar and tolerates the findings already there. |
| `cairn ci --base <ref>` | Blocks a change that takes a document below a bar it has met. Never calls a model. |
| `cairn impact <path>` | Lists the documents that cite a document, by section and line. |
| `cairn report [path]` | Prints the standing of one document, or of the whole library, with a score and the fixes that would raise it. |
| `cairn grade <path>` | Grades each criterion through the judge command named in `cairn.toml` and stores each verdict with its quote. |
| `cairn calibrate <type>` | Measures the judge against examples you have labelled pass or fail. |
| `cairn version` | Prints the version, revision and hash version. |

The judge is a command you name: a wrapper around your model tool, as [`examples/judge-wrapper.sh`](examples/judge-wrapper.sh) shows. `cairn grade --override` records a verdict by hand, `--runs 3` asks three times and takes the majority, and `--request <dir>` with `--accept <file>...` hands the grading to a separate agent through files. The [architecture](docs/architecture.md#8-grader-interface) has the detail.

## What Cairn will not do

- Run a server or host a dashboard.
- Know a document's status, its reviewers, or how your team approves work.
- Block a document that has not yet met a bar.
- Call an AI model unless a person or their agent asks.
- Raise a finding without an owner and a proposed fix.
- Require, read or write any Cairn marker in a document.

## Install

```
brew install --cask rfizzle/tap/cairn
go install github.com/rfizzle/cairn/cmd/cairn@latest
```

The cask installs the signed and notarized macOS binary, or the Linux one under Linuxbrew; archives for every platform, Windows included, are on [GitHub Releases](https://github.com/rfizzle/cairn/releases). Cairn is one static binary. It uses `git` when the repository is under git. Licence: MIT.

## Documentation

- [Vision](docs/vision.md): the problem, the vocabulary, and what Cairn must not do.
- [Concept](docs/concept.md): the model in pictures, and one document's path to the highest bar.
- [Architecture](docs/architecture.md): file formats, the drift model, the check runner, and the core and pack boundary.
- [Decisions](docs/decisions.md): what was decided, when, and why.
