# Design: cheaper grading on long documents (item 40), elided and over-long quotes (41b), one step out of unknown (42)

Date: 2026-12-09. Repository `the repository root` read at commit `afa376f`. Nothing in the repository was edited. Every `file:line` is relative to the repository root. Nothing is released yet: `CHANGELOG.md` has one `[Unreleased]` section and `git tag` prints nothing, so a prompt or key change today breaks no committed library.

## 1. The decision in one page

| Question | Answer |
|---|---|
| Cheapest change that keeps one verdict per criterion, the quote rule and the record format | None of the three is touched by anything below the batch option. Do, in this order: (40a) make the shared prefix of a prompt explicit in the request and let the wrapper report cached tokens, so a provider cache can be used and *seen*; (40b) `--dry-run` totals and `--budget`; (40c) `judge.exec.parallel` for wall time; (40d) batch grading, opt-in, only if 40a measured on the long type still leaves the cost too high. Encouraging `section` is a documentation line in 40b and a contract decision for the owner, not code. |
| Is the prompt cache-friendly already | Yes. Everything before `Criterion:` is the role, the marker sentence and the document (`internal/judge/prompt.go:43-53`), identical for every criterion of one document, with one theoretical exception: the marker number is chosen over the criterion's fields too (`prompt.go:136`), so an anchor that contains a literal marker would change it. The run number is not in the prompt. Calls of one document are consecutive (`internal/cli/grade.go:545-551`, `:917-934`). What is missing is a way for the wrapper to *know* where the shared part ends without parsing the prompt, and a way for Cairn to see whether caching happened. |
| What the exec protocol passes | One added request key, `shared_prefix`: the prefix of `prompt` that is the same for every criterion of this document under this template. A wrapper marks it for its provider's cache and sends the rest as the per-criterion part; a wrapper that ignores it is unchanged. One added optional usage key, `cached_prompt_tokens`, which `grade` prints and records on the event. No provider is named anywhere. |
| Batch grading | Possible without breaking the rules (each criterion keeps its own quote, reason, verdict, validation, key and event), but it is a second template and a second request schema, the survey's one-criterion-per-call advice is against it (`docs/research/2026-12-09-llm-critic-survey.md:56`, `:202`), and after caching its saving over per-call drops from about 15x to about 4x. Build it last, opt-in by flag, and let `calibrate --batch` measure it before `grade --batch` is allowed. The mode is recorded by its own prompt hash, which lands in the stored key and in `calibrated_with` with no new field. |
| Elided quotes | Do not accept them yet. Tighten the prompt once, bundled with the quote-length sentence and the table-row sentence, and measure in the next trial. The exact acceptance rule is written down in section 3.2 as item 41c, to build only if the rate after the prompt change still matters. A prompt change costs less than the brief assumes: `check` and `ci` do not compare the prompt hash on read (`docs/architecture.md:468`, `internal/bar/ratchet.go:826-828`), so no stored verdict changes; `grade` re-asks a criterion the next time it is run and drops the old-prompt records when the new one lands (`grade.go:1046-1055`); each type is recalibrated once. |
| Over-long quotes | Cut, do not reject and do not demote: cut the quotable quote at the last word boundary at or before 600 characters, then run the found check on the cut quote. A prefix of a found passage is found, so the stored quote is still real text and still found on every read; the call is not wasted; the note says `quote cut from 638 to 597 characters`. The prompt tells the model the limit so the cut is rare. |
| Hole in `--redo` | Two. (1) The tripwire today lets a removed run be covered by *any* new `grade` event for the criterion (`ratchet.go:607-617`), and removed runs are not listed (`ratchet.go:472-478`), so `--fresh` followed by a hand deletion of the `fail` run already passes `ci` unseen; `--redo` must come with a `redo` event *and* a tightening: a run removed or rewritten for the current content under the same prompt and judge needs a `redo` event, else block. (2) The event must carry the verdicts replaced, in run order, so the re-roll is visible in the `ci` listing and so `ci` can check the count against the diff. New runs keep numbering upward (never reuse a run number), so a redo is always removed-plus-added in the diff, never a rewrite. |

## 2. Part 1: cost

### 2.1 Where the tokens go

| Measured | Per call | Of which document (about 3.8 bytes per token) | Of which instructions, anchors and criterion |
|---|---|---|---|
| Long type: 34 criteria, 53 KB, 577k prompt tokens | about 17k | about 14k (82%) | about 3k |
| Short type: 28 criteria, 10 KB, 118k prompt tokens | about 4.2k | about 2.6k (62%) | about 1.6k |

The document is sent once per criterion, so on the long type four fifths of every call is text the judge has already seen. The older system sends the document once for ten scores. The quote rule and one-verdict-per-criterion do not require the document to be sent 34 times; they require the judge to see the document when answering each criterion. A provider prompt cache gives exactly that.

Estimate with the usual cache terms (a cached read billed at about a tenth of base, a cache write at about a quarter above base, a five-minute life refreshed by each hit; the owner's provider may differ): the long document costs one priming call of about 17.5k base-equivalent tokens, then 33 calls of about 1.4k (cached document) + 3k (own part) = 4.4k, about 163k in all, or 28% of today, so roughly $0.70 instead of $2.41. The regrade in the brief ($0.33 for 240 calls) is consistent with the cache having applied; the first trial's $2.41 says it did not, or not fully, and Cairn cannot tell which, because `usage` has no slot for it (`internal/judge/judge.go:164-169`; an unknown usage key is a rejection, `internal/judge/validate.go:288`, `:333-335`). Making the cache visible is the first step, because every later choice depends on the number it shows.

### 2.2 Cache guidance and structure (item 40a)

**Is the prefix identical today.** The rendered prompt is, in order: the two marker definitions and the role sentence (`prompt.go:43-45`), for a section criterion the section note (`prompt.go:37-39`), the sentence naming the markers, the open marker, the document, the close marker (`prompt.go:49-53`), then `Criterion:` (`prompt.go:55`). The document is the same bytes for every criterion (`Render` strips comments and trims, `prompt.go:133-135`). The one variable in the prefix is the marker number `N`, chosen as the least number whose markers occur in none of `[sent, heading, c.ID, c.Question, c.Evidence, c.PassAnchor, c.FailAnchor]` (`prompt.go:136-137`). It is 1 unless a document or an anchor contains a literal `<<<DOCUMENT 1>>>`; an anchor that does would give that criterion a different prefix. Leave the rule as it is (its safety property, `prompt.go:19-22`, is worth more than a contrived cache miss), and make the prefix explicit per request so a wrapper never has to assume.

**The request key.** Add to `judge.Request` a field `SharedPrefix string \`json:"shared_prefix"\``: the rendered prompt up to the byte before `Criterion:`. `prompt == shared_prefix + <the rest>` always holds. The wrapper that wants caching sends `shared_prefix` as the cacheable block and `prompt` with that prefix removed as the rest; in jq, `.prompt[(.shared_prefix|length):]`, which measures both strings in the same unit, so no language's notion of string length can disagree with Cairn's. A string, not a count, for that reason. The document is duplicated in the request (a 70 KB document makes a 140 KB request on a local pipe; there is no cap on stdin, only on stdout, `internal/judge/execjudge/exec.go:41-44`). Implementation: split `promptTail` into a shared part ending before `Criterion:` and an own part, keep `promptTemplate = promptHead + promptTail` byte for byte so `PromptHash` is unchanged, render the shared part separately to fill the field, and test that the rendered whole equals shared + own, that two criteria of one document get the same `shared_prefix`, and that the prompt hash vector and `testdata/golden/judge/prompt.txt` are unchanged.

**The usage key.** Add `CachedPromptTokens int \`json:"cached_prompt_tokens,omitempty"\`` to `judge.Usage`, decoded as the other counts (`validate.go:293-305`), checked non-negative and at most `prompt_tokens`, summed into the event as `history[].cached_prompt_tokens` (`internal/state/types.go:88-99`, row in `internal/state/keys.go:157-177`, `docs/reference/state.md` regenerated), and printed in the summary: `118k prompt tokens, 90k of them cached`. A new state key means an older binary refuses a newer file with `unknown key`, as the existing rule says; nothing is released, so nothing is lost.

**Order of calls.** A cache is written when the first call that carries the prefix completes, so the first call of a document must finish before others start, and calls of one document must stay consecutive. `gradeDoc` already does both (`grade.go:917-934`); the parallel item keeps the first rule (prime, then fan out). `calibrate` sends a different text per case, so it gains nothing from a cache except across the runs of one case (`internal/cli/calibrate.go:187-204` keeps them consecutive).

**Wrapper guidance.** `examples/judge-wrapper.sh` gains three comment lines and an optional branch: "if your model tool caches a prompt prefix, send `shared_prefix` as that prefix and the rest of `prompt` after it; report `cached_prompt_tokens` when the tool tells you". `docs/architecture.md` section 8 gains a `shared_prefix` row in the request table and a short "Cache" paragraph beside the existing one (`architecture.md:754-756`): what is shared, why the order of calls matters, what Cairn records.

Changes nothing in: the prompt hash, the stored key, `calibrated_with`, `ci`. Request files from `--request` carry the new key; `--accept` ignores it (it rebuilds the request, `grade.go:1821-1861`).

### 2.3 Wall time: `judge.exec.parallel` (item 40c)

34 calls at 15 seconds is 8.5 minutes per long document, and `grade` runs documents one after another (`grade.go:545-551`). Add `judge.exec.parallel` (integer, default 1, at most 8) to `model.JudgeExec` (`internal/model/model.go:145-153`), validated in `internal/model/validate.go:445-475`, a row in `internal/model/keys.go:230-241`, `docs/reference/cairn-toml.md` regenerated. Semantics: within a document, the first request runs alone, then up to `parallel` requests run at once; results are collected and printed in contract order as today, so every golden is unchanged at `parallel = 1`. `execjudge.Judge.Grade` is already safe to call concurrently: it builds a fresh `exec.Cmd` per call and shares nothing (`exec.go:122-181`). `calibrate` uses the same pool over its cases. A flag is not added; the wrapper's rate limit is a property of the repository, so it belongs in `cairn.toml`.

Why after 40a and not before: fanning out before the first call completes defeats the cache (2.2), and the owner should see the cached-token numbers before spending on concurrency.

Changes nothing in the prompt hash, the key, `calibrated_with` or `ci`. The grading design's "must not run criteria in parallel in this increment" (`docs/research/2026-12-09-grading-design.md:220`) was a scoping choice, listed under "later" at `:465`.

### 2.4 `--dry-run` totals and `--budget` (item 40b)

`--dry-run` prints a prompt size per criterion and a call count (`grade.go:1530`, `:1537`) but no total. Add one line per run: `would send N characters in M calls; K of them are the document repeated, which a prompt cache can serve; a criterion with section sends one section instead`. `K` is, per document, the shared prefix length times (calls − 1). Characters, not tokens: Cairn has no tokenizer and names no provider; the architecture already prints characters.

`--budget <usd>`: before each call, if the `cost_usd` reported so far in this run has reached the budget, ask nothing more; the criteria left are printed `not asked (budget)` and the exit code is 1 (not graded). If a response carries no `cost_usd` while `--budget` is set, stop after it with `the judge reports no cost, so --budget cannot be kept`. The budget is per invocation and never stored. With `parallel`, the check is before each dispatch, so at most `parallel − 1` calls overshoot.

Changes nothing in hashes, keys, calibration or `ci`.

### 2.5 `section` on criteria

A section criterion sends the section's heading and body under the section template (`architecture.md:737-741`). On the long type, a 53 KB document in eight sections makes a section call about 4.7k tokens instead of 17k, the same order as a cached whole-document call, and the survey counts narrowing the evidence as an accuracy gain (`survey.md:202`). It is the one lever that needs no code. Its costs, to state in the docs line of 40b: `section` is in the item hash, so adding it asks that criterion again for every document of the type once; the stamp gains the section prompt hash (`calibrate.go:344-353`), so the type is recalibrated once; a document without the section reads not graded unless `applies_when = { section = … }` is added too (`architecture.md:749`).

### 2.6 Batch grading, opt-in (item 40d)

**What it is.** `grade --batch` asks the criteria of one document that share a scope (the whole document, or one named section) in one call, at most `maxBatch` (a constant, 10) per call. The judge answers one JSON array with one object per criterion, each `{criterion, quote, reason, verdict}`. Each object is validated by the existing rule (`validate.go:143-171`) as if it had come alone, stored under its own key, and gets its own `grade` event; the call's usage is divided evenly across the criteria stored, the remainder to the first.

**What it needs.** A third and fourth template (`batchTemplate`, `batchSectionTemplate`): the same head, markers and document, then a numbered list of criteria each with question, evidence and both anchors, the same rules, and an answer shape of one array. Each has its own prompt hash, as the section template does (`prompt.go:27-33`). A request schema `cairn.grade.batch-request/1` with `criteria: [{id, item_hash}]` in place of `criterion`, and a response schema `cairn.grade.batch-response/1` echoing `criteria`. The example wrapper gains a branch on `.schema`. `judgetest.TestJudge` (`internal/judge/judgetest/suite.go:30-37`) gains a batch clause every transport runs. `--request` and `--accept` carry batch files the same way.

**Rejection rules.** An answer that is not one array of objects rejects the whole call. An object for a criterion not asked rejects the whole call (the judge is confused). A criterion with no object, or two, is rejected on its own: nothing stored for it, the others kept, exit 2 as for any rejected call.

**How calibration records the mode.** It does not need a new field. `grade --batch` keys every verdict by the batch template's hash, and `calibrate --batch` stamps `calibrated_with` with the batch hashes (`calibration.Stamp`, `internal/calibration/calibration.go:96-98`; `stampRE` at `:150` must accept one or more hashes instead of one or two). The gate (`grade.go:606-656`) then refuses `grade --batch` on a type calibrated without it, and `grade` without `--batch` on a type calibrated with it, exactly as it refuses a prompt change. The mode therefore belongs in `calibrated_with` *as the hashes*, not as a word. Under `--batch`, `calibrate` sends anchors and `text` examples as batches of one (each is a passage written for one criterion) and groups a `path` example's labelled criteria into one call, so the agreement table compares like with like.

**What the survey says it costs.** Judges are sensitive to prompt length and complexity (`survey.md:56`, Thakur et al.), the survey's recommendation is one criterion per call with only the needed section (`survey.md:202`, medium confidence), and decision 2 of the grading design followed it. The checklist papers it cites (TICK, CheckEval, `survey.md:12`) report better agreement for yes/no checklists than for holistic scores, which supports the criteria themselves, not asking ten at once. A long answer also raises the chance of a skipped or merged criterion. There is no controlled number for "ten criteria in one call versus ten calls" on documents; `calibrate --batch` against `calibrate` on the same labelled set is the only measure the owner will have, and it is why the item is last and the mode is gated.

**Saving.** Against today: one call of about 14k (document) + 34 × 0.5-1k (criteria) ≈ 30-45k prompt tokens plus 3-4k of answer, about 1/13 of 577k. Against a cached per-call run (2.1): about 1/4. The gap batch closes after caching is real but no longer the whole bill.

### 2.7 What each option changes

| Option | Prompt hash | Stored key | `calibrated_with` | `ci` | Protocol |
|---|---|---|---|---|---|
| 40a `shared_prefix`, `cached_prompt_tokens` | unchanged (template bytes unchanged) | unchanged | unchanged | unchanged; the event gains an optional count | request gains one key; usage gains one optional key; schemas stay `/1` |
| 40b dry-run totals, `--budget` | unchanged | unchanged | unchanged | unchanged | none |
| 40c `judge.exec.parallel` | unchanged | unchanged | unchanged | unchanged | none; one `cairn.toml` key |
| `section` on a criterion (contract edit) | unchanged templates; the criterion is graded under the existing section hash | item hash changes for that criterion | gains the section hash once per type | the criterion reads not graded until regraded (warn) | none |
| 40d `--batch` | two new templates with their own hashes; existing hashes unchanged | prompt slot holds the batch hash | the batch hashes replace the per-call ones for a type calibrated with `--batch` | unchanged: `ci` reads content and item only | new request and response schemas, used only under `--batch` |
| 41b prompt tightening and cut | changes (both templates: the sentence is in `promptTail`) | new verdicts carry the new hash; old ones still read | every type recalibrated once | unchanged on read | none |
| 42 `--redo` | unchanged | unchanged shape; runs numbered upward | unchanged | new `redo` event listed; removal rule tightened | none |

### 2.8 Order

40a (S) → 40b (S) → owner runs the long type again and reads the cached-token line → 40c (M) → 41b (S, can go beside 40a) → 42 (M) → 40d (L) only if the measured bill still needs it. Items 40a, 41b and 42 touch `grade.go` in different functions and can run in parallel worktrees.

## 3. Part 2: quotes and one step out of unknown

### 3.1 The facts that frame the answers

- Today: a quote longer than 600 characters is a rejection, nothing stored, exit 2 (`validate.go:152-155`, `architecture.md:700`); a quote not found demotes a pass or fail to `unknown` and stores it with an empty quote (`validate.go:166-170`); fragments joined by an ellipsis are not found by design (`architecture.md:715`). Table pipes are kept in the quotable form (`internal/markdown/quotable.go:51-52`, test at `quotable_test.go:58`), so a row quoted "as prose" is not found.
- A prompt change does not change what `check`, `attest`, `report` or `ci` read: the reader groups by prompt and judge and takes the latest group without comparing either to the binary (`ratchet.go:821-828`, `:925-963`; `architecture.md:468`, `:735`). `grade` re-asks because reuse is keyed on the prompt hash (`grade.go:808`, `:884-911`), and the store drops the old-prompt records of the same content and item (`grade.go:1046-1055`). The calibration gate refuses each type until `calibrate` is rerun and the stamp pasted (`grade.go:606-656`). The fixture stamp must be refreshed (`internal/cli/calibrate_test.go:91-100` says so when it fails) and the goldens that print the short hash rewritten with `-update` (`testdata/golden/grade/*.txt:5`). So "every stored grade and calibration" means: one `calibrate` run per type, and one re-ask per document the next time it is graded, with the old verdict read until then. Bundling every wording change into one release is right, and it is free now: there is no release.

### 3.2 Elided quotes (question 4)

**Recommendation: tighten the prompt, do not accept, measure.** After `markdown.Quotable`, 2 of 21 demotions remained in the trial, out of 366 answers: about half a percent. Accepting elision adds a matching rule that two packages must share (`bar` may not import `judge`, `internal/bar/imports_test.go:19`; the two minimums are held equal by `internal/cli/minquote_test.go`), weakens the one mechanical check against fabricated evidence (`architecture.md:903`: "accept a judge response whose evidence is not in the document" is a must-not), and makes the stored quote harder for a reviewer to read against the document. The prompt is being changed anyway for the length and the table row, so the elision sentence costs nothing extra. If the next trial still shows elided quotes at a rate the owner minds, item 41c below is the rule to build.

The three sentences to add to the rules block (`prompt.go:67-72`), one prompt hash change for all three:

- Quote one unbroken passage, written exactly as it stands. Do not join two passages with "..." or an ellipsis; when the evidence is in two places, quote the stronger one.
- Keep the quote under 500 characters: one or two sentences is enough.
- From a table, quote one cell, or one row as it is written with its "|" separators.

**Item 41c, the exact rule if acceptance is ever wanted.** A quote whose quotable form contains an elision mark (`...`, three or more full stops, or U+2026, with any spaces around it) is read as fragments split on those marks. It is found when: there are two or three fragments; each, after `Quotable`, is at least `MinQuote` (12) characters; each is found in the text in order, non-overlapping, the search for fragment i+1 starting where fragment i ended; and the span from the first fragment's start to the last fragment's end is at most 2 × `MaxQuote` = 1200 characters of quotable text. The search tries every occurrence of the first fragment, not only the first, so a later occurrence that satisfies the span is not missed. The sum of the fragments is held to `MaxQuote` as a whole quote is. The stored form is the fragments joined by ` … ` (space, U+2026, space). On read, a stored quote is first looked for whole (so a document that itself contains "…" and a quote stored before the rule are found as today); only when not found whole is it split. A `pass` with an elided quote is a pass; the `grade` output marks it `(elided)` so a reviewer looks twice. "Within one section" is not used: `bar` is handed the whole text and knows no sections (`ratchet.go:829-831`), and the span bound does the same work. Where the function lives: `markdown.QuoteFound(quote, text string) bool` beside `Quotable`, called by `judge.Validate` and by `bar.quoted` (`bar` may import `markdown`; it already receives `markdown`'s output), with a test in `cli` asserting both call it, replacing the duplicated `MinQuote` constants with one. That is also why 41c is a separate item: it moves a constant two packages hold apart today.

### 3.3 Over-long quotes (question 5)

Cut. Reject wastes a real call and a real quote and sets exit 2 for a run that found evidence; the brief's one case was 638 characters of real text. Demote to `unknown` stores no evidence and makes the author run again for an answer the judge already gave. Cutting the quotable quote at the last word boundary at or before `MaxQuote`, *before* the found check, keeps every property: the stored quote is a substring of the text if the whole was, so it is found on every read (`ratchet.go:988-999` does a plain `Contains`); it is under the cap, so the state file stays bounded; the judge's verdict is unchanged. If the whole quote was partly invented but its first 600 characters are real, the cut stores real text and the reason still names the rest: acceptable, and printed. `Result` gains `Cut int` (the length before the cut, 0 when none) and `grade` prints `note: quote cut from 638 to 597 characters`. `CheckQuote` and its rejection message go; `MaxQuote` stays as the cut point. The prompt sentence in 3.2 keeps cuts rare. No reader changes: `bar` already accepts any length.

### 3.4 Item 42: `--redo` (question 6)

**What the owner's agent chose.** `grade --redo` replaces the stored runs of the current content for the criteria asked and writes a history event `ci` lists. That is the right shape; `--fresh` asking until a majority forms would spend an unknown number of calls and still leave the first `unknown` in the majority.

**Hole 1: the tripwire already lets a re-roll through, unlisted.** `hasEvent` covers a *removed* run by any new `grade` event naming its criterion, of any judge (`ratchet.go:602-618`, the `judge == ""` branch for removals, by design for a judge change). Removed runs are not listed; only added and changed ones are (`ratchet.go:472-478`). So today: run `grade --fresh` (a `pass` lands, a `grade` event is written), delete the `fail` run by hand, commit. `ci` sees a removed run covered by the event and lists only the `pass`. Reviewers see the deletion only by reading the state file diff. `--redo` would make this the sanctioned path unless the rule is tightened with it:

- A grade record removed or changed for the current content and item, whose prompt and judge equal those of a record added or kept for the criterion, needs a `redo` event naming the criterion. Otherwise block: `runs of <criterion> replaced with no redo event: the state file was edited by hand`. (A removal whose prompt or judge differs from every added record of the criterion is the existing judge-or-prompt change and stays covered by the `grade` event; a removal of a content that is neither current nor attested is the existing prune.)
- A redo must be followed by new runs: a `redo` event with no `grade` event for the criterion in the same change blocks too, else a redo alone could silently leave a criterion not graded.

**Hole 2: the event must say what was replaced.** Yes to the count and the verdicts. The event: `{"event":"redo","criterion":"<id>","by":…,"date":…,"judge":"<pin>","replaced":"fail, unknown","reason":"<optional>"}` with `replaced` the verdicts of the runs dropped, in run order. `ci` lists it as an `Allow` finding `grade-redone`: `<criterion>: runs replaced by <by> on <date>: fail, unknown` (and the reason when given), and checks that the number of verdicts in `replaced` equals the number of records removed for that criterion under that prompt and judge; a mismatch blocks as a hand edit. Without `replaced`, a reviewer who reads only the `ci` output sees a `pass` and never learns it replaced three fails.

**The rest of the design.**

- `--redo` is exclusive with `--fresh` (one adds, one replaces) and with `--override`; it needs `judge.exec.model` as `--fresh` does (`grade.go:572-580`), because it replaces the runs of one judge.
- Scope: the criteria of the plan, as `--criterion` and `--bar` bound it. `--dry-run` shows `redo` with the runs that would go (`redo  single-purpose   replaces 2 runs (fail, unknown), a prompt of N characters`), and the run prints `replacing N stored runs of M criteria` before the first call. The owner's agent said "the named criteria"; requiring `--criterion` is safer and is the open question below.
- Numbering: the new runs are `top + 1 … top + runs`, as `--fresh` numbers (`grade.go:867-869`), so a run number is never reused, a redo always appears in the diff as removed plus added, and a rewritten record (same key, new value) can be blocked outright: no command of Cairn rewrites a run in place.
- An override for the content decides as it does under `--fresh`: the criterion is asked, the override still wins (`grade.go:769-779`).
- A rejected call stores nothing and drops nothing: the old runs are dropped only when at least one new run is stored, in the same `state.Save`, so a failed redo cannot leave a criterion emptied.
- File transport: `--request --redo` writes the new runs' requests; `--accept --redo` drops and stores on accept with the same event. The plan is rebuilt from the flags as today.
- `--reason` is optional. The verdicts replaced are always recorded and listed, which is the control; the common case ("the quote rule changed since this `unknown` was stored") should not need prose.

Changes: `grade.go` (flag, `nextRuns`, a drop step in `recordGrades`, the event), `state/types.go` (`EventRedo`, `Event.Replaced`), `state/keys.go` (two rows; `history[].event` allowed words), `docs/reference/state.md` regenerated, `bar/ratchet.go` (`gradeChanges`, `hasEvent`, a `RuleGradeRedone` listing, the count check), `architecture.md` 5 and 8, goldens for `grade` and `ci`. Size M, not S: the `ci` tightening is the larger half.

## 4. Backlog items

In the format of `BACKLOG.md` (`:5-11`). Item 40 becomes the heading of 40a to 40d; 41b is reworded; 41c is new; 42 is reworded.

## Item 40a: the shared prefix is explicit in the request and cached tokens are recorded

- Size: S
- Status: todo
- Depends on: none
- Parallel with: 41b, 42
- Touches: `internal/judge/prompt.go` (split `promptTail` into shared and own parts; `promptTemplate` bytes unchanged; render the shared part for the field), `internal/judge/judge.go` (`Request.SharedPrefix`, `Usage.CachedPromptTokens`), `internal/judge/validate.go` (decode and bound the new count), `internal/judge/prompt_test.go` (prefix equal across criteria of one document; `prompt == shared_prefix + rest`; hash and `testdata/golden/judge/prompt.txt` unchanged), `testdata/golden/judge/request.json`, `internal/cli/grade.go` (sum and print cached tokens), `internal/state/types.go`, `internal/state/keys.go` (`history[].cached_prompt_tokens`), `docs/reference/state.md` (regenerated), `examples/judge-wrapper.sh` (the three comment lines), `docs/architecture.md` (8: request table, Cache paragraph), `CHANGELOG.md`
- Acceptance: Two criteria of one fixture document get byte-identical `shared_prefix` values, and for a section criterion the prefix ends before `Criterion:` too; `PromptHash` and `SectionPromptHash` are unchanged (the hash vectors and `testdata/handbook/.cairn/calibration/standard.toml` need no change); a response whose usage carries `cached_prompt_tokens` is accepted, a negative value or one above `prompt_tokens` is rejected naming `usage`, and the count appears on the `grade` event and in the summary line; a wrapper that ignores the key behaves as before (the existing goldens change only where the summary line prints a cached count, which the fake does not report).
- Gate: `make check`

## Item 40b: `--dry-run` totals and `--budget`

- Size: S
- Status: todo
- Depends on: 40a
- Parallel with: 40c
- Touches: `internal/cli/grade.go` (`writeDryRun` total line; `--budget` check before each dispatch; `not asked (budget)` label and exit code), `testdata/golden/grade/dry-run*.txt`, `docs/architecture.md` (8: the `--dry-run` paragraph, the flag, and one sentence recommending `section` with its two costs), `CHANGELOG.md`
- Acceptance: `--dry-run` ends with the total characters, the calls, the characters that are the document repeated, and the `section` hint; `--budget 0.01` with a helper that reports `cost_usd` per call stops before the call that would exceed it, prints the criteria not asked, writes the runs made and exits 1; a helper that reports no cost stops after its first response with the message; `--budget` with `--dry-run` is a usage error.
- Gate: `make check`

## Item 40c: `judge.exec.parallel`

- Size: M
- Status: todo
- Depends on: 40a
- Parallel with: 40b
- Touches: `internal/model/model.go`, `validate.go`, `keys.go` (the key, 1 to 8), `docs/reference/cairn-toml.md` (regenerated), `internal/cli/grade.go` (`gradeDoc`: first request alone, then a pool of `parallel`; results collected, printed in contract order), `internal/cli/calibrate.go` (the same pool over cases), `internal/cli/grade_judge_test.go` (a fake that blocks until two calls are in flight proves the fan-out and that the first call ran alone), `docs/architecture.md` (8: the Call row), `CHANGELOG.md`
- Acceptance: With `parallel = 1` every golden is unchanged; with `parallel = 4` and a fake that records concurrency, the first request of each document completes before any other starts and at most four run at once; a rejected call under the pool is reported as today and the other verdicts are stored; the exit code is as today; `parallel = 0` or `9` is a `validate` error with file and line.
- Gate: `make check`

## Item 40d: batch grading, opt-in and gated by calibration

- Size: L
- Status: todo. Do not start before the long type has been graded once with 40a and 40c and the cached-token line read; start only if that bill still needs it
- Depends on: 40a, 40c, 41b
- Parallel with: none
- Touches: `internal/judge/prompt.go` (`batchTemplate`, `batchSectionTemplate`, their hashes), `internal/judge/judge.go` (`BatchRequest`, `BatchResponse`, the two schemas), `internal/judge/validate.go` (`ValidateBatch`: one array, one object per criterion asked, each object through the single-criterion rule), `internal/judge/judgetest/suite.go` (a batch clause), `internal/judge/judgetest/fake.go`, `internal/judge/execjudge/exec.go` (send either request), `internal/cli/grade.go` (`--batch`: group by scope, `maxBatch`, divide usage, one event per criterion), `internal/cli/calibrate.go` (`--batch`: anchors and text examples as batches of one, `path` examples grouped; the stamp from the batch hashes), `internal/calibration/calibration.go` (`stampRE`: one or more hashes), `examples/judge-wrapper.sh` (a branch on `.schema`), `testdata/golden/grade/batch-*.txt`, `testdata/golden/calibrate/batch-*.txt`, `testdata/hashes.json`, `docs/architecture.md` (8), `docs/decisions.md` (a D15 recording the trade), `CHANGELOG.md`
- Acceptance: `grade --batch` on a fixture document with four criteria makes one call, stores four records under the batch prompt hash with four `grade` events whose usage sums to the call's, and prints each criterion as a per-call run does; an answer missing one criterion stores the other three and exits 2; an answer naming a criterion not asked stores nothing; `grade --batch` on a type whose `calibrated_with` holds the per-call hash is refused by the gate, and `grade` without `--batch` on a type stamped with `--batch` likewise; `calibrate --batch` prints the agreement table and a stamp of the batch hashes; `check` and `ci` read a batch verdict exactly as a per-call one.
- Gate: `make check`

## Item 41b: the prompt forbids an elided quote and states the limit, and an over-long quote is cut

- Size: S
- Status: todo
- Depends on: 41a
- Parallel with: 40a, 42
- Touches: `internal/judge/prompt.go` (three rule sentences), `internal/judge/validate.go` (cut at a word boundary at or before `MaxQuote` before the found check; `Result.Cut`; `CheckQuote` removed), `internal/judge/validate_test.go`, `internal/judge/prompt_test.go`, `testdata/golden/judge/prompt.txt`, `testdata/golden/judge/request.json`, `testdata/handbook/.cairn/calibration/standard.toml` (new stamp, as `calibrate_test.go:91-100` instructs), `testdata/golden/grade/*.txt` and `testdata/golden/calibrate/*.txt` (the short hash on line 5, by `-update`), `internal/cli/grade.go` (the `quote cut` note), `docs/architecture.md` (8: the request table row for quote length, the sentence at `:715` kept, the prompt paragraph), `CHANGELOG.md` (one entry naming the prompt change and that every type must be recalibrated)
- Acceptance: The rendered prompt holds the three sentences; a 638-character quote found in the text is stored as its first at most 600 characters ending at a word boundary, the verdict stands, and the note prints the two lengths; a quote whose first 600 characters are not in the text is demoted as any unfound quote; no response is rejected for length; a stored quote longer than 600 written by hand is still read by `bar` as today; both prompt hashes change and nothing else in the hash vectors does.
- Gate: `make check`

## Item 41c: the quote check accepts an elided quote (only if the trial after 41b still shows them)

- Size: M
- Status: todo, parked
- Depends on: 41b
- Parallel with: none
- Touches: `internal/markdown/quotable.go` (`QuoteFound`: the rule of section 3.2, and the `MinQuote` constant moves here), `internal/judge/validate.go`, `internal/bar/ratchet.go` (`quoted` calls it; `bar.MinQuote` removed), `internal/cli/minquote_test.go` (becomes a test that both call `markdown.QuoteFound`), `internal/cli/grade.go` (`(elided)` mark), `docs/architecture.md` (8: replace the sentence at `:715` with the rule)
- Acceptance: Two fragments of 12 or more characters found in order within 1200 quotable characters pass; a fragment under 12, four fragments, fragments out of order, or a span over 1200 read `unknown`; a stored quote containing a literal `…` that is found whole is found as today; `check`, `grade` and `ci` give one answer for the same state file (a test feeds the same record to `judge.Validate`'s rule and to `bar.Grades`).
- Gate: `make check`

## Item 42: `grade --redo` replaces the stored runs with an event `ci` lists and checks

- Size: M
- Status: todo
- Depends on: none
- Parallel with: 40a, 41b
- Touches: `internal/cli/grade.go` (`--redo`; exclusive with `--fresh` and `--override`; needs the pin; runs numbered from `top + 1`; the drop and the `redo` event written in the same save as the new runs; `--dry-run` label; the "replacing N runs" line), `internal/state/types.go` (`EventRedo`, `Event.Replaced`), `internal/state/keys.go` (`history[].replaced`; `redo` among the event words), `docs/reference/state.md` (regenerated), `internal/bar/ratchet.go` (`RuleGradeRedone` listing; the rule of section 3.4: a run removed or changed under the prompt and judge of an added or kept record needs a `redo` event whose `replaced` count equals the records removed; a `redo` event with no `grade` event blocks), `internal/bar/ratchet_test.go`, `internal/cli/ci_test.go`, `testdata/golden/grade/redo-*.txt`, `testdata/golden/ci/*`, `docs/architecture.md` (5: three rows; 8: the `--redo` paragraph beside `--fresh`), `CHANGELOG.md`
- Acceptance: A criterion with one stored `unknown` run graded `--redo` ends with one `pass` run numbered 2, the `unknown` gone, a `redo` event with `replaced = "unknown"` and a `grade` event; `ci` lists `runs replaced by <by> on <date>: unknown` and allows the change; the same state change with the `redo` event deleted blocks as a hand edit; a `fail` run deleted by hand beside a legitimate `--fresh` run blocks (the pre-existing gap closed); a judge pin change that drops the old judge's runs is still allowed with the `grade` event alone; a `redo` event whose `replaced` names two verdicts when one record was removed blocks; a rejected redo call leaves the old runs in place; `--redo --fresh` is a usage error.
- Gate: `make check`

## 5. Open questions for the owner

1. **Should `--redo` require `--criterion`?** Recommendation: yes. A redo of a whole document is a re-roll of everything that did not pass; naming the criteria keeps the act small and the event list readable. `--bar` alone would not be enough.
2. **Should `--redo` require `--reason`?** Recommendation: no. The replaced verdicts are recorded and listed, which is the control; the common reason ("the rule that demoted this has changed") is mechanical. Make it required later if the listing shows re-rolls without a story.
3. **`shared_prefix` as a duplicated string, or a character count?** Recommendation: the string. It doubles the request on a local pipe and nothing else; a count is wrong in some language's string unit (bytes, code points, UTF-16 units) for some document with an emoji.
4. **Keep the request schema at `cairn.grade.request/1` after adding a key?** Recommendation: yes. The example wrapper and any wrapper written against it read keys by name; a wrapper that rejected unknown keys would have broken on nothing it was told to expect. State the key as optional for wrappers in the docs.
5. **Elision: tighten and measure (recommended), or accept now with the rule of 41c?** Recommendation: tighten and measure. Half a percent after 41a, and the rule weakens the one check the architecture calls a must-not to weaken.
6. **Over-long quotes: cut (recommended), or raise `MaxQuote`?** Recommendation: cut. Raising the cap moves the one case and keeps the class; the cut keeps every stored quote real and bounded.
7. **The prompt change in 41b is one bundle: the elision sentence, the length sentence, the table-row sentence. Anything else to say to the judge while the hash moves once?** Recommendation: nothing more now; each sentence here answers a measured failure. If 40d is ever built, its templates are new hashes and do not move these.
8. **Batch: build at all?** Recommendation: not until the cached-token line from 40a on the long type is read. If the long type costs under about a dollar with caching, the accuracy risk the survey names is not worth a second protocol.

## 6. Also noticed

- `hasEvent` covers a removed run by any `grade` event for its criterion (`ratchet.go:607-617`), and removed runs are not listed (`ratchet.go:472-478`): a hand deletion beside a real `--fresh` passes `ci` unseen today. Closed by item 42's tightening; worth knowing before then.
- `decodeUsage` rejects any usage key it does not know (`validate.go:288`, `:333-335`), so a wrapper cannot report anything beyond the three counts without a rejection. 40a adds one key; a general rule ("unknown usage keys are ignored") would be the alternative, but the strictness is consistent with the rest of the protocol.
- `stampRE` allows exactly one or two hashes (`calibration.go:150`); a third template of any kind needs it loosened. Listed under 40d.
- The marker number is chosen over the criterion's fields as well as the text (`prompt.go:136`). A contract anchor that contains `<<<DOCUMENT 1>>>` would give one criterion a different prefix and defeat the cache for that call. `validate` could warn on an anchor that holds a marker shape; not worth it until it happens.
- `calibrate` sends every anchor as its own document (`calibrate.go:281-289`), so it never benefits from a prompt cache beyond repeated runs of one case. Expected; its cost is the labelled set's size, not the document's.
