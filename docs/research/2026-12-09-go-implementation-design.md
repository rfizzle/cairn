# Cairn as a Go binary: implementation design

Date 2026-12-09. Source of truth for behaviour: `docs/architecture.md` in the Cairn repository. This design changes nothing about what Cairn does. It settles how a Go binary does it.

Facts below marked **(checked)** were verified on this machine: Go 1.27.1, git 2.55, the module cache, and the `llm` repository at v0.8.1.

Assumptions to confirm: module path `github.com/rfizzle/cairn`; MIT licence (the `llm` module is MIT).

## Decisions

| Question | Choice | Why | Rejected |
|---|---|---|---|
| Pack model | Declarative TOML packs (resolvers, metadata sources, header and rule declarations), plus one escape hatch: an `exec` rule type that runs a command the pack names, JSON in and out | Covers the hard case with four declarations and one 20-line adapter; nothing repository-specific compiles into the binary | Compiled-in packs (puts one repository's knowledge in the core and needs a release per pack change); WASM (a runtime dependency and a toolchain for pack authors, for no case the first two do not cover) |
| Config format | TOML, parsed by `github.com/BurntSushi/toml` v1.6.0 | Zero transitive dependencies (checked); reports unknown keys and error positions; criteria are prose and need comments and multi-line strings | JSON config (the settled design already rejected it); `pelletier/go-toml/v2` (equal, no reason to switch) |
| Markdown | Own line scanner in `internal/markdown` | Cairn needs headings, fences, HTML comments, links, tables and line numbers, and it needs text normalisation that is byte-stable across releases. A scanner we own is pinned by `hash_version`; a CommonMark library's paragraph rules can change under us | `goldmark` (zero deps, but an AST we would normalise anyway, and a hash risk on every upgrade) |
| Globs with `**` | `github.com/bmatcuk/doublestar/v4` v4.10.0 | Stdlib `path.Match` has no `**` (checked); zero deps; gitignore-like edge cases (`**/` matching zero directories) are easy to get wrong | Own matcher (possible later; not worth the risk now) |
| CLI | Stdlib `flag`, one `FlagSet` per subcommand in `internal/cli` | About fifteen subcommands, few flags each; cobra brings four modules (pflag, mousetrap, go-md2man, yaml v3) (checked) | cobra |
| Git | Shell out to `git` through `os/exec`, behind a `Git` interface with a fake | CI always has git; `git diff -M` is the rename detection the design describes, exactly; go-git v5 has 35 requires (checked) and its own rename heuristics | go-git |
| SARIF | Hand-written structs over `encoding/json` | SARIF 2.1.0 subset is six types; no library in the cache | `go-sarif` |
| JSON | `encoding/json` (v1) | v1 sorts map keys by default; v2 does not unless asked (checked) and is new | `encoding/json/v2` |
| Judge transports now | `file` (request.json / response.json, the fresh subagent) and `exec` (a command, JSON on stdin and stdout) behind a `Judge` interface with a registry | Most authors have an agent session and no API key; the exec judge wraps any vendor CLI with a pinned model; both are stdlib-only | Direct calls through `rfizzle/llm` as the primary transport |
| Judge through `rfizzle/llm` | Designed as a third transport, `llmjudge`, behind the build tag `llm`; not in increment 1 to 3 | Pre-1.0 module (v0.8.1, four minor releases in two months); its Anthropic backend links 45 non-stdlib packages (checked); the default `go install` must stay light | Always compiled in; never |
| Identity | Path only; the `identity(doc)` hook is dropped | Nothing in the first three increments needs it; move following covers renames | Keep the hook as a declaration |
| Testing | Stdlib `testing`, golden files under `testdata/`, conformance suites for interfaces with two or more implementations | House style (`llm` uses no assertion library) | testify |

## 1. Pack model

A pack is a directory `.cairn/packs/<name>/` with one file, `pack.toml`. `cairn.toml` lists packs in `corpus.packs`; order matters for merging. The core never loads code.

```toml
# .cairn/packs/handbook/pack.toml
[pack]
name        = "handbook"
description = "Front matter, id links and revision tables of the example handbook."

# Extra link syntax the scanner must recognise. Standard [text](target) is always on.
[links]
wikilinks = true                         # [[Target|alias]]

# Resolvers map a link target to a document. Tried in order; first match wins.
[[resolver]]
match  = '^doc:(\d+)$'                   # capture group 1 is the key
lookup = "metadata:id"                   # index: path | h1 | metadata:<field>

[[resolver]]
match     = '^([^/:]+)$'                 # a bare title, which is what a wikilink target is
lookup    = "h1"
fold_case = false

# Metadata sources supply fields for `field` rules and for [lifecycle] in cairn.toml.
# Tried in order; the first source that yields a field wins for that field.
[[metadata.source]]
kind = "front_matter"                    # key: value block before the H1; the default source

[[metadata.source]]
kind   = "header_comments"               # leading <!-- Key: value --> lines
fields = { id = "Id", owner = "Owner" }

[[metadata.source]]
kind    = "table"
heading = ["Revision history"]           # H2 aliases; the section is excluded from norm_hash
layout  = "auto"                         # key_value | header_row | auto
fields  = { version = "Version", last_updated = ["Updated", "Date"] }

[[metadata.source]]
kind   = "regex"
scope  = "first_lines:40"
fields = { version = '(?m)^\*\*Version:\*\*\s*(.+?)\s*$' }

# Header rules: what the handbook requires at the top of the file.
[[header]]
id       = "owner-header"
key      = "Owner"
required = true
bar      = "structure"
message  = "Every document names its owner."

# Ordinary rules of the built-in types, same schema as a contract.
[[rule]]
id      = "title-link-syntax"
type    = "pattern"
scope   = "body"
forbid  = '\[\['
bar     = "none"
message = "Link by document id, not by title."
fix     = "cairn fix <path> --rule title-link-syntax"

# The escape hatch.
[[rule]]
id      = "banned-terms"
type    = "exec"
command = ["scripts/check-terms.sh", "--cairn"]
timeout = "20s"
bar     = "structure"
message = "The document uses a term the handbook's term list bans."
```

### The `exec` contract

| Direction | Content |
|---|---|
| stdin | `{"schema":"cairn.exec.request/1","doc":{"path":"…","text":"…"},"rule":{"id":"…","params":{…}}}` with the rule's unknown TOML keys as `params` |
| stdout | `{"schema":"cairn.exec.response/1","findings":[{"message":"…","line":12,"section":"Overview","matched_text":"…","fix":"…"}]}` |
| exit | 0 with findings or none. Non-zero, a timeout, or stdout that does not parse is one finding `exec-failed` at the rule's bar, naming the command and the first line of stderr |

The command runs with the repository root as the working directory, no shell, the argv as written. `exec-failed` fails closed: a gate whose check cannot run must not pass. Its item hash includes `command`, so changing the script invocation moves the hash; changing the script's own source does not (Cairn cannot see it). Document that in the reference page.

### Rules merge in layers

`universal.toml` → packs in `corpus.packs` order → `tiers/<tier>.toml` → `<type>.toml`. A later layer replaces an item of the same `id`; `disable = [...]` drops one. `--explain` prints the layer and file for every item. Pack rules show under `pack: <name>` in the check output.

### Lifecycle moves to `cairn.toml`

```toml
[lifecycle]
retired = { field = "status", values = ["Deprecated", "Archived"] }   # default: field "archived", values ["true"]
version = { field = "version" }                                       # default: "version"
```

The pack supplies fields; the model says what they mean. This keeps policy out of packs.

### The hard case

A repository whose documents carry front matter or leading comment headers, link by document id and by title, and keep a revision table under "Revision history" in several layouts, and whose text is checked by an existing term-list script.

| Need | Served by | Residual |
|---|---|---|
| Header comments required, in order, with a pattern | `header_comments` metadata source + `[[header]]` rules | None |
| Links by document id | `[[resolver]]` on `^doc:(\d+)$` with `lookup = "metadata:id"`; the index is built from every document's `id` field | A document with no `id` cannot be a target by id (true today as well) |
| Links by title | `[links] wikilinks = true` and a `[[resolver]]` on a bare title with `lookup = "h1"` | Two documents with one H1 give `ambiguous-link` on the citing document; the `unique` rule on `h1` catches the cause |
| Several metadata layouts | One `table` source in `auto` layout handles key-value tables, header-row tables and revision-history tables (first data row is the latest); one `regex` source handles a bold `**Version:**` line; `front_matter` is the default source | A sixth layout that is none of these needs a new source kind, which is a Cairn release |
| Banned terms | `exec` rule; the script gains a `--cairn` mode (read JSON on stdin, print findings as JSON), about twenty lines | The consumer's CI needs the script's interpreter; a missing one is `exec-failed`, which blocks |
| Duplicate H1 across the corpus | Built-in `unique` rule type: `field = "h1"` or `metadata:<field>` | None |

What stays impossible: a resolver that needs more than a regex and an index lookup (fuzzy title matching); a rule that reads other documents' bodies (exec sees one document; only `link` and `unique` see the corpus); any identity other than the path; a judge transport other than `file` and `exec` until `llmjudge` lands.

## 2. Dependency budget

Two runtime dependencies, both with zero transitive requirements (checked in their `go.mod` files).

| Need | Choice | Stdlib gap, checked | Weight |
|---|---|---|---|
| TOML | `github.com/BurntSushi/toml` v1.6.0 | No TOML in stdlib | 1 module, 0 deps. `MetaData.Undecoded()` reports unknown keys; `ParseError.Position` gives line and column; `Primitive` lets the rule table decode by `type` |
| `**` globs | `github.com/bmatcuk/doublestar/v4` v4.10.0 | `path.Match`: `*` matches non-`/` only | 1 module, 0 deps |
| Markdown | own scanner | n/a | 0 |
| CLI | `flag` | `FlagSet` per subcommand is enough | 0 |
| Git | `os/exec` | n/a | 0 |
| SARIF, state, requests | `encoding/json` | Sorts map keys (checked) | 0 |
| Hashes | `crypto/sha256` | | 0 |
| Regex | `regexp` | RE2: no lookaround, no backreferences. Say so on the reference page for contract authors | 0 |
| Version | `runtime/debug.ReadBuildInfo` | Available (checked) | 0 |

Test dependencies: none. Lint: golangci-lint installed by CI, as in `llm`; not a module dependency.

`golang.org/x/text` is not taken: evidence quotes are compared after whitespace normalisation only, not Unicode normalisation. State that in the judge instructions ("quote the bytes as they are").

## 3. Grader and the LLM library

### What the library offers (checked at v0.8.1)

| Question | Answer |
|---|---|
| Providers | `anthropic`, `openai` (chat), `openai/responses` (Responses API, ChatGPT plan), `gemini`, `openrouter`, `compat` (any OpenAI-compatible endpoint: Ollama, vLLM, LM Studio) |
| Key resolution | `llm.SetApp(llm.App{Name: "cairn", EnvPrefix: "CAIRN"})`; each backend reads the explicit key, then `CAIRN_API_KEY`, then the vendor variable (`ANTHROPIC_API_KEY`, `OPENAI_API_KEY`), then a config key |
| Schema-bound answer | `CompletionOpts.ResponseSchema` (strict JSON Schema: closed objects, every key required), sent only when `capability.On(model).StructuredOutputs` is true; otherwise the request falls back to prose. Cairn must parse and validate the reply either way |
| Usage and price | `llm.Collect` returns `Reply.Usage` (prompt, completion, cached, created). `pricing.Snapshot().Price(model, …)` prices it from the built-in table. `pricing.Load()` starts a background download from GitHub: do not call it from Cairn |
| Weight when one backend is imported | `llm/anthropic`: 45 non-stdlib packages (the SDK, `yaml/v4`, `jsonschema`, `gjson`, `sjson`, `errgroup`, …). `llm/openai` and `llm/compat`: 3 (`go-openai`). `llm/gemini`: gRPC and protobuf. The root `llm` package alone: 0 |
| Stability | Pre-1.0, tags `v0.N.0`, v0.6 to v0.8 in two months. The owner's discipline is good (every exported name is API), but the `Message` type carries fields for an agent harness, and the module will keep moving |

### Decision

The judge is an interface with a registry, imported like a `database/sql` driver from `cmd/cairn`. Two transports ship now. The file transport is not a `Judge`; it is the request and response serialisation itself, used by `grade --request` and `grade --accept`.

| Transport | Package | When | In the default build |
|---|---|---|---|
| `file` (primary) | `internal/judge` (request and response types, validation) | Authoring skill spawns a fresh-context subagent that reads `request.json` and writes `response.json` | yes |
| `exec` | `internal/judge/execjudge` | `grade --judge exec`; `[judge.exec] command = [...]` in `cairn.toml`; a vendor CLI with a pinned model, or a script. Reviewers, batch grading, calibration | yes |
| `llm` | `internal/judge/llmjudge` (planned) | `grade --judge llm`; `[judge.llm] provider = "anthropic" model = "…"`. Imports `rfizzle/llm` and the backends named in the tagged file | only with `go build -tags llm` |

Why not `llm` as primary: the owner states most authors run from an agent session with no API key, so the primary path must work with no network and no key. Why not `llm` compiled in by default: the Anthropic backend alone is 45 packages in a binary whose other dependencies total two, and a pre-1.0 module in the default build makes every `llm` release a Cairn build risk. The exec judge already gives "pinned model, isolated settings" by wrapping a CLI, and a 30-line Go program outside Cairn can use `rfizzle/llm` and speak the exec contract if the owner wants his library in the loop before `llmjudge` exists.

What would change this: calibration in increment 3 showing that the exec judge is too slow or too hard to pin (a CLI that will not fix its model version). Then `llmjudge` lands in increment 4 behind the build tag, `compat` or `openai` first (3 packages), `anthropic` when the owner accepts the weight for the tagged build.

### Go types

```go
package judge

const RequestSchema = "cairn.grade.request/1"
const ResponseSchema = "cairn.grade.response/1"

type Request struct {
    Schema       string      `json:"schema"`
    Doc          DocRef      `json:"doc"`
    Type         string      `json:"type"`
    Criteria     []Criterion `json:"criteria"`
    DocumentText string      `json:"document_text"`
    Context      []Context   `json:"context,omitempty"`
    Instructions string      `json:"instructions"`
}

type DocRef struct {
    Path        string `json:"path"`
    ContentHash string `json:"content_hash"`
}

type Criterion struct {
    ID         string `json:"id"`
    ItemHash   string `json:"item_hash"`
    Question   string `json:"question"`
    Evidence   string `json:"evidence"`
    PassAnchor string `json:"pass_anchor"`
    FailAnchor string `json:"fail_anchor"`
}

// Context is the only text from outside the document a judge sees: an
// upstream's changed passages or an authority statement, for one criterion.
type Context struct {
    Criterion string `json:"criterion"`
    Kind      string `json:"kind"` // "upstream-change" | "authority"
    Label     string `json:"label"`
    Text      string `json:"text"`
}

type Response struct {
    Schema   string             `json:"schema"`
    Judge    Identity           `json:"judge"`
    Verdicts map[string]Verdict `json:"verdicts"`
    Usage    *Usage             `json:"usage,omitempty"`
}

type Identity struct {
    Name      string `json:"name"`      // "claude-opus-5", "gpt-x"
    Version   string `json:"version"`   // model version or date; never empty
    Transport string `json:"transport"` // "file" | "exec" | "llm"
}

type Verdict struct {
    Verdict  string `json:"verdict"` // "pass" | "fail" | "unknown"
    Evidence string `json:"evidence"`
    Note     string `json:"note,omitempty"`
}

type Usage struct {
    PromptTokens     int    `json:"prompt_tokens"`
    CompletionTokens int    `json:"completion_tokens"`
    CostUSD          string `json:"cost_usd,omitempty"` // decimal string, 6 places; "" when unknown
}

// Judge is a synchronous transport. The file transport does not implement
// it; it serialises Request and Response through the two grade flags.
type Judge interface {
    Name() string
    Grade(ctx context.Context, req Request) (Response, error)
}

type Factory func(cfg map[string]any) (Judge, error)

func Register(name string, f Factory)
func Resolve(name string, cfg map[string]any) (Judge, error)

// Validate is the one gate every response passes, whatever the transport.
func Validate(req Request, resp Response) error
```

### Validation, in order

1. `resp.Schema == ResponseSchema`.
2. `Judge.Name`, `Judge.Version`, `Judge.Transport` non-empty; transport is a registered name or `file`.
3. Every `req.Criteria[i].ID` has a verdict; no verdict for an unknown criterion.
4. `Verdict` is in the vocabulary.
5. For `pass` and `fail`, `Evidence` is non-empty and `normWS(Evidence)` is a substring of `normWS(req.DocumentText)`, where `normWS` collapses every run of `unicode.IsSpace` to one space and trims. For `unknown`, evidence may be empty; if present it is checked the same way.
6. The `Context` for a criterion is also a legal source of evidence only when the criterion is `upstream-agreement` or `authority-agreement`: then the substring test may pass against the context text instead.

Rejected responses are not stored; the error names the first failing rule and the criterion.

### Cache and storage

Key: `(content_hash, criterion item_hash, judge.Name + "@" + judge.Version)`. Stored in the document's state file:

```json
"grades": {
  "prescriptive-precision": {
    "sha256:9b2e…/sha256:4c1a…/claude-opus-5@2026-05": {"date":"2026-12-09","evidence":"Teams should consider reviewing changes promptly.","note":"","transport":"file","verdict":"fail"}
  }
}
```

On `grade --accept`, verdicts whose `content_hash` is neither the current content nor the hash of any attestation are pruned, so the file does not grow without bound. `--fresh` stores the new verdict beside the old one under the same key with a `-2` suffix, and `calibrate` reads both.

### Cost

Every `grade` prints usage and cost (when known) to stderr. The state file records them on the `history` event: `{"event":"grade","date":"…","judge":"…","prompt_tokens":…,"completion_tokens":…,"cost_usd":"0.012345"}`. This is spend, not a quality score; `sweep` may total it for the period. The `file` transport records whatever the subagent reports, which may be nothing.

### Judge identity and pinning

`contracts/calibration/<type>.toml` records `calibrated_with = "claude-opus-5@2026-05"`. `grade` warns when the response's `Name@Version` differs. `[judge.exec]` and `[judge.llm]` carry `model` so the pin is in the model file, read from the base ref in CI like everything else. CI never resolves a judge: `cli.ci` does not import the judge registry's implementations.

## 4. Package layout

Thirteen packages under `internal/`, one command. A reader can hold this in one screen.

```
cmd/cairn/main.go        assembly: flags, Now(), stdout and stderr, exit code; imports the judge transports for their side effect
internal/
  hash/        sha256 helpers, canonical JSON, the HashVersion constant and every domain prefix
  markdown/    line scanner: header comments, H1, H2 sections, paragraphs, links, tables, fences; text normalisation
  gitx/        the Git interface, the exec implementation, gitfs (an fs.FS over `git show`)
  model/       cairn.toml → Model: corpus, bars, tiers, types with match tables, lifecycle, judge config; defaults; validation
  pack/        pack.toml → Pack: resolvers, metadata sources, header and rule declarations
  contract/    contract files → Contract per type: merged items, item hashes, provenance for --explain
  corpus/      discovery, Document loading, type resolution, the link index, edges (derives, related)
  finding/     Finding, fingerprint, text, JSON and SARIF renderers
  rule/        the runner and the rule types header, section, pattern, field, link, unique, exec
  state/       .cairn/docs/<path>.json types, atomic sorted writes, move following
  drift/       pins, edge states, norm_hash, impact (increment 2)
  bar/         bar verdict, attest, tolerances, lower, adopt, the ratchet classification, contract-change report
  judge/       Request, Response, Validate, the Judge interface and registry; judge/execjudge; judge/llmjudge (planned, tag llm)
  cli/         one file per subcommand, FlagSets, output assembly
```

| Package | One responsibility | Must not import | Interface it exposes |
|---|---|---|---|
| `hash` | Every byte-stable hash and its version | anything internal | `Content(b []byte) string`, `Item(fields map[string]any) string`, `Norm(sections []markdown.Section) string`, `Fingerprint(doc, rule, section, text string) string`, `const HashVersion = 1` |
| `markdown` | Turn bytes into `Doc{Headers, H1, Sections, Links, Tables}` with line numbers; normalise text | anything internal | `Parse(b []byte, opts Options) Doc`; `Section`, `Link{Text, Target, Line, Section, Wiki bool}` |
| `gitx` | Ask git questions; never interpret them | anything internal | `Git` interface (below); `Exec` impl; `Fake`; `FS(g Git, ref string) fs.FS` |
| `model` | Load and validate `cairn.toml` with defaults | `corpus`, `rule`, `state` | `Load(fsys fs.FS) (Model, error)`; `Model.Resolve(doc) (Type, MatchedKey)` is in `corpus`, not here |
| `pack` | Load `pack.toml`; build `Resolver` and `MetadataSource` values | `corpus`, `rule` | `Load(fsys fs.FS, name string) (Pack, error)`; `Resolver` and `MetadataSource` interfaces |
| `contract` | Merge layers by id; hash items; remember where each came from | `corpus`, `rule`, `state` | `Load(fsys fs.FS, m model.Model, packs []pack.Pack) (Set, error)`; `Set.For(typeName) Contract`; `Item{ID, Kind, Bar, Layer, File, Hash, Replaced, Disabled}` |
| `corpus` | Which files are documents; what each one is | `rule`, `state`, `bar`, `drift` | `Discover(root, m, g) ([]Path, error)`; `Load(path) (*Document, error)`; `Resolve(doc) (Type, key)`; `Index` (by path, H1, metadata field); `Document.Edges(contract) []Edge` |
| `finding` | One finding, its fingerprint, its renderings | anything but `hash` | `Finding` struct as in the architecture; `Render(w, format, []Finding, Summary)` |
| `rule` | Run deterministic rules over one document in a corpus | `state`, `drift`, `bar`, `judge` | `Rule` interface: `ID() string`, `Check(ctx, *corpus.Document, *corpus.Index) []finding.Finding`; `Build(item contract.Item) (Rule, error)`; `Run(...)` |
| `state` | Bytes on disk, atomically; follow moves | `corpus`, `rule`, `bar`, `drift` | `Load(root, path) (*Doc, error)`; `Save(root, path, *Doc) error`; `Orphans(root, present []string) []Orphan`; `Follow(orphans, renames, hashes) []Move` |
| `drift` | Pin states and findings | `bar`, `cli` | `States(doc, state, index) []EdgeState`; `Findings(states) []finding.Finding`; `Impact(path) Impact` |
| `bar` | Verdicts and the ratchet | `cli`, `judge` implementations | `Verdict(doc, contract, findings, grades, barName) Result`; `Attest(...)`; `Ratchet(change, baseContract, findings, state, baseState) []Classified` |
| `judge` | The grading contract | anything internal but `hash` | see section 3 |
| `cli` | Flags to calls to output | nothing imports it but `main` | `Run(args []string, env Env) int` |

Direction: everything points down to `hash`, `markdown`, `gitx`, `finding`, `judge`, which import nothing from `internal/`. `cli` is the only package that imports `bar`, `drift`, `rule`, `state` and `judge` together. `rule` is pure over a document and an index: it never reads state, so a rule result cannot depend on what was attested.

The `Git` interface:

```go
type Change struct{ Kind byte; Path, OldPath string; Similarity int } // Kind: A M D R

type Git interface {
    TopLevel(ctx context.Context, dir string) (string, error)                 // ErrNotRepo outside a repository
    Tracked(ctx context.Context, root string) ([]string, error)               // git ls-files -z
    Ignored(ctx context.Context, root string, paths []string) ([]string, error) // git check-ignore -z --stdin
    MergeBase(ctx context.Context, root, a, b string) (string, error)         // ErrUnknownRef on a shallow clone
    Changed(ctx context.Context, root, base string) ([]Change, error)         // git diff --name-status -M50% -z <base>
    Show(ctx context.Context, root, ref, path string) ([]byte, error)         // git show ref:path; ErrNotFound
    ListTree(ctx context.Context, root, ref, dir string) ([]string, error)    // git ls-tree -r --name-only ref -- dir
    LastCommit(ctx context.Context, root, path string) (string, error)        // git log -1 --format=%H -- path
}
```

### Interfaces with more than one implementation

| Interface | Implementations | Suite |
|---|---|---|
| `gitx.Git` | `Exec`, `Fake` | `internal/gitx/gitxtest` (runs against a temp repository for `Exec`) |
| `judge.Judge` | `execjudge`, `judgetest.Fake`, `llmjudge` (planned) | `internal/judge/judgetest`: valid response accepted, missing criterion rejected, fabricated evidence rejected, context cancelled returns promptly, identity non-empty |
| `rule.Rule` | seven types | `internal/rule/ruletest`: deterministic on repeat; every finding has `rule`, `layer`, `doc`, `message`, `fix`, `fingerprint`; fingerprint unchanged when the document gains a blank line above the match (no line numbers in it); `bar` copied from the item |
| `pack.MetadataSource` | `front_matter`, `header_comments`, `table`, `regex` | `internal/pack/packtest`: field names normalised the same way; a missing field is absent, not empty; deterministic |
| `pack.Resolver` | `relative` (built in), `regex` | same package: resolves, misses, reports ambiguity |

Renderers (`text`, `json`, `sarif`) are golden-tested, not suite-tested; they are meant to differ.

## 5. Determinism specifications

Every hash is `sha256:` followed by 64 lowercase hex characters. Every hash input starts with a domain prefix line so a hash from one domain can never equal one from another. `hash.HashVersion` is `1`; every state file carries `"hash_version": 1`. The constant and every prefix live in `internal/hash` and nowhere else.

| Hash | Input, exactly | Notes |
|---|---|---|
| `content_hash` | `"cairn-content/1\n"` + file bytes with a UTF-8 BOM removed, CRLF changed to LF, and one trailing LF guaranteed | No other change. Used for attestation revision, grade keys and move following |
| `norm_hash` | `"cairn-norm/1\n"` + for each counted section in document order: `"## "` + normalised heading text + `"\n"` + normalised body + `"\n"` | Counted sections: those the contract marks `authoritative = true`; if none are marked, every body section except `navigation_sections` and sections a metadata source consumed. Normalise: remove HTML comments (`<!--` to `-->`, across lines); replace an inline link with its bracketed text, `[[target\|alias]]` with `[alias]` and `[[target]]` with `[target]`; drop reference-definition lines `[id]: url`; collapse runs of `unicode.IsSpace` to one space; trim |
| Item hash (rule) | `"cairn-item/1\n"` + canonical JSON of every key in the item except `message`, `fix`, `level`, `description` | Includes `id`, `type`, `bar`, and every type-specific key (`scope`, `find`, `forbid`, `max`, `match`, `required`, `authoritative`, `derivation`, `pattern`, `format`, `values`, `command`, `timeout`, `field`). Layer and file do not count: moving an unchanged rule between contract files invalidates nothing. `bar` counts because a rule that moves to a lower bar was not checked at the attestation |
| Item hash (criterion) | `"cairn-item/1\n"` + canonical JSON of `{bar, evidence, fail_anchor, id, pass_anchor, question}` | Any wording change regrades |
| Fingerprint | `"cairn-fp/1\n"` + `doc path` + `\x00` + `rule id` + `\x00` + section id or heading or `""` + `\x00` + normalised matched text | No line numbers. For a missing section, matched text is the section id; for drift, the upstream path; for `unique`, the duplicated value |

Canonical JSON: `encoding/json` v1 `Marshal` of a `map[string]any` (keys sorted), no indentation, TOML integers as JSON integers, TOML arrays in their written order, TOML inline tables as nested objects. A table of hash vectors in `testdata/hashes.json` (input, expected) pins every function; changing one requires editing the vector file, which is the moment to bump `HashVersion`.

State file serialisation: UTF-8, LF, two-space indent, a trailing newline. Object keys sorted at every level (`encoding/json` does this for maps; structs are written through maps). Each leaf record (a pin, a verdict, a tolerance, a history event) is one compact JSON object on one line, keys sorted. Arrays of records put one record per line. Dates are `YYYY-MM-DD` strings; no timestamps. Money is a decimal string. Two branches that touch different pins therefore change different lines.

Reading a state file whose `hash_version` is newer than the binary's: refuse with exit 2 and name the version. Older: every stored hash is treated as unknown. Attestations still count for `bars.met`, `check` says "attested at an earlier revision", every rule shows "contract moved; re-attest" (warn), every grade is "not graded". Nothing blocks on a version change alone; the gap is visible and `attest` repairs it.

## 6. Git

| Situation | Behaviour |
|---|---|
| Repository root | `git rev-parse --show-toplevel` from the current directory. Paths in state, output and patterns are always slash-separated and relative to that root (`filepath.ToSlash`) |
| Documents | `git ls-files -z` filtered by `include`/`exclude` (doublestar `PathMatch`), minus dot-directories. Untracked files are documents when `--untracked` is given or when the file is named explicitly on the command line (so a new draft can be checked before `git add`). Discovery by pattern, `--changed` and `ci` use tracked files only. An untracked document is never attested |
| Base ref in CI | `cairn ci --base origin/main`: `merge-base(base, HEAD)` → `B`. Contracts and the model are read through `gitx.FS(g, B)`, an `fs.FS` over `git show B:path` and `git ls-tree`, so `model.Load` and `contract.Load` take an `fs.FS` and the same code reads the working tree (`os.DirFS`) and the base. The base state files are read the same way for the lowered-bar check |
| Changed set | `git diff --name-status -M50% -z B` (working tree against `B`; in CI the working tree is the commit under test). `R0NN old new` is a rename (checked). `D` of a document adds its direct dependents to the scope |
| Renames for move following | The same `Changed` call when in git; content hash otherwise |
| Shallow clone | `merge-base` and `show` fail with "Not a valid object name" (checked). Cairn exits 2 with: `base ref origin/main is not available; fetch it first: git fetch --no-tags origin +refs/heads/main:refs/remotes/origin/main`. The owner's own CI workflow does exactly this fetch; the README's CI snippet copies it |
| Outside a git repository | `check`, `types`, `brief`, `grade`, `attest` work: discovery walks the filesystem with the same include/exclude, skips dot-directories, and prints once "not a git repository: .gitignore is not honoured, commit fields are empty". `ci` and `--changed` exit 2 |
| `commit` on a pin | `git log -1 --format=%H -- path`, empty outside git |

Every git call has a context with a 30-second timeout and runs with `GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=core.fsmonitor GIT_CONFIG_VALUE_0=` in the environment, as the `llm` Makefile does, so no hook binary runs.

## 7. State

```
.cairn/
  cairn.toml
  contracts/universal.toml
  contracts/tiers/<tier>.toml
  contracts/<type>.toml
  contracts/calibration/<type>.toml         increment 3
  packs/<name>/pack.toml
  authorities.toml                          increment 4
  docs/<path>.json                          one per attested or pinned document, mirroring the tree
```

`Standards/Code Review.md` → `.cairn/docs/Standards/Code Review.md.json`. The `.json` suffix is appended, not substituted, so `a.md` and `a` cannot collide.

```go
package state

type Doc struct {
    HashVersion int                           `json:"hash_version"`
    ContentHash string                        `json:"content_hash"`            // last content seen by a writing command; move following
    Bars        Bars                          `json:"bars"`
    Pins        map[string]Pin                `json:"pins,omitempty"`          // upstream path → pin
    Grades      map[string]map[string]Verdict `json:"grades,omitempty"`        // criterion → key → verdict
    Overrides   map[string]Override           `json:"overrides,omitempty"`     // criterion → override
    History     []Event                       `json:"history"`
}

type Bars struct {
    Met   string                 `json:"met"`                    // "" when none
    Level map[string]Attestation `json:"-"`                      // written as sibling keys of "met"
}

type Attestation struct {
    ContentHash   string            `json:"content_hash"`
    ContractItems map[string]string `json:"contract_items"`      // item id → item hash
    Date          string            `json:"date"`
    By            string            `json:"by"`
    Tolerated     map[string]int    `json:"tolerated"`
}

type Pin struct {
    Version   string     `json:"version,omitempty"`
    NormHash  string     `json:"norm_hash"`
    Commit    string     `json:"commit,omitempty"`
    Confirmed string     `json:"confirmed"`
    By        string     `json:"by"`
    Note      string     `json:"note,omitempty"`
    Deviation *Deviation `json:"deviation,omitempty"`
}

type Event struct {
    Date   string `json:"date"`
    Event  string `json:"event"` // attest | lower | tolerate | grade | confirm | deviate | adopt | move
    Bar    string `json:"bar,omitempty"`
    By     string `json:"by"`
    Reason string `json:"reason,omitempty"`
    Judge  string `json:"judge,omitempty"`
    PromptTokens, CompletionTokens int `json:"prompt_tokens,omitempty"` // on grade
    CostUSD string `json:"cost_usd,omitempty"`
}
```

| Concern | Rule |
|---|---|
| Atomic write | Write to `os.CreateTemp` in the same directory, `Close`, `os.Rename` over the target (replaces on every platform Go supports; checked). Create parent directories first. Mode 0644 |
| Malformed file | Decode with `DisallowUnknownFields`. Any error: the command exits 2 naming the file and the position; nothing is written. In `ci`, a malformed state file for a document in the diff is **block** with "state file does not parse; restore it from git or fix it" |
| Hand-edited, valid | Accepted. `ci` compares the base-ref state: `met` lowered or an attestation gone without a matching `history` entry is **block**, as designed |
| Unknown keys | Rejected (above). A newer binary never silently drops what an older one wrote, and vice versa |
| Concurrent runs | No lock. Writes are atomic; the last writer wins. Two concurrent `attest` of the same document on one checkout is a user error and is documented, not guarded. Git is the merge point between people |
| Move following | `state.Orphans` lists state files with no document; `Follow` matches them to documents by git rename, then by `ContentHash`. Every command applies the match in memory; the next writing command renames the file and appends a `move` event |

## 8. Testing strategy

| Layer | How |
|---|---|
| Fixture corpus | `testdata/handbook/`: Values (2), Standards (3), Proposals (2), Decisions (2), Runbooks (1), Glossary (1), a README to exclude, a `Drafts/` to exclude, `.cairn/` with the model from the architecture, universal and tier contracts, the `standard` and `proposal` contracts, and one pack `handbook` exercising front matter, header comments, id links, wikilinks, the table and regex sources and an `exec` rule. The exec rule's command in tests is the test binary itself (`os.Args[0]` with an environment flag, the stdlib `TestHelperProcess` pattern), so no interpreter is needed |
| Golden files | `testdata/golden/<command>/<case>.<format>`; `go test ./... -update` rewrites them. Compared byte for byte. Clock injected through `cli.Env.Now`; the test fixes it to 2026-12-09 |
| The worked example | `TestWorkedExample` extracts the fenced block after `### Worked example` in `docs/architecture.md` and compares it to `testdata/golden/check/code-review-substance.txt`. The fixture document and its state file are written so the output matches the document byte for byte. In increment 1 the golden covers `--bar structure` only and the test compares the lines up to `relationships`; the full comparison turns on in increment 3 |
| Hash vectors | `testdata/hashes.json`: input bytes or fields and the expected hash for every function in `internal/hash` |
| Conformance suites | Section 4 |
| Fake judge | `judgetest.Fake{Verdicts map[string]judge.Verdict}` returns what it is given; `judgetest.Fabricating` returns evidence not in the document, to prove rejection |
| Hermetic | No network anywhere. `gitx.Exec` tests create a repository under `t.TempDir()` with `git init`; git is required on the machine, as it is for Cairn itself. No `os.Chdir` or `t.Chdir`: every loader takes a root or an `fs.FS`, so `make test` stays cacheable |
| Cross-platform | `make cross` builds `linux`, `darwin`, `windows` × `amd64`, `arm64` with `CGO_ENABLED=0`. Catches path separator mistakes without a Windows runner |
| CI for Cairn | `.github/workflows/ci.yml` as in `llm`: `actions/setup-go` from `go.mod`, install golangci-lint and goimports at pinned versions, `make ci`. One job plus `make cross` |

The gate for implementer agents: `make check` = `gofmt -l` (fail on output), `go vet ./...`, `go test ./...`. Stdlib tools only, so a worktree without golangci-lint still gates. `make ci` adds `fmt-check` (goimports), `lint`, `docs-check`, `skills-check` and runs before merge.

## 9. First increment: ordered work items

Sizes: S under half a day, M one day, L two to three days for a Sonnet implementer. "Parallel" names siblings that may run at the same time in separate worktrees. Every item ends with `make check` green and a conventional commit.

### Item 0: scaffolding and AGENTS.md (M)

Creates every file below. Nothing else may start before it lands.

| File | Content |
|---|---|
| `go.mod` | `module github.com/rfizzle/cairn`, `go 1.27`, no requires yet |
| `cmd/cairn/main.go` | Calls `cli.Run(os.Args[1:], cli.Env{Stdout, Stderr, Now: time.Now, Getenv})`, exits with its code |
| `internal/cli/cli.go`, `internal/cli/version.go` | `Run` dispatching on the first argument; `cairn version` printing version, revision, modified flag, Go version and `hash_version` from `runtime/debug.ReadBuildInfo` (the pattern from the owner's `buildinfo` package: no ldflags, `(devel)` for a tree build) |
| `internal/hash/hash.go` | `HashVersion = 1` and the prefix constants; the functions arrive in item 1 |
| `Makefile` | `fmt`, `fmt-check`, `vet`, `lint`, `test`, `check`, `cross`, `build`, `docs-check`, `skills-check`, `skills-sync`, `ci`, `help`; the `HERMETIC_ENV` preamble from `llm` |
| `.golangci.yml` | Copy of `llm`'s without the per-file exclusion |
| `.github/workflows/ci.yml` | As in section 8 |
| `.gitignore` | `/bin`, `.cache`, `.claude/*` with `!.claude/skills`, `go.work`, `go.work.sum` |
| `LICENSE` | MIT (confirm) |
| `AGENTS.md` | Sections in the `project-docs` order: one paragraph; scope and restraint; documentation bullets; commands table; testing (hermetic, fixtures at the seams: `gitx.Fake`, `judgetest.Fake`, the handbook corpus; no chdir); version control (no `git add -A`, `type(scope): subject`, never push); architecture map from section 4 with "(planned)" on `drift`, `judge/llmjudge`; invariants (below); gotchas (empty at first). Under 150 lines |
| `CLAUDE.md` | `@AGENTS.md` |
| `README.md` | Rewritten to the `project-docs` shape: one sentence, status, install (`go install github.com/rfizzle/cairn/cmd/cairn@latest`), the shortest use, pointer to `docs/`. The current long README moves into `docs/` (see item 13) |
| `docs/README.md` | The index table: `vision.md`, `concept.md`, `architecture.md`, `decisions.md`, `reference/` (planned) |
| `docs/decisions.md` | D1 Go not Python; D2 declarative packs with `exec`; D3 the two dependencies; D4 judge transports and the deferred `llm` transport; D5 own Markdown scanner; D6 `encoding/json` v1 for state. Each with date, status, context, decision, why, consequences |
| `.agents/skills/` | Vendored from the sibling skills repository: `../skills/scripts/sync -C . project-docs sound-patterns go-conformance-suite`, which also writes `shared.sum`, `scripts/docscheck/`, `scripts/skillscheck/`. `.claude/skills` symlink to `../.agents/skills`. A local `release` skill follows in item 15 |
| `testdata/handbook/` | The fixture corpus skeleton: the model file and the documents; contracts arrive with item 5 |

Invariants for `AGENTS.md`:

- **Nothing repository-specific in `internal/`.** The handbook fixture is the only corpus the code knows, and only under `testdata/`.
- **Documents are read, never written**, except by `fix` on request. No command writes outside `.cairn/docs/`.
- **No network.** The binary opens no socket except through a judge transport on `grade`.
- **Every hash goes through `internal/hash`** and carries a domain prefix. Changing an input changes `HashVersion`.
- **`rule` never imports `state`.** A rule result cannot depend on what was attested.
- **`cli.ci` never resolves a judge.**
- **Paths are slash-separated and root-relative** everywhere outside `os` calls.
- **State files are written by `state.Save` only**, sorted, one record per line, by rename.

Acceptance: `make check` green; `go run ./cmd/cairn version` prints `(devel)` and `hash_version 1`; `make docs-check` and `make skills-check` green; `make ci` green with the tools installed.

### Items 1 to 15

| # | Item | Size | Touches | Depends on | Parallel with | Acceptance |
|---|---|---|---|---|---|---|
| 1 | `markdown` scanner and normalisation; `hash` functions and vectors | M | `internal/markdown`, `internal/hash`, `testdata/hashes.json`, `testdata/markdown/*.md` | 0 | 2, 3, 4 | Parses header comments, H1, H2 sections with line ranges, paragraphs with word counts, inline links with section and line, `[[wikilinks]]` when enabled, tables as rows of cells, fenced blocks skipped for links. Every hash vector passes. A CRLF file and its LF twin hash equal |
| 2 | `model` loader | M | `internal/model`, `testdata/handbook/.cairn/cairn.toml` | 0 | 1, 3, 4 | Loads from an `fs.FS`; defaults when the file is absent; rejects unknown keys with file and line; validates bars order, tiers, orthogonal types, `match` keys, `must_reference` syntax including `a \| b`, lifecycle fields, `[judge.*]` tables. Error messages name the TOML key |
| 3 | `gitx` interface, exec, fake, suite, `gitfs` | M | `internal/gitx`, `internal/gitx/gitxtest` | 0 | 1, 2, 4 | Suite passes for `Exec` against a temp repository and for `Fake`. `Changed` returns `R` with old and new path. `MergeBase` on a shallow clone returns `ErrUnknownRef`. `FS(g, ref)` serves `ReadFile` and `ReadDir` over `.cairn/` at a ref |
| 4 | fixture corpus documents and the `handbook` pack text | S | `testdata/handbook/**` | 0 | 1, 2, 3 | Eleven documents as in section 8, with front matter or comment headers, id links and a revision table in each of three layouts; a `Drafts/` and a README to exclude; the pack file written as in section 1. No code |
| 5 | `pack` loader, metadata sources, resolvers, suites | M | `internal/pack`, `internal/pack/packtest` | 1, 2 | 6, 7 | Four sources and two resolvers pass their suites. The `table` source in `auto` layout reads a key-value table, a header-row table and a version-history table from the fixture. `header_comments` stops at the first non-comment line |
| 6 | `contract` merge and item hashes | M | `internal/contract`, `testdata/handbook/.cairn/contracts/**` | 1, 2 | 5, 7 | Universal → pack → tier → type merge by id; `disable`; provenance (layer, file, replaced-by, disabled-by); item hash excludes `message`, `fix`, `level`; moving an item between files leaves its hash unchanged (test); changing `bar` changes it (test). The fixture contracts match the architecture's example |
| 7 | `finding` type, fingerprint, renderers | S | `internal/finding`, `testdata/golden/render/*` | 1 | 5, 6 | Text, JSON and SARIF 2.1.0 goldens; SARIF carries `partialFingerprints.cairn/v1`; fingerprint unchanged when a blank line is inserted above the match |
| 8 | `corpus` discovery, loading, type resolution, index, edges | L | `internal/corpus` | 1, 2, 3, 5 | 9 | Include/exclude with `**`; dot-directories and ignored files never documents; `types` output for the fixture lists the matched key per document; the fallback type `document`; `--type` override; index by path, H1 and `metadata:id`; `derives` and `related` edges by section, with `derivation = true` sections counted as `derives`; ambiguous title resolution reported |
| 9 | `state` types, read and write, move following | M | `internal/state`, `testdata/golden/state/*` | 1 | 8 | Round trip of the architecture's example files byte for byte; sorted keys; one record per line; unknown key rejected with position; write by rename (test: a crash before rename leaves the old file); `Follow` by rename then by content hash; orphan with no match reported with its old path and met bar |
| 10 | `rule` runner and the seven types, suite | L | `internal/rule`, `internal/rule/ruletest` | 5, 6, 7, 8 | 11 | `header`, `section` (required, forbidden, aliases, empty, order), `pattern` (find, forbid, scope body/sections/line, max), `field` (required, pattern, format `YYYY-MM-DD`, values), `link` (`broken-link`, `hierarchy-upward`, `missing-derivation`, `ambiguous-link`, `may_reference`), `unique`, `exec` (contract, timeout, `exec-failed`). Every type passes the suite. Findings grouped by layer |
| 11 | `cli check`, `types`, `brief`, `--explain`, `--format` | L | `internal/cli/check.go`, `types.go`, `brief.go`, `testdata/golden/{check,types,brief}/*` | 8, 10 | 12 | The structure-bar worked example golden passes; `--explain` names layer and file for each item and the matched type key; `brief standard` renders about sixty lines from the merged contract; `--format json` and `sarif` match goldens; exit 1 on a failing bar, 0 on pass, 2 on usage or config error |
| 12 | `bar` verdict, attest, tolerances, lower, adopt | L | `internal/bar`, `internal/cli/attest.go`, `adopt.go`, `testdata/golden/attest/*` | 9, 10 | 11 | `attest --bar structure` refuses on findings unless `--tolerate rule=n --reason`; writes the attestation with `contract_items`; lowers counts, never raises; `--lower-to` writes a `history` entry; `adopt "Standards/**"` attests with legacy tolerances; criteria at a higher bar report `not graded` and fail the bar with the fix text |
| 13 | `cli ci --base` and the ratchet | L | `internal/bar/ratchet.go`, `internal/cli/ci.go`, `testdata/golden/ci/*` | 3, 11, 12 | 14 | Every row of the ratchet table in architecture section 5 has a test case built from the fixture and a fake git; base contracts read through `gitfs`; shallow clone exits 2 with the fetch hint; contract-change report as warnings; direct dependents of a deleted document warned; exit 1 only on `block` |
| 14 | docs edits (section 10 of this design) and `docs/reference/` goldens | S | `README.md`, `docs/architecture.md`, `docs/decisions.md`, `docs/reference/cairn-toml.md`, `contract.md`, `pack.md`, `state.md` | 0; the reference pages after 11 | anything | Every passage in section 10 replaced; reference pages generated by `make docs` from the loaders' key tables and golden-tested so they cannot disagree with the binary; `make docs-check` green |
| 15 | release scaffolding | S | `.agents/skills/release/SKILL.md`, `CHANGELOG.md`, `.github/workflows/release.yml` | 0 | anything | Section 11; the workflow is dry-run with `act` or left untested and marked so in the commit |

Increment 1 is complete when items 0 to 13 are merged and `cairn ci --base` blocks a regression in the fixture corpus. Items 14 and 15 may land any time after 0.

Seams the implementer must respect: `model`, `pack` and `contract` take an `fs.FS`; `corpus` takes a root path and a `gitx.Git`; `rule.Check` takes a document and an index and nothing else; `state` takes bytes and a root; `cli` is the only place these are assembled.

## 10. Edits needed in the committed docs

Replacement text is given in full. Table widths in ASCII diagrams must be kept: pad with spaces to the same column.

| File:line | Now | Replace with |
|---|---|---|
| `README.md:16` | `> **Status: design stage.** The model and file formats are written down in the docs directory, and the code is not built yet. The commands below show the planned interface.` | Keep until the first tag; then `> **Status: pre-release**, versioned by tags \`v0.N.0\`. The model and file formats are in the \`docs/\` directory, linked from the README.` |
| `README.md:151` | `Rules that belong to one repository or one publishing target, such as a link syntax or a metadata format, live in a **pack**. The core holds none, so a plain Markdown repository works with no pack at all.` | `Rules that belong to one repository or one publishing target, such as a link syntax or a metadata format, live in a **pack**: one TOML file that declares how links resolve, where metadata is, and which extra rules apply. A check no built-in rule can express runs as a command the pack names. The core holds none of this, so a plain Markdown repository works with no pack at all.` |
| `README.md:170-172` | `## Requirements` / `Python 3.11 or later. The core uses the standard library only. The package will be published as \`cairn-docs\`; the command is \`cairn\`.` | `## Install` / `go install github.com/rfizzle/cairn/cmd/cairn@latest` (fenced) / `Cairn is one static binary with no runtime dependency. It uses \`git\` when the repository is under git. Building from source needs Go 1.27 or later.` |
| `docs/architecture.md:7` | `It is a Python package (distribution name \`cairn-docs\`, because \`cairn\` is taken on PyPI; the command is \`cairn\`) with no dependencies outside the standard library (Python 3.11 or later). It keeps no server, no index, and no database.` | `It is one Go binary, \`cairn\`, with two small library dependencies (a TOML parser and a \`**\` glob matcher) and no runtime dependency beyond \`git\`, which it uses when the repository is under git. It keeps no server, no index, and no database.` |
| `docs/architecture.md:39` | `│ Cairn core (stdlib Python)                                                  │` | `│ Cairn core (Go binary)                                                      │` (same width: four more spaces) |
| `docs/architecture.md:48` | `│ check, attest, │ verdict│ agent, or CLI adapter│      │ checks, ratchet, │` | `│ check, attest, │ verdict│ agent, or exec judge │      │ checks, ratchet, │` (same width) |
| `docs/architecture.md:57` | `Bars, tiers, types, contracts, rule definitions, resolver and parser code, the \`retired\` boolean` | `Bars, tiers, types, contracts, rule definitions, resolver and metadata declarations, the lifecycle fields` |
| `docs/architecture.md:69` | `\| JSON \| Stdlib \| No comments, no multi-line strings; criteria and anchors are prose \|` | `\| JSON \| Standard library \| No comments, no multi-line strings; criteria and anchors are prose \|` |
| `docs/architecture.md:70` | `\| YAML \| Common for rule files \| Needs PyYAML \|` | `\| YAML \| Common for rule files \| Needs a parser library too; indentation makes long criteria prose fragile \|` |
| `docs/architecture.md:71` | `\| **TOML** \| Stdlib \`tomllib\`, comments, multi-line strings, arrays of tables \| Read-only in stdlib; fine, Cairn never writes config \|` | `\| **TOML** \| One small parser library with no dependencies of its own; comments, multi-line strings, arrays of tables \| One dependency; Cairn never writes config, so a reader is all it needs \|` |
| `docs/architecture.md:300` | `If a repository later needs identity that survives renames with no tooling, a pack may supply \`identity(doc) -> str\`. The core treats identity as an opaque string, so this is an extension, not a redesign.` | `If a repository later needs identity that survives renames with no tooling, a later version may let the model name a metadata field as the identity. The core treats identity as an opaque string, so this is an extension, not a redesign.` |
| `docs/architecture.md:304` | `The core discovers edges from links but does not know link syntax. The pack's **resolver** maps a link target to a document path. The default resolver handles relative \`.md\` links. A pack for a wiki publish target resolves that target's link syntax; a pack for a note-taking tool resolves \`[[wikilinks]]\`.` | `The core discovers edges from links but does not know link syntax. A pack declares **resolvers**: a pattern on the link target and the index its capture is looked up in (the path, the H1 title, or a metadata field). The built-in resolver handles relative \`.md\` links. A pack for a site generator declares that tool's link syntax; a pack for a note-taking tool turns on \`[[wikilinks]]\`.` |
| `docs/architecture.md:333` | `The upstream's version field, if the pack supplies one.` | `The upstream's version field, if the metadata declares one (section 6).` |
| `docs/architecture.md:501` | `Cairn has no concept of status. It needs one boolean per document, \`retired\`, supplied by a pack. … By default it comes from front matter (\`archived: true\`), together with the optional \`version\` field used by \`unbumped-change\`. A pack can derive both from whatever the repository already records, such as a status column in a metadata table.` | `Cairn has no concept of status. It needs one boolean per document, \`retired\`, and one optional string, \`version\`. \`[lifecycle]\` in \`cairn.toml\` names the metadata field and the values that mean retired, and the field that holds the version. By default they come from front matter: \`archived: true\` and \`version\`. A pack's metadata sources can supply the same fields from whatever the repository already records, such as a status column in a table under the title.` |
| `docs/architecture.md:524` | `\| \`plugin\` \| Python entry point \`check(doc, ctx) -> list[Finding]\` \| Text-diagram geometry; duplicate H1 across the corpus \|` | Two rows: `\| \`unique\` \| A value that must occur once in the corpus: the H1 or a metadata field \| Duplicate H1; duplicate document id \|` and `\| \`exec\` \| A command the pack names. The document and the rule's parameters go in as JSON on stdin; findings come back as JSON on stdout. A failure to run is a finding at the rule's bar \| Text-diagram geometry checked by a script the repository already has \|` |
| `docs/architecture.md:565` | `The second transport is a CLI adapter with a pinned model.` | `The second transport is an \`exec\` judge: a command named in \`cairn.toml\` with a pinned model.` |
| `docs/architecture.md:570` | `\| CLI adapter (optional pack) \| \`cairn grade <doc> --judge cli\` shells out with a pinned model, isolated settings, JSON output. For reviewers, batch grading, and calibration. \|` | `\| \`exec\` judge (optional) \| \`cairn grade <doc> --judge exec\` runs the command in \`[judge.exec]\`, request on stdin, response on stdout: a vendor CLI with a pinned model, or a script. For reviewers, batch grading, and calibration. \|` |
| `docs/architecture.md:664` | `the seven rule types and the runner` | `the eight rule types and the runner` |
| `docs/architecture.md:666-673` | The pack interface table with `resolve(link) -> path`, `metadata(doc) -> dict`, `identity(doc) -> str`, `Rules and plugins … Python modules` | `\| Declaration \| Supplies \|` / `\| \`[[resolver]]\` \| A pattern on the link target and the index to look its capture up in \|` / `\| \`[[metadata.source]]\` \| Fields for \`field\` rules and for \`[lifecycle]\`: front matter, header comments, a table under a heading, or a regular expression \|` / `\| \`[[header]]\` \| What a repository requires at the top of the file \|` / `\| \`[[rule]]\` \| Rules of the built-in types; a check none of them expresses is an \`exec\` rule \|` |
| `docs/architecture.md:681` | `\| Diagram check \| A \`plugin\` rule that validates text diagrams \|` | `\| Diagram check \| An \`exec\` rule that runs the repository's own diagram script \|` |
| `docs/architecture.md:682` | `\| CLI judge (optional) \| The command-line judge transport \|` | Delete the row: the exec judge is configured in \`cairn.toml\`, not a pack |
| `docs/architecture.md:688` | `\`header\`/\`section\`/\`pattern\`/\`field\`/\`link\` rules, the pack interface with one example pack` | `\`header\`/\`section\`/\`pattern\`/\`field\`/\`link\`/\`unique\`/\`exec\` rules, the pack format with one example pack` |
| `docs/architecture.md:691` | `the CLI judge pack` | `the exec judge` |

Also recommended by `project-docs`, not required by Go: move section 12 "Build order" and the "Open questions" table out of `docs/architecture.md` into `docs/decisions.md` (the open questions as `proposed` records, the build order as a dated file `docs/research/2026-12-09-build-order.md`), because design documents carry no roadmap. `docs/vision.md` and `docs/concept.md` contain no Python-era text (checked).

## 11. Release and install

| Concern | Decision |
|---|---|
| Install | `go install github.com/rfizzle/cairn/cmd/cairn@v0.N.0`. Works from the first tag with no release tooling |
| Version | `runtime/debug.ReadBuildInfo()`: `Main.Version` is the tag for `go install @tag`, `(devel)` for a tree build; `vcs.revision`, `vcs.time`, `vcs.modified` from settings. No `-ldflags`, no version variable to forget. `cairn version` prints these and `hash_version` |
| Tags | Annotated `v0.N.0` (feature or break) and `v0.N.P` (fix) per the owner's `release` skill; never moved; the tag is the maintainer's to push. Copy the skill locally as `.agents/skills/release/SKILL.md` with the module path changed |
| Changelog | `CHANGELOG.md` in Keep a Changelog form, as `llm` does |
| Release tool | Not now. When the first consumer whose CI has no Go toolchain appears, add `.github/workflows/release.yml` on `v*` tags: `go build -trimpath` with `CGO_ENABLED=0` for linux, darwin, windows × amd64, arm64; tarballs and a `checksums.txt`; a GitHub release. Plain `go build` in a matrix; goreleaser adds a config and a tool pin for a six-line loop |
| Consumer pinning | Two layers. In CI: `go install github.com/rfizzle/cairn/cmd/cairn@v0.3.0`, or download the release tarball and verify the checksum. In the model: `[cairn] min_version = "0.3.0"`; a binary older than that exits 2 naming both versions, so a stale CI image fails loudly instead of running old rules. A tree build (`(devel)`) passes the check with a warning |
| Compatibility promise | Pre-1.0: the `cairn.toml`, contract and pack schemas may gain keys in a minor; a removed or renamed key is a breaking change noted in the changelog. `hash_version` is bumped only when a hash input changes, and a bump is a minor with a changelog line that says every attestation will show "contract moved" until re-attested |

## Open questions for the owner

| Question | Recommendation |
|---|---|
| Module path `github.com/rfizzle/cairn` and MIT licence? | Assume both; confirm before item 0 |
| Does the `llm` transport land at all, and when? | Not in increments 1 to 3. Decide after increment 3's calibration shows whether the exec judge pins a model well enough. If yes, increment 4, behind the `llm` build tag, `compat`/`openai` first |
| Should `exec-failed` block in CI? | Yes. A gate whose check could not run must not pass. The message names the command and stderr so the fix is one line in the CI image |
| Should the first `exec` adapter for a diagram script ship as an example in `testdata/` or in the docs? | In `docs/reference/pack.md` as a twenty-line Python example of the JSON contract, under the heading the `exec` rule cites. Not in `testdata/`, which must not need Python |
| Move "Build order" and "Open questions" out of `architecture.md`? | Yes, per `project-docs`; a `docs(architecture)` commit in item 14 |
| Keep the three document names `vision.md`, `concept.md`, `architecture.md`, or rename `vision.md` to `product.md` as the skill's template names it? | Keep. The skill's names are a default, not a rule; `docs/README.md` is the index either way, and renaming breaks the links in the committed README |
| Untracked documents: checked by default or only on request? | On request: with `--untracked`, or when the file is named explicitly on the command line. Discovery by pattern, `--changed` and `ci` use tracked files only, and an untracked document is never attested |

## Also noticed

- `docs/architecture.md` section 11 says "the seven rule types"; with `unique` and `exec` there are eight. Covered in the edit list.
- The worked example shows `pass   14 links resolve; tier direction; must-reference value (2 derives edges)`. The fixture needs exactly fourteen resolvable links in that document for the golden to match; item 4 should write it that way.
- The architecture's `grade` cache key says `judge version`; the Go type records `Name@Version` because two models can share a version string.
