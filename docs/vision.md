# Cairn: Vision

| Version | Status | Last Updated |
|---------|--------|--------------|
| 0.3 | Draft | 2026-12-09 |

## Thesis

A tier fixes a document's authority and a type fixes its shape. One contract per type, inheriting from its tier, guides the author, grades the document against a named bar, and tells the drift check which way a change travels.

Cairn keeps a growing library of typed documents in agreement with itself. It is a set of files and a command line that an author, or the author's AI agent, uses while writing. It is not a platform and it has no dashboard.

## The problem

A knowledge base grows faster than anyone can re-read it. Each new document can be weak on its own, and each change to an old document can leave others out of date. The usual answer is an audit pipeline with a health dashboard. It tends to fail in four ways.

| Failure | What it looks like |
|---|---|
| Reports nobody acts on | Findings arrive in a dashboard, outside the author's work. Nothing blocks, so nothing changes. |
| Form, not substance | Most findings are about metadata. No check asks whether a document is good, or whether it agrees with its sources. |
| Too heavy | The rubric is written down in several places that disagree. Unrelated tooling collects inside the pipeline. |
| Tied to one repository | Publishing headers, metadata parsing and directory names are written into code. |

Published experience points the same way. Google's experience with static analysis is that people ignore findings that sit outside their workflow, that have no owner, or that they cannot act on. Findings shown on a new change, with a fix, get resolved.

## What Cairn does

| Job | When | How |
|---|---|---|
| **Guide** | While writing | The agent reads the type contract first: required sections, the questions the document must answer, what it must reference. |
| **Gate** | When someone asks | The caller names a document and a bar. Script checks run first. For a higher bar, an AI that did not write the text answers each criterion with pass, fail or unknown, and quotes the passage it relied on. Cairn returns pass or fail with findings. |
| **Align** | When a document changes | Cairn walks down the tiers to the documents that depend on the changed one and marks the direct dependents suspect. An author clears the mark by re-confirming, editing, or recording a deviation. |

One contract serves all three jobs. Today those jobs read from different files, which is why they disagree.

Cairn checks quality and tracks drift. It does not manage a workflow: it does not know a document's status, who reviews it, or how a team promotes its work. A team's own process decides when to ask Cairn and what to do with the answer. Whether an answer blocks anything is also the team's choice: `cairn ci` exists to be wired into CI, and nothing requires it.

## Vocabulary

| Term | Meaning |
|---|---|
| **Tier** | A level of authority. References point down the tiers only. When two documents disagree, the higher tier wins. The tier list is configuration: a common choice is Foundational, Canonical and Applied. |
| **Type** | A kind of document with a fixed shape, such as Standard or Proposal. Each type belongs to one tier, or is declared orthogonal (outside the ordering). |
| **Relationship** | A rule between two types: `must-reference` or `may-reference`. A Standard that must reference a Value and does not is a finding. |
| **Contract** | One file per type. It holds the metadata schema, the required sections, the rules, and the criteria. It inherits universal criteria and its tier's criteria. |
| **Criterion** | One question with a pass example and a fail example. The answer is pass, fail or unknown, with a quoted passage. |
| **Bar** | A named level of quality, defined in the model. A higher bar includes the lower ones. A typical pair is `structure` (script checks only) and `substance` (adds the criteria and no unresolved drift). |
| **Target** | The bar a type aims for, set in the model. It is advice for reports: it never blocks a document and is never a finding. |
| **Required document** | A type the library must hold, with a least and a most number of documents. `cairn check --library` fails when the count is outside the range; retired documents do not count. |
| **Ratchet** | Cairn records each bar a document has met. A new document has met none, so nothing blocks it. A later change may not take it below a bar it has met. |
| **Finding** | One problem in one document, with an owner and a proposed fix. |
| **Tolerance** | A finding count that a named person accepted for one document and one rule, with a reason. It can only shrink. This is how existing debt waits without blocking new work. |
| **Alignment** | Whether a document still agrees with what it depends on: in sync or suspect. It is a separate question from quality. |
| **Authority** | A term or decision with exactly one owning document. Other documents must agree with the owner. |
| **Pack** | Rules and parsers specific to one repository or publishing target. The core holds none. |

## What Cairn must not do

- It must not need a server or host a dashboard. A report is produced on demand, for one document or for the whole library, and nothing is stored to make it.
- It must not store a score or keep a trend history. A report may print a score, with the fixes that would raise it, but never as an input to a bar or to CI.
- It must not know a document's status or a team's promotion process.
- It must not block a document that has not yet met a bar.
- It must not call an AI model unless a person or their agent asks.
- It must not raise a finding without an owner and a proposed fix.
- It must not hold anything specific to one repository in its core.
- It must not require, read or write any Cairn marker in a document. A repository adopts Cairn by adding a `.cairn/` folder and removes it by deleting that folder.

## Pragmatic path

| Step | You gain | Risk that remains |
|---|---|---|
| 1. Model file, contracts, script checks, tolerances, the `structure` bar | One source of truth for types and rubrics, and a gate that blocks | No judgment on content; no drift |
| 2. Dependency pinning and drift | A change upstream flags exactly the documents that rely on it, each with an owner | Cosmetic edits may flag too much until contracts are tuned |
| 3. AI criteria, the `substance` bar | Substance is graded, with quoted evidence | Verdicts on borderline cases can flip between runs; each type needs a small set of human-labelled examples to check the grader against |
| 4. Authorities registry | Each term and decision has one owner; contradictions are caught | The registry needs upkeep |

Each step is useful without the next one.

## Measure of success

- Every finding is acted on or dismissed in the session that raised it.
- No document slips below a bar it has met without someone deciding so.
- Adopting Cairn in a second repository needs a model file, contracts and a pack, and no change to the core.

## Where the evidence is thin

- No rigorous study was found on why documentation dashboards get ignored. The claim rests on static-analysis experience and on first-hand experience with one such pipeline.
- No ready-made rubric exists for decision records or design documents. The contracts are ours to write and test.
- Research supports pass-or-fail criteria over numeric scales, but AI verdicts still vary on borderline cases. Step 3 treats this as a known risk, not a solved one.

## Related

- [Concept](concept.md): the model in pictures and one document's path from first draft to the highest bar.
- [Architecture](architecture.md): file formats, the drift model, the check runner, and the core and pack boundary.
