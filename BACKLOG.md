# Backlog

Increment 1 of Cairn, as ordered work items. The detail behind each item (package layout, hash inputs, state format, tests) is in `docs/research/2026-12-09-go-implementation-design.md`, section 9; read it before starting an item.

## Rules

- Each item is one conventional commit, or a short series, and ends with the gate green: `make check`.
- Items run in the order of their dependencies. Items named under "Parallel with" may run at the same time in separate worktrees.
- Status is `todo`, `doing` or `done`. A finished item records its commit.
- Sizes: S under half a day, M one day, L two to three days.
- Increment 1 is complete when items 0 to 13 are merged and `cairn ci --base` blocks a regression in the fixture corpus. Items 14 and 15 may land any time after item 0.

## Seams

Seams the implementer must respect: `model`, `pack` and `contract` take an `fs.FS`; `corpus` takes a root path and a `gitx.Git`; `rule.Check` takes a document and an index and nothing else; `state` takes bytes and a root; `cli` is the only place these are assembled.

## Item 0: scaffolding and AGENTS.md

- Size: M
- Status: done (commit 43e2006)
- Depends on: none
- Parallel with: none
- Touches: `go.mod`, `cmd/cairn`, `internal/cli`, `internal/hash`, `Makefile`, `.golangci.yml`, `.github/workflows/ci.yml`, `.gitignore`, `LICENSE`, `AGENTS.md`, `CLAUDE.md`, `.agents/skills/`, `scripts/`, `testdata/handbook/`
- Acceptance: `make check` green; `go run ./cmd/cairn version` prints `(devel)` and `hash_version 1`; `make docs-check` and `make skills-check` green; `make ci` green with the tools installed.
- Gate: `make check`
- Note: `make docs-check` still reports the consumer-repository paths in `README.md` (the model file and the contracts folder). They clear when the README is reshaped, which is a separate decision.

## Item 1: `markdown` scanner and normalisation; `hash` functions and vectors

- Size: M
- Status: done
- Depends on: 0
- Parallel with: 2, 3, 4
- Touches: `internal/markdown`, `internal/hash`, `testdata/hashes.json`, `testdata/markdown/*.md` (planned)
- Acceptance: Parses header comments, H1, H2 sections with line ranges, paragraphs with word counts, inline links with section and line, `[[wikilinks]]` when enabled, tables as rows of cells, fenced blocks skipped for links. Every hash vector passes. A CRLF file and its LF twin hash equal.
- Gate: `make check`

## Item 2: `model` loader

- Size: M
- Status: done
- Depends on: 0
- Parallel with: 1, 3, 4
- Touches: `internal/model`, `testdata/handbook/.cairn/cairn.toml` (planned)
- Acceptance: Loads from an `fs.FS`; defaults when the file is absent; rejects unknown keys with file and line; validates bars order, tiers, orthogonal types, `match` keys, `must_reference` syntax including `a \| b`, lifecycle fields, `[judge.*]` tables. Error messages name the TOML key.
- Gate: `make check`

## Item 3: `gitx` interface, exec, fake, suite, `gitfs`

- Size: M
- Status: done
- Depends on: 0
- Parallel with: 1, 2, 4
- Touches: `internal/gitx`, `internal/gitx/gitxtest` (planned)
- Acceptance: Suite passes for `Exec` against a temp repository and for `Fake`. `Changed` returns `R` with old and new path. `MergeBase` on a shallow clone returns `ErrUnknownRef`. `FS(g, ref)` serves `ReadFile` and `ReadDir` over `.cairn/` (planned) at a ref.
- Gate: `make check`

## Item 4: fixture corpus documents and the `handbook` pack text

- Size: S
- Status: done
- Depends on: 0
- Parallel with: 1, 2, 3
- Touches: `testdata/handbook/**` (planned)
- Acceptance: Eleven documents as in section 8, with front matter or comment headers, id links and a revision table in each of three layouts; a `Drafts/` (planned) and a README to exclude; the pack file written as in section 1. No code.
- Gate: `make check`

## Item 5: `pack` loader, metadata sources, resolvers, suites

- Size: M
- Status: done
- Depends on: 1, 2
- Parallel with: 6, 7
- Touches: `internal/pack`, `internal/pack/packtest` (planned)
- Acceptance: Four sources and two resolvers pass their suites. The `table` source in `auto` layout reads a key-value table, a header-row table and a version-history table from the fixture. `header_comments` stops at the first non-comment line.
- Gate: `make check`

## Item 6: `contract` merge and item hashes

- Size: M
- Status: done
- Depends on: 1, 2
- Parallel with: 5, 7
- Touches: `internal/contract`, `testdata/handbook/.cairn/contracts/**` (planned)
- Acceptance: Universal → pack → tier → type merge by id; `disable`; provenance (layer, file, replaced-by, disabled-by); item hash excludes `message`, `fix`, `level`; moving an item between files leaves its hash unchanged (test); changing `bar` changes it (test). The fixture contracts match the architecture's example.
- Gate: `make check`

## Item 7: `finding` type, fingerprint, renderers

- Size: S
- Status: done
- Depends on: 1
- Parallel with: 5, 6
- Touches: `internal/finding`, `testdata/golden/render/*` (planned)
- Acceptance: Text, JSON and SARIF 2.1.0 goldens; SARIF carries `partialFingerprints.cairn/v1`; fingerprint unchanged when a blank line is inserted above the match.
- Gate: `make check`

## Item 8: `corpus` discovery, loading, type resolution, index, edges

- Size: L
- Status: done
- Depends on: 1, 2, 3, 5
- Parallel with: 9
- Touches: `internal/corpus` (planned)
- Acceptance: Include/exclude with `**`; dot-directories and ignored files never documents; `types` output for the fixture lists the matched key per document; the fallback type `document`; `--type` override; index by path, H1 and `metadata:id`; `derives` and `related` edges by section, with `derivation = true` sections counted as `derives`; ambiguous title resolution reported.
- Gate: `make check`

## Item 9: `state` types, read and write, move following

- Size: M
- Status: done
- Depends on: 1
- Parallel with: 8
- Touches: `internal/state`, `testdata/golden/state/*`
- Acceptance: Round trip of the architecture's example files byte for byte; sorted keys; one record per line; unknown key rejected with position; write by rename (test: a crash before rename leaves the old file); `Follow` by rename then by content hash; orphan with no match reported with its old path and met bar.
- Gate: `make check`

## Item 10: `rule` runner and the seven types, suite

- Size: L
- Status: done
- Depends on: 5, 6, 7, 8
- Parallel with: 11
- Touches: `internal/rule`, `internal/rule/ruletest` (planned)
- Acceptance: `header`, `section` (required, forbidden, aliases, empty, order), `pattern` (find, forbid, scope body/sections/line, max), `field` (required, pattern, format `YYYY-MM-DD`, values), `link` (`broken-link`, `hierarchy-upward`, `missing-derivation`, `ambiguous-link`, `may_reference`), `unique`, `exec` (contract, timeout, `exec-failed`). Every type passes the suite. Findings grouped by layer.
- Gate: `make check`

## Item 11: `cli check`, `types`, `brief`, `--explain`, `--format`

- Size: L
- Status: done
- Depends on: 8, 10
- Parallel with: 12
- Touches: `internal/cli/check.go`, `types.go`, `brief.go`, `testdata/golden/{check,types,brief}/*` (planned)
- Acceptance: The structure-bar worked example golden passes; `--explain` names layer and file for each item and the matched type key; `brief standard` renders about sixty lines from the merged contract; `--format json` and `sarif` match goldens; exit 1 on a failing bar, 0 on pass, 2 on usage or config error.
- Gate: `make check`

## Item 12: `bar` verdict, attest, tolerances, lower, adopt

- Size: L
- Status: done
- Depends on: 9, 10
- Parallel with: 11
- Touches: `internal/bar`, `internal/cli/attest.go`, `adopt.go`, `testdata/golden/attest/*` (planned)
- Acceptance: `attest --bar structure` refuses on findings unless `--tolerate rule=n --reason`; writes the attestation with `contract_items`; lowers counts, never raises; `--lower-to` writes a `history` entry; `adopt "Standards/**"` attests with legacy tolerances; criteria at a higher bar report `not graded` and fail the bar with the fix text.
- Gate: `make check`

## Item 13: `cli ci --base` and the ratchet

- Size: L
- Status: done
- Depends on: 3, 11, 12
- Parallel with: 14
- Touches: `internal/bar/ratchet.go`, `internal/cli/ci.go`, `testdata/golden/ci/*` (planned)
- Acceptance: Every row of the ratchet table in architecture section 5 has a test case built from the fixture and a fake git; base contracts read through `gitfs`; shallow clone exits 2 with the fetch hint; contract-change report as warnings; direct dependents of a deleted document warned; exit 1 only on `block`.
- Gate: `make check`

## Item 14: docs edits (section 10 of this design) and `docs/reference/` (planned) goldens

- Size: S
- Status: done
- Depends on: 0; the reference pages after 11
- Parallel with: anything
- Touches: `README.md`, `docs/architecture.md`, `docs/decisions.md`, `docs/reference/cairn-toml.md`, `contract.md`, `pack.md`, `state.md` (planned)
- Acceptance: Every passage in section 10 replaced; reference pages generated by a `docs` make target (planned) from the loaders' key tables and golden-tested so they cannot disagree with the binary; `make docs-check` green.
- Gate: `make check`

## Item 15: release scaffolding

- Size: S
- Status: done
- Depends on: 0
- Parallel with: anything
- Touches: `.agents/skills/release/SKILL.md`, `CHANGELOG.md`, `.github/workflows/release.yml` (planned)
- Acceptance: Section 11; the workflow is dry-run with `act` or left untested and marked so in the commit.
- Gate: `make check`

# Increment 2

The design behind items 16 to 33 is in `docs/research/2026-12-09-increment-2-design.md`; read the part an item names before starting it. The rules above apply. Order: configuration validation and reference pages (16 to 19), library shape (20, 21), examples (22 to 24), `impact` and `report` (25 to 27), follow-ups (28 to 31), then grading (32) and drift (33). Items 25 and 26 may run beside 16 to 22.

## Item 16: share the TOML line locator

- Size: M
- Status: done
- Depends on: none
- Parallel with: 17, 18, 19, 20, 21
- Touches: `internal/tomlpos` (new leaf package, imports nothing), `internal/model/locate.go`, `internal/contract/locate.go`, `internal/pack/locate.go` and their callers (planned)
- Acceptance: One locator that handles the three needs: dotted keys, `[table]` and `[[table]]` with index, and the line of the enclosing key for an inline table. The three copies are deleted. Every existing error-line test in `model`, `contract` and `pack` passes unchanged. The `model`, `contract` and `pack` packages still import nothing else from the module except `tomlpos`.
- Gate: `make check`
- Note: the three copies differed (the model one keyed by dotted path, the contract one by table and index, the pack one accepted dotted table names). `internal/tomlpos` takes the union: `Find` for a path, `At` for table, index and key. Every existing test is the proof.

## Item 17: `cairn validate`

- Size: M
- Status: done
- Depends on: none
- Parallel with: 16, 18, 19
- Touches: `internal/model/model.go` (partial model on error), `internal/cli/config.go` (stages out of `loadConfig`), `internal/cli/open.go`, `internal/cli/validate.go`, `internal/cli/cli.go` (command table), `testdata/golden/validate/*`, `docs/architecture.md` (10), `docs/decisions.md` (D12), `README.md`
- Acceptance: Stages model, packs (all of them), contracts, rules, as in the design, part D'. Text lines are `file:line: key: message`. JSON has `valid`, `problems[]`, `skipped[]`. Exit 0 valid, 2 not. The five warnings are reported and never change the exit code. `loadConfig` behaves as before (all existing goldens unchanged). The fixture validates with no problem.
- Gate: `make check`
- Note: four of the five warnings are built (`pack-unlisted`, `bar-unused`, `type-matches-nothing`, `fallback-documents`). `target-without-contract` waits for item 21, which adds `target`. Warnings carry no line yet where the key's line is not exposed by the model package.

## Item 18: key tables and `docs/reference/cairn-toml.md` (planned)

- Size: M
- Status: done
- Depends on: 17
- Parallel with: 19
- Touches: `internal/model` (exported `Keys` table), `scripts/refgen/` (new, standard library only), `Makefile` (`docs` target, wired into `make check`), `docs/reference/cairn-toml.md`, `docs/README.md` (planned)
- Acceptance: The page lists every key with type, default, allowed values, required, error text, and meaning, plus a minimal and a larger example that `validate` accepts (tested). A reflection test fails when a decoder tag is missing from the table or the table has a key the decoder lacks. A golden test fails when the committed page differs from the generated one. A model given only this page and `docs/architecture.md` section 1 can write a model file (manual spot check recorded in the commit message).
- Gate: `make check`
- Note: completes half of item 14. Item 14's status line is updated to say what remains.

## Item 19: contract, pack and state reference pages

- Size: M
- Status: done
- Depends on: 18
- Parallel with: 20
- Touches: `internal/contract`, `internal/pack`, `internal/rule` (exported `Keys` tables; the rule parameters from `internal/rule/build.go`), `internal/state` (key table for the written format), `scripts/refgen/`, `docs/reference/contract.md`, `pack.md`, `state.md` (planned)
- Acceptance: Pages contain what the design, part D'2 lists, including the parameters of each of the seven rule types and the criterion fields with the anchor guidance. The reflection test covers each decoder. Golden test as item 18. Item 14 is marked done.
- Gate: `make check`
- Note: `internal/keys` grew `TableArray` rows (`[[name]]`), a `Heading` override for a table that has one section for each value of a key (a rule's type), `Page.Sections` for prose, `Page.Lang` and `PathsTag`, which walks `json` tags and lists of structs as `name[].key`. The contract page is assembled in `internal/rule` from the `contract` and `rule` tables, because `rule` imports `contract`. The rule parameters are checked against what each builder reads, the pack and state tables against their parsers, and the state examples are what `Marshal` writes back byte for byte.

## Item 20: retired documents are skipped as check subjects

- Size: S
- Status: done
- Depends on: none
- Parallel with: 16, 17, 18, 19
- Touches: `internal/corpus/document.go` (`Retired bool`, read from `Metadata` through `model.Lifecycle`), `internal/corpus/corpus.go`, `internal/cli/check.go`, `attest.go`, `ci.go`, `testdata/handbook` (one retired example document, or a test-built one), `testdata/golden/check/retired.txt`, `docs/architecture.md` (6) (planned)
- Acceptance: A retired document is loaded and indexed, so links to it resolve. `check` and `attest` name it and say "retired, skipped" and do not run rules on it. `ci` does not ratchet it. The retired boolean uses `[lifecycle]` as `docs/architecture.md` section 6 says.
- Gate: `make check`

## Item 21: library shape: `target`, `[[require]]`, `check --library`

- Size: M
- Status: done
- Depends on: 18, 20
- Parallel with: 22
- Touches: `internal/model` (keys, validation, key table rows), `internal/library` (new), `internal/bar` (`Standing`), `internal/cli/check.go` (`--library`), `testdata/handbook/.cairn/cairn.toml`, `testdata/golden/check/library-*`, `docs/architecture.md` (1, 5, 10), `docs/vision.md` (Vocabulary), `README.md`, `docs/reference/cairn-toml.md` (regenerated) (planned)
- Acceptance: The keys and messages of part B. `check --library` exits 1 on a missing or excess required document, 0 otherwise. A retired document is not counted. No ratchet change. The reference page regenerates and the golden test passes.
- Gate: `make check`

## Item 22: examples mechanism and the security architecture example

- Size: M
- Status: done
- Depends on: 17, 21
- Parallel with: 23
- Touches: `examples/README.md`, `examples/security-architecture/**`, `internal/cli/examples_test.go`, `AGENTS.md` (Invariants, Architecture), `README.md`, `docs/README.md`, `docs/reference/cairn-toml.md` (links), `scripts/docscheck` scope if needed (through `../skills`) (planned)
- Acceptance: The test of part F passes for the example: `validate`, `check`, `check --library`, no fallback type, anchors present, at most four criteria per contract, no URL, email or host. The example meets the minimum content table. The README says how to adopt. The owner has reviewed the contracts (recorded in the pull request). `make docs-check` is green.
- Gate: `make check`
- Note: the owner's review is part of acceptance. The test cannot judge whether a criterion is good.

## Item 23: example: compliance

- Size: S
- Status: todo
- Depends on: 22
- Parallel with: 24
- Touches: `examples/compliance/**`, `examples/README.md`
- Acceptance: As the minimum content table. Passes the existing test with no change to it. README says "unreviewed by a specialist". The policy tier placement is decided with the owner (open question 4 of the design).
- Gate: `make check`
- Note: start only when a reviewer who knows the field is named.

## Item 24: example: legal

- Size: S
- Status: todo
- Depends on: 22
- Parallel with: 23
- Touches: `examples/legal/**`, `examples/README.md`
- Acceptance: As item 23.
- Gate: `make check`
- Note: parked. Do not start until someone who knows the field can review the contracts.

## Item 24a: example: engineering handbook

- Size: S
- Status: done
- Depends on: 22
- Parallel with: 23
- Touches: `examples/engineering-handbook/**` (planned), `examples/README.md` (planned)
- Acceptance: A clean example built from the same types as the test fixture, with no deliberate findings. Passes the examples test with no change to it. The fixture under `testdata/handbook` is not changed.
- Gate: `make check`

## Item 25: `cairn impact`

- Size: M
- Status: done
- Depends on: none (needs only increment 1)
- Parallel with: 17, 18, 19, 21, 22
- Touches: `internal/corpus/edge.go` or `cites.go` (`CitedBy`, `Impact`), `internal/corpus/doc.go`, `internal/cli/impact.go`, `internal/cli/cli.go`, `testdata/golden/impact/*`, `docs/architecture.md` (4, 10), `README.md` (planned)
- Acceptance: Part A. Text, Markdown and JSON goldens. `--depth 2` follows `derives` only; cycles end. Exit 0 with no citers; exit 2 for a non-document. No state is read (a test with an unreadable `.cairn/docs/` passes). (planned)
- Gate: `make check`

## Item 26: `assess` refactor and `cairn report <path>`

- Size: M
- Status: done
- Depends on: 25
- Parallel with: 21, 22
- Touches: `internal/cli/assess.go` (new), `internal/cli/check.go` (becomes a caller), `internal/report` (new), `internal/cli/report.go`, `testdata/golden/report/*`, `docs/vision.md`, `docs/architecture.md` (10, 12), `README.md` (planned)
- Acceptance: Every existing `check` and `attest` golden is byte for byte unchanged. The document report has the eight sections of part C. A test compares the findings of `report` and `check` per bar for the same document. Text, Markdown and JSON goldens. Exit 0 for any report.
- Gate: `make check`

## Item 27: `cairn report` for the library

- Size: M
- Status: done
- Depends on: 21, 26
- Parallel with: 28, 29, 30, 31
- Touches: `internal/report`, `internal/cli/report.go`, `testdata/golden/report/library*`, `docs/concept.md` (6, last paragraph), `docs/README.md` (planned)
- Acceptance: The seven sections of part C. Standing against target uses `bar.Standing`. Required documents come from `library.Check`. Suspect documents is an empty field in JSON. No score, no percentage grade. Goldens for the fixture with and without state.
- Gate: `make check`

## Item 28: `brief <document>`

- Size: S
- Status: done
- Depends on: none
- Parallel with: 27, 29, 30, 31
- Touches: `internal/cli/brief.go`, `testdata/golden/brief/*`, `docs/architecture.md` (10)
- Acceptance: `brief` accepts a type name or a document path. For a path it resolves the type with the same code `check` uses, prints a header line naming the document, its type and the match, then the type's brief. A name that is both a type and a path is refused as ambiguous. `docs/architecture.md` already says `brief <type|doc>`; it needs no edit apart from the usage line.
- Gate: `make check`

## Item 29: `attest` applies a followed move

- Size: S
- Status: done
- Depends on: none
- Parallel with: 27, 28, 30, 31
- Touches: `internal/cli/attest.go`, `internal/state` (a `Rename` write that uses `Save` only), `testdata/golden/attest/moved.*`, `docs/architecture.md` (3, "Identity")
- Acceptance: When a document has no state file and an orphan matches by git rename, then by content hash (`internal/state/follow.go`), `attest` writes the state at the new path, removes the old file, and adds a `history` event named `move` with the old path in `reason`. State is written by `state.Save` only (`AGENTS.md`, Invariants). A move with no match is left as it is and warned.
- Gate: `make check`

## Item 30: `--tolerate` that has no effect says so

- Size: S
- Status: done
- Depends on: none
- Parallel with: 27, 28, 29, 31
- Touches: `internal/bar/attest.go` (`Outcome` gains `Notes`), `internal/cli/attest.go` (`writeAttest`), `testdata/golden/attest/tolerate-noop.txt` (planned)
- Acceptance: `--tolerate rule=n` for a rule with no findings, for a count at or above the real count, or for a rule that is not tolerable prints `note: --tolerate rule=n has no effect: <reason>`. Exit code and state unchanged.
- Gate: `make check`

## Item 31: fetch hint for a `--base` such as `release/1.0`

- Size: S
- Status: done
- Depends on: none
- Parallel with: 27, 28, 29, 30
- Touches: `internal/gitx` (`Remotes` on the interface, `Exec`, `Fake`, shared suite), `internal/cli/ci.go`, `testdata/golden/ci/*`
- Acceptance: The first path segment is treated as a remote only when `git remote` lists it. Otherwise the hint fetches from `origin`. The hint for `origin/main` is unchanged. The suite passes for both `Exec` and `Fake`.
- Gate: `make check`

## Item 32: grading increment

- Status: split into items 32a to 32h below. The design is `docs/research/2026-12-09-grading-design.md`; read the section an item names before starting it.

## Item 32a: read stored grades in every command, and `grade --override`

- Size: M
- Status: done
- Depends on: 27
- Parallel with: 32b
- Touches: `internal/bar/ratchet.go` (`CurrentGrades` becomes `Grades(st, contentHash, normalized string, items)` with the key `content/item/prompt/judge/run`, the majority rule, the override's `content_hash`, and the quote recheck; `Subject.Normalized`), `internal/bar/bar.go` (the `graded` message names judge and date), `internal/cli/assess.go`, `attest.go`, `report.go`, `ci.go` (feed `Grades` and `Normalized`), `internal/cli/grade.go` (new: `--override`, `--reason`, `--by`), `internal/cli/cli.go` (command table), `internal/state/types.go` (`Override.ContentHash`, `Event.Criterion`, `EventGrade`, `EventOverride`), `internal/state/keys.go` (key rows, the example key, the event list), `docs/reference/state.md` (regenerated), `testdata/golden/grade/override-*.txt`, `testdata/golden/check/*` (byte for byte unchanged), `docs/architecture.md` (5, 8, 10), `README.md` (planned)
- Acceptance: A state file with a `pass` record under the new key makes `check --bar substance` pass that criterion and `attest --bar substance` record the bar; two records that disagree read as `unknown`; a record whose quote is not in the document reads as `unknown`; an override for another content hash is ignored; `grade --override single-purpose=pass --reason …` writes the record and the `override` event through `state.Save` and prints the `[[example]]` block; `--override x=none` removes it; `report` counts a passed criterion in the score (`internal/report/score.go`). Every existing golden is unchanged. `bar`'s import test (`internal/bar/imports_test.go`) still passes. (planned)
- Gate: `make check`

## Item 32b: the `judge` package: request, response, prompt, validation, fake

- Size: M
- Status: done
- Depends on: none
- Parallel with: 32a
- Touches: `internal/judge/judge.go` (`Request`, `Response`, `Identity`, `Verdict`, the two schema constants, the `Judge` interface), `internal/judge/prompt.go` (the template, `Render`, `PromptHash`), `internal/judge/validate.go` (the checks of section 2.2, in order, each with its message), `internal/judge/judgetest/fake.go` (`Fake` returns what it is given; `Fabricating` returns a quote not in the text), `internal/judge/judgetest/suite.go` (the conformance suite), `internal/hash/hash.go` (`PrefixPrompt`), `internal/markdown/normalize.go` (`StripComments`), `testdata/golden/judge/prompt.txt`, `testdata/golden/judge/request.json`, `docs/architecture.md` (8), `testdata/hashes.json` (a vector for the prompt hash), `AGENTS.md` (Architecture: `judge` imports `hash` and `markdown`; Testing: the fake exists) (planned)
- Acceptance: The rendered prompt for a fixture document and criterion matches the golden; the hash changes when one word of the template changes and not when the document changes; validation rejects, with a named reason, each of: wrong schema, missing or malformed identity, identity not equal to a given pin, wrong criterion or content hash, verdict outside the vocabulary, quote not found, quote over 600 characters, answer that is not one JSON object; a quote inside an HTML comment is not found; a `pass` with a missing quote becomes `unknown`, never `pass`. The package imports nothing from `internal/` but `hash` and `markdown`.
- Gate: `make check`

## Item 32c: the exec transport and `cairn grade`

- Size: L
- Status: done
- Depends on: 32a, 32b
- Parallel with: none
- Touches: `internal/judge/execjudge/exec.go` (the transport: argv, timeout, env allowlist, request on stdin, response on stdout, rejection naming stderr's first line), `internal/model/model.go`, `validate.go`, `keys.go` (`judge.exec.env`, `judge.exec.timeout`), `docs/reference/cairn-toml.md` (regenerated), `internal/cli/grade.go` (the run path: `--criterion`, `--bar`, `--dry-run`, `--show-prompt`, `--format`, the anchor-echo note, pruning, the `grade` event, then the check report), `internal/cli/cli.go`, `testdata/golden/grade/*`, `examples/README.md` (the wrapper contract and a five-line skeleton), `docs/architecture.md` (8, 10, 12), `docs/decisions.md` (D13: exec first, file second, no HTTPS), `README.md` (planned)
- Acceptance: With `[judge.exec]` pointing at the test binary's helper process (as `internal/rule/rule_test.go` does), `grade` on a fixture document stores one record per criterion under the new key, adds one `grade` event with the usage the helper reports, prints the example layout of section 3, and exits 0, 1 or 2 as the table says; a helper that answers a quote not in the document yields `unknown`; a helper that names a judge other than `judge.exec.model` stores nothing and exits 2; a second run prints `reused` for every criterion and makes no call; `--dry-run` makes no call and writes nothing; a retired or untracked document is refused; `make test` opens no socket and runs no model. (planned)
- Gate: `make check`

## Item 32d: `ci` checks stored grades mechanically

- Size: M
- Status: done
- Depends on: 32a
- Parallel with: 32b, 32c
- Touches: `internal/bar/ratchet.go` (new `grades` or `overrides` lines with no new `grade` or `override` event block; the quote recheck through `Subject.Normalized` is already in `Grades`), `internal/bar/ratchet_test.go`, `internal/cli/ci.go` (the per-criterion line in the job output), `testdata/golden/ci/*`, `docs/architecture.md` (5: two new rows in the ratchet table)
- Acceptance: A test built from the fixture and a fake git for each new row: a hand-added `pass` with no event blocks; the same with an event passes the tripwire but its invented quote reads as `unknown` and blocks on a met bar; a legitimate grade and attest in one change passes; a document that met no bar only warns. `ci` imports no judge package (a test like `internal/bar/imports_test.go` for `cli/ci.go`).
- Gate: `make check`

## Item 32e: repeat runs: `--runs`, `--fresh`, disagreement

- Size: S
- Status: done
- Depends on: 32c
- Parallel with: 32d, 32f
- Touches: `internal/cli/grade.go`, `testdata/golden/grade/runs-*.txt`, `docs/architecture.md` (8) (planned)
- Acceptance: `--runs 3` stores runs 1 to 3 and prints the majority; two of three `pass` reads `pass`; one of two reads `unknown` with `(runs: pass, fail)`; `--fresh` adds a run beside the existing ones; reuse counts the runs present against the runs asked.
- Gate: `make check`

## Item 32f: criterion `section` key

- Size: M
- Status: done
- Depends on: 32c
- Parallel with: 32d, 32e
- Touches: `internal/contract/parse.go` (`criterionKeys`), `internal/contract/load.go` or `internal/rule/build.go` (the id must name a `[[section]]`, as `scope` is checked), `internal/contract/keys.go`, `docs/reference/contract.md` (regenerated: the key row, the anchor guidance), `internal/judge/prompt.go` (the section marker), `internal/cli/grade.go` (section text, the "not present" message), `testdata/golden/grade/section-*.txt`, `examples/security-architecture/.cairn/contracts/principle.toml` (`exception-owner` names `exceptions`, after the owner agrees), `docs/architecture.md` (8) (planned)
- Acceptance: A criterion with `section` sends that section's heading and body only, and its quote is checked against that text; an unknown section id is a `validate` error with file and line; a document without the section is printed and not graded; adding `section` to a criterion changes its item hash (test).
- Gate: `make check`

## Item 32g: calibration: labelled sets, the anchor check, `cairn calibrate`

- Size: L
- Status: done
- Depends on: 32c, 32e
- Parallel with: 32f
- Touches: `internal/calibration/` (new: load `.cairn/calibration/<type>.toml`, key table, the rate rules of section 2.6), `internal/cli/calibrate.go`, `internal/cli/grade.go` (the `calibrated_with` gate, `--uncalibrated`, unlabelled overrides), `internal/cli/validate.go` (a stage for calibration files), `internal/cli/cli.go`, `docs/reference/calibration.md` (new, generated), `docs/README.md`, `testdata/golden/calibrate/*`, `testdata/handbook/.cairn/calibration/standard.toml`, `examples/security-architecture/.cairn/calibration/principle.toml` (the owner's labels), `docs/architecture.md` (8), `README.md` (planned)
- Acceptance: The anchor check grades both anchors of every criterion and fails when a fail anchor passes; a class of fewer than five prints the fraction and "too few to state a rate", five or more prints a percentage beside the fraction; a `path` example whose content changed is listed as stale and skipped; `--runs 2` fills the flips column; the last line is the `calibrated_with` value; `grade` refuses when the file's value differs and proceeds with `--uncalibrated`, recorded; `calibrate` lists overrides with no example; nothing is written; `make test` makes no model call (the helper process is the judge).
- Gate: `make check`

## Item 32h: the agent transport: `--request` and `--accept`

- Size: M
- Status: done
- Depends on: 32c
- Parallel with: 32g
- Touches: `internal/judge/judge.go` (the file forms of `Request` and `Response`), `internal/cli/grade.go` (`--request <dir>` writes one file per criterion and run; `--accept <file>...` validates and stores with `transport = "file"`), `testdata/golden/grade/request-*.json`, `docs/architecture.md` (8: the two transports in their new order), `docs/decisions.md` (D13 consequence), `README.md` (planned)
- Acceptance: `--request` writes files that validate as requests and makes no call; `--accept` on a response written by the fake stores the verdict with `transport = "file"`; a response for another content hash is refused; the stored record is byte-identical to one the exec transport would store apart from `transport`.
- Gate: `make check`

Later, not in this increment: section-scoped reuse (a section hash in the key's first slot for criteria that name a section); a second judge from another family on a criterion that flips (the survey's panel option); summing grade cost in the library report; parallel calls.

## Item 32i: tighten how stored grades are read and matched to events

- Size: S
- Status: done
- Depends on: 32c, 32d
- Parallel with: 32e
- Touches: `internal/bar/ratchet.go`, `internal/bar/ratchet_test.go`, `internal/cli/ci_test.go`, `docs/architecture.md` (5)
- Acceptance: In `ci`, a new or changed grade record needs a new `grade` event that names its criterion; an event with no criterion covers nothing. When the event and the record's key both name a judge, they must be equal. A stored `pass` whose quote is shorter than the minimum the judge package enforces reads as `unknown` in every command; `bar` keeps its import rule, and a test fails if the two minimums differ. A removed override (`--override x=none`) appears in the `ci` listing. The failure-mode row in the architecture is updated to say what is now caught and what is not.
- Gate: `make check`

## Item 32j: calibrate states only what it measured

- Size: S
- Status: done
- Depends on: 32g
- Parallel with: 32h
- Touches: `internal/cli/calibrate.go`, `internal/cli/calibrate_test.go`, `testdata/golden/calibrate/`, `docs/architecture.md` (8)
- Acceptance: A `calibrate` run limited with `--criterion` prints its counts and withholds the `calibrated_with` line, saying why. `calibrate --dry-run` lists the anchors and examples it would send, and the stale ones, makes no call and writes nothing.
- Gate: `make check`

## Item 33: drift increment (to be split when started)

- Size: L
- Status: todo
- Depends on: 32
- Parallel with: none
- Touches: `internal/drift`, `internal/cli/confirm.go`, `deviate.go`, `sweep.go`, `internal/cli/impact.go` (planned)
- Acceptance: As increment 2 of the build-order note. `impact` gains the state column. `report` fills the suspect slot.
- Gate: `make check`

## Found by the first trial on a real library (2026-12-09)

A trial graded real documents with a real model and compared the results with an older rubric. These items are what it showed the tool lacks.

## Item 34: a criterion can be answered "not applicable"

- Status: split into items 34a to 34e below. The design is `docs/research/2026-12-09-not-applicable-design.md`; read the section an item names before starting it.

## Item 34a: `applies_when` on a criterion, read as `n/a` by every command

- Size: M
- Status: done
- Depends on: none
- Parallel with: none
- Touches: `internal/contract/parse.go` (`criterionKeys` gains `applies_when`; `buildItem` checks the table shape: exactly one of `section` and `find`, `scope` only with `find`, strings only, id shape), `internal/contract/keys.go` (the rows), `internal/rule/build.go` (`checkCriterion`: section ids through `aliases`, `find` compiles, `scope` vocabulary, both anchors match `find`), `internal/rule/applies.go` (new: `Applies`; regions as the pattern rule's, comments stripped) and `applies_test.go`, `internal/hash/funcs.go` (`excludedItemKeys` gains `applies_when`, if open question 1 is decided as recommended), `internal/bar/bar.go` (`GradeNA`; `criteria` treats it as met; `Result.NotApplicable`), `internal/bar/ratchet.go` (`Grades` parameter; `Subject.NotApplicable`, `Report.NotApplicable`; `heldBelowPass`), `internal/bar/bar_test.go`, `ratchet_test.go`, `internal/cli/assess.go` (`gradesOf` evaluates and passes the map), `internal/cli/ci.go` (the three `Subject`/`Report` sites), `internal/cli/check.go` (`verdictPart`, `verdictLine`), `internal/cli/grade.go` (`call`: no requests for an `n/a` criterion; `writeCall` prints the `n/a` label and why; counts), `testdata/golden/check/*`, `testdata/golden/ci/*`, `docs/reference/contract.md` (regenerated), `docs/architecture.md` (5, 8), `docs/decisions.md` (D14) (planned)
- Acceptance: A criterion with `applies_when = { find = … }` on a document whose visible text does not match reads `n/a`: `check --bar substance` passes with `(1 not applicable)` in the verdict line, `attest` records the bar, `ci` neither blocks nor warns for it on a document that met the bar, and `grade` makes no call and stores nothing for it. The same criterion on a document that matches is `not graded` as today. A subject inside an HTML comment does not make the criterion apply; one inside a code fence does. `applies_when = { section = "x" }` reads `n/a` when the document lacks the section and the same `section = "x"` criterion without it stays `not graded`. An override of `fail` on the current content beats `n/a`; a stored grade record whose verdict is `n/a` reads `unknown`. `validate` reports, with file and line: both `section` and `find`; neither; `scope` without `find`; a non-string; a bad regex; a section id no contract defines; a `find` that an anchor does not match. Adding `applies_when` to a criterion does not change its item hash (or does, per open question 1), with a test. `bar`'s import test still passes; `rule` still imports no `state`. Every golden that did not gain an `n/a` criterion is byte for byte unchanged.
- Gate: `make check`

## Item 34b: `grade` plans, prints and counts an `n/a` criterion

- Size: S
- Status: done
- Depends on: 34a
- Parallel with: 34c, 34d, 34e
- Touches: `internal/cli/grade.go` (`--dry-run` shows `n/a`; `--request` writes no file and counts it in "not asked"; `--fresh` and `--criterion` do not ask it; the exit code ignores it; the summary line), `testdata/golden/grade/*`, `docs/architecture.md` (8: the exec table's Skip row, the file transport)
- Acceptance: `grade --dry-run` lists the criterion as `n/a` with its reason and excludes it from the call count; `grade --request` writes no file for it and names it among the criteria not asked; `grade --accept` refuses a response file for it as a criterion the run does not ask; `grade --fresh` and `grade --criterion <id>` make no call for it; the summary reads `…, 1 not applicable`; the exit code is 0 when every other criterion passes.
- Gate: `make check`

## Item 34c: report and score leave `n/a` out of the share

- Size: S
- Status: done
- Depends on: 34a
- Parallel with: 34b, 34d, 34e
- Touches: `internal/report/document.go` (`NotApplicable []Criterion`), `internal/report/score.go` (`gradeNA`; `Score.NotApplicable`), `internal/report/text.go`, `markdown.go` (`Not applicable` block; the share line), `internal/cli/report.go` (fills the list with `Status` = why), `internal/report/score_test.go`, `render_test.go`, `testdata/golden/report/*`, `docs/architecture.md` (10, if the score's fields are listed there)
- Acceptance: A document with one `n/a` criterion shows it under `Not applicable` in text, Markdown and JSON with the reason as its status, not under `Not graded`; the score's `items`, `weight`, `blocking_met` and percentage are those of the remaining items; `not_applicable` is 1; the text says "1 criterion not applicable, left out of the share"; `report_version` is unchanged.
- Gate: `make check`

## Item 34d: `grade --override <id>=n/a`

- Size: S
- Status: done
- Depends on: 34a
- Parallel with: 34b, 34c, 34e
- Touches: `internal/cli/grade.go` (`check` accepts the word; `writeOverride` prints no example for it; the fix line of `writeFix` names `n/a` among the words), `internal/bar/ratchet.go` (override vocabulary accepts `n/a`; grade-record vocabulary does not; one test pins both), `internal/state/keys.go` (`overrides.<criterion>.verdict` allowed words), `docs/reference/state.md` (regenerated), `testdata/golden/grade/override-*.txt`, `testdata/golden/ci/*`, `docs/architecture.md` (8: the override row)
- Acceptance: `grade <doc> --override x=n/a --reason …` writes the override and its event through `state.Save`, prints the record and no `[[example]]` block; `check` then reads `x` as `n/a` and the bar is met; after an edit the criterion is not graded again; `ci` lists `x: overridden n/a by …` and blocks the same override written without its event; `calibrate` does not list it as unlabelled; a grade record with `"verdict":"n/a"` still reads `unknown`.
- Gate: `make check`

## Item 34e: `calibrate` lists the cases a criterion does not apply to

- Size: S
- Status: done
- Depends on: 34a
- Parallel with: 34b, 34c, 34d
- Touches: `internal/cli/calibrate.go` (`calibrationCases` applies `rule.Applies` to a `path` example's document and the criterion's test to a `text` example's passage; a case that does not apply is listed, not sent), `internal/calibration/calibration.go` (`expect` stays `pass` or `fail`; the error for `n/a` says why), `testdata/golden/calibrate/*`, `docs/architecture.md` (8: calibration table)
- Acceptance: A `path` example whose document the criterion does not apply to is listed under "not applicable (not sent)" with the reason and makes no call; a `text` example whose passage does not match `find` likewise; `expect = "n/a"` is a `validate` error naming the two words accepted and saying the judge never gives `n/a`; the anchor check and the agreement table count only the cases sent; the `calibrated_with` line is unchanged by the key.
- Gate: `make check`

Later, not in this increment: a per-criterion `n/a` count in the library report, so a loosened pattern is visible; the `applies_when.question` test (section 7); a `code` sub-key when item 37 lands.

## Item 37: pattern rules skip fenced code unless told otherwise

- Size: S
- Status: done
- Depends on: none
- Touches: `internal/rule`, `docs/reference/contract.md` (planned)
- Acceptance: A `pattern` rule with `scope = "body"` does not match inside a fenced code block by default, as the link scanner already does; `code = true` restores it. A golden shows both.
- Gate: `make check`

## Item 39: report and check agree, and ungraded work is plain

- Size: S
- Status: done
- Depends on: none
- Touches: `internal/report`, `internal/cli/report.go`, `internal/cli/check.go` (planned)
- Acceptance: The message for an empty `may_reference` no longer reads "only no type". The library report counts retired documents as `check --library` does. `check <directory>` checks the documents under it, or says that a directory was given and how to list them. When any criterion up to the target is ungraded, the headline leads with the count of ungraded criteria and documents, and the share follows it.
- Gate: `make check`

## Item 41a: the quote check tolerates inline markup

- Size: M
- Status: done
- Depends on: none
- Touches: `internal/markdown/normalize.go`, `internal/judge/validate.go`, `internal/bar/ratchet.go`, `internal/cli/grade.go`, `docs/architecture.md` (8)
- Acceptance: A quote that differs from the source only by inline Markdown markup is found. In a trial 14 of 366 answers were real passes read as `unknown` because the source had a bold lead sentence (`**Lead.** Rest`) and the model quoted the words without the asterisks. The text a quote is searched in drops emphasis markers, code ticks and link syntax (keeping the link text), in `judge` and wherever a stored quote is checked again, and the stored quote is in that form; a test holds the readers to one rule. A stored quote written before the change is still found. The document's content hash and the prompt hash do not change.
- Gate: `make check`

## Grading cost and quotes (2026-12-09)

The design is `docs/research/2026-12-09-grading-cost-design.md`; read the section an item names before starting it. Items 40d and 41c are parked until the measurements their acceptance names exist.

## Item 40a: the shared prefix is explicit in the request and cached tokens are recorded

- Size: S
- Status: done
- Depends on: none
- Parallel with: 41b, 42
- Touches: `internal/judge/prompt.go` (split `promptTail` into shared and own parts; `promptTemplate` bytes unchanged; render the shared part for the field), `internal/judge/judge.go` (`Request.SharedPrefix`, `Usage.CachedPromptTokens`), `internal/judge/validate.go` (decode and bound the new count), `internal/judge/prompt_test.go` (prefix equal across criteria of one document; `prompt == shared_prefix + rest`; hash and `testdata/golden/judge/prompt.txt` unchanged), `testdata/golden/judge/request.json`, `internal/cli/grade.go` (sum and print cached tokens), `internal/state/types.go`, `internal/state/keys.go` (`history[].cached_prompt_tokens`), `docs/reference/state.md` (regenerated), `examples/judge-wrapper.sh` (the three comment lines), `docs/architecture.md` (8: request table, Cache paragraph), `CHANGELOG.md`
- Acceptance: Two criteria of one fixture document get byte-identical `shared_prefix` values, and for a section criterion the prefix ends before `Criterion:` too; `PromptHash` and `SectionPromptHash` are unchanged (the hash vectors and `testdata/handbook/.cairn/calibration/standard.toml` need no change); a response whose usage carries `cached_prompt_tokens` is accepted, a negative value or one above `prompt_tokens` is rejected naming `usage`, and the count appears on the `grade` event and in the summary line; a wrapper that ignores the key behaves as before (the existing goldens change only where the summary line prints a cached count, which the fake does not report).
- Gate: `make check`

## Item 40b: `--dry-run` totals and `--budget`

- Size: S
- Status: done
- Depends on: 40a
- Parallel with: 40c
- Touches: `internal/cli/grade.go` (`writeDryRun` total line; `--budget` check before each dispatch; `not asked (budget)` label and exit code), `testdata/golden/grade/dry-run*.txt`, `docs/architecture.md` (8: the `--dry-run` paragraph, the flag, and one sentence recommending `section` with its two costs), `CHANGELOG.md`
- Acceptance: `--dry-run` ends with the total characters, the calls, the characters that are the document repeated, and the `section` hint; `--budget 0.01` with a helper that reports `cost_usd` per call stops before the call that would exceed it, prints the criteria not asked, writes the runs made and exits 1; a helper that reports no cost stops after its first response with the message; `--budget` with `--dry-run` is a usage error.
- Gate: `make check`

## Item 40c: `judge.exec.parallel`

- Size: M
- Status: done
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
- Touches: `internal/judge/prompt.go` (`batchTemplate`, `batchSectionTemplate`, their hashes), `internal/judge/judge.go` (`BatchRequest`, `BatchResponse`, the two schemas), `internal/judge/validate.go` (`ValidateBatch`: one array, one object per criterion asked, each object through the single-criterion rule), `internal/judge/judgetest/suite.go` (a batch clause), `internal/judge/judgetest/fake.go`, `internal/judge/execjudge/exec.go` (send either request), `internal/cli/grade.go` (`--batch`: group by scope, `maxBatch`, divide usage, one event per criterion), `internal/cli/calibrate.go` (`--batch`: text examples as batches of one, `path` examples grouped; the stamp from the batch hashes), `internal/calibration/calibration.go` (`stampRE`: one or more hashes), `examples/judge-wrapper.sh` (a branch on `.schema`), `testdata/golden/grade/batch-*.txt`, `testdata/golden/calibrate/batch-*.txt`, `testdata/hashes.json`, `docs/architecture.md` (8), `docs/decisions.md` (a decision recording the trade), `CHANGELOG.md`
- Acceptance: `grade --batch` on a fixture document with four criteria makes one call, stores four records under the batch prompt hash with four `grade` events whose usage sums to the call's, and prints each criterion as a per-call run does; an answer missing one criterion stores the other three and exits 2; an answer naming a criterion not asked stores nothing; `grade --batch` on a type whose `calibrated_with` holds the per-call hash is refused by the gate, and `grade` without `--batch` on a type stamped with `--batch` likewise; `calibrate --batch` prints the agreement table and a stamp of the batch hashes; `check` and `ci` read a batch verdict exactly as a per-call one.
- Gate: `make check`

## Item 41b: the prompt forbids an elided quote and states the limit, and an over-long quote is cut

- Size: S
- Status: done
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
- Status: done
- Depends on: none
- Parallel with: 40a, 41b
- Touches: `internal/cli/grade.go` (`--redo`; exclusive with `--fresh` and `--override`; needs the pin; runs numbered from `top + 1`; the drop and the `redo` event written in the same save as the new runs; `--dry-run` label; the "replacing N runs" line), `internal/state/types.go` (`EventRedo`, `Event.Replaced`), `internal/state/keys.go` (`history[].replaced`; `redo` among the event words), `docs/reference/state.md` (regenerated), `internal/bar/ratchet.go` (`RuleGradeRedone` listing; the rule of section 3.4: a run removed or changed under the prompt and judge of an added or kept record needs a `redo` event whose `replaced` count equals the records removed; a `redo` event with no `grade` event blocks), `internal/bar/ratchet_test.go`, `internal/cli/ci_test.go`, `testdata/golden/grade/redo-*.txt`, `testdata/golden/ci/*`, `docs/architecture.md` (5: three rows; 8: the `--redo` paragraph beside `--fresh`), `CHANGELOG.md`
- Acceptance: A criterion with one stored `unknown` run graded `--redo` ends with one `pass` run numbered 2, the `unknown` gone, a `redo` event with `replaced = "unknown"` and a `grade` event; `ci` lists `runs replaced by <by> on <date>: unknown` and allows the change; the same state change with the `redo` event deleted blocks as a hand edit; a `fail` run deleted by hand beside a legitimate `--fresh` run blocks (the pre-existing gap closed); a judge pin change that drops the old judge's runs is still allowed with the `grade` event alone; a `redo` event whose `replaced` names two verdicts when one record was removed blocks; a rejected redo call leaves the old runs in place; `--redo --fresh` is a usage error.
- Gate: `make check`

## Calibration gate (2026-12-09)

The design is `docs/research/2026-12-09-calibration-gate-design.md`; read it before starting an item.

## Item 43: `calibrate` measures the labelled set alone and states a two-sided minimum

- Size: M
- Status: done
- Depends on: none
- Parallel with: 40d (do not start 40d first; its calibrate clause is reworded here)
- Touches: `internal/cli/calibrate.go` (remove `passAnchor`, `failAnchor`, `calCase.anchor`, the anchor loop in `calibrationCases`, `anchorFailures`, `anchor`, `writeAnchors`; the "every labelled fail was graded pass" note; the summary line with the count of criteria with no example sent; the withheld reasons in order; the coverage line before the value; exit 1 for a set below the minimum; the no-file message and no call), `internal/calibration/calibration.go` (`TwoSided`), `internal/calibration/calibration_test.go`, `internal/calibration/keys.go` (Lead, the rule on the minimum and what the value certifies), `docs/reference/calibration.md` (regenerated by `make docs`), `internal/cli/calibrate_test.go` (delete the two anchor tests and `anchorRules`; the section test gains a `text` example for `scope-owner`; the pin test asserts on examples; add the one-sided and nothing-sent tests), `internal/cli/calibrate_na_test.go` (one call, no anchor assertion), `internal/cli/grade_parallel_test.go`, `testdata/golden/calibrate/*` (regenerate; delete `anchor-failed.txt`; add `one-sided.txt` and `no-examples.txt`), `docs/architecture.md` (8, Calibration: the Anchor check row becomes a Minimum row; the Last line row; the rerun-rule paragraph; the Not applicable row's "anchors always apply … always sent" clause; `:761` the second justification of the validate rule; 10, the command table's exit codes), `docs/decisions.md` (D15), `README.md`, `CHANGELOG.md` (the `cairn calibrate` bullet amended), `BACKLOG.md` (item 40d's calibrate clause and "a D15") (planned)
- Acceptance: `calibrate standard` on the fixture makes 4 calls (no anchors), prints the agreement table as today, the summary `calibrated 4 criteria: 4 examples on 2, 2 with none, 1 stale; 4 calls, 0 rejected`, the line `2 of 4 criteria have no example; the value says nothing about them`, then the same `calibrated_with` value as before, exit 0. A set whose only sent example is labelled `pass` withholds the value with `no labelled fail was sent` and exits 1; a set with every example stale withholds with `no example was sent` and exits 1; a type with no file prints the no-file line, makes no call and exits 1; a rejected call withholds and exits 2 as today; `--criterion` withholds and exits 0 as today. A fake that answers `pass` to every example prints the "every labelled fail was graded pass" note and still prints the value. The section criterion with one `text` example is asked under the section prompt and the value names both hashes. `grade` tests are unchanged. Every `grade`, `check` and `ci` golden is byte for byte unchanged.
- Gate: `make check`

## Item 44: `calibrate --skeleton` prints an `[[example]]` block for each criterion with no example

- Size: S
- Status: todo, parked. Start after the first real type is stamped, if writing the set is where the time goes
- Depends on: 43
- Parallel with: none
- Touches: `internal/cli/calibrate.go` (a flag that prints, for each criterion asked that has no example, two blocks with `criterion`, `text = ""`, `expect` of `pass` and `fail`, `by` from the git user name and today's date, to stdout; makes no call, writes nothing; exclusive with `--dry-run` and `--runs`), `internal/cli/calibrate_test.go`, `testdata/golden/calibrate/skeleton.txt`, `docs/architecture.md` (8), `CHANGELOG.md` (planned)
- Acceptance: The blocks parse with `calibration.Parse` once `text` is filled; a criterion with an example gets no block; nothing is written; the output pasted into the file and filled makes the type two-sided.
- Gate: `make check`

## Item 45: `grade` says nothing about calibration when a type has no labelled set

- Size: S
- Status: done
- Depends on: 43
- Touches: `internal/cli/grade.go`, grade goldens, `docs/architecture.md`, `docs/decisions.md`, `CHANGELOG.md`
- Overlaps: none

Owner decision (2026-12-09): a repository that has not opted into calibration gets no warning. Calibration is opt-in by writing `.cairn/calibration/<type>.toml`.

Acceptance:

- `cairn grade` on a type with no calibration file prints no calibration warning or note, on stdout or stderr, and its exit code is unchanged.
- A type whose file exists keeps today's gate: a missing or different `calibrated_with` refuses unless `--uncalibrated`.
- `--uncalibrated` on a type with no file is accepted and changes nothing.
- The help text, the architecture section on calibration, D15 and the CHANGELOG say that calibration is opt-in and silent until a file exists.
- Goldens that held the warning change by that line only; each is listed in the report.

## Item 46: revisit the calibration process (design, owner)

- Size: design first
- Status: todo, parked until the owner takes it up
- Depends on: 45

The owner is not convinced of the process as built (2026-12-09): a labelled set of passages kept in every repository reads as overhead for a small team, and the stamp gate adds a step to every prompt or judge change. Questions to settle before any more is built on it: whether calibration stays in the tool at all; whether overrides alone should feed it (an override already prints an example block); whether the stamp gate should refuse, or only report; and what a team that changes its judge should be told to do.

## Found by the second trial on a real library (2026-12-11)

A second trial used the tool for two days to grade and fix about 30 documents. Each changed document was scored before and after by an outside quality scorer (three runs each), and a reviewer on another model read both versions blind. Blind readers preferred the newer version of 24 of 32 documents, saw no difference in 4 and preferred the older version of 4; the outside score moved from 3.73 to 3.83 out of 5. The items below are as reported, each with a note on what the code already does. None is sized or planned: the owner decides which become work. Items 47 to 49 question what a criterion measures, and belong with item 46.

## Item 47: a grade lists every instance of a failing criterion

- Size: design first
- Status: todo, not yet accepted by the owner
- Depends on: none

A grade reports one quote per failing criterion, so a long document does not converge: one stayed at 25 of 28 after five rounds, because each round the judge quoted a different passage for the same criterion. What worked in the trial was one pass that listed every instance per criterion, each marked mechanical or needing the author's decision. Suggested: a mode that asks for every instance and prints a worklist. To settle first: the answer carries one quote today (see the two-quote note under Later), and whether a worklist is a verdict that is stored or advice that is not.

## Item 48: criteria that reward formula text

- Size: design first
- Status: todo, not yet accepted by the owner
- Depends on: 46

Blind readers flagged lines written for the grader: a derivation line under every rule that only restated the rule, and a standard section pasted into documents that had nothing for it to describe. Suggested: guidance, in the documents and in `calibrate`, that a pass anchor describes what the reader gets and says what does not count; and a check for near-identical blocks across documents of one type. An example for the guidance: a criterion that every section earns its place needed an explicit allowance for a short summary at the top, since the judge otherwise fails the summary for repeating later sections.

## Item 49: compare two versions of a document blind

- Size: design first
- Status: todo, not yet accepted by the owner
- Depends on: 46

Passing every criterion did not predict a better document: documents that passed every criterion gained 0.13 on the outside score on average, and one with about 290 changed lines did not move. Suggested: a `compare` command or a calibration mode that shows a judge two versions unlabelled, so a criterion can be tested against whether readers prefer what it produces. It is a third use of a judge, after `grade` and `calibrate`, and the no-network invariant names those two.

## Item 50: after an edit, regrade only the criteria the changed sections can affect

- Size: design first
- Status: todo, not yet accepted by the owner
- Depends on: none

Fixing one finding often created another, and each check cost a full grade: a new section contradicted rules above it; a new number contradicted an existing one. This is evidence for the section-scoped reuse parked under item 32h. It helps only criteria that name a `section`; a whole-document criterion (which is what catches a contradiction) is still asked again.

## Item 51: a quote that spans list items is not found

- Size: S to M
- Status: todo, not yet accepted by the owner
- Depends on: none

The judge flattens a quote that crosses list items, the quote check fails and the verdict reads `unknown`. Seen twice on one document. Suggested: extend what item 41a did for inline markup to list markers and line breaks, or have the prompt ask for a quote within one list item (a prompt change moves the prompt hash and every calibration).

## Item 52: show what a contract change makes stale, with its cost

- Size: S, after a check
- Status: todo, not yet accepted by the owner
- Depends on: none

Rewording one criterion meant asking it again on 19 documents by hand. Check first: a verdict is keyed by the criterion's item hash, and `grade <path>... --dry-run` already prints `ask` for the changed criteria and `reuse` for the rest, so the gap may be only a library-wide total (documents, calls, expected cost) and a mention in the documents.

## Item 53: share criteria between types without copying

- Size: design first
- Status: todo, not yet accepted by the owner
- Depends on: none

A second type was made by copying a contract and changing two criteria; a later fix to the original had to be repeated by hand. Suggested: a contract that extends another and overrides named criteria. Check first: the tier layer already does this for types of one tier (shared criteria in the tier file, the type file replaces or disables by id). The gap is two types in different tiers, or a tier with other types that should not get the criteria. A change here is a file-format decision.

## Item 54: `report <path>` shows the stored quote and reason of a failed criterion

- Size: S
- Status: todo, not yet accepted by the owner
- Depends on: none

To see why a criterion failed on a graded document, the trial ran the criterion again and paid again. The report said state does not keep the quote and reason; it does (`evidence` and `reason` on every run), but no command prints them: the document report lists a pass or a fail nowhere. Print, for each failing criterion, the verdict, the quote and the reason of the runs that decided it.

Smaller points from the same trial:

- Cost. Three runs of a long document cost $1.00 to $1.50, and one document reached about $4 before it passed. Item 40b is done (`--dry-run` totals in characters, `--budget`); what is left is a predicted cost in money and the sum in the library report, both already under Later.
- New obligations. Grading pressure turned plain statements into binding requirement words and added time limits. Suggested: report how many requirement words were added since the last attested version. The words are one language's and one library's convention, so this may fall under "decided, not planned" below and belong in a repository's `pattern` rule.

## Later

Follow-ups reported by implementers during increment 2. Parked: none changes a result today. Do not start one without asking.

- The fetch hint for a base such as `release/1.0` fetches the branch but creates no ref of that name, so the same `--base` still fails afterwards. Hint `--base origin/release/1.0`, or fetch into a ref.
- `attest --lower-to` does not follow a moved state file; `ci` and `attest` each hold their own copy of the follow wiring.
- `validate` warnings carry no line number; `tomlpos` could expose the line of a `bars` or `types` entry.
- `tomlpos.At` joins quoted table-name parts without their quotes, so `["a.b"]` and `[a.b]` collide.
- `brief` treats a directory named like a type as a path and refuses the name as ambiguous.
- The "cannot be tolerated" note of `attest --tolerate` has no test, because no fixture rule reaches it.
- A criterion whose `evidence` asks for two quotes ("quote one X and one Y") makes the judge join them in `quote`; the joined text is not in the document, so the quote is dropped and a verdict the reason supports becomes `unknown`, on every run. `validate` could warn on such an evidence line, or the answer could carry more than one quote.

From the grading increment (2026-12-09), parked:

- Bind a hand override to the criterion's item hash as well as the content hash, so a reworded criterion needs a fresh answer (waits for the owner).
- Fold the criteria's item hashes into `calibrated_with`, so editing a criterion invalidates a calibration (waits for the owner).
- Have the `ci` tripwire require a grade event's date to equal its record's date.
- Name the mismatch (criterion or judge) in the `grade-unrecorded` message.
- Count a hand-written quote in `bar` with the same normalisation the judge package uses.
- Resolve symbolic links before the path checks of `grade --request` and `--accept`.
- Remove a half-written request directory when `grade --request` fails partway.
- Name the document in request file names.
- Cap the total runs `--fresh` may store.
- List unlabelled overrides in `calibrate --dry-run`.
- Test `examples/judge-wrapper.sh` on a machine that has `jq`.
- Decide whether `--uncalibrated` should pass a calibration file that does not parse.

Decided, not planned (owner, 2026-12-09): features that serve one repository's conventions stay in that repository and are not built into the tool. This covers rules that depend on another field's value (such as a status), on the clock or on git dates (staleness, a date that drifts from the last commit), on the file path or name, a metadata table in a position only one library uses, reference rules tied to one library's section names, and placeholder wording. A repository uses its pack, a `pattern` or `exec` rule, or its own CI logic around Cairn for these.

Filed after the grading cost batch (2026-12-09):

- A built-in judge through the `github.com/rfizzle/llm` library, as an option beside the exec and file transports. The library has no dependencies of its own, which removes the main objection behind D13 (no provider client in the binary). It reopens D13, so it needs a decision first: what the pin means for a built-in judge, where the key is read from, and how `ci` stays free of network calls.
- One retry of a judge call whose answer is rejected as not one JSON object. Seen on a real library: about 1 call in 150 carried a correction after the object, and the same criterion was rejected again on the next run.
- A real `report <directory>`: the library report limited to a directory.
- `check --library` and the library report word the retired count differently; one form.
- A fence inside a list item or a block quote is not read as a fence by the scanner, for links and for pattern rules.
- `make check` runs no race detector; add a race target for the packages with concurrency, or say so in AGENTS.md.
- `--budget` stops after the call that crosses the amount; stopping before it needs a predicted cost.
- `--redo` with nothing stored prints `replacing 0 stored runs of 0 criteria`; say there is nothing to replace.
- The `grade-redone` listing counts every run added for the criterion in the change, so it overcounts when one change holds two redos.
- A pin changed and changed back inside one change can recreate a run number the base held, which `ci` reads as changed in place.
