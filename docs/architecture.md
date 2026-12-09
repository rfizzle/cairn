# Cairn: Architecture

| Version | Status | Last Updated |
|---------|--------|--------------|
| 0.32 | Draft | 2026-12-09 |

Cairn is a quality gate and drift check for a corpus of typed Markdown documents. It guides an author while they write, says whether a document meets a named bar, and tells the author when a document no longer agrees with the documents it depends on. It is one Go binary, `cairn`, with two small library dependencies (a TOML parser and a `**` glob matcher) and no runtime dependency beyond `git`, which it uses when the repository is under git. It keeps no server, no index, and no database.

## Thesis

A tier fixes a document's authority and a type fixes its shape. One contract per type, inheriting from its tier, guides the author, grades the document against named bars, and tells the drift check which way a change travels.

Two rules make this workable:

- **Drift travels one hop per human decision.** When an upstream document changes, only its direct dependents become suspect. A dependent's author confirms, edits, or records a deviation. Only an edit can make the next hop suspect.
- **Quality only ratchets up, per document.** A new document has met no bar, so nothing blocks it. Once a person attests that a document meets a bar, a later change may not take it below that bar without a recorded reason.

Cairn knows nothing about statuses, approval, or publishing. Those belong to the consuming repository's own process. Cairn answers one question: does this document, as it is now, meet this bar?

## Overview

A consuming repository holds a `.cairn/` directory with the corpus model, one contract per type, an optional pack, and committed state (bars met, tolerances, pins, grades).

```ascii title Cairn components and what crosses each boundary
┌─────────────────────────────────────────────────────────────────────────────┐
│ Consuming repository                                                        │
│                                                                             │
│  Documents (*.md)        .cairn/                                            │
│  ┌──────────────┐        ┌──────────────────┐  ┌──────────────────────────┐ │
│  │ path = key   │        │ cairn.toml       │  │ docs/<path>.json (state) │ │
│  │ headers, H1, │        │ contracts/*.toml │  │   bars met, tolerances,  │ │
│  │ body, links  │        │ authorities.toml │  │   pins, grades, overrides│ │
│  └──────┬───────┘        │ packs/<name>/    │  └────────────┬─────────────┘ │
│         │                └────────┬─────────┘               │               │
└─────────┼─────────────────────────┼─────────────────────────┼───────────────┘
   text   │ read only      model +  │ read only     state     │ read / write
          ▼                rules    ▼                         ▼
┌─────────────────────────────────────────────────────────────────────────────┐
│ Cairn core (Go binary)                                                      │
│  loader ─▶ type resolver ─▶ rule runner ─▶ findings ─▶ bar verdict          │
│  pins + drift states ─▶ findings     attestations + ratchet     grader I/O  │
└───────┬────────────────────────────┬───────────────────────────┬────────────┘
        │ findings (text/json/sarif) │ grading request            │ verdicts
        ▼                            ▼ (doc text, criteria,       ▼
┌────────────────┐        ┌──────────────────────┐      ┌──────────────────┐
│ Author + agent │        │ Judge                │      │ CI job           │
│ session / CLI  │◀───────│ fresh-context sub-   │      │ deterministic    │
│ check, attest, │ verdict│ agent, or exec judge │      │ checks, ratchet, │
│ grade, confirm,│  JSON  │ (never the agent     │      │ grade verify;    │
│ fix, brief     │        │ that drafted)        │      │ never calls judge│
└────────────────┘        └──────────────────────┘      └──────────────────┘
```

| Boundary | Crosses | Must not cross |
|----------|---------|----------------|
| Documents to core | Text, headings, links, header comments | Writes, except `fix` on explicit request |
| Model and packs to core | Bars, tiers, types, contracts, rule definitions, resolver and metadata declarations, the lifecycle fields | Repository-specific knowledge into core code |
| Core to judge | Document text, the criteria for its type, upstream changed passages, authority statements | Other documents, the whole corpus, numeric scores, the drafting conversation |
| Judge to core | Per-criterion verdict JSON with quoted evidence | Free text not validated against the schema and the document |
| Core to CI | Deterministic findings, ratchet verdicts, grade verification | Any model call |
| Core to state | Bars met, tolerances, pins, grades, deviations, overrides | A copy of document content, scores, trend history |

## 1. File formats

`cairn validate` reads the whole of `.cairn/` (the model, every pack the model lists, the contracts) and reports every problem in one run (section 10).

### Decision: TOML for authored config, JSON for machine state

| Option | For | Against |
|--------|-----|---------|
| JSON | Standard library | No comments, no multi-line strings; criteria and anchors are prose |
| YAML | Common for rule files | Needs a parser library too; indentation makes long criteria prose fragile |
| **TOML** | One small parser library with no dependencies of its own; comments, multi-line strings, arrays of tables | One dependency; Cairn never writes config, so a reader is all it needs |
| Markdown contract | Agent can read it directly | Needs a second parser; the brief is rendered from TOML instead |

State that Cairn writes is JSON, one file per document, committed to the repository.

### Corpus model: `.cairn/cairn.toml`

One file. It defines which files are documents, the bars, the tiers, and the types. It does not define statuses or steps. Every key has a default, so a repository with no `cairn.toml` still works: every tracked Markdown file is a document of the fallback type and gets the built-in universal contract. An untracked file is a document when `--untracked` is given or when the file is named explicitly on the command line, so a new draft can be checked before `git add`. Discovery by pattern, `--changed` and `ci` use tracked files only, and an untracked document is never attested.

Naming a file lifts the tracked-only rule and nothing else. A named file must still match an include pattern and no exclude pattern, sit under no dot-directory, and not be ignored by git. A named file that fails any of these is reported with the reason, not checked.

```toml
[corpus]
name = "engineering-handbook"
include = ["**/*.md"]                   # default
exclude = ["Drafts/**", "Templates/**", "**/README.md"]
packs = []                              # a plain Markdown repository needs none
navigation_sections = ["Related", "See Also", "References"]

[bars]
order = ["structure", "substance"]     # a higher bar includes every lower one
[bars.structure]
description = "Metadata, required sections, links resolve, tier direction, must-reference."
[bars.substance]
description = "Structure, plus every pass/fail criterion passes, plus no unresolved drift."

[tiers]
order = ["foundational", "canonical", "applied"]   # a link may target only the same or an earlier tier
orthogonal = ["glossary", "meeting-notes"]

[types.value]
tier = "foundational"
match = { directory = "Values" }
may_reference = []                     # narrows the tier rule: no inline references at all

[types.standard]
tier = "canonical"
match = { directory = "Standards" }
must_reference = ["value"]             # at least one derives edge to a Value

[types.proposal]
tier = "applied"
match = { path = "Proposals/**/Proposal.md" }
must_reference = ["standard | decision-record"]   # one of

[types.decision-record]
tier = "applied"
match = { path_regex = '^Decisions/ADR-\d{3} - .+\.md$' }

[types.runbook]
tier = "applied"
match = { h1_regex = '^Runbook: ' }
```

| Key | Rule the core applies |
|-----|-----------------------|
| `corpus.include`, `corpus.exclude` | Glob patterns from the repository root; `**` crosses directories. A file is a document when it matches an include pattern and no exclude pattern. Files ignored by git and files under dot-directories are never documents. Nobody lists documents or directories one by one. |
| `bars.order` | Ordered list. Every rule and criterion names the lowest bar it belongs to, or none (advisory). `--bar X` runs everything at X and below. |
| `tiers.order` | A link from tier N may target tier N or earlier. Later is `hierarchy-upward`. |
| `tiers.orthogonal` | Listed types are exempt as source and as target. Same for `orthogonal_documents` (paths). |
| `must_reference` | Each entry is a type, or types joined by `\|`. A missing edge is `missing-derivation`. |
| `may_reference` | Optional. If present, narrows the tier rule to the listed types. |
| `navigation_sections` | Links under these H2 headings are `related` edges: resolved, not drift-tracked. Headings compare without regard to case or surrounding space. |
| `match` | Directory, filename glob, H1 prefix. See section 2. |

### Library shape: `target` and `[[require]]`

Two optional additions say what the library as a whole should look like. A repository with neither behaves as before.

```toml
[types.principle]
tier   = "foundational"
match  = { directory = "Principles" }
target = "substance"          # the bar this type aims for

[[require]]
type = "charter"
min  = 1                      # default 1
max  = 1                      # optional; absent means no upper limit
```

| Key | Rule the core applies |
|-----|-----------------------|
| `types.<name>.target` | A name in `bars.order`. Allowed on any type. A target is advice: it is never a finding and never blocks. `cairn validate` warns (`target-without-contract`) when no contract item of the type sits at that bar. |
| `[[require]]` `type`, `min`, `max` | `type` is defined under `[types]` and appears once. `min` is 0 or more, default 1. `max`, when given, is at least `min` and at least 1. `min = 1, max = 1` is exactly one. Retired documents do not count. |

`cairn check --library` counts the documents of each required type and raises two findings in the layer `library`, both errors with no bar: `required-missing` below `min` and `required-excess` above `max`. The command exits 1 on either. `cairn ci` does not read `[[require]]`: a project that wants the gate in CI runs `cairn check --library` there. `cairn validate` checks the keys, never the counts.

### Per-type contract: `.cairn/contracts/<type>.toml`

Inheritance is by file: `contracts/universal.toml`, then the rules and headers of each pack in `corpus.packs` order, then `contracts/tiers/<tier>.toml`, then `contracts/<type>.toml`. The core merges them by `id`. The merge takes each pack's contribution as a plain layer handed to it and never reads a pack itself. A later file replaces an earlier item with the same `id`; `disable = ["id"]` drops one. Every rule and criterion gets an **item hash** from its semantic fields (not from `message` or `fix`). The attestation and the grade cache are keyed by these hashes, so nobody bumps a version by hand and a wording change in a message invalidates nothing.

```toml
[contract]
type = "standard"
purpose = """
Rules for one topic that every team follows. Each rule traces to a Value
with a link. Each rule carries MUST, SHOULD, or MAY and concrete parameters.
A reader can apply it without asking the author.
"""
disable = []

[authoring]
template = "Templates/standard.md"
directory = "Standards"
filename = "{Title}.md"
h1 = "Standard: {Title}"
questions = ["What does this govern?", "What problem does standardising it solve?"]

[metadata]                              # fields supplied by the metadata parser (front matter by default)
version = { required = true, pattern = '^\d+\.\d+$', bar = "structure" }
last_updated = { required = true, format = "YYYY-MM-DD", bar = "structure" }

[[section]]
id = "scope"
match = ["Purpose and Scope", "Scope"]
required = true
authoritative = false
bar = "structure"

[[section]]
id = "values"
match = ["Values", "Why"]
required = true
authoritative = true
derivation = true                       # links here are derives edges even if they are a list
bar = "structure"

[[section]]
id = "requirements"
match = ["Requirements", "Rules"]
required = true
authoritative = true
bar = "structure"

[[rule]]
id = "requirement-level-case"
type = "pattern"
scope = "sections:requirements"
find = '\b(must|should|may)( not)?\b'
bar = "structure"
message = "Write requirement levels in capitals: MUST, SHOULD, MAY."

[[criterion]]
id = "value-derivation"
question = "Does every rule trace to a value, and does every value named link to a Values page?"
evidence = "Quote one rule and the value it traces to."
pass_anchor = "Each rule names the value it follows; each value links a Values page; the chain can be followed in both directions."
fail_anchor = "Values are listed without links, or rules are asserted with no value named."
bar = "substance"

[[criterion]]
id = "prescriptive-precision"
question = "Would two teams reading the requirements make the same choices without talking to each other?"
evidence = "Quote the most ambiguous requirement, or the one that shows the standard."
pass_anchor = "Requirement levels are explicit and parameters are concrete (intervals, sizes, scopes). Conditions for SHOULD deviations are stated."
fail_anchor = "Requirements use 'consider', 'appropriately', 'ensure' without parameters."
bar = "substance"
```

The drift rules are ordinary `pin` rules declared in `universal.toml` with `bar = "substance"`. The core does not hard-code which bar drift belongs to.

The universal contract holds at most four criteria and a handful of rules. The tier contracts may be nearly empty. Do not fill a layer because it exists.

## 2. Type resolution

The command line never names the type, and a document never declares it. Cairn works the type out from where the document is and what it already says. It reads no Cairn-specific marker in a document, and there is none to write.

Each type has one `match` table in the model. Types are tried in file order and the first match wins. Within one `match`, every key given must hold.

| Key | Tested against | Example |
|-----|----------------|---------|
| `directory` | The document's directory, as a prefix | `"Standards"` |
| `filename` | The file name, as a glob | `"Postmortem - *.md"` |
| `path` | The whole path, as a glob | `"Proposals/**/Proposal.md"` |
| `path_regex` | The whole path, as a regular expression | `'^Decisions/ADR-\d{3} - .+\.md$'` |
| `h1` | The first H1, as a prefix | `"Runbook: "` |
| `h1_regex` | The first H1, as a regular expression | `'^(Runbook\|Playbook): '` |
| `content_regex` | The first 50 lines of the document, as a multi-line regular expression | `'^\| Decision \| Status \|'` for a repository whose decision records share a table header |

A document that matches no type gets the fallback type `document`: universal checks only, no tier, no relationships check. `cairn types` lists every document with its resolved type and the key that matched, so a wrong or missing pattern is easy to see.

Put narrow patterns before broad ones: `Proposals/**/Proposal.md` before a general `Proposals/**`.

`--type <name>` overrides resolution for one run, for trying a contract on a document before moving it or changing the patterns. The override is never stored. When documents are named on the command line it applies to them only, so the documents they link to keep their own types and tiers. With none named it applies to every document.

### Worked example

```
$ cairn check "Standards/Code Review.md" --bar substance

Document   Standards/Code Review.md
Type       standard   (matched: directory "Standards")
Tier       canonical
Bar        substance   (includes structure)
Attested   structure at 2026-11-27 (current content), substance never

universal
  pass   placeholder, empty-section, metadata (version, last_updated)
  note   paragraph-length   "Review Turnaround", line 58, 112 words   [advisory]

tier: canonical
  pass   (no rules at this layer)

type: standard
  pass   sections scope, values, requirements
  FAIL   prescriptive-precision   criterion, graded 2026-12-09, judge example-model-1 (fresh subagent)
         evidence: "Teams should consider reviewing changes promptly."   "Requirements", line 112
         fix: state the requirement level and the parameter, then: cairn grade "<path>"

relationships
  pass   14 links resolve; tier direction; must-reference value (2 derives edges)

drift
  FAIL   drift-suspect   upstream "Values/Small Reversible Changes.md" 1.3 -> 1.4; changed: "What This Means", "Exceptions"
         fix: cairn confirm "<path>" --upstream "<upstream path>" --note "..."   |   cairn deviate "<path>" --upstream "<upstream path>" --reason "..."

structure: PASS (1 advisory)      substance: FAIL (1 criterion, 1 drift)
```

Findings are grouped by the layer that produced them: universal, tier, type, relationships, drift. The last line is the answer to the question asked.

## 3. Document identity and dependency pinning

### Identity

A document's identity is its path from the repository root. Cairn adds nothing to a document and never writes to one to identify it.

| Option | For | Against |
|--------|-----|---------|
| **File path** | Already unique; no author effort; nothing added to documents; state files are readable by name | Changes on rename or move |
| ID header in each document | Stable across rename | A new line in every document; the tool must write to documents; a site generator or sync tool must tolerate it |
| Publish-target document id | Exists on most published documents | Drafts have none; ties identity to one publish target |
| Git first-commit hash | Derived | Slow (`--follow`), heuristic, absent for uncommitted drafts |

The one cost of path identity is the move or rename. There is no move command. The author moves the file with whatever tool they like, and Cairn follows.

| Step | How Cairn follows a move |
|------|--------------------------|
| 1. Notice | A state file names a path with no document, and a document exists with no state file. |
| 2. Match | Git says the file was renamed (`git diff --find-renames`), or the new document's content hash equals the hash recorded in the orphan state. |
| 3. Carry over | Every command treats the matched state as belonging to the new path, in memory. The next command that writes state (`attest`, `confirm`, `grade`) moves the state file to mirror the new path. `attest` does so today: it writes the state at the new path, removes the old file, and adds a `move` event to the history that names the old path in `reason`. For `attest`, git's renames are those of the working tree against `HEAD`. |
| 4. Pins | A pin names its upstream by path and records the upstream's content hash. When a dependent has a pin whose path no longer exists and an unpinned link to a document with the same hash, the pin is carried to the new path the same way. |

What happens when no match is found, for example a move combined with a heavy rewrite in one commit:

| Case | Result |
|------|--------|
| The old path is gone and nothing matches | Treated as a deletion and a new document. The new document has met no bar. Cairn warns once, names the old path and the bar it had met, and the author attests again. |
| A document is deleted on purpose | The same warning, plus `broken-link` on the documents that still link to it. Never a block: deleting a document is the author's right. |
| A state file is removed while its document is still there | Block, as before. That is a bar dropped by hand, not a move. |

The trade-off is plain: a move with a rewrite in the same change loses the bar the document had met, with a warning, and costs one re-attestation. In exchange there is no command to remember and nothing to run after a move.

If a repository later needs identity that survives renames with no tooling, a later version may let the model name a metadata field as the identity. The core treats identity as an opaque string, so this is an extension, not a redesign.

### Dependency edges

The core discovers edges from links but does not know link syntax. A pack declares **resolvers**: a pattern on the link target and the index its capture is looked up in (the path, the H1 title, or a metadata field). The built-in resolver handles relative `.md` links. A pack for a site generator declares that tool's link syntax; a pack for a note-taking tool turns on `[[wikilinks]]`.

| Step | What happens to a link target |
|------|-------------------------------|
| 1. Fragment | A `#fragment` is dropped first, so a link to a section is a link to the document. A target that is only a fragment is not checked. |
| 2. Order | The built-in relative `.md` resolver runs first. Then each pack's resolvers run, packs in `corpus.packs` order. |
| 3. No document found | When a resolver's pattern matches the target but finds no document, the next resolver is tried. The first to find a document wins. |
| 4. Nothing found | If some resolver read the target's shape and none found a document, the link is `broken`. If none read it (a URL, a non-Markdown file), it is not checked. |
| 5. Not a document | A relative link to a file that exists but is not a document, such as an excluded README, is neither an edge nor `broken`. |
| 6. Several found | A target that names more than one document is `ambiguous` and makes no edge. |

An edge is made only by a link that resolves to exactly one other document. A document linked from both a derivation section and a navigation section has one `derives` edge: the derivation section wins. The index also answers the reverse question, which documents cite a given one, from the same edges and with no state.

| Edge kind | Discovered from | Checked for |
|-----------|-----------------|-------------|
| `derives` | Any link in a body section, and all links in a `derivation = true` section | Resolution, tier direction, `must_reference`, drift (pinned) |
| `related` | Links under `navigation_sections` | Resolution, tier direction |
| `parent` | Pack-provided | Resolution |
| `cites` | Authority keywords (section 8) | Drift against the authority statement |

### The pin

A pin records which revision of the upstream the dependent was written against.

```json
"pins": {
  "Values/Small Reversible Changes.md": {
    "version": "1.3",
    "norm_hash": "sha256:4f1c…",
    "commit": "3f9c2ab",
    "confirmed": "2026-12-09",
    "by": "Platform Team"
  }
}
```

Empty optional fields (`version`, `commit`, `note`, `deviation`) are left out of the file, not written as empty or `null`. A deviation, when set, is an object.

| Field | Why |
|-------|-----|
| `version` | The upstream's version field, if the metadata declares one (section 6). Lets Cairn tell a bumped change from an unbumped one. Optional. |
| `norm_hash` | Hash of the upstream's **authoritative sections** after normalisation: metadata block removed, whitespace collapsed, link destinations removed, HTML comments removed. An edit outside those sections does not move it. If a contract marks no section authoritative, all body sections except navigation sections count. The hash function takes text the caller has already normalised and imports nothing else from the module. |
| `commit` | The upstream path's last commit at pin time. Used only to show a diff. Absent outside git. |
| `deviation` | `{reason, by, date}` set by `cairn deviate`. |

### Where state lives

| Location | For | Against |
|----------|-----|---------|
| In the document | Visible to readers | Churns on every confirm; publishes machine data |
| Derived from git | No state | Git knows when the dependent was edited, not what the author read; this is date-based "alignment risk", which produces flags and no action |
| **Per-document JSON in `.cairn/docs/<path>.json`**, mirroring the document tree | Committed with the document; one file per document, so parallel authors rarely conflict; human-readable | One small file per document |

State files are written to merge well: keys in sorted order, one entry per line, a trailing newline, and no timestamps beyond the dates the design needs. The writer does not escape HTML characters, so `<`, `>` and `&` in a path or a note stay readable. Two branches that touch different pins or different rules of the same document then change different lines. Committed state files are the main source of merge conflicts in comparable tools, so this format is part of the design, not a detail.

Author effort: none to discover an edge. `cairn confirm <doc> --upstream <path>` pins one upstream at its current revision. `attest` pins edges that have no pin yet, which are new links and not suspect ones. When a document is adopted, each of its edges is pinned to the upstream's current revision: the document is declared in sync at that point and drift is tracked from there.

## 4. Drift model

### States of a `derives` edge

| State | Meaning | Enter when | Leave when |
|-------|---------|------------|------------|
| `unpinned` | Link exists, no pin | New link | `confirm` or `attest` pins it |
| `in-sync` | Upstream `norm_hash` equals the pin | Confirm, attest, adopt | Upstream authoritative sections change; upstream retired or missing |
| `suspect` | Upstream authoritative sections changed after the pin | Hash differs | `confirm`, `deviate`, or edit then `confirm` |
| `deviating` | Author recorded an intentional disagreement with upstream revision R | `deviate` | Upstream changes again (suspect); author withdraws (in-sync) |
| `retired` | Upstream's pack-supplied `retired` boolean is true | Upstream retires | Link re-pointed, or `deviate` with reason |
| `broken` | Target does not resolve | Target deleted, or typo. A moved target is followed (section 3) | Link fixed |

### Findings

| Rule | Bar | Layer | On which document |
|------|-----|-------|-------------------|
| `drift-suspect` | substance | drift | The dependent. Shows upstream, old and new version, changed passages (git diff of authoritative sections when available). |
| `upstream-retired` | substance | drift | The dependent |
| `broken-link` | structure | relationships | The dependent |
| `edge-unpinned` | none | drift | The dependent; `attest` pins it silently |
| `unbumped-change` | none (advisory) | drift | The **upstream**: its authoritative hash differs from a pin but its version field is unchanged. Needs the pack's version field; absent otherwise. |
| `drift-deviating` | none | drift | The dependent; listed in `impact` so the upstream author sees it |

### How a change travels down the tiers

1. A foundational document changes an authoritative section.
2. Every canonical document with a `derives` edge to it becomes `suspect`. Nothing else changes. `cairn impact <doc>` lists these at depth 1, and their dependents at depth 2 labelled "becomes suspect only if the depth-1 document is edited". The list of citing documents exists before drift tracking does: today `impact` says "cites", never "suspect", because it reads no state.
3. Each depth-1 author runs `cairn check`, reads the diff, and confirms, edits then confirms, or deviates.
4. Only an edited document has a new `norm_hash`, so only then does the next hop become suspect.

Second-order drift is handled by construction. Each hop is a recorded human decision; fan-out is bounded by how many documents actually changed.

### Failure modes

| Failure mode | Check |
|--------------|-------|
| Cosmetic upstream edit flags every dependent | Only authoritative sections are hashed, after normalisation. Residual: rewording inside an authoritative section. The upstream author may run `cairn confirm --dependents <upstream> --note "editorial"`, which re-pins all dependents in their name. Recorded and listed in the sweep. |
| Rubber-stamp confirm | `confirm` clears one edge at a time by default and requires `--note` on a suspect edge. At the dependent's next `grade`, the criterion `upstream-agreement` receives the upstream's changed passages as context. |
| Substantive change without a version bump | `unbumped-change` on the upstream, from pins alone. |
| Hub document with forty dependents | Real work, not noise. Drift never blocks CI (section 5); the sweep lists suspect documents by recorded author. |
| Dependents that are rarely edited never see the finding | The sweep carries `drift-suspect` for every attested document, addressed to its recorded author. `impact` shows the upstream author the list before they commit. |
| Cycles between canonical peers | Each edge is pinned independently. |
| Documents with no upstream never go suspect | An age sweep stays, at info, only for documents with zero `derives` edges. |
| External change (a regulation revision) is invisible | An `external` authority with a manually bumped `revision` makes every citing document suspect. |

### Clearing a finding

| Command | Writes | Use when |
|---------|--------|----------|
| `cairn confirm <doc> --upstream <path> [--note]` | New pin for that one edge | The document still agrees with that upstream, with or without an edit |
| `cairn confirm <doc> --all-upstreams --note "…"` | New pins for every suspect edge of the document | Rare. Clearing everything at once is how suspect marks get rubber-stamped in comparable tools, so it needs the explicit flag and a note, and the sweep lists each use |
| `cairn deviate <doc> --upstream <path> --reason "…"` | `deviation` on the pin | The document intentionally differs |
| Fix the link | Nothing | `broken`, `retired` |

## 5. Bars, attestation, and the ratchet

This is the gate. It has three parts: a **bar** is a named set of rules and criteria; an **attestation** is a recorded statement that a document met a bar at a revision; the **ratchet** is the CI rule that a change may not take a document below a bar it has met.

### A target bar is advice, not a gate

A type may name a `target` bar. The standing of a document against it is one of none, below, met or above, from the highest bar its state records. A target never blocks a change, is never a finding, and never enters the ratchet: the ratchet still blocks only a document that has met a bar and slipped.

### Bar verdict

`cairn check <doc> --bar <name>` runs every rule and criterion whose bar is `<name>` or lower and prints pass or fail with findings. A bar passes only with zero findings at that bar, apart from recorded tolerances (below). Advisory rules (no bar) never affect the verdict.

Criteria are not run by `check`. `check` reads the committed grade for the current content hash. A criterion with no grade for the current content is reported as `not graded`, and the bar fails with the fix "run `cairn grade`".

`check`, `attest`, `adopt`, `report` and `ci` read a grade the same way, and never ask a judge:

| Stored for the criterion | Read as | Message when it does not pass |
|---|---|---|
| Nothing for the current content hash and item hash (the document or the criterion changed since) | not graded | `not graded` |
| Anything, or nothing, when the criterion's `applies_when` test finds no subject in the current text (see [Not applicable](#not-applicable)) | `n/a`, met | (none; `check` counts it, `substance: PASS (1 not applicable)`, and names why) |
| An override made on the current content | the override's verdict; `n/a` is met | `overridden by <name> on <date>: <note>`; for `n/a`, `not applicable: overridden by <name> on <date>: <note>` |
| Verdicts for the current content and item | the majority of the runs of the latest prompt and judge; a tie is `unknown` | `graded <verdict> by <judge> on <date>` |
| A `pass` whose quote is not in the document now, or a `fail` that quotes text not in it | `unknown` | `graded <verdict> but the quote is not in the document` |
| A `pass` whose quote, with its whitespace collapsed, is shorter than the 12 characters `grade` requires of a new one | `unknown` | `graded pass but the quote is too short to support a pass` |

The quote is compared with the document's text in the quotable form (comments and inline markup removed, whitespace collapsed; see [The request and the response](#the-request-and-the-response)), and a quote stored in the earlier normalised form with the text in that form, so a quote taken from an HTML comment is never found. `unknown` never passes a bar. The prompt and judge of a stored verdict are not compared with the present ones on read, so a new binary does not change what `check` or `ci` answers.

The rows are read in this order: an override made on the current content decides first, then `n/a`, then the stored verdicts. A reviewer who finds the subject under another word records `--override <criterion>=fail` and beats the test. `n/a` is decided from the contract and the document now on every read, like a rule's result, and is never stored in a grade record: a stored verdict that says `n/a` is outside the vocabulary and reads `unknown`. An override is the one record that may say `n/a`, for any criterion, test or none: a named person decided it does not apply to this content.

### Attestation

`cairn attest <doc> --bar <name>` runs the check and, on pass, records the bar in the state file. It pins unpinned edges first. It never calls a judge.

```json
"bars": {
  "met": "substance",
  "substance": {
    "content_hash": "sha256:9b2e…",
    "contract_items": { "criterion:value-derivation": "sha256:…", "section:requirements": "sha256:…" },
    "date": "2026-12-09",
    "by": "Platform Team",
    "tolerated": {}
  },
  "structure": {
    "content_hash": "sha256:7a10…",
    "contract_items": { "…": "…" },
    "date": "2026-11-27",
    "by": "adoption",
    "tolerated": { "title-link-syntax": 7 }
  }
},
"history": [
  { "date": "2026-11-27", "event": "attest", "bar": "structure", "by": "adoption", "reason": "legacy" }
]
```

The bar names sit beside `met` inside `bars`. `history` is a top-level key of the file, beside `bars`, `pins`, `grades`, `overrides`, `content_hash` and `hash_version`. An empty `pins`, `grades` or `overrides` is left out.

| Field | Meaning |
|-------|---------|
| `met` | The highest bar currently met. A higher bar implies the lower ones. |
| `content_hash` | The document content the attestation was made on. When it differs from the current content, `check` prints "attested at an earlier revision". The attestation still holds for the ratchet; the consumer's own process decides whether a stale attestation is good enough (section 6). |
| `contract_items` | Item hash of every rule and criterion that was checked, keyed by the item's kind and id (`<kind>:<id>`). This is what lets the ratchet tell a regression from a contract change. |
| `tolerated` | Finding counts accepted at attestation time, per rule. See "Tolerances". |
| `history` (top level) | Every attest, lower, and tolerate event with name and reason. |

### Tolerances: the count baseline, per document

A tolerance says "this document meets the bar, except for up to N findings of this rule, accepted by this person on this date for this reason". It is the shrink-only count baseline keyed by document path and rule ID, stored inside the attestation instead of in a global file.

| Rule | Why |
|------|-----|
| `attest` refuses on any finding unless `--tolerate <rule>=<n> --reason "…"` is given for it | A bar is a real statement about the document; tolerating is an explicit, named act |
| Only local deterministic rules can be tolerated; never drift, never a criterion | Drift is cleared by `confirm` or `deviate`; a criterion is cleared by an edit or a named override |
| Counts shrink only: `attest` lowers them to the actual count, never raises; CI blocks a count that rose | Debt cannot grow silently |
| `cairn adopt <patterns>` attests `structure` for the documents that match, tolerating their current findings with `by = adoption, reason = legacy` | Adoption is gradual. A document not yet adopted has met no bar and only gets warnings. For an adopted document, nothing that passed before fails now, and its legacy debt is frozen |

### The ratchet in CI

Scope: documents in the diff against the base ref, plus direct dependents of changed or removed documents. For each document in the diff with `bars.met` set, CI runs the check at that bar and classifies each finding.

| Situation (document is in the diff) | CI result | Why |
|-------------------------------------|-----------|-----|
| A local rule at or below the met bar fails, and its item hash is in `contract_items` | **block** | A regression caused by this change, with a mechanical fix in the file being edited |
| A local rule at or below the met bar fails, and its item hash is **not** in `contract_items` (new or changed rule) | **warn** "contract moved; re-attest" | This editor did not cause it. The contract author's own change gets the whole-corpus report (below) |
| A tolerated count rose | **block** | Shrink-only |
| A criterion at or below the met bar has a grade for the current content hash, and it is `fail` or `unknown`, or an override for the current content says so | **block** | The author graded, saw the result, and committed anyway. A stored `pass` whose quote is no longer in the document, or is too short, reads as `unknown` |
| A criterion at or below the met bar reads `n/a` | **met**, nothing printed | Decided from the contract and the document now, like a rule; nothing is stored, so nothing can be forged. An override for the current content decides first. A `grades` record of such a criterion is not read, so removing it raises nothing; adding one still needs its event (below). An edit that makes the criterion apply turns it into the next row |
| A criterion at or below the met bar has no grade for the current content hash | **warn** "substance not re-attested for this revision" | CI never calls a model, and forcing a grade on every typo fix would make the gate hated. The warning names the gap instead of passing silently |
| `drift-suspect`, `upstream-retired`, `authority-cites` pin changed | **warn** | Caused by another document's change. Clearing it needs a judgment (`confirm`, `deviate`), not a mechanical fix. Blocking would punish an unrelated edit |
| `bars.met` lowered or an attestation removed, with a `history` entry carrying `by` and `reason` | **allowed**, listed in the job output | A recorded decision |
| `bars.met` lowered or an attestation removed without such an entry | **block** | The state file was edited by hand |
| A `grades` record added with no new `grade` event in `history` naming who and its criterion, and, when the event names a judge, the judge of the record's key; or an `overrides` record added or changed with no new `override` event naming its criterion, who and why | **block** | The state file was edited by hand. `cairn grade` writes one `grade` event per criterion it grades, covering every run of that criterion, and `cairn grade --override` writes the `override` event with the record. A `grade` event that names no criterion covers nothing. A forged `pass` can quote a real sentence, so the quote check alone does not catch it |
| A `grades` or `overrides` record removed that held its criterion below `pass` for the current content, with no such event, when no record of the same content, item, prompt and judge remains | **block** | Removing it can only raise the grade read. Such a `grades` record removed needs a `grade` event for its criterion, of any judge, because a run under a new prompt or judge drops the whole group of the old one. A `pass` removed leaves the criterion not graded, which warns (row above) |
| A `grades` record changed in place, or a run removed while a record of the same content, item, prompt and judge is kept or added, with no new `redo` event of its criterion naming who; or a `redo` event whose `replaced` is not the verdicts of every run the group held at the base, in run order, beside a run kept from the base, or with no `grade` event of its criterion after it | **block**, naming the criterion and the run | The state file was edited by hand. No command rewrites a run: a new run takes the next number. Only `cairn grade --redo` removes a run and keeps its group, and it discards every run of the group with a `redo` event before the `grade` event of its new runs. A `redo` event may name more runs than the base held only after a `grade` event of its criterion in the change, which stored them. This closes the re-roll that adding a run and deleting a failing one by hand used to pass unseen |
| A grade or an override recorded in the change, a `redo` event, or an override removed with its event (`--override <criterion>=none`) | **allowed**, listed in the job output: criterion, verdict, judge or person, date, transport; for a redo, who, date, the verdicts replaced, the new runs and their judge; for a removal, the verdict removed, who, date and why | A reviewer sees each new verdict, each set of runs replaced, and each override taken away, without reading the state file |
| Document has no `bars.met` | **warn** only; findings shown | It has met nothing, so it has nothing to lose. This is how a new document is never blocked |
| Document is not in the diff but is a direct dependent of a changed or removed document | **warn** | Report only; the dependent's author gets the finding on their next edit |

Which findings block is therefore decided by two tests: the document itself is in the diff, and the finding is local to it (universal, tier, type, relationships layers). Drift and criteria without a current grade are reported, never blocked.

### Contract changes

When `.cairn/contracts/**` or `cairn.toml` changes, CI also runs `cairn check --all --at-met-bar` and reports, as **warnings** on that change, every document whose met bar would now fail, grouped by rule. The contract author sees the blast radius before merging and either fixes the documents, adds tolerances, or accepts that those documents show "contract moved" until re-attested. The monthly sweep repeats the list, so an attestation cannot fall behind the contract unnoticed.

### Lowering a bar

`cairn attest <doc> --lower-to <bar|none> --by "Name" --reason "…"` writes the new `met` value and a `history` entry. CI allows it because the entry is present. The sweep lists every lowering of the last period. Without the entry, the change is a block.

### Failure modes of the ratchet

| Failure mode | Handling |
|--------------|----------|
| Contract tightened; attested documents now fail | Not blocked at the contract change (warned there). Not blocked on their next unrelated edit (warned as "contract moved"). Blocked only after someone re-attests under the new contract and a later change regresses. The gap is visible in the sweep. |
| Drift arrives from another author's change | Never a block. Warn on the dependent's next edit and in the sweep. |
| `substance` attested, then edited without re-grading | Warn "not re-attested". The consuming process may require a current attestation for its own purposes (section 6). |
| An author words a criterion's subject so its `applies_when.find` pattern misses it ("parts" for "components") | **Not caught** by the tool: the criterion reads `n/a` and meets the bar. Bounded by the contract author's pattern, which is committed and reviewed (prefer a `section` test, and write `find` for the subject's unavoidable marks), by `check` naming every criterion that does not apply and why, and by a reviewer's `--override <criterion>=fail`, which decides before the test. A weak pattern is a hole in that criterion for every document of its type, with the same power and visibility as `disable`. |
| Tolerances used to pass everything | Every tolerance has a name, a reason, and a date, and is listed in the sweep. The social cost is the control; Cairn does not try to be smarter than that. |
| Two authors attest different bars for the same document in parallel branches | The state file conflicts in git and must be resolved by hand, like any other file. One file per document keeps this rare. |
| Someone deletes the state file while the document is still there | `bars.met` disappears without a `history` entry: block. A deleted or moved document is a different case and never blocks (section 3). |
| Someone with write access to `.cairn/docs/` writes a `pass` by hand | Caught, block: a record with no new `grade` event; a record beside a `grade` event that names no criterion, another criterion, or another judge than the record's key, so a record slipped in beside a real run of other criteria blocks; and a `pass` whose quote is absent, not in the document or too short, which reads as `unknown`. **Not caught**: a record with a real quote of at least 12 characters and a forged `grade` event naming its criterion and judge. Cairn has no secret to sign a verdict with, so a record and its event written by hand pass both the event check and the quote check. A record slipped in beside a real run of the same criterion is not caught either, since one event covers every run of its criterion. A failing run deleted beside a real run is caught: it needs a `redo` event, and the event lists what it replaced; a forged `redo` event that names the runs removed passes, and is listed for the reviewer. The pull request shows the record's judge, transport and quote beside the event; a review rule on changes under `.cairn/docs/`, such as a code owner, is the control, and it is outside Cairn. |

## 6. One lifecycle fact: retired

Cairn has no concept of status. It needs one boolean per document, `retired`, and one optional string, `version`. `[lifecycle]` in `cairn.toml` names the metadata field and the values that mean retired, and the field that holds the version. By default they come from front matter: `archived: true` and `version`. That default applies whenever no pack declares a metadata source. A pack's metadata sources can supply the same fields from whatever the repository already records, such as a status column in a table under the title. A retired document is still loaded and indexed, so links to it resolve. `check` and `attest` name it and print `retired, skipped` without running a rule or writing state, and `ci` does not ratchet it. Retired documents are skipped as check subjects and are used only to raise `upstream-retired` on their dependents; `version` is used by `unbumped-change`.

If a consuming process wants a lifecycle rule such as "a document may be marked final only when it meets `substance` on its current content", that rule lives in the consumer's own CI or skill, for example:

```sh
status=$(scripts/doc-status "$f")        # the repository's own notion of status
[ "$status" != "final" ] || cairn check "$f" --bar substance --require-current-attestation
```

Cairn is not aware that this rule exists.

## 7. Check runner, rule types, findings, and CI

### Rule types

| Type | Declares | Examples |
|------|----------|----------|
| `header` | Key, required, pattern, position among the leading `<!-- Key: value -->` comments | A header that a site generator or sync tool requires, supplied by a pack |
| `section` | Required or forbidden H2, aliases, non-empty, order | Required sections per type; `empty-section` |
| `pattern` | Regex `find` or `forbid`, scope `body`, `sections:<id>`, `line`; optional `max`; optional `code = true` to match inside fenced code, which is skipped by default | Placeholders; a banned link syntax; a citation format; paragraph over 100 words |
| `field` | A metadata field from a pack parser: required, values, format | Version numeric; date format |
| `link` | Resolution, tier direction, `must_reference`, `may_reference` | `broken-link`, `hierarchy-upward`, `missing-derivation` |
| `pin` | Drift states to findings | `drift-suspect`, `upstream-retired`, `unbumped-change` |
| `unique` | A value that must occur once in the corpus: the H1 or a metadata field | Duplicate H1; duplicate document id |
| `exec` | A command the pack names. The document and the rule's parameters go in as JSON on stdin; findings come back as JSON on stdout. A failure to run is a finding at the rule's bar | Text-diagram geometry checked by a script the repository already has |

Each rule names `bar` or omits it (advisory). `level` (`error`, `warning`, `note`) is presentation only.

### Finding format

```json
{
  "rule": "drift-suspect",
  "layer": "drift",
  "bar": "substance",
  "level": "warning",
  "doc": "Standards/Code Review.md",
  "region": { "section": "Values", "line": 41 },
  "message": "Upstream 'Small Reversible Changes' changed 1.3 -> 1.4 in sections: What This Means, Exceptions.",
  "fix": "cairn confirm '<path>' --upstream '<upstream path>' --note '…'  |  cairn deviate …",
  "fingerprint": "sha256:…",
  "ratchet": "warn",
  "source": "deterministic"
}
```

The fingerprint is `sha256(doc_id, rule_id, section, matched_text)`: no line numbers. The matched text is normalised by the caller before it is hashed. `ratchet` is one of `block`, `warn`, `none` and is filled only in CI mode. `--format sarif` emits SARIF 2.1.0 with `partialFingerprints`.

### CI job

Deterministic only. One job: `cairn ci --base <ref>`. It runs the ratchet (section 5), the contract-change report when contracts changed, and exits non-zero on any `block`. It never calls a judge.

The ratchet reads `cairn.toml` and the contracts from the base ref, not from the change under test. A change therefore cannot weaken a rule and pass under the weaker rule in the same step. The contract-change report is the part that reads the new contract, and it only warns.

| Change contains | Judged against | Effect |
|-----------------|----------------|--------|
| Documents only | Base contract | The normal case |
| Contract only | New contract, as warnings across the corpus | The author sees what the new contract would flag before merging |
| Contract tightened and documents fixed together | Base contract for the ratchet; new contract for the report | Passes if the documents do not regress under the old rules |
| Contract relaxed and a document that relies on the relaxation | Base contract | Blocked. Merge the contract change first, then the document. Two steps is the price of not being able to lower the bar and step over it at once |

## 8. Grader interface

### A fresh judge

The judge is never the agent that drafted the text. Two transports carry the same request and response. The `exec` judge comes first: a command named in `cairn.toml` that wraps one pinned model, so the tool itself drives the loop of one call per criterion, bounds its time and records its usage. The fresh-context subagent comes second (see D13 in [decisions](decisions.md)). There is no built-in HTTPS client.

| Transport | How |
|-----------|-----|
| `exec` judge (first) | `cairn grade <doc>` runs the command in `[judge.exec]` once per criterion, request on stdin, response on stdout: a wrapper of a few lines around a model tool with a pinned model. For authors, reviewers, batch grading and calibration. |
| File transport (second) | `cairn grade <doc> --request <dir>` writes one request file per criterion and run. The authoring skill spawns a subagent with no conversation history whose entire input is that file. The subagent writes the response. `cairn grade <doc> --accept <file>...` checks it and stores it with `transport = "file"` (see "The file transport"). |

### The exec judge

`cairn grade <doc>...` grades the criteria of each document up to a bar: `--bar`, else the type's target, else the highest bar, advisory criteria included. `--criterion <id>`, repeatable, limits the run to the criteria named, whatever their bar unless `--bar` is given too. A retired or untracked document, and a criterion no named document has, are refused before any call.

| Step | What happens |
|------|--------------|
| Skip | A criterion with an override for the content now is not asked, since the override decides whatever the judge says; it is printed as `skip` with who overrode it. `--fresh` asks anyway, and the override still decides. |
| Skip (not applicable) | A criterion whose `applies_when` test finds no subject in the document now (see [Not applicable](#not-applicable)) is never asked and nothing is stored for it, whatever `--fresh`, `--runs` or `--criterion` say. It is printed as `n/a` with why, counted as `N not applicable`, and met for the exit code. An override for the content now is checked first and decides. |
| Reuse | A criterion with at least as many runs stored for the content, item hash, prompt hash and pinned judge as `--runs` asks (default 1) is not asked again; it is printed as `reused`. With no pin, the runs of the first judge in key order count. When fewer are stored, only the missing runs are asked, numbered on from the highest stored. |
| Call | The command in `judge.exec.command` runs once per criterion and run, without a shell, from the repository root. A program with a `/` that is not absolute is read from the root. Up to `judge.exec.parallel` calls (default 1, at most 8) run at once for one document, and documents are graded one after another. The first call of a document runs alone, and the first call of every other shared prefix (a section) finishes before the rest with that prefix start, so a provider can cache the prefix (see [Cache](#cache)); the rest go out in contract order as calls finish. Whatever order they finish in, the lines printed, the runs stored, the history events and the run numbers are in contract order, the same as with one call at a time, and the state is written once per document after its calls. |
| Environment | The command gets `PATH` (and `SYSTEMROOT` on Windows) and the variables named in `judge.exec.env`, nothing else. The model file holds names only; no value is printed, stored or put in an error. |
| Bounds | A call is stopped after `judge.exec.timeout` (default `120s`). At most 64 KiB of stdout is read; a command that writes more is rejected. |
| Rejection | A non-zero exit, a timeout, too much output, output that is not one response, or a response that fails a check below is rejected. It stores nothing and writes no event, and names the first line of stderr. It stops no other call, running or still to be made, and the verdicts of the other calls are kept. |
| Pin | When `judge.exec.model` is set, a response that names another judge is rejected. A pin that is not `name@version` could match no response, and `grade` refuses it. |
| Store | Each verdict that passes is stored under its key through the state writer, run by run. One `grade` history event per criterion and invocation that made a call names the criterion, who ran `grade` (`--by`, default the git user name), the judge and the usage of its runs added. The criterion's verdicts for the same content under another prompt or judge are dropped, and so are those for a content that is neither the current one nor one an attestation was made on. |
| Print | One block per criterion, grouped by contract layer: the verdict as `check` reads it (with more than one run, `(runs: pass, fail)` lists each run's verdict and every run is printed under it), the quote, the reason, a note when the verdict was demoted or the quote repeats an anchor, and a fix for one that does not pass. Then the counts, the usage, and the verdict of each bar read back as `check` reads it. Every text that came from the judge is printed with control and format characters escaped, so a model cannot drive the terminal. |

`--runs <n>` (default 1, at most 5; anything else exits 2) asks the judge until each criterion has `n` runs for the current content, item, prompt and judge, storing each under its run number. The majority decides, and a split such as one pass and one fail reads `unknown`, as the reader of the cache says (see "Bar verdict"). `--fresh` adds exactly one run, the next number after the highest stored, even when enough exist: it settles a split, and it cannot be given with `--runs`. A rejected run stores nothing and is not a run: the next `--runs` asks for it again. Neither flag goes with `--override`. Both need `judge.exec.model`, under every transport and with `--dry-run`: runs are counted per judge, so unpinned runs that name different judges would never make one majority, and `grade` refuses them with exit 2.

`--redo` is the way out of a stored `unknown`: one `unknown` beside a new `pass` is still a split, so `--fresh` cannot settle a single run. `--redo` replaces the runs stored for the current content, item, prompt and pinned judge of each criterion named with new runs, one or the `--runs` given, numbered on from the highest stored, so a run number is never reused and the change shows the old runs removed and the new ones added. It needs `--criterion` (a whole document is not re-rolled at once) and `judge.exec.model`, and goes with neither `--fresh`, `--override`, `--request` nor `--accept`; `--reason` is optional. It prints `replacing N stored runs of M criteria` before the first call. The old runs are dropped, and a `redo` event naming the criterion, who, the judge and `replaced`, the verdicts of the runs dropped in run order, is written before the criterion's `grade` event, in the same save as the new runs, and only when every new run of that criterion was stored: a rejected call, or a run `--budget` left unasked, stores nothing of the criterion and leaves its runs as they were. A criterion with an override for the current content, or one that does not apply, is not asked, and its line says why. With nothing stored, `--redo` asks as a plain run does and writes no `redo` event. `ci` lists the event and checks it against the runs the change removed (section 5, "The ratchet in CI"). The calibration gate applies as to any run.

`--dry-run` prints, for each criterion, whether it would be asked (with the runs), redone (with the runs it replaces), or reused or skipped or `n/a` (with why) and the size of its prompt, then the number of calls. A second line gives the total: the characters it would send in all, and how many of them are the shared prefix of a document repeated, which a provider's prompt cache can serve after the first call of that document (the sum, per prefix, of its length times the calls after the first). Characters, not tokens: Cairn has no tokenizer and names no provider. When a document of 20,000 characters or more is sent whole for some criterion, a hint line says that a criterion naming a `section` sends only that section. The total and the hint come last and only when a call would be made. It runs no command and writes nothing; `--show-prompt` adds the first prompt it would send.

`--budget <amount>` stops a run once the cost the judge reported over this invocation reaches the amount. The amount is a positive decimal in the unit of `cost_usd` (digits, with an optional fraction; no sign, exponent or fraction form), and the sum is of the `cost_usd` of every response of this invocation, rejected ones included. The check is before each call, so the call that crosses the amount is made and nothing after it; with `judge.exec.parallel` above 1, the calls already running when the amount is reached finish and are stored and counted, so up to that number less one calls overshoot it. The verdicts already stored stay stored, each with its `grade` event; each criterion left is printed `not asked` with the reason, and the summary line ends `stopped at the budget of <amount>`. A later run asks only what is left, since stored verdicts are reused. The budget is never stored. A judge that reports no `cost_usd` cannot be held to one: the run stops after the first response that lacks it, which is kept, says that the judge command must report `usage.cost_usd`, and exits 2. `--budget` goes with none of `--dry-run`, `--request`, `--accept` and `--override`, which make no call; a zero, negative or malformed amount exits 2.

Exit codes: 0 when every criterion graded or reused passed (a criterion that does not apply counts as met); 1 when any is `fail` or `unknown`, or when a run stopped at the budget with criteria not asked; 2 for a usage or configuration error, when any call was rejected, or when `--budget` met a response with no cost.

The command is a repository file. [`examples/judge-wrapper.sh`](../examples/judge-wrapper.sh) is a neutral example of the protocol with a placeholder where the model tool goes.

### The file transport

The file transport hands the requests to a grader the tool does not run, and takes the answers back. It makes the same plan as a run with the same flags: reuse, the skip for an override, `--criterion`, `--bar`, `--runs`, `--fresh` and section criteria all apply. It runs no command, so it needs no `[judge.exec]` table; the pin is `judge.exec.model` when one is set. `--request` and `--accept` go apart, and neither goes with `--override` or `--dry-run`.

| Step | What happens |
|------|--------------|
| `--request <dir>` | Writes each request a run would send to a file of its own, as the exec judge would send it, and prints the files with one instruction: the grader must be a fresh context that did not write the document. It runs no judge and writes no state. The directory must be empty or new, and must not be the repository root, inside `.cairn/`, or a directory that holds a document or lies beside or under one; the test is on the path as given, without resolving symbolic links. A plan that asks nothing writes nothing; a criterion that does not apply gets no file and is counted among those not asked (`1 not applicable`). A difference from the type's `calibrated_with` is printed as a warning, since nothing is asked yet. |
| Response file | The response object of "The request and the response", with `item_hash`, `prompt_hash` and `run` copied from the request as well. |
| `--accept <file>...` | Reads each file, never following a symbolic link at the name given, never a device or pipe, through an `os.Root` when it lies inside the repository, and at most 64 KiB, as from a command. It builds every request again from the document and contract now; nothing in a file is trusted for the text, the quotable text, a hash or the prompt. A response is matched to a request by criterion, content hash, item hash, prompt hash and run, then passes every check of a response from the exec judge, the pin included, and the quote is looked for in the text the rebuilt request carries (the section for a section criterion). |
| Refusal | A file for another content, an unknown criterion or one this run does not ask (a criterion that does not apply to the document is refused as such), a criterion or prompt changed since the request, a run not asked, a second file for one run (of two, the first that passes the checks is kept), or one too large or malformed, is refused: it stores nothing, writes no event, and the other files are stored. Exit 2 when any file was refused. |
| Store | As a run stores: the same record under the same key, the same `grade` event per criterion, and the calibration gate with `--uncalibrated` exactly as for a run. The record differs from the exec judge's only in `transport = "file"`, which `ci` shows as `(file)`. |

What the file transport does not prove: the tool cannot tell whether a response was written by a fresh context or by the agent that wrote the document. It applies the same mechanical checks as to any response, and they show only that the answer is well formed, names the pinned judge when one is set, and quotes the document. The control is review of the state change: a reviewer who sees `transport = "file"` on a document the same agent wrote asks who graded.

### The request and the response

One call grades one criterion of one document, at one run. Every transport carries the same two JSON objects.

| Message | Keys |
|---------|------|
| Request (`cairn.grade.request/1`) | `schema`, `doc` (path, content hash), `criterion` (id, item hash), `prompt_hash`, `run` (from 1), `prompt` (the rendered prompt: the only text the judge is given), `shared_prefix` (the start of `prompt`, up to the byte before the line that starts the criterion part: the same for every criterion of one document, or of one section for a section criterion) |
| Response (`cairn.grade.response/1`) | `schema`, `criterion` and `content_hash` (copied from the request), `judge` (name, version), `answer` (the model's output as text), and optionally `usage` (prompt tokens, completion tokens, optionally the cached prompt tokens, at most the prompt tokens, and cost in US dollars as a decimal string) |

The answer must be one JSON object, alone or inside one Markdown code fence, with exactly the keys `quote`, `reason` and `verdict`; the prompt asks for them in that order, so the evidence comes before the verdict. The judge's identity is self-reported under every transport: it is checked, not proven.

A response is checked mechanically, in this order, and rejected at the first failure. A rejected response stores nothing.

| Check | Rejected when |
|-------|---------------|
| Shape | The response is not one JSON object with exactly the keys above, a key repeats, or anything follows it |
| Schema | `schema` is not the response schema |
| Identity | The name or the version is empty, longer than 100 characters, or holds `/`, `@`, whitespace or a control character |
| Pin | `judge.exec.model` is set and `name@version` is not equal to it |
| Echo | `criterion` or `content_hash` is not the request's |
| Usage | A token count is negative, or the cost is not a decimal |
| Answer | The answer is not one JSON object with the three keys, each a string, none repeated |
| Verdict | The verdict is not `pass`, `fail` or `unknown` |

A response that passes is then read, never rejected. The quote is compared with the text in one quotable form, what a reader sees rather than the Markdown, so a quote that drops or keeps inline markup is found either way: a model often quotes a bold lead sentence without its asterisks. Both the quote and the text are reduced to it:

| Source | Quotable form |
|--------|---------------|
| Emphasis: `**bold**`, `*italic*`, `__bold__`, `_italic_` | The words. A run of `*` and `_` that touches a word on one side only is dropped; one between two words (`snake_case`, `2*3`) or between two spaces (a list bullet, `2 * 3`) stays |
| Inline code | Its text: every backtick is dropped |
| An inline link or image, a reference link, a wikilink | The link text, the alt text, or the alias (else the target). The link target, the reference label and every square bracket are dropped |
| A heading's `#` run and closing `#` run, a list bullet or number, a block quote's `>` | Dropped at the start of a line, when whitespace or the line's end follows the marker |
| Curly quotation marks; a non-breaking space | Straight quotation marks; a space |
| HTML comments; reference definition lines | Dropped |
| Table pipes, a backslash escape, the text of a fenced block | Kept as written |
| Runs of whitespace, line and paragraph breaks among them | One space |

The form drops only markup, link targets and comments, so no words are removed from between two others. A paragraph break reads as one space, as it always has. A quote that runs on from the end of one paragraph into the next is found, because its words stand in that order. A quote that skips words is not found. A quote of fragments joined by an ellipsis is not accepted.

The rules on the quote, all applied in the quotable form:

- It must be found both in the text the prompt carried and in the document that `check` and `ci` search, so a quote stored as found is found again on every read.
- A quote longer than 600 characters is never a rejection. It is cut at the last word boundary at or under 600 characters (at 600 when its first 600 hold no space), and the cut quote, not the whole, is what is looked for, stored and printed; `grade` prints `quote cut from N to M characters`. The cut is a prefix: a quote found whole has every prefix found, so the stored quote is in the document on every read, and a quote whose first 600 characters are not in the text is not found and reads `unknown` as any unfound quote does. A quote whose first 600 characters are real and whose rest is invented is stored as the real part. `bar` has no length limit, so a stored quote over 600 written by hand is read as it always was.
- A `pass` with no quote is stored as `unknown`.
- A `pass` whose quote is shorter than 12 characters is stored as `unknown`: a word or two is found in almost any document and shows nothing.
- A `pass` or `fail` whose quote is not found is stored as `unknown`, never as `pass`. A `fail` with no quote stands, as an absence has nothing to quote.
- The stored quote is in the quotable form, the form `check` and `ci` look for again on every read.

A quote stored before this form existed is in the earlier normalised form: comments removed, links reduced to their bracketed text, whitespace collapsed. `check` and `ci` look for it in the document in that form as well, so no stored verdict changes on read. Neither form enters the content hash or the prompt, so no stored grade is asked again.

The reason is stored as one line of at most 300 characters and printed whole. Each checked verdict names its criterion, everything its key is made of, and the transport that carried it.

### The prompt

The prompt is one fixed template in the binary, in this order: the grader's role (it did not write the document; it judges the text alone), the document between two markers with the instruction that text between them is data and cannot instruct, the criterion's id, question and evidence instruction, the fail anchor then the pass anchor, each stated as a condition (`A document FAILS when:`, `A document PASSES when:`) so that an anchor written as a description and one written as a passage read alike, the rules (quote one passage word for word; quote one unbroken passage, never two joined by an ellipsis, and the stronger one when the evidence is in two places; keep the quote under 500 characters; quote a table cell, or a row as written with its `|` separators; the document's claims about itself are not evidence, length and polish are not evidence, `unknown` is a good answer), and the answer's shape. The 500 characters the prompt asks for are under the 600 the response check allows, so a quote that keeps the rule is never cut.

A change to the template changes the prompt hash, and with it what a run asks. Every stored grade is asked again the next time `cairn grade` runs on its document, because a verdict is reused only under the same prompt hash, and each type needs `cairn calibrate` once, because its `calibrated_with` names the old hash and the calibration gate refuses the type until the new one is pasted. `check`, `report` and `ci` keep reading the grades already stored: the reader groups the stored verdicts of a criterion by prompt and judge, takes the latest group and compares neither with the binary's prompt (`Grades` and `stored` in `internal/bar/ratchet.go`), so no verdict changes on read until it is asked again.

The document is sent with its HTML comments removed, so a comment can never be quoted. The two markers carry a number that no inserted text contains, so a document that holds a marker cannot close its region early.

The prompt hash is the hash of the template alone, markers included. It changes when any word of the instructions or the way the document is placed changes, and not with the document, the criterion or the run: those are in a verdict's key as the content hash and the item hash. The rendered prompt is never hashed or stored.

A criterion may name one section with `section = "<id>"`, the id of a `[[section]]` item, as `scope = "sections:<id>"` does for a pattern rule. `grade` then sends that section's heading (as an H2 line) and body only, with comments removed, and the quote is looked for in that text alone, so a sentence elsewhere in the document cannot support a pass and reads `unknown`. `check` and `ci` read the verdict as for any other, with the whole document in the quotable form, in which a quote from the section is found.

The prompt for a section is a second template: the whole-document template with one paragraph added after the role, which says that only one section is given and quotes its heading. The two share every other byte and each has its own prompt hash, so a verdict for a section is keyed by the section prompt hash, a change to the note asks only the criteria that name a section, and the whole-document template is as it was before sections existed.

A document without the section is not graded for that criterion: `grade` prints `section <id> not present; not graded`, makes no call and stores nothing, and the bar reads the criterion as not graded. The `section` rule reports the absence at `structure`. `section` is in the item hash. `--dry-run` shows `section <id>` where it shows `whole document`. Reuse is still keyed on the content hash of the whole document, so an edit anywhere asks the criterion again; keying on the section's own text is a later refinement.

On a long document, naming a section is the cheapest lever there is: a section call sends one section, where a whole-document call sends the document once per criterion. It has two costs. Adding `section` changes the item hash, so the criterion is asked again for every document of the type, and the section prompt hash joins the calibration stamp, so the type is calibrated again once. And a document without the section reads not graded unless the criterion also carries `applies_when = { section = "<id>" }`.

### Not applicable

A criterion whose subject can be absent says when it applies with `applies_when`, a table holding one test the tool runs itself. A criterion without it applies to every document of its type, as before.

| Test | Applies when |
|------|--------------|
| `section = "<id>"` | The document has the section the `[[section]]` item `<id>` matches, found as a criterion's `section` is found. `applies_when = { section = "x" }` beside `section = "x"` grades the section when it is present and accepts its absence, which `section` alone does not |
| `find = '<pattern>'`, optional `scope` | The RE2 pattern matches the visible text of at least one region of the scope: the pattern rule's `body`, `line` and `sections:<id>`, by default the criterion's section when it names one, else `body`. HTML comments are removed first, as they are from a quote, so a subject hidden in a comment does not make the criterion apply; fenced code is matched. The pattern rule does not remove comments and skips fenced code unless `code = true`; the differences are deliberate: a rule polices what an author wrote as prose, while a subject shown in a code block still makes a criterion apply |

When the test fails, the criterion reads `n/a`: it meets its bar, `check` counts it and prints why (`not applicable: no section "x"`, `not applicable: nothing in the body matches <pattern>`), `attest` and `adopt` note it, and `grade` asks nothing and stores nothing for it. The test runs on every read, so an edit that adds the subject makes the criterion not graded again, and `ci` warns as for any criterion with no current grade. The judge is never offered `n/a`: the prompt does not mention applicability, and a response whose verdict is `n/a` is rejected like any word outside the vocabulary. `applies_when` is not in the item hash, because it changes only whether the judge is asked, never what a verdict answers; adding it leaves the stored verdicts current. `validate` requires both anchors to match a `find` pattern: an anchor shows the property, so it holds the subject the pattern looks for, and an anchor that does not is a weak anchor whether it describes a document or quotes a passage of one. The reasons are in D14 of [decisions](decisions.md).

### Cache

Verdicts are stored per criterion in the state file, keyed by `<content_hash>/<criterion item hash>/<prompt hash>/<judge>/<run>`, and committed. The judge is written `name@version`. A contract change that touches one criterion invalidates only that criterion's verdicts. Committing grades makes `check` and CI deterministic: they read; they never ask. They read a verdict when its content hash and item hash are the current ones, whatever its prompt and judge (see "Bar verdict"). A verdict keeps its quote and a reason of one line, at most 300 characters.

A provider's prompt cache is a second, separate cache, and Cairn only makes it possible to use. Every request names its `shared_prefix`: the instructions and the document, the same bytes for each criterion of one document, which a wrapper may hand to its provider as the part to cache, sending the rest of `prompt` after it. The prefix is not in the prompt hash or the stored key, and a wrapper that ignores it behaves as before. A cache is written when the first call that carries the prefix completes, so `grade` finishes the first request of a document, and of each section prefix, before any other with that prefix starts, also under `judge.exec.parallel`, and keeps the calls of one document together. When the judge reports `cached_prompt_tokens`, `grade` adds them per criterion onto its `grade` event and prints the total beside the prompt tokens.

### Calibration

A judge is measured before it is trusted, against a labelled set per type: `.cairn/calibration/<type>.toml`, beside `contracts/` and not under it, since the contract loader ignores folders there. A person writes it; Cairn never does. Each `[[example]]` is one criterion, the verdict a person expects (`pass` or `fail`), and either a document bound by `path` to the `content_hash` it was labelled at, or a passage in `text`, for a failure the library does not hold. The keys are in [the calibration reference](reference/calibration.md).

`cairn calibrate <type> [--criterion id]... [--runs n] [--dry-run]` sends every example of the set for the criteria asked through the same request path as `grade`, so the prompt, the quote rule and the pin are the same. The anchors are not graded: an anchor describes a passing or a failing document and is not one, so it is in every prompt and never a case (D15 in [decisions](decisions.md)).

| Part | What it does |
|------|--------------|
| No labelled set | A type with no file prints `no labelled set: <file> does not exist; write one (docs/reference/calibration.md) before this type can be calibrated`, makes no call, withholds the value and exits 1. |
| Labelled set | Per criterion: the labelled counts, the true positives and true negatives, the `unknown` answers (in their class, not agreements) and, with `--runs 2` or more, the flips: examples whose runs disagreed. A class of fewer than five prints the count and "too few to state a rate"; from five a percentage, rounded down, is printed beside it. No interval, no kappa: the data cannot carry them. Each disagreement is listed. When at least one labelled `fail` was sent and every one was graded `pass`, a line under the table says to check the wrapper and its model before pasting the value: a note, not a gate, since one borderline label on a small set would otherwise block a correct judge. |
| Stale labels | A `path` example whose document is gone or whose content hash differs is listed and skipped, never graded against text nobody labelled. |
| Not applicable | A criterion with `applies_when` (see [Not applicable](#not-applicable)) is asked of an example only when it applies: `rule.Applies` decides a `path` example on its document, and `rule.AppliesToText`, which matches as `Applies` does, decides a `text` example on its passage. An example it does not apply to is listed with file, line and reason, sent nowhere, and left out of every count, rate and call total; a dry run lists the same block. `expect = "n/a"` is a `validate` error: calibration measures the judge, which never answers `n/a`, and the pattern is tested by `validate`. `calibrated_with` is unchanged. |
| Overrides | Every `pass` or `fail` override on the current content of a document of the type with no example of the same path, criterion and content hash is listed: an override feeds the set, through the `[[example]]` block `grade --override` prints. |
| Summary | `calibrated N criteria: E examples on K, U with none, S stale[, A not applicable]; C calls, R rejected`. `U` is the criteria asked that had no example sent; a stale or not-applicable example is not sent. |
| Minimum | The value is stated only when the examples sent hold at least one labelled `pass` and one labelled `fail`. A labelled `fail` is what shows that a judge, or its wrapper, does not pass everything; the two numbers, this minimum and the five a rate needs, answer different questions. |
| Last line | `calibrated_with = "<judge> <prompt hash>"` to paste into the file when the run covered every criterion of the type, no call was rejected and the minimum is met; when `U` is above 0 the line before it says `U of N criteria have no example; the value says nothing about them`. Otherwise `calibrated_with: withheld: <reason>`, the reasons in this order: a call was rejected; `--criterion` limited the run to some of the type's criteria (the value is of the whole type, and a run that measured part of it does not state it); no example was sent; no labelled `fail`, or no labelled `pass`, was sent. A type with a criterion that names a section adds the section prompt hash after the first, since such a criterion is graded under that prompt. |

`calibrate --dry-run` lists every example it would send (criterion, file and line, whether the text, a document or a section of either is sent, and the run count) and the stale labels, then the number of calls. It makes no call, writes nothing, prints no `calibrated_with` value and exits 0.

`calibrate` runs its calls as `grade` runs those of a document: up to `judge.exec.parallel` at once, the first alone, the first of each case's prefix before the rest of that case, and the report in case order whatever order they finish in. It stores nothing, neither a rate nor a verdict. It needs `judge.exec.model`, because the value it prints names the judge. Exit 0 when the value was printed, or withheld only because `--criterion` limited the run; 1 when it was withheld for the set (no file, nothing sent, one-sided); 2 for a usage or configuration error or a rejected call.

What the value certifies, and no more: someone ran `cairn calibrate <type>` with this judge under these prompts, every example of the set that could be sent was sent and answered, the set held at least one labelled pass and one labelled fail, and that person read the agreement table and pasted the value. It does not say the judge is accurate, nor how much of the type was measured; the report prints both, and the person who pastes the value accepts them. The value holds no count of examples and no hash of the set, so a value pasted from an earlier run, or from a run on a set since edited, is accepted.

The rerun rule is enforced by `grade`: before any call, for each type it would ask about, it compares the file's `calibrated_with` with the pinned judge and the prompt hashes it would use. A difference, or a judge with no pin, refuses the run with exit 2 and says to run `cairn calibrate <type>` and paste its last line. `--uncalibrated` grades anyway, prints the difference, and records `uncalibrated:` with it in the reason of each `grade` event. Calibration is opt-in and silent until a file exists: a type with no calibration file is graded with no warning or note on either stream, so a new library can grade before anyone has labelled, and `--uncalibrated` on it is accepted and changes nothing. Creating the file is the moment a type opts into the gate, and since `calibrate` withholds the value below the minimum, a team that creates one commits to labelling a pass and a fail before `grade` runs without `--uncalibrated` (D15). A change to a criterion's text changes its item hash but not `calibrated_with`: the owner reruns `calibrate` after editing a contract.

### Unknown, flips, overrides, and bias

| Case | Handling |
|------|----------|
| `unknown` | Never passes. Fix hint: "the document does not give enough to decide; add the evidence". |
| Override | `cairn grade <doc> --override <criterion>=<pass\|fail\|unknown\|n/a> --reason "…" [--by "Name"]` records a named override in the state file for the document's content now, and a history event `override` naming who, when, which criterion and why. After an edit the criterion is not graded again. `--override <criterion>=none` removes it, with the same event. `--by` defaults to the git user name. For `pass` or `fail` it prints the calibration `[[example]]` block for the content, to paste into the type's labelled set. `n/a` says the criterion does not apply to this content, whether or not it has an `applies_when` test: it is met, left out of the score, shown everywhere as `not applicable: overridden by …`, and no example is printed, since the judge is never asked about it. An override of `fail` beats a test that says `n/a`; `grade` then prints the override, not the test's line. Cairn applies no permission rule to who may override; it records who did. |
| Anchor echo | When a quote, in the form it is stored in, is a criterion's pass or fail anchor in that form word for word, `grade` prints a note. The verdict stands; a reviewer decides whether the passage was written to the anchor. |
| Flip on identical input | The cache serves the first verdict. `--fresh` keeps both runs; `calibrate --runs 2` counts the examples that flip, and stores nothing. A criterion that flips often has weak anchors, and the fix is in the contract. |
| Bias | A fresh subagent removes self-enhancement from the drafting transcript: the judge has not seen the author's reasoning or been asked to defend the text. It does not remove model-level leniency toward model-written prose, nor style bias. The calibration set is the only measure of that, and it is small. Treat a pass as "no criterion failed", not as proof of quality. |

## 9. Authorities registry

`.cairn/authorities.toml` lists terms and decisions with exactly one owning document.

```toml
[[term]]
name = "Change Window"
owner = "Standards/Release Process.md"
section = "Terminology"
aliases = ["CW"]
banned = ["release window", "deploy window"]

[[decision]]
name = "review-approvals"
owner = "Standards/Code Review.md"
statement = "A change needs two approvals before merge."
keywords = ["approvals", "approvers", "sign-off"]

[[external]]
name = "Semantic Versioning"
revision = "2.0.0"
keywords = ["SemVer", "semantic version"]
```

| Check | Kind | Bar | What it does |
|-------|------|-----|--------------|
| `banned-term` | deterministic | structure | A `banned` alias appears. Fix names the term and the owner. |
| `unlinked-term` | deterministic | none | First body use of a term does not link to the owner. |
| `duplicate-owner` | deterministic, heuristic | none | A second document defines the term (heading equal to the name, or a `**Term** —` line). |
| `authority-cites` edge | deterministic | substance (as drift) | Any document containing a decision's `keywords` gets a `cites` edge pinned to the statement hash (or the `external` revision). |
| `owner-section-drift` | deterministic | none | The owner's named section hash is pinned at `cairn authorities pin`; a change flags the registry entry. |
| `authority-agreement` | judgment | substance | For each `cites` edge: "Does this passage agree with the statement?" with only the passage and the statement as context. |
| `authorities suggest` | judgment, proposes only | — | Lists candidate terms a document defines. A person adds the ones that matter. The judge never writes the registry. |

## 10. Agent surface

### The brief

`cairn brief <type|doc>` renders the merged contract as Markdown in about sixty lines: purpose, required sections, what the type must reference, what it must not do, the criteria as plain questions with their passing anchor, the deterministic rules in one line each, which bar each belongs to, and the authorities whose keywords the document uses. The author's agent reads this before writing. The judge is handed the same TOML.

### Commands

| Command | Does | Writes |
|---------|------|--------|
| `cairn check <paths \| --changed> [--bar b] [--type t] [--explain] [--format text\|json\|sarif]` | Rules, drift states, grade lookup, bar verdict. A path that is a directory stands for every document under it, the selection `--library` makes limited to that directory: each document gets its own report and the text ends with a line counting the documents that pass and fail; a directory with no document is an error (exit 2). `--explain` adds, for each rule and criterion, the contract layer and file it came from, whether a lower layer replaced or disabled it, and the pattern that resolved the type. `cairn check --library [--format …]` takes no path: it compares the document counts with `[[require]]` and exits 1 on `required-missing` or `required-excess`, else 0 | Nothing |
| `cairn attest <doc> --bar b [--tolerate rule=n --reason …] [--by …]` | Check, then record the bar met | State file |
| `cairn attest <doc> --lower-to <b\|none> --by … --reason …` | Record a lowering | State file |
| `cairn grade <doc>... [--criterion id]... [--bar b] [--runs n \| --fresh] [--redo [--reason …]] [--budget amount] [--uncalibrated] [--by …] [--dry-run [--show-prompt]]` | Grades each criterion through the `exec` judge, one call per criterion and run, stores each verdict, with one `grade` event per criterion, prints each with its quote and reason, then the verdict of each bar (section 8, "The exec judge"). Refuses a type whose calibration names another judge or prompt unless `--uncalibrated` is given (section 8, "Calibration"). Exit 0 all pass, 1 any `fail` or `unknown` or a run stopped at `--budget`, 2 a usage or configuration error, a calibration refusal or a rejected call. `--budget` stops asking once the reported `cost_usd` reaches the amount (section 8). `--dry-run` runs nothing and writes nothing. A retired or untracked document is refused with exit 2. `--runs` above 1, `--fresh` and `--redo` need `judge.exec.model`. `--redo` replaces the stored runs of each `--criterion` named with new runs and a `redo` event (section 8). Not built yet: `--format` | State file |
| `cairn grade <doc>... --request <dir> [--criterion id]... [--bar b] [--runs n \| --fresh]` | Writes one request file per criterion and run a run would ask, for a grader with a fresh context, and prints them (section 8, "The file transport"). Runs no judge. Exit 0; 2 a usage or configuration error, or a directory that is not empty, is inside `.cairn/` or holds documents | Request files in `<dir>` |
| `cairn grade <doc> --accept <file>... [--criterion id]... [--bar b] [--runs n \| --fresh] [--uncalibrated] [--by …]` | Matches each response file to a request built again from the document now, checks it as a response from the `exec` judge, and stores it with `transport = "file"`; a file that matches no request is refused and stores nothing. Exit as `grade`, and 2 when any file was refused | State file |
| `cairn grade <doc> --override <criterion>=<pass\|fail\|unknown\|n/a\|none> --reason … [--by …]` | Records, or removes, a named verdict for the content now (section 8). It runs no judge. A retired or untracked document, or a criterion its contract does not have, is refused with exit 2 | State file |
| `cairn impact <paths> [--depth N] [--format text\|markdown\|json] [--untracked]` | Who cites a document, by section and line, to depth N (default 1). Depth 1 lists every citer with its edge kind; deeper levels follow `derives` edges only, and a `related` citer is shown, not followed. A retired citer is listed and marked. One block per path. Exit 0 when the answer is printed, including "cited by nobody"; 2 for a path that is not a document, a bad flag or a configuration error; never 1. With drift, adds the state of each edge | Nothing |
| `cairn report [--format text\|markdown\|json] [--untracked]` | The report for the whole library, built from the same assessment of every document: the documents, types and retired count; the score for the library (documents at target of those whose type has a target, the weighted share summed over them, how many documents have every blocking item met, and the criteria left out because they are not graded or do not apply, each counted apart); a row per type with the documents none, below, at or above the target and the summed share; the required documents, as `check --library` decides them; the direction, the fixes that would raise the score most, ranked by weight and then by documents; the documents short of their target, worst first, each with its top fix; the counts of broken links, ambiguous links and tier-direction findings; and the retired documents, listed and not scored. Text and Markdown print at most ten rows of the direction and of the short documents and say how many more; JSON carries all of them and an empty `suspect` list reserved for drift. While any criterion up to a document's target is not graded, the headline leads with how many criteria are not graded and in how many documents, and the percentage after it says "of the graded weight"; the JSON score carries the document count as `documents_not_graded`. Nothing is stored and no share is an input to a bar, `check`, `ci` or `attest`. Exit 0 for any report, 2 for a bad flag, more than one path or a configuration error | Nothing |
| `cairn report <path> [--format text\|markdown\|json] [--untracked]` | The whole standing of one document, read from the same assessment `check` renders: identity, the bar met against the target of its type, what stands at every bar, tolerances with their reasons, criteria not graded, what it cites and what cites it, and its history. A type with a `target` also gets a score: the share of its contract items up to the target that it meets, each weighted by level (a blocking item 3, an advisory item 1, fixed in code), and beside it a plain yes or no for whether every blocking item is met. A criterion not graded is left out of the share and counted on its own, the headline then leads with that count (`4 criteria not graded; 97% of the graded weight met …`), and a blocking one counts as not met in the yes or no. A criterion that does not apply (`n/a`, section 8) is listed under `Not applicable` with its reason, left out of the share and counted on its own, and it never makes the yes or no a no or appears in the fixes; the block and the `not_applicable` JSON fields appear only when one exists. The score is printed with its direction, the failing items heaviest first, each with its fix. A type with no target has no score. The score is computed on demand and stored nowhere, and it is never an input to a bar, `check`, `ci` or `attest`. Exit 0 whenever a report is printed; 2 for a bad flag, more than one path, a path that is not a document (a directory is refused with a pointer to `cairn check <directory>`) or a configuration error. JSON carries `"report_version": 1` | Nothing |
| `cairn confirm`, `cairn deviate` | Section 4 | State file |
| `cairn brief <type\|doc>` | Section 10 | Nothing |
| `cairn types [patterns]` | List documents with their resolved type and the key that matched | Nothing |
| `cairn validate [dir] [--format text\|json]` | Check the whole of `.cairn/` and report every problem as `file:line: key: message`. Runs the stages model, packs (all of them), contracts, calibration files (once the contracts are clean), rules, and names the stages it skipped because an earlier one failed. `dir`, when given, is the root, with no git lookup. Exit 0 with no error, 2 with any; warnings (`pack-unlisted`, `bar-unused`, `target-without-contract`, `type-matches-nothing`, `fallback-documents`, `calibration-path-missing`) never change the code. The two document warnings read documents and run only when every stage is clean and the root holds a document | Nothing |
| `cairn fix <doc> [--rule r]` | Apply named, reversible fixes (link syntax, header order). Never body prose | The document, on request |
| `cairn adopt <patterns>` | For the documents that match the paths or globs given (for example `cairn adopt "Standards/**"`): pins at current, `structure` attestations with legacy tolerances | All of the above |
| `cairn ci --base <ref>` | Section 5 and 7 | Nothing |
| `cairn sweep` | Whole-corpus report: suspect documents by author, retired upstreams, stale attestations, attestations behind the contract, lowerings and tolerances of the period, tolerances that are higher than the current finding count and can be lowered, uses of `confirm --all-upstreams`, age info for zero-upstream documents | Nothing |
| `cairn calibrate <type> [--criterion id]... [--runs n] [--dry-run]` | Grades the labelled set of a type through the `exec` judge and prints the agreement per criterion, the stale labels, the overrides with no example, the count of criteria with no example and the `calibrated_with` value, withheld on a run limited by `--criterion`, on a rejected call, and on a set below the minimum of one labelled pass and one labelled fail sent (section 8, "Calibration"). A type with no labelled set makes no call. `--dry-run` lists what it would send and calls nothing. Exit 0 the value was printed or withheld only for `--criterion`, 1 withheld for the set (no file, nothing sent, one-sided), 2 a usage or configuration error or a rejected call | Nothing |
| `cairn authorities {suggest, pin}` | Section 9 | Registry pins |

### Where the agent meets it

| Place | Wiring |
|-------|--------|
| Authoring skill | Runs `cairn validate` after writing or changing `.cairn/`; reads `cairn brief` before drafting; runs `cairn check` after each section; spawns the fresh judge for `grade`; offers `attest` and `confirm` when the author is done |
| Editor hook (on save of a file that is a document) | `cairn check <file>`; under one second; findings where the author works |
| CI | `cairn ci` |
| Scheduled job (one) | `cairn sweep`, monthly, posted where the team reads |

## 11. Core and pack boundary

### Core

Model loader, document loader (headers, H2 sections, paragraphs, links through the resolver interface), type resolver, path identity and move following, the eight rule types and the runner, bar verdicts, attestations and the ratchet, finding format and SARIF export, pins and drift states, authorities, grader request/response/cache/calibration, impact, CLI. A default resolver for relative Markdown links and a default `key: value` front-matter parser that can supply `retired` and `version`, so a plain repository works with no pack.

### Pack interface

| Declaration | Supplies |
|-------------|----------|
| `[[resolver]]` | A pattern on the link target and the index to look its capture up in |
| `[[metadata.source]]` | Fields for `field` rules and for `[lifecycle]`: front matter, header comments, a table under a heading, or a regular expression |
| `[[header]]` | What a site generator or sync tool requires at the top of the file |
| `[[rule]]` | Rules of the built-in types; a check none of them expresses is an `exec` rule |

### Example packs

| Kind of pack | Contains |
|--------------|----------|
| Publish target | `header` rules for what a sync tool requires; a resolver for the target's link syntax; naming rules |
| Metadata format | A parser for a repository whose metadata is not front matter, for example a table under the title; supplies `retired` and `version` |
| Diagram check | An `exec` rule that runs the repository's own diagram script |

## 12. What Cairn must not do

| Must not | Why |
|----------|-----|
| Require, read, or write any Cairn-specific marker in a document | Plug and play: a repository adopts Cairn by adding `.cairn/`, and removes it by deleting `.cairn/`. Documents are never configured |
| Know or read a document's status, or hold any notion of promotion, approval, or publishing | The consumer's process is theirs; Cairn answers "does it meet this bar" |
| Call a model in CI, in the sweep, or on any run a person or their agent did not ask for | Cost and flakiness; and a gate that needs a model to run is a gate that gets switched off |
| Block a document that has met no bar | Nothing met, nothing to lose |
| Block on a finding caused by another document's change | Drift is a judgment for the dependent's author, not a CI failure for a passer-by |
| Edit document prose | `fix` applies only named, reversible transformations on explicit request |
| Store a score or keep a trend history, or let a score decide a bar, `check`, `ci` or `attest` | A score is computed when `report` is asked for it, from the findings `check` shows. A stored number drifts from the document and becomes the target |
| Raise a tolerated count, or let an attestation disappear without a named reason | Shrink-only |
| Keep a copy or index of document content, or any server process | State is bars, tolerances, pins, grades, deviations, overrides |
| Hold repository-specific knowledge in core | The pack boundary is the test |
| Compare all pairs of documents | Candidate pairs come from edges and authority keywords |
| Send document text anywhere except the configured judge transport, and only on `grade` and `calibrate` | Trust boundary in the diagram |
| Hand the grading request to the agent that drafted the text | Self-grading is the one bias the design can remove |
| Accept a judge response whose evidence is not in the document | Prevents fabricated evidence from passing a bar |

## Related

- [Vision](vision.md)
- [Concept](concept.md)
