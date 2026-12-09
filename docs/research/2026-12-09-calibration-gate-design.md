# The calibration gate without the anchor check

Repository `/Users/copierson/Projects/cairn`, branch `master` at `cdb5406`. Nothing in the repository was edited. Every `file:line` is relative to the repository root.

## 1. Decision

Drop the anchor check. `cairn calibrate <type>` measures the labelled set alone, and prints `calibrated_with` when the run covered the whole type, no call was rejected, and the set it sent was two-sided: at least one example labelled `pass` and one labelled `fail` were sent and answered. Below that the value is withheld with the reason and the exit code is 1. `grade` does not change: no file warns and grades; a file whose stamp is missing or differs refuses unless `--uncalibrated`.

What the stamp then certifies, in plain words: *someone ran `cairn calibrate <type>` with this judge under this prompt, every example of the type's labelled set that could be sent was sent and answered, the set held at least one labelled pass and one labelled fail, and that person read the agreement table and pasted the value.* It does not say the judge is accurate, and it does not say how much of the type was measured: the report says both, in the agreement table and in a count of criteria with no example, and the person who pastes the value accepts them.

Anchors stay what they are: short descriptions in the contract, in every grading prompt, in the item hash. Nothing in this design touches a hash, a stored grade, or the stamp format.

## 2. Why the anchor check cannot be repaired

The grading prompt introduces an anchor as "An example of a passage that FAILS/PASSES" (`internal/judge/prompt.go:59-63`). The authoring guidance defines it as "What a passing document visibly has, in terms a reader can find in the text" (`internal/contract/keys.go:61-62`). Those are two different things: a passage is an instance, "what a document has" is a description. Both are in use. The fixture contracts and the real library write descriptions ("The first paragraph names the one question; every section serves it.", `testdata/handbook/.cairn/contracts/universal.toml:34`). The example contracts write passages ("A service MUST NOT hold a credential that grants more access than its own operations need.", `examples/security-architecture/.cairn/contracts/principle.toml:64`).

As rubric exemplars inside a grading prompt, both work: the prompt says "The examples show the property, not the wording." As a document graded under the verdict rule, only a passage can work. A description of a contradiction holds no contradiction; a description of evidence holds no evidence; and a pass needs a quote of at least 12 characters found in a one-sentence text. The real-library table in the brief is the verdict rule applied correctly to descriptions: 57 of 88 criteria had both anchors graded `fail`, and the "pass anchor was not graded pass: the judge reads the criterion more strictly than its anchor" note (`internal/cli/calibrate.go:600`) was a wrong diagnosis printed 57 times. The fake judge in the tests answers by substring match on the text sent (`internal/cli/grade_judge_test.go:94-105`), so it graded a description as if it were an instance and hid the gap.

The check's value was two things: a smoke test of the wrapper (a wrapper that echoes `pass` fails its fail anchors) and a reading of whether the judge follows the rubric. The report already said it "does not measure accuracy on documents" (`internal/cli/calibrate.go:583`). A labelled set with one `fail` example gives the smoke test at one call, under the real prompt, on a real instance.

## 3. Options

| Option | Verdict | Why |
|---|---|---|
| (a) Drop the anchor check; the labelled set alone decides the stamp, with a two-sided minimum | **Recommended** | Uses the abstraction that exists and that a person vouches for (`by`, `date`). The minimum is two `text` examples a team writes in minutes, and it keeps the wrapper smoke test. No hash, format or prompt change. |
| (b) Keep an anchor check under a second prompt: "which verdict does this description describe?" | Rejected | Certifies that the model can read a rubric, not that it grades. Costs 2 calls per criterion per type (176 on the real library), a second template to maintain, and either a third hash in the stamp or a check the stamp does not cover. A labelled `fail` example does the same smoke test at one call under the prompt that is actually used. |
| (c) `pass_example` / `fail_example` on the criterion, graded as text | Rejected | Duplicates `[[example]] text = …` in a second file with worse properties: no `by` or `date`, and either in the item hash (editing an example would invalidate every stored grade of the criterion) or a second excluded key beside `applies_when`. A starter set can ship as a calibration file in `examples/` instead. |
| (d) Rewrite every anchor as a passage and keep the check | Rejected by the brief's constraints | Changes every contract and every item hash, and the example contracts show that passage anchors are a style choice, not the only correct one. |
| (a) with no minimum | Rejected | A file with a stamp and no example would gate `grade` open while saying nothing; it would be worse than no file, which at least warns. |
| (a) with one example per criterion | Rejected for now | 88 labels before the real library can be stamped. The report names the unmeasured criteria instead; see section 8 for what would change this. |

## 4. The gate

### `calibrate`

Cases are the examples of the set for the criteria asked, as `calibrationCases` builds them today (`internal/cli/calibrate.go:245-345`) with the anchor loop at `:289-298` removed. The report:

| Part | What it prints |
|---|---|
| Header | As today. The "no labelled set … so the anchor check runs alone" variant (`:520`) becomes: `no labelled set: <file> does not exist; write one (docs/reference/calibration.md) before this type can be calibrated`, and the run makes no call. |
| Agreement table | As today (`writeAgreement`). One line is added under it when at least one labelled `fail` was sent and every one was graded `pass`: `  every labelled fail was graded pass: check the wrapper and its model before pasting the value`. A note, not a gate; one borderline label on a set of one would otherwise block a correct judge. |
| Stale, not applicable, overrides | As today. |
| Summary | `calibrated N criteria: E examples on K, U with none, S stale[, A not applicable]; C calls, R rejected`. `U` is the criteria asked that had no example sent (stale and not-applicable examples do not count as sent). |
| Last line | `calibrated_with = "…"` when: the run covered every criterion of the type, `R == 0`, and among the examples sent at least one is labelled `pass` and one labelled `fail`. Otherwise `calibrated_with: withheld: <reason>`, the reasons being, in this order: a call was rejected; `--criterion` limited the run (as today, `:570-572`); the set has no example that was sent; the set is one-sided (`no labelled fail was sent` or `no labelled pass was sent`). When the value is printed and `U > 0`, the line before it says: `U of N criteria have no example; the value says nothing about them`. |

Exit codes: 0 when the value was printed, or withheld only because `--criterion` limited the run; 1 when it was withheld because the set is below the minimum (no file, nothing sent, one-sided); 2 for a usage or configuration error or a rejected call, as today. `--dry-run` lists the examples, the stale and not-applicable ones and the call count, with no anchors, and exits 0 as today.

The minimum is a rule of the `calibration` package beside `MinForRate` (`internal/calibration/calibration.go:44`): `TwoSided(passSent, failSent int) (ok bool, why string)`, so the cli counts and the package states. `MinForRate` stays 5; the two numbers answer different questions (can a stamp be printed; can a rate be stated).

### `grade`

Unchanged. `calibrationGate` (`internal/cli/grade.go:703-753`) already does what the brief's Q1 asks: no file, one warning and the grade proceeds (`noCalibration`, `:759-761`); a file with no stamp or another stamp, refuse with exit 2 unless `--uncalibrated`, which is recorded in each `grade` event. Since the stamp is now withheld below the minimum, a team that creates a file commits to reaching two examples before `grade` runs without `--uncalibrated`; a team that has not created one is warned and not blocked. The open question written in `noCalibration`'s comment (refuse instead of warn with no file) stays open; nothing here changes the answer.

### What the stamp does not cover, stated so nobody reads more into it

- Accuracy: the agreement table is printed and the person decides. The tool never gates on agreement.
- Coverage: `U` criteria may have no example. The count is printed beside the value.
- How the stamp was obtained: the stamp has no example count or set hash in it, so a value pasted from an earlier run, or from a run on a set since edited, is accepted by `grade`. The parked item "fold the criteria's item hashes into `calibrated_with`" (`BACKLOG.md`, "From the grading increment, parked") is the place to tighten this; a set hash would go in the same way. Not now.

## 5. Everything else that assumed anchors are graded

| Where | Today | Disposition |
|---|---|---|
| `internal/cli/calibrate.go:24-28, 289-298, 494-514, 579-613` (`passAnchor`, `failAnchor`, the anchor loop, `anchorFailures`, `anchor`, `writeAnchors`), `calCase.anchor` | The check | Removed. `calCase` loses `anchor`; `labelFail`, `labelRejected` stay (shared with `grade`, `grade.go:1676-1679`). |
| `:600` "the judge reads the criterion more strictly than its anchor" | Note under the check | Removed with it. |
| `--runs` flips | `Flipped` is counted for examples only (`:645`); `anchorFailures` read any run of a fail anchor | The flips column is unaffected. The any-run rule goes with the check. |
| `validate` requires `applies_when.find` to match both anchors (`internal/rule/build.go:295-298`); architecture `:761`, `:780` "The anchors always apply, since validate requires a find pattern to match both, and are always sent" | Justified twice: an authoring sanity check, and because calibrate sends the anchors | Keep the check: an anchor that does not hold the subject the pattern looks for is a weak anchor whether it is a description or a passage, and the guidance already says to write both anchors so they hold the subject. Drop the second justification from `docs/architecture.md:780` and the "Not applicable" row. The message at `build.go:297` stands as written. |
| `calibrate_na_test.go:137-145` "a criterion whose examples miss is still sent both anchors", `citationCalls == 3` | Test of the above | Becomes 1 call, no anchor assertion. |
| `anchorEcho` in `grade` (`grade.go:1908-1925`), the "Anchor echo" row at `docs/architecture.md:796` | A quote repeating an anchor word for word | Unaffected; it is about a document copying an anchor, not about grading one. |
| `calibrationStamp` (`calibrate.go:353-362`) adds the section prompt hash when a criterion names a section | Derived from the contract, not from anchors | Unaffected. The test `TestCalibrateSendsASectionCriterionAsItsSection` (`calibrate_test.go:270-298`) needs a `text` example for the section criterion to exercise the section prompt path, since it used the anchors for that. |
| `TestCalibrateAppliesTheQuoteRuleAndThePin` (`:248-266`) | Asserts both anchors read `unknown` | Keep the pin half; the quote half asserts on the examples instead. |
| `TestCalibrateFailsWhenAFailAnchorPasses`, `TestCalibrateReportsAPassAnchorGradedFail` (`:114-150`), golden `testdata/golden/calibrate/anchor-failed.txt` | The check | Deleted. Replaced by one test and golden for the withheld value on a one-sided set, and one for a set with nothing sent. |
| `anchorRules` (`calibrate_test.go:16-21`), used by `grade_parallel_test.go:371` too | Fake answers for the anchors | Deleted; the parallel test passes `exampleRules` alone. |
| Dry run (`:441-472`) "N anchors" | Counts | Anchors dropped from the plan and the total. |
| Item 40d (`BACKLOG.md:596-605`) "anchors and text examples as batches of one" | Planned text | Reworded to "text examples as batches of one, `path` examples grouped". |
| `internal/calibration/keys.go:12` (Lead), the generated `docs/reference/calibration.md:5` | "grades every example, and both anchors of every criterion" | Lead reworded; a rule added stating the two-sided minimum and what the value certifies; `make docs` regenerates. |
| `docs/architecture.md:777` (Anchor check row), `:782` (Last line row), `:788` (rerun rule paragraph), `:862` (command table: exit codes) | The check | Row replaced by a "Minimum" row; the last-line row and the exit codes rewritten; the paragraph gains the one sentence on what the value certifies. |
| `README.md:12` "measures the judge against both anchors of every criterion and a labelled set you write" | Status paragraph | "measures the judge against a labelled set you write". |
| `CHANGELOG.md:35` | The `cairn calibrate` bullet under Added, unreleased | Amended in place (the check was never released), and the exit-code sentence changed. No Removed section. |
| `docs/decisions.md` | D14 is the last entry and is `proposed`; item 40d plans "a D15" | A new entry, "D15: Does calibration grade the anchors?", status accepted, recording the mismatch in section 2 and the two-sided minimum. 40d's entry becomes D16 (its item text says "a D15"; change to "a decision"). |
| `docs/research/2026-12-09-grading-design.md` §2.6, §5 | Describes the check and cites it in the threat table | Research is dated and never edited (`AGENTS.md`). D15 is the record that supersedes it. |

Not affected: `internal/judge/*` (the prompt and its hashes), `internal/contract/*` (anchors required, in the hash), `internal/bar/*`, `internal/state/*`, `internal/hash/*`, every `grade` golden, the hash vectors.

## 6. Migration

| Thing | Change |
|---|---|
| Stored grades | None. Grade keys hold content, item, prompt, judge and run; calibration is not in them. |
| Item hashes | None. Anchors stay in the contract and in `hash.Item`. |
| Prompt hashes | None, unless open question 1 is taken. |
| `calibrated_with` format, `stampRE` (`calibration.go:150`) | None. |
| Existing calibration files with a stamp | Stay valid for `grade`. The fixture `testdata/handbook/.cairn/calibration/standard.toml` has two `pass` and two `fail` examples (one `pass` stale), so it is two-sided and its stamp is byte-identical. The real library never obtained a stamp, so there is nothing to migrate. A file stamped under the old gate on a set that is now below the minimum keeps gating `grade` open until its owner reruns `calibrate`; the tool cannot tell (section 4). |
| Fixtures | None to `standard.toml`. `examples/*/.cairn/` hold no calibration file. |
| Goldens | `testdata/golden/calibrate/{standard,dry-run,filtered,not-applicable,not-applicable-dry-run,runs}.txt` regenerated by `go test ./internal/cli -update` (the anchor block, the summary line and the Runs line change); `anchor-failed.txt` deleted; two added (one-sided, nothing sent). No `grade`, `check` or `ci` golden changes. |
| `hash_version` | Unchanged at 1. |

## 7. Backlog

In the format of `BACKLOG.md`. Item numbers continue from 42.

## Item 43: `calibrate` measures the labelled set alone and states a two-sided minimum

- Size: M
- Status: todo
- Depends on: none
- Parallel with: 40d (do not start 40d first; its calibrate clause is reworded here)
- Touches: `internal/cli/calibrate.go` (remove `passAnchor`, `failAnchor`, `calCase.anchor`, the anchor loop in `calibrationCases`, `anchorFailures`, `anchor`, `writeAnchors`; the "every labelled fail was graded pass" note; the summary line with the count of criteria with no example sent; the withheld reasons in order; the coverage line before the value; exit 1 for a set below the minimum; the no-file message and no call), `internal/calibration/calibration.go` (`TwoSided`), `internal/calibration/calibration_test.go`, `internal/calibration/keys.go` (Lead, the rule on the minimum and what the value certifies), `docs/reference/calibration.md` (regenerated by `make docs`), `internal/cli/calibrate_test.go` (delete the two anchor tests and `anchorRules`; the section test gains a `text` example for `scope-owner`; the pin test asserts on examples; add the one-sided and nothing-sent tests), `internal/cli/calibrate_na_test.go` (one call, no anchor assertion), `internal/cli/grade_parallel_test.go:371`, `testdata/golden/calibrate/*` (regenerate; delete `anchor-failed.txt`; add `one-sided.txt` and `no-examples.txt`), `docs/architecture.md` (8, Calibration: the Anchor check row becomes a Minimum row; the Last line row; the rerun-rule paragraph; the Not applicable row's "anchors always apply … always sent" clause; `:761` the second justification of the validate rule; 10, the command table's exit codes), `docs/decisions.md` (D15), `README.md:12`, `CHANGELOG.md` (the `cairn calibrate` bullet amended), `BACKLOG.md` (item 40d's calibrate clause and "a D15")
- Acceptance: `calibrate standard` on the fixture makes 4 calls (no anchors), prints the agreement table as today, the summary `calibrated 4 criteria: 4 examples on 2, 2 with none, 1 stale; 4 calls, 0 rejected`, the line `2 of 4 criteria have no example; the value says nothing about them`, then the same `calibrated_with` value as before, exit 0. A set whose only sent example is labelled `pass` withholds the value with `no labelled fail was sent` and exits 1; a set with every example stale withholds with `no example was sent` and exits 1; a type with no file prints the no-file line, makes no call and exits 1; a rejected call withholds and exits 2 as today; `--criterion` withholds and exits 0 as today. A fake that answers `pass` to every example prints the "every labelled fail was graded pass" note and still prints the value. The section criterion with one `text` example is asked under the section prompt and the value names both hashes. `grade` tests are unchanged. Every `grade`, `check` and `ci` golden is byte for byte unchanged.
- Gate: `make check`

## Item 44: `calibrate --skeleton` prints an `[[example]]` block for each criterion with no example

- Size: S
- Status: todo, parked. Start after the first real type is stamped, if writing the set is where the time goes
- Depends on: 43
- Parallel with: none
- Touches: `internal/cli/calibrate.go` (a flag that prints, for each criterion asked that has no example, two blocks with `criterion`, `text = ""`, `expect` of `pass` and `fail`, `by` from the git user name and today's date, to stdout; makes no call, writes nothing; exclusive with `--dry-run` and `--runs`), `internal/cli/calibrate_test.go`, `testdata/golden/calibrate/skeleton.txt`, `docs/architecture.md` (8), `CHANGELOG.md`
- Acceptance: The blocks parse with `calibration.Parse` once `text` is filled; a criterion with an example gets no block; nothing is written; the output pasted into the file and filled makes the type two-sided.
- Gate: `make check`

## 8. Open questions for the owner

1. **Make the prompt's framing of the anchors neutral, now?** The prompt says "An example of a passage that FAILS/PASSES" (`prompt.go:59-63`); the guidance says anchors describe what a document has. The real library's anchors are descriptions, so every real grade today is made under a prompt that calls a description a passage. Rewording to "A document FAILS when: … A document PASSES when: …" fits both styles and matches the guidance. It changes both prompt hashes, which re-asks every stored grade and recalibrates every type; that cost is at its lowest it will ever be, since no real type is calibrated and every real grade is already uncalibrated. **Recommendation: yes, in the same release as item 43, so the fixture stamp and the goldens move once.** It is a prompt change, so it gets its own commit and its own CHANGELOG "Behaviour change" bullet like 41b's. Make the authoring guidance (`contract/keys.go:61-62`) say explicitly that an anchor may be either a description or a passage. Size S.
2. **Two-sided per type, or one example per criterion?** Recommendation: per type now. What would change my mind: the first real stamps showing that criteria with no example never get one. Then raise the minimum to "every criterion has one example" as a new decision, with the report's count as the migration path, and item 44 to make it cheap.
3. **Exit 1 for a set below the minimum.** Today exit 1 meant a fail anchor graded pass. Recommendation: reuse 1 for "the value was withheld for the set's size"; a skill can tell "not stampable" from "ran and stamped" without parsing. Partial runs with `--criterion` keep exit 0, since the withholding was asked for.
4. **The `grade` warning with no file** (the open question already written at `grade.go:755-758`): still warn. The two-sided minimum makes creating the file the moment a type opts into the gate; refusing with no file would block a new library on day one, against D9's spirit.

## Also noticed

- `examples/security-architecture/Principles/Least-Privilege.md:13` is the `states-consequence` pass anchor word for word (already in the grading design's "Also noticed"); with passage-style anchors that echo is more likely and `anchorEcho` is the only control.
- The real-library run had 0 rejected calls over 176, but the backlog's grading-cost follow-up notes about 1 in 150 rejected for a correction after the JSON object; a type with 88 criteria and 30 examples each will see rejections, and one rejection withholds the whole stamp. A `--retry-rejected` or the filed one-retry item matters more once sets grow.
- `calibrate` with no file and no `--dry-run` today runs 2N calls and prints a stamp that gates nothing (`grade` warns on a missing file and ignores the stamp). After item 43 it makes no call.
- `stampRE` (`calibration.go:150`) accepts exactly one or two hashes; item 40d plans to widen it. Unrelated to this change but the same line.
