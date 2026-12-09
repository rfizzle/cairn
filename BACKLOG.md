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
- Status: todo
- Depends on: 3, 11, 12
- Parallel with: 14
- Touches: `internal/bar/ratchet.go`, `internal/cli/ci.go`, `testdata/golden/ci/*` (planned)
- Acceptance: Every row of the ratchet table in architecture section 5 has a test case built from the fixture and a fake git; base contracts read through `gitfs`; shallow clone exits 2 with the fetch hint; contract-change report as warnings; direct dependents of a deleted document warned; exit 1 only on `block`.
- Gate: `make check`

## Item 14: docs edits (section 10 of this design) and `docs/reference/` (planned) goldens

- Size: S
- Status: part one done (docs aligned with the landed packages); reference pages wait for item 11
- Depends on: 0; the reference pages after 11
- Parallel with: anything
- Touches: `README.md`, `docs/architecture.md`, `docs/decisions.md`, `docs/reference/cairn-toml.md`, `contract.md`, `pack.md`, `state.md` (planned)
- Acceptance: Every passage in section 10 replaced; reference pages generated by a `docs` make target (planned) from the loaders' key tables and golden-tested so they cannot disagree with the binary; `make docs-check` green.
- Gate: `make check`

## Item 15: release scaffolding

- Size: S
- Status: todo
- Depends on: 0
- Parallel with: anything
- Touches: `.agents/skills/release/SKILL.md`, `CHANGELOG.md`, `.github/workflows/release.yml` (planned)
- Acceptance: Section 11; the workflow is dry-run with `act` or left untested and marked so in the commit.
- Gate: `make check`
