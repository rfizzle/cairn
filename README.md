<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/cairn-mark-dark.svg">
    <img src="docs/assets/cairn-mark.svg" alt="Cairn" width="120">
  </picture>
</p>

<h1 align="center">Cairn</h1>

<p align="center">A quality gate and drift check for a library of typed Markdown documents.</p>

Cairn keeps a growing set of documents in agreement with itself. It guides an author while they write, says whether a document meets a named bar, and tells the author when a document no longer agrees with the documents it depends on.

It is a set of files in your repository and a command line. It has no server, no database and no dashboard.

> **Status: design stage.** The model and file formats are written down in [`docs/`](docs/), and the code is not built yet. The commands below show the planned interface.

## The problem

A knowledge base grows faster than anyone can re-read it. Each new document can be weak on its own, and each change to an old document can leave others out of date. Reports and dashboards do not fix this, because people ignore findings that sit outside their work, have no owner, or come with no fix.

Cairn blocks only on the document being changed, and only for a problem that can be fixed there. Everything else is a warning with an owner and a proposed fix: on the documents that depend on a change, and in one scheduled report, `cairn sweep`.

## What it does

One contract per document type serves three jobs.

| Job | When | What happens |
|---|---|---|
| **Guide** | While writing | The author, or their AI agent, reads the contract first: required sections, the questions the document must answer, and what it must reference. |
| **Gate** | When someone asks | The caller names a document and a bar, and Cairn returns pass or fail with findings. Script checks run on every check. A higher bar also needs the criteria graded: in a separate step, an AI that did not write the text answers each criterion with pass, fail or unknown, and quotes the passage it relied on. |
| **Align** | When a document changes | If a section that its contract marks as authoritative changed, Cairn finds the documents whose body links to it and marks them suspect. Links under headings such as Related or See Also do not count. Each owner confirms, edits, or records a deliberate deviation. |

## The document hierarchy

Cairn sorts documents on two axes.

- A **tier** is a level of authority. When two documents disagree, the higher tier wins and the finding lands on the lower one.
- A **type** is a kind of document with a fixed shape, such as a standard or a proposal. Each type belongs to one tier, or is declared orthogonal, which puts it outside the ordering.

A document may cite its own tier and the tiers above it. A change travels the other way, down to the documents that cite it.

```
┌──────────────────────────────────────────────────────────────────────────────┐
│ FOUNDATIONAL   Values · Charter                                              │
│ timeless; cites nothing                                                      │
└──────────────────────────────────────┬───────────────────────────────────────┘
              change marks ▼           │           ▲ may cite
┌──────────────────────────────────────┴───────────────────────────────────────┐
│ CANONICAL      Standards · Conventions                                       │
│ reusable everywhere; names no single team or project                         │
└──────────────────────────────────────┬───────────────────────────────────────┘
              change marks ▼           │           ▲ may cite
┌──────────────────────────────────────┴───────────────────────────────────────┐
│ APPLIED        Proposals · Runbooks · Records                                │
│ one case, now; a conflict with a higher tier lands here                      │
└──────────────────────────────────────────────────────────────────────────────┘
  orthogonal types (for example Glossary, Meeting Notes) sit outside the stack
```

This three-tier stack is an example. The tier list, the types, and which type sits in which tier are all configuration: your repository may declare two tiers, or four, with its own names.

### Contracts inherit down the hierarchy

Each type has one contract file. It holds only what is special to that type and inherits the rest.

| Layer | Applies to | Example criterion |
|---|---|---|
| Universal | Every document | States its claim in the first section |
| Tier | Every document in the tier | Names no single team or project |
| Type | One type | Each rule says how to tell it was followed |

Relationships between types, such as "a Standard must reference a Value", are not part of the contract. They are set in `cairn.toml`, next to the type's tier.

## Using it in your repository

Cairn fits any repository of Markdown documents where documents have kinds and some carry more authority than others: engineering handbooks, policy sets, product specifications, research libraries, decision records.

**1. Describe your library.** One file, `.cairn/cairn.toml`, names which files are documents, the tiers, the types, how to recognise each type, and the bars.

```toml
[corpus]
name  = "engineering-handbook"
include = ["**/*.md"]                    # which files are documents (this is the default)
exclude = ["README.md", "Drafts/**"]

[bars]
order = ["structure", "substance"]     # a higher bar includes every lower one

[tiers]
order = ["foundational", "canonical", "applied"]   # authority, highest first
orthogonal = ["glossary", "meeting-notes"]         # types outside the ordering

[types.value]
tier  = "foundational"
match = { directory = "Values" }

[types.standard]
tier  = "canonical"
match = { directory = "Standards" }
must_reference = ["value"]

[types.proposal]
tier  = "applied"
match = { directory = "Proposals" }
must_reference = ["standard"]
```

A type is recognised by any of these keys, and every key given must hold. Types are tried in file order and the first match wins.

| Key | Tested against |
|---|---|
| `directory` | The document's directory |
| `filename` | The file name, as a glob |
| `path` | The whole path, as a glob |
| `path_regex` | The whole path, as a regular expression |
| `h1` | The first H1, as a prefix |
| `h1_regex` | The first H1, as a regular expression |
| `content_regex` | The first 50 lines of the document |

`cairn types` lists every document with its resolved type and the key that matched. A document that matches no type gets the universal checks only.

Every key has a default. With no `cairn.toml` at all, every tracked Markdown file is a document and gets the built-in universal contract.

**2. Write a contract for each type** in `.cairn/contracts/`. A contract lists the metadata, the required sections, the script rules, and the criteria. Each criterion is one question with a passing example and a failing example.

**3. Write with the contract.** Ask for the brief before drafting, and check as you go. A new document has met no bar, so nothing blocks it.

```
cairn brief standard
cairn check "Standards/Code Review.md"
```

**4. Ask for a bar when the document is ready.** For a bar that includes criteria, run `grade` first: it records a verdict per criterion for the current text. `attest` then checks the document against the bar and, if it passes, records that the document has met it. `check` and `attest` never call an AI model; only `grade` does.

```
cairn grade  "Standards/Code Review.md"
cairn attest "Standards/Code Review.md" --bar substance
```

**5. Clear drift when something upstream changes.** Cairn names the changed section. The owner answers in one of three ways.

| Action | Meaning |
|---|---|
| Confirm | I read the change. My document still agrees. |
| Edit, then confirm | My document was wrong after the change. I fixed it. |
| Deviate | My document differs on purpose, and here is why. |

**6. Hold the line in CI.** `cairn ci` fails a change that takes a document below a bar it has already met.

Rules that belong to one repository or one publishing target, such as a link syntax or a metadata format, live in a **pack**: one TOML file that declares how links resolve, where metadata is, and which extra rules apply. A check no built-in rule can express runs as a command the pack names. The core holds none of this, so a plain Markdown repository works with no pack at all.

## Bars and the ratchet

A **bar** is a named level of quality that you define. A typical pair is `structure` (script checks only) and `substance` (adds the criteria and no unresolved drift).

Cairn records each bar a document has met. A document can rise freely and cannot slip back unnoticed: a later change may not take it below a met bar without a recorded reason. Existing debt can be accepted per document as a **tolerance**, a finding count with a named person and a reason, which can only shrink.

Drift is contained in the same spirit. Only the documents that directly cite a changed document become suspect. Documents further away are flagged only if one of those is then edited, so one change at the top does not flag half the library.

## What Cairn will not do

- Produce a score, a trend or a dashboard.
- Know a document's status, its reviewers, or how your team approves and publishes work. Your process decides when to ask Cairn and what to do with the answer.
- Block a document that has not yet met a bar.
- Call an AI model unless a person or their agent asks.
- Raise a finding without an owner and a proposed fix.
- Require, read or write any Cairn marker in a document. You adopt Cairn by adding a `.cairn/` folder and remove it by deleting that folder.

## Install

```
go install github.com/rfizzle/cairn/cmd/cairn@latest
```

Cairn is one static binary with no runtime dependency. It uses `git` when the repository is under git. Building from source needs Go 1.27 or later.

## Documentation

- [Vision](docs/vision.md): the problem, the vocabulary, and what Cairn must not do.
- [Concept](docs/concept.md): the model in pictures, and one document's path from first draft to the highest bar.
- [Architecture](docs/architecture.md): file formats, the drift model, the check runner, and the core and pack boundary.
