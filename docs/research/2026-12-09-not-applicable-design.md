# Design: a criterion answered "not applicable" (backlog item 34)

Date: 2026-12-09. Repository `the repository root` read at commit `b62330c`. Nothing in the repository was edited. Every `file:line` is relative to the repository root. The quote rule is treated as "a normalised substring" throughout; item 41a is changing its details and nothing here depends on them.

## 1. The decision in one page

**Shape: option (d), mechanical applicability, and nothing else from the model.** A criterion may carry one new key, `applies_when`, a table holding exactly one test the tool evaluates itself: `section = "<id>"` (the criterion applies when the document has that `[[section]]`) or `find = "<RE2>"` (it applies when the pattern matches the visible text, with the pattern rule's `scope` vocabulary). When the test fails, the criterion reads `n/a`: met for the bar, no call made, nothing stored. The judge is never offered `n/a`; `judge.Validate` keeps rejecting any verdict but `pass`, `fail`, `unknown` (`internal/judge/validate.go:146-150`), and the prompt does not change.

**`n/a` is derived, never recorded.** It is recomputed on every read from the contract and the document now, exactly as a rule's result is. `check`, `attest`, `adopt`, `report`, `ci` and `grade` all reach it through `bar.Grades`, which gains the applicability result as a parameter the way it already takes `Normalized`. There is no `n/a` record in `grades`, so there is nothing new to forge, nothing for the tripwire to miss, and nothing a binary's prompt change can invalidate. A stored grade record that says `n/a` (hand-written) reads as `unknown` through `vocabulary()` (`internal/bar/ratchet.go:849-855`), as any word outside the vocabulary does.

**Precedence on read:** an override for the current content, then `n/a`, then stored verdicts. The override comes first so a reviewer who sees that the document does define components under another word can record `fail` and beat the pattern; the contract author then fixes the pattern.

**One human channel is added:** `grade --override <id>=n/a --reason …`. It is the existing override with a fourth word, bound to content, named, dated, evented, listed by `ci`. It is honest where today's workaround (`--override x=pass --reason "no citations"`) is not, and it is left out of the score and out of calibration. It opens no new power: a named person can already override to `pass`.

**Options (b) and (c), a model-answered applicability question, are not built.** (b) as a single answer gives a lenient model a route from a hard `fail` to a free `n/a`, with nothing to quote and nothing to check. (c), a separate applicability call, is sound (its cheap route is the `fail` verdict, which the leniency bias works against, and "applies" would need a quote of the subject), but it doubles calls for such criteria, needs a second record kind and a second prompt template, and the two trial cases are both expressible mechanically. Its shape is reserved as a third `applies_when` test, `question`, for later, and sketched in section 7 so it cannot collide with this one.

**Worst residual risk:** an author who words the subject so a `find` pattern misses it gets `n/a` for that criterion. The bound is the contract author's pattern (committed, reviewed, and prefer `section` over `find` wherever the type's structure allows), the visibility of `not applicable` in `check` and `report`, and the override to `fail`. It is a hole in one criterion of one type, decided by the contract author, not a hole in the tool.

**Backlog:** 34a (M) the key, its validation, `rule.Applies`, and every reader; 34b (S) `grade` asks nothing for an `n/a` criterion; 34c (S) report and score; 34d (S) the override word; 34e (S) calibration lists what it will not send. 34b to 34e depend on 34a and are parallel with each other. About three days in total.

## 2. The problem, in the code

A `pass` needs a quote found in the text (`internal/judge/validate.go:159-161`; prompt rule at `internal/judge/prompt.go:72`). A criterion whose subject is absent has nothing to quote, so the model's `pass` becomes `unknown` (`DemotedNoQuote`), and `unknown` never passes a bar (`internal/bar/bar.go:168-177`). The only control an author has is `disable` per type (`internal/contract/parse.go:116-129`), which removes the criterion for documents that do have the subject.

The codebase already has one mechanical applicability test, the `section` key: a criterion naming a section the document lacks is printed `section <id> not present; not graded` and stored nowhere (`internal/cli/grade.go:776-784`, `docs/architecture.md:710`). Its outcome is "not graded", which fails the bar, because the design assumes the `section` rule requires the section at `structure`. For an optional section the same criterion can never pass either. `applies_when` generalises this precedent and lets the author say that absence is fine, without changing what `section` does today.

## 3. The shape, in detail

### 3.1 The contract key

```toml
[[criterion]]
id           = "citation-form"
question     = "Does every framework citation use the required form?"
evidence     = "Quote one citation."
pass_anchor  = "Cites PCI DSS 4.0: 8.6.3 and NIST 800-53 r5: AC-6."
fail_anchor  = "Cites PCI-DSS section 8.6.3 and NIST AC-6."
bar          = "substance"
applies_when = { find = '(?i)\b(PCI DSS|NIST|GDPR|PDPA)\b' }

[[criterion]]
id           = "exception-owner"
section      = "exceptions"
applies_when = { section = "exceptions" }   # grade the section when present; absence is fine
…
```

| Sub-key | Type | Meaning | Validation |
|---|---|---|---|
| `section` | string | Applies when the document has a section the `[[section]]` item `<id>` matches, resolved as the `section` key resolves it (`sectionOf`, `internal/cli/grade.go:819-832`). | id shape in `contract` (as `section` is checked, `internal/contract/parse.go:239-243`); the id must name a `[[section]]` of some contract, in `rule` (`checkCriterion`, `internal/rule/build.go:252-261`, through `aliases` `:240-250`). |
| `find` | string | Applies when the RE2 pattern matches at least one region of the scope, each region with HTML comments removed. | compiles, in `rule` (`params.regex`). Both anchors, as text, must match it: an anchor shows the property, so it holds the subject. |
| `scope` | string | `body`, `line` or `sections:<id>`: the pattern rule's vocabulary (`internal/rule/pattern.go:14-19`, `:56-66`), same region code (`:91-108`). Default: `sections:<criterion.section>` when the criterion names a section, else `body`. Only with `find`. | as `rule.pattern.scope`. |

Exactly one of `section` and `find`; `scope` only with `find`; every value a string; no other sub-key. The table shape is checked in `contract.buildItem` with messages in the file's style (`"a criterion's applies_when is a table with section, or find and optionally scope"`); semantics in `rule.checkCriterion`, which is already where a criterion's `section` id is checked against the contracts.

Why one table key and not `applies_if_pattern` and `applies_if_section`: one entry in `criterionKeys` (`internal/contract/parse.go:57-60`), one validation function, one reference row with sub-rows, one place for a third test later. The `max = { words = N }` table of the pattern rule is the precedent (`internal/rule/pattern.go:70-78`).

### 3.2 Where applicability is evaluated

`rule` gains one exported function:

```go
// Applies says whether criterion it applies to d, and when it does not, why,
// in the words check prints. A criterion without applies_when applies.
func Applies(d *corpus.Document, it contract.Item) (applies bool, why string)
```

`rule` is the right home: it already validates a criterion's mechanical key, it owns scopes and regions, and it imports `corpus`, `contract` and `markdown`. `bar` cannot host it (`bar` may not import `corpus`; `internal/bar/imports_test.go`), and `judge` must not (it reads no contract). The `why` strings: `not applicable: section exceptions not present` and `not applicable: nothing in the body matches applies_when.find` (naming the scope).

Matching text: each region's text after `markdown.StripComments` (`internal/markdown/normalize.go:39-41`). The subject, like the evidence, must be visible text; a subject inside a comment neither makes the criterion apply nor can be quoted. Fenced code is visible and is matched; when item 37 gives pattern rules a `code` key, `applies_when.find` may take the same key and the same default, in that item. The pattern rule does not strip comments today; this is a deliberate difference and is written into the reference row.

### 3.3 Where the result travels

Every reader of grades goes through `bar.Grades` (`internal/bar/ratchet.go:828-846`), but not every caller is in `cli`: `bar.Ratchet` calls it from `Subject` (`:213`) and `bar.ContractChange` from `Report` (`:738`). So the result is carried as data:

- `bar.Grades(st, contentHash, normalized string, items []contract.Item, notApplicable map[string]string)`; the map is criterion id to `why`. For an id in it: an override on the current content wins as today (`:837-839`); else `Grade{Verdict: GradeNA, Note: why}`; stored records are not read.
- `bar.Subject.NotApplicable` and `bar.Report.NotApplicable`, filled in `cli/ci.go` beside `Normalized` (`:450`, `:474`, `:568`). `heldBelowPass` (`:573-583`) returns false for an id in the map: removing a record cannot raise a verdict that is decided before records are read.
- `cli/assess.go:gradesOf` (`:66-68`) computes the map with `rule.Applies` over the criterion items and passes it; `adopt.go:98`, `attest.go:171` and `grade.go:753` already go through `gradesOf` or can.
- `bar.GradeNA = "n/a"` joins the constants at `internal/bar/bar.go:19-23`; `criteria()` (`:152-181`) treats it as met and appends the id to a new `Result.NotApplicable []string`, so `check` can count it without a finding.

One test holds the rule together: a fixture document graded `n/a` by `check`, `attest`, `report`, `ci` and `grade --dry-run` for the same criterion, from the same contract.

## 4. Evidence for an `n/a`, and what each reader checks

| Question from the brief | Answer |
|---|---|
| What evidence does an `n/a` need? | None from the model, because the model never gives one. The evidence is the absence of the subject under the contract's own test, and the tool prints the test it ran. |
| Is a reason enough? | For the mechanical `n/a` the tool writes the reason. For the human `--override x=n/a`, `--reason` is required as for every override (`internal/cli/grade.go:234-236`). |
| Can anything be checked mechanically? | Everything: the test is a regex or a heading match over the document now. There is no stored claim to check. |
| What does `bar` recheck on every read? | The whole thing: `rule.Applies` runs on every `check`, `attest`, `report`, `ci` and `grade`. An edit that adds the subject turns `n/a` into "not graded" at once, with the usual fix `run cairn grade`. |
| What does `ci` do? | Nothing new. It reads the derived `n/a` as met; it neither blocks nor warns for that criterion (there is a grade for the current content, so the "not re-attested" row does not fire); it lists nothing, because nothing was recorded. `ci` still calls no model and reads no prompt. |

## 5. Threat table

In the style of `docs/research/2026-12-09-grading-design.md` section 5. "Worse than today" is the owner's test; no row is.

| Who | What they could do | What stops or reveals it | What remains |
|---|---|---|---|
| Judge (model) | Prefer `n/a` to a hard `fail` | The response vocabulary has no `n/a`; `Validate` rejects it (`CheckVerdict`), nothing stored. The prompt does not mention applicability. | None for `n/a`. A `pass` without a quote still reads `unknown`, as today. |
| Document author (person or agent) | Word the subject so `applies_when.find` misses it: "parts" for "components" | The pattern is the contract author's, committed and reviewed; `check` and `report` print `not applicable: nothing in the body matches …` for the criterion, so the voided criteria are visible per document; a reviewer's `--override x=fail` beats `n/a`. | **The worst residual risk.** A weak pattern is a hole in that criterion for every document of the type. Bounds: prefer `section` tests; write `find` for the subject's unavoidable marks (framework names, a heading, a table header); review `n/a` counts. A library-wide count of `n/a` per criterion is listed in section 9 as a later addition. |
| Document author | Move the subject into an HTML comment | Comments are stripped before matching, so the criterion is `n/a`; but the subject is then invisible to every reader too, and the document says nothing about it. | The same as deleting the subject, which no criterion can prevent. |
| Document author | Hide the subject in a code fence | Fences are matched: the criterion applies. | None. |
| Contract author | Loosen a pattern so more documents read `n/a` | The contract diff; the `ci` whole-corpus report on a contract change (`docs/architecture.md:541`) shows failures, not new `n/a`s. | A silent widening. Same power as `disable` today, and as visible. The later `n/a` count closes it. |
| Anyone with write access to `.cairn/docs/` | Write a `"verdict":"n/a"` grade record | Reads as `unknown` through `vocabulary()`; the tripwire needs a `grade` event as for any record. | Nothing new: `n/a` has no record, so there is no new forgery. The known residual (a real quote and a forged event) is unchanged. |
| Anyone with write access | Write an `n/a` override by hand | Needs an `override` event naming who and why (`internal/bar/ratchet.go:592-619`), else block; listed by `ci` as `overridden n/a by …`. | The same as a forged `pass` override: not worse. |
| Anyone | `--override x=n/a` on every criterion | Named, dated, reasoned, content-bound; event in history; shown in the diff and the `ci` listing; left out of the score, so it does not raise a number. | The social cost is the control, as for `pass` overrides and tolerances (`docs/architecture.md:554`). |
| Attester | `attest --bar substance` on `n/a` criteria | They are met; `contract_items` records their item hash as today (`internal/bar/bar.go:185-193`). | None. |
| Binary upgrade | Change what text is matched (item 37 fences, a normalisation change) | Deterministic; a flip shows as "not graded" at the next `check`, with the fix. | A document that was `n/a` may need a grade after an upgrade. Said in the reference row. |
| Pathological pattern | Hang `ci` | Go `regexp` is RE2: linear time, no backtracking. | None. |

## 6. Effect on each surface

| Surface | Change | Evidence of today's shape |
|---|---|---|
| Response JSON and `Validate` | None. `n/a` is not in the vocabulary; a judge that returns it is rejected. | `internal/judge/validate.go:146-150` |
| The prompt and its hash | None. No grade or calibration is invalidated. | `internal/judge/prompt.go:25`, `:78-82` |
| Stored record | None. No `n/a` record exists. A hand-written one reads `unknown`. | `internal/bar/ratchet.go:849-855` |
| Item hash | `applies_when` is **left out of the item hash** (open question 1): one entry added to `excludedItemKeys` (`internal/hash/funcs.go:15`). No existing item has the key, so no hash changes and `hash_version` stays 1. See the reasoning under open question 1. | `internal/hash/funcs.go:61-70` |
| `bar.Grades` | New parameter; override, then `n/a`, then records. `Grade.Verdict` may be `GradeNA`; `Grade.Note` holds why. | `internal/bar/ratchet.go:828-846` |
| `bar.Verdict` | `GradeNA` is met; `Result.NotApplicable []string` lists the ids; no finding. | `internal/bar/bar.go:152-181` |
| `check` | The verdict line counts it beside tolerated and advisory: `substance: PASS (1 not applicable)`; `verdictPart` gains a field. | `internal/cli/check.go:381-437` |
| `attest`, `adopt` | Read through `gradesOf`; nothing else. | `internal/cli/attest.go:171`, `adopt.go:98` |
| `report` | `Document.NotApplicable []Criterion` with `Status` = why; text and Markdown print `Not applicable   1 criterion` and the lines as `Not graded` does; JSON adds the field (`report_version` stays 1: "never when one is added"). | `internal/report/document.go:6-7`, `:33-35`; `internal/cli/report.go:215-236`; `internal/report/text.go:103-109` |
| Score | `n/a` is left out of the share and is not blocking: a new `case gradeNA: s.NotApplicable++`; `Score.NotApplicable` as `not_applicable`; the text says "1 criterion not applicable, left out of the share". | `internal/report/score.go:169-182`, `:93` |
| `ci` | `Subject.NotApplicable`, `Report.NotApplicable`, filled in `cli/ci.go`; `heldBelowPass` false for those ids. No block, no warn, no listing for a mechanical `n/a`. New row in the ratchet table (section 8). | `internal/cli/ci.go:450`, `:474`, `:568`; `internal/bar/ratchet.go:213`, `:573-583`, `:738` |
| `grade` | In `call()`, before `storedRuns`: `rule.Applies`; when false, `c.na = why`, no requests. Printed `  n/a      <id>   not applicable: …` (the label fits the 8-wide column); counted as `, N not applicable` in the summary; not a failure for the exit code; `--fresh` and `--criterion <id>` do not ask it; `--dry-run` shows `n/a` where it shows `whole document` or `section <id>`; `--request` writes no file and counts it among "not asked"; `--accept` refuses a file for it as "a criterion this run does not ask" (already the rule). | `internal/cli/grade.go:763-814`, `:1104-1172`, `:1262-1338`; `docs/architecture.md:666` |
| `--runs` majority | Unchanged: `pass`, `fail`, `unknown` combine as today (`majority`, `internal/bar/ratchet.go:947-958`). `n/a` is decided before any run is read and is never a run verdict, never in a key. | |
| Calibration | `expect = "n/a"` is **not** accepted: the judge never produces it, so there is nothing to measure. `calibrate` applies the criterion's test to every case's text; a `path` or `text` example the criterion does not apply to is listed under "not applicable (not sent)" and counted apart, as stale labels are. Anchors of a `find` criterion always apply (validation requires it); anchors of a `section` criterion are sent as that section's body, so they apply by construction. The stamp (`calibrated_with`) is unchanged: no prompt hash changes. | `internal/calibration/calibration.go:255-261`; `internal/cli/calibrate.go:224-315`, `:565-633` |
| Override command | `--override <id>=n/a` accepted (`check()`); `bar.vocabulary` accepts `n/a` for an **override** only (a grade record with it still reads `unknown`); `writeOverride` prints no `[[example]]` block for it (as for `unknown`); `unlabelledOverrides` already lists `pass` and `fail` only; the `ci` listing prints `overridden n/a by …` through `o.Verdict`. State reference row for `overrides.<criterion>.verdict` gains the word. | `internal/cli/grade.go:221-238`, `:290-340`; `internal/bar/ratchet.go:623-642`; `internal/state/keys.go:146` |
| File transport | None beyond the plan: an `n/a` criterion is not asked, so no request file; a response for it is refused as not asked. | `docs/architecture.md:659-667` |
| Anchor check | None at grading time. One new `validate` error: a `find` pattern that neither anchor matches. | |

Two distinctions worth stating in the docs so a reader does not conflate them: `vocabulary()` for a **grade record** stays `pass`, `fail`, `unknown` (anything else is `unknown`); for an **override** it becomes `pass`, `fail`, `unknown`, `n/a`. Two small functions, or one with a flag, and a test that pins both.

## 7. Does the prompt change?

No. The model is never asked about applicability, so the whole-document template and the section template keep their bytes and hashes; every stored grade and every `calibrated_with` survives. Nothing like the second-template trick of the `section` key (`internal/judge/prompt.go:27-39`) is needed.

If option (c) is ever built, it is a third `applies_when` test, `question = "…"` (with `evidence = "…"`), answered in its own call under its own template (`applicabilityPromptTemplate`, its own hash added to the stamp as the section hash is, `internal/cli/calibrate.go:323-332`), stored as a record of its own kind (`applicability.<criterion>` or a sixth key part), with `pass` = applies and needing a quote of the subject, `fail` = does not apply and needing none, `unknown` = the criterion is not graded. That keeps the whole-document prompt untouched then too. Not in this increment.

## 8. Documents to update (same commit as the code that moves them)

- `docs/architecture.md` §5 "Bar verdict" table (`:459-465`): a row "The criterion's `applies_when` test finds no subject in the current text | `n/a`, met | (no message; `check` counts it)" placed before the override row, and one sentence on precedence. Ratchet table (`:521-535`): a row "A criterion at or below the met bar reads `n/a` | **met**, nothing printed | Decided from the contract and the document now, like a rule; nothing is stored, so nothing can be forged. An override for the current content decides first." Failure modes (`:547-558`): one row on wording evasion.
- `docs/architecture.md` §8: a short subsection "Not applicable" after the section paragraph (`:706-710`): the key, the two tests, the text matched, that the judge is never offered it, the override word. The exec table's Skip row (`:639`) gains the `n/a` case.
- `docs/reference/contract.md`: regenerated rows for `criterion.applies_when` and its sub-keys (`internal/contract/keys.go:105-126` pattern) and one bullet in "Writing criteria and anchors" (`:66-67`): when the subject can be absent, say so with `applies_when`; prefer `section`; the anchors must hold the subject; whether the key is in the hash (open question 1).
- `docs/reference/state.md`: regenerated for the override verdict word.
- `docs/decisions.md`: D14, "How is a criterion not applicable?", in D13's form (`:196-212`): context, decision (mechanical, derived, never from the model, never stored), why, consequences (the residual risk, the parked `question` test).
- `README.md` if it lists criterion keys.

## 9. Backlog

Item 34 of `BACKLOG.md` (`:479-486`) becomes the heading of this split. The rules at `BACKLOG.md:5-11` apply. Each item updates the documents it moves in the same commit (`AGENTS.md:27-28`). Tests build their contract under `t.TempDir()` as the ratchet tests do, or add one `applies_when` criterion to a fixture type and refresh the goldens that gain a line; the implementer names which in the commit.

## Item 34a: `applies_when` on a criterion, read as `n/a` by every command

- Size: M
- Status: todo
- Depends on: none
- Parallel with: none
- Touches: `internal/contract/parse.go` (`criterionKeys` gains `applies_when`; `buildItem` checks the table shape: exactly one of `section` and `find`, `scope` only with `find`, strings only, id shape), `internal/contract/keys.go` (the rows), `internal/rule/build.go` (`checkCriterion`: section ids through `aliases`, `find` compiles, `scope` vocabulary, both anchors match `find`), `internal/rule/applies.go` (new: `Applies`; regions as the pattern rule's, comments stripped) and `applies_test.go`, `internal/hash/funcs.go` (`excludedItemKeys` gains `applies_when`, if open question 1 is decided as recommended), `internal/bar/bar.go` (`GradeNA`; `criteria` treats it as met; `Result.NotApplicable`), `internal/bar/ratchet.go` (`Grades` parameter; `Subject.NotApplicable`, `Report.NotApplicable`; `heldBelowPass`), `internal/bar/bar_test.go`, `ratchet_test.go`, `internal/cli/assess.go` (`gradesOf` evaluates and passes the map), `internal/cli/ci.go` (the three `Subject`/`Report` sites), `internal/cli/check.go` (`verdictPart`, `verdictLine`), `internal/cli/grade.go` (`call`: no requests for an `n/a` criterion; `writeCall` prints the `n/a` label and why; counts), `testdata/golden/check/*`, `testdata/golden/ci/*`, `docs/reference/contract.md` (regenerated), `docs/architecture.md` (5, 8), `docs/decisions.md` (D14)
- Acceptance: A criterion with `applies_when = { find = … }` on a document whose visible text does not match reads `n/a`: `check --bar substance` passes with `(1 not applicable)` in the verdict line, `attest` records the bar, `ci` neither blocks nor warns for it on a document that met the bar, and `grade` makes no call and stores nothing for it. The same criterion on a document that matches is `not graded` as today. A subject inside an HTML comment does not make the criterion apply; one inside a code fence does. `applies_when = { section = "x" }` reads `n/a` when the document lacks the section and the same `section = "x"` criterion without it stays `not graded`. An override of `fail` on the current content beats `n/a`; a stored grade record whose verdict is `n/a` reads `unknown`. `validate` reports, with file and line: both `section` and `find`; neither; `scope` without `find`; a non-string; a bad regex; a section id no contract defines; a `find` that an anchor does not match. Adding `applies_when` to a criterion does not change its item hash (or does, per open question 1), with a test. `bar`'s import test still passes; `rule` still imports no `state`. Every golden that did not gain an `n/a` criterion is byte for byte unchanged.
- Gate: `make check`

## Item 34b: `grade` plans, prints and counts an `n/a` criterion

- Size: S
- Status: todo
- Depends on: 34a
- Parallel with: 34c, 34d, 34e
- Touches: `internal/cli/grade.go` (`--dry-run` shows `n/a`; `--request` writes no file and counts it in "not asked"; `--fresh` and `--criterion` do not ask it; the exit code ignores it; the summary line), `testdata/golden/grade/*`, `docs/architecture.md` (8: the exec table's Skip row, the file transport)
- Acceptance: `grade --dry-run` lists the criterion as `n/a` with its reason and excludes it from the call count; `grade --request` writes no file for it and names it among the criteria not asked; `grade --accept` refuses a response file for it as a criterion the run does not ask; `grade --fresh` and `grade --criterion <id>` make no call for it; the summary reads `…, 1 not applicable`; the exit code is 0 when every other criterion passes.
- Gate: `make check`

## Item 34c: report and score leave `n/a` out of the share

- Size: S
- Status: todo
- Depends on: 34a
- Parallel with: 34b, 34d, 34e
- Touches: `internal/report/document.go` (`NotApplicable []Criterion`), `internal/report/score.go` (`gradeNA`; `Score.NotApplicable`), `internal/report/text.go`, `markdown.go` (`Not applicable` block; the share line), `internal/cli/report.go` (fills the list with `Status` = why), `internal/report/score_test.go`, `render_test.go`, `testdata/golden/report/*`, `docs/architecture.md` (10, if the score's fields are listed there)
- Acceptance: A document with one `n/a` criterion shows it under `Not applicable` in text, Markdown and JSON with the reason as its status, not under `Not graded`; the score's `items`, `weight`, `blocking_met` and percentage are those of the remaining items; `not_applicable` is 1; the text says "1 criterion not applicable, left out of the share"; `report_version` is unchanged.
- Gate: `make check`

## Item 34d: `grade --override <id>=n/a`

- Size: S
- Status: todo
- Depends on: 34a
- Parallel with: 34b, 34c, 34e
- Touches: `internal/cli/grade.go` (`check` accepts the word; `writeOverride` prints no example for it; the fix line of `writeFix` names `n/a` among the words), `internal/bar/ratchet.go` (override vocabulary accepts `n/a`; grade-record vocabulary does not; one test pins both), `internal/state/keys.go` (`overrides.<criterion>.verdict` allowed words), `docs/reference/state.md` (regenerated), `testdata/golden/grade/override-*.txt`, `testdata/golden/ci/*`, `docs/architecture.md` (8: the override row)
- Acceptance: `grade <doc> --override x=n/a --reason …` writes the override and its event through `state.Save`, prints the record and no `[[example]]` block; `check` then reads `x` as `n/a` and the bar is met; after an edit the criterion is not graded again; `ci` lists `x: overridden n/a by …` and blocks the same override written without its event; `calibrate` does not list it as unlabelled; a grade record with `"verdict":"n/a"` still reads `unknown`.
- Gate: `make check`

## Item 34e: `calibrate` lists the cases a criterion does not apply to

- Size: S
- Status: todo
- Depends on: 34a
- Parallel with: 34b, 34c, 34d
- Touches: `internal/cli/calibrate.go` (`calibrationCases` applies `rule.Applies` to a `path` example's document and the criterion's test to a `text` example's passage; a case that does not apply is listed, not sent), `internal/calibration/calibration.go` (`expect` stays `pass` or `fail`; the error for `n/a` says why), `testdata/golden/calibrate/*`, `docs/architecture.md` (8: calibration table)
- Acceptance: A `path` example whose document the criterion does not apply to is listed under "not applicable (not sent)" with the reason and makes no call; a `text` example whose passage does not match `find` likewise; `expect = "n/a"` is a `validate` error naming the two words accepted and saying the judge never gives `n/a`; the anchor check and the agreement table count only the cases sent; the `calibrated_with` line is unchanged by the key.
- Gate: `make check`

Later, not in this increment: a per-criterion `n/a` count in the library report, so a loosened pattern is visible; the `applies_when.question` test (section 7); a `code` sub-key when item 37 lands.

## 10. Open questions for the owner, each with a recommendation

1. **Is `applies_when` in the item hash?** Recommendation: **no**, add it to `excludedItemKeys`. Reason: a stored verdict stays a faithful answer to the unchanged question whether or not the test applies; when the test says `n/a` the verdict is not read, and when it says "applies" the verdict was made on the same text under the same prompt. Including it would turn every existing grade of the criteria you add the key to into "not graded" and cost a regrade of those criteria across the corpus, for no gain in soundness. The cost of excluding it: a change to the pattern is not a "contract moved" event, which is benign because it can only produce a met bar or a "not graded" warning, never a block. If you prefer the simpler rule "every semantic key is in the hash" (as `section` is, `docs/reference/contract.md:67`), the implementer writes one line less and the reference says so; budget the one-time regrade.
2. **Does `find` strip HTML comments where the pattern rule does not?** Recommendation: **yes**, as designed: the subject, like the evidence, must be visible text. If you would rather keep the two rules identical, the pattern rule's comment handling is the one to change, and that is a separate item.
3. **Is the override word `n/a` wanted now, or is `pass` with a reason enough?** Recommendation: **wanted**, as item 34d: it is honest in the `ci` listing, left out of the score, and it feeds no false label to calibration; it adds no power a named person does not already have.
4. **Should `calibrate` accept `expect = "n/a"` as a deterministic test of a pattern (no model)?** Recommendation: **no**. Calibration measures the judge; a pattern is tested by `validate` (anchors must match) and by `check`. If pattern tests are wanted, they belong beside the contract as a `validate` stage, not in the labelled set.
5. **Should the example contract gain one `applies_when`?** Recommendation: **yes, after you agree**: `exception-owner` in `examples/security-architecture/.cairn/contracts/principle.toml:84-90` with `section = "exceptions"` and `applies_when = { section = "exceptions" }` once item 32f's section naming is in; it is the idiom "grade the section when present" and gives the reference a real example.
6. **Default `scope` when the criterion names a section.** Recommendation: default to `sections:<criterion.section>` so the subject is looked for where the quote must come from; the author may widen it explicitly.

## Also noticed

- A criterion with `section = "x"` on an optional section can never pass today (`docs/architecture.md:710`): "not graded" fails the bar and the `section` rule only reports absence when `required = true`. `applies_when = { section = "x" }` is the opt-in fix; the reference should say so under the `section` row.
- `grade`'s exit code treats an absent section (`c.absent`) as a failure (`internal/cli/grade.go:938`) while the bar reads it as "not graded"; consistent, but the message `not graded` in the summary (`:1159-1160`) and the `absent` label use different words for one state.
- `vocabulary()` is shared by grade records and overrides (`internal/bar/ratchet.go:838`, `:849-855`, `:579`); item 34d has to split it, and a test should pin that a grade record never reads `n/a`.
