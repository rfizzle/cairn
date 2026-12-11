# AGENTS.md

Cairn is a quality gate and drift check for a library of typed Markdown
documents. It is one Go binary, `cairn`, built from `cmd/cairn` and
`internal/`, with two small library dependencies and no runtime dependency
beyond `git`. It keeps no server, index or database. The design is in `docs/`;
start at `docs/README.md`.

## Scope and restraint

Make the smallest change that is correct, safe and verifiable, following the
local pattern. Don't refactor, rename, reformat, update dependencies, rewrite
tests or expand documentation unless the requested behaviour needs it. The
file formats (`cairn.toml`, contracts, packs, state files) and the hashes are
what other repositories commit: a change to one is a decision, never a
drive-by.

## Documentation

`project-docs` is the standard (the document set, comments, the same-commit
rule); `sound-patterns` settles style (default to what the Go stdlib does).

- Each document answers one question; `docs/README.md` is the table.
- Documents name no code symbol; code cites documents:
  `// See docs/<file>.md#<heading>`. Headings are anchors; renaming one
  means fixing its citations in the same commit.
- A change that moves a command, path, behaviour or decision updates the
  document in the same commit. `make docs-check` verifies the mechanical
  part.
- Never a story, ticket or plan id in a document, comment or test name.
  `BACKLOG.md` is the one place work items live.
- `docs/research/` is dated, never edited, never cited.

## Commands

| Task | Command |
|------|---------|
| Format | `make fmt` |
| Gate while working (gofmt, vet, tests; standard tools only) | `make check` |
| Static checks | `make fmt-check vet lint` |
| Hermetic tests | `make test` |
| Test one package | `go test ./<pkg>` |
| Build the binary | `make build` |
| Build for every platform | `make cross` |
| Docs links, paths, targets and ids | `make docs-check` |
| Regenerate `docs/reference/` after a key table changes | `make docs` |
| Shared skills match their source | `make skills-check` |
| Refresh shared skills from `../skills` | `make skills-sync` |
| Write `THIRD_PARTY_LICENSES` as a release does | `make third-party-licenses` |
| Everything CI runs | `make ci` |
| List every target | `make help` |

## Testing

- `make test` is hermetic: no network, no listener, no model call. A test
  that needs `git` builds a repository under `t.TempDir()` with `git init`.
- Fakes sit at the seams: `gitx.Fake` for git, `judgetest.Fake` for a judge,
  and the fixture corpus in `testdata/handbook/`, the only corpus the code
  knows. `judgetest.TestJudge` is the suite every judge transport runs.
- A package with two or more implementations of an interface gets one suite
  every implementation runs (the `go-conformance-suite` skill).
- Output formats are compared with golden files,
  `testdata/golden/<command>/<case>.<format>`; `go test ./... -update`
  rewrites them. The clock, the working directory and git come from
  `cli.Env`.
- Never `os.Chdir` or `t.Chdir` in a test, and never add `-count=1` to
  `make test`: every loader takes a root path or an `fs.FS`, so the suite
  stays cacheable.

## Version control

- Never `git add -A`, `git add .` or `git commit -a`. Name the paths.
- Commit on the checked-out branch, `master` included.
- Subject: `type(scope): subject`, imperative, lower case, no trailing period,
  under 72 characters; `!` after the type marks a breaking change. A subject
  that needs "and" is two commits.
- Tags and pushes are the maintainer's. Never push, never tag, never move a
  tag.

## Architecture

Package doc comments (`doc.go` or the file comment) are the detailed map.
`BACKLOG.md` says which packages exist yet.

```
cmd/cairn/        assembly: clock, streams, working directory, git, user, exit code
internal/
  hash/           sha256 helpers, canonical JSON, HashVersion, every domain prefix
  markdown/       line scanner: headers, H1, sections, links, tables
  gitx/           the Git interface, exec implementation, fake, gitfs
  tomlpos/        the TOML line locator shared by model, pack and contract
  keys/           key tables and the page generator behind docs/reference/
  model/          cairn.toml to Model: bars, tiers, types, lifecycle
  pack/           pack.toml: resolvers, metadata sources, headers, rules
  contract/       contract files merged by layer, item hashes
  corpus/         discovery, Document loading, type resolution, index
  finding/        Finding, fingerprint, text, JSON and SARIF output
  rule/           the runner and the rule types
  state/          .cairn/docs/<path>.json, atomic sorted writes
  drift/          (planned) pins, edge states, norm_hash, impact
  bar/            bar verdicts, attest, tolerances, the ratchet, standing against a target
  library/        the [[require]] check over document counts
  report/         the data, score and text, Markdown and JSON renderings of `cairn report`
  judge/          grading request and response, the prompt and its hash, validation of an answer
  judge/judgetest/  the judge fakes and the conformance suite every transport runs
  judge/execjudge/  the exec transport: runs the [judge.exec] command; imports judge only, imported by cli only
  calibration/    .cairn/calibration/<type>.toml: the labelled set, its keys, the rate rules; runs nothing
  cli/            one file per command (check, types, brief, validate, impact, report, attest, adopt, ci, grade, calibrate, version); the only assembler
testdata/handbook/  the fixture corpus (a neutral engineering handbook)
examples/         copyable setups: a configuration and sample documents, each tested; judge-wrapper.sh
scripts/          docscheck and skillscheck (vendored); refgen writes docs/reference/; changelognotes and third-party-licenses.sh serve the release
```

Dependencies point down: everything depends on `hash`, `markdown`, `gitx`,
`finding`, `tomlpos` and `keys`, which import nothing else from `internal/`,
and `judge`, which imports `hash` and `markdown` only.
`cli` is the only package that imports `bar`, `drift`, `rule`, `state` and
`judge` together.

## Invariants

- **Nothing repository-specific in `internal/`.** Tests read the handbook
  fixture under `testdata/` and the setups under `examples/`; the code knows
  neither by path.
- **Documents are read, never written**, except by `fix` on request. No
  command writes outside the state directory, `.cairn/docs/` (planned).
- **No network.** The binary opens no socket except through a judge transport
  on `grade` and `calibrate`.
- **Every hash goes through `internal/hash`** and carries a domain prefix.
  Changing an input changes `HashVersion`.
- **`rule` never imports `state`.** A rule result cannot depend on what was
  attested.
- **`cli.ci` never resolves a judge.** CI makes no model call.
- **Paths are slash-separated and root-relative** everywhere outside `os`
  calls.
- **State files are written by `state.Save` only**, sorted, one record per
  line, by rename.
- **`scripts/docscheck`, `scripts/skillscheck` and the shared skills are
  vendored.** Edit them in `../skills`, then `make skills-sync`.

## Gotchas

None yet. Add one, symptom first, when something costs an hour.
