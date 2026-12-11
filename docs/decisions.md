# Cairn · decisions

What was decided, when, and why. Ids are permanent and never reused; a superseded decision keeps its record and changes only its status. Where nobody wrote the reason down, the record says "reason not recorded" rather than guess one.

| ID | Question | Status |
|---|---|---|
| D1 | What language is Cairn written in? | accepted |
| D2 | How does a pack add repository-specific rules? | accepted |
| D3 | Which libraries does Cairn depend on? | accepted |
| D4 | How does a judge reach Cairn, and does the `llm` library ship now? | superseded in part by D13 |
| D5 | Does Cairn use a Markdown library? | accepted |
| D6 | Which JSON encoder writes state? | accepted |
| D7 | Under which licence is Cairn released? | accepted |
| D8 | What is a document's identity, and how are moves handled? | accepted |
| D9 | Does adoption attest every existing document on day one? | accepted |
| D10 | Does a "contract moved" warning ever become a block? | accepted |
| D11 | Implementation follows package independence where the design conflicted | accepted |
| D12 | Does `model.Parse` return a partial model on error? | accepted |
| D13 | Which judge transport is built first? | accepted |
| D14 | How is a criterion not applicable? | proposed |
| D15 | Does calibration grade the anchors? | accepted |
| D16 | How are release binaries built and installed? | accepted |

## D1: What language is Cairn written in?

- Date: 2026-12-09
- Status: accepted

**Context.** The first design was a Python package with no dependencies outside the standard library. Cairn runs in CI and on an author's machine, and a consuming repository should not need an interpreter, a virtual environment or a package index to adopt it.

**Decision.** Cairn is one Go binary. Install is `go install github.com/rfizzle/cairn/cmd/cairn@latest`, and a tagged release works with no release tooling.

**Why.** A static binary has no runtime dependency beyond `git`, and `runtime/debug.ReadBuildInfo` gives a version with no build flags. The owner already maintains Go libraries with the same tooling. The alternative, Python, would have needed a distribution name (`cairn` is taken on PyPI) and an interpreter on every CI image.

**Consequences.** Building from source needs a Go toolchain. A check written in another language runs as a command, not as a plugin (D2).

## D2: How does a pack add repository-specific rules?

- Date: 2026-12-09
- Status: accepted

**Context.** Cairn's core must hold no repository-specific knowledge. The hardest case is a repository with leading comment headers or front matter, link syntaxes of its own, metadata in a table in several historical layouts, and an existing script that checks a term list.

**Decision.** A pack is one declarative TOML file: resolvers, metadata sources, header declarations and rules of the built-in types. One escape hatch, the `exec` rule type, runs a command the pack names with JSON on stdin and stdout.

**Why.** Four declarations and one short adapter cover the hard case, and nothing repository-specific compiles into the binary. Compiled-in packs would put one repository's knowledge in the core and need a release per pack change. WebAssembly would add a runtime and a toolchain for pack authors, for no case the declarations and `exec` do not already cover.

**Consequences.** A sixth metadata layout that no source kind reads needs a new source kind, which is a release. An `exec` rule fails closed: a check that cannot run is a finding at the rule's bar. A change to the script's own source does not move the rule's item hash, because Cairn cannot see it.

## D3: Which libraries does Cairn depend on?

- Date: 2026-12-09
- Status: accepted

**Context.** The dependency budget for a binary that gates other people's CI should be countable on one hand. Each candidate was checked for transitive requirements.

**Decision.** Two runtime dependencies, each with no requirements of its own: `github.com/BurntSushi/toml` for configuration, and `github.com/bmatcuk/doublestar/v4` for `**` globs. Everything else is the standard library: `flag` for the command line, `os/exec` for `git`, `encoding/json` for state and SARIF, `regexp`, `crypto/sha256`.

**Why.** The standard library has no TOML and its glob has no `**`. The TOML parser reports unknown keys and error positions. A command-line framework would bring several modules for about fifteen subcommands with few flags; a pure-Go git library has dozens of requirements and its own rename heuristics, while `git diff -M` is the rename detection the design describes.

**Consequences.** Contract authors write RE2 regular expressions, with no lookaround or backreferences, and the reference pages say so. Tests use the standard `testing` package with golden files and no assertion library.

## D4: How does a judge reach Cairn, and does the `llm` library ship now?

- Date: 2026-12-09
- Status: superseded in part by D13: the order of the transports, and the registry

**Context.** Most authors run Cairn from an agent session and have no API key. The owner's `llm` library can call several providers, but it is pre-1.0 and its Anthropic backend links dozens of packages.

**Decision.** The judge is an interface with a registry. Two transports ship: `file` (the grading request and response as files, for a fresh-context subagent) and `exec` (a command named in `cairn.toml`, JSON in and out). A third, `llm`, is designed behind the build tag `llm` and is not part of the first three increments.

**Why.** The primary path must work with no network and no key. The `exec` judge already gives a pinned model by wrapping a vendor command. Compiling a pre-1.0 module into the default build would make every release of that module a Cairn build risk, in a binary whose other dependencies total two.

**Consequences.** Revisit after calibration (the grading increment) shows whether the `exec` judge pins a model well enough. If it does not, the `llm` transport lands behind its tag. CI never resolves a judge.

## D5: Does Cairn use a Markdown library?

- Date: 2026-12-09
- Status: accepted

**Context.** Cairn needs headings, fences, HTML comments, links, tables and line numbers, and it needs text normalisation that is byte-stable across releases, because hashes of normalised text are stored in committed state.

**Decision.** Cairn has its own line scanner. The hash version pins its behaviour.

**Why.** A scanner Cairn owns changes only when Cairn changes it. A CommonMark library's paragraph rules can change under an upgrade, and the syntax tree would be normalised again anyway. The rejected option was `goldmark`: no dependencies of its own, but a hash risk on every upgrade.

**Consequences.** Cairn must keep its scanner correct for the Markdown it meets. A change to a hash input bumps the hash version.

## D6: Which JSON encoder writes state?

- Date: 2026-12-09
- Status: accepted

**Context.** State files are committed, so two branches that touch different facts about a document should change different lines. That needs sorted keys and a stable layout.

**Decision.** State is written with `encoding/json` version 1 through maps, so keys are sorted at every level, one record per line. The `encoding/json/v2` package is not used.

**Why.** Version 1 sorts map keys by default; version 2 does not unless asked, and it is new.

**Consequences.** Revisit when version 2 is stable and its output is documented as deterministic. Any change to the written layout is a hash-version question.

## D7: Under which licence is Cairn released?

- Date: 2026-12-09
- Status: accepted

**Context.** The binary is meant to be installed by other repositories and read by other people.

**Decision.** The MIT licence, the same as the owner's `llm` library.

**Why.** It is permissive and short, and it matches the owner's other modules. No other licence was weighed; reason not recorded beyond consistency.

**Consequences.** Dependencies must be compatible with MIT distribution. Both runtime dependencies are.

## D8: What is a document's identity, and how are moves handled?

- Date: 2026-12-09
- Status: accepted

**Context.** Cairn must follow a document across a rename without writing anything to the document, and without a command the author must remember.

**Decision.** A document's identity is its path from the repository root. There is no move command. The author moves the file with any tool, and Cairn follows the move by git rename detection, then by content hash. A move combined with a heavy rewrite loses the attested bar, with a warning, and costs one re-attestation.

**Why.** A path is already unique and needs no author effort. An identifier header in every document would add a line to each one and force the tool to write to documents. A publish-target document id does not exist for drafts. A git first-commit hash is slow and heuristic.

**Consequences.** A later version may let the model name a metadata field as the identity; the core treats identity as an opaque string, so that is an extension. A deleted document is never a block.

## D9: Does adoption attest every existing document on day one?

- Date: 2026-12-09
- Status: accepted

**Context.** A repository that adopts Cairn already holds documents that have met no bar. Attesting them all would turn existing debt into recorded claims no person has made.

**Decision.** No. Adoption is gradual: a document that has met no bar gets warnings only, and the consumer attests documents one at a time as it brings them into line. `adopt <patterns>` brings in a chosen set, such as one directory at a time.

**Why.** A bar means a person looked and agreed. A bulk attestation is a statement nobody made.

**Consequences.** Early reports show many warnings and few attestations, which is the truth. Tolerances, with a named person and a reason, carry accepted debt.

## D10: Does a "contract moved" warning ever become a block?

- Date: 2026-12-09
- Status: accepted

**Context.** When a contract changes, documents attested under the old one show "contract moved; re-attest". A grace period followed by a block was considered.

**Decision.** No. It stays a warning, and the scheduled sweep lists the documents.

**Why.** A time-based escalation reintroduces the age-threshold noise the design removes, and a block on a document the author did not change breaks the rule that CI blocks only on the document being changed.

**Consequences.** Re-attestation after a contract change depends on the sweep being read. Revisit if sweeps are consistently ignored.

## D11: Implementation follows package independence where the design conflicted

- Date: 2026-12-09
- Status: accepted

**Context.** The design sketch had the low-level packages call each other: hashing that normalised text itself, a contract merge that read packs, and state written through the hash package's JSON helper. The code was built with the packages independent, and the sketch and the code differ in the points below.

**Decision.** Where the sketch and package independence disagreed, the code keeps the packages independent and the architecture states what the code does:

| Point | What the code does |
|-------|--------------------|
| Hashing | The hash package imports nothing from the module. Its norm and fingerprint functions take text the caller has already normalised with the Markdown package. |
| State file shape | `history` is a top-level key, not nested under `bars`. An empty `deviation` is left out, not written as `null`. |
| Contract layers | The contract loader takes its own pack-layer values, which a pack produces. The contract package does not import the pack package. |
| Resolvers | A resolver whose pattern matches a link target but finds no document hands the target to the next resolver. The built-in relative `.md` resolver runs first, then the packs in `corpus.packs` order. |
| State writing | State files are written with HTML escaping off and sorted keys, by the state package's own writer, not through the hash package's canonical JSON. |
| Corpus rules | See the list below. |

Corpus behaviour settled in implementation:

- A file named on the command line lifts only the tracked-only rule.
- Links in navigation sections are `related` edges, and a derivation section wins where a link is in both.
- A relative link to an existing file that is not a document is neither an edge nor broken.
- `--type` applies to the named documents when any are named.
- Headings compare without regard to case or surrounding space.
- With no pack metadata source, front matter is the default.
- A `#fragment` is dropped before a link is resolved.

**Why.** The layering rule is that the lowest packages import nothing else from the module, so a lower package cannot call a higher one. The design text left the corpus cases open, and the code had to pick one. No other reason was recorded.

**Consequences.** Callers do the normalising before they hash. Reading D6 with this entry: the state writer lays the file out itself so keys stay sorted and each record stays on one line. A change to any row above is a change to a committed format or to a hash input, so it needs a new decision.

## D12: Does `model.Parse` return a partial model on error?

- Date: 2026-12-09
- Status: accepted

**Context.** `cairn validate` reports every problem it can find in one run. The packs to load are named in the model, so a model with one error would otherwise hide every pack error behind it. `Parse` threw the model away when any error was found, though it held the built part at that point.

**Decision.** `model.Load` and `model.Parse` return the part of the model that could be built next to the error. It is for diagnostics only: a command that runs on a model must still stop when the error is not nil. When the file does not parse as TOML the model is empty.

**Why.** Reading the pack folders by directory listing instead would validate a pack the model does not list. One extra return value of a function that already built the model costs nothing and changes no caller that checks the error first.

**Consequences.** The three error types stay as they are; `validate` reads them through one adapter in `cli`. A caller must never use the model when the error is not nil, except to say more about the error.

## D13: Which judge transport is built first?

- Date: 2026-12-09
- Status: accepted

**Context.** D4 named two transports, `file` for a fresh-context subagent and `exec` for a command in `cairn.toml`, behind a registry, and the architecture listed the subagent first. Grading asks one criterion per call. Repeat runs and a labelled calibration set rerun on every change are loops of ten to a hundred calls. Under the file transport an agent would have to spawn that many subagents by hand and feed each answer back.

**Decision.** `exec` is built first and the file transport second, on the same request and response. There is no built-in HTTPS client. A registry of transports is added when the second one lands, not before. `[judge.exec]` gains `env`, a list of environment variable names passed through to the command (names, never values), and `timeout`, default `120s`. A verdict stores its quote and a reason of one line. Each criterion is asked once.

**Why.** Under `exec` the tool runs the loop, bounds the time, records the usage, and one wrapper of a few lines serves authors, reviewers and calibration. A built-in client would name vendors and move credentials into the core, for nothing a wrapper does not already give.

**Consequences.** What changes from D4: the order of the transports, and the registry, which is deferred. D4's decision on the `llm` transport stands. Under every transport the judge's identity is self-reported: `exec` checks it against `judge.exec.model` and cannot prove that the command called that model. The wrapper is a repository file, reviewed like any other. The file transport landed second, as `grade --request` and `grade --accept`, and still needed no registry: it writes and reads files beside a run rather than being a judge the model file selects. It proves less than `exec`: the tool cannot tell whether a response file was written by a fresh context or by the document's author, so it applies the same mechanical checks, records `transport = "file"`, and leaves the rest to review of the state change.

## D14: How is a criterion not applicable?

- Date: 2026-12-09
- Status: proposed

**Context.** A `pass` needs a quote found in the document. A criterion whose subject is absent, such as citation form in a document that cites no framework, has nothing to quote, so the judge's `pass` reads `unknown`, and `unknown` never passes a bar. The only control was `disable` per type, which also removes the criterion from the documents that do have the subject. A criterion with `section` on an optional section could never pass either: the absent section reads as not graded.

**Decision.** A criterion may carry `applies_when`, one test the tool runs itself: `section = "<id>"`, or `find = '<pattern>'` with the pattern rule's scopes over the visible text. When the test fails the criterion reads `n/a`, which meets its bar. `n/a` is derived on every read from the contract and the document now and never stored; the judge is never offered it, and the prompt does not change. An override for the current content decides before it. Three points were built to the design's recommendations and wait for the owner: `applies_when` is not in the item hash; `find` matches the text with HTML comments removed, where the pattern rule does not; the default `scope` of a criterion that names a section is that section.

**Why.** An answer from the model would give a lenient judge a route from a hard `fail` to a free `n/a` with nothing to quote and nothing to check. A separate applicability call is sound but doubles the calls and needs a second record kind and prompt, for cases a pattern or a heading already decides. A derived `n/a` adds nothing to forge: there is no record, so the state tripwire has nothing new to miss. Leaving the key out of the item hash keeps every stored verdict of a criterion current when the key is added, since a verdict made when the criterion applied answers the same question on the same text.

**Consequences.** An author who words the subject so a `find` pattern misses it gets `n/a` for that criterion; the bounds are the contract author's reviewed pattern (a `section` test where the type allows), `check` naming every criterion that does not apply and why, and a reviewer's override. A change to the pattern is not a "contract moved" event; it can only produce a met bar or a not-graded warning, never a block. An upgrade that changes the text matched may turn an `n/a` into not graded. A test answered by the model, `applies_when.question`, is reserved for later under its own template and record.

## D15: Does calibration grade the anchors?

- Date: 2026-12-09
- Status: accepted

**Context.** `cairn calibrate` graded both anchors of every criterion as if each were a document, expected the pass anchor to pass and the fail anchor to fail, and failed the run when a fail anchor passed. The authoring guidance defines an anchor as what a passing or failing document visibly has: a description. The verdict rule needs a quote of at least 12 characters found in the text, and a description of a contradiction holds no contradiction. On a real library none of 88 criteria gave the expected pair; 57 had both anchors graded `fail`. No library whose anchors are descriptions could obtain `calibrated_with`. The fake judge of the tests answered by substring, so it graded a description as an instance and hid the gap.

**Decision.** Calibration does not grade the anchors. `cairn calibrate <type>` sends the examples of the labelled set alone, and states `calibrated_with` only when the run covered every criterion of the type, no call was rejected, and the examples sent hold at least one labelled `pass` and one labelled `fail`. Below that minimum the value is withheld with the reason and the exit is 1; a type with no labelled set makes no call and exits 1; a run limited by `--criterion` withholds the value and exits 0. The report prints the count of criteria with no example beside the value, and a note when every labelled `fail` sent was graded `pass`. The minimum is per type, not per criterion. `grade`'s gate is unchanged: no file grades; a stamp that is missing or differs refuses unless `--uncalibrated`. Owner decision of 2026-12-09: with no file `grade` no longer warns either, so calibration is opt-in by writing the file and silent until it exists. `validate` still requires an `applies_when.find` pattern to match both anchors, as an authoring check.

**Why.** A labelled `fail` gives the smoke test the anchor check gave (a wrapper that passes everything fails it) at one call, under the prompt actually used, on a real instance a person vouched for. A second prompt asking which verdict a description describes would certify that the model reads a rubric, not that it grades, at two calls per criterion and a third hash. Rewriting every anchor as a passage would change every item hash for a style choice. No minimum would let a stamp with no example open the gate while saying nothing, which is worse than no file. One example per criterion would put 88 labels before the first stamp; the report names the unmeasured criteria instead. Grading with no file stays: creating the file is the moment a type opts into the gate, and refusing would block a new library on day one, against D9.

**Consequences.** The value certifies that someone ran `calibrate` with this judge under these prompts, every example that could be sent was sent and answered, the set was two-sided, and that person read the agreement table and pasted the value. It says nothing about accuracy or coverage; the report prints both. The stamp holds no example count or set hash, so a value pasted from an earlier run, or from a run on a set since edited, is accepted; a file stamped under the anchor check on a set now below the minimum keeps opening the gate until its owner runs `calibrate` again. A team that creates a file commits to labelling a pass and a fail before `grade` runs without `--uncalibrated`. If the first real stamps show that criteria with no example never get one, the minimum can rise to one example per criterion as a new decision. No hash, stored grade or file format changes.

## D16: How are release binaries built and installed?

- Date: 2026-12-11
- Status: accepted

**Context.** D1 made `go install` the install and a tag the whole release. That needs a Go toolchain on the installing machine. The release workflow built archives with a shell loop; nothing signed the macOS binaries and no package manager knew Cairn.

**Decision.** A pushed `v*` tag runs goreleaser, configured in `.goreleaser.yml`. It builds linux, darwin and windows on amd64 and arm64, signs and notarizes the darwin binaries, publishes the archives with `checksums.txt` on the GitHub release under the tag's section of `CHANGELOG.md` as the notes, and writes a Homebrew cask to `rfizzle/homebrew-tap`. Install is `brew install --cask rfizzle/tap/cairn` or `go install` as in D1. The build passes no `-X` flag: the version still comes from the build information. The release waits for the tagged commit's CI run and stops unless it is green. Each archive carries `THIRD_PARTY_LICENSES`, the licence text of the linked modules, written at release and never committed.

**Why.** The owner's other Go tools release this way, with the same tap and the same signing identity, so there is one release shape to maintain. A cask installs a binary with no toolchain, and a notarized binary runs on macOS without a quarantine workaround.

**Consequences.** A release depends on goreleaser and on six repository secrets: a token for the tap and the five that hold the signing identity and notary credentials. Without the five the release still builds, unsigned. `/dist` is ignored by git, because an untracked file in the tree makes Go stamp the version as modified. A tag with no dated section in `CHANGELOG.md`, or on a commit CI has not passed, publishes nothing. `go install` at a tag still needs no release tooling.
