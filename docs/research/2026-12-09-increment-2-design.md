# Cairn: increment 2, design and backlog

Draft for the owner. Nothing here is implemented. File references are to `/Users/copierson/Projects/cairn` at branch `master`.

## 1. Summary

Increment 2 makes Cairn usable by a team that starts a handbook from an empty repository. The team's foundation (the `.cairn/` folder) is written by an AI outside Cairn. So Cairn must do three things well: say exactly what is wrong with a configuration, tell the AI exactly how to write one, and show the team what its library looks like.

Recommended order:

| Step | Part | What it gives a team starting from nothing |
|------|------|--------------------------------------------|
| 1 | D': `cairn validate` and the reference pages | The AI writes a configuration and fixes it in a loop until it is valid. |
| 2 | B: library shape (target bar, required documents) | The charter says what the library must hold. A missing charter or playbook is a finding. |
| 3 | F: example setups, security architecture first | A working starting point to copy, tested so it cannot rot. |
| 4 | A: `cairn impact` | "Which documents cite this one" from day one. No state needed. |
| 5 | C: `cairn report` | The standing of the library and of one document, on demand. |
| 6 | Grading (old increment 3) | `substance` becomes attestable. The criteria in the examples start to count. |
| 7 | Drift (old increment 2) | Pins and suspect marks. Useful once there are many derived documents. |
| 8 | Authorities (old increment 4) | Unchanged. |

Steps 1 to 3 are one track. Steps 4 and 5 are a second track and may run in parallel with it, except that C needs B.

## 2. What the code gives us today

Evidence for every claim below is a `file:line`.

| Fact | Evidence |
|------|----------|
| The CLI has seven commands in one table. `cli` is the only assembler. | `internal/cli/cli.go:50-60`, package comment `internal/cli/cli.go:1-5` |
| A document has `Path`, `Type`, `Tier`, `Match`, `Links`, `Contract`, `Metadata`, `ContentHash`. | `internal/corpus/document.go:19-45` |
| There is no `Retired` field. Nothing reads `[lifecycle]` yet. | `internal/corpus/document.go:19-45`; `internal/model/model.go:124-129` |
| Edges are forward only: `Document.Edges(contract)` returns what one document cites. | `internal/corpus/edge.go:40` |
| An `Edge` holds `To`, `Kind` (`derives` or `related`) and its `Links`. A link carries `Section` and `Line`. | `internal/corpus/edge.go:24-30`; `internal/corpus/index.go:36-41`; used at `internal/rule/link.go:125` |
| `Open` gives each document its contract before the index is built, so `Edges` works on every indexed document. | `internal/corpus/corpus.go:73-76` |
| The index is read-only after `NewIndex` and shared by rules. | `internal/corpus/index.go:44-46` |
| `bar.Verdict` takes plain data and decides pass or fail; `check` and `attest` both use it. | `internal/bar/bar.go:29-66, 108-128`; `internal/cli/check.go:216-229` |
| `workspace.check` runs rules per layer and builds one `report` value. | `internal/cli/check.go:173-262` |
| State holds attestations (`Date`, `By`, `Tolerated`, `ContentHash`) and `History` events with `Reason`. | `internal/state/types.go:29-35, 73-83` |
| `check` with no path is a usage error. | `internal/cli/check.go:49-52` |
| `loadConfig` stops at the first failing stage: model, then each pack (first failing pack ends the loop), then contracts, then rules. | `internal/cli/open.go:119-143` |
| Inside a stage, errors are joined: model, pack, contract and rule loaders each return all their problems. | `internal/model/model.go:213-` (joins `v.errs`); `internal/pack/pack.go:155-160`; `internal/contract/load.go:88-90`; `internal/rule/rule.go:115-117` |
| `model.Error`, `pack.Error`, `contract.Error` have the same four fields: `File`, `Line`, `Key`, `Msg`; the text form is `file:line: key: msg`. | `internal/model/model.go:150-175`; `internal/pack/pack.go:118-135`; `internal/contract/contract.go:169-190` |
| `contract.Load` already reports a contract file for no type or tier, a pack not in `corpus.packs`, and a `disable` that names nothing. | `internal/contract/load.go:34-43, 70-71, 131-145` |
| `model` reports unknown keys and types named but not defined. | `internal/model/validate.go:449-485` |
| A pack folder that is not listed in `corpus.packs` is not reported (only a pack that was loaded). | `internal/contract/load.go:39-43` |
| Three copies of a TOML line locator exist. | `internal/model/locate.go`, `internal/contract/locate.go:9-22`, `internal/pack/locate.go` |
| `attest` passes no grades; every criterion is `not graded`. | `internal/cli/attest.go:134-137`; `internal/bar/bar.go:153-181` |
| The fetch hint treats the first path segment of `--base` as a remote, so `release/1.0` gives a wrong command. | `internal/cli/ci.go:104-107` |
| `ci` follows moves in memory only; `attest` does not apply a move. | `internal/cli/ci.go:339-365`; `internal/state/follow.go:12-29`; event name `move` exists at `internal/state/types.go:75` |
| `brief` takes a type only. | `internal/cli/brief.go:19-33` |
| Reference pages do not exist. `docs/` holds five files and `research/`. | `docs/README.md`; item 14 in `BACKLOG.md` |

## 3. Standing rules these designs respect

- Nothing Cairn-related is written into documents. No server, no database. Two dependencies.
- `check`, `validate`, `impact` and `report` never call a model and never open the network.
- Examples and the fixture are neutral. No real organisation.
- `bar` takes plain data. `rule` never imports `state`. Rules read the parsed structure. `cli` is the only assembly point. (`AGENTS.md`, Architecture and Invariants.)
- No scores and no trend history. Counts are shown; they are not scores. See Open question 1.

---

## 4. Part A: `cairn impact <document>...`

### Behaviour

```
cairn impact <path>... [--depth N] [--format text|markdown|json] [--untracked]
```

| Item | Decision |
|------|----------|
| Output | For each named document: every document that cites it, with the edge kind and each citing section and line. |
| Depth | `--depth 1` by default. At depth 2 and more, the walk follows `derives` edges only. A `related` edge carries no drift, so it is shown at depth 1 and not followed. |
| Several paths | One block per path, in the order given. |
| Exit codes | 0 when the answer is printed, including "cited by nobody". 2 for a path that is not a document (reason printed, as `check` does at `internal/cli/check.go:93-98`), a bad flag, or a configuration error. It never exits 1. |
| State | None. It does not read `.cairn/docs/`. |

Example (text; line numbers are those of the fixture today):

```
$ cairn impact "Values/Small Reversible Changes.md"

Values/Small Reversible Changes.md   value, foundational
Cited by 4 documents, depth 1

  Decisions/Pin Dependencies By Digest.md   decision, applied
    derives   "Consequences", line 24
  Standards/Code Review.md                  standard, canonical
    derives   "Values", line 23
    derives   "What a reviewer checks", line 49
    derives   "Requirements", line 114
  Standards/Release Process.md              standard, canonical
    derives   "Values", line 19
  Standards/Testing.md                      standard, canonical
    derives   "Values", line 16
```

At depth 2 each deeper row is indented and reads `via Standards/Code Review.md`. Markdown output is the same tree as nested lists. JSON is `{"document", "type", "tier", "depth", "cited_by": [{"path", "type", "tier", "kind", "distance", "via", "citations": [{"section", "line"}]}]}`.

### Corpus functions used, and what is missing

| Need | Existing function | Status |
|------|-------------------|--------|
| Find the named document | `Index.Doc` (`internal/corpus/index.go:113`) | Use as is |
| Who does this document cite | `Document.Edges(d.Contract)` (`internal/corpus/edge.go:40`) | Use as is |
| Sections and lines of a citation | `Edge.Links[i].Section`, `.Line` (`internal/corpus/index.go:36-41`) | Use as is |
| Tier and type of the citing document | `Document.Tier`, `.Type` | Use as is |
| **Who cites this document** | none | **Missing: a reverse index of edges** |

New in `internal/corpus` (file `edge.go` or a new `cites.go`):

- `type Citation struct { From string; Kind EdgeKind; Links []Link }`.
- `func (x *Index) CitedBy(to string) []Citation`, sorted by `From`. Built once, on first call, from `Document.Edges(d.Contract)` over every document, behind a `sync.Once`. The index stays safe to share, which `index.go:44-46` promises.
- `func (x *Index) Impact(to string, depth int) []Impacted`. A breadth-first walk with a visited set (cycles between peers exist; `docs/architecture.md` section 4 "Cycles between canonical peers"). `Impacted` holds the citation, `Distance` and `Via`. A document reached by two routes is listed once, at its shortest distance.

Why `corpus` and not `drift`: it needs no state and `corpus` already owns edges. When drift lands, `drift` imports `corpus` and adds the state column. Rejected: a `drift.Impact` now, because the `drift` package does not exist yet and would start empty.

### Must not

- Read or write state. Call a model. Print a count of "affected" documents as a score.
- Say a document is "suspect". There is no drift state yet. The text must say "cites", not "is affected".
- Follow `related` edges beyond depth 1.

### Tests

- `testdata/golden/impact/` with `small-reversible-changes.txt`, `.md`, `.json`; `depth-2.txt`; `nobody.txt` (a document nothing cites, such as a proposal); `not-a-document.txt` (stderr and exit 2).
- Driven through `cli.Env` with `gitx.Fake`, as `internal/cli/types_test.go` does.
- Unit tests in `internal/corpus`: reverse index equals the inverse of `Edges` over the fixture; a cycle terminates; shortest distance wins; a `related`-only citer appears at depth 1 and not at depth 2; an ambiguous or broken link makes no citation.

### Documents that change in the same commit

| Document | Section |
|----------|---------|
| `docs/architecture.md` | "10. Agent surface", Commands table: the `impact` row now says "who cites a document, by section, to depth N; with drift, adds the state". "4. Drift model", "How a change travels down the tiers", step 2: say the citer list exists before drift does. |
| `docs/architecture.md` | "Dependency edges": one sentence that the index answers the reverse question. |
| `README.md` | Command list: add `impact`. |
| `internal/corpus/doc.go` | Package comment: mention `CitedBy` and `Impact`. |

---

## 5. Part B: library shape in `cairn.toml`

### Keys

Two additions. Both are optional. A repository with neither behaves as today.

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

| Key | Type, default | Validation | Why it is in |
|-----|---------------|------------|--------------|
| `types.<name>.target` | string; absent means no target | Must be a name in `bars.order`. Allowed on any type, including an orthogonal one and the fallback is not a type here. Error: `.cairn/cairn.toml:LINE: types.principle.target: "gold" is not a bar of bars.order (structure, substance)`. | The owner wants "principles should reach `substance`". One key per type, beside `tier` and `match`, where a reader already looks. |
| `[[require]].type` | string, required | Must be defined under `[types]`. Listed twice is an error. | Names what the library must contain. |
| `[[require]].min` | integer, default 1 | 0 or more. | "At least one playbook". |
| `[[require]].max` | integer, default none | At least `min` and at least 1. | "Exactly one charter" is `min = 1, max = 1`. No separate `exactly` key: two keys cover it. |

Placement of the table: top level `[[require]]`, not `[library.require]`. A `[library]` table would hold nothing else. Rejected.

### What is left out, and why

| Left out | Reason |
|----------|--------|
| A numeric coverage target ("80 percent attested") | That is a score. Open question 1. |
| A global `target` for all types | A type key is clearer; a default can come later if teams ask. |
| `require` by path ("`Charter.md` must exist") | The type already says where it lives (`match`). |
| A target per tier | Same reason as the global default. |
| Required sections of the library as a whole, or a `must_be_cited_by` reverse relation | Not needed for the first use. See the role example below. |
| A `why` message on `[[require]]` | The fix text can say "add a charter; see `cairn brief charter`". |

### "Every role the charter names has a role document": can it be expressed today?

Mostly yes, with one design choice and one gap.

| Part | How |
|------|-----|
| Each role is a document of type `role` | `[types.role]`. |
| The charter names a role by linking its document | A link to a missing document is `broken-link` (`internal/rule/link.go:118-134`). So a role named in the charter with a link but no document is already a finding. |
| The charter links at least one role | `[types.charter] must_reference = ["role"]` (`internal/rule/link.go:172-199`). |
| Each role traces to the charter | `[types.role] must_reference = ["charter"]`. |
| **Design choice: tiers** | A link may not go to a later tier (`internal/rule/link.go:150`). A charter that links roles must not be in an earlier tier than the roles. Put `charter` and `role` in the same top tier. The tier rule allows same-tier links. |
| **Gap: a role named in the charter text with no link** | Not expressible. It needs a criterion for the model to grade: "Does every role the charter names link to its role document?" with pass and fail anchors. That fits direction 4 (part static, part AI) and needs no new key. |
| Gap: a role document that no charter names | Not expressible. Not needed. |

So: no new key for roles. The security architecture example (part F) uses this pattern.

### Where the checks run

A new small package `internal/library`, a pure function over plain data:

```
library.Check(m model.Model, counts map[string][]string) []finding.Finding
```

`counts` maps a type name to the paths of its documents. `cli` builds it from `corpus.Index.Documents()` (skipping retired documents, once item 20 lands). `library` imports `model` and `finding` only. It is not a `rule`, because a rule reads one document (`internal/rule/rule.go:19-22`).

| Finding | Layer | Bar | Level | Text and fix |
|---------|-------|-----|-------|--------------|
| `required-missing` | `library` | none | error | "The library has 0 documents of type charter; it needs 1." Fix: `add a charter document; see cairn brief charter`. |
| `required-excess` | `library` | none | error | "The library has 2 documents of type charter; it allows 1: A.md, B.md." Fix: `merge or retire all but one`. |

`doc` is `.cairn/cairn.toml` and the region names the key (`require[0]`).

Standing against a target is plain data too: `bar.Standing(bars []string, target, met string) Standing` in `internal/bar`, with values `none`, `below`, `met`, `above`. It reads `state.Doc.Bars.Met` in `cli` and passes the string. No new import.

Where it runs:

| Command | Use |
|---------|-----|
| `cairn check --library` | New flag. Runs only the library findings and prints them. Exit 1 on `required-missing` or `required-excess`, else 0. Needs no path, so it does not touch the "no path is a usage error" rule (`internal/cli/check.go:49`): that stays for the per-document form. |
| `cairn report` | Shows the same findings and the target standing (part C). |
| `cairn ci` | Not changed. The gate is the owner's bonus. A missing required document is not a ratchet regression. |
| `cairn validate` | Checks the keys only (part D'), never the counts. |

A target is never a finding and never blocks. It is the standing a document is measured against in the report. This keeps "block only a document that has met a bar and slipped".

Example, on the fixture with `[[require]] type = "glossary" max = 1` and `[[require]] type = "runbook" min = 2` added (illustrative):

```
$ cairn check --library

Library    engineering-handbook   11 documents, 6 types

required documents
  PASS   glossary   1 of 1 allowed   Glossary/Glossary.md
  FAIL   runbook    1 of at least 2   Runbooks/Restore a Database Backup.md
         fix: add a runbook document; see cairn brief runbook

library: FAIL (1 finding)
```

### Must not

- Block a document because of a target. Count documents that are retired. Read state in `library`. Produce a score.

### Tests

- `internal/model`: table tests for each new error message with its line (unknown bar, undefined type, `max < min`, duplicate type, negative `min`).
- `internal/library`: min, max, exactly one, zero required, retired excluded.
- `internal/bar`: `Standing` over every pair of bars.
- `testdata/golden/check/library-fail.txt`, `library-pass.txt`, `library.json`. The fixture `cairn.toml` gains the two keys with values that pass; the failing case uses a second fixture model built in the test from the fixture, as `internal/cli/worked_example_test.go` builds its cases.

### Documents that change in the same commit

| Document | Section |
|----------|---------|
| `docs/architecture.md` | "1. File formats", "Corpus model": add the key table rows for `target` and `[[require]]`, and the example. "5. Bars, attestation, and the ratchet": one paragraph, "A target bar is advice, not a gate". |
| `docs/architecture.md` | "10. Agent surface", Commands table: `check --library`. |
| `docs/vision.md` | "Vocabulary": add **Target** and **Required document**. |
| `README.md` | Command list: `check --library`. |
| `docs/reference/cairn-toml.md` | Regenerates from the key table (item 18). |
| `testdata/handbook/.cairn/cairn.toml` | Add the passing keys. |

---

## 6. Part C: `cairn report`

### Behaviour

```
cairn report [path] [--format text|markdown|json] [--untracked]
```

| Item | Decision |
|------|----------|
| No path | Library report. |
| One path | Document report. Naming two or more paths is a usage error; use `check` for a list. |
| Formats | `text` (default), `markdown`, `json`. JSON carries `"report_version": 1`. |
| Exit codes | 0 when a report is printed, whatever it says. 2 for usage, a path that is not a document, or a configuration error. Findings never make `report` exit 1. |
| Read only | Reads documents, `.cairn/`, and `.cairn/docs/`. Writes nothing, not even to stdout files; the user redirects. Never a model, never the network. |
| Date | From `Env.Now`, so goldens are stable. |

### Library report

Sections, in order:

1. Documents by type: count, tier, target bar, and how many are attested at each bar (`none`, then each bar).
2. Standing against target: for each type with a target, how many documents are `met`, `above`, `below`.
3. Required documents: the part B findings, pass and fail.
4. Documents short of their target (or of the lowest bar if no target): path, bar met, and the findings that stand between it and the target, counted by rule. Criteria not yet graded are one count, "not graded".
5. Rules that fail most: rule id, layer, number of findings, number of documents. Ten rows in text; all in JSON.
6. Links: counts of `broken-link`, `ambiguous-link` and `hierarchy-upward`, each with the first few documents.
7. Later: suspect documents (a slot in the JSON, empty until drift).

```
$ cairn report

Library   engineering-handbook   2026-12-09   11 documents

Type        Tier           Docs   Target      none   structure   substance
decision    applied           2   -              2           0           0
glossary    (orthogonal)      1   -              1           0           0
proposal    applied           2   -              2           0           0
runbook     applied           1   -              1           0           0
standard    canonical         3   structure      3           0           0
value       foundational      2   substance      2           0           0

Required documents: 2 pass, 0 fail
Below target: 5 documents (3 standard, 2 value)
Rules that fail most (documents)
  placeholder         3 findings   2 documents   universal
  title-link-syntax   7 findings   1 document    pack:handbook
Links: 0 broken, 0 ambiguous, 0 upward
```

(Numbers are illustrative; the golden is the truth.)

### Document report

Sections, in order:

| Section | Content | Source |
|---------|---------|--------|
| Identity | Path, type, tier, how the type matched (`directory "Standards"`), orthogonal or not, tracked or not. | `Document.Type`, `.Tier`, `.Match.String()` (`internal/corpus/resolve.go:37`) |
| Bar | Bar met, date, who, whether on the current content; target and standing. | `state.Doc.Bars`, as `attestedLine` (`internal/cli/check.go:435`) |
| Findings at every bar | One list per bar, each finding with rule, layer, region, evidence (the matched text and line) and fix. Advisory findings last. | `bar.Verdict` for each bar |
| Tolerances | Rule, count accepted, the reason, who and when. | `Attestation.Tolerated`; the reason from the matching `history` event (`internal/state/types.go:73-83`) |
| Criteria not graded | Each criterion at or below the target (or the top) bar, with its question and `not graded`. | `bar.Verdict` criteria (`internal/bar/bar.go:153-181`) |
| Cites | Documents this one cites: path, kind, sections. | `Document.Edges` |
| Cited by | Documents that cite this one, by section. | `Index.CitedBy` (part A) |
| History | Every `history` event: date, event, bar, by, reason. | `state.Doc.History` |

```
$ cairn report "Standards/Code Review.md"

Document   Standards/Code Review.md
Type       standard   (matched: directory "Standards")   Tier canonical
Bar met    none   (target structure: below)
Findings   structure: 1   substance: 2 not graded
  placeholder   "Requirements", line 20   [structure]
    fix: remove or rewrite the matched text
Tolerances none
Not graded prescriptive-precision, value-derivation   [substance]
Cites      Values/Small Reversible Changes.md  (derives: Values, What a reviewer checks, Requirements)
           Values/Own What You Ship.md         (derives: Values, What a reviewer checks)
Cited by   Standards/Release Process.md (related: Related)
History    none
```

### How the document report differs from `check`, and the shared code

| | `check` | `report <path>` |
|---|---------|-----------------|
| Question | Does this document meet bar B? | What is the whole standing of this document? |
| Bars | One bar and the ones below it | Every bar of the model at once |
| Extras | `--explain`, SARIF | History, tolerances with reasons, cites, cited by |
| Exit code | 1 when the bar fails | 0 always |
| Output | One verdict line | No verdict line |

They cannot disagree because both call one function. Today `workspace.check` does the work and returns a `report` value (`internal/cli/check.go:173-262`). The first report item (item 25) does a refactor first:

- Extract `workspace.assess(ctx, d) (assessment, error)` in `internal/cli/assess.go`. It runs the rules once, loads state once, and calls `bar.Verdict` for every bar. `assessment` holds the findings, one `bar.Result` per bar, the state, and the edges.
- `check` becomes: `assess`, then pick the bars up to `--bar`, then render. Its golden files must not change. That is the proof.
- `report` renders the same `assessment`.

The renderers live in a new package `internal/report` that takes plain structs (`report.Library`, `report.Document`) and has `Render(w, format, v)`. It imports `finding` only, as `finding.Render` does. Rejected: putting the structs in `cli`, because the JSON shape then has no place for its own tests.

### Must not

- Print a score, a percentage grade, a rank, or a trend. Counts and lists only.
- Store the report or keep history (the user redirects the output if they want a file).
- Call `grade` or read any judge. Criteria show as `not graded` until grades exist.
- Hide a document: retired and untracked documents are listed in their own rows, not dropped.

### Tests

- `testdata/golden/report/`: `library.txt`, `library.md`, `library.json`; `code-review.txt`, `.md`, `.json`; `library-with-state.txt` (fixture with attestations from the `attest` goldens); `not-a-document.txt`.
- A test that runs `check --bar substance` and `report` on the same document and compares the finding set at each bar. This is the "cannot disagree" test.
- Unit tests in `internal/report` for each renderer with hand-built structs.
- All through `cli.Env` with `gitx.Fake`.

### Documents that change in the same commit

| Document | Section |
|----------|---------|
| `docs/vision.md` | "What Cairn must not do": the line "It must not produce a score, a trend or a dashboard" becomes "It must not produce a score, keep a trend history or serve a dashboard. It prints a report when asked." |
| `docs/architecture.md` | "12. What Cairn must not do": the row "Compute, store, or print a numeric quality score or any corpus aggregate" becomes "Compute a numeric quality score, or store any aggregate or history". Reason column: "Scores are unstable and unread; counts printed on request are not scores". "10. Agent surface", Commands table: `report`. "Overview", Core to state row: unchanged (nothing is stored). |
| `docs/concept.md` | Section 6, last line "At no point did anyone open a dashboard": keep; add a sentence that `cairn report` is the on-demand view. |
| `README.md` | Command list: `report`. "What Cairn will not do": no change. |
| `docs/README.md` | Add the reference pages row (item 18). |

---

## 7. Part D': a configuration that is easy for a program or an AI to write correctly

Part D (a starter kit and a drafting helper) is dropped by the owner. What the workflow needs from Cairn is two things.

### D'1: `cairn validate`

A new small command, not a flag on `check`. Reason: `check` needs documents and a bar. `validate` needs only `.cairn/`. Name `validate` (rejected: `lint`, which suggests style rules; `config check`, which adds a subcommand level no other command has).

```
cairn validate [dir] [--format text|json]
```

| Item | Decision |
|------|----------|
| Root | `dir` if given, taken as the repository root with no git lookup. Else the repository holding the working directory (`repoRoot`, `internal/cli/open.go:37-49`). So an AI can validate a draft in a scratch folder. |
| Reads | `.cairn/cairn.toml`, `.cairn/contracts/**`, `.cairn/packs/*/pack.toml`. No document is read by default. |
| Exit codes | 0 when there is no error (warnings allowed). 2 when there is any error. Never 1: a bad configuration is a configuration error, as `internal/cli/cli.go:17-23` defines. |
| Text | One line per problem: `file:line: key: message`. Warnings begin `warning:`. A last line gives the counts and the stages skipped. |
| JSON | `{"valid": bool, "problems": [{"severity": "error\|warning", "stage": "model\|pack\|contract\|rule\|library", "file", "line", "key", "message"}], "skipped": ["contract", "rule"]}`. Sorted by file, line. Written to stdout. Stable keys: an agent reads it in a loop. |

```
$ cairn validate scratch/
.cairn/cairn.toml:14: types.principle.target: "gold" is not a bar of bars.order (structure, substance)
.cairn/cairn.toml:22: types.playbook.must_reference: type "charter" is not defined under [types]
.cairn/packs/team/pack.toml:9: resolver.lookup: "title" is not path, h1 or metadata:<name>
cairn validate: 3 errors, 0 warnings; contracts and rules not checked (fix the errors above, then run again)
```

### What exists, and what is missing

| Question | Answer |
|----------|--------|
| Are all errors in a loader reported together? | Yes, within one loader (table above). |
| Are all errors across loaders reported together? | **No.** `loadConfig` returns at the first failing stage, and a failing pack ends the pack loop (`internal/cli/open.go:119-143`). |
| Why not run every stage regardless? | The contract merge needs a valid model and the loaded packs. The rule builder needs the merged contracts. Running them on broken input produces false errors that hide the real ones. |
| Does model parse return the partial model on error? | No. `Parse` returns `Model{}` when there is any error (`internal/model/model.go:213-` ). |

So `validate` runs stages and says which it skipped. The AI loop is then at most three rounds:

| Stage | Runs when | Calls |
|-------|-----------|-------|
| 1. model | always | `model.Load` |
| 1b. packs | always | `pack.Load` for **every** name in `corpus.packs`, collecting all, not stopping at the first |
| 2. contracts | model and packs clean | `contract.Load` |
| 3. rules | contracts clean | `rule.Prepare` (catches a bad rule parameter, an unknown rule type, a bad regex) |
| 4. library | model clean | the `[[require]]` and `target` key checks are in stage 1 already; nothing extra |

Two small code changes make this possible:

1. `model.Parse` returns the partly built model next to the error. It is documented as "for diagnostics only; do not use when err is not nil". Today it throws the model away at the point where `build` already holds it. Stage 1b needs `Corpus.Packs` from it. Rejected: reading `packs/*/pack.toml` by directory listing, which would validate a pack the model does not list.
2. Extract the stage logic out of `loadConfig` into `internal/cli/config.go` so that `loadConfig` and `validate` call one set of stage functions. `loadConfig` keeps its behaviour. This is the same "one function, two callers" rule as `check` and `report`.

The three error types are converted with a type switch over `errors.Unwrap() []error` (joined errors). One adapter in `cli`; no change to the three loaders' error types. Rejected: a shared `diag.Error` type in a new package. It is cleaner, but it touches every loader and every error test for no new behaviour.

### New warnings (never change the exit code)

| Warning | Meaning | Needs documents? |
|---------|---------|------------------|
| `pack-unlisted` | A folder `.cairn/packs/<name>/` exists and `<name>` is not in `corpus.packs`. | No |
| `bar-unused` | A bar in `bars.order` has no rule, section, metadata, header or criterion at or below it that names it. (A bar nothing uses is a bar nothing can fail.) | No, runs after stage 3 |
| `type-matches-nothing` | A type has no document. Includes a type shadowed by an earlier, broader `match` (types are tried in file order). | Yes: only when the root holds at least one document. |
| `fallback-documents` | Documents that match no type, with a count. | Yes, same condition. |
| `target-without-contract` | A type has `target` but its merged contract has no item at that bar. | No, runs after stage 2 |

For an empty repository with no document, the two document-based warnings are silent, so the AI does not see noise while it writes the first configuration.

Already covered and not repeated: a contract file for no type or tier (`internal/contract/load.go:70-71`), unknown keys, undefined types in `must_reference` (`internal/model/validate.go:449-485`).

### Must not

- Read a document, call git, or call a model by default. Write any file. Pick a stricter mode (`--strict`) in this increment.
- Print a problem without its file and, when the key can be found, its line.

### Tests

- `testdata/golden/validate/`: `valid.txt`, `model-errors.txt`, `pack-errors.txt` (two packs, both reported), `skipped-stages.txt`, `warnings.txt`, `valid.json`, `errors.json`.
- Table test: for one broken file per loader, `validate` output equals the loader's own `Error()` text, so the two cannot drift.
- A test that the fixture and every example validate with exit 0.
- Through `cli.Env`, with `Dir` set to a `t.TempDir()` built by the test. No git needed (`Git` nil).

### Documents that change in the same commit

| Document | Section |
|----------|---------|
| `docs/architecture.md` | "10. Agent surface", Commands table and "Where the agent meets it": add `validate`. "1. File formats": one sentence that `validate` reads the whole of `.cairn/`. |
| `docs/architecture.md` | Overview boundary table, "Model and packs to core": no change. |
| `README.md` | Command list, and the "Try it in your repository" steps: run `cairn validate` after writing `.cairn/`. |
| `docs/decisions.md` | New D12: "Does `model.Parse` return a partial model on error?" Reason: diagnostics in stages. (A decision because it changes a loader's contract.) |

### D'2: reference pages, generated from the loaders' key tables

Priority raised: items 18 and 19 come straight after `validate`. They are the specification an AI writes against. Without them, the AI reads the Go code or guesses.

**Problem today.** The loaders have no key tables. They have decoder structs with `toml` tags (`internal/model/validate.go:15-92`, `internal/contract/parse.go:13-60`) and validation code. Descriptions, defaults and examples exist only in `docs/architecture.md` prose, which is not generated and can drift.

**Design.** Each loader package exports a `Keys` table: a slice of `Key{Path, Type, Default, Allowed, Required, Description, Example}`. A generator (`scripts/refgen`, standard library only) writes the Markdown. A golden test regenerates the pages and compares them with the committed files, so a page cannot disagree with the binary. A second test makes the table honest: it walks the decoder structs by reflection (`toml` tags) and fails if a tag is missing from the table or the table lists a key the struct does not have. This test is the guard against the table being a second copy that lags.

`make docs` regenerates; `make docs-check` and `make check` verify.

Each page must contain, so that a model that has only the pages can write a valid configuration:

| Page | Must contain |
|------|--------------|
| `docs/reference/cairn-toml.md` | The file path. Every table and key: `cairn`, `corpus`, `bars`, `tiers`, `types.<name>` (with `match` keys, `must_reference` and its `a \| b` syntax, `may_reference`, `target`), `[[require]]`, `lifecycle`, `judge.*`. For each key: type, default, whether required, allowed values, the error it gives when wrong, a one-line meaning. Rules that are not per key: types are tried in file order and the first match wins; an orthogonal type has no tier; a link may only go to the same or an earlier tier. One complete minimal file and one complete larger file, both of which `validate` accepts (tested). |
| `docs/reference/contract.md` | The folder layout and merge order (universal, packs, tier, type, fallback `document`). Every table: `[contract]`, `[authoring]`, `[metadata]`, `[[section]]`, `[[rule]]`, `[[criterion]]`, `[[header]]`, `disable`. For each key: type, default, allowed values. **Each rule type** (`header`, `section`, `pattern`, `field`, `link`, `unique`, `exec`) with its own parameters, as `rule.params` allows them (`internal/rule/build.go:73-143`). The criterion fields, with a statement of what a good `pass_anchor` and `fail_anchor` are. What changes an item hash. The regular-expression dialect (RE2: no lookaround, no backreferences, `docs/decisions.md` D3). One example contract with two rules and two criteria. |
| `docs/reference/pack.md` | `[pack]`, `[links]`, `[[resolver]]` (`match`, `lookup`, `fold_case`), `[[metadata.source]]` kinds and their keys, `[[header]]`, `[[rule]]`. The four source kinds and two resolvers each with an example. The statement that a pack is for a repository-specific format, and most teams need none. |
| `docs/reference/state.md` | The `.cairn/docs/<path>.json` format. Marked "written by Cairn; humans and AIs do not write it". For people who read it in review. |
| Every page | A short "Errors" table: the message text each key's validation gives. |

Item 17 builds the mechanism and the `cairn-toml.md` page. Item 18 does the contract, pack and state pages.

**Schema language or JSON Schema export: not proposed.** A JSON Schema would need a second generator and would still miss the cross-key rules (order of types, tier direction, `must_reference` targets) that `validate` already enforces. A model writes better from prose with examples, and `validate` gives the feedback loop. The pages are cheaper and cover both.

---

## 8. Part F: example setups

### What and where

`examples/<name>/` in the Cairn repository. Each is a complete, small repository layout:

```
examples/security-architecture/
  README.md                  what it is, who it suits, how to adopt, what to change first
  .cairn/
    cairn.toml
    contracts/universal.toml
    contracts/tiers/<tier>.toml
    contracts/<type>.toml    one per type that has a full contract
  Charter/..., Roles/..., Principles/..., Playbooks/..., Patterns/...   3 to 5 sample documents
```

Plus `examples/README.md`: a table of examples with one line each and what they show.

Why this and not `internal/.../embed` or a documentation snippet: the owner said "ship". A directory a person can read, copy and run `cairn` in is the most direct form. It needs no command and no code (D has been dropped). It is also testable (see below).

### Relation to `testdata/handbook`

Separate. The fixture stays a test fixture with deliberate findings (a placeholder, link syntax cases, three revision-table layouts, an excluded `Drafts/`; see `testdata/golden/ci/regression.txt`). An example must be clean, so it cannot be the fixture. Promoting the fixture would force the goldens (which depend on its flaws) to change for a documentation reason. The `README.md` says plainly that the fixture is not an example to copy. A clean engineering-handbook example is not planned in this increment (Open question 5).

`AGENTS.md` says the handbook fixture is "the only corpus the code knows, and only under `testdata/`". The code still knows no example: only one test reads `examples/`. The invariant text changes to say that tests read `testdata/handbook/` and `examples/`, and the code reads neither by path.

### How an example is kept true

One Go test, `internal/cli/examples_test.go`. It lists `examples/*` and for each example, through `cli.Env` with `Dir` at the example and `Git` nil:

1. `validate` exits 0 and prints no error.
2. `check` over every document at the lowest bar exits 0.
3. `check --library` exits 0.
4. `types` lists no document under the fallback type `document`.
5. Every `[[criterion]]` in every contract has a non-empty `pass_anchor` and `fail_anchor`, and no contract has more than four criteria (a size cap, to limit shallowness).
6. The example holds no path or text from a deny list kept in the test (for example a real company name list is not kept; instead the test refuses a URL with a host, an email address, and any digit sequence that looks like a regulation clause count above a small cap). Cheap, and imperfect on purpose; review does the rest.

If a loader or a key changes and an example stops loading, the gate fails. A new example is picked up with no edit to the test.

`substance` is not tested yet, because grading does not exist. When it does, one grading calibration run uses the examples' criteria as its first corpus.

### Minimum content of each example

| Part | Minimum |
|------|---------|
| Tiers | Three, named for authority: for example `foundational`, `canonical`, `applied`. |
| Bars | `structure` and `substance`, each with a description. |
| Types | A `charter` type at the top tier; a `role` type in the same tier (so a charter may link its roles, part B); at least one of principle or policy; at least one of playbook or procedure; at least one of pattern or template. Five to six types. |
| `[[require]]` | Exactly one charter. At least one playbook or procedure. |
| `target` | Set on the main types. |
| Contracts | `universal.toml` with at most four criteria and a few rules. Tier contracts nearly empty. **At least two full type contracts**: sections, rules, and criteria. Each criterion is binary, with `question`, `evidence`, `pass_anchor` and `fail_anchor`. At most four criteria per contract. |
| Relationships | `must_reference` and `may_reference` set so that the tier direction is shown working. |
| Sample documents | Three to five, short, each passing `structure`, and each of a different type, including the charter. They link each other so `impact` and `report` show something. |
| README | Purpose, the types and tiers in one table, how to adopt, what to change first, and the statement "a starting point; replace the criteria with your team's own". |

### Must not contain

- Anything specific to a real organisation: a name, a product, a team, a person, an internal term.
- A real regulation, standard or law quoted at length. A name may appear (for example "a data protection regulation") only in generic words. No clause text.
- A pack, unless the example is about one. None of the first three is.
- A Cairn marker in a sample document. Sample documents are ordinary Markdown with the front matter or tables the type needs.
- An id, status or approval field copied from any real process.

### How a user adopts one

No command. Copy the folder:

```
cp -r examples/security-architecture/.cairn  my-handbook/.cairn
cairn validate my-handbook
```

Then delete or replace the sample documents, edit `cairn.toml`, and run `cairn types`. The README of each example gives these steps. An AI that writes a foundation is pointed at the example and at `docs/reference/` together.

How they are pointed to:

| Place | Text |
|-------|------|
| `README.md`, "Try it in your repository" | A line: "Start from an example in `examples/`, or write `.cairn/` with the reference pages." |
| `README.md`, "Documentation" | A bullet for the reference pages and one for the examples. |
| `docs/README.md` | A row for `reference/`; one line saying `examples/` holds copyable setups (outside `docs/`). |
| `docs/reference/cairn-toml.md` | A closing section "Worked examples" linking to each example's `.cairn/cairn.toml`. |

`make docs-check` must pass on these links. Risk: `scripts/docscheck` may scan `examples/**/*.md` and fail on sample links that are valid only inside the example. If so, item 22 scopes it (the script is vendored: edit in `../skills`, then `make skills-sync`, `AGENTS.md`). Check this first in item 22.

### Which first

**Security architecture.** The owner's first real use is a security architecture team's handbook that starts from a charter. It exercises the charter, the role pattern from part B, a principle at `substance`, and a playbook. It is also the one the owner reviews. The compliance and legal examples reuse its shape and change the types.

### The three examples (generic)

| Example | Types (tier) | Full contracts | Samples |
|---------|--------------|----------------|---------|
| `security-architecture` | charter, role, principle (foundational); pattern, playbook (canonical); design-review (applied) | charter, principle, playbook | Charter; Role: Security Architect; Principle: Least Privilege; Playbook: Run a Design Review; Pattern: Service Authentication |
| `compliance` | charter, role (foundational); policy (foundational or canonical, per the owner); control (canonical); procedure (applied); evidence-request (applied) | policy, procedure | Charter; Role; Policy: Access Review; Control: Quarterly Review of Access; Procedure: Run an Access Review |
| `legal` | charter, role (foundational); guidance-note (canonical); playbook, template (applied) | playbook (contract review), template (clause) | Charter; Role: Reviewing Counsel; Playbook: Review a Supplier Agreement; Template: Confidentiality Clause; Guidance Note: When to Escalate |

### Risk: shallow contracts written without a domain expert

Real risk. A contract written without an expert will have criteria that sound right and grade nothing. The plan limits it:

- Few criteria: at most four per full contract, enforced by the test.
- Every criterion has pass and fail anchors, so a reviewer can disagree with something concrete.
- Criteria ask about the document, not the domain ("Does each principle say what it forbids?"), which a generalist can write.
- The README of each example states the contract is a starting point to replace.
- The owner reviews the security architecture example before it merges. That review is the acceptance of item 22. The compliance and legal examples are marked "unreviewed by a specialist" in their README until a person in that field reviews them. They still merge: they are tested to load, and the label is honest.
- Calibration later (grading increment) is the real test of a criterion. Until then, the label stands.

### Documents that change in the same commit (per item)

| Document | Change |
|----------|--------|
| `AGENTS.md` | "Invariants", first bullet: tests read `testdata/handbook/` and `examples/`; the code knows neither. "Architecture" tree: add `examples/`. |
| `README.md` | As above. |
| `docs/README.md` | As above. |
| `docs/architecture.md` | "11. Core and pack boundary", "Example packs": one sentence pointing to `examples/` for whole setups, which carry no pack. |

---

## 9. The order, and why

| Pos | Part | Why here | What it unlocks from an empty repository |
|-----|------|----------|------------------------------------------|
| 1 | D' (`validate`, reference pages) | The owner's workflow is: an AI writes `.cairn/`. Without a validator and a specification the AI works blind. It touches only loading, so it is low risk. | The AI writes, runs `cairn validate`, reads `file:line: key: message`, fixes, repeats. |
| 2 | B (library shape) | Needs the same loaders D' just made fast to change. The keys must exist before an example can use them and before the report can show standing. | The team writes "one charter, at least one playbook" and "principles aim for `substance`" into the model. |
| 3 | F (examples, security architecture first) | An example without B cannot show `[[require]]` or `target`. An example is the shortest way to a valid configuration after the reference pages. | A copyable foundation for the owner's first team; a tested one for later teams. |
| 4 | A (`impact`) | Smallest of the big features. Needs no state. It gives the second core job (related documents are known when one changes) before drift exists. It adds the reverse index that C needs. | "What does this principle touch?" on the first week. |
| 5 | C (`report`) | Needs B (targets, required) and A (cited by). Shows a new team what it has and what stands between it and the target. | The library view and the one-document view, on demand. |
| 6 | Grading | The owner puts weight on the AI-graded rubric early. A new library has little to drift and many documents with no `substance`. Grading makes `substance` attestable and ratcheted, and the criteria in the examples start to count. | The "part static, part AI" rubric becomes real. |
| 7 | Drift | A new handbook has little to drift. It matters when many documents derive from a few, so it comes after the library has grown. `impact` already gives most of the "which documents are related" value. | Suspect marks, `confirm`, `deviate`, `sweep`. |
| 8 | Authorities | Unchanged from the first plan. | Terms and decisions with one owner. |

Rejected order: grading before B and C. Grading needs a library worth grading and a way to see what is not graded; the report is that view.

Tracks that may run in parallel after item 18: B then F in one worktree; A in another. C waits for both.

---

## 10. Backlog

Format as in `BACKLOG.md`. Numbered from 16. Each item is one conventional commit or a short series and ends with `make check` green. Increment 1's note about item 15 (release scaffolding) is unchanged and not repeated.

### Item 16: share the TOML line locator

- Size: M
- Status: todo
- Depends on: none
- Parallel with: 17, 18, 19, 20, 21
- Touches: `internal/tomlpos` (new leaf package, imports nothing), `internal/model/locate.go`, `internal/contract/locate.go`, `internal/pack/locate.go` and their callers
- Acceptance: One locator that handles the three needs: dotted keys, `[table]` and `[[table]]` with index, and the line of the enclosing key for an inline table. The three copies are deleted. Every existing error-line test in `model`, `contract` and `pack` passes unchanged. The `model`, `contract` and `pack` packages still import nothing else from the module except `tomlpos`.
- Gate: `make check`
- Note: the three differ today (`internal/model/locate.go` keys by dotted path; `internal/contract/locate.go:17-20` keys by table and index; `internal/pack/locate.go` accepts dotted table names). Take the union; keep every existing test as the proof.

### Item 17: `cairn validate`

- Size: M
- Status: todo
- Depends on: none
- Parallel with: 16, 18, 19
- Touches: `internal/model/model.go` (partial model on error), `internal/cli/config.go` (stages out of `loadConfig`), `internal/cli/open.go`, `internal/cli/validate.go`, `internal/cli/cli.go` (command table), `testdata/golden/validate/*`, `docs/architecture.md` (10), `docs/decisions.md` (D12), `README.md`
- Acceptance: Stages model, packs (all of them), contracts, rules, as in part D'. Text lines are `file:line: key: message`. JSON has `valid`, `problems[]`, `skipped[]`. Exit 0 valid, 2 not. The five warnings are reported and never change the exit code. `loadConfig` behaves as before (all existing goldens unchanged). The fixture validates with no problem.
- Gate: `make check`

### Item 18: key tables and `docs/reference/cairn-toml.md`

- Size: M
- Status: todo
- Depends on: 17
- Parallel with: 19
- Touches: `internal/model` (exported `Keys` table), `scripts/refgen/` (new, standard library only), `Makefile` (`docs` target, wired into `make check`), `docs/reference/cairn-toml.md`, `docs/README.md`
- Acceptance: The page lists every key with type, default, allowed values, required, error text, and meaning, plus a minimal and a larger example that `validate` accepts (tested). A reflection test fails when a decoder tag is missing from the table or the table has a key the decoder lacks. A golden test fails when the committed page differs from the generated one. A model given only this page and `docs/architecture.md` section 1 can write a model file (manual spot check recorded in the commit message).
- Gate: `make check`
- Note: completes half of item 14. Item 14's status line is updated to say what remains.

### Item 19: contract, pack and state reference pages

- Size: M
- Status: todo
- Depends on: 18
- Parallel with: 20
- Touches: `internal/contract`, `internal/pack`, `internal/rule` (exported `Keys` tables; the rule parameters from `internal/rule/build.go:73-143`), `internal/state` (key table for the written format), `scripts/refgen/`, `docs/reference/contract.md`, `pack.md`, `state.md`
- Acceptance: Pages contain what part D'2 lists, including the parameters of each of the seven rule types and the criterion fields with the anchor guidance. The reflection test covers each decoder. Golden test as item 18. Item 14 is marked done.
- Gate: `make check`

### Item 20: retired documents are skipped as check subjects

- Size: S
- Status: todo
- Depends on: none
- Parallel with: 16, 17, 18, 19
- Touches: `internal/corpus/document.go` (`Retired bool`, read from `Metadata` through `model.Lifecycle`), `internal/corpus/corpus.go`, `internal/cli/check.go`, `attest.go`, `ci.go`, `testdata/handbook` (one retired example document, or a test-built one), `testdata/golden/check/retired.txt`, `docs/architecture.md` (6)
- Acceptance: A retired document is loaded and indexed, so links to it resolve. `check` and `attest` name it and say "retired, skipped" and do not run rules on it. `ci` does not ratchet it. The retired boolean uses `[lifecycle]` as `docs/architecture.md` section 6 says.
- Gate: `make check`

### Item 21: library shape: `target`, `[[require]]`, `check --library`

- Size: M
- Status: todo
- Depends on: 18, 20
- Parallel with: 22
- Touches: `internal/model` (keys, validation, key table rows), `internal/library` (new), `internal/bar` (`Standing`), `internal/cli/check.go` (`--library`), `testdata/handbook/.cairn/cairn.toml`, `testdata/golden/check/library-*`, `docs/architecture.md` (1, 5, 10), `docs/vision.md` (Vocabulary), `README.md`, `docs/reference/cairn-toml.md` (regenerated)
- Acceptance: The keys and messages of part B. `check --library` exits 1 on a missing or excess required document, 0 otherwise. A retired document is not counted. No ratchet change. The reference page regenerates and the golden test passes.
- Gate: `make check`

### Item 22: examples mechanism and the security architecture example

- Size: M
- Status: todo
- Depends on: 17, 21
- Parallel with: 23
- Touches: `examples/README.md`, `examples/security-architecture/**`, `internal/cli/examples_test.go`, `AGENTS.md` (Invariants, Architecture), `README.md`, `docs/README.md`, `docs/reference/cairn-toml.md` (links), `scripts/docscheck` scope if needed (through `../skills`)
- Acceptance: The test of part F passes for the example: `validate`, `check`, `check --library`, no fallback type, anchors present, at most four criteria per contract, no URL, email or host. The example meets the minimum content table. The README says how to adopt. The owner has reviewed the contracts (recorded in the pull request). `make docs-check` is green.
- Gate: `make check`
- Note: the owner's review is part of acceptance. The test cannot judge whether a criterion is good.

### Item 23: example: compliance

- Size: S
- Status: todo
- Depends on: 22
- Parallel with: 24
- Touches: `examples/compliance/**`, `examples/README.md`
- Acceptance: As the minimum content table. Passes the existing test with no change to it. README says "unreviewed by a specialist". The policy tier placement is decided with the owner (Open question 4).
- Gate: `make check`

### Item 24: example: legal

- Size: S
- Status: todo
- Depends on: 22
- Parallel with: 23
- Touches: `examples/legal/**`, `examples/README.md`
- Acceptance: As item 23.
- Gate: `make check`

### Item 25: `cairn impact`

- Size: M
- Status: todo
- Depends on: none (needs only increment 1)
- Parallel with: 17, 18, 19, 21, 22
- Touches: `internal/corpus/edge.go` or `cites.go` (`CitedBy`, `Impact`), `internal/corpus/doc.go`, `internal/cli/impact.go`, `internal/cli/cli.go`, `testdata/golden/impact/*`, `docs/architecture.md` (4, 10), `README.md`
- Acceptance: Part A. Text, Markdown and JSON goldens. `--depth 2` follows `derives` only; cycles end. Exit 0 with no citers; exit 2 for a non-document. No state is read (a test with an unreadable `.cairn/docs/` passes).
- Gate: `make check`

### Item 26: `assess` refactor and `cairn report <path>`

- Size: M
- Status: todo
- Depends on: 25
- Parallel with: 21, 22
- Touches: `internal/cli/assess.go` (new), `internal/cli/check.go` (becomes a caller), `internal/report` (new), `internal/cli/report.go`, `testdata/golden/report/*`, `docs/vision.md`, `docs/architecture.md` (10, 12), `README.md`
- Acceptance: Every existing `check` and `attest` golden is byte for byte unchanged. The document report has the eight sections of part C. A test compares the findings of `report` and `check` per bar for the same document. Text, Markdown and JSON goldens. Exit 0 for any report.
- Gate: `make check`

### Item 27: `cairn report` for the library

- Size: M
- Status: todo
- Depends on: 21, 26
- Parallel with: 28, 29, 30, 31
- Touches: `internal/report`, `internal/cli/report.go`, `testdata/golden/report/library*`, `docs/concept.md` (6, last paragraph), `docs/README.md`
- Acceptance: The seven sections of part C. Standing against target uses `bar.Standing`. Required documents come from `library.Check`. Suspect documents is an empty field in JSON. No score, no percentage grade. Goldens for the fixture with and without state.
- Gate: `make check`

### Item 28: `brief <document>`

- Size: S
- Status: todo
- Depends on: none
- Parallel with: 27, 29, 30, 31
- Touches: `internal/cli/brief.go`, `testdata/golden/brief/*`, `docs/architecture.md` (10)
- Acceptance: `brief` accepts a type name or a document path. For a path it resolves the type with the same code `check` uses, prints a header line naming the document, its type and the match, then the type's brief. A name that is both a type and a path is refused as ambiguous. `docs/architecture.md` already says `brief <type|doc>`; it needs no edit apart from the usage line.
- Gate: `make check`

### Item 29: `attest` applies a followed move

- Size: S
- Status: todo
- Depends on: none
- Parallel with: 27, 28, 30, 31
- Touches: `internal/cli/attest.go`, `internal/state` (a `Rename` write that uses `Save` only), `testdata/golden/attest/moved.*`, `docs/architecture.md` (3, "Identity")
- Acceptance: When a document has no state file and an orphan matches by git rename, then by content hash (`internal/state/follow.go:29`), `attest` writes the state at the new path, removes the old file, and adds a `history` event named `move` with the old path in `reason`. State is written by `state.Save` only (`AGENTS.md`, Invariants). A move with no match is left as it is and warned.
- Gate: `make check`

### Item 30: `--tolerate` that has no effect says so

- Size: S
- Status: todo
- Depends on: none
- Parallel with: 27, 28, 29, 31
- Touches: `internal/bar/attest.go` (`Outcome` gains `Notes`), `internal/cli/attest.go` (`writeAttest`), `testdata/golden/attest/tolerate-noop.txt`
- Acceptance: `--tolerate rule=n` for a rule with no findings, for a count at or above the real count, or for a rule that is not tolerable prints `note: --tolerate rule=n has no effect: <reason>`. Exit code and state unchanged.
- Gate: `make check`

### Item 31: fetch hint for a `--base` such as `release/1.0`

- Size: S
- Status: todo
- Depends on: none
- Parallel with: 27, 28, 29, 30
- Touches: `internal/gitx` (`Remotes` on the interface, `Exec`, `Fake`, shared suite), `internal/cli/ci.go:96-109`, `testdata/golden/ci/*`
- Acceptance: The first path segment is treated as a remote only when `git remote` lists it. Otherwise the hint fetches from `origin`. The hint for `origin/main` is unchanged. The suite passes for both `Exec` and `Fake`.
- Gate: `make check`

### Item 32: grading increment (to be split when started)

- Size: L
- Status: todo
- Depends on: 27
- Parallel with: none
- Touches: `internal/judge`, `internal/judge/judgetest`, `internal/cli/grade.go`, `internal/bar`, `internal/state`
- Acceptance: As increment 3 of `docs/research/2026-12-09-build-order.md`, with the examples' criteria as the first calibration set. A design note and a split into items come first.
- Gate: `make check`

### Item 33: drift increment (to be split when started)

- Size: L
- Status: todo
- Depends on: 32
- Parallel with: none
- Touches: `internal/drift`, `internal/cli/confirm.go`, `deviate.go`, `sweep.go`, `internal/cli/impact.go`
- Acceptance: As increment 2 of the build-order note. `impact` gains the state column. `report` fills the suspect slot.
- Gate: `make check`

### Order summary

| Item | Title | Size | Depends on |
|------|-------|------|------------|
| 16 | Share the TOML line locator | M | none |
| 17 | `cairn validate` | M | none |
| 18 | Key tables and `cairn-toml.md` | M | 17 |
| 19 | Contract, pack and state reference pages | M | 18 |
| 20 | Retired documents skipped | S | none |
| 21 | Library shape | M | 18, 20 |
| 22 | Examples mechanism and security architecture | M | 17, 21 |
| 23 | Example: compliance | S | 22 |
| 24 | Example: legal | S | 22 |
| 25 | `cairn impact` | M | none |
| 26 | `assess` refactor and document report | M | 25 |
| 27 | Library report | M | 21, 26 |
| 28 | `brief <document>` | S | none |
| 29 | `attest` applies a followed move | S | none |
| 30 | No-effect `--tolerate` note | S | none |
| 31 | Fetch hint for `release/1.0` | S | none |
| 32 | Grading | L | 27 |
| 33 | Drift | L | 32 |

---

## 11. Risks and trade-offs

| Risk | Handling |
|------|----------|
| Key tables become a second copy of the loaders' rules | The reflection test (item 18) fails on a missing or extra key. Tables hold descriptions and examples only; validation stays in the loaders. |
| `model.Parse` returning a partial model is misused | Documented "diagnostics only"; `Load` still returns `Model{}` on error; recorded as D12. |
| Staged `validate` needs up to three rounds | Each stage says which stages it skipped. Acceptable for an AI loop. |
| `report` without scores reads as a wall of counts | Fixed section order; at most ten rows in text; full detail in JSON. Revisit with Open question 1. |
| Examples drift from the loaders | One test loads every example (part F). |
| Example criteria are shallow | Section 8, last subsection. |
| `docscheck` fails on example links | Checked first in item 22. |
| The `assess` refactor changes `check` output by accident | Item 26 acceptance: every existing golden is byte for byte unchanged. |
| `check --library` and `ci` disagree about required documents | `ci` does not check them, by design: a missing document is not a regression caused by a change. Said in the architecture text. |

## 12. Decisions on the open questions

Answered by the owner on 2026-12-09. Where an answer changes a part above, this section wins.

| Question | Decision |
|----------|----------|
| 1. Scores and history | A score is wanted, with direction on how to raise it. Stored history is not wanted for now. The shape of the score is below. |
| 2. Required documents in CI | Cairn does not enforce it. `check --library` exits 1 on a missing or excess required document, and a project that wants it in CI runs that command there. `ci` stays unchanged. |
| 3. `validate --strict` | Possible, not committed. Left out of item 17; add it when an AI loop needs it. |
| 4. Compliance example, policy tier | The middle tier. A policy derives from something above it, such as a regulatory framework. |
| 5. Clean engineering-handbook example | Yes. A small item after item 22. |
| 6. A `target` on a bar with no contract items | A warning (`target-without-contract`). Some document types are not measured. |

### The score (confirmed 2026-12-09, "for now")

- A document's score is the share of its contract items, up to its type's target bar, that it meets: rules that pass and criteria graded as passed.
- A criterion that is not graded, or graded unknown, is left out of the share and shown as its own count, so a reader can tell "failing" from "not graded".
- Beside the share, the report says whether every blocking item is met, as a plain yes or no. Weight never offsets a failed blocking item.
- Each item is weighted by its level, so a blocking item counts for more than an advisory one. The weights are fixed in code and listed in the report's reference page; they are not configurable for now.
- A type and the library show the count of documents at target, and the same share summed over their documents.
- Every score is printed with its direction: the fixes ranked by how many items, and how many documents, each would move.
- The score is computed from the same findings as `check` and `report`. Nothing is stored. It is never an input to `ci` or to a bar.
- A type with no target has no score.

### Decisions taken from the critic survey (2026-12-09)

The owner accepted the recommendations of `docs/research/2026-12-09-llm-critic-survey.md`. The two that touch reports are in the score above. The rest bind the grading design, which is written before grading is built:

- A stored verdict records the judge model, the prompt hash and the contract version beside the content hash, and is reused only when all match.
- One criterion per call, with only the section it needs where the criterion names one.
- The judge gives the quote and the reason before the verdict. The quote is checked as a normalised substring of the document; a quote that is not found makes the verdict unknown, never pass.
- A labelled set per document type, with pass and fail examples, measures the judge before it is trusted; agreement is reported as true-positive and true-negative rates, not plain accuracy.
- When the judge model, the prompt or a criterion changes, the labelled set is rerun before any document is regraded.
- A borderline criterion is graded more than once and the majority wins; disagreement is unknown.
- A person can override a verdict; the record holds who, when, which criterion and why, and feeds the labelled set.
- A document's own claims that it meets a criterion are not evidence.

