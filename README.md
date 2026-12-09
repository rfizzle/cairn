<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/cairn-mark-dark.svg">
    <img src="docs/assets/cairn-mark.svg" alt="Cairn" width="120">
  </picture>
</p>

<h1 align="center">Cairn</h1>

Cairn is a quality gate and drift check for a library of typed Markdown documents. It tells you whether a document meets a named bar, and when a document no longer agrees with the ones it cites.

> **Status: design stage.** The model and file formats are written down in [`docs/`](docs/). The code is not built yet, so the output below is the planned interface, not a recording.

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

`check` and `attest` never call an AI model. Only `grade` does.

## The problem

A library of documents grows faster than anyone can re-read it. Each document can pass on its own while the set drifts apart. A change to one document leaves others out of date.

Reports and dashboards do not fix this. People ignore findings that have no owner, sit outside their work, or come with no fix.

Cairn blocks only the document being changed, and only for a problem its author can fix there. Everything else is a warning with an owner and a proposed fix.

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

1. **Describe the library** in one file, `cairn.toml`: the bars, the tiers, and how to recognise each type.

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

2. **Write one contract** for a type: its sections, rules, and criteria. Each criterion is one question with a passing and a failing example.
3. **Check a document** with `cairn check "Standards/Code Review.md"`. Use `cairn brief standard` first to see the contract before writing.
4. **Hold the line in CI** with `cairn ci --base origin/main`. It fails a change that takes a document below a bar it has met.

The [architecture](docs/architecture.md) has the full file formats. The [concept](docs/concept.md) follows one document from first draft to the highest bar.

## What Cairn will not do

- Produce a score, a trend or a dashboard.
- Know a document's status, its reviewers, or how your team approves work.
- Block a document that has not yet met a bar.
- Call an AI model unless a person or their agent asks.
- Raise a finding without an owner and a proposed fix.
- Require, read or write any Cairn marker in a document.

## Install

```
go install github.com/rfizzle/cairn/cmd/cairn@latest
```

Available from the first tagged release. Cairn is one static binary. It uses `git` when the repository is under git. Licence: MIT.

## Documentation

- [Vision](docs/vision.md): the problem, the vocabulary, and what Cairn must not do.
- [Concept](docs/concept.md): the model in pictures, and one document's path to the highest bar.
- [Architecture](docs/architecture.md): file formats, the drift model, the check runner, and the core and pack boundary.
- [Decisions](docs/decisions.md): what was decided, when, and why.
